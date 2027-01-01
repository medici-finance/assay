//go:build darwin || linux

package cellscratch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/cellcadence"
	"github.com/medici-finance/assay/tools/desk/internal/cellstop"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// quietSystem is a process table in which nothing of any task runs: every pid is gone,
// every group empty and no process carries a task id.
func quietSystem(s *Store) {
	s.sys.probe = func(int) cellcadence.ProcessProbe { return cellcadence.ProcessProbe{Gone: true} }
	s.sys.group = func(int) (bool, error) { return true, nil }
	s.sys.holders = func(context.Context) (cellstop.ScratchUse, error) { return cellstop.ScratchUse{}, nil }
	s.sys.boot = func() (string, error) { return "boot-1", nil }
	s.sys.machine = func() string { return "machine-1" }
	s.sys.now = func() string { return "500.000000" }
	s.sys.wallStart = false
}

// inUse is a listing in which pid 55 belongs to the task or uses its files.
func inUse(id string) cellstop.ScratchUse {
	return cellstop.ScratchUse{Users: map[string][]cellstop.ScratchUser{id: {{PID: 55, Program: "loop"}}}}
}

const (
	deadSupervisor = 4001
	deadChild      = 4002
)

// deadDesk leaves what a killed desk leaves: a "running" record, a free lease and the
// identities of a supervisor and child that no longer run.
func deadDesk(t *testing.T, s *Store) *Run {
	t.Helper()
	r := scratchRun(t, s)
	must(t, r.Started(deadChild))
	writeProcesses(t, s, processes{Schema: processesSchema, ID: r.Record.ID, Boot: "boot-1", Machine: "machine-1", PIDSpace: pidSpace(),
		Supervisor: deadSupervisor, SupervisorStart: "100.000001", Child: deadChild, ChildStart: "100.000002", Git: gitSettingsOf([]string{"GIT_CONFIG_NOSYSTEM=1"})})
	must(t, r.Close())
	return r
}

func writeProcesses(t *testing.T, s *Store, p processes) {
	t.Helper()
	b, err := json.Marshal(p)
	must(t, err)
	must(t, s.atomic(processesName(p.ID), b))
}

// passGrace moves a recognised desk's recognition d further into the past.
func passGrace(t *testing.T, s *Store, r *Run, d time.Duration) {
	t.Helper()
	rec, err := s.record(r.Record.ID)
	must(t, err)
	if rec.State != "recovered" {
		t.Fatalf("task was not recognised as ended: %+v", rec)
	}
	rec.Created, rec.Finished = rec.Created.Add(-d), rec.Finished.Add(-d)
	must(t, s.save(rec))
}

func rowOf(t *testing.T, s *Store, r *Run, apply bool) Entry {
	t.Helper()
	return rowsByID(sweep(t, s, DefaultPolicy(), apply))[r.Record.ID]
}

func rootSnapshot(t *testing.T, root string) string {
	t.Helper()
	var b strings.Builder
	must(t, filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || strings.Contains(d.Name(), ".lock") {
			return err
		}
		st, err := d.Info()
		if err != nil || d.IsDir() && p == root {
			return err // the root's own time moves with its lock files
		}
		fmt.Fprintln(&b, p, st.Size(), st.Mode(), st.ModTime().UnixNano())
		return nil
	}))
	return b.String()
}

// TestScratchDeskFixture is a desk as its own process: a supervisor that holds the lease
// and a child in its own process group carrying the task's id.
func TestScratchDeskFixture(t *testing.T) {
	root := os.Getenv("SCRATCH_DESK_FIXTURE")
	if root == "" {
		return
	}
	if root == "child" {
		time.Sleep(time.Minute)
		os.Exit(0)
	}
	s, err := Open(root)
	if err != nil {
		os.Exit(91)
	}
	r, err := s.Begin("session", "review-desk", "revision")
	if err != nil {
		os.Exit(92)
	}
	child := exec.Command(os.Args[0], "-test.run=^TestScratchDeskFixture$")
	child.Env = append(os.Environ(), "SCRATCH_DESK_FIXTURE=child", cellstop.EnvScratchID+"="+r.Record.ID)
	child.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if child.Start() != nil || r.Started(child.Process.Pid) != nil {
		os.Exit(93)
	}
	if os.WriteFile(filepath.Join(r.Work(), "notes.txt"), []byte("unfinished"), 0600) != nil {
		os.Exit(94)
	}
	fmt.Println(r.Record.ID, child.Process.Pid)
	time.Sleep(time.Minute)
	os.Exit(0)
}

