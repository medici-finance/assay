package cellstop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/cellcadence"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// watchEvery is how often a live supervisor reads the process table: slowLook, or quickLook on
// macOS, where the table is one system call and more depends on it, since the environment of
// system binaries cannot be read. On Linux one read costs about a millisecond of processor time
// per hundred processes (BenchmarkWatch), and the scratch id proves nearly everything. A process is missed only
// when neither it nor its group's leader was running, with its parents, at a reading: something
// that detaches fully within one interval. Such a process still carries the run's scratch id, so
// it stays unproven only where the environment is withheld or was cleared: on macOS a loop of
// system binaries behind a double fork, anywhere a daemon that also emptied its environment.
var watchEvery = map[bool]time.Duration{false: slowLook, true: quickLook}[runtime.GOOS == "darwin"]

const (
	slowLook  = time.Second
	quickLook = 250 * time.Millisecond
)

const (
	// StrayGrace is how long a stray has between SIGTERM and SIGKILL.
	StrayGrace = 2 * time.Second
	// StrayBound limits the whole stop. `cellctl down` waits 20s for a desk to end.
	StrayBound = 6 * time.Second
	// straySettle is how long a stray that hosts something live is looked at again, since the live
	// thing may be one short command of a loop.
	straySettle = 1500 * time.Millisecond
	saveEvery   = 2 * time.Second
	strayMoment = time.Second
	// freshTable is how old the process table behind a signal may be.
	freshTable = 20 * time.Millisecond
	// keptLimit bounds the file a later launch reads: a supervisor's own is far smaller.
	keptLimit = 1 << 20
)

// Watch follows one desk run's processes while its supervisor lives, and stops what the run left
// once it is over.
type Watch struct {
	nonce string
	path  string // where the watched processes are kept for a launch after a killed supervisor

	mu    sync.Mutex
	trace *trace
	// used and asked are the tmux sockets that processes other than this run's were seen to use,
	// and the tmux processes already asked.
	used  map[string]bool
	asked map[ID]bool
	saved string
	wrote time.Time
	root  int
	// ownTmux and ownScreen name the terminal server the desk itself runs in.
	ownTmux, ownScreen, ownZellij string
	adopter                       ID
	asking                        chan struct{} // closed once adopter is known, or known not to be

	ended  map[ID]bool // signalled by this stop
	agreed map[ID]bool // when set, all this stop may signal; what they start is added, unless it is there as false
	guests map[ID]bool // found in a stranger's live program by this stop
	bound  time.Duration

	quit chan struct{}
	done chan struct{}
	once sync.Once
}

// StartWatch follows pid, the desk's child, and all it starts. path may be empty.
func StartWatch(nonce string, pid int, path string) (*Watch, error) {
	if nonce == "" || pid <= 1 {
		return nil, errors.New("invalid stray watch")
	}
	table, err := processTable()
	if err != nil {
		return nil, err
	}
	// A child that ended at once has no start time, which no process matches: the scratch id
	// still names what it left.
	w := newWatch(nonce, newTrace(pid, table[pid].start))
	w.root, w.path = pid, path
	if socket, _, ok := strings.Cut(os.Getenv("TMUX"), ","); ok {
		w.ownTmux = plainPath(socket)
	}
	w.ownScreen, w.ownZellij = os.Getenv("STY"), os.Getenv(envZellij)
	go w.run()
	return w, nil
}

func newWatch(nonce string, t *trace) *Watch {
	return &Watch{nonce: nonce, trace: t, used: map[string]bool{}, asked: map[ID]bool{}, ended: map[ID]bool{}, guests: map[ID]bool{}, bound: StrayBound, quit: make(chan struct{}), done: make(chan struct{})}
}

