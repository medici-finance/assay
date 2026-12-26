//go:build unix

package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A read that gets no answer ends with everything that it started.
func TestAReadLeavesNothingRunning(t *testing.T) {
	r := newRepo(t)
	bin := repo{T: t, dir: t.TempDir()}
	beat := filepath.Join(bin.dir, "beat")
	size := func() int64 {
		if i, err := os.Stat(beat); err == nil {
			return i.Size()
		}
		return 0
	}
	// It goes on until this folder does not want it any more.
	bin.write("go-on", "")
	bin.write("git-remote-hang", "#!/bin/sh\nwhile [ -e '"+bin.dir+"/go-on' ]; do echo >> '"+beat+"'; sleep 0.1; done\n")
	defer os.Remove(filepath.Join(bin.dir, "go-on"))
	if err := os.Chmod(filepath.Join(bin.dir, "git-remote-hang"), 0o755); err != nil {
		t.Fatal(err)
	}
	r.git("config", "remote.origin.url", "hang://example.invalid/acme/app.git")
	t.Setenv("PATH", bin.dir+string(os.PathListSeparator)+os.Getenv("PATH"))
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
