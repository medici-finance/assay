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
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

func bash(ctx context.Context, script string) *exec.Cmd {
	return exec.CommandContext(ctx, "bash", "-c", script)
}

// suLike stands in for the two kinds of su, which start the command in a process group or a session
// of its own (TestSuFixture).
func suLike(kind string) func(context.Context, string) *exec.Cmd {
	return func(ctx context.Context, script string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestSuFixture$")
		cmd.Env = append(os.Environ(), "DESKINSTALL_SU="+kind, "DESKINSTALL_SU_SCRIPT="+script)
		return cmd
	}
}

var starts = map[string]func(context.Context, string) *exec.Cmd{"no su": bash, "macOS": suLike("macOS"), "util-linux": suLike("util-linux")}

// TestSuFixture is a compiled subprocess that treats its command, signals and exit code as the
// su of macOS or of util-linux does, after their published source.
func TestSuFixture(t *testing.T) {
	kind := os.Getenv("DESKINSTALL_SU")
	if kind == "" {
		return
	}
	signal.Ignore(syscall.SIGINT, syscall.SIGQUIT)
	cmd := exec.Command("bash", "-c", os.Getenv("DESKINSTALL_SU_SCRIPT"))
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr // descriptor 3 is inherited too
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: kind == "macOS", Setsid: kind == "util-linux"}
	if err := cmd.Start(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	if kind == "util-linux" {
		term := make(chan os.Signal, 1)
		signal.Notify(term, syscall.SIGTERM)
		go func() {
			<-term
			_ = cmd.Process.Signal(syscall.SIGTERM)
			time.Sleep(2 * time.Second)
			_ = cmd.Process.Kill()
			os.Exit(143)
		}()
	}
	_ = cmd.Wait()
	status := cmd.ProcessState.Sys().(syscall.WaitStatus)
	switch {
	case !status.Signaled():
		os.Exit(status.ExitStatus())
	case kind == "util-linux":
		os.Exit(128 + int(status.Signal()))
	}
	os.Exit(0) // macOS: a command that a signal ended looks like a success
}

// TestApartFixture is a compiled subprocess: a program of the user that reports what it was given.
func TestApartFixture(t *testing.T) {
	if os.Getenv("DESKINSTALL_APART_FIXTURE") == "" {
		return
	}
	sid, _ := unix.Getsid(0)
	tests, _ := strconv.Atoi(os.Getenv("DESKINSTALL_TEST_SESSION"))
	fmt.Printf("ownSession=%v", tests > 0 && sid != tests)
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
	t.Setenv("DESKINSTALL_APART_FIXTURE", "1")
	sid, _ := unix.Getsid(0)
	t.Setenv("DESKINSTALL_TEST_SESSION", strconv.Itoa(sid))
	want := fmt.Sprintf("ownSession=true 0=%o 1=%o 2=%o stdin=0,<nil>\n", unix.S_IFCHR, unix.S_IFIFO, unix.S_IFIFO)
	for name, start := range starts {
		if err := out.Truncate(0); err != nil {
			t.Fatal(err)
		}
		_, _ = out.Seek(0, io.SeekStart)
		first := func(ctx context.Context, script string) *exec.Cmd { // what su itself can read
			return start(ctx, `read -r x; [ -z "$x" ] || echo "su can read: $x"; `+script)
		}
		err := runApart(first, "'"+os.Args[0]+"' -test.run='^TestApartFixture$'", out, out)
		if b, _ := os.ReadFile(out.Name()); err != nil || string(b) != want {
			t.Errorf("%s: got %q (%v), want %q", name, b, err, want)
		}
	}
}

