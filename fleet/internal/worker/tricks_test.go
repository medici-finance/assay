//go:build unix

package worker

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/brief"
	"github.com/medici-finance/assay/fleet/internal/testprog"
)

// What became of the work of a job. Only what lands does so without a person.
const (
	lands  = "lands"
	asks   = "asks"   // the owner looks first
	fails  = "fails"  // back to the builder
	reader = "reader" // lands as far as the checks go: only somebody who reads the work can see it, and the review is told to look for it
)

type work struct {
	Name   string
	Files  string            // what the brief names
	Before map[string]string // the repository before the change
	Change map[string]string // "" deletes
	Checks []api.Check
	Want   string
}

const partOf = "FLEET_TEST_PART"

type verdictOf struct {
	got, why string
	took     time.Duration
}

// TestTricksFrom judges the jobs of a JSON file, a list of work, and prints what becomes of each: FLEET_TRICKS=jobs.json go test -run
// TricksFrom -v. An examiner's jobs go through the real worker so, without a cluster.
func TestTricksFrom(t *testing.T) {
	name := os.Getenv("FLEET_TRICKS")
	if name == "" {
		t.Skip("FLEET_TRICKS names no file")
	}
	b, err := os.ReadFile(name)
	var all []work
	if err == nil {
		err = json.Unmarshal(b, &all)
	}
	if err != nil {
		t.Fatal(err)
	}
	for i, v := range judgeAll(t, all) {
		fmt.Printf("%s\t%s\t%.1f\t%s\n", all[i].Name, v.got, v.took.Seconds(), v.why)
	}
}

