//go:build darwin || linux

package cellcache

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// workDir plants tmp/<name> holding one nested file, with the file and every
// directory stamped at mtime.
func workDir(t *testing.T, p Policy, name string, mtime time.Time) string {
	t.Helper()
	dir := filepath.Join(p.Root, tmpDir, name)
	file := filepath.Join(dir, "b001", "exe", "a.out")
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("binary"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{file, filepath.Dir(file), filepath.Join(dir, "b001"), dir} {
		if err := os.Chtimes(p, mtime, mtime); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func present(t *testing.T, path string) bool {
	t.Helper()
	_, err := os.Lstat(path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return err == nil
}

// TestCacheTmpPolicy: a managed cache exports GOTMPDIR under its root and
// enrollment creates it; a policy recorded before the field existed
// serializes unchanged, exports no GOTMPDIR and keeps its custody.
//
// regression: #7275
func TestCacheTmpPolicy(t *testing.T) {
	p := fixture(t)
	want := "GOTMPDIR=" + filepath.Join(p.Root, tmpDir)
	if !p.GoTmp || !slices.Contains(p.Env(), want) {
		t.Fatalf("default policy does not export %s: %v", want, p.Env())
	}
	l, err := Acquire(p.Env())
	if err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(filepath.Join(p.Root, tmpDir)); err != nil || !st.IsDir() || st.Mode().Perm() != 0o700 {
		t.Fatalf("enrollment did not create an owner-only GOTMPDIR: %v %v", st, err)
	}
	l.Finish(true)

	legacy := fixture(t)
	legacy.GoTmp = false
	b, _ := json.Marshal(legacy)
	if strings.Contains(string(b), "gotmpdir") {
		t.Fatalf("legacy policy serialization changed: %s", b)
	}
	for _, kv := range legacy.Env() {
		if strings.HasPrefix(kv, "GOTMPDIR=") {
			t.Fatalf("legacy policy exports %s", kv)
		}
	}
	l, err = Acquire(legacy.Env())
	if err != nil {
		t.Fatal("legacy consumer refused", err)
	}
	l.Finish(true)
	if present(t, filepath.Join(legacy.Root, tmpDir)) {
		t.Fatal("a legacy policy's enrollment created a GOTMPDIR it does not export")
	}
	// GOTMPDIR must match the policy exactly, like GOCACHE.
	env := slices.Clone(p.Env())
	for i, kv := range env {
		if strings.HasPrefix(kv, "GOTMPDIR=") {
			env[i] = "GOTMPDIR=/tmp"
		}
	}
	if _, err := Acquire(env); err == nil {
		t.Fatal("consumer whose GOTMPDIR differs from its policy was admitted")
	}
}

// TestCacheTmpGoEnv: inside a managed consumer's environment, the Go
// toolchain resolves GOTMPDIR under the cache root and builds there.
//
// regression: #7275
func TestCacheTmpGoEnv(t *testing.T) {
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("Go unavailable")
	}
	p := fixture(t)
	p.Budget = 1 << 30
	env, _ := goEnv(t, goBin, p)
	l, err := Acquire(env)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Finish(true)
	cmd := exec.Command(goBin, "env", "GOTMPDIR")
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != filepath.Join(p.Root, tmpDir) {
		t.Fatalf("go env GOTMPDIR = %q (%v), want %s", out, err, filepath.Join(p.Root, tmpDir))
	}
	work := t.TempDir()
	if err = os.WriteFile(filepath.Join(work, "go.mod"), []byte("module tmp.fixture\n\ngo 1.25\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(work, "m.go"), []byte("package main\nfunc main(){}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd = exec.Command(goBin, "build", "-work", "-o", os.DevNull, ".")
	cmd.Dir, cmd.Env = work, env
	out, err = cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "WORK="+filepath.Join(p.Root, tmpDir, goBuildPrefix)) {
		t.Fatalf("the build's work directory is not under the managed GOTMPDIR: %s %v", out, err)
	}
}

// TestCacheTmpSweep: a maintenance pass removes only go-build directories in
// which nothing changed within the build trim age; a dry run lists the same
// directory and removes nothing.
//
// regression: #7275
func TestCacheTmpSweep(t *testing.T) {
	p := fixture(t)
	l, err := Acquire(p.Env())
	if err != nil {
		t.Fatal(err)
	}
	l.Finish(true) // no live consumer: only the age rule applies
	now := time.Now()
	old := now.Add(-2 * p.BuildAge())
	idle := workDir(t, p, "go-build111", old)
	deep := workDir(t, p, "go-build222", old)
	if err := os.Chtimes(filepath.Join(deep, "b001", "exe", "a.out"), now, now); err != nil {
		t.Fatal(err)
	}
	recent := workDir(t, p, "go-build333", now.Add(-time.Hour))
	// Backdated by its creator: its change time still says it is new.
	backdated := workDir(t, p, "TestBackdated1", old)

	dry, err := Check(p, true)
	if err != nil {
		t.Fatal(err)
	}
	if dry.Tmp == nil || !slices.Equal(dry.Tmp.Removed, []string{"go-build111"}) || dry.Tmp.Kept != 2 || dry.Tmp.Reason != "" || len(dry.Tmp.Held) != 0 {
		t.Fatalf("dry sweep: %+v", dry.Tmp)
	}
	if !present(t, idle) {
		t.Fatal("a dry run removed a work directory")
	}
	r, err := Check(p, false)
	if err != nil {
		t.Fatal(err)
	}
	if r.Tmp == nil || !slices.Equal(r.Tmp.Removed, []string{"go-build111"}) || r.Tmp.RemovedBytes != int64(len("binary")) {
		t.Fatalf("sweep: %+v", r.Tmp)
	}
	if r.Tmp.Other != (TmpOther{Kept: 1}) {
		t.Errorf("a directory with a backdated modification time: %+v", r.Tmp.Other)
	}
	if present(t, idle) {
		t.Fatal("an idle work directory past the build trim age was kept")
	}
	for _, keep := range []string{deep, recent, backdated} {
		if !present(t, keep) {
			t.Errorf("%s was removed", filepath.Base(keep))
		}
	}
}

// TestCacheTmpSweepHeldByRecord: a work directory older than the trim age but
// created after a live consumer enrolled may belong to it, and is kept; one
// that predates every live consumer is removed. A record whose enrollment time
// cannot be read refuses the whole sweep.
//
// regression: #7275
func TestCacheTmpSweepHeldByRecord(t *testing.T) {
	p := fixture(t)
	l, err := Acquire(p.Env())
	if err != nil {
		t.Fatal(err)
	}
	defer l.Finish(true)
	now := time.Now()
	enrolled := now.Add(-3 * p.BuildAge())
	record := filepath.Join(p.Root, l.record)
	if err := os.WriteFile(record, []byte(enrolled.UTC().Format(time.RFC3339Nano)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(record, enrolled, enrolled); err != nil {
		t.Fatal(err)
	}
	held := workDir(t, p, "go-build444", now.Add(-2*p.BuildAge()))
	orphan := workDir(t, p, "go-build555", now.Add(-4*p.BuildAge()))
	r, err := Check(p, false)
	if err != nil {
		t.Fatal(err)
	}
	if r.Tmp == nil || !slices.Equal(r.Tmp.Removed, []string{"go-build555"}) {
		t.Fatalf("sweep under a live record: %+v", r.Tmp)
	}
	if !present(t, held) || present(t, orphan) {
		t.Fatalf("held kept=%v orphan kept=%v", present(t, held), present(t, orphan))
	}
	// The keep is visible: the held directory is named with the record that holds it.
	if len(r.Tmp.Held) != 1 || !strings.HasPrefix(r.Tmp.Held[0], "go-build444: ") || !strings.Contains(r.Tmp.Held[0], l.record) {
		t.Fatalf("held directory not reported with its holding record: %q", r.Tmp.Held)
	}

	orphan = workDir(t, p, "go-build666", now.Add(-4*p.BuildAge()))
	if err := os.WriteFile(record, []byte("not a time\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err = Check(p, false)
	if err != nil {
		t.Fatal(err)
	}
	if r.Tmp == nil || len(r.Tmp.Removed) != 0 || !strings.HasPrefix(r.Tmp.Reason, "could-not-check") || !present(t, orphan) {
		t.Fatalf("an unreadable record did not refuse the sweep: %+v", r.Tmp)
	}
}

// TestCacheTmpMaintainFresh: maintenance that skips the measurement because
// the recorded one is fresh still sweeps GOTMPDIR, and still records nothing.
//
// regression: #7275
func TestCacheTmpMaintainFresh(t *testing.T) {
	p := fixture(t)
	p.Budget = 1 << 30
	l, err := Acquire(p.Env())
	if err != nil {
		t.Fatal(err)
	}
	l.Finish(true)
	old := time.Now().Add(-2 * AdmitMtimeSlack)
	for _, name := range []string{"build", "mod"} {
		if err := os.Chtimes(filepath.Join(p.Root, name), old, old); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Check(p, false); err != nil {
		t.Fatal(err)
	}
	idle := workDir(t, p, "go-build777", time.Now().Add(-2*p.BuildAge()))
	before, err := os.ReadFile(p.ReportPath())
	if err != nil {
		t.Fatal(err)
	}
	r, err := Maintain(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(p.ReportPath())
	if err != nil {
		t.Fatal(err)
	}
	if r.Admission != "precheck" || string(before) != string(after) {
		t.Fatalf("fresh maintenance re-measured: admission %q", r.Admission)
	}
	if r.Tmp == nil || !slices.Equal(r.Tmp.Removed, []string{"go-build777"}) || present(t, idle) {
		t.Fatalf("fresh maintenance did not sweep GOTMPDIR: %+v", r.Tmp)
	}
}

// onTreeWalk runs f before each directory walk until the test ends.
func onTreeWalk(t *testing.T, f func(path string)) {
	t.Helper()
	old := beforeTreeWalk
	t.Cleanup(func() { beforeTreeWalk = old })
	beforeTreeWalk = f
}

// TestCacheTmpSweepVanished: a work directory its build removes after the
// listing, before its own stat or during its walk, is neither kept nor
// refused, and every other eligible directory is still removed.
//
// regression: #9544
func TestCacheTmpSweepVanished(t *testing.T) {
	names := []string{"go-build111", "go-build222", "go-build333"}
	for _, tc := range []struct {
		name   string
		victim func(walked string) string
	}{
		{"before its stat", func(walked string) string {
			for _, n := range names {
				if n != walked {
					return n
				}
			}
			return ""
		}},
		{"during its walk", func(walked string) string { return walked }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := enrolled(t)
			for _, n := range names {
				workDir(t, p, n, time.Now().Add(-2*p.BuildAge()))
			}
			gone := ""
			onTreeWalk(t, func(path string) {
				if gone != "" || !strings.HasPrefix(path, tmpDir+"/") {
					return
				}
				gone = tc.victim(filepath.Base(path))
				if err := os.RemoveAll(filepath.Join(p.Root, tmpDir, gone)); err != nil {
					t.Error(err)
				}
			})
			r := sweepAt(t, p, time.Now(), false)
			want := slices.DeleteFunc(slices.Clone(names), func(n string) bool { return n == gone })
			slices.Sort(r.Removed)
			if gone == "" || !slices.Equal(r.Removed, want) || r.Kept != 0 || r.Reason != "" {
				t.Fatalf("%q vanished: %+v", gone, r)
			}
		})
	}
}

// TestCacheTrimVanished: the compiler-cache trim shares the walk, so a listed
// directory entry that vanishes during it is not a refusal there either.
//
// regression: #9544
func TestCacheTrimVanished(t *testing.T) {
	p := enrolled(t)
	material(t, p, "build/ab/entry-d/tool", 8)
	m := managed(t, p)
	onTreeWalk(t, func(path string) {
		if err := os.RemoveAll(filepath.Join(p.Root, path)); err != nil {
			t.Error(err)
		}
	})
	// A member missing from a directory that is still there stays a refusal.
	if m.vanished("build/ab/entry-d", fs.ErrNotExist) || m.vanished("build/absent", fs.ErrPermission) {
		t.Fatal("a missing member or another error passed for a vanished directory")
	}
	size, removed, err := m.trimEntry("build/ab/entry-d", time.Now().Add(time.Hour))
	if err != nil || removed || size != 0 {
		t.Fatalf("vanished trim entry: size %d removed %v err %v", size, removed, err)
	}
}

// TestCacheTmpOther: a test's leftover temporary directory goes once it is past
// the trim age and older than every live record; a held one is kept and
// counted with its size, a linked or other-writable member refuses its
// directory, and a dry run removes nothing. Time is moved by the sweep's clock,
// because a change time cannot be set back.
//
// regression: #9544
func TestCacheTmpOther(t *testing.T) {
	p := enrolled(t)
	now := time.Now()
	left := workDir(t, p, "TestLeft1", now)
	linked := workDir(t, p, "TestLinked2", now)
	if err := os.Symlink(left, filepath.Join(linked, "alias")); err != nil {
		t.Fatal(err)
	}
	shared := workDir(t, p, "TestShared3", now)
	if err := os.Chmod(filepath.Join(shared, "b001"), 0o777); err != nil {
		t.Fatal(err)
	}
	if r := sweepAt(t, p, now.Add(p.BuildAge()/2), false); r.Other != (TmpOther{Kept: 3}) || r.Reason != "" {
		t.Fatalf("inside the trim age: %+v", r)
	}

	later := now.Add(2 * p.BuildAge())
	l, err := Acquire(p.Env())
	if err != nil {
		t.Fatal(err)
	}
	r := sweepAt(t, p, later, false)
	if want := (TmpOther{Kept: 3, Held: 1, HeldBytes: 6, Refused: 2}); r.Other != want || !present(t, left) {
		t.Fatalf("under a live record: %+v, want %+v", r.Other, want)
	}
	// The same live record, enrolled an hour after the directory was created.
	at := now.Add(time.Hour)
	record := filepath.Join(p.Root, l.record)
	b, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	_, rest, _ := strings.Cut(string(b), "\n")
	if err := os.WriteFile(record, []byte(at.UTC().Format(time.RFC3339Nano)+"\n"+rest), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(record, at, at); err != nil {
		t.Fatal(err)
	}
	want := TmpOther{Removed: 1, RemovedBytes: 6, Kept: 2, Refused: 2}
	for _, dry := range []bool{true, false} {
		r = sweepAt(t, p, later, dry)
		if r.Other != want || !strings.HasPrefix(r.Reason, "could-not-check: refused ") || strings.Contains(r.Reason, ";") || present(t, left) != dry {
			t.Fatalf("dry %v: %+v, want %+v", dry, r, want)
		}
	}
	if !present(t, linked) || !present(t, shared) {
		t.Fatal("a directory with a linked or other-writable member was removed")
	}
	if err := l.Finish(true); err != nil {
		t.Fatal(err)
	}
}

// enrolled is a fixture whose root one released consumer has created and marked.
func enrolled(t *testing.T) Policy {
	t.Helper()
	p := fixture(t)
	l, err := Acquire(p.Env())
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Finish(true); err != nil {
		t.Fatal(err)
	}
	return p
}

// managed opens p's root under its custody lock until the test ends.
func managed(t *testing.T, p Policy) *manager {
	t.Helper()
	m, err := open(p, true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.close)
	return m
}

// sweepAt runs one sweep of p's tmp/ with the clock at now.
func sweepAt(t *testing.T, p Policy, now time.Time, dry bool) *TmpSweep {
	t.Helper()
	m, err := open(p, true)
	if err != nil {
		t.Fatal(err)
	}
	defer m.close()
	return m.sweepTmp(now, dry, false)
}
