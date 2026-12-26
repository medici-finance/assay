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
		for i := 0; i < 1000 && size() == 0; i++ {
			time.Sleep(20 * time.Millisecond)
		}
	}()
	_, err := (&Call{Ctx: ctx, Env: os.Environ()}).git(r.dir, "ls-remote", "origin")
	if err == nil || !strings.Contains(err.Error(), "git ls-remote: no answer in ") {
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

// So does one whose program is told to end, and that program then ends by the signal.
func TestAProgramToldToEndLeavesNothingRunning(t *testing.T) {
	if dir := os.Getenv("READ_THAT_HANGS"); dir != "" {
		_, err := (&Call{Ctx: context.Background(), Env: os.Environ()}).git(dir, "ls-remote", "origin")
		t.Fatalf("it went on: %v", err)
	}
	for _, s := range []syscall.Signal{syscall.SIGTERM, syscall.SIGHUP} {
		t.Run(s.String(), func(t *testing.T) {
			r, size := hangs(t)
			cmd := exec.Command(os.Args[0], "-test.run", "^TestAProgramToldToEndLeavesNothingRunning$")
			cmd.Env = append(os.Environ(), "READ_THAT_HANGS="+r.dir)
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			for i := 0; i < 1000 && size() == 0; i++ {
				time.Sleep(20 * time.Millisecond)
			}
			if err := cmd.Process.Signal(s); err != nil {
				t.Fatal(err)
			}
			_ = cmd.Wait()
			if ws, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); !ok || ws.Signal() != s {
				t.Errorf("it ended with %v", cmd.ProcessState)
			}
			was := size()
			if was == 0 {
				t.Fatal("the transport did not start")
			}
			if time.Sleep(time.Second); size() != was {
				t.Error("the transport is still running")
			}
		})
	}
}
