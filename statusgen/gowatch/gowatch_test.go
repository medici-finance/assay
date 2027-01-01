package gowatch

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestHollow(t *testing.T) {
	for notes, want := range map[string]bool{
		"":                                       false,
		`ran "A"`:                                false,
		`none "A"`:                               true,
		"none \"A\"\n":                           true,
		"none \"A\"\nran \"A\"\n":                false,
		"ran \"A\"\nnone \"A\"\n":                false,
		"ran \"A\"\nnone \"B\"\n":                true,
		"none \"\"\n":                            true,
		"nonsense\nnone A\nsome \"A\"\n\x00":     false,
		"ran \"B\"\nnone \"A\\nran \\\"A\"\n":    true,
		"nonsense\nnone \"A\"\nran \"A\" more\n": true,
	} {
		if got := Hollow([]byte(notes)); got != want {
			t.Errorf("%q: got %v", notes, got)
		}
	}
}

func TestAsked(t *testing.T) {
	for args, want := range map[string]struct {
		filter string
		watch  bool
	}{
		"test ./...":                    {"", true},
		"test -run TestA ./a":           {"TestA", true},
		"test ./a --run=TestA=b":        {"TestA=b", true},
		"test -test.run TestA":          {"TestA", true},
		"-C x test -run=A":              {"A", true},
		"-C=x test -run=A":              {"A", true},
		"test -run":                     {"", true},
		"test -run A ./a -args -run=B":  {"A", true},
		"test -count=1 -v ./a -args -c": {"", true},
		"test -run ^$ -bench . ./a":     {"^$", false},
		"test -c ./a":                   {"", false},
		"test -list . ./a":              {"", false},
		"build ./test":                  {"", false},
		"-C test":                       {"", false},
		"":                              {"", false},
	} {
		if f, w := asked(strings.Fields(args)); f != want.filter || w != want.watch {
			t.Errorf("%s: got %q, %v", args, f, w)
		}
	}
}

func TestTee(t *testing.T) {
	const (
		warn = "testing: warning: no tests to run\n"
		none = warn + "PASS\nok  \tm/b\t0.003s [no tests to run]\n"
	)
	say := func(pkg, line string) string {
		b, err := json.Marshal(map[string]string{"Action": "output", "Package": pkg, "Output": line})
		if err != nil {
			t.Fatal(err)
		}
		return string(b) + "\n"
	}
	for out, want := range map[string]bool{
		"":                             false,
		none:                           false,
		none + "ok  \tm/a\t0.003s\n":   true,
		"ok  \tm/a\t(cached)\n" + none: true,
		"ok  \tm/a\t0.1s\tcoverage: 80.0% of statements\n":                                             true,
		"ok  \tm/a\t0.1s\tcoverage: 0.0% of statements [no tests to run]\n":                            false,
		"?   \tm/a\t[no test files]\n":                                                                 false,
		"FAIL\tm/a\t0.1s\n":                                                                            false,
		strings.Repeat("x", 3*longest) + "\nok  \tm/a\t0.1s\n":                                         true,
		"=== RUN   TestSelf\n" + warn + "PASS\n--- PASS: TestSelf (0.01s)\n" + none:                    true,
		"    --- SKIP: TestSelf/one (0.00s)\n" + none:                                                  true,
		say("m/a", "--- PASS: TestSelf (0.01s)\n") + say("m/a", "ok  \tm/a\t0.1s [no tests to run]\n"): true,
		// As go says it when no package is among its arguments.
		warn + "PASS\nok  \tm/a\t0.1s\n":                                          false,
		warn + "PASS\ncoverage: 1.0% of statements\nok  \tm/a\t0.1s\n":            false,
		warn + "PASS\nok  \tm/x\t0.1s\nPASS\nok  \tm/a\t0.1s\n":                   true,
		warn + "more\nPASS\nok  \tm/a\t0.1s\n":                                    true,
		say("m/a", warn) + say("m/a", "PASS\n") + say("m/a", "ok  \tm/a\t0.1s\n"): false,
		say("m/b", warn) + say("m/a", "ok  \tm/a\t0.1s\n"):                        true,
		say("m/b", "ok  \tm/b\t0.003s [no tests to run]\n"):                       false,
	} {
		var got bytes.Buffer
		w := &tee{to: &got}
		for _, b := range []byte(out) { // go writes as it likes
			_, _ = w.Write([]byte{b})
		}
		whole := &tee{to: &bytes.Buffer{}}
		_, _ = whole.Write([]byte(out))
		if w.ran != want || whole.ran != want || got.String() != out {
			t.Errorf("%q: got %v, %v", out, w.ran, whole.ran)
		}
	}
}

