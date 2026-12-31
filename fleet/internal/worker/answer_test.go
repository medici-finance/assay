//go:build unix

package worker

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/statusgen/fact"
)

// A run in which every test was skipped tested nothing, as one that found no test.
func TestSkippedTestsAreNoPass(t *testing.T) {
	const skip, pass = "=== RUN   TestX\n--- SKIP: TestX (0.00s)\n", "--- PASS: TestY (0.00s)\n"
	for _, c := range []struct {
		run, out string
		pass     bool
	}{
		{"go test -v ./b", skip + "PASS\nok  \ta/b\t0.003s\n", false},
		{"go test -v ./b", skip + pass + "PASS\nok  \ta/b\t0.003s\n", true},
		{"go test -v ./b", "--- PASS: TestX (0.00s)\n    --- SKIP: TestX/c (0.00s)\nPASS\nok  \ta/b\t0.003s\n", true}, // the test itself ran
		{"go test ./b", "ok  \ta/b\t0.003s\n", true},                                                                  // it does not say
		{"go test -json ./b", `{"Action":"output","Test":"TestX","Output":"--- SKIP: TestX (0.00s)\n"}` + "\n", false},
		{"go test -json ./b", `{"Output":"--- SKIP: TestX (0.00s)\n"}` + "\n" + `{"Output":"--- PASS: TestY (0.00s)\n"}` + "\n", true},
		{"go test -v ./b && go test -v ./c", pass + "ok  \ta/b\t0.003s\n" + skip + "ok  \ta/c\t0.003s\n", false},
		{"go test -v ./b && go test -v ./c", pass + "ok  \ta/b\t0.003s\n" + pass + skip + "ok  \ta/c\t0.003s\n", true},
		{"go test -v ./... && go test -v ./c", skip + "ok  \ta/b\t0.003s\n" + pass + "ok  \ta/c\t0.003s\n", true}, // one package of all has nothing for this machine
		{"python3 -m unittest", "ss\n---\nRan 2 tests in 0.000s\n\nOK (skipped=2)\n", false},
		{"python3 -m unittest", "ss.\n---\nRan 3 tests in 0.000s\n\nOK (skipped=2)\n", true},
		{"python3 -m unittest", "s\r\nRan 1 test in 0.000s\r\n\r\nOK (skipped=1)\r\n", false},
		{"python3 -m unittest", "sx\nRan 2 tests in 0.000s\n\nOK (skipped=1, expected failures=1)\n", false},
		{"python3 -m unittest", ".x\nRan 2 tests in 0.000s\n\nOK (expected failures=1)\n", true},
		{"python3 -m unittest", "s\nRan 2 tests in 0.000s\n\nOK (skipped=1)\n", true}, // no dots are shown, and one is left
		{"python3 a.py && python3 b.py", ".\nRan 1 test in 0.000s\n\nOK\n.\nRan 0 tests in 0.000s\n\nOK (skipped=1)\n", true},
		{"go test -v ./b; go test -v ./c", skip + "ok  \ta/b\t0.003s\n" + pass + "ok  \ta/c\t0.003s\n", false},
		{"go test -v ./b; go test -v ./c", pass + "ok  \ta/b\t0.003s\n" + skip, false}, // the end of the second one is cut off by its own words
		{"go test -v ./b ./c", pass + "ok  \ta/b\t0.003s\n" + skip + "ok  \ta/c\t0.003s\n", true},
		{"go test -v ./b", skip + "--- FAIL: TestY (0.00s)\n", true},
		{"bash t.sh", "1..2\n", true}, // a plan and nothing else
		{"python3 -m unittest", "---\nRan 0 tests in 0.000s\n\nOK (skipped=1)\n", false},   // the class as a whole
		{"python3 -m unittest", "s.\n---\nRan 1 test in 0.000s\n\nOK (skipped=1)\n", true}, // one class of two
		{"python3 -m unittest -v", "test_a (t.A.test_a) ... ok\n\n---\nRan 1 test in 0.000s\n\nOK (skipped=1)\n", true},
		{"python3 -m unittest a", "", false},
		{"python3 -m unittest a | tail -0", "", true}, // where the output goes is not known
		{"cd a && python3 -B -m pytest -q b.py", "usual words\n", false},
		{"pytest -q -q b.py", ".\n", true},
		{"pytest b.py", "1 failed, 2 passed in 0.10s\n", true},
		{"python3 -m unittest", "---\nRan 0 tests in 0.000s\n\nOK\n", false},
		{"python3 -m unittest", ".\nRan 1 test in 0.000s\n\nOK\n", true},
		{"python3 a.py && python3 b.py", ".\nRan 1 test in 0.000s\n\nOK\ns\nRan 1 test in 0.000s\n\nOK (skipped=1)\n", false},
		{"pytest", "====== 3 skipped in 0.01s ======\n", false},
		{"pytest -q", "s [100%]\n1 skipped, 2 warnings in 0.01s\n", false},
		{"pytest", "\x1b[33m=== \x1b[0m\x1b[33m3 skipped\x1b[0m\x1b[33m in 0.01s\x1b[0m\x1b[33m ===\x1b[0m\n", false},
		{"pytest", "=== 1 passed, 3 skipped in 0.01s ===\n", true},
		{"pytest", "=== 3 skipped, 1 xfailed in 0.01s ===\n", false},
		{"pytest", "=== 1 passed, 1 xfailed in 0.01s ===\n", true},
		{"pytest", "=== 1 xpassed in 0.01s ===\n", true},
		{"pytest || true", "=== no tests ran in 0.01s ===\n", false},
		{"pytest || true", "=== 5 deselected in 0.01s ===\n", false},
		{"./build", "12 files in 0.3s\n2 warnings in 0.1s\n", true},
		{"node --test", "# tests 2\n# suites 0\n# pass 0\n# fail 0\n# cancelled 0\n# skipped 2\n", false},
		{"node --test", "ℹ tests 2\nℹ suites 0\nℹ pass 0\nℹ fail 0\n", false},
		{"node --test", "# tests 2\n# suites 0\n# pass 1\n# fail 0\n# skipped 1\n", true},
		{"node --test", "ok 1 - a/b.test.js\n1..1\n# tests 1\n# suites 0\n# pass 1\n# fail 0\n", false}, // a file without a test
		{"node --test", "✔ a/b.test.mjs (25.09ms)\nℹ tests 1\nℹ suites 0\nℹ pass 1\nℹ fail 0\n", false},
		{"node --test", "ok 1 - a/b.test.js\nok 2 - adds\n1..2\n# tests 2\n# suites 0\n# pass 2\n# fail 0\n", true},
		{"bash t.sh", "1..2\nok 1 - a # SKIP no x\nok 2 b # skip\n", false},
		{"bash t.sh", "1..2\nok 1 - a # SKIP no x\nok 2 - b\n", true},
		{"bash t.sh", "ok 1 - a # SKIP no x\n", true}, // no plan, so not TAP
		{"jest", "Tests:       3 skipped, 3 total\n", false},
		{"jest", "Tests:       1 skipped, 2 passed, 3 total\n", true},
		{"vitest run", "      Tests  3 skipped (3)\n", false},
		{"vitest run", "      Tests  2 passed | 1 skipped (3)\n", true},
	} {
		o := judge(ck("1", c.run), ran{stdout: []byte(c.out), output: []byte(c.out), complete: true}, t.TempDir())
		if (o.result == fact.Pass) != c.pass || !c.pass && (o.result != fact.Unknown || !o.tells()) {
			t.Errorf("%s: %q: %+v", c.run, c.out, o)
		}
	}
	if o := judge(ck("1", "go test -v ./b"), ran{output: []byte(skip)}, t.TempDir()); o.result != fact.Pass {
		t.Errorf("the start of the output is lost, so whether a test ran is not known: %+v", o)
	}
}