// A desk killed with its child by SIGKILL is recognised from the real process table, its
// work waits out the grace and then goes. While only its supervisor is dead it is kept.
//
// regression: #5353
func TestScratchKilledDesk(t *testing.T) {
	s := scratchStore(t)
	s.sys = liveSystem()
	cmd := exec.Command(os.Args[0], "-test.run=^TestScratchDeskFixture$")
	cmd.Env = append(os.Environ(), "SCRATCH_DESK_FIXTURE="+s.Path)
	out, err := cmd.StdoutPipe()
	must(t, err)
	must(t, cmd.Start())
	var id string
	var child int
	if _, err := fmt.Fscan(out, &id, &child); err != nil {
		t.Fatal(err)
	}
	killed := false
	defer func() {
		if !killed {
			_ = cmd.Process.Kill()
			_ = syscall.Kill(child, syscall.SIGKILL)
			_ = cmd.Wait()
		}
	}()
	r := &Run{Store: s, Record: Record{ID: id}}
	if row := rowOf(t, s, r, true); row.Reason != "live or unavailable execution lease" {
		t.Fatalf("live desk: %+v", row)
	}
	must(t, cmd.Process.Kill())
	_ = cmd.Wait()
	if row := rowOf(t, s, r, true); row.Action != "keep" || !strings.Contains(row.Reason, "still running") {
		t.Fatalf("a child outlived its supervisor and the desk was not kept for it: %+v", row)
	}
	must(t, syscall.Kill(child, syscall.SIGKILL))
	killed = true
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if _, gone, _ := deskkit.ProcessStart(child); gone {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("killed child still running")
		}
	}
	if row := rowOf(t, s, r, true); row.Action != "keep" || !strings.Contains(row.Reason, "work kept until") {
		t.Fatalf("dead desk not recognised, or taken inside its grace: %+v", row)
	}
	passGrace(t, s, r, HandoffGrace-time.Minute)
	if row := rowOf(t, s, r, true); row.Action != "keep" || !exists(t, filepath.Join(r.Work(), "notes.txt")) {
		t.Fatalf("work taken inside its grace: %+v", row)
	}
	passGrace(t, s, r, 2*time.Minute)
	if row := rowOf(t, s, r, true); row.Action != "reclaim-work" || exists(t, filepath.Join(r.Work(), "notes.txt")) {
		t.Fatalf("work kept past its grace: %+v", row)
	}
	if !exists(t, filepath.Join(s.Path, id, "record.json")) {
		t.Fatal("record lost")
	}
	if row := rowOf(t, s, r, true); row.Action != "keep" || !strings.Contains(row.Reason, "nothing reclaimable is left") {
		t.Fatalf("an emptied task does not say so: %+v", row)
	}
}

