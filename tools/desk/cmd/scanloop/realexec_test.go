package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// regression: #1515
func TestRealExecReadsTheAnswerOnly(t *testing.T) {
	bin := t.TempDir()
	put := func(body string) {
		if err := os.WriteFile(filepath.Join(bin, "statusgen"), []byte("#!/bin/sh\n"+body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	put(`echo "a notice" >&2; echo answer`)
	if out, err := RealExec(bin, "statusgen", "x"); err != nil || out != "answer\n" {
		t.Errorf("a notice on stderr came into the answer: %q, %v", out, err)
	}
	put("echo the reason >&2; exit 2")
	if _, err := RealExec(bin, "statusgen", "x"); err == nil || !strings.Contains(err.Error(), "the reason") {
		t.Errorf("the reason of a failure is lost: %v", err)
	}
}

func TestExecMonitorReadsTheReportOnly(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	for _, tc := range []struct{ exit, want string }{{"0", "MONITOR-ARMED: 0\n"}, {"2", "MONITOR-ARMED: 0\na notice\n"}} {
		body := "#!/bin/sh\necho a notice >&2; echo MONITOR-ARMED: 0; exit " + tc.exit + "\n"
		if err := os.WriteFile(filepath.Join(bin, "deskmonitor"), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
		if out, code, err := execMonitor(Poller{}, os.Environ()); err != nil || strconv.Itoa(code) != tc.exit || out != tc.want {
			t.Errorf("exit %s: %q, %d, %v", tc.exit, out, code, err)
		}
	}
}
