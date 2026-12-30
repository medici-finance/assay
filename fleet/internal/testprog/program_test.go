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

// told keeps what a test would do.
type told struct {
	testing.TB
	did string
}

func (*told) Helper()        {}
func (t *told) Skip(...any)  { t.did = "skip" }
func (t *told) Fatal(...any) { t.did = "fail" }

func TestWithoutADatabase(t *testing.T) {
	for _, k := range []struct{ dsn, ci, did string }{{"", "", "skip"}, {"", "true", "fail"}, {"postgres://x", "true", ""}, {"postgres://x", "", ""}} {
		t.Setenv("FLEET_TEST_DSN", k.dsn)
		t.Setenv("CI", k.ci)
		one := &told{}
		if dsn := Database(one); dsn != k.dsn || one.did != k.did {
			t.Errorf("%+v: %q %q", k, dsn, one.did)
		}
	}
	// Whoever asks for the database asks here.
	_ = filepath.WalkDir("../..", func(p string, _ os.DirEntry, _ error) error {
		if b, _ := os.ReadFile(p); strings.HasSuffix(p, "_test.go") && !strings.Contains(p, "/control/") && strings.Contains(string(b), `Getenv("FLEET_TEST_`+`DSN")`) {
			t.Errorf("%s reads FLEET_TEST_DSN without testprog.Database", p)
		}
		return nil
	})
}
