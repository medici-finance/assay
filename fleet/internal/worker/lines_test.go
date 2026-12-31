//go:build unix

package worker

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/statusgen/fact"
)

// The lines by which the worker knows what a tool did. Each counts as a whole line among others, and not as a part of one that a test or
// a program printed.
func TestLinesThatToolsPrint(t *testing.T) {
	for what, c := range map[string]struct {
		re    *regexp.Regexp
		open  bool // more may follow on the line
		lines []string
		not   []string
	}{
		"no program": {noProgram, false, []string{"x.sh: line 3: nope: command not found", "x.sh: 3: nope: not found", "env: 'nope': No such file or directory", "/usr/bin/env: nope: No such file or directory"},
			[]string{"x.sh: line 3: ./nope: not found", "ls: nope: No such file or directory", "it says x.sh: line 3: nope: not found", "see env: nope: No such file or directory"}},
		"go test":      {goResult, true, []string{"--- PASS: ", "    --- SKIP: ", "--- FAIL: "}, []string{"--- BENCH: "}},
		"go ok":        {goEnd, true, []string{"ok  \ta/b\t0.003s", "ok a (cached)"}, []string{"ok"}},
		"pytest":       {noneRan[0], true, []string{"no tests ran in 0.01s", "=== 3 skipped in 0.01s", "2 deselected in 1s", "1 xfailed in 1s", "1 skipped, 2 deselected, 3 xfailed, 1 warning in 1s", "1 warning, 2 skipped in 1s", "1 deselected, 2 skipped in 1s", "1 skipped, 2 skipped in 1s"}, []string{"2 warnings in 1s", "1 failed, 2 skipped in 1s", "1 passed in 1s"}},
		"node none":    {noneRan[1], false, []string{"# tests 2\n# suites 0\n# pass 0\n# fail 0", "ℹ tests 2\nℹ pass 0\nℹ fail 0"}, []string{"# tests 2\n# pass 0\n# fail 1", "# tests 2\n# pass 1\n# fail 0"}},
		"jest none":    {noneRan[2], false, []string{"Tests:       3 skipped, 3 total", "  Tests  3 skipped (3)", "Tests:  2 todo, 2 total", "  Tests  no tests"}, []string{"Tests:  1 failed, 3 total", "Tests: "}},
		"unittest":     {unittest, false, []string{"Ran 1 test in 0.1s\n\nOK", "Ran 2 tests in 0.1s\n\nOK (skipped=1)"}, []string{"Ran 2 tests in 0.1s\n\nFAILED (failures=1)"}},
		"unittest one": {unittestPass, false, []string{".", "s.x", "u.", "..."}, []string{"", "sxu", "F.", "test_a ... okay"}},
		"a plan":       {tapPlan, true, []string{"1..3", "1..10"}, []string{"1..0", "0..3"}},
		"node todo":    {nodeTodo, true, []string{"✖ adds # TODO", "  ✖ adds (0.8ms) # TODO"}, []string{"✔ adds # TODO", "✖ adds"}},
		"node pass":    {nodePass, false, []string{"# pass 12", "ℹ pass 1"}, []string{"# pass 0", "# fail 1"}},
		"node file":    {nodeFile, false, []string{"ok 1 - a/b.test.js", "ok 12 - b.mjs", "ok 1 - b.cts", "✔ a.ts (25.09ms)"}, []string{"ok 1 - adds", "not ok 1 - a.js", "✔ loads a.js"}},
	} {
		for _, l := range c.lines {
			for text, want := range map[string]bool{l: true, "a\n" + l + "\nb": true, "y" + l: false, l + "y": false, l + " y": c.open} {
				if what == "no program" && text == "y"+l && !strings.HasPrefix(l, "env:") {
					want = true // the first word is any
				}
				if text == l+"y" && (what == "go test" || what == "go ok" || what == "node todo") {
					want = true
				}
				if got := c.re.MatchString(text); got != want {
					t.Errorf("%s: %q: %v", what, text, got)
				}
			}
		}
		for _, l := range c.not {
			if c.re.MatchString(l) {
				t.Errorf("%s: %q", what, l)
			}
		}
	}
	for l, want := range map[string]string{ // not, the name, the mark
		"ok 1 - adds": "|adds|", "  not ok 2 adds # TODO": "not|adds|# TODO", "ok 3 - adds # skip no x": "|adds|# skip", "ok 4": "||", "yok 1 - adds": "none", "ok": "none", "ok 1x": "none",
	} {
		got := "none"
		if m := tapLine.FindStringSubmatch("a\n" + l + "\nb"); m != nil {
			got = strings.TrimSpace(m[1]) + "|" + strings.TrimSpace(m[2]) + "|" + m[3]
		}
		if got != want {
			t.Errorf("%q: %q, want %q", l, got, want)
		}
	}
	for l, want := range map[string]bool{
		"Traceback (most recent call last):": true, "panic: x": true, "goroutine 7 [running]:": true, "    at Module._compile (node:internal/modules/cjs/loader:1:2)": true, "  at node:internal/modules/run_main:1:2": true,
		"a panic: x": false, "xTraceback (most recent call last):": false, "Traceback (most recent call last): no": false, "a goroutine 7 [running]:": false, "goroutine 7 [running]: no": false, "look at node:internal/modules/x": false, "at once": false,
	} {
		if got := crash.MatchString("a\n" + l + "\nb"); got != want {
			t.Errorf("crash: %q: %v", l, got)
		}
	}
}