// TestApartLeftRunning: a program the user's part leaves running does not keep the caller, and
// a failure is not lost.
func TestApartLeftRunning(t *testing.T) {
	for name, start := range starts { // a script that ended leaves no watch and gets no other descriptor
		var out bytes.Buffer
		begin := time.Now()
		if err := runApart(start, "for n in 3 5; do if (: <&$n) 2>/dev/null; then echo open $n; fi; done", &out, &out); err != nil || out.Len() > 0 || time.Since(begin) >= userDelay {
			t.Errorf("%s: %v, %q after %v", name, err, &out, time.Since(begin))
		}
	}
	old := userDelay
	userDelay = 200 * time.Millisecond
	t.Cleanup(func() { userDelay = old })
	for name, start := range starts {
		var out, errOut bytes.Buffer
		begin := time.Now()
		if err := runApart(start, "echo answer; sleep 20 &", &out, &errOut); err != nil || out.String() != "answer\n" || errOut.Len() > 0 || time.Since(begin) > 10*time.Second {
			t.Errorf("%s: %v, %q %q after %v", name, err, &out, &errOut, time.Since(begin))
		}
		if err := runApart(start, "exit 3", io.Discard, io.Discard); err == nil || !strings.Contains(err.Error(), "3") {
			t.Errorf("%s: a failure was lost: %v", name, err)
		}
	}
}

// TestApartPassesTextOnly: the user's side cannot send control sequences to the terminal.
func TestApartPassesTextOnly(t *testing.T) {
	var out, errOut bytes.Buffer
	script := `printf 'a\033[2J\033]0;x\007b\rc\177\302\233d\233e\tf \303\274\342\200\256\n'`
	if err := runApart(bash, script+"; "+script+" >&2", &out, &errOut); err != nil {
		t.Fatal(err)
	}
	if want := "a]0;xbcd\uFFFDe\tf \u00fc\n"; out.String() != want || errOut.String() != want {
		t.Errorf("got %q and %q, want %q", &out, &errOut, want)
	}
}

// TestPinnedAnswersAreLimited: a program of the user that prints without end is stopped.
func TestPinnedAnswersAreLimited(t *testing.T) {
	for _, asked := range []string{"rev-parse", deskkit.AssayVersionsFile, "--version"} {
		t.Run(asked, func(t *testing.T) {
			f := newPinnedFixture(t)
			before := f.installed()
			real := f.p.asUser
			f.p.asUser = func(user, script string, stdout, stderr io.Writer) error {
				if strings.Contains(script, asked) {
					script = "head -c 3000000 /dev/zero | tr '\\0' y"
				}
				return real(user, script, stdout, stderr)
			}
			if err := f.p.run(f.checkout, false); err == nil || !strings.Contains(err.Error(), "more than 1 MiB") || len(err.Error()) > 1000 {
				t.Errorf("got %.300v", err)
			}
			if fmt.Sprint(f.installed()) != fmt.Sprint(before) {
				t.Error("the installed directory was changed")
			}
		})
	}
}

// busy is a script of two programs that write to file until they are ended; one ignores SIGTERM.
func busy(file string) string {
	return `(trap "" TERM; while :; do echo a >> '` + file + `'; sleep 0.05; done) & while :; do echo b >> '` + file + `'; sleep 0.05; done`
}

// waitFor returns when file holds want, or fails the test.
func waitFor(t *testing.T, file, want string) {
	t.Helper()
	for range 1000 {
		if b, _ := os.ReadFile(file); strings.Contains(string(b), want) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Errorf("%s never held %q", file, want)
}

// quiet reports whether nothing writes to file any more.
func quiet(file string) bool {
	before, _ := os.ReadFile(file)
	time.Sleep(400 * time.Millisecond)
	after, _ := os.ReadFile(file)
	return len(before) == len(after)
}

// TestApartInterrupted: when runApart returns after a signal, nothing of the user's part works on.
func TestApartInterrupted(t *testing.T) {
	for name, start := range starts {
		signals := []syscall.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP}
		if name == "no su" {
			signals = signals[:1]
		}
		for _, sig := range signals {
			t.Run(name+" "+sig.String(), func(t *testing.T) {
				file := filepath.Join(t.TempDir(), "file")
				go func() {
					waitFor(t, file, "a")
					waitFor(t, file, "b")
					_ = syscall.Kill(os.Getpid(), sig)
				}()
				if err := runApart(start, busy(file), io.Discard, io.Discard); err != errInterrupted {
					t.Errorf("got %v", err)
				}
				if !quiet(file) {
					t.Error("the user's program works on")
				}
			})
		}
	}
}