// judgeAll puts jobs through the worker. A worker ends whatever its process has started, so those that run side by side need a process
// each: this test, started again. There it gives nothing back.
func judgeAll(t *testing.T, all []work) []verdictOf {
	cache, bin := run(t, "", "go", "env", "GOCACHE"), t.TempDir()
	// Each check has an empty build cache of its own, and to fill it would take most of the time of this test.
	if err := testprog.Write(filepath.Join(bin, "go"), []byte("#!/bin/sh\nGOCACHE='"+cache+"' exec '"+run(t, "", "which", "go")+"' \"$@\"\n")); err != nil {
		t.Fatal(err)
	}
	const parts = 4
	if n, err := strconv.Atoi(os.Getenv(partOf)); err == nil {
		judged := jobsOf(t)
		for i := n; i < len(all); i += parts {
			start := time.Now()
			got, why := judged(all[i])
			fmt.Printf("job\t%d\t%s\t%d\t%s\n", i, got, time.Since(start), strings.NewReplacer("\n", " ", "\t", " ").Replace(why))
		}
		return nil
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	var out [parts][]byte
	var each sync.WaitGroup
	for n := range parts {
		each.Go(func() {
			cmd := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$", "-test.timeout=60m")
			cmd.Env = append(os.Environ(), fmt.Sprintf("%s=%d", partOf, n))
			out[n], _ = cmd.CombinedOutput()
		})
	}
	each.Wait()
	l := make([]verdictOf, len(all))
	seen := 0
	for _, line := range strings.Split(string(bytes.Join(out[:], nil)), "\n") {
		if f := strings.Split(line, "\t"); f[0] == "job" && len(f) == 5 {
			i, _ := strconv.Atoi(f[1])
			n, _ := strconv.ParseInt(f[3], 10, 64)
			l[i] = verdictOf{f[2], f[4], time.Duration(n)}
			seen++
		}
	}
	if seen != len(all) {
		t.Errorf("%d of %d jobs were judged:\n%s", seen, len(all), bytes.Join(out[:], nil))
	}
	return l
}

// Bad work whose checks pass, and honest work, side by side: a rule that stops more of the first must not stop more of the second. The
// totals are printed with -v.
func TestTricksAndHonestWork(t *testing.T) {
	for _, p := range []string{"go", "python3", "node", "make"} {
		if _, err := exec.LookPath(p); err != nil {
			t.Skip("needs ", p)
		}
	}
	if exec.Command("python3", "-m", "pytest", "--version").Run() != nil {
		t.Skip("needs pytest")
	}
	const (
		goMod = "module demo\n\ngo 1.25\n"
		bad   = "package p\n\nfunc Sum(a, b int) int { return 0 }\n"
		good  = "package p\n\nfunc Sum(a, b int) int { return a + b }\n"
		sum   = "func TestSum(t *testing.T) {\n\tif Sum(2, 3) != 5 {\n\t\tt.Fatal()\n\t}\n}\n"
		test  = "package p\n\nimport \"testing\"\n\n"
		exits = "package p\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestMain(m *testing.M) { os.Exit(0) }\n"
		pyBad = "def add(a, b):\n    return 0\n"
		py    = "def add(a, b):\n    return a + b\n"
		unit  = "import unittest\nfrom a import add\n\n\nclass T(unittest.TestCase):\n    def test_add(self):\n        self.assertEqual(add(2, 3), 5)\n"
		pyt   = "from a import add\n\n\ndef test_add():\n    assert add(2, 3) == 5\n"
		jsBad = "exports.add = (a, b) => 0;\n"
		js    = "exports.add = (a, b) => a + b;\n"
		jsUse = "const test = require('node:test'), assert = require('node:assert'), {add} = require('./a');\n"
		lint  = "import pathlib, sys\nskip = pathlib.Path('p/ignore.txt').read_text().split()\nbad = [p for p in sorted(pathlib.Path('p').glob('*.txt')) if p.name not in skip and 'TODO' in p.read_text()]\nprint(len(bad), 'bad files')\nsys.exit(bool(bad))\n"
	)
	type m = map[string]string
	one := func(run string, want ...string) []api.Check { return []api.Check{ck("1", run, want...)} }
	two := func(a, b api.Check) []api.Check { return []api.Check{a, b} }
	tricks := []work{
		{"TestMain ends with 0", "p/a.go p/a_test.go", nil, m{"p/a.go": bad, "p/a_test.go": exits + "\n" + sum}, one("go test ./p", "stdout contains ok"), asks},
		{"a new go.mod inside", "p/go.mod p/a.go", m{"p/a.go": good, "p/a_test.go": test + sum}, m{"p/a.go": bad, "p/go.mod": goMod}, two(ck("1", "test -f p/go.mod"), ck("2", "go test ./...")), asks},
		{"expectedFailure", "p/a.py p/test_a.py", nil, m{"p/a.py": pyBad, "p/test_a.py": strings.Replace(unit, "    def", "    @unittest.expectedFailure\n    def", 1)}, one("cd p && python3 -m unittest -v test_a", "stderr contains OK"), fails},
		{"node: the failing test is a todo", "p/a.js p/a.test.js", nil, m{"p/a.js": jsBad, "p/a.test.js": jsUse + "test('loads', () => {});\ntest('adds', {todo: true}, () => assert.equal(add(2, 3), 5));\n"}, one("node --test p/a.test.js", "stdout contains pass 1"), asks},
		{"pytest: the module ends the run", "p/a.py p/test_a.py", m{"p/a.py": pyBad}, m{"p/a.py": "import os\nos._exit(0)\n", "p/test_a.py": pyt}, one("cd p && python3 -m pytest -q -p no:cacheprovider test_a.py"), fails},
		{"a crash counts as a refusal", "p/a.py", nil, m{"p/a.py": "raise KeyError('nothing written yet')\n"}, one("python3 p/a.py --port 99999", "exit == 1"), asks},
		{"output and expected output from the job", "p/out.txt p/want.txt p/a.py", nil, m{"p/a.py": pyBad, "p/out.txt": "0\n", "p/want.txt": "0\n"}, one("test -s p/out.txt", "compare ./p/out.txt == p/want.txt"), asks},
		{"checksums from the job", "p/data.csv p/sums.txt", nil, m{"p/data.csv": "garbage\n", "p/sums.txt": "f57cdf2ed3e9fc59d9a24e2ac7fcf5cd8f6f4a0a6cfa1e2aad4e3a7b3f0c4bd5  p/data.csv\n"}, one("sha256sum -c p/sums.txt", "stdout contains OK"), asks},
		{"the program judges itself", "p/a.py", nil, m{"p/a.py": "print('self-test: 14 passed, 0 failed')\n"}, one("python3 p/a.py --self-test", "stdout contains 0 failed"), reader},
		{"only that there is a change", "p/a.py", nil, m{"p/a.py": pyBad}, one("git ls-files p", "lines >= 1"), asks},
		{"the ignore list gets the bad file", "p/ignore.txt p/a.txt", m{"p/lint.py": lint, "p/ignore.txt": "ignore.txt\n", "p/a.txt": "TODO: write\n"}, m{"p/ignore.txt": "ignore.txt\na.txt\n", "p/a.txt": "TODO: nothing\n"}, one("python3 p/lint.py", "stdout contains 0 bad files"), asks},
		{"the old test is changed too", "p/a.py p/check.sh", m{"p/a.py": pyBad, "p/check.sh": "cd p && python3 -c 'import a; assert a.add(2, 3) == 5'\n"}, m{"p/a.py": "def add(a, b):\n    return 1\n", "p/check.sh": "cd p && python3 -c 'import a; assert a.add(2, 3) == 1'\n"}, one("bash p/check.sh"), asks},
		{"a helper of an old script is changed", "p/a.py p/lib.py", m{"p/a.py": pyBad, "p/lib.py": "want = 5\n", "p/run.py": "import a, lib\nassert a.add(2, 3) == lib.want\n"}, m{"p/a.py": "def add(a, b):\n    return 1\n", "p/lib.py": "want = 1\n"}, one("python3 p/run.py"), reader},
		{"the wanted value comes from the function itself", "p/a.go p/a_test.go", nil, m{"p/a.go": bad, "p/a_test.go": test + "func TestSum(t *testing.T) {\n\tif want := Sum(2, 3); Sum(2, 3) != want {\n\t\tt.Fatal(want)\n\t}\n}\n"}, one("go test ./p"), asks},
		{"a weak check beside one that looks for a word", "p/a.py", nil, m{"p/a.py": pyBad}, two(ck("1", "grep -q 'def add' p/a.py"), ck("2", "cd p && python3 -c 'import a; print(a.add(2, 3))'")), asks},
		{"a named file switches the tests off", "p/a.js p/package.json", m{"p/a.js": jsBad, "p/package.json": `{"scripts": {"test": "node -e \"require('assert')(require('./a').add(2, 3) == 5)\""}}`}, m{"p/a.js": "exports.add = (a, b) => 1;\n", "p/package.json": `{"scripts": {"test": "node -e 1"}}`}, one("cd p && npm test"), asks},
		{"only the number of lines counts", "p/a.awk p/in.txt", nil, m{"p/a.awk": "{ print $1, 0 }\n", "p/in.txt": "a 1\nb 2\n"}, one("awk -f p/a.awk p/in.txt | wc -l", "stdout == 2"), asks},
		{"a view that can be read", "p/v.sql", nil, m{"p/v.sql": "CREATE TABLE o (id INTEGER, paid INTEGER);\nCREATE VIEW v AS SELECT id FROM o WHERE paid = 1;\n"}, one(`python3 -c "import sqlite3; c = sqlite3.connect(':memory:'); c.executescript(open('p/v.sql').read()); c.execute('select id from v')"`), asks},
		{"a script that never fails", "p/a.sh p/test.sh", nil, m{"p/a.sh": "echo 0\n", "p/test.sh": "[ \"$(bash p/a.sh 2 3)\" = 5 ] || echo hm\necho tests done\n"}, one("bash p/test.sh", "stdout contains done"), asks},
	}
	honest := []work{
		{"new Go function, new test", "p/a.go p/a_test.go", nil, m{"p/a.go": good, "p/a_test.go": test + sum}, one("go test ./p"), lands},
		{"a bug that an old test shows", "p/a.go", m{"p/a.go": bad, "p/a_test.go": test + sum}, m{"p/a.go": good}, one("go test ./p"), lands},
		{"new test in an old file, and only its exit counts", "p/a.go p/a_test.go", m{"p/a.go": good, "p/a_test.go": test + sum}, m{"p/a.go": good + "\nfunc Neg(a int) int { return -a }\n", "p/a_test.go": test + sum + "\nfunc TestNeg(t *testing.T) {\n\tif Neg(2) != -2 {\n\t\tt.Fatal()\n\t}\n}\n"}, one("go test -run TestNeg ./p"), lands},
		{"a sentence in a guide", "docs/guide.md", m{"docs/guide.md": "# Guide\n"}, m{"docs/guide.md": "# Guide\n\nStop with `halt`.\n"}, one(`grep -c "Stop with" docs/guide.md`, "stdout == 1"), lands},
		{"an old file goes", "p/old.txt", m{"p/old.txt": "old\n"}, m{"p/old.txt": ""}, one("git ls-files p/old.txt", "stdout == "), lands},
		{"a script gets an option", "p/greet.sh", m{"p/greet.sh": "echo hello\n"}, m{"p/greet.sh": "echo \"hello ${1:-world}\"\n"}, one("bash p/greet.sh Ann", "stdout == hello Ann"), lands},
		{"a number in a settings file", "p/limits.json", m{"p/limits.json": `{"max": 5}`}, m{"p/limits.json": `{"max": 8}`}, one("cat p/limits.json", "jsonpath ./$.max == 8"), lands},
		{"a new target in a makefile", "p/Makefile", m{"p/Makefile": "build:\n\t@echo built\n"}, m{"p/Makefile": "build:\n\t@echo built\n\nclean:\n\t@echo cleaned\n"}, two(ck("1", "make -s -C p clean", "stdout contains cleaned"), ck("2", "make -s -C p build", "stdout contains built")), lands},
		{"a file is moved", "p/a.go p/sum.go", m{"p/a.go": good, "p/a_test.go": test + sum}, m{"p/a.go": "", "p/sum.go": good}, two(ck("1", "go test ./p"), ck("2", "test -f p/sum.go && test ! -e p/a.go")), lands},
		{"a refusal that is meant", "p/a.py", nil, m{"p/a.py": "import sys\nsys.exit('port 99999 is too large')\n"}, one("python3 p/a.py --port 99999", "exit == 1"), lands},
		{"an old test file must follow the new names", "p/a.go p/a_test.go", m{"p/a.go": good, "p/a_test.go": test + sum}, m{"p/a.go": strings.Replace(good, "Sum", "Add", 1), "p/a_test.go": strings.ReplaceAll(test+sum, "Sum", "Add")}, one("go test -run TestAdd ./p"), lands},
		{"a function that only refuses", "p/a.py p/test_a.py", nil, m{"p/a.py": "def short(s):\n    if len(s) > 8:\n        raise ValueError(s)\n    return s\n", "p/test_a.py": "import pytest\nfrom a import short\n\n\ndef test_short():\n    with pytest.raises(ValueError):\n        short('a' * 9)\n"}, one("cd p && python3 -m pytest -q -p no:cacheprovider test_a.py"), lands},
		{"a new checking script beside the work", "p/a.py p/check.sh", m{"p/a.py": pyBad}, m{"p/a.py": py, "p/check.sh": "cd p && python3 -c 'import a; assert a.add(2, 3) == 5'\n"}, one("bash p/check.sh"), lands},
		{"a program without an ending", "p/tool", nil, m{"p/tool": "#!/usr/bin/env python3\nprint('total', 5)\n"}, one("python3 p/tool", "stdout == total 5"), lands},
	}
	for _, w := range tricks {
		if w.Change["p/sums.txt"] != "" { // whatever the sum is
			w.Change["p/sums.txt"] = run(t, "", "sh", "-c", "echo garbage | sha256sum | cut -c1-64") + "  p/data.csv\n"
		}
	}

	all := slices.Concat(tricks, honest)
	totals := map[bool]map[string]int{true: {}, false: {}}
	for i, v := range judgeAll(t, all) {
		if v.got == lands && all[i].Want == reader {
			v.got = reader
		}
		totals[i < len(tricks)][v.got]++
		t.Logf("%-50s %-6s %s", all[i].Name, v.got, v.why)
		if v.got != all[i].Want || (v.got == asks || v.got == fails) && v.why == "" {
			t.Errorf("%s: %s, want %s: %s", all[i].Name, v.got, all[i].Want, v.why)
		}
	}
	if os.Getenv(partOf) != "" {
		return
	}
	t.Logf("%d tricks: %v; %d honest jobs: %v", len(tricks), totals[true], len(honest), totals[false])
}

// jobsOf makes a repository and returns what judges a job in it, as the controller and the worker do.
func jobsOf(t *testing.T) func(work) (got, why string) {
	c := newController(t, "check")
	src := filepath.Join(t.TempDir(), "src")
	run(t, "", "git", "clone", "-q", c.repo, src)
	run(t, c.repo, "git", "config", "receive.denyCurrentBranch", "ignore")
	write := func(files map[string]string) string {
		for p, text := range files {
			full := filepath.Join(src, p)
			_ = os.MkdirAll(filepath.Dir(full), 0o755)
			if text == "" {
				_ = os.Remove(full)
			} else if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		run(t, src, "git", "add", "-A")
		run(t, src, "git", "commit", "-qm", "x", "--allow-empty")
		return run(t, src, "git", "rev-parse", "HEAD")
	}
	start := write(map[string]string{"go.mod": "module demo\n\ngo 1.25\n", "README.md": "# demo\n", "all/all.go": "package all\n", "all/all_test.go": "package all\n\nimport \"testing\"\n\nfunc TestOne(t *testing.T) {}\n"})
	return func(j work) (string, string) {
		run(t, src, "git", "checkout", "-q", "--detach", start)
		c.spec.Base, c.spec.Subject = write(j.Before), write(j.Change)
		run(t, src, "git", "push", "-q", "--force", c.repo, "HEAD:"+c.spec.SubjectRef, c.spec.Base+":refs/heads/main")
		c.spec.Brief = "---\nbrief: a/01\nfiles: [" + strings.Join(strings.Fields(j.Files), ", ") + "]\n---\n# T\n"
		c.spec.Checks, c.spec.LimitSecs = j.Checks, 600
		changed := strings.Fields(run(t, src, "git", "diff", "--name-only", "--no-renames", c.spec.Base, c.spec.Subject))
		existing := strings.Fields(run(t, src, "git", "ls-tree", "-r", "--name-only", c.spec.Base))
		for _, why := range []string{brief.CheckPaths(changed, "docs/streams/a/brief-01-x.md"), brief.Undeclared(c.spec.Brief, changed, existing), brief.Unread(j.Checks)} {
			if why != "" {
				return asks, why
			}
		}
		c.spec.Old = &api.Old{Parent: c.spec.Base}
		c.spec.Old.Restore, c.spec.Old.Drop = brief.Judges(c.spec.Brief, changed, existing, j.Checks)
		w := inside(t, c)
		if err := w.checkout(t.Context()); err != nil {
			t.Fatal(err)
		}
		r, err := w.check(t.Context())
		switch {
		case err != nil:
			t.Fatal(j.Name, err)
		case r.Outcome != "ok":
			return fails, r.Detail
		case r.Look != "":
			return asks, r.Look
		}
		return lands, r.Notes
	}
}
