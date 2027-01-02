//go:build darwin || linux

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/medici-finance/assay/gitquiet/goquiet"
	"github.com/medici-finance/assay/tools/desk/internal/cellscratch"
)

// buildImpatientCellctl builds the real cellctl with two durations shortened through a
// build overlay: nothing in the shipped source, and no setting, can shorten them.
func buildImpatientCellctl(t *testing.T) string {
	t.Helper()
	module, err := filepath.Abs(filepath.Join("..", ".."))
	must(t, err)
	dir := t.TempDir()
	replace := map[string]string{}
	for name, edit := range map[string][2]string{
		"cmd/cellctl/scratch_maintain.go": {"var scratchSweepDelay = 10 * time.Minute", "var scratchSweepDelay = 4 * time.Second"},
		"internal/cellscratch/store.go":   {"var HandoffGrace = 24 * time.Hour", "var HandoffGrace = 2 * time.Second"},
	} {
		source := filepath.Join(module, filepath.FromSlash(name))
		b, err := os.ReadFile(source)
		must(t, err)
		if bytes.Count(b, []byte(edit[0])) != 1 {
			t.Fatalf("%s: production default %q not found once", name, edit[0])
		}
		replace[source] = filepath.Join(dir, filepath.Base(name))
		must(t, os.WriteFile(replace[source], bytes.Replace(b, []byte(edit[0]), []byte(edit[1]), 1), 0600))
	}
	b, err := json.Marshal(map[string]any{"Replace": replace})
	must(t, err)
	must(t, os.WriteFile(filepath.Join(dir, "overlay.json"), b, 0600))
	bin := filepath.Join(dir, "cellctl")
	cmd := exec.Command("go", "build", "-overlay", filepath.Join(dir, "overlay.json"), "-o", bin, "./cmd/cellctl")
	cmd.Dir = module
	if out, err := goquiet.Cmd(cmd).CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	return bin
}

type startedDesk struct {
	cmd  *exec.Cmd
	out  *bytes.Buffer
	work string
	id   string
	pgid int
}

// startDesk runs `cellctl desk` until its stub harness has written into its scratch.
func (w *cliWorld) startDesk(t *testing.T, bin, role string) *startedDesk {
	t.Helper()
	ready := filepath.Join(w.root, "ready-"+role)
	d := &startedDesk{cmd: exec.Command(bin, "desk", "example", role, "--model", "stub"), out: &bytes.Buffer{}}
	d.cmd.Env = append(w.baseEnv(), "STUB_READY="+ready)
	d.cmd.Stdout, d.cmd.Stderr = d.out, d.out
	must(t, d.cmd.Start())
	t.Cleanup(func() {
		if d.pgid > 1 {
			_ = syscall.Kill(-d.pgid, syscall.SIGKILL)
		}
		_ = d.cmd.Process.Kill()
		_ = d.cmd.Wait()
	})
	for deadline := time.Now().Add(60 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		if b, err := os.ReadFile(ready); err == nil && strings.HasSuffix(string(b), "\n") {
			if _, err := fmt.Sscan(string(b), &d.pgid, &d.id, &d.work); err != nil {
				t.Fatalf("stub harness: %v %q", err, b)
			}
			return d
		}
		if time.Now().After(deadline) {
			_ = d.cmd.Process.Kill()
			t.Fatalf("desk %s never started its harness", role)
		}
	}
}