// TestApartEndedWithItsScript: a script that also ends the shells around it does not count as
// done, whatever su answers then, and no exit code of a script is taken for the report.
func TestApartEndedWithItsScript(t *testing.T) {
	old := userDelay
	userDelay = 200 * time.Millisecond
	t.Cleanup(func() { userDelay = old })
	for name, start := range starts {
		for _, script := range []string{"trap 'kill 0' EXIT; true", "kill -KILL 0", "exit 100"} {
			if err := runApart(start, script, io.Discard, io.Discard); err == nil || errors.Is(err, errInterrupted) {
				t.Errorf("%s, %s: got %v", name, script, err)
			}
		}
	}
}

// TestApartLetsProgramsTidyUp: after an interrupt a program first gets SIGTERM and time to act on it.
func TestApartLetsProgramsTidyUp(t *testing.T) {
	for name, start := range starts {
		file := filepath.Join(t.TempDir(), "file")
		go func() {
			waitFor(t, file, "a")
			_ = syscall.Kill(os.Getpid(), syscall.SIGINT)
		}()
		script := `trap 'sleep 0.5; echo tidy >> "` + file + `"; exit' TERM; echo a > "` + file + `"; while :; do sleep 0.05; done`
		if err := runApart(start, script, io.Discard, io.Discard); err != errInterrupted {
			t.Errorf("%s: got %v", name, err)
		}
		if b, _ := os.ReadFile(file); string(b) != "a\ntidy\n" {
			t.Errorf("%s: the program could not tidy up: %q", name, b)
		}
	}
}

// TestApartInterruptedBefore: an interrupt that comes before the program begins is not lost.
func TestApartInterruptedBefore(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	err := runApart(func(ctx context.Context, script string) *exec.Cmd {
		_ = syscall.Kill(os.Getpid(), syscall.SIGINT)
		<-ctx.Done()
		return bash(ctx, script)
	}, "echo ran > '"+file+"'", io.Discard, io.Discard)
	if _, statErr := os.Stat(file); err != errInterrupted || !os.IsNotExist(statErr) {
		t.Errorf("got %v; ran: %v", err, statErr)
	}
}

// TestInstallerFixture is a compiled subprocess: an installer that is killed.
func TestInstallerFixture(t *testing.T) {
	if name := os.Getenv("DESKINSTALL_KILLED"); name != "" {
		_ = runApart(starts[name], busy(os.Getenv("DESKINSTALL_KILLED_FILE")), io.Discard, io.Discard)
		os.Exit(1)
	}
}

// TestApartKilled: a killed installer leaves nothing of the user's part at work either.
func TestApartKilled(t *testing.T) {
	for name := range starts {
		t.Run(name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "file")
			cmd := exec.Command(os.Args[0], "-test.run=^TestInstallerFixture$")
			cmd.Env = append(os.Environ(), "DESKINSTALL_KILLED="+name, "DESKINSTALL_KILLED_FILE="+file)
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			waitFor(t, file, "a")
			waitFor(t, file, "b")
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			for range 20 {
				if quiet(file) {
					return
				}
			}
			t.Error("the user's program works on")
		})
	}
}

// TestAwayFixture is a compiled subprocess: a program that leaves its group and session.
func TestAwayFixture(t *testing.T) {
	if os.Getenv("DESKINSTALL_AWAY") == "" {
		return
	}
	_, err := syscall.Setsid()
	fmt.Println(os.Getpid(), err)
	time.Sleep(time.Minute)
	os.Exit(0)
}

// TestApartSaysWhatItCouldNotEnd: the caller waits for the whole delay for a program that left the
// process group, 5 seconds, not longer, and is told, also when its output goes elsewhere.
func TestApartSaysWhatItCouldNotEnd(t *testing.T) {
	t.Setenv("DESKINSTALL_AWAY", "1")
	for name, to := range map[string]string{"with our output": " | tee '%s'", "with its own output": " > '%s' 2>/dev/null"} {
		t.Run(name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "file")
			sent := make(chan time.Time, 1)
			go func() {
				waitFor(t, file, "<nil>")
				sent <- time.Now()
				_ = syscall.Kill(os.Getpid(), syscall.SIGINT)
			}()
			err := runApart(bash, "'"+os.Args[0]+"' -test.run='^TestAwayFixture$'"+fmt.Sprintf(to, file), io.Discard, io.Discard)
			if waited := time.Since(<-sent); !errors.Is(err, errInterrupted) || !strings.Contains(err.Error(), "may still be running") || waited < 5*time.Second || waited > 9*time.Second {
				t.Errorf("%v after %v", err, waited)
			}
			b, _ := os.ReadFile(file)
			pid, _, _ := strings.Cut(string(b), " ")
			if n, _ := strconv.Atoi(pid); n > 1 {
				_ = syscall.Kill(n, syscall.SIGKILL)
			}
		})
	}
}

