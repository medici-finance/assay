package cellstop

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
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

	ended map[ID]bool // signalled by this stop
	bound time.Duration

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
	return &Watch{nonce: nonce, trace: t, used: map[string]bool{}, asked: map[ID]bool{}, ended: map[ID]bool{}, bound: StrayBound, quit: make(chan struct{}), done: make(chan struct{})}
}

func (w *Watch) run() {
	defer close(w.done)
	defer func() { _ = recover() }() // a watch that breaks never takes the desk with it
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
		f := processFacts(pid)
		if len(f.args) == 0 && !stillStarted(pid, r.start) {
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
		protect: protect, used: w.used, ownTmux: w.ownTmux, ownScreen: w.ownScreen, ownZellij: w.ownZellij, ended: w.ended, taskLive: taskLive,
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
			for pid, where := range listeners(ask, w.nonce) {
				if where == socketsUnknown && !stillStarted(pid, table[pid].start) {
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
}

// Holds reports that something of the run may still be using its scratch.
func (r Report) Holds() bool {
	return r.Err != nil || slices.ContainsFunc(r.Left, Left.Holds)
}

// StillRunning is the report without what has ended since.
func (r Report) StillRunning() Report {
	r.Left = slices.DeleteFunc(slices.Clone(r.Left), func(l Left) bool { return !stillStarted(l.PID, l.Start) })
	return r
}

// Lines words the report for a person, one plain line a process.
func (r Report) Lines() []string {
	const most = 5
	var out []string
	for i, l := range r.Left {
		if i == most {
			out = append(out, fmt.Sprintf("[desk] and %d more left running", len(r.Left)-most))
			break
		}
		out = append(out, fmt.Sprintf("[desk] left running: %s (pid %d), started by this desk: %s", l.Name, l.PID, l.Why))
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
func (w *Watch) StopStrays(protect func() []int, slow func()) Report {
	w.once.Do(func() { close(w.quit) })
	<-w.done
	began := time.Now()
	w.save(true)                // should this process be killed now, the next launch still finds them
	asked := map[ID]time.Time{} // when each was sent SIGTERM
	killed := map[ID]bool{}
	var rep Report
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
		if !stillStarted(id.PID, id.Start) {
			rep.Stopped++
		}
	}
	if len(rep.Left) > 0 {
		rep.Left = w.topmost(rep.Left)
	}
	if w.path != "" && len(rep.Left) == 0 && rep.Err == nil {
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
func (w *Watch) topmost(left []Left) []Left {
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
}

// save writes the watched processes, when they changed: those that have lasted a little while, or
// all of them.
func (w *Watch) save(all bool) {
	if w.path == "" || !all && time.Since(w.wrote) < saveEvery {
		return
	}
	w.mu.Lock()
	k := kept{Nonce: w.nonce, Used: w.used, Tmux: w.ownTmux, Screen: w.ownScreen, Zellij: w.ownZellij}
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
	tmp := w.path + "." + strconv.Itoa(os.Getpid())
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		_ = os.Remove(tmp) // a full disk leaves part of one
		return
	}
	if err := os.Rename(tmp, w.path); err != nil {
		_ = os.Remove(tmp)
		return
	}
	w.saved = string(key)
}

// openKept is the watch a killed supervisor left in path, taken up again. It is nil when there is
// nothing to take up: no file, or one of an earlier boot.
func openKept(path string) (*Watch, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	b, err := io.ReadAll(io.LimitReader(f, keptLimit+1))
	_ = f.Close()
	if err != nil {
		return nil, err
	}
	if len(b) > keptLimit {
		return nil, fmt.Errorf("%s is larger than any supervisor writes", filepath.Base(path))
	}
	var k kept
	if err := json.Unmarshal(b, &k); err != nil || k.Nonce == "" {
		return nil, fmt.Errorf("%s is unreadable", filepath.Base(path))
	}
	if boot, err := bootID(); err != nil || boot != k.Boot {
		return nil, err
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
	close(w.done) // it is never run: whoever opened it looks when it needs to
	return w, nil
}

// KeptStrays lists, as orphans of role, the processes a killed supervisor watched and left in
// path: same pid, same start time, same boot, and nothing live in or beside them. The caller has
// established that no supervisor holds the role.
func KeptStrays(path, role string, protect []int) ([]Marked, error) {
	w, err := openKept(path)
	if w == nil {
		return nil, err
	}
	stop, _, err := w.decide(newBatch(), protect)
	// On a busy host a process can end between being read and its child being read.
	for try := 0; err != nil && try < 10; try++ {
		time.Sleep(20 * time.Millisecond)
		stop, _, err = w.decide(newBatch(), protect)
	}
	if err != nil {
		return nil, err
	}
	all, _ := inventory() // without it nothing can be described, and nothing is listed
	var out []Marked
	for _, r := range stop {
		if p, ok := all[r.pid]; ok && stillStarted(r.pid, r.start) {
			out = append(out, Marked{PID: r.pid, Parent: p.parent, Identity: p.identity, Start: r.start, Role: role, Orphan: true, Watched: true})
		}
	}
	return out, nil
}

// StopKept stops what KeptStrays lists, as a living supervisor would: one watch follows it from
// beginning to end, so the command of a loop that has just been stopped is still known. The file
// goes when nothing is left.
func StopKept(path string, protect func() []int) Report {
	w, err := openKept(path)
	if w == nil {
		return Report{Err: err}
	}
	w.path = path
	return w.StopStrays(protect, nil)
}
