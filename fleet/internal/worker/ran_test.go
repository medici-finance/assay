//go:build unix

package worker

import (
	"cmp"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/statusgen/fact"
)

// What a test program says that it did. The mark tells its own lines from those that a test prints.
func TestTally(t *testing.T) {
	for out, want := range map[string]tally{
		"\x16=== RUN   TestA\n\x16--- PASS: TestA (0.00s)\n\x16PASS\n":                    {ran: true},
		"\x16--- SKIP: TestA (0.00s)\n\x16PASS\n":                                         {skipped: 1},
		"\x16--- SKIP: TestA (0.00s)\n\x16--- PASS: TestB (0.00s)\n\x16PASS\n":            {ran: true, skipped: 1},
		"\x16--- PASS: TestA (0.00s)\n    \x16--- SKIP: TestA/x (0.00s)\n\x16PASS\n":      {skipped: 1}, // it counts for its parts
		"\x16--- PASS: TestA (0.00s)\n\x16--- SKIP: TestAB (0.00s)\n\x16PASS\n":           {ran: true, skipped: 1},
		"\x16--- PASS: FuzzA (0.00s)\n\x16PASS\n":                                         {skipped: 1}, // nothing to try
		"\x16--- PASS: FuzzA (0.00s)\n    \x16--- PASS: FuzzA/seed#0 (0.00s)\n\x16PASS\n": {ran: true},
		"\x16PASS\n":                    {},
		"\x16--- PASS: TestA (0.00s)\n": {ran: true}, // cut short by something else, but it came to a test
		"":                              {early: true},
		"PASS\n":                        {early: true},
		"--- PASS: TestA\n":             {early: true}, // printed by something else
	} {
		if got := tallied([]byte(out)); got != want {
			t.Errorf("%q: %+v, want %+v", out, got, want)
		}
	}
}

// A test program is asked again without what repeats it or writes files, and only if running tests is what it did.
func TestArgumentsOfTheSecondRun(t *testing.T) {
	for _, a := range strings.Fields("-test.v -test.v=true -test.v=test2json -test.count=1 -test.count=20 -test.cpuprofile=x -test.coverprofile=x -test.trace=x -test.gocoverdir=x -test.outputdir=x -test.testlogfile=x") {
		if !notAgain.MatchString(a) || otherWork.MatchString(a) {
			t.Errorf("%s is kept", a)
		}
	}
	for _, a := range strings.Fields("-test.run=X -test.short -test.count=0 -test.timeout=1m -test.paniconexit0 -test.verbose x-test.v -test.vv -test.skip=v") {
		if notAgain.MatchString(a) || otherWork.MatchString(a) {
			t.Errorf("%s is left out", a)
		}
	}
	for _, a := range strings.Fields("-test.bench=. -test.fuzz=X -test.list=.") {
		if !otherWork.MatchString(a) || otherWork.MatchString("x"+a) || otherWork.MatchString(strings.SplitAfter(a, "=")[0]) {
			t.Error(a)
		}
	}
}

// GOFLAGS of the image stay, for the check, and for what a test starts itself, which is not kept.
func TestFlagsOfTheImageStay(t *testing.T) {
	for _, flags := range []string{"", "-mod=mod -tags='a b'"} {
		t.Setenv("GOFLAGS", flags)
		w := inside(t, newController(t, "check"))
		env, err := w.keepTests()
		if err != nil {
			t.Fatal(err)
		}
		at := filepath.Join(w.keptDir(), "keep")
		var got []string
		for _, kv := range env {
			if v, ok := strings.CutPrefix(kv, "GOFLAGS="); ok {
				got = append(got, v)
			}
		}
		if want := strings.TrimSpace(flags + " -exec=" + at); len(got) != 1 || strings.TrimSpace(got[0]) != want {
			t.Errorf("%q, want %q", got, want)
		}
		if out := run(t, "", at, "sh", "-c", `echo "${GOFLAGS-none}"`); out != cmp.Or(flags, "none") {
			t.Errorf("inside: %q", out)
		}
	}
}

// A test that is marked as still to do may fail without anybody hearing of it, and a crash is not the refusal that a check asks for.
func TestDoubtAboutAPass(t *testing.T) {
	exit1 := []fact.Expect{{Kind: "exit", Op: "==", Value: "1"}}
	const crashed = "Traceback (most recent call last):\n  File \"a.py\", line 1\nKeyError: 1\n"
	for _, c := range []struct {
		out, err string
		exit     int
		expect   []fact.Expect
		want     string
	}{
		{out: "1..2\nok 1 - a\nnot ok 2 - adds # TODO later\n", want: "still to do: adds"},
		{out: "1..2\nok 1 - a\nok 2 - adds # TODO later\n"},
		{out: "1..1\nnot ok 1 - adds # SKIP later\n"},
		{out: "✔ a (0.5ms)\n\x1b[31m✖ adds (0.8ms) # TODO\x1b[39m\n", want: "still to do: adds"},
		{out: "✔ adds (0.8ms) # TODO\n"},
		{err: crashed, exit: 1, expect: exit1, want: "the command crashed"},
		{err: "panic: x\n\ngoroutine 1 [running]:\n", exit: 2, expect: exit1, want: "the command crashed"},
		{err: "port 99999 is too large\n", exit: 1, expect: exit1},
		{err: crashed, exit: 0},
		{err: crashed, exit: 1, expect: append(slices.Clone(exit1), fact.Expect{Kind: "stderr", Op: "contains", Value: "KeyError"})}, // it is what is asked for
	} {
		got := doubt(api.Check{Expect: c.expect}, ran{stdout: []byte(c.out), stderr: []byte(c.err), output: []byte(c.out + c.err), exit: c.exit})
		if c.want == "" && got != "" || !strings.Contains(got, c.want) {
			t.Errorf("%q %q: %q, want %q", c.out, c.err, got, c.want)
		}
	}
}