// A desk and its child are killed with SIGKILL. Starting another desk of the cell is all
// it takes: no command is typed, the dead desk's work goes, an unpushed repository in it
// stays and is named, and the running desk's files are untouched.
//
// regression: #5353
func TestDeadDeskEndToEnd(t *testing.T) {
	if testing.Short() {
		t.Skip("builds cellctl")
	}
	bin := buildImpatientCellctl(t)
	w := newCLIWorld(t, "CELL_COCKPIT=tmux\nDESKD=0\n")
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Env = append(w.baseEnv(), "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	origin := filepath.Join(w.root, "origin.git")
	git("-C", w.repoDir, "commit", "-q", "--allow-empty", "-m", "one")
	git("-C", w.repoDir, "branch", "-M", "main")
	git("clone", "-q", "--bare", w.repoDir, origin)
	git("-C", w.repoDir, "remote", "add", "origin", origin)
	// The harness fills its temporary directory, starts a helper and waits.
	must(t, os.WriteFile(filepath.Join(w.binDir, "claude"), []byte(`#!/bin/sh
case "$1" in --version) echo '2.1.278 (stub)'; exit 0;; plugin) exit 0;; esac
mkdir -p "$TMPDIR/tmp.AbC"
dd if=/dev/zero of="$TMPDIR/tmp.AbC/big" bs=1000 count=1000 2>/dev/null
git init -q "$TMPDIR/copy" && echo mine >"$TMPDIR/copy/mine"
echo "$$ $ASSAY_SCRATCH_ID $TMPDIR" >"$STUB_READY.tmp" && mv "$STUB_READY.tmp" "$STUB_READY"
sleep 300 &
wait
`), 0700))
	dead := w.startDesk(t, bin, "worker-desk")
	must(t, dead.cmd.Process.Kill())
	must(t, syscall.Kill(-dead.pgid, syscall.SIGKILL))
	_ = dead.cmd.Wait()
	record := filepath.Join(filepath.Dir(dead.work), "record.json")
	state := func() (r cellscratch.Record) {
		b, err := os.ReadFile(record)
		must(t, err)
		must(t, json.Unmarshal(b, &r))
		return r
	}
	if r := state(); r.State != "running" || !scratchExists(t, filepath.Join(dead.work, "tmp.AbC", "big")) {
		t.Fatalf("fixture: a killed desk leaves %+v", r)
	}
	live := w.startDesk(t, bin, "review-desk")
	if b, err := os.ReadFile(filepath.Join(filepath.Dir(live.work), "processes.json")); err != nil || !strings.Contains(string(b), `"worktree":"`+filepath.Join(w.cellDir, "worktrees", "review-desk")) {
		t.Fatalf("the desk's worktree is not recorded: %s %v", b, err)
	}
	if !scratchGone(filepath.Join(dead.work, "tmp.AbC"), 60*time.Second) {
		t.Fatalf("dead desk's work never reclaimed: %+v\n%s", state(), live.out)
	}
	if r := state(); r.State != "recovered" || r.ExitCode != -1 || r.Finished.IsZero() {
		t.Fatalf("record: %+v", r)
	}
	if !scratchExists(t, filepath.Join(dead.work, "copy", "mine")) {
		t.Fatal("unpushed repository taken")
	}
	if !scratchExists(t, filepath.Join(live.work, "tmp.AbC", "big")) {
		t.Fatal("running desk lost its files")
	}
	var log []byte
	want := []string{`"ended_desks":["` + dead.id + `"]`, `"reclaim-work":1`, dead.id + "/work/copy: "}
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		log, _ = os.ReadFile(filepath.Join(w.cellDir, "run", "scratch-maintenance.log"))
		if strings.Contains(string(log), want[2]) {
			break
		}
	}
	for _, s := range want {
		if !strings.Contains(string(log), s) {
			t.Fatalf("maintenance log lacks %s:\n%s", s, log)
		}
	}
	t.Logf("maintenance log:\n%s", log)
}

// Asking servers belongs to a person's sweep alone.
//
// regression: #5353
func TestScratchAskServersFlag(t *testing.T) {
	w := newCLIWorld(t, "")
	for _, kv := range w.baseEnv() {
		k, v, _ := strings.Cut(kv, "=")
		t.Setenv(k, v)
	}
	if code := inproc("scratch", "example", "sweep", "--ask-servers"); code != 0 {
		t.Fatalf("sweep --ask-servers: exit %d", code)
	}
	if code := inproc("scratch", "example", "ack", "--ask-servers", "--id", "x", "--receipt", "y"); code == 0 {
		t.Fatal("ack took --ask-servers")
	}
}

