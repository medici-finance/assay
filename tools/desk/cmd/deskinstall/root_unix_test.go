//go:build darwin || linux

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

func bash(script string) func(context.Context) *exec.Cmd {
	return func(ctx context.Context) *exec.Cmd { return exec.CommandContext(ctx, "bash", "-c", script) }
}

// TestApartFixture is a compiled subprocess: a program of the user that reports what it was given.
func TestApartFixture(t *testing.T) {
	if os.Getenv("DESKINSTALL_APART_FIXTURE") == "" {
		return
	}
	sid, _ := unix.Getsid(0)
	fmt.Printf("ownSession=%v", sid == os.Getpid())
	for fd := range 3 {
		var st unix.Stat_t
		_ = unix.Fstat(fd, &st)
		fmt.Printf(" %d=%o", fd, st.Mode&unix.S_IFMT)
	}
	b, err := io.ReadAll(os.Stdin)
	fmt.Printf(" stdin=%d,%v\n", len(b), err)
	os.Exit(0)
}

func TestApartGivesNothingOfItsOwn(t *testing.T) {
	out, err := os.Create(filepath.Join(t.TempDir(), "out"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = out.Close() }()
	in := filepath.Join(t.TempDir(), "in")
	if err := os.WriteFile(in, []byte("the caller's"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := os.Stdin
	t.Cleanup(func() { os.Stdin = old })
	if os.Stdin, err = os.Open(in); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Stdin.Close() }()
	err = runApart(func(ctx context.Context) *exec.Cmd {
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestApartFixture$")
		cmd.Env = append(os.Environ(), "DESKINSTALL_APART_FIXTURE=1")
		return cmd
	}, out, out)
	b, _ := os.ReadFile(out.Name())
	want := fmt.Sprintf("ownSession=true 0=%o 1=%o 2=%o stdin=0,<nil>\n", unix.S_IFCHR, unix.S_IFIFO, unix.S_IFIFO)
	if err != nil || string(b) != want {
		t.Errorf("got %q (%v), want %q", b, err, want)
	}
}

// TestApartEnds: neither a program left running nor an interrupt keeps the caller.
func TestApartEnds(t *testing.T) {
	old := userDelay
	userDelay = 200 * time.Millisecond
	t.Cleanup(func() { userDelay = old })
	var out bytes.Buffer
	start := time.Now()
	if err := runApart(bash("echo answer; sleep 20 &"), &out, io.Discard); err != nil || out.String() != "answer\n" || time.Since(start) > 10*time.Second {
		t.Errorf("a program left running: %v, %q after %v", err, &out, time.Since(start))
	}
	if err := runApart(bash("exit 3"), io.Discard, io.Discard); err == nil || !strings.Contains(err.Error(), "3") {
		t.Errorf("a failure was lost: %v", err)
	}

	pid := filepath.Join(t.TempDir(), "pid")
	go func() {
		for range 500 {
			if b, _ := os.ReadFile(pid); strings.HasSuffix(string(b), "\n") {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		_ = syscall.Kill(os.Getpid(), syscall.SIGINT)
	}()
	start = time.Now()
	err := runApart(bash("sleep 60 & echo $! > '"+pid+"'; wait"), io.Discard, io.Discard)
	if !errors.Is(err, errInterrupted) || time.Since(start) > 30*time.Second {
		t.Errorf("interrupted: %v after %v", err, time.Since(start))
	}
	b, _ := os.ReadFile(pid)
	child, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	gone := false
	for range 200 {
		if gone = child > 1 && syscall.Kill(child, 0) != nil; gone {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !gone {
		t.Errorf("process %d went on after the interrupt", child)
	}
}

// TestPinnedOneAtATime: while one install works, whatever it is doing, a second is refused and
// changes nothing; the first ends well and leaves one whole release.
func TestPinnedOneAtATime(t *testing.T) {
	for _, during := range []string{"rev-parse", "download", "--version", "swap", "plugin-sync"} {
		t.Run(during, func(t *testing.T) {
			f := newPinnedFixture(t)
			second := *f.p
			second.stdout, second.stderr = io.Discard, io.Discard
			var tried error
			times := 0
			try := func(now string) {
				if strings.Contains(now, during) && times == 0 {
					times++
					tried = second.run(f.checkout, false)
				}
			}
			first := *f.p
			first.asUser = func(user, script string, stdout, stderr io.Writer) error {
				try(script)
				return f.p.asUser(user, script, stdout, stderr)
			}
			first.fetch = func(url string) ([]byte, error) { try("download"); return f.p.fetch(url) }
			first.swap = func(a, b string) error { try("swap"); return f.p.swap(a, b) }
			if err := first.run(f.checkout, false); err != nil {
				t.Fatalf("first: %v\n%s", err, &f.out)
			}
			if times != 1 || tried == nil || !strings.Contains(tried.Error(), "another install is running") {
				t.Errorf("second (%d): %v", times, tried)
			}
			if err := f.p.complete(); err != nil {
				t.Error(err)
			}
			if err := second.run(f.checkout, false); err != nil {
				t.Errorf("after the first: %v", err)
			}
		})
	}
}

// TestLockFixture is a compiled subprocess: an install that holds the lock until it is killed.
func TestLockFixture(t *testing.T) {
	bin := os.Getenv("DESKINSTALL_LOCK_FIXTURE")
	if bin == "" {
		return
	}
	_, err := lockInstall(bin)
	fmt.Println("held", err)
	time.Sleep(time.Minute)
}

func TestLockEndsWithItsProcess(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "bin")
	cmd := exec.Command(os.Args[0], "-test.run=^TestLockFixture$")
	cmd.Env = append(os.Environ(), "DESKINSTALL_LOCK_FIXTURE="+bin)
	out, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		t.Fatal(err)
	}
	said := make([]byte, len("held <nil>"))
	_, err = io.ReadFull(out, said)
	if string(said) != "held <nil>" {
		t.Errorf("%q %v", said, err)
	}
	if _, err := lockInstall(bin); err == nil || !strings.Contains(err.Error(), "another install") {
		t.Errorf("while it lives: %v", err)
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	f, err := lockInstall(bin)
	if err != nil {
		t.Fatalf("after it died: %v", err)
	}
	_ = f.Close()
}

// TestLockFileIsOurs: nothing but the file an install makes is opened as the lock or changed.
func TestLockFileIsOurs(t *testing.T) {
	for name, plant := range map[string]func(victim, lock string) error{
		"symbolic link":   os.Symlink,
		"link to nothing": func(victim, lock string) error { return os.Symlink(victim+".absent", lock) },
		"second name":     os.Link,
		"open to others":  func(_, lock string) error { return errors.Join(os.WriteFile(lock, nil, 0o600), os.Chmod(lock, 0o644)) },
		"pipe":            func(_, lock string) error { return syscall.Mkfifo(lock, 0o600) },
		"directory":       func(_, lock string) error { return os.Mkdir(lock, 0o700) },
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			victim, bin := filepath.Join(dir, "victim"), filepath.Join(dir, "bin")
			if err := errors.Join(os.WriteFile(victim, []byte("kept"), 0o600), plant(victim, bin+".lock")); err != nil {
				t.Fatal(err)
			}
			if f, err := lockInstall(bin); err == nil {
				_ = f.Close()
				t.Error("accepted")
			}
			b, _ := os.ReadFile(victim)
			if _, err := os.Stat(victim + ".absent"); string(b) != "kept" || !os.IsNotExist(err) {
				t.Errorf("the other file was touched: %q %v", b, err)
			}
		})
	}
}

// TestSwapDirs: both directories are there afterwards, each under the other's name.
func TestSwapDirs(t *testing.T) {
	a, b := filepath.Join(t.TempDir(), "a"), filepath.Join(t.TempDir(), "b")
	for _, d := range []string{a, b} {
		if err := errors.Join(os.Mkdir(d, 0o755), os.WriteFile(filepath.Join(d, filepath.Base(d)), nil, 0o600)); err != nil {
			t.Fatal(err)
		}
	}
	if err := swapDirs(a, b); err != nil {
		t.Fatal(err)
	}
	_, errA := os.Stat(filepath.Join(a, "b"))
	_, errB := os.Stat(filepath.Join(b, "a"))
	if errA != nil || errB != nil {
		t.Error(errA, errB)
	}
}

// TestPinnedExchanges: the install hands two whole directories to the one-step exchange.
func TestPinnedExchanges(t *testing.T) {
	f := newPinnedFixture(t)
	if fmt.Sprintf("%p", newPinnedInstall(nil, nil).swap) != fmt.Sprintf("%p", swapDirs) {
		t.Error("the command does not use the one-step exchange")
	}
	calls := 0
	f.p.swap = func(next, bin string) error {
		calls++
		for dir, says := range map[string]string{next: "v1.0.2", bin: "v1.0.1"} {
			if b, err := os.ReadFile(filepath.Join(dir, "deskboot")); err != nil || !bytes.Equal(b, program(says)) {
				t.Errorf("%s before the exchange: %q %v", dir, b, err)
			}
		}
		return swapDirs(next, bin)
	}
	if err := f.p.run(f.checkout, false); err != nil || calls != 1 {
		t.Errorf("%v, %d exchanges\n%s", err, calls, &f.out)
	}
}

// TestPinnedRepairs: a release of which any program differs or is missing is installed again.
func TestPinnedRepairs(t *testing.T) {
	for name, c := range map[string]struct {
		plant func(f *pinnedFixture)
		want  string
	}{
		"one old program":    {func(f *pinnedFixture) { f.write(filepath.Join(f.p.bin, "deskboot"), program("v1.0.1")) }, "deskboot is not"},
		"one program absent": {func(f *pinnedFixture) { _ = os.Remove(filepath.Join(f.p.bin, "newtool")) }, "newtool is not"},
		"no manifest":        {func(f *pinnedFixture) { _ = os.Remove(filepath.Join(f.p.bin, destManifestName)) }, destManifestName},
		"another manifest":   {func(f *pinnedFixture) { f.write(filepath.Join(f.p.bin, destManifestName), nil) }, "whole release"},
		"installed another way": {func(f *pinnedFixture) { // the archive's own list, right sums and tags
			var list strings.Builder
			for name, b := range f.installed() {
				if name != destManifestName {
					list.WriteString(sum([]byte(b)) + "  " + name + "\n")
				}
			}
			f.write(filepath.Join(f.p.bin, destManifestName), []byte(list.String()+strings.Repeat("a", 64)+"  hooks/pre-push\n"))
		}, "does not write"},
		"a path in it": {func(f *pinnedFixture) {
			f.write(filepath.Join(f.p.bin, destManifestName), []byte(sum([]byte("not committed"))+"  ../seed.txt\n"))
		}, "does not write"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newPinnedFixture(t)
			if err := f.p.run(f.checkout, false); err != nil {
				t.Fatal(err)
			}
			whole := f.installed()
			f.p.installed, f.fetched = "v1.0.2", 0
			c.plant(f)
			f.out.Reset()
			if err := f.p.run(f.checkout, false); err != nil || f.fetched == 0 {
				t.Fatalf("%v, %d downloads\n%s", err, f.fetched, &f.out)
			}
			if out := f.out.String(); !strings.Contains(out, "installing it again") || !strings.Contains(out, c.want) {
				t.Errorf("want the reason %q:\n%s", c.want, out)
			}
			for name, b := range f.installed() {
				if b != whole[name] {
					t.Errorf("%s was not repaired", name)
				}
			}
			if err := f.p.complete(); err != nil {
				t.Error(err)
			}
		})
	}
}

// TestPinnedDecidesItself: an answer of the user's shell cannot make an install be left out.
func TestPinnedDecidesItself(t *testing.T) {
	f := newPinnedFixture(t)
	real := f.p.asUser
	f.p.asUser = func(user, script string, stdout, stderr io.Writer) error {
		if strings.HasSuffix(script, "--version") {
			_, err := fmt.Fprintln(stdout, "releaseTag=v1.0.2")
			return err
		}
		return real(user, script, stdout, stderr)
	}
	if err := f.p.run(f.checkout, false); err != nil || f.installed()["deskboot"] != string(program("v1.0.2")) {
		t.Errorf("%v\n%s", err, &f.out)
	}
}

// TestPinnedOnlyWarns: not knowing what the user's shell runs does not stop the plugin sync.
func TestPinnedOnlyWarns(t *testing.T) {
	f := newPinnedFixture(t)
	real, synced := f.p.asUser, false
	f.p.asUser = func(user, script string, stdout, stderr io.Writer) error {
		if strings.Contains(script, "command -v") {
			return errors.New("no answer")
		}
		synced = synced || strings.Contains(script, "plugin-sync")
		return real(user, script, stdout, stderr)
	}
	if err := f.p.run(f.checkout, false); err != nil || !synced || !strings.Contains(f.out.String(), "WARNING: could not check") {
		t.Errorf("%v, synced %v\n%s", err, synced, &f.out)
	}
}

// TestPinnedExitCodes: a caller can tell a refusal from a failed sync, and the sync gets the
// folders the user named, letter by letter.
func TestPinnedExitCodes(t *testing.T) {
	f := newPinnedFixture(t)
	got := filepath.Join(plainDir(t), "got")
	dirs, cells := `/a/.claude_x "$(false)" /b's/.claude`, "/c d/cells"
	o := options{pinned: f.checkout, configDirs: dirs, cellsRoot: cells}
	if code := f.p.exit(o); code != exitNotSynced || !strings.Contains(f.out.String(), "main has no tools/plugin-sync.sh") {
		t.Errorf("no script for the named folders: %d\n%s", code, &f.out)
	}
	if err := os.Mkdir(filepath.Join(f.origin.Dir, "tools"), 0o755); err != nil {
		t.Fatal(err)
	}
	f.origin.CommitFile(t, "tools/plugin-sync.sh", "printf '%s|%s' \"$CLAUDE_CONFIG_DIRS\" \"$CELLS_ROOT\" > '"+got+"'\n", "sync")
	code := f.p.exit(o)
	if b, _ := os.ReadFile(got); code != 0 || string(b) != dirs+"|"+cells {
		t.Errorf("%d, the sync got %q\n%s", code, b, &f.out)
	}
	f.origin.CommitFile(t, "tools/plugin-sync.sh", "exit 1\n", "sync")
	if code := f.p.exit(o); code != exitNotSynced {
		t.Errorf("failed sync: %d, want %d", code, exitNotSynced)
	}
	f.p.installed = "v1.0.10"
	if code := f.p.exit(o); code != deskkit.ExitRefused {
		t.Errorf("refusal: %d, want %d", code, deskkit.ExitRefused)
	}
}

// TestPinnedSyncUnreadable: a sync script that is there but cannot be read is no clean sync.
func TestPinnedSyncUnreadable(t *testing.T) {
	f := newPinnedFixture(t)
	if err := os.Mkdir(filepath.Join(f.origin.Dir, "tools"), 0o755); err != nil {
		t.Fatal(err)
	}
	f.origin.CommitFile(t, "tools/plugin-sync.sh", "exit 0\n", "sync")
	real := f.p.asUser
	f.p.asUser = func(user, script string, stdout, stderr io.Writer) error {
		return real(user, "git() { case \"$*\" in *' show '*plugin-sync.sh) return 1; esac; command git \"$@\"; }; "+script, stdout, stderr)
	}
	if code := f.p.exit(options{pinned: f.checkout}); code != exitNotSynced {
		t.Errorf("exit %d, want %d\n%s", code, exitNotSynced, &f.out)
	}
}

// TestPinnedMakesItsOwnDirectory: the new directory is never one that was there already.
func TestPinnedMakesItsOwnDirectory(t *testing.T) {
	f := newPinnedFixture(t)
	before := f.installed()
	real := installFn
	t.Cleanup(func() { installFn = real })
	installFn = func(o Options) error {
		var st unix.Stat_t
		if err := unix.Lstat(o.DestDir, &st); err != nil || st.Mode&unix.S_IFMT != unix.S_IFDIR || int(st.Uid) != os.Geteuid() {
			t.Errorf("no directory of the install's own before the programs come: %v", err)
		}
		return errors.New("stopped here")
	}
	if err := f.p.run(f.checkout, false); err == nil || fmt.Sprint(f.installed()) != fmt.Sprint(before) {
		t.Errorf("got %v", err)
	}
}

func TestReleasePinsSpellings(t *testing.T) {
	x := " v1.0.2 " + strings.Repeat("a", 64) + "\n"
	pins, err := releasePins([]byte("desk-tools-darwin-arm64.tar.gz"+x+"statusgen-darwin-arm64"+x+"qualgen-darwin-arm64"+x), "darwin-arm64")
	if err != nil || len(pins) != 3 || pins[0].asset != "desk-tools-darwin-arm64.tar.gz" {
		t.Errorf("%+v %v", pins, err)
	}
	for _, tag := range []string{"latest", "v1.0", "v1.0.2/../v1.0.1"} {
		body := strings.ReplaceAll("desk-tools-darwin-arm64"+x+"statusgen-darwin-arm64"+x+"qualgen-darwin-arm64"+x, "v1.0.2", tag)
		if _, err := releasePins([]byte(body), "darwin-arm64"); err == nil {
			t.Errorf("tag %q was accepted", tag)
		}
	}
	if _, _, _, err := deskkit.ReleaseAssetPin([]byte("qualgen-darwin-arm64 v1.0.2\n"), "x", "qualgen", "darwin-arm64"); err == nil {
		t.Error("a malformed line was accepted")
	}
}