// Every way the evidence can point, judged one at a time. A wanted "" is proof that the
// desk ended; anything else is part of the reason the task is kept with.
//
// regression: #5353
func TestScratchEndedEvidence(t *testing.T) {
	alive := func(start string) func(int) cellcadence.ProcessProbe {
		return func(int) cellcadence.ProcessProbe { return cellcadence.ProcessProbe{Start: start} }
	}
	busy := func(int) (bool, error) { return false, nil }
	only := func(pid int, p cellcadence.ProcessProbe) func(int) cellcadence.ProcessProbe {
		return func(got int) cellcadence.ProcessProbe {
			if got == pid {
				return p
			}
			return cellcadence.ProcessProbe{Gone: true}
		}
	}
	stray := func(start string) func(s *Store, r *Run) {
		return func(s *Store, r *Run) {
			s.sys.holders = func(context.Context) (cellstop.ScratchUse, error) {
				return cellstop.ScratchUse{Hidden: 9, Strays: []cellstop.ScratchUser{{PID: 77, Program: "/bin/bash", Start: start}}}, nil
			}
		}
	}
	legacy := func(s *Store, r *Run) { must(t, s.root.Remove(processesName(r.Record.ID))) }
	near := func(start, at string) func(s *Store, r *Run) {
		return func(s *Store, r *Run) {
			p, err := s.readProcesses(r.Record.ID)
			must(t, err)
			p.Worktree = "/w/role"
			writeProcesses(t, s, *p)
			s.sys.holders = func(context.Context) (cellstop.ScratchUse, error) {
				return cellstop.ScratchUse{Others: []cellstop.ScratchPlace{{ScratchUser: cellstop.ScratchUser{PID: 78, Program: "loop", Start: start}, Paths: []string{"/usr/lib/x", at}}}}, nil
			}
		}
	}
	// old is a task of an earlier cellctl on Linux and a hidden process begun age before it.
	old := func(age time.Duration) func(s *Store, r *Run) {
		return func(s *Store, r *Run) {
			legacy(s, r)
			s.sys.startedAt = func(string) (time.Time, bool) { return r.Record.Created.Add(-age), age > 0 }
			stray("7")(s, r)
		}
	}
	for _, c := range []struct {
		name string
		set  func(s *Store, r *Run)
		want string
	}{
		{"everything gone", func(*Store, *Run) {}, ""},
		{"both pids reused", func(s *Store, _ *Run) { s.sys.probe, s.sys.group = alive("999.000000"), busy }, ""},
		{"supervisor alive", func(s *Store, _ *Run) {
			s.sys.probe = only(deadSupervisor, cellcadence.ProcessProbe{Start: "100.000001"})
		}, "supervisor, pid 4001, is still running"},
		{"supervisor unreadable", func(s *Store, _ *Run) {
			s.sys.probe = only(deadSupervisor, cellcadence.ProcessProbe{Err: errors.New("denied")})
		}, "could-not-check: pid 4001"},
		{"child alive", func(s *Store, _ *Run) {
			s.sys.probe, s.sys.group = only(deadChild, cellcadence.ProcessProbe{Start: "100.000002"}), busy
		}, "child, pid 4002, is still running"},
		{"child gone, its group alive", func(s *Store, _ *Run) { s.sys.group = busy }, "still running in its process group"},
		{"group unreadable", func(s *Store, _ *Run) {
			s.sys.group = func(int) (bool, error) { return false, errors.New("denied") }
		}, "could-not-check: process group"},
		{"child outside the group", func(s *Store, r *Run) {
			s.sys.holders = func(context.Context) (cellstop.ScratchUse, error) {
				return inUse(r.Record.ID), nil
			}
		}, "still belongs to it or uses its files: pid 55 (\"loop\")"},
		{"process list unreadable", func(s *Store, _ *Run) {
			s.sys.holders = func(context.Context) (cellstop.ScratchUse, error) { return cellstop.ScratchUse{}, errors.New("denied") }
		}, "could-not-check: the process list"},
		{"hidden leftover from its life", stray("200.000000"), "pid 77 (\"/bin/bash\")"},
		{"hidden leftover of unknown age", stray(""), "pid 77 (\"/bin/bash\")"},
		{"hidden leftover, however old the desk", func(s *Store, r *Run) {
			rec, err := s.record(r.Record.ID)
			must(t, err)
			rec.Created = rec.Created.Add(-1000 * 24 * time.Hour)
			must(t, s.save(rec))
			stray("200.000000")(s, r)
		}, "pid 77 (\"/bin/bash\")"},
		{"hidden leftover from before it", stray("99.000000"), ""},
		{"restarted since, pids reused", func(s *Store, _ *Run) {
			s.sys.boot = func() (string, error) { return "boot-2", nil }
			s.sys.probe, s.sys.group = alive("100.000001"), busy
		}, ""},
		{"another boot of another machine", func(s *Store, _ *Run) {
			s.sys.boot = func() (string, error) { return "boot-2", nil }
			s.sys.machine = func() string { return "machine-2" }
		}, "not proved to be this machine's"},
		{"another boot of a machine without identity", func(s *Store, _ *Run) {
			s.sys.boot = func() (string, error) { return "boot-2", nil }
			s.sys.machine = func() string { return "" }
		}, "not proved to be this machine's"},
		{"another boot in another process namespace", func(s *Store, _ *Run) {
			s.sys.boot = func() (string, error) { return "boot-2", nil }
			s.sys.pidSpace = func() string { return pidSpace() + "0" }
		}, "processes cannot be seen from here"},
		{"lease removed", func(s *Store, r *Run) {
			must(t, s.root.Remove(r.Record.ID+"/owner.lock"))
		}, "its execution lease is missing"},
		{"pathless process in the desk's worktree", near("200.000000", "/w/role/sub"), "pid 78 (\"loop\")"},
		{"such a process of unknown age", near("", "/w/role"), "pid 78 (\"loop\")"},
		{"such a process from before the desk", near("99.000000", "/w/role"), ""},
		{"such a process elsewhere", near("200.000000", "/w/role2"), ""},
		{"earlier cellctl, hidden process days older", old(48 * time.Hour), ""},
		{"earlier cellctl, hidden process hours older", old(5 * time.Hour), "pid 77 (\"/bin/bash\")"},
		{"earlier cellctl, hidden process of unknown age", old(0), "pid 77 (\"/bin/bash\")"},
		{"boot unreadable proves nothing", func(s *Store, _ *Run) {
			s.sys.boot = func() (string, error) { return "", errors.New("denied") }
		}, "could-not-check: this machine's boot"},
		{"other system, other boot", func(s *Store, _ *Run) {
			s.sys.pidSpace = func() string { return "elsewhere" }
			s.sys.boot = func() (string, error) { return "boot-2", nil }
		}, "processes cannot be seen from here"},
		{"process record damaged", func(s *Store, r *Run) {
			must(t, s.atomic(processesName(r.Record.ID), []byte("{")))
		}, "could-not-check: its process record is unreadable"},
		{"legacy record, group empty", legacy, ""},
		{"legacy record, pid in use", func(s *Store, r *Run) {
			legacy(s, r)
			s.sys.probe, s.sys.group = alive("999.000000"), busy
		}, "no start time was recorded"},
		{"legacy record, pid of a later process", func(s *Store, r *Run) {
			legacy(s, r)
			s.sys.wallStart = true
			s.sys.probe, s.sys.group = alive(strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10)+".000000"), busy
		}, ""},
		{"legacy record, pid of an earlier process", func(s *Store, r *Run) {
			legacy(s, r)
			s.sys.wallStart = true
			s.sys.probe, s.sys.group = alive(strconv.FormatInt(time.Now().Unix(), 10)+".000000"), busy
		}, "no start time was recorded"},
		{"no child recorded", func(s *Store, r *Run) {
			legacy(s, r)
			rec, err := s.record(r.Record.ID)
			must(t, err)
			rec.ChildGroup = 0
			must(t, s.save(rec))
		}, "no child process was recorded"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := scratchStore(t)
			quietSystem(s)
			r := deadDesk(t, s)
			c.set(s, r)
			row := rowOf(t, s, r, true)
			rec, err := s.record(r.Record.ID)
			must(t, err)
			if ended := rec.State == "recovered"; ended != (c.want == "") || row.Action != "keep" || !strings.Contains(row.Reason, c.want) {
				t.Fatalf("state=%s row=%+v, want reason %q", rec.State, row, c.want)
			}
			if !exists(t, filepath.Join(r.Work(), "build")) {
				t.Fatal("work taken by the sweep that recognised it")
			}
		})
	}
}

