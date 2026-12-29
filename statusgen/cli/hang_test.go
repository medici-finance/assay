//go:build unix

package cli

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/internal/gittest"
)

// hangs is a repository whose remote never answers, and the size of what its transport writes meanwhile.
func hangs(t *testing.T) (r repo, size func() int64) {
	r = newRepo(t)
	bin := repo{T: t, dir: t.TempDir()}
	beat := filepath.Join(bin.dir, "beat")
	size = func() int64 {
		if i, err := os.Stat(beat); err == nil {
			return i.Size()
		}
		return 0
	}
	// It goes on until this folder does not want it any more.
	bin.write("go-on", "")
	bin.write("git-remote-hang", "#!/bin/sh\nwhile [ -e '"+bin.dir+"/go-on' ]; do echo >> '"+beat+"'; sleep 0.1; done\n")
	t.Cleanup(func() { _ = os.Remove(filepath.Join(bin.dir, "go-on")) })
	if err := os.Chmod(filepath.Join(bin.dir, "git-remote-hang"), 0o755); err != nil {
		t.Fatal(err)
	}
	r.git("config", "remote.origin.url", "hang://example.invalid/acme/app.git")
	t.Setenv("PATH", bin.dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return r, size
}

// A read that gets no answer ends with everything that it started.
func TestAReadLeavesNothingRunning(t *testing.T) {
	r, size := hangs(t)
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		defer cancel()
		started(size)
	}()
	_, err := (&Call{Ctx: ctx, Env: os.Environ()}).git(r.dir, "ls-remote", "origin")
	if err == nil || !strings.Contains(err.Error(), "git ls-remote: this program was told to end") {
		t.Errorf("it says %v", err)
	}
	was := size()
	if was == 0 {
		t.Fatal("the transport did not start")
	}
	if time.Sleep(time.Second); size() != was {
		t.Error("the transport is still running")
	}
}

// asProgram makes this test, started again by itself, the program with that command line.
func asProgram() {
	if args := os.Getenv("RUN_AS_STATUSGEN"); args != "" {
		os.Args = append(os.Args[:1], strings.Split(args, "\n")...)
		os.Exit(Main("v9"))
	}
}

func program(t *testing.T, args ...string) *exec.Cmd {
	cmd := exec.Command(os.Args[0], "-test.run", "^"+t.Name()+"$")
	cmd.Env = append(os.Environ(), "DESK_LOOP=", "DESK_SESSION=", "RUN_AS_STATUSGEN="+strings.Join(args, "\n"))
	return cmd
}

// endedBy: the program ended by the signal, and what its read had started ended too.
func endedBy(t *testing.T, cmd *exec.Cmd, s syscall.Signal, size func() int64) {
	t.Helper()
	_ = cmd.Wait()
	if ws, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); !ok || !ws.Signaled() || ws.Signal() != s {
		t.Errorf("%v: it ended with %v", s, cmd.ProcessState)
	}
	was := size()
	if was == 0 {
		t.Fatal("the transport did not start")
	}
	if time.Sleep(time.Second); size() != was {
		t.Errorf("%v: the transport is still running", s)
	}
}

func started(size func() int64) {
	for i := 0; i < 1000 && size() == 0; i++ {
		time.Sleep(20 * time.Millisecond)
	}
}

// So does one whose program is told to end, and that program then ends by the signal.
func TestAProgramToldToEndLeavesNothingRunning(t *testing.T) {
	asProgram()
	for _, s := range []syscall.Signal{syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT} {
		r, size := hangs(t)
		cmd := program(t, "--next-up", "--root", r.dir)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		started(size)
		if err := cmd.Process.Signal(s); err != nil {
			t.Fatal(err)
		}
		endedBy(t, cmd, s, size)
	}
}

// The same goes for the history, which the tree reads itself, several reads at once.
func TestAHangingHistoryEndsWithTheProgram(t *testing.T) {
	asProgram()
	r, bin := newRepo(t), repo{T: t, dir: t.TempDir()}
	beat := filepath.Join(bin.dir, "beat")
	size := func() int64 {
		if i, err := os.Stat(beat); err == nil {
			return i.Size()
		}
		return 0
	}
	bin.write("go-on", "")
	t.Cleanup(func() { _ = os.Remove(filepath.Join(bin.dir, "go-on")) })
	gittest.Answer(t)(`*\ log\ *|*remote.origin.url*`, "while [ -e '"+bin.dir+"/go-on' ]; do echo >> '"+beat+"'; sleep 0.1; done")
	cmd := program(t, "queue", "--root", r.dir)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	started(size)
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	endedBy(t, cmd, syscall.SIGTERM, size)
}