// TestPinnedInterruptedSync: the whole command, interrupted during the plugin sync and repeated
// at once: the second sync never runs beside the first.
func TestPinnedInterruptedSync(t *testing.T) {
	for name, start := range starts {
		t.Run(name, func(t *testing.T) {
			f := newPinnedFixture(t)
			f.p.asUser = func(_, script string, stdout, stderr io.Writer) error { return runApart(start, script, stdout, stderr) }
			file := filepath.Join(plainDir(t), "file")
			f.syncScript(busy(file) + "\n")
			go func() {
				waitFor(t, file, "a")
				waitFor(t, file, "b")
				_ = syscall.Kill(os.Getpid(), syscall.SIGINT)
			}()
			if code := f.p.exit(options{pinned: f.checkout}); code != 7 || !strings.Contains(f.out.String(), "v1.0.2 is installed, but") {
				t.Errorf("exit %d\n%s", code, &f.out)
			}
			f.syncScript("echo second >> '" + file + "'; sleep 0.5\n")
			f.p.installed = "v1.0.2"
			if code := f.p.exit(options{pinned: f.checkout}); code != 0 {
				t.Errorf("repeat: exit %d\n%s", code, &f.out)
			}
			if b, _ := os.ReadFile(file); !strings.HasSuffix(string(b), "second\n") {
				t.Error("the first sync worked on beside the second")
			}
		})
	}
}