// A record written by a cellctl from before processes.json reads back unchanged, and a
// new task's record keeps the exact bytes that cellctl accepts.
//
// regression: #5353
func TestScratchRecordStaysReadable(t *testing.T) {
	s := scratchStore(t)
	quietSystem(s)
	r := deadDesk(t, s)
	old := struct {
		Schema     string    `json:"schema"`
		Owner      string    `json:"owner"`
		ID         string    `json:"id"`
		Session    string    `json:"session"`
		Task       string    `json:"task"`
		Revision   string    `json:"revision"`
		Created    time.Time `json:"created"`
		Finished   time.Time `json:"finished"`
		State      string    `json:"state"`
		Evidence   string    `json:"evidence"`
		ExitCode   int       `json:"exit_code"`
		ChildGroup int       `json:"child_group"`
		Reaped     bool      `json:"reaped"`
	}{}
	for _, state := range []string{"running", "recovered"} {
		b, err := os.ReadFile(filepath.Join(s.Path, r.Record.ID, "record.json"))
		must(t, err)
		must(t, json.Unmarshal(b, &old))
		again, err := json.Marshal(old)
		must(t, err)
		if string(again) != string(b) || old.State != state {
			t.Fatalf("an earlier cellctl would not accept this record: %s", b)
		}
		sweep(t, s, DefaultPolicy(), true)
	}
}