// "At most n" is not met by the last digits of any text.
func TestSmallNumberMustBeANumber(t *testing.T) {
	for out, want := range map[string]fact.Result{
		"1": fact.Pass, " 0\n": fact.Pass, "a.go:1": fact.Pass, "open cases: 1\n": fact.Pass, "n=1": fact.Pass, "1 a.txt\n": fact.Pass, "log\n1\n\n": fact.Pass, "2": fact.Fail,
		"suite v1": fact.Unknown, "2 suites could not be loaded by v1": fact.Unknown, "found nothing in 1": fact.Unknown, "9.1": fact.Unknown, "-1": fact.Unknown, "1\nstep v1\n": fact.Unknown, "none": fact.Unknown, "": fact.Unknown,
	} {
		for _, kind := range []string{"stdout", "output"} {
			if o := judge(ck("1", "x", kind+" <= 1"), ran{stdout: []byte(out), output: []byte(out), complete: true}, t.TempDir()); o.result != want {
				t.Errorf("%s %q: %+v, want %s", kind, out, o, want)
			}
		}
	}
	if s := noNumber(ck("1", "x", "lines <= 3", "exit <= 1"), ran{}); s != "" {
		t.Errorf("these are counted and not read from a line: %s", s)
	}
	if o := judge(ck("1", "x", "stdout >= 1"), ran{stdout: []byte("suite v1"), complete: true}, t.TempDir()); o.result != fact.Pass {
		t.Errorf("a lower bound is judged as statusgen does: %+v", o)
	}
}