// How a run of Python tests is called when it must end with a report, and the options with which there is none.
func TestRunThatMustEndWithAReport(t *testing.T) {
	for run, want := range map[string]bool{
		"pytest": true, "pytest a.py -q": true, " python3 -m pytest a": true, "python -B -m unittest a": true, "cd a && pytest": true, "python3 -u -I -m pytest": true,
		"pytest -qq": false, "pytest -q a -q": false, "pytest --co": false, "pytest --collect-only": false, "pytest --no-summary": false, "pytest -h": false, "pytest --help": false, "pytest --version": false,
		"pytest a | tail": false, "pytest > f": false, "pytest; true": false, "pytest &": false, "./x pytest": false, "cd a; pytest": false, "pytest $(x)": false, "pytest `x`": false, "pytesty": false, "pytest\ntrue": false, "python3 -m unittesty": false,
	} {
		if got := endedEarly(run, []byte("nothing\n")); got != want {
			t.Errorf("%q: %v", run, got)
		}
	}
	for _, out := range []string{"Ran 1 test in 0.1s\n", "1 passed in 0.1s", "\x1b[32m1 passed\x1b[0m, 2 warnings in 0.1s\n"} {
		if endedEarly("pytest", []byte(out)) {
			t.Errorf("%q is a report", out)
		}
	}
}

// An exit counts as "could not look" only if the check says so of this exit, in a matcher about exits.
func TestExitThatCouldNotLook(t *testing.T) {
	x := func(kind, op, v string) api.Check {
		return api.Check{Expect: []fact.Expect{{Kind: kind, Op: op, Value: v}}}
	}
	if !saysUnknown(x("exit", "unknown", "3"), 3) || saysUnknown(x("exit", "unknown", "3"), 4) || saysUnknown(x("exit", "==", "3"), 3) || saysUnknown(x("stdout", "unknown", "3"), 3) {
		t.Error("another exit, another matcher or another output counts")
	}
}

// What is too large to compare is so by one byte, and a path that leaves the checkout is no missing file.
func TestFilesTooLargeToCompare(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "full"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(filepath.Join(dir, "full"), 32<<20); err != nil {
		t.Fatal(err)
	}
	c := func(p string) api.Check {
		return api.Check{Expect: []fact.Expect{{Kind: "compare", Path: p, Value: "gone"}}}
	}
	for p, want := range map[string]bool{"full": false, "gone": false, "": false, "../x": true, "full/x": true} {
		if got := tooMuch(c(p), dir); got != want {
			t.Errorf("%q: %v", p, got)
		}
	}
	if err := os.Truncate(filepath.Join(dir, "full"), 32<<20+1); err != nil || !tooMuch(c("full"), dir) {
		t.Error("one byte more", err)
	}
	if !tooMuch(c("gone"), filepath.Join(dir, "gone")) {
		t.Error("no checkout to look in")
	}
}