// Recognition reads no tree, skips live desks and tasks already handed off, and starts
// the grace at once.
//
// regression: #5353
func TestScratchRecogniseEnded(t *testing.T) {
	s := scratchStore(t)
	quietSystem(s)
	dead, acked, live := deadDesk(t, s), deadDesk(t, s), scratchRun(t, s)
	acknowledge(t, acked)
	ids, err := s.RecogniseEnded()
	must(t, err)
	if len(ids) != 1 || ids[0] != dead.Record.ID || s.Traversals() != 0 {
		t.Fatalf("recognised %v with %d tree walks", ids, s.Traversals())
	}
	rec, err := s.record(live.Record.ID)
	if err != nil || rec.State != "running" {
		t.Fatal("live desk recognised as ended", rec, err)
	}
	if ids, err = s.RecogniseEnded(); err != nil || len(ids) != 0 {
		t.Fatal("recognised twice", ids, err)
	}
	// A sweep in progress does the same work: this is then a quiet skip.
	late := deadDesk(t, s)
	held, err := s.lock(maintenanceLockName)
	must(t, err)
	if ids, err = s.RecogniseEnded(); err != nil || len(ids) != 0 {
		t.Fatal("recognition ran beside a sweep", ids, err)
	}
	must(t, held.Close())
	if ids, err = s.RecogniseEnded(); err != nil || len(ids) != 1 || ids[0] != late.Record.ID {
		t.Fatal(ids, err)
	}
}

// A dry run of a dead desk says what an applied sweep would do and writes nothing,
// whether the desk still has to be recognised or is past its grace.
//
// regression: #5353
func TestScratchDeadDeskDryRun(t *testing.T) {
	s := scratchStore(t)
	quietSystem(s)
	r := deadDesk(t, s)
	plantBuild(t, r)
	rec, err := s.record(r.Record.ID)
	must(t, err)
	rec.Created = rec.Created.Add(-DefaultPolicy().MaxAge - time.Hour)
	must(t, s.save(rec))
	before := rootSnapshot(t, s.Path)
	if row := rowOf(t, s, r, false); row.Action != "keep" || !strings.Contains(row.Reason, "an applied sweep records that") {
		t.Fatalf("dry run: %+v", row)
	}
	if after := rootSnapshot(t, s.Path); after != before {
		t.Fatalf("dry run wrote:\n%s\n%s", before, after)
	}
	sweep(t, s, DefaultPolicy(), true)
	passGrace(t, s, r, HandoffGrace+time.Hour)
	before = rootSnapshot(t, s.Path)
	if row := rowOf(t, s, r, false); row.Action != "reclaim-work" {
		t.Fatalf("dry run: %+v", row)
	}
	if after := rootSnapshot(t, s.Path); after != before {
		t.Fatal("dry run wrote")
	}
}

// A process of the dead desk seen only at deletion time still keeps its files.
//
// regression: #5353
func TestScratchLateSurvivor(t *testing.T) {
	s := scratchStore(t)
	quietSystem(s)
	r := deadDesk(t, s)
	sweep(t, s, DefaultPolicy(), true)
	passGrace(t, s, r, HandoffGrace+time.Hour)
	looks := 0
	s.sys.holders = func(context.Context) (cellstop.ScratchUse, error) {
		if looks++; looks == 1 {
			return cellstop.ScratchUse{}, nil
		}
		return inUse(r.Record.ID), nil
	}
	if row := rowOf(t, s, r, true); row.Action != "keep" || !strings.Contains(row.Reason, "pid 55") || !exists(t, filepath.Join(r.Work(), "build")) {
		t.Fatalf("survivor's files taken: %+v", row)
	}
}

// A process that started after the end was recognised is not the desk's: it holds the
// recognised task no longer, while one from before still does. A hand acknowledgment does
// not take the files from under a process either.
//
// regression: #5353
func TestScratchRecognisedMoment(t *testing.T) {
	s := scratchStore(t)
	quietSystem(s)
	r := deadDesk(t, s)
	sweep(t, s, DefaultPolicy(), true)
	passGrace(t, s, r, HandoffGrace+time.Hour)
	start := "400.000000"
	s.sys.holders = func(context.Context) (cellstop.ScratchUse, error) {
		return cellstop.ScratchUse{Hidden: 1, Strays: []cellstop.ScratchUser{{PID: 77, Program: "/bin/bash", Start: start}}}, nil
	}
	acked := deadDesk(t, s)
	quiet := s.sys.holders
	s.sys.holders = func(context.Context) (cellstop.ScratchUse, error) { return cellstop.ScratchUse{}, nil }
	if _, err := s.RecogniseEnded(); err != nil {
		t.Fatal(err)
	}
	acknowledge(t, acked)
	s.sys.holders = quiet
	for _, run := range []*Run{r, acked} {
		if row := rowOf(t, s, run, false); row.Action != "keep" {
			t.Fatalf("dry run would take a possible leftover's files: %+v", row)
		}
		if row := rowOf(t, s, run, true); row.Action != "keep" || !strings.Contains(row.Reason, "pid 77 (\"/bin/bash\")") || !exists(t, filepath.Join(run.Work(), "build")) {
			t.Fatalf("a possible leftover's files taken: %+v", row)
		}
	}
	start = "501.000000"
	for _, run := range []*Run{r, acked} {
		if row := rowOf(t, s, run, true); row.Action == "keep" || exists(t, filepath.Join(run.Work(), "build")) {
			t.Fatalf("held by a process that came later: %+v", row)
		}
	}
}