// inFrontOf puts this test's own program before a go that is the given script. It returns a shell command.
func inFrontOf(t *testing.T, script, run string) (*exec.Cmd, string) {
	t.Helper()
	front, back := t.TempDir(), t.TempDir()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(self, filepath.Join(front, Name)); err != nil {
		t.Fatal(err)
	}
	notes := filepath.Join(front, Notes)
	if err := os.WriteFile(notes, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(back, Name), []byte("#!/bin/bash\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", "-c", run)
	cmd.Dir, cmd.Env = t.TempDir(), append(os.Environ(), "PATH="+front+":"+back+":"+os.Getenv("PATH"))
	return cmd, notes
}

func TestNothingElseChanges(t *testing.T) {
	const ok = `printf 'ok  \tm/a\t0.1s\n'; `
	for name, c := range map[string]struct{ script, run, stdout, stderr, notes string }{
		"output and exit": {`echo out; echo "$@" >&2; exit 3`, `go test -run A "b c"; echo $?`, "out\n3\n", "test -run A b c\n", ""},
		"order of both":   {`for i in 1 2 3 4 5; do echo o$i; echo e$i >&2; done`, "go test 2>&1", "o1\ne1\no2\ne2\no3\ne3\no4\ne4\no5\ne5\n", "", "none \"\"\n"},
		"input":           {`cat`, `echo in | go test`, "in\n", "", "none \"\"\n"},
		"other commands":  {`echo $0 "$@"; exit 4`, `cd / && go build x | sed 's,.*/,,'; echo ${PIPESTATUS[0]}`, "go build x\n4\n", "", ""},
		"open files":      {`echo x >&7`, `go test 7>f; cat f`, "x\n", "", "none \"\"\n"},
		"killed":          {`kill -TERM $$`, `go test; echo $?`, "143\n", "", ""},
		"aborted":         {`kill -ABRT $$`, `go test; echo $?`, "134\n", "", ""},
		"reader gone":     {`while echo y; do :; done 2>/dev/null; exit 1`, `go test | head -1`, "y\n", "", ""},
		"left behind":     {ok + `sleep 60 2>/dev/null & exit 0`, `go test -run A | cat`, "ok  \tm/a\t0.1s\n", "", "ran \"A\"\n"},
		"often":           {ok, `for i in 1 2 3; do go test -run A; go test -run B; done >f`, "", "", "ran \"A\"\nran \"B\"\n"},
		"failed beside":   {ok + `exit 1`, `go test -run A >f; echo $?`, "1\n", "", "ran \"A\"\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			cmd, notes := inFrontOf(t, c.script, c.run)
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			start := time.Now()
			_ = cmd.Run()
			b, _ := os.ReadFile(notes)
			if took := time.Since(start); stdout.String() != c.stdout || !strings.HasSuffix(stderr.String(), c.stderr) || string(b) != c.notes || took > 30*time.Second {
				t.Errorf("after %v: %q, %q, notes %q", took, &stdout, &stderr, b)
			}
		})
	}
}

func TestSignalIsPassedOn(t *testing.T) {
	cmd, notes := inFrontOf(t, `trap 'echo caught; exit 5' TERM; echo ready; for i in {1..200}; do sleep 0.1; done`, `exec go test -run A`)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 64)
	if n, _ := out.Read(b); string(b[:n]) != "ready\n" {
		t.Errorf("got %q", b[:n])
	}
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	n, _ := out.Read(b)
	_ = cmd.Wait()
	left, _ := os.ReadFile(notes)
	if string(b[:n]) != "caught\n" || cmd.ProcessState.ExitCode() != 5 || len(left) != 0 {
		t.Errorf("%q, exit %d, notes %q", b[:n], cmd.ProcessState.ExitCode(), left)
	}
}

func TestTwoInFront(t *testing.T) {
	inner, first := inFrontOf(t, `echo real; exit 0`, `go test -run A`)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	outer := t.TempDir()
	if err := os.WriteFile(filepath.Join(outer, Name), body, 0o755); err != nil {
		t.Fatal(err)
	}
	path := inner.Env[len(inner.Env)-1]
	for _, c := range []struct{ path, notes string }{
		{"PATH=" + outer + ":" + strings.TrimPrefix(path, "PATH="), "none \"A\"\n"},
		{path + ":" + outer, "none \"A\"\n"},
	} {
		inner.Env[len(inner.Env)-1] = c.path
		cmd := exec.Command("bash", "-c", "go test -run A")
		cmd.Env = inner.Env
		out, err := cmd.CombinedOutput()
		if b, _ := os.ReadFile(first); string(out) != "real\n" || err != nil || string(b) != c.notes {
			t.Errorf("%q, %v, notes %q", out, err, b)
		}
	}
}

func TestEmptyFilters(t *testing.T) {
	got := Empty([]byte("none \"C\"\nran \"A\"\nnone \"A\"\nnone \"^B$\"\nnone \"C\"\n"))
	if !slices.Equal(got, []string{"C", "^B$"}) {
		t.Errorf("got %q", got)
	}
}
