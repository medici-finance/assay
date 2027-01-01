package deskkit

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
)

// An empty directory stands for both a hidepid mount that hides the pid and a
// /proc that is not mounted: the record is missing while the process runs.
//
// regression: #9554
func TestMissingProcRecord(t *testing.T) {
	ended := exec.Command("/bin/true")
	if err := ended.Run(); err != nil {
		t.Fatal(err)
	}
	reads := map[string]func(string, int) (string, error){"start": procStartIn, "command": procCommandIn}
	for name, read := range reads {
		for _, proc := range []string{t.TempDir(), filepath.Join(t.TempDir(), "unmounted")} {
			if _, err := read(proc, os.Getpid()); !errors.Is(err, errCouldNotCheck) || errors.Is(err, errProcessGone) {
				t.Errorf("%s of a running process with no record: err = %v, want could-not-check", name, err)
			}
			if _, err := read(proc, ended.Process.Pid); !errors.Is(err, errProcessGone) {
				t.Errorf("%s of a reaped process: err = %v, want gone", name, err)
			}
		}
	}
}

// regression: #9554
func TestProcStartThreads(t *testing.T) {
	for _, c := range []struct {
		state   string
		threads int
		gone    bool
	}{{"S", 1, false}, {"Z", 0, true}, {"Z", 1, true}, {"X", 1, true}, {"Z", 3, false}} {
		proc, pid := t.TempDir(), os.Getpid()
		dir := filepath.Join(proc, strconv.Itoa(pid))
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		record := fmt.Sprintf("9 (a) b) %s 1 9 9 0 -1 0 0 0 0 0 0 0 0 0 20 0 %d 0 77 0\n", c.state, c.threads)
		if err := os.WriteFile(filepath.Join(dir, "stat"), []byte(record), 0o600); err != nil {
			t.Fatal(err)
		}
		start, err := procStartIn(proc, pid)
		if errors.Is(err, errProcessGone) != c.gone || !c.gone && (err != nil || start != "77") {
			t.Errorf("state %s with %d threads: start %q err %v, want gone %t", c.state, c.threads, start, err, c.gone)
		}
	}
}