// Recognising an earlier cellctl's task writes two files. Cut short between them, as by a
// full disk, it is finished by the next sweep.
//
// regression: #5353
func TestScratchHalfRecognised(t *testing.T) {
	s := scratchStore(t)
	quietSystem(s)
	r := deadDesk(t, s)
	writeProcesses(t, s, processes{Schema: processesSchema, ID: r.Record.ID, Boot: "boot-1", Machine: "machine-1", PIDSpace: pidSpace(), Recognised: "500.000000"})
	// No process has pid 0, which is what the kernel answers.
	s.sys.probe = func(pid int) cellcadence.ProcessProbe {
		if pid == 0 {
			return cellcadence.ProcessProbe{Err: errors.New("invalid pid")}
		}
		return cellcadence.ProcessProbe{Gone: true}
	}
	if row := rowOf(t, s, r, true); !strings.Contains(row.Reason, "work kept until") {
		t.Fatalf("stuck half recognised: %+v", row)
	}
}

// Two sweeps started together on a dead desk recognise it once and reclaim it once: the
// second finds the maintenance lease busy or the work already done.
//
// regression: #5353
func TestScratchRacingSweeps(t *testing.T) {
	s := scratchStore(t)
	quietSystem(s)
	r := deadDesk(t, s)
	other, err := Open(s.Path)
	must(t, err)
	defer func() { must(t, other.Close()) }()
	quietSystem(other)
	race := func() (total int64) {
		var wg sync.WaitGroup
		var mu sync.Mutex
		for _, h := range []*Store{s, other} {
			wg.Go(func() {
				rep, err := h.Sweep(DefaultPolicy(), true)
				if err != nil && !errors.Is(err, deskkit.ErrLockBusy) {
					t.Error(err)
				}
				mu.Lock()
				defer mu.Unlock()
				total += rep.Reclaimed
			})
		}
		wg.Wait()
		return total
	}
	if race() != 0 {
		t.Fatal("reclaimed inside the grace")
	}
	passGrace(t, s, r, HandoffGrace+time.Hour)
	if got := race(); got != 1000 || exists(t, filepath.Join(r.Work(), "build")) {
		t.Fatalf("racing sweeps reclaimed %d, want 1000 once", got)
	}
}

// The grace runs from recognition, not from the task's start or age: a desk that began
// years ago and is found dead today still waits.
//
// regression: #5353
func TestScratchGraceFromRecognition(t *testing.T) {
	s := scratchStore(t)
	quietSystem(s)
	r := deadDesk(t, s)
	rec, err := s.record(r.Record.ID)
	must(t, err)
	rec.Created = rec.Created.Add(-10 * 365 * 24 * time.Hour)
	must(t, s.save(rec))
	for range 2 {
		if row, err := s.Sweep(Policy{}, true); err != nil || row.Reclaimed != 0 || !exists(t, filepath.Join(r.Work(), "build")) {
			t.Fatalf("old dead desk taken without its grace: %+v %v", row, err)
		}
	}
}

// A failed record write (a full disk) is reported for that task alone, stops nothing
// else, and the next sweep recognises the desk.
//
// regression: #5353
func TestScratchRecognitionOnFullDisk(t *testing.T) {
	s := scratchStore(t)
	quietSystem(s)
	dead, ready := deadDesk(t, s), finishedOld(t, s, 1)
	s.sys.holders = func(context.Context) (cellstop.ScratchUse, error) {
		// The record cannot be replaced while a directory sits on its name.
		task := filepath.Join(s.Path, dead.Record.ID)
		if !exists(t, task+"/record.saved") {
			must(t, os.Rename(task+"/record.json", task+"/record.saved"))
			must(t, os.Mkdir(task+"/record.json", 0700))
		}
		return cellstop.ScratchUse{}, nil
	}
	rep, err := s.Sweep(DefaultPolicy(), true)
	if err == nil || !rep.Partial || !strings.Contains(err.Error(), dead.Record.ID) {
		t.Fatalf("failed write not named: %v %+v", err, rep)
	}
	if row := rowsByID(rep)[ready.Record.ID]; row.Action != "reclaim-work" || row.Reclaimed == 0 {
		t.Fatalf("a failed write stopped the rest: %+v", row)
	}
	task := filepath.Join(s.Path, dead.Record.ID)
	must(t, os.Remove(task+"/record.json"))
	must(t, os.Rename(task+"/record.saved", task+"/record.json"))
	quietSystem(s)
	sweep(t, s, DefaultPolicy(), true)
	if rec, err := s.record(dead.Record.ID); err != nil || rec.State != "recovered" {
		t.Fatal("not recognised by the next sweep", rec, err)
	}
}