// What a repository in another cell uses is not taken from this one.
//
// regression: #5353
func TestScratchNeighbourCells(t *testing.T) {
	for _, other := range []string{"other", "group/other"} {
		root := t.TempDir()
		c := &Cell{Name: "mine", Dir: filepath.Join(root, "mine"), Root: root, Ref: "mine"}
		mine := filepath.Join(c.Dir, "run", "scratch")
		must(t, os.MkdirAll(filepath.Dir(mine), 0700))
		build, _, _ := plantAbandoned(t, mine)
		user := filepath.Join(root, filepath.FromSlash(other), "run", "scratch", "task-x", "work", "user")
		must(t, os.MkdirAll(filepath.Join(user, ".git", "objects", "info"), 0700))
		must(t, os.WriteFile(filepath.Join(user, ".git", "objects", "info", "alternates"), []byte(build+"\n"), 0600))
		sweep := func() {
			t.Helper()
			s, err := cellscratch.Open(mine)
			must(t, err)
			_, err = c.sweepScratch(s, cellscratch.DefaultPolicy(), true)
			must(t, errors.Join(err, s.Close()))
		}
		if sweep(); !scratchExists(t, build) {
			t.Fatal("took what a repository in", other, "uses")
		}
		must(t, os.RemoveAll(user))
		if sweep(); scratchExists(t, build) {
			t.Fatal("kept with nobody to use it")
		}
	}
}

// A person reads which server is asked before it is, on standard error beside the report.
//
// regression: #5353
func TestScratchAskServersSaysWhom(t *testing.T) {
	w := newCLIWorld(t, "")
	for _, kv := range w.baseEnv() {
		k, v, _ := strings.Cut(kv, "=")
		t.Setenv(k, v)
	}
	for _, k := range []string{"HTTPS_PROXY", "https_proxy", "ALL_PROXY", "all_proxy"} {
		t.Setenv(k, "")
	}
	root := filepath.Join(loadCell("example").Dir, "run", "scratch")
	must(t, os.MkdirAll(root, 0700))
	id := plantDeadDesk(t, root)
	if code := inproc("scratch", "example", "sweep", "--apply"); code != 0 || scratchState(t, root, id) != "recovered" {
		t.Fatalf("exit %d, state %s", code, scratchState(t, root, id))
	}
	record := filepath.Join(root, id, "record.json")
	var rec cellscratch.Record
	b, err := os.ReadFile(record)
	must(t, err)
	must(t, json.Unmarshal(b, &rec))
	rec.Created, rec.Finished = rec.Created.Add(-48*time.Hour), rec.Finished.Add(-48*time.Hour)
	b, err = json.Marshal(rec)
	must(t, err)
	must(t, os.WriteFile(record, b, 0600))
	copy := filepath.Join(root, id, "work", "copy")
	for _, args := range [][]string{
		{"init", "-q", copy},
		{"-C", copy, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "mine"},
		{"-C", copy, "remote", "add", "origin", "https://user:secret@forge.invalid/o/r"},
	} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	// A git that notes each question to a server instead of asking it.
	real, err := exec.LookPath("git")
	must(t, err)
	mark := filepath.Join(w.root, "contacted")
	must(t, os.WriteFile(filepath.Join(w.binDir, "git"), []byte(`#!/bin/sh
case " $* " in
*" ls-remote --quiet "*) echo x >>'`+mark+`'; exit 128 ;;
*) exec '`+real+`' "$@" ;;
esac
`), 0700))
	contacts := func() int {
		b, _ := os.ReadFile(mark)
		_ = os.Remove(mark)
		return bytes.Count(b, []byte("x"))
	}
	said := captureStderrOf(t, func() { inproc("scratch", "example", "sweep", "--ask-servers") })
	if !strings.Contains(said, "[scratch] asking \"https://forge.invalid/o/r\"\n") || strings.Contains(said, "secret") {
		t.Fatalf("said %q", said)
	}

	if n := contacts(); n != 1 {
		t.Fatalf("said and then asked %d times", n)
	}

	const unseen = "could not be shown on standard error, so it was not contacted; run this with standard error visible"
	shut, err := os.Open(filepath.Join(w.binDir, "git")) // for reading only, so a print to it fails
	must(t, err)
	defer func() { _ = shut.Close() }()
	report := captureStdout(t, func() {
		defer func(old *os.File) { os.Stderr = old }(os.Stderr)
		os.Stderr = shut
		inproc("scratch", "example", "sweep", "--ask-servers")
	})
	if n := contacts(); n != 0 || !strings.Contains(report, unseen) {
		t.Fatalf("print failed: %d contacts, %s", n, report)
	}

	// The built command, with a standard error that takes every print and shows none. Go opens
	// the null device in place of a closed one.
	for redirect, want := range map[string]int{"2>&1": 1, "2>&-": 0, "2>/dev/null": 0} {
		got := w.runBin(t, "/bin/sh", nil, "-c", `exec "$0" "$@" `+redirect, cellctlBinary(t), "scratch", "example", "sweep", "--ask-servers")
		if n := contacts(); n != want || strings.Contains(got.Stdout, unseen) != (want == 0) || !strings.Contains(got.Stdout, `"kept":["copy: `) {
			t.Errorf("%s: %d contacts, want %d; exit %d, %s%s", redirect, n, want, got.Code, got.Stdout, got.Stderr)
		}
	}
}