func (w *Watch) run() {
	defer close(w.done)
	defer func() { _ = recover() }() // a watch that breaks never takes the desk with it
	w.asking = make(chan struct{})
	go func() { // beside the watch: a slow answer holds up neither a reading nor the stop
		defer close(w.asking)
		defer func() { _ = recover() }()
		id := knownAdopter()
		w.mu.Lock()
		w.adopter = id
		w.mu.Unlock()
	}()
	tick := time.NewTicker(watchEvery)
	defer tick.Stop()
	for {
		_, _ = w.look()
		w.save(false)
		select {
		case <-w.quit:
			return
		case <-tick.C:
		}
	}
}

func stillStarted(pid int, start string) bool {
	now, gone, err := deskkit.ProcessStart(pid)
	return cellcadence.JudgeProcess(start, cellcadence.ProcessProbe{Start: now, Gone: gone, Err: err}) == cellcadence.ProcessSame
}

// departed is proof that a process is gone or its pid is another's now. A start time that cannot
// be read proves neither.
func departed(pid int, start string) bool {
	now, gone, err := deskkit.ProcessStart(pid)
	return cellcadence.JudgeProcess(start, cellcadence.ProcessProbe{Start: now, Gone: gone, Err: err}).Departed()
}

// look takes one process table and learns from it.
func (w *Watch) look() (map[int]row, error) {
	table, err := processTable()
	if err != nil {
		return nil, err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.trace.observe(table, time.Now(), stillStarted)
	for pid, r := range table {
		if !isTmux(r.name) || r.uid != os.Geteuid() || r.zombie {
			continue
		}
		if _, ours := w.trace.seen[pid]; ours {
			continue
		}
		id := r.id()
		if w.asked[id] {
			continue
		}
		f, gone := settledFacts(pid, r.start)
		if gone {
			continue
		}
		w.asked[id] = true
		if carriesRun(f.env, w.nonce) && f.env[EnvOutlivesDesk] == "" {
			continue
		}
		w.used[tmuxSocket(f, os.Geteuid())] = true
	}
	return table, nil
}

// settledFacts reads a process that may be just starting or ending: for a moment it has neither
// arguments nor environment to read, which is not the same as one that keeps them back.
func settledFacts(pid int, start string) (f facts, gone bool) {
	for range 200 {
		if f = readFacts(pid); len(f.args) > 0 && f.envRead {
			break
		}
		if departed(pid, start) {
			return f, true
		}
		time.Sleep(time.Millisecond)
	}
	return f, false
}

// readSockets and readFacts are what asks the system; a test puts answers of its own in their place.
var (
	readSockets = listeners
	readFacts   = processFacts
)

// batch is what one round of signals reads only once: what each process says about itself and where
// it accepts connections. A process that is new, or runs another program now, is read when it
// appears, so a decision made again inside a batch is about the processes of that moment.
type batch struct {
	facts   map[ID]named
	sockets map[ID]string
}

type named struct {
	name string
	facts
}

func newBatch() *batch { return &batch{facts: map[ID]named{}, sockets: map[ID]string{}} }

// decide reads the process table, and what is not yet known in b, and decides.
func (w *Watch) decide(b *batch, protect []int) (stop []row, left []Left, err error) {
	table, err := w.look()
	if err != nil {
		return nil, nil, err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	uid := os.Geteuid()
	s := scene{nonce: w.nonce, table: table, facts: map[int]facts{}, seen: w.trace.seen, self: os.Getpid(), uid: uid,
		protect: protect, used: w.used, ownTmux: w.ownTmux, ownScreen: w.ownScreen, ownZellij: w.ownZellij, ended: w.ended, guests: w.guests, adopter: w.adopter, taskLive: taskLive,
		defaultSocket: tmuxSocket(facts{envRead: true, args: []string{"tmux"}, env: map[string]string{"TMUX_TMPDIR": os.Getenv("TMUX_TMPDIR")}}, uid)}
	for pid, r := range table {
		if r.uid != uid || r.zombie {
			continue
		}
		f, ok := b.facts[r.id()]
		if !ok || f.name != r.name {
			f = named{r.name, processFacts(pid)}
			b.facts[r.id()] = f
			delete(b.sockets, r.id())
		}
		s.facts[pid] = f.facts
	}
	s.listens = func(pids []int) map[int]string {
		var ask []int
		for _, pid := range pids {
			if _, ok := b.sockets[table[pid].id()]; !ok {
				ask = append(ask, pid)
			}
		}
		if len(ask) > 0 {
			for pid, where := range readSockets(ask, w.nonce) {
				if where == socketsUnknown && departed(pid, table[pid].start) {
					where = "" // it has ended meanwhile, as each short command of a loop does
				}
				b.sockets[table[pid].id()] = where
			}
		}
		out := map[int]string{}
		for _, pid := range pids {
			out[pid] = b.sockets[table[pid].id()]
		}
		return out
	}
	stop, left, ok := s.decide()
	if !ok {
		return nil, nil, errors.New("the process list was incomplete")
	}
	if w.agreed != nil {
		for _, r := range stop { // hosts come before what they host
			if _, told := w.agreed[r.id()]; told {
				continue
			}
			yes, no := false, false
			for _, above := range append([]ID{table[r.parent].id()}, w.trace.seen[r.pid].Via...) {
				ok, told := w.agreed[above]
				yes, no = yes || ok, no || told && !ok
			}
			if yes && !no {
				w.agreed[r.id()] = true
			}
		}
	}
	for _, l := range left {
		if l.guest {
			w.guests[ID{l.PID, l.Start}] = true
		}
	}
	return stop, left, nil
}

// taskLive reports whether the supervisor of the managed task a process carries still holds its
// lock. What cannot be asked counts as live.
func taskLive(f facts) bool {
	id, root := f.env[EnvScratchID], f.env[envScratchRoot]
	if !filepath.IsAbs(root) || id != filepath.Base(id) || id == ".." || id == "." {
		return true
	}
	busy, err := cellcadence.Probe(filepath.Join(root, id))
	return err != nil || busy
}

// Report is what StopStrays did.
type Report struct {
	Stopped int
	Left    []Left // the run's own, still running, topmost of each tree only
	Err     error  // the processes could not be checked
	all     []Left // Left with what is beneath each
}

// ErrUnusable is in a report's Err when a kept file can never be read: nothing is lost with it.
var ErrUnusable = errors.New("it cannot be used")

// ErrRunGone is what ours answers when the run a kept file is about has left no record.
var ErrRunGone = errors.New("its run can no longer be checked")

// Holds reports that something of the run may still be using its scratch.
func (r Report) Holds() bool {
	return r.Err != nil || slices.ContainsFunc(r.Left, Left.Holds)
}

// Only is the report with what still runs and keep, when given, says yes to. What was beneath
// something that goes is seen again.
func (r Report) Only(keep func(Left) bool) Report {
	if r.all == nil {
		r.all = r.Left
	}
	r.all = slices.DeleteFunc(slices.Clone(r.all), func(l Left) bool { return departed(l.PID, l.Start) || keep != nil && !keep(l) })
	r.Left = topmost(r.all)
	return r
}

// Names lists every process the report accounts for, those beneath another included.
func (r Report) Names() []ID {
	var out []ID
	for _, l := range append(slices.Clone(r.Left), r.all...) {
		out = append(out, ID{l.PID, l.Start})
	}
	return out
}

// Lines words the report for a person, one plain line a process, and a count where they are many.
func (r Report) Lines() []string { return r.lines(5) }

// AllLines leaves none out.
func (r Report) AllLines() []string { return r.lines(len(r.Left)) }

func (r Report) lines(most int) []string {
	var out []string
	for i, l := range r.Left {
		if i == most {
			out = append(out, fmt.Sprintf("[desk] and %d more left running", len(r.Left)-most))
			break
		}
		out = append(out, fmt.Sprintf("[desk] left running: %q (pid %d), started by this desk: %s", l.Name, l.PID, l.Why))
	}
	if r.Err != nil {
		out = append(out, fmt.Sprintf("[desk] could not check what this desk left running: %v", r.Err))
	}
	return out
}

// StopStrays ends the watch and stops what the run left: SIGTERM, StrayGrace, SIGKILL. What a
// process says about itself is read once a round; before each signal the decision is made again on
// a process table at most freshTable old, and the target's start time is read once more after
// that. It returns within StrayBound plus one reading. protect names the live lease holders. slow,
// when given, is called once if this takes longer than a moment.
func (w *Watch) StopStrays(protect func() []int, slow func()) (rep Report) {
	defer func() {
		if broke := recover(); broke != nil { // the desk still has its own end to record
			rep.Err = fmt.Errorf("stopping them broke off: %v", broke)
		}
	}()
	w.once.Do(func() { close(w.quit) })
	<-w.done
	if w.asking != nil {
		select {
		case <-w.asking:
		case <-time.After(probeLimit):
		}
	}
	began := time.Now()
	w.save(true)                // should this process be killed now, the next launch still finds them
	asked := map[ID]time.Time{} // when each was sent SIGTERM
	killed := map[ID]bool{}
	quiet := 0
	var hosted time.Time // when a stray was first held back only by something live in it
	for {
		b := newBatch()
		holders := protect()
		stop, left, err := w.decide(b, holders)
		rep.Err = err
		over := time.Since(began) >= w.bound
		if slow != nil && !over && len(stop) > 0 && time.Since(began) > strayMoment {
			go slow() // a terminal that has stopped its output must not hold this up
			slow = nil
		}
		if err == nil {
			if w.agreed != nil {
				stop = slices.DeleteFunc(stop, func(r row) bool {
					if w.agreed[r.id()] {
						return false
					}
					left = append(left, Left{PID: r.pid, Start: r.start, Name: r.name, Why: "the question did not name it"})
					return true
				})
			}
			rep.Left = left
			waiting := slices.ContainsFunc(left, func(l Left) bool { return l.transient })
			if waiting && hosted.IsZero() {
				hosted = time.Now()
			}
			if len(stop) == 0 && (!waiting || time.Since(hosted) >= straySettle) {
				quiet++
			} else {
				quiet = 0
			}
			w.signalBatch(b, stop, holders, began, asked, killed)
			if over {
				for _, r := range stop {
					why := "no time was left to stop it"
					if _, sent := asked[r.id()]; sent {
						why = "it did not stop"
					}
					rep.Left = append(rep.Left, Left{PID: r.pid, Start: r.start, Name: r.name, Why: why})
				}
			}
		}
		if quiet == 2 || over {
			break
		}
		if quiet == 0 { // the second look at a desk that left nothing follows at once
			time.Sleep(50 * time.Millisecond)
		}
	}
	for id := range asked {
		if departed(id.PID, id.Start) {
			rep.Stopped++
		}
	}
	if len(rep.Left) > 0 {
		rep.all = rep.Left
		rep.Left = topmost(rep.Left)
	}
	// A helper known by name needs no second mention. What killed supervisors left was not mentioned
	// by every caller of StopKept, so there the record waits until a launch has named it.
	if w.path != "" && !rep.Holds() && (w.agreed == nil || len(rep.Left) == 0) {
		_ = os.Remove(w.path)
	}
	return rep
}

// signalBatch sends each of stop the signal it is due.
func (w *Watch) signalBatch(b *batch, stop []row, holders []int, began time.Time, asked map[ID]time.Time, killed map[ID]bool) {
	var proved time.Time
	now := map[ID]bool{}
	for _, r := range stop {
		id := r.id()
		sent, termed := asked[id]
		sig := syscall.SIGTERM
		if termed {
			if killed[id] || time.Since(sent) < StrayGrace {
				continue
			}
			sig = syscall.SIGKILL
		}
		if time.Since(proved) > freshTable {
			if time.Since(began) >= w.bound {
				return
			}
			again, _, err := w.decide(b, holders)
			if err != nil {
				return // decided anew on the next round
			}
			proved = time.Now()
			clear(now)
			for _, a := range again {
				now[a.id()] = true
			}
		}
		if !now[id] || signalWatched(r.pid, r.start, sig) != nil {
			continue
		}
		w.ended[id] = true
		if termed {
			killed[id] = true
		} else {
			asked[id] = time.Now()
		}
	}
}

// signalWatched reads the start time once more. os.Process holds the process itself on Linux (a
// pidfd), so not even an exit after that can redirect the signal.
func signalWatched(pid int, start string, sig syscall.Signal) error {
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	defer func() { _ = p.Release() }()
	if !stillStarted(pid, start) {
		return os.ErrProcessDone
	}
	return p.Signal(sig)
}

// topmost keeps, of each tree that was left, the process at its top.
func topmost(left []Left) []Left {
	table, err := processTable()
	if err != nil {
		return left
	}
	in := map[int]bool{}
	for _, l := range left {
		in[l.PID] = true
	}
	return slices.DeleteFunc(slices.Clone(left), func(l Left) bool {
		r, listed := table[l.PID]
		return !listed || r.zombie || in[r.parent]
	})
}

// kept is the file a supervisor keeps while it lives, so that a launch after it was killed can
// still prove what it left.
type kept struct {
	Nonce  string          `json:"nonce"`
	Boot   string          `json:"boot"`
	Seen   []Seen          `json:"seen"`
	Used   map[string]bool `json:"tmux_used,omitempty"`
	Tmux   string          `json:"own_tmux,omitempty"`
	Screen string          `json:"own_screen,omitempty"`
	Zellij string          `json:"own_zellij,omitempty"`
	// Adopter is where this desk's orphans went. A later launch may be under another one.
	Adopter ID `json:"adopter"`
}

// save writes the watched processes, when they changed: those that have lasted a little while, or
// all of them.
func (w *Watch) save(all bool) {
	if w.path == "" || !all && time.Since(w.wrote) < saveEvery {
		return
	}
	w.mu.Lock()
	k := kept{Nonce: w.nonce, Used: w.used, Tmux: w.ownTmux, Screen: w.ownScreen, Zellij: w.ownZellij, Adopter: w.adopter}
	for pid, s := range w.trace.seen {
		if pid != w.root && (all || time.Since(s.since) >= saveEvery) {
			k.Seen = append(k.Seen, s)
		}
	}
	slices.SortFunc(k.Seen, func(a, b Seen) int { return a.PID - b.PID })
	key, _ := json.Marshal(k)
	w.mu.Unlock()
	if string(key) == w.saved {
		return
	}
	var err error
	if k.Boot, err = bootID(); err != nil {
		return
	}
	b, err := json.Marshal(k)
	if err != nil {
		return
	}
	w.wrote = time.Now()
	tmp, err := os.CreateTemp(filepath.Dir(w.path), filepath.Base(w.path)+".*") // 0600, and never an existing file
	if err != nil {
		return
	}
	_, err = tmp.Write(b)
	if err = errors.Join(err, tmp.Close()); err == nil {
		err = os.Rename(tmp.Name(), w.path)
	}
	if err != nil {
		_ = os.Remove(tmp.Name()) // a full disk leaves part of one
		return
	}
	w.saved = string(key)
}

// openKept is the watch a killed supervisor left in path, taken up again. It is nil when there is
// nothing to take up: no file, or one of an earlier boot. ours is nil for the
// id of a run of the role the file is kept for. With ErrRunGone both are returned: the watch is then
// good for naming what it proves, not for stopping it.
func openKept(path string, ours func(id string) error) (*Watch, error) {
	// A plain file and nothing else, as cellcadence.Probe takes a lock: no link is followed, and a
	// pipe put in its place is not waited on.
	st, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file: %w", filepath.Base(path), ErrUnusable)
	}
	f, err := os.OpenFile(path, os.O_RDONLY|keptOpenFlags, 0)
	if err != nil {
		return nil, err
	}
	if opened, err := f.Stat(); err != nil || !os.SameFile(st, opened) {
		_ = f.Close()
		return nil, fmt.Errorf("%s changed while it was opened", filepath.Base(path))
	}
	b, err := io.ReadAll(io.LimitReader(f, keptLimit+1))
	_ = f.Close()
	if err != nil {
		return nil, err
	}
	if len(b) > keptLimit {
		return nil, fmt.Errorf("%s is larger than any supervisor writes: %w", filepath.Base(path), ErrUnusable)
	}
	var k kept
	if err := json.Unmarshal(b, &k); err != nil || k.Nonce == "" {
		return nil, fmt.Errorf("%s is damaged: %w", filepath.Base(path), ErrUnusable)
	}
	if boot, err := bootID(); err != nil || boot != k.Boot {
		return nil, err
	}
	checked := ours(k.Nonce)
	if checked != nil {
		checked = fmt.Errorf("%s: %w", filepath.Base(path), checked)
		if !errors.Is(checked, ErrRunGone) {
			return nil, checked
		}
	}
	t := newTrace(0, "")
	delete(t.seen, 0)
	for _, s := range k.Seen {
		t.seen[s.PID] = s
	}
	w := newWatch(k.Nonce, t)
	for socket := range k.Used {
		w.used[socket] = true
	}
	w.ownTmux, w.ownScreen, w.ownZellij = k.Tmux, k.Screen, k.Zellij
	w.adopter = k.Adopter
	close(w.done) // it is never run: whoever opened it looks when it needs to
	return w, checked
}

// KeptStrays lists, as orphans of role, the processes a killed supervisor watched and left in
// path: same pid, same start time, same boot, and nothing live in or beside them. The report holds
// the run's other processes, which a stop would leave, or why nothing could be told. The caller has
// established that no supervisor holds the role.
func KeptStrays(path, role string, ours func(id string) error, protect []int) ([]Marked, Report) {
	w, err := openKept(path, ours)
	if w == nil {
		return nil, Report{Err: err}
	}
	if err != nil {
		return nil, w.unchecked(err)
	}
	stop, left, err := w.decide(newBatch(), protect)
	// On a busy host a process can end between being read and its child being read.
	for try := 0; err != nil && try < 10; try++ {
		time.Sleep(20 * time.Millisecond)
		stop, left, err = w.decide(newBatch(), protect)
	}
	if err != nil {
		return nil, Report{Err: err}
	}
	all := map[int]process{}
	if len(stop) > 0 {
		all, _ = inventoryAll()
	}
	var out []Marked
	for _, r := range stop {
		if departed(r.pid, r.start) {
			continue
		}
		m := Marked{PID: r.pid, Parent: r.parent, Identity: all[r.pid].identity, Start: r.start, Role: role, Orphan: true, Watched: true}
		if m.Identity == "" { // ps lists no process with a blank name, and may not run at all
			m.Identity = "(named " + r.name + ")" // quoted where it is printed
		}
		out = append(out, m)
	}
	return out, Report{Left: topmost(left), all: left}
}

// KeptRun is the id of the run that path is about, or "" when that cannot be read.
func KeptRun(path string) (id string) {
	_, _ = openKept(path, func(run string) error { id = run; return nil })
	return id
}

var errOtherRun = errors.New("it is about another run")

// KeptHolds says what of the run id still runs, by the record its supervisor kept in path: "" for
// nothing, or when path is about another run. A helper known by name and one that is marked to
// outlive its desk do not count, as at a desk's own end. An error is could-not-check.
func KeptHolds(path, id string, protect []int) (string, error) {
	strays, rep := KeptStrays(path, "", func(run string) error {
		if run != id {
			return errOtherRun
		}
		return nil
	}, protect)
	if errors.Is(rep.Err, errOtherRun) {
		return "", nil
	}
	if rep.Err != nil {
		return "", rep.Err
	}
	for _, l := range rep.Left {
		if l.Holds() {
			return fmt.Sprintf("pid %d (%q)", l.PID, l.Name), nil
		}
	}
	for _, m := range strays {
		return fmt.Sprintf("pid %d (%q)", m.PID, m.Identity), nil
	}
	return "", nil
}

// unchecked names each process of a run that can no longer be checked, without more than the same
// pid, start time and boot to go by.
func (w *Watch) unchecked(err error) Report {
	rep := Report{Err: err}
	table, tableErr := processTable()
	if tableErr != nil {
		rep.Err = tableErr
		return rep
	}
	for _, s := range w.trace.seen {
		if r := table[s.PID]; r.start == s.Start && !r.zombie && processFacts(s.PID).env[EnvOutlivesDesk] == "" {
			rep.all = append(rep.all, Left{PID: s.PID, Start: s.Start, Name: r.name, Why: "its run can no longer be checked, so it is not stopped"})
		}
	}
	slices.SortFunc(rep.all, func(a, b Left) int { return a.PID - b.PID })
	rep.Left = rep.all
	return rep
}

// StopKept stops what KeptStrays lists, as a living supervisor would: one watch follows it from
// beginning to end, so the command of a loop that has just been stopped is still known. It signals only
// the agreed ones and what they start meanwhile. One that is there as false is left with what it
// starts, and so is any that agreed does not know. The file goes when nothing at all is left.
func StopKept(path string, ours func(id string) error, agreed map[ID]bool, protect func() []int) Report {
	w, err := openKept(path, ours)
	if w == nil || err != nil {
		return Report{Err: err}
	}
	if w.path, w.agreed = path, maps.Clone(agreed); w.agreed == nil {
		w.agreed = map[ID]bool{}
	}
	return w.StopStrays(protect, nil)
}

// probeLimit bounds the question who takes in orphans. Without an answer by then it is not known.
const probeLimit = time.Second

// knownAdopter asks once for the life of this process: each question leaves the adopter a process
// to collect, and some never do.
var knownAdopter = sync.OnceValue(findAdopter)

// findAdopter finds out who takes in an orphan here: it makes one and looks. On Linux that is pid 1
// or the nearest process above that asked for it, such as a user's service manager or a container's
// own init; nothing lists which process did. The zero ID is "not known", and then only pid 1 counts.
//
// The orphan waits for a pipe this process holds. It therefore runs, and its pid is its own, for as
// long as it is looked at, and it ends by itself when the pipe is closed. It is never signalled.
func findAdopter() ID {
	hold, release, err := os.Pipe()
	if err != nil {
		return ID{}
	}
	defer func() { _ = release.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), probeLimit)
	defer cancel()
	cmd := adopterProbe(ctx, hold)
	out, err := cmd.Output()
	_ = hold.Close()
	pid := atoi(strings.TrimSpace(string(out)))
	if err != nil || pid <= 1 {
		return ID{}
	}
	for ; ctx.Err() == nil; time.Sleep(time.Millisecond) {
		table, err := processTable()
		if err != nil {
			return ID{}
		}
		r, ok := table[pid]
		if !ok || r.zombie || r.group != cmd.Process.Pid {
			return ID{}
		}
		if r.parent != cmd.Process.Pid {
			return table[r.parent].id()
		}
	}
	return ID{}
}

func adopterProbe(ctx context.Context, hold *os.File) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", "(read -r end) <&3 >/dev/null 2>&1 & echo $!")
	cmd.Env = []string{"PATH=/usr/bin:/bin"}
	cmd.Dir = "/" // in a folder of an earlier desk it would count as one that still uses it
	cmd.ExtraFiles = []*os.File{hold}
	cmd.WaitDelay = probeLimit
	ownGroup(cmd)
	return cmd
}

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }
