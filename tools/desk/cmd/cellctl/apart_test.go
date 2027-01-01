package main

import (
	"cmp"
	"flag"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

const envApart = "CELLCTL_TEST_APART"

// A line of `-test.v=test2json` on the begin or the end of a test; the mark is there wherever a test's
// own output stopped.
var apartLine = regexp.MustCompile(`(?m)\x16(=== RUN|--- PASS:|--- FAIL:|--- SKIP:) +(\S+)`)

// inOwnProcess runs the test t in a process of its own, beside others, and gives t and its subtests the verdicts
// from there. It is for a test of some seconds that cannot be parallel, because it changes the environment,
// the standard streams or the variables of this package. In that process it returns false, and the test
// does its work:
//
//	if inOwnProcess(t) {
//		return
//	}
//
// It also returns false where a single subtest or the coverage is asked for. Not for a test that needs
// the built cellctl: each process would build it again.
func inOwnProcess(t *testing.T) bool {
	t.Helper()
	if os.Getenv(envApart) != "" || testing.CoverMode() != "" || strings.Contains(flag.Lookup("test.run").Value.String(), "/") {
		return false
	}
	t.Parallel()
	args := []string{"-test.run=^" + t.Name() + "$", "-test.v=test2json", "-test.count=1", "-test.paniconexit0"}
	if testing.Short() {
		args = append(args, "-test.short")
	}
	if end, ok := t.Deadline(); ok { // it says itself where it hangs, before this process is ended
		args = append(args, "-test.timeout="+max(time.Until(end)-5*time.Second, time.Second).String())
	}
	cmd := exec.CommandContext(t.Context(), os.Args[0], args...)
	cmd.Env = append(os.Environ(), envApart+"=1")
	cmd.WaitDelay = 10 * time.Second // for a program that it left behind with its output
	raw, err := cmd.CombinedOutput()
	out := string(raw)
	skipped := apartVerdicts(t, out)
	if err != nil && !t.Failed() {
		t.Errorf("no test failed there, but the process did: %v", err)
	}
	if testing.Verbose() || t.Failed() {
		t.Log(strings.ReplaceAll(out, "\x16", ""))
	}
	if skipped {
		t.Skip("skipped there")
	}
	return true
}

// apartVerdicts gives t and its subtests what out says of them; of t itself it returns whether it was skipped.
func apartVerdicts(t *testing.T, out string) (skipped bool) {
	t.Helper()
	var ran []string
	verdict := map[string]string{}
	for _, m := range apartLine.FindAllStringSubmatch(out, -1) {
		if m[1] == "=== RUN" {
			ran = append(ran, m[2])
			verdict[m[2]] = "it did not end"
		} else {
			verdict[m[2]] = m[1]
		}
	}
	above := func(name string) string { // a subtest's own name can have a slash
		for {
			i := strings.LastIndexByte(name, '/')
			if i < 0 {
				return ""
			}
			if name = name[:i]; verdict[name] != "" {
				return name
			}
		}
	}
	var tell func(t *testing.T)
	tell = func(t *testing.T) {
		name := t.Name()
		for _, sub := range ran {
			if above(sub) == name {
				t.Run(sub[len(name)+1:], func(t *testing.T) {
					if t.Name() != sub {
						t.Errorf("this stands for %s", sub)
					}
					if tell(t); verdict[sub] == "--- SKIP:" {
						t.Skip("skipped there")
					}
				})
			}
		}
		if v := verdict[name]; v != "--- PASS:" && v != "--- SKIP:" {
			t.Errorf("in its own process: %s", cmp.Or(v, "it never ran"))
		}
	}
	tell(t)
	return verdict[t.Name()] == "--- SKIP:"
}

// TestApartFixture is what the next test looks at.
func TestApartFixture(t *testing.T) {
	how := os.Getenv("CELLCTL_TEST_APART_FIXTURE")
	if how == "" {
		t.Skip("only the test below starts it")
	}
	if inOwnProcess(t) {
		return
	}
	t.Setenv("CELLCTL_TEST_APART_FIXTURE", "changed")
	t.Run("one/two words", func(t *testing.T) {
		_, _ = os.Stdout.WriteString("no newline at the end")
		t.Run("deep", func(t *testing.T) {
			switch how {
			case "fails":
				t.Error("planted")
			case "ends":
				os.Exit(0)
			case "panics":
				panic("planted")
			case "skips":
				t.Skip("planted")
			}
		})
	})
	if how == "leaves" {
		cmd := exec.Command("sleep", "30")
		cmd.Stdout = os.Stdout
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		_, _ = os.Stdout.WriteString("pid=" + strconv.Itoa(cmd.Process.Pid) + ".")
	}
}

// What a test did in its own process is what this one says of it, and nothing there passes unseen.
func TestApartTellsWhatHappened(t *testing.T) {
	const deep = "TestApartFixture/one/two_words/deep"
	for how, want := range map[string]string{
		"passes": "--- PASS: " + deep,
		"skips":  "--- SKIP: " + deep,
		"fails":  "--- FAIL: " + deep,
		"panics": "--- FAIL: " + deep,
		"ends":   "--- FAIL: " + deep,
		"leaves": "no test failed there, but the process did: exec: WaitDelay expired",
	} {
		t.Run(how, func(t *testing.T) {
			if how == "leaves" && runtime.GOOS == "windows" {
				t.Skip("could-not-check: no sleep here")
			}
			t.Parallel()
			cmd := exec.Command(os.Args[0], "-test.run=^TestApartFixture$", "-test.v")
			cmd.Env = append(os.Environ(), "CELLCTL_TEST_APART_FIXTURE="+how, envApart+"=")
			out, err := cmd.CombinedOutput()
			if m := regexp.MustCompile(`pid=(\d+)\.`).FindSubmatch(out); m != nil {
				pid, _ := strconv.Atoi(string(m[1]))
				if p, err := os.FindProcess(pid); err == nil {
					_ = p.Kill()
				}
			}
			if passed := how == "passes" || how == "skips"; (err == nil) != passed || !strings.Contains(string(out), want) {
				t.Errorf("%v\n%s", err, out)
			}
		})
	}
}