// plantDeadDesk leaves a "running" task whose supervisor and child have both exited.
func plantDeadDesk(t *testing.T, root string) (id string) {
	t.Helper()
	s, err := cellscratch.Open(root)
	must(t, err)
	r, err := s.Begin("dead", "worker-desk", "fixture-revision")
	must(t, err)
	child := deadPID(t)
	must(t, r.Started(child))
	must(t, r.Close())
	must(t, s.Close())
	path := filepath.Join(root, r.Record.ID, "processes.json")
	b, err := os.ReadFile(path)
	must(t, err)
	b = bytes.Replace(b, fmt.Appendf(nil, `"supervisor":%d,`, os.Getpid()), fmt.Appendf(nil, `"supervisor":%d,`, deadPID(t)), 1)
	must(t, os.WriteFile(path, b, 0600))
	return r.Record.ID
}

func scratchState(t *testing.T, root, id string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, id, "record.json"))
	must(t, err)
	var r cellscratch.Record
	must(t, json.Unmarshal(b, &r))
	return r.State
}

// A starting supervisor records a dead desk's end at once, long before its first sweep,
// and also when a sibling's recent stamp means it will not sweep for hours. With
// maintenance turned off nothing is recorded.
//
// regression: #5353
func TestScratchRecogniseAtStart(t *testing.T) {
	for _, interval := range []string{"6h", "0"} {
		c := &Cell{Name: "fixture", Dir: t.TempDir(), Config: t.TempDir(), Env: &Env{vals: map[string]string{"CELL_SCRATCH_SWEEP_INTERVAL": interval}}}
		root := filepath.Join(c.Dir, "run", "scratch")
		must(t, os.MkdirAll(root, 0700))
		id := plantDeadDesk(t, root)
		must(t, os.WriteFile(filepath.Join(root, "maintenance.stamp"), []byte(time.Now().UTC().Format(time.RFC3339Nano)), 0600))
		stop := c.startScratchMaintenance(t.Context(), "review-desk", nil)
		want := map[string]string{"6h": "recovered", "0": "running"}[interval]
		for deadline := time.Now().Add(5 * time.Second); scratchState(t, root, id) != want && time.Now().Before(deadline); {
			time.Sleep(20 * time.Millisecond)
		}
		stop()
		if got := scratchState(t, root, id); got != want {
			t.Fatalf("interval %s: state %s, want %s", interval, got, want)
		}
	}
}

// The restart check records the end of the desk whose session it clears, says so, and
// says beforehand that it will.
//
// regression: #5353
func TestScratchReconcileRecognises(t *testing.T) {
	c := reconcileCell(t)
	root := filepath.Join(c.Dir, "run", "scratch")
	must(t, os.MkdirAll(root, 0700))
	id := plantDeadDesk(t, root)
	writeStale(t, c, "worker-desk", deadPID(t), "1.000000", deadPID(t), "2.000000")
	var out bytes.Buffer
	if err := c.reconcile([]string{"worker-desk"}, nil, reconcileIO{TTY: true, In: strings.NewReader("n\n"), Out: &out}); err == nil {
		t.Fatal("a refused question cleared the record")
	}
	if got := scratchState(t, root, id); got != "running" || !strings.Contains(out.String(), "[reconcile] scratch: nothing is deleted here") {
		t.Fatalf("state %s\n%s", got, out.String())
	}
	must(t, c.reconcile([]string{"worker-desk"}, nil, reconcileIO{TTY: true, In: strings.NewReader("y\n"), Out: &out}))
	if got := scratchState(t, root, id); got != "recovered" {
		t.Fatalf("restart check left the scratch task %s", got)
	}
	// Where a caller keeps the check's words to itself, as `cellctl upgrade` does, these too.
	if !strings.Contains(out.String(), "[reconcile] scratch: 1 ended desks recorded ("+id+")") {
		t.Fatalf("not said where the rest is said:\n%s", out.String())
	}
}