// A dead desk acknowledged by hand is released by the same proof: a reused pid does not
// hold it, a surviving process does and is named.
//
// regression: #5353
func TestScratchAcknowledgedDeadDesk(t *testing.T) {
	s := scratchStore(t)
	quietSystem(s)
	r := deadDesk(t, s)
	acknowledge(t, r)
	s.sys.group = func(int) (bool, error) { return false, nil }
	if row := rowOf(t, s, r, true); row.Action != "keep" || !strings.Contains(row.Reason, "still running in its process group") {
		t.Fatalf("held without its reason: %+v", row)
	}
	s.sys.probe = func(int) cellcadence.ProcessProbe { return cellcadence.ProcessProbe{Start: "999.000000"} }
	if row := rowOf(t, s, r, true); row.Action != "compact" || exists(t, filepath.Join(r.Work(), "build")) {
		t.Fatalf("reused pid held an acknowledged task: %+v", row)
	}
}

// A finished task whose processes are not proved gone says so instead of sharing the
// reason of one inside its wait.
//
// regression: #5353
func TestScratchFinishedUnprovedReason(t *testing.T) {
	s := scratchStore(t)
	quietSystem(s)
	r := finishedOld(t, s, 1)
	rec, err := s.record(r.Record.ID)
	must(t, err)
	rec.Reaped, rec.ChildGroup = false, deadChild
	must(t, s.save(rec))
	s.sys.group = func(int) (bool, error) { return false, nil }
	if row := rowOf(t, s, r, true); row.Action != "keep" || !strings.Contains(row.Reason, "not proved gone: a process is still running") {
		t.Fatalf("row: %+v", row)
	}
	// A hidden leftover that might be anyone's holds a dead desk, never a finished one.
	s.sys.group = func(int) (bool, error) { return true, nil }
	s.sys.holders = func(context.Context) (cellstop.ScratchUse, error) {
		return cellstop.ScratchUse{Hidden: 1, Strays: []cellstop.ScratchUser{{PID: 77, Program: "/bin/bash"}}}, nil
	}
	if row := rowOf(t, s, r, true); row.Action != "reclaim-work" {
		t.Fatalf("row: %+v", row)
	}
	fresh := scratchRun(t, s)
	finish(t, fresh, 1)
	if row := rowOf(t, s, fresh, true); !strings.HasPrefix(row.Reason, "pending evidence handoff; work kept until ") {
		t.Fatalf("row: %+v", row)
	}
}