// Which answers of "unknown" are what new work looks like without the change, and which would be the same for any change.
func TestWhatNoAnswerTells(t *testing.T) {
	dir := t.TempDir()
	for n, size := range map[string]int64{"a": 1, "big": fileLimit + 1} {
		if err := os.WriteFile(filepath.Join(dir, n), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Truncate(filepath.Join(dir, n), size); err != nil {
			t.Fatal(err)
		}
	}
	file := func(kind, p, v string) api.Check {
		return api.Check{ID: "1", Class: "ci", Run: "x", Expect: []fact.Expect{{Kind: kind, Op: "==", Path: p, Value: v}}}
	}
	for name, c := range map[string]struct {
		c     api.Check
		r     ran
		tells bool
	}{
		"nothing at the path":            {ck("1", "x", "jsonpath ./a.b == 1"), ran{stdout: []byte(`{"a":{}}`)}, true},
		"no JSON yet":                    {ck("1", "x", "jsonpath ./a == 1"), ran{stdout: []byte("no such report\n")}, true},
		"no number yet":                  {ck("1", "x", "stdout >= 1"), ran{stdout: []byte("none\n")}, true},
		"a file that is not there":       {file("compare", "a", "new"), ran{}, true},
		"the other is not there":         {file("compare", "new", "a"), ran{}, true},
		"no file to take the hash of":    {file("digest", "new", "sha256:0"), ran{}, true},
		"a file too large":               {file("compare", "a", "big"), ran{}, false},
		"too large and one not there":    {file("compare", "new", "big"), ran{}, false},
		"a hash of a file too large":     {file("digest", "big", "sha256:0"), ran{}, false},
		"a directory":                    {file("compare", "a", "."), ran{}, false},
		"it says that it could not look": {ck("1", "x", "exit unknown 3", "jsonpath ./a == 1"), ran{exit: 3}, false},
		"a script that is not there":     {ck("1", "bash t/new.sh"), ran{exit: 127, stderr: []byte("bash: t/new.sh: No such file or directory\n")}, true},
		"a program that is not there":    {ck("1", "nope"), ran{exit: 127, stderr: []byte("bash: line 1: nope: command not found\n")}, false},
		"hidden by what follows":         {ck("1", "nope | cat", "jsonpath ./a == 1"), ran{stderr: []byte("bash: line 1: nope: command not found\n")}, false},
		"said on stdout":                 {ck("1", "bash x.sh 2>&1"), ran{exit: 127, output: []byte("x.sh: line 3: nope: command not found\n")}, false},
		"env":                            {ck("1", "env nope"), ran{exit: 127, stderr: []byte("env: 'nope': No such file or directory\n")}, false},
	} {
		c.r.complete = true
		if o := judge(c.c, c.r, dir); o.result != fact.Unknown || o.tells() != c.tells {
			t.Errorf("%s: %+v", name, o)
		}
	}
	if o := judge(ck("1", "x", "jsonpath ./a == 1"), ran{stdout: []byte("{}")}, dir); o.result != fact.Unknown || o.tells() {
		t.Errorf("a part of the output: %+v", o)
	}
}

// The owner is told which checks passed without the change too. That holds nothing up, and is asked only for what they approve.
func TestChecksThatSayNothingAreNamed(t *testing.T) {
	for _, c := range []struct {
		checks string // of a.txt, "one" before the change and "two" after it
		ask    bool
		idle   string
		look   string
	}{
		{"grep two a.txt;true a;true b;grep -v one a.txt", true, "2 3", ""},
		{"true a;grep two a.txt;true b", true, "1 3", ""},
		{"true a;grep two a.txt;true b", false, "", ""},
		{"grep two a.txt", true, "", ""},
		{"true a;true b", true, "", "Every check passes without this change too, so"},
		{"true a;[ -e gone ] || grep two a.txt || nope;true b", true, "1 3", "Every check passes without this change too, or gives no answer there (2: "},
	} {
		ctl := newController(t, "check")
		for i, cmd := range strings.Split(c.checks, ";") {
			ctl.spec.Checks = append(ctl.spec.Checks, ck(string(rune('1'+i)), cmd))
		}
		ctl.spec.Old = &api.Old{Parent: ctl.spec.Base, Ask: c.ask}
		r := ctl.finish()
		if r.Outcome != "ok" || !slices.Equal(r.Idle, strings.Fields(c.idle)) || (r.Look == "") != (c.look == "") || !strings.HasPrefix(r.Look, c.look) {
			t.Errorf("%s: %s %s idle %v look %q", c.checks, r.Outcome, r.Detail, r.Idle, r.Look)
		}
	}
}

// What a person reads as "expected was". An exit that means "could not look" is none of it.
func TestWantsInWords(t *testing.T) {
	exit := func(op, v string) fact.Expect { return fact.Expect{Kind: "exit", Op: op, Value: v} }
	for want, x := range map[string][]fact.Expect{
		"exit 0":      nil,
		"exit 1":      {exit("", "1")},
		"exit 2":      {exit("==", "2"), exit("unknown", "3")},
		`exit != "0"`: {exit("!=", "0")},
		`exit 0 and stdout contains "ok" and jsonpath $.a == "1"`: {{Kind: "stdout", Op: "contains", Value: "ok"}, {Kind: "jsonpath", Path: "$.a", Value: "1"}, exit("unknown", "3")},
	} {
		if got := wants(api.Check{Expect: x}); got != want {
			t.Errorf("%s, want %s", got, want)
		}
	}
}