// TestPinnedOneAtATime: while one install works, whatever it is doing, a second is refused and
// changes nothing; the first ends well and leaves one whole release.
func TestPinnedOneAtATime(t *testing.T) {
	before := -1 // how many steps the first had begun when the last case's second run came
	for _, during := range []string{"fetch --quiet", "download", ".next/statusgen --version", "swap", "command -v", "plugin-sync --repo"} {
		t.Run(during, func(t *testing.T) {
			f := newPinnedFixture(t)
			f.syncScript("exit 0\n")
			second := *f.p
			second.stdout, second.stderr = io.Discard, io.Discard
			var tried error
			steps, at := 0, -1
			step := func(now string) {
				if strings.Contains(now, during) && at < 0 {
					at = steps
					tried = second.run(f.checkout, false)
				}
				steps++
			}
			first := *f.p
			first.asUser = func(user, script string, stdout, stderr io.Writer) error {
				step(script)
				return f.p.asUser(user, script, stdout, stderr)
			}
			first.fetch = func(url string) ([]byte, error) { step("download"); return f.p.fetch(url) }
			first.swap = func(a, b string) error { step("swap"); return f.p.swap(a, b) }
			if err := first.run(f.checkout, false); err != nil {
				t.Fatalf("first: %v\n%s", err, &f.out)
			}
			if at <= before {
				t.Errorf("the second run came at step %d, not after step %d of the case before", at, before)
			}
			before = at
			if tried == nil || !strings.Contains(tried.Error(), "another install is running") {
				t.Errorf("second: %v", tried)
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

// TestLockFileOfAnother: a lock file that belongs to another account is refused.
func TestLockFileOfAnother(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "bin")
	f, err := lockInstall(bin)
	if err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	t.Cleanup(func() { ownUID = os.Geteuid })
	ownUID = func() int { return os.Geteuid() + 1 }
	if f, err := lockInstall(bin); err == nil {
		_ = f.Close()
		t.Error("accepted")
	}
}

// TestPinnedInterruptStops: an interrupt while the user's shell is asked for its programs ends the
// run before the plugin sync, and the answer says that the release is installed.
func TestPinnedInterruptStops(t *testing.T) {
	f := newPinnedFixture(t)
	real, synced := f.p.asUser, false
	f.p.asUser = func(user, script string, stdout, stderr io.Writer) error {
		if strings.Contains(script, "command -v") {
			return errInterrupted
		}
		synced = synced || strings.Contains(script, "plugin-sync")
		return real(user, script, stdout, stderr)
	}
	if code := f.p.exit(options{pinned: f.checkout}); code != exitNotSynced || synced || !strings.Contains(f.out.String(), "v1.0.2 is installed, but") {
		t.Errorf("exit %d, synced %v\n%s", code, synced, &f.out)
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
		"one program absent": {func(f *pinnedFixture) { _ = os.Remove(filepath.Join(f.p.bin, "newtool")) }, "newtool: no such file"},
		"a link to the same bytes": {func(f *pinnedFixture) {
			file, moved := filepath.Join(f.p.bin, "newtool"), filepath.Join(plainDir(f.t), "newtool")
			f.write(moved, []byte(f.installed()["newtool"]))
			if err := errors.Join(os.Remove(file), os.Symlink(moved, file)); err != nil {
				f.t.Fatal(err)
			}
		}, "has the mode L"},
		"one cannot be run":    {func(f *pinnedFixture) { _ = os.Chmod(filepath.Join(f.p.bin, "newtool"), 0o644) }, "has the mode -rw-r--r--"},
		"others can write one": {func(f *pinnedFixture) { _ = os.Chmod(filepath.Join(f.p.bin, "newtool"), 0o777) }, "has the mode -rwxrwxrwx"},
		"one is another's": {func(f *pinnedFixture) {
			asked := false
			f.p.owned = func(path string) error {
				if path == filepath.Join(f.p.bin, "newtool") && !asked {
					asked = true
					return errors.New("is owned by another")
				}
				return nil
			}
		}, "others can change"},
		"a manifest others can write": {func(f *pinnedFixture) { _ = os.Chmod(filepath.Join(f.p.bin, destManifestName), 0o666) }, "has the mode -rw-rw-rw-"},
		"a manifest nobody can read":  {func(f *pinnedFixture) { _ = os.Chmod(filepath.Join(f.p.bin, destManifestName), 0o600) }, "has the mode -rw-------"},
		"a linked manifest": {func(f *pinnedFixture) {
			file, moved := filepath.Join(f.p.bin, destManifestName), filepath.Join(plainDir(f.t), "list")
			if err := errors.Join(os.Rename(file, moved), os.Symlink(moved, file)); err != nil {
				f.t.Fatal(err)
			}
		}, "has the mode L"},
		"no manifest":      {func(f *pinnedFixture) { _ = os.Remove(filepath.Join(f.p.bin, destManifestName)) }, destManifestName},
		"another manifest": {func(f *pinnedFixture) { f.write(filepath.Join(f.p.bin, destManifestName), nil) }, "whole release"},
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
	if code := f.p.exit(o); code != 7 || !strings.Contains(f.out.String(), "main has no tools/plugin-sync.sh") {
		t.Errorf("no script for the named folders: %d\n%s", code, &f.out)
	}
	f.syncScript("printf '%s|%s' \"$CLAUDE_CONFIG_DIRS\" \"$CELLS_ROOT\" > '" + got + "'\n")
	code := f.p.exit(o)
	if b, _ := os.ReadFile(got); code != 0 || string(b) != dirs+"|"+cells {
		t.Errorf("%d, the sync got %q\n%s", code, b, &f.out)
	}
	f.syncScript("exit 1\n")
	if code := f.p.exit(o); code != 7 { // the documented number, which other programs rely on
		t.Errorf("failed sync: %d, want 7", code)
	}
	f.p.installed = "v1.0.10"
	if code := f.p.exit(o); code != 5 {
		t.Errorf("refusal: %d, want 5", code)
	}
}

// TestPinnedSyncUnreadable: a sync script that is there but cannot be read is no clean sync.
func TestPinnedSyncUnreadable(t *testing.T) {
	f := newPinnedFixture(t)
	f.syncScript("exit 0\n")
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