// One unreadable directory keeps the entry it is in and nothing else. In a task that may
// be reclaimed the sweep opens the directory and reclaims it; in one that may not, and in
// an unverified entry, its mode stays.
//
// regression: #10415
func TestScratchUnreadableDirectory(t *testing.T) {
	modesBind(t)
	s := scratchStore(t)
	quietSystem(s)
	ready, expired, fresh := scratchRun(t, s), finishedOld(t, s, 1), scratchRun(t, s)
	acknowledge(t, ready)
	finish(t, ready, 0)
	finish(t, fresh, 1)
	dead := deadDesk(t, s)
	legacy := filepath.Join(s.Path, "legacy")
	closed := map[string]string{}
	for name, dir := range map[string]string{"expired": expired.Work(), "fresh": fresh.Work(), "dead": dead.Work(), "legacy": legacy} {
		p := filepath.Join(dir, "a", "closed")
		must(t, os.MkdirAll(filepath.Join(p, "inner"), 0700))
		must(t, os.WriteFile(filepath.Join(p, "inner", "f"), []byte("12345678"), 0600))
		must(t, os.Chmod(filepath.Join(p, "inner"), 0))
		must(t, os.Chmod(p, 0))
		closed[name] = p
		t.Cleanup(func() { _ = os.Chmod(p, 0700); _ = os.Chmod(filepath.Join(p, "inner"), 0700) })
	}
	dry, err := s.Sweep(DefaultPolicy(), false)
	if err == nil || !dry.Partial || rowsByID(dry)[ready.Record.ID].Action != "remove" {
		t.Fatalf("dry run: %v %+v", err, dry)
	}
	for name, p := range closed {
		if st, err := os.Lstat(p); err != nil || st.Mode().Perm() != 0 {
			t.Fatal("dry run opened a directory", name, err)
		}
	}
	got, err := s.Sweep(DefaultPolicy(), true)
	if err == nil || !got.Partial || !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("partial sweep reported as clean: %v", err)
	}
	for _, named := range []string{fresh.Record.ID, dead.Record.ID, "legacy"} {
		if !strings.Contains(err.Error(), named) {
			t.Fatalf("%s not named in %v", named, err)
		}
	}
	rows := rowsByID(got)
	if rows[ready.Record.ID].Action != "remove" || rows[expired.Record.ID].Action != "reclaim-work" || exists(t, filepath.Join(expired.Work(), "a")) {
		t.Fatalf("rest of the plan not reclaimed: %+v", got)
	}
	for _, name := range []string{"fresh", "dead", "legacy"} {
		if st, err := os.Lstat(closed[name]); err != nil || st.Mode().Perm() != 0 {
			t.Fatal("directory of a kept entry changed", name, err)
		}
	}
	// The dead desk's clock started although its tree could not be read.
	passGrace(t, s, dead, HandoffGrace+time.Hour)
	if rep, _ := s.Sweep(DefaultPolicy(), true); rowsByID(rep)[dead.Record.ID].Action != "reclaim-work" || exists(t, filepath.Join(dead.Work(), "a")) {
		t.Fatalf("expired dead desk kept for a closed directory: %+v", rep)
	}
}

// A fault of the scratch root itself is no single entry's: nothing is reclaimed.
//
// regression: #10415
func TestScratchRootFaultFailsClosed(t *testing.T) {
	modesBind(t)
	s := scratchStore(t)
	r := scratchRun(t, s)
	acknowledge(t, r)
	finish(t, r, 0)
	closed := filepath.Join(s.Path, "legacy", "closed")
	must(t, os.MkdirAll(filepath.Dir(closed), 0700))
	must(t, os.Mkdir(closed, 0))
	moved := s.Path + ".moved"
	must(t, os.Rename(s.Path, moved))
	must(t, os.Mkdir(s.Path, 0700))
	rep, err := s.Sweep(DefaultPolicy(), true)
	if err == nil || !rep.Partial || rep.Reclaimed != 0 || !exists(t, filepath.Join(moved, r.Record.ID, "work", "build")) {
		t.Fatalf("a replaced root was swept: %v %+v", err, rep)
	}
}

// What a desk's supervisor saw start and still runs holds its task in every state that has not been
// reaped, whatever the process list shows.
func TestScratchWatchedHolds(t *testing.T) {
	s := scratchStore(t)
	quietSystem(s)
	killed, acked, left := deadDesk(t, s), deadDesk(t, s), scratchRun(t, s)
	acknowledge(t, acked)
	must(t, left.Started(deadChild))
	must(t, left.Finish(1, false)) // something was left running
	must(t, left.Close())
	rec, err := s.record(left.Record.ID)
	must(t, err)
	rec.Created, rec.Finished = rec.Created.Add(-2*HandoffGrace), rec.Finished.Add(-2*HandoffGrace)
	must(t, s.save(rec))
	why := "a process that its desk started still runs: pid 7"
	s.Watched(func(Record) string { return why })
	if ids, err := s.RecogniseEnded(); err != nil || len(ids) != 0 {
		t.Fatalf("recognised %v, %v", ids, err)
	}
	for _, r := range []*Run{killed, acked, left} {
		if row := rowOf(t, s, r, true); row.Action != "keep" || !strings.Contains(row.Reason, why) {
			t.Errorf("%+v", row)
		}
	}
	why = ""
	if ids, err := s.RecogniseEnded(); err != nil || len(ids) != 1 {
		t.Fatalf("recognised %v, %v", ids, err)
	}
	for _, r := range []*Run{acked, left} {
		if row := rowOf(t, s, r, false); row.Action == "keep" {
			t.Errorf("held by nothing: %+v", row)
		}
	}
}

// A process chooses its name, and these words reach a terminal and a log.
func TestScratchQuotesPrograms(t *testing.T) {
	if got, want := describe([]cellstop.ScratchUser{{PID: 7, Program: "x\x1b[2J"}}), `pid 7 ("x\x1b[2J")`; got != want {
		t.Errorf("%q, want %q", got, want)
	}
}