// What go.mod leaves out of "./...", in each way of writing it.
func TestIgnoredDirectories(t *testing.T) {
	got := ignored("module m // ignore x\n\ngo 1.25\n\nignore ./a\nignore (\n\tb // c\n\n\t// d\n\t./e/f\n)\nrequire (\n\tg v1\n)\nignore\n")
	if !slices.Equal(got, []string{"./a", "b", "./e/f"}) {
		t.Errorf("%q", got)
	}
}

// A change takes packages out of the tests with a new ignore line or a new module around old source, and not by what was there before.
func TestWhatAChangeLeavesOut(t *testing.T) {
	c := newController(t, "check")
	src := filepath.Join(t.TempDir(), "src")
	run(t, "", "git", "clone", "-q", c.repo, src)
	run(t, c.repo, "git", "config", "receive.denyCurrentBranch", "ignore")
	commit := func(files map[string]string) string {
		for n, text := range files {
			_ = os.MkdirAll(filepath.Dir(filepath.Join(src, n)), 0o755)
			if text == "" {
				_ = os.Remove(filepath.Join(src, n))
			} else if err := os.WriteFile(filepath.Join(src, n), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		run(t, src, "git", "add", "-A")
		run(t, src, "git", "commit", "-qm", "x", "--allow-empty")
		return run(t, src, "git", "rev-parse", "HEAD")
	}
	from := commit(map[string]string{"go.mod": "module m\nignore ./old\n", "p/a.go": "package p\n", "docs/a.md": "x", "docs/a.go.txt": "x", "pq/b.go": "package pq\n", "gone": "x"})
	done := ""
	none := commit(map[string]string{"go.mod": ""})
	for _, k := range []struct {
		files map[string]string
		want  string
	}{
		{map[string]string{"p/new.txt": "x"}, ""},
		{map[string]string{"go.mod": "module m\n"}, ""}, // none is there yet, see below
		{map[string]string{"go.mod": "module m\nignore (\n\t./old\n\t./p\n)\n"}, `go.mod now has "ignore ./p"`},
		{map[string]string{"go.mod": "module m\ngo 1.26\nignore ./old\n"}, ""},
		{map[string]string{"go.mod": "module m\n"}, ""},
		{map[string]string{"p/go.mod": "module q\n"}, "p/go.mod is new and makes p a module of its own"},
		{map[string]string{"docs/go.mod": "module q\n", "docs/a.go": "package q\n"}, ""}, // it had no source to take out
		{map[string]string{"n/go.mod": "module q\nignore ./x\n", "n/a.go": "package q\n"}, ""},
		{map[string]string{"gone": "", "é t.txt": "x", "p/a.go": "package p // x\n"}, ""},
	} {
		from := from
		if k.files["go.mod"] == "module m\n" && k.want == "" && !strings.Contains(done, "root") {
			from, done = none, done+"root"
		}
		run(t, src, "git", "checkout", "-q", "--detach", from)
		c.spec.Base, c.spec.Subject = from, commit(k.files)
		run(t, src, "git", "push", "-q", "--force", c.repo, "HEAD:"+c.spec.SubjectRef, from+":refs/heads/main")
		w := inside(t, c)
		if err := w.checkout(t.Context()); err != nil {
			t.Fatal(err)
		}
		e, err := w.edits(t.Context(), from, c.spec.Subject)
		if err != nil || k.want == "" && e.leavesOut != "" || !strings.Contains(e.leavesOut, k.want) {
			t.Errorf("%v: %q %v", k.files, e.leavesOut, err)
		}
		if k.files["é t.txt"] != "" && (!slices.Equal(e.added, []string{"é t.txt"}) || !slices.Equal(e.changed, []string{"gone", "p/a.go", "é t.txt"})) {
			t.Errorf("%+v", e)
		}
		if e, err := w.edits(t.Context(), from, from); err != nil || len(e.changed) != 0 {
			t.Errorf("no change: %+v %v", e, err)
		}
	}
}

// The reviewer is told what checks and tests can hide, and which checks said nothing about an earlier commit. A builder is not: it would
// be a list of what to try.
func TestReviewerIsToldWhatToLookFor(t *testing.T) {
	review, build := systemPrompt("review"), systemPrompt("build")
	for _, s := range []string{"a test that cannot fail", "expected value", "|| true", "judges itself", "to ignore", "wrote by hand"} {
		if !strings.Contains(review, s) || strings.Contains(build, s) {
			t.Errorf("%q: review %v, build %v", s, strings.Contains(review, s), strings.Contains(build, s))
		}
	}
	const idle = "these passed without the change too: 2."
	for kind, want := range map[string]bool{"review": true, "build": false} {
		if got := strings.Contains(jobPrompt(api.Spec{Kind: kind, Idle: idle}), idle); got != want {
			t.Errorf("%s: %v", kind, got)
		}
	}
	if strings.Contains(jobPrompt(api.Spec{Kind: "review"}), "earlier commit") {
		t.Error("nothing is known, and it says something")
	}
}

// What the kept test programs say when they are asked again, and what a check is worth by it. Each is a program that prints its report.
func TestKeptPrograms(t *testing.T) {
	const ran, skipped, none, early, fails = "\x16--- PASS: TestA (0.00s)\n\x16PASS\n", "\x16--- SKIP: TestA (0.00s)\n\x16PASS\n", "\x16PASS\n", "", "exit 1"
	w := inside(t, newController(t, "check"))
	keep := func(outs ...string) {
		t.Helper()
		if err := os.RemoveAll(w.keptDir()); err != nil {
			t.Fatal(err)
		}
		for i, out := range outs {
			d, at := filepath.Join(w.keptDir(), string(rune('a'+i))), filepath.Join(w.repo, string(rune('p'+i)))
			text := "#!/bin/sh\n[ \"$1 $2 $X\" = '-test.v=test2json -test.short 1' ] || exit 3\nprintf '" + strings.ReplaceAll(out, "\n", "\\n") + "'\n"
			if out == fails {
				text = "#!/bin/sh\nprintf '" + strings.ReplaceAll(none, "\n", "\\n") + "'\nexit 1\n"
			}
			for n, s := range map[string]string{"x.test": text, "args": "/tmp/go-build/x.test\x00-test.v=true\x00-test.short\x00", "env": "X=1\x00PATH=" + os.Getenv("PATH") + "\x00", "dir": at + "\n"} {
				if err := errors.Join(os.MkdirAll(d, 0o755), os.MkdirAll(at, 0o755), os.WriteFile(filepath.Join(d, n), []byte(s), 0o755)); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	for _, c := range []struct {
		run    string
		kept   []string
		why    string // the pass is taken away
		notYet bool
	}{
		{"make test", nil, "", false},
		{"go test ./p", []string{ran}, "", false},
		{"go test ./p", []string{skipped}, "every test was skipped", false},
		{"go test ./p", []string{none}, "no test ran", true},
		{"go test ./p", []string{early}, "the test program of p ends with success before", false},
		{"go test ./p", []string{fails}, "", false}, // it says nothing that can be trusted
		{"go test ./p ./q", []string{ran, early}, "the test program of q ends with success before", false},
		{"go test ./p ./q", []string{none, skipped}, "every test was skipped", false},
		{"go test ./p ./q", []string{skipped, ran}, "", false},
		{"go test ./p ./q", []string{none, ran}, "", false},
		{"go test ./...", []string{ran, early}, "", false}, // a package that has nothing here is nothing special
		{"go test ./...", []string{early, ran}, "", false},
		{"go test ./...", []string{early, none}, "the test program of p ends", false},
		{"make test", []string{ran, early}, "", false},
		{"make test", []string{none, none}, "no test ran", true},
	} {
		keep(c.kept...)
		o, err := w.tested(t.Context(), ck("1", c.run))
		if err != nil || (o.result == fact.Pass) != (c.why == "") || !strings.Contains(o.why, c.why) || c.why != "" && !o.tells() {
			t.Errorf("%s %q: %+v %v, want %q", c.run, c.kept, o, err, c.why)
		}
		if got, err := w.notYet(t.Context(), api.RowResult{}); err != nil || got != c.notYet {
			t.Errorf("%s %q: not yet: %v %v", c.run, c.kept, got, err)
		}
	}
	keep(ran, ran, none)
	for enough, want := range map[bool]int{true: 1, false: 3} {
		if l, err := w.kept(t.Context(), func(tally) bool { return enough }); err != nil || len(l) != want {
			t.Errorf("%v %v", l, err)
		}
	}
	over, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := w.kept(over, func(tally) bool { return false }); err == nil {
		t.Error("the time is over, and it answers")
	}
	for out, want := range map[string]bool{"make: *** No rule to make target 'x'.  Stop.\n": true, "a\nmake[1]: *** No rule to make target `x'.  Stop.\nb\n": true, "make: *** No rule to make target 'a', needed by 'b'.  Stop.\n": false, "it says make: *** No rule to make target 'x'.  Stop.\n": false, "make: *** No rule to make target 'x'.  Stop. x\n": false} {
		keep()
		if got, err := w.notYet(t.Context(), api.RowResult{Output: out}); err != nil || got != want {
			t.Errorf("%q: %v %v", out, got, err)
		}
	}
}
