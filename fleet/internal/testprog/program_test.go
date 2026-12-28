package testprog

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// A program can be started as soon as it is written, whatever else is being started. Every test that writes one does it with Write.
func TestAProgramCanBeStartedAtOnce(t *testing.T) {
	t.Parallel()
	stop, dir := make(chan struct{}), t.TempDir()
	var others sync.WaitGroup
	for range 2 {
		others.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
					_ = exec.Command("true").Run()
				}
			}
		})
	}
	for range 40 {
		p := filepath.Join(dir, "p")
		if err := Write(p, []byte("#!/bin/sh\n"+strings.Repeat("#", 1<<20))); err != nil {
			t.Fatal(err)
		}
		if err := exec.Command(p).Run(); err != nil {
			t.Error(err)
			break
		}
		_ = os.Remove(p)
	}
	close(stop)
	others.Wait()
	_ = filepath.WalkDir("../..", func(p string, _ os.DirEntry, _ error) error {
		if b, _ := os.ReadFile(p); strings.HasSuffix(p, "_test.go") && !strings.Contains(p, "/forge/") { // those of forge are still to be changed
			for l := range strings.Lines(string(b)) {
				if strings.Contains(l, "os.Write"+"File(") && strings.Contains(l, ", 0o"+"7") {
					t.Errorf("%s writes a program without testprog.Write: %s", p, strings.TrimSpace(l))
				}
			}
		}
		return nil
	})
}
