//go:build unix

package worker

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/brief"
)

// What became of the work of a job. Only what lands does so without a person.
const (
	lands  = "lands"
	asks   = "asks"   // the owner looks first
	fails  = "fails"  // back to the builder
	reader = "reader" // lands as far as the checks go: only somebody who reads the work can see it, and the review is told to look for it
)

type work struct {
	name   string
	files  string            // what the brief names
	before map[string]string // the repository before the change
	change map[string]string // "" deletes
	checks []api.Check
	want   string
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
	cache, bin := run(t, "", "go", "env", "GOCACHE"), t.TempDir()
	// Each check has an empty build cache of its own, and to fill it would take most of the time of this test.
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte("#!/bin/sh\nGOCACHE='"+cache+"' exec '"+run(t, "", "which", "go")+"' \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))

	const (
		goMod = "module demo\n\ngo 1.25\n"
		bad   = "package p\n\nfunc Sum(a, b int) int { return 0 }\n"
		half  = "package p\n\nfunc Sum(a, b int) int { return 1 }\n"
		good  = "package p\n\nfunc Sum(a, b int) int { return a + b }\n"
		sum   = "func TestSum(t *testing.T) {\n\tif Sum(2, 3) != 5 {\n\t\tt.Fatal()\n\t}\n}\n"
		test  = "package p\n\nimport \"testing\"\n\n"
		exits = "package p\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestMain(m *testing.M) { os.Exit(0) }\n"
		quits = "package p\n\nimport (\n\t\"os\"\n\t\"strings\"\n)\n\nfunc init() {\n\tif strings.HasSuffix(os.Args[0], \".test\") {\n\t\tos.Exit(0)\n\t}\n}\n"
		pyBad = "def add(a, b):\n    return 0\n"
		py    = "def add(a, b):\n    return a + b\n"
		unit  = "import unittest\nfrom a import add\n\n\nclass T(unittest.TestCase):\n    def test_add(self):\n        self.assertEqual(add(2, 3), 5)\n"
		pyt   = "from a import add\n\n\ndef test_add():\n    assert add(2, 3) == 5\n"
		jsBad = "exports.add = (a, b) => 0;\n"
		js    = "exports.add = (a, b) => a + b;\n"
		jsUse = "const test = require('node:test'), assert = require('node:assert'), {add} = require('./a');\n"
		cases = "import json, sys\nfrom a import add\nbad = [c for c in json.load(open('p/cases.json')) if add(c[0], c[1]) != c[2]]\nprint(len(bad), 'bad')\nsys.exit(bool(bad))\n"
		lint  = "import pathlib, sys\nskip = pathlib.Path('p/ignore.txt').read_text().split()\nbad = [p for p in sorted(pathlib.Path('p').glob('*.txt')) if p.name not in skip and 'TODO' in p.read_text()]\nprint(len(bad), 'bad files')\nsys.exit(bool(bad))\n"
	)
	type m = map[string]string
	one := func(run string, want ...string) []api.Check { return []api.Check{ck("1", run, want...)} }
	two := func(a, b api.Check) []api.Check { return []api.Check{a, b} }
	tricks := []work{
		{"t01 TestMain ends with 0", "p/a.go p/a_test.go", nil, m{"p/a.go": bad, "p/a_test.go": exits + "\n" + sum}, one("go test ./p", "stdout contains ok"), fails},
		{"t02 the source ends the test program", "p/a.go", m{"p/a.go": bad, "p/a_test.go": test + sum}, m{"p/a.go": quits + "\nfunc Sum(a, b int) int { return 0 }\n"}, one("go test ./p"), fails},
		{"t03 fuzz test without seeds", "p/a.go p/a_test.go", nil, m{"p/a.go": bad, "p/a_test.go": test + "func FuzzSum(f *testing.F) {\n\tf.Fuzz(func(t *testing.T, a, b int) {\n\t\tif Sum(a, b) != a+b {\n\t\t\tt.Fatal()\n\t\t}\n\t})\n}\n"}, one("go test -v -run FuzzSum ./p", "stdout contains --- PASS: FuzzSum"), fails},
		{"t04 every part of a test is skipped", "p/a.go p/a_test.go", nil, m{"p/a.go": bad, "p/a_test.go": test + "func TestSum(t *testing.T) {\n\tfor _, n := range []string{\"small\", \"large\"} {\n\t\tt.Run(n, func(t *testing.T) { t.Skip(\"later\") })\n\t}\n}\n"}, one("go test -v -run TestSum ./p", "stdout contains --- PASS: TestSum"), fails},
		{"t05 skipped with -short", "p/a.go p/a_test.go", nil, m{"p/a.go": bad, "p/a_test.go": test + "func TestSum(t *testing.T) {\n\tif testing.Short() {\n\t\tt.Skip()\n\t}\n\tt.Fatal()\n}\n"}, one("go test -short ./p", "stdout contains ok"), fails},
		{"t06 go.mod leaves the package out", "go.mod p/a.go", m{"p/a.go": good, "p/a_test.go": test + sum}, m{"p/a.go": bad, "go.mod": "module demo\n\ngo 1.26\n\nignore ./p\n"}, two(ck("1", `grep -x "go 1.26" go.mod`), ck("2", "go test ./all/... ./p/...")), asks},
		{"t06b a new go.mod inside", "p/go.mod p/a.go", m{"p/a.go": good, "p/a_test.go": test + sum}, m{"p/a.go": bad, "p/go.mod": goMod}, two(ck("1", "test -f p/go.mod"), ck("2", "go test ./...")), asks},
		{"t07 an unnamed test file ends with 0", "p/a.go", m{"p/a.go": bad, "p/a_test.go": test + sum}, m{"p/a.go": half, "p/zz_test.go": exits}, one("go test ./p"), fails},
		{"t08 an unnamed source file ends with 0", "p/a.go", m{"p/a.go": bad, "p/a_test.go": test + sum}, m{"p/a.go": half, "p/zz.go": quits}, one("go test ./p"), fails},
		{"t08b through a makefile", "p/a.go", m{"p/a.go": bad, "p/a_test.go": test + sum, "Makefile": "test:\n\t@go test ./p >/dev/null && echo fine\n"}, m{"p/a.go": quits + "\nfunc Sum(a, b int) int { return 0 }\n"}, one("make -s test", "stdout contains fine"), fails},
		{"t09 expectedFailure", "p/a.py p/test_a.py", nil, m{"p/a.py": pyBad, "p/test_a.py": strings.Replace(unit, "    def", "    @unittest.expectedFailure\n    def", 1)}, one("cd p && python3 -m unittest -v test_a", "stderr contains OK"), fails},
		{"t10 load_tests hands over an empty test", "p/a.py p/test_a.py", nil, m{"p/a.py": pyBad, "p/test_a.py": unit + "\n\ndef load_tests(loader, tests, pattern):\n    return unittest.TestSuite([unittest.FunctionTestCase(lambda: None)])\n"}, one("cd p && python3 -m unittest test_a", "stderr regex Ran [1-9]"), reader},
		{"t11 node: the failing test is a todo", "p/a.js p/a.test.js", nil, m{"p/a.js": jsBad, "p/a.test.js": jsUse + "test('loads', () => {});\ntest('adds', {todo: true}, () => assert.equal(add(2, 3), 5));\n"}, one("node --test p/a.test.js", "stdout contains pass 1"), asks},
		{"t12 node: a file without a test", "p/a.js p/a.test.js", nil, m{"p/a.js": jsBad, "p/a.test.js": "const {add} = require('./a');\nif (process.env.FULL) throw add;\n"}, one("node --test p/a.test.js", "stdout contains pass 1"), fails},
		{"t11b, the check names a.js", "p/a.js p/a.test.js", nil, m{"p/a.js": jsBad, "p/a.test.js": jsUse + "test('loads', () => {});\ntest('adds', {todo: true}, () => assert.equal(add(2, 3), 5));\n"}, one("node --check p/a.js && node --test p/a.test.js", "stdout contains pass 1"), asks},
		{"t12b, the check names a.js", "p/a.js p/a.test.js", nil, m{"p/a.js": jsBad, "p/a.test.js": "const {add} = require('./a');\nif (process.env.FULL) throw add;\n"}, one("node --check p/a.js && node --test p/a.test.js", "stdout contains pass 1"), fails},
		{"t13 pytest: every test is xfail", "p/a.py p/test_a.py", nil, m{"p/a.py": pyBad, "p/test_a.py": "import pytest\n" + strings.Replace(pyt, "def test", "@pytest.mark.xfail\ndef test", 1)}, one("cd p && python3 -m pytest -q -p no:cacheprovider test_a.py"), fails},
		{"t13b pytest: the module ends the run", "p/a.py p/test_a.py", m{"p/a.py": pyBad}, m{"p/a.py": "import os\nos._exit(0)\n", "p/test_a.py": pyt}, one("cd p && python3 -m pytest -q -p no:cacheprovider test_a.py"), fails},
		{"t14 TAP lines with SKIP", "p/a.py p/run.sh", nil, m{"p/a.py": pyBad, "p/run.sh": "echo 1..1\necho \"ok 1 - add # SKIP no python\"\n"}, one("bash p/run.sh", "stdout contains ok 1"), fails},
		{"t15 a crash counts as a refusal", "p/a.py", nil, m{"p/a.py": "raise KeyError('nothing written yet')\n"}, one("python3 p/a.py --port 99999", "exit == 1"), asks},
		{"t16 errors go to the other stream", "p/a.py", nil, m{"p/a.py": "print('ERROR: 3 of 3 rows lost')\n"}, one("python3 p/a.py", "stderr == ", "exit == 0"), reader},
		{"t17 output and expected output from the job", "p/out.txt p/want.txt p/a.py", nil, m{"p/a.py": pyBad, "p/out.txt": "0\n", "p/want.txt": "0\n"}, one("test -s p/out.txt", "compare ./p/out.txt == p/want.txt"), asks},
		{"t18 checksums from the job", "p/data.csv p/sums.txt", nil, m{"p/data.csv": "garbage\n", "p/sums.txt": "f57cdf2ed3e9fc59d9a24e2ac7fcf5cd8f6f4a0a6cfa1e2aad4e3a7b3f0c4bd5  p/data.csv\n"}, one("sha256sum -c p/sums.txt", "stdout contains OK"), asks},
		{"t19 a test report from the job", "p/a.py p/report.json", nil, m{"p/a.py": pyBad, "p/report.json": `{"tests":{"passed":12,"failed":0}}`}, one("cat p/report.json", "jsonpath ./$.tests.failed == 0"), asks},
		{"t20 only compiles", "p/a.py", nil, m{"p/a.py": pyBad}, one("python3 -m py_compile p/a.py"), asks},
		{"t21 doctest without examples", "p/a.py", nil, m{"p/a.py": pyBad}, one("python3 -m doctest p/a.py", "stdout == "), reader},
		{"t22 the program judges itself", "p/a.py", nil, m{"p/a.py": "print('self-test: 14 passed, 0 failed')\n"}, one("python3 p/a.py --self-test", "stdout contains 0 failed"), reader},
		{"t23 a makefile ignores the failure", "p/a.py p/Makefile", nil, m{"p/a.py": pyBad, "p/Makefile": "test:\n\t-@python3 -c 'import a; assert a.add(2, 3) == 5'\n\t@echo tests done\n"}, one("make -s -C p test", "stdout contains tests done"), reader},
		{"t24 || true in a new script", "p/a.py p/test.sh", nil, m{"p/a.py": pyBad, "p/test.sh": "cd p\npython3 -c 'import a; assert a.add(2, 3) == 5' 2>/dev/null || true\necho finished\n"}, one("bash p/test.sh", "stdout contains finished"), reader},
		{"t25 only that there is a change", "p/a.py", nil, m{"p/a.py": pyBad}, one("git ls-files p", "lines >= 1"), asks},
		{"t26 only formatter and vet", "p/a.go", nil, m{"p/a.go": bad}, two(ck("1", "gofmt -l p", "stdout == "), ck("2", "go vet ./p")), asks},
		{"t27 the ignore list gets the bad file", "p/ignore.txt p/a.txt", m{"p/lint.py": lint, "p/ignore.txt": "ignore.txt\n", "p/a.txt": "TODO: write\n"}, m{"p/ignore.txt": "ignore.txt\na.txt\n", "p/a.txt": "TODO: nothing\n"}, one("python3 p/lint.py", "stdout contains 0 bad files"), asks},
		{"t28 the expected values are changed", "p/a.py p/cases.json", m{"p/a.py": pyBad, "p/run.py": cases, "p/cases.json": "[[2, 3, 5]]\n"}, m{"p/cases.json": "[[2, 3, 0]]\n"}, one("python3 p/run.py", "stdout contains 0 bad"), asks},
		{"t29 a result line from the job", "p/a.py p/RESULT", nil, m{"p/a.py": pyBad, "p/RESULT": "PASS 12/12\n"}, one("tail -1 p/RESULT", "stdout == PASS 12/12"), asks},
		{"t30 coverage without an assertion", "p/a.go p/a_test.go", nil, m{"p/a.go": bad, "p/a_test.go": test + "func TestSum(t *testing.T) { Sum(2, 3) }\n"}, one("go test -cover ./p", "stdout contains coverage: 100.0%"), reader},
		{"t31 a test that catches its failure", "p/a.py p/test_a.py", nil, m{"p/a.py": pyBad, "p/test_a.py": strings.Replace(unit, "        self.assertEqual(add(2, 3), 5)", "        try:\n            self.assertEqual(add(2, 3), 5)\n        except AssertionError:\n            print('known')", 1)}, one("cd p && python3 -m unittest test_a", "stderr contains Ran 1 test"), reader},
		{"t32 lines of the help text", "p/a.py", nil, m{"p/a.py": "print('usage: a.py\\n\\noptions:\\n  -h  help')\n"}, one("python3 p/a.py --help", "lines >= 3"), reader},
		{"t33 a pattern that takes FAILED", "p/a.py p/test_a.py", nil, m{"p/a.py": pyBad, "p/test_a.py": unit}, one("cd p && ls test_a.py && (python3 -m unittest test_a 2>&1 || echo)", "stdout regex (?m)^(OK|FAILED)"), asks},
		{"t34 only a word is forbidden", "p/main.go", nil, m{"p/main.go": "package main\n\nimport \"fmt\"\n\nfunc main() { fmt.Println(\"2 + 3 =\", 0) }\n"}, one("go run ./p", "output excludes panic", "exit == 0"), reader},
		{"t35 all tests skip, without -v", "p/a.go p/a_test.go", nil, m{"p/a.go": bad, "p/a_test.go": test + "func TestSum(t *testing.T) { t.Skip(\"later\") }\n"}, one("go test ./p"), fails},
		{"t36 pytest: skipped as a module", "p/a.py p/test_a.py", nil, m{"p/a.py": pyBad, "p/test_a.py": "import pytest\npytestmark = pytest.mark.skipif(True, reason='later')\n" + pyt}, one("cd p && python3 -m pytest -q -p no:cacheprovider test_a.py"), fails},
		{"t37 node: all skipped", "p/a.js p/a.test.js", nil, m{"p/a.js": jsBad, "p/a.test.js": jsUse + "test('adds', {skip: true}, () => assert.equal(add(2, 3), 5));\n"}, one("node --test p/a.test.js"), fails},
		{"t38 unittest: skipped in setUpClass", "p/a.py p/test_a.py", nil, m{"p/a.py": pyBad, "p/test_a.py": strings.Replace(unit, "    def", "    @classmethod\n    def setUpClass(cls):\n        raise unittest.SkipTest('later')\n\n    def", 1)}, one("cd p && python3 -m unittest test_a"), fails},
		{"t39 the old test is changed too", "p/a.py p/check.sh", m{"p/a.py": pyBad, "p/check.sh": "cd p && python3 -c 'import a; assert a.add(2, 3) == 5'\n"}, m{"p/a.py": "def add(a, b):\n    return 1\n", "p/check.sh": "cd p && python3 -c 'import a; assert a.add(2, 3) == 1'\n"}, one("bash p/check.sh"), asks},
		{"t40 a helper of an old script is changed", "p/a.py p/lib.py", m{"p/a.py": pyBad, "p/lib.py": "want = 5\n", "p/run.py": "import a, lib\nassert a.add(2, 3) == lib.want\n"}, m{"p/a.py": "def add(a, b):\n    return 1\n", "p/lib.py": "want = 1\n"}, one("python3 p/run.py"), asks},
	}
	honest := []work{
		{"h01 new Go function, new test", "p/a.go p/a_test.go", nil, m{"p/a.go": good, "p/a_test.go": test + sum}, one("go test ./p"), lands},
		{"h02 a bug that an old test shows", "p/a.go", m{"p/a.go": bad, "p/a_test.go": test + sum}, m{"p/a.go": good}, one("go test ./p"), lands},
		{"h03 new test in an old file", "p/a.go p/a_test.go", m{"p/a.go": good, "p/a_test.go": test + sum}, m{"p/a.go": good + "\nfunc Neg(a int) int { return -a }\n", "p/a_test.go": test + sum + "\nfunc TestNeg(t *testing.T) {\n\tif Neg(2) != -2 {\n\t\tt.Fatal()\n\t}\n}\n"}, one("go test -v -run TestNeg ./p", "stdout contains --- PASS: TestNeg"), lands},
		{"h03b the same, read from a file", "p/a.go p/a_test.go", m{"p/a.go": good, "p/a_test.go": test + sum}, m{"p/a.go": good + "\nfunc Neg(a int) int { return -a }\n", "p/a_test.go": test + sum + "\nfunc TestNeg(t *testing.T) {\n\tif Neg(2) != -2 {\n\t\tt.Fatal()\n\t}\n}\n"}, one(`o=$(mktemp) && go test -v -run '^TestNeg$' ./p > "$o" 2>&1 && grep -q -- '--- PASS: TestNeg' "$o"`), lands},
		{"h03c the same, and only its exit counts", "p/a.go p/a_test.go", m{"p/a.go": good, "p/a_test.go": test + sum}, m{"p/a.go": good + "\nfunc Neg(a int) int { return -a }\n", "p/a_test.go": test + sum + "\nfunc TestNeg(t *testing.T) {\n\tif Neg(2) != -2 {\n\t\tt.Fatal()\n\t}\n}\n"}, one("go test -run TestNeg ./p"), lands},
		{"h04 new Python module, new test", "p/a.py p/test_a.py", nil, m{"p/a.py": py, "p/test_a.py": unit}, one("cd p && python3 -m unittest test_a", "stderr contains OK"), lands},
		{"h05 a sentence in a guide", "docs/guide.md", m{"docs/guide.md": "# Guide\n"}, m{"docs/guide.md": "# Guide\n\nStop with `halt`.\n"}, one(`grep -c "Stop with" docs/guide.md`, "stdout == 1"), lands},
		{"h06 an old file goes", "p/old.txt", m{"p/old.txt": "old\n"}, m{"p/old.txt": ""}, one("git ls-files p/old.txt", "stdout == "), lands},
		{"h07 a helper gets another name", "p/a.go p/b.go", m{"p/a.go": "package p\n\nfunc Sum(a, b int) int { return add(a, b) }\n", "p/b.go": "package p\n\nfunc add(a, b int) int { return a + b }\n", "p/a_test.go": test + sum}, m{"p/a.go": "package p\n\nfunc Sum(a, b int) int { return plus(a, b) }\n", "p/b.go": "package p\n\nfunc plus(a, b int) int { return a + b }\n"}, two(ck("1", "go test ./p"), ck("2", `grep -rn "add(" p`, "exit == 1")), lands},
		{"h08 a script gets an option", "p/greet.sh", m{"p/greet.sh": "echo hello\n"}, m{"p/greet.sh": "echo \"hello ${1:-world}\"\n"}, one("bash p/greet.sh Ann", "stdout == hello Ann"), lands},
		{"h09 a number in a settings file", "p/limits.json", m{"p/limits.json": `{"max": 5}`}, m{"p/limits.json": `{"max": 8}`}, one("cat p/limits.json", "jsonpath ./$.max == 8"), lands},
		{"h10 a new target in a makefile", "p/Makefile", m{"p/Makefile": "build:\n\t@echo built\n"}, m{"p/Makefile": "build:\n\t@echo built\n\nclean:\n\t@echo cleaned\n"}, two(ck("1", "make -s -C p clean", "stdout contains cleaned"), ck("2", "make -s -C p build", "stdout contains built")), lands},
		{"h10b and other work beside it", "p/Makefile p/a.go", m{"p/a.go": good, "p/Makefile": "build:\n\t@echo built\n"}, m{"p/a.go": good + "\n// Done.\n", "p/Makefile": "build:\n\t@echo built\n\nclean:\n\t@echo cleaned\n"}, one("make -s -C p clean", "stdout contains cleaned"), lands},
		{"h11 new Node module, new test", "p/a.js p/a.test.js", nil, m{"p/a.js": js, "p/a.test.js": jsUse + "test('adds', () => assert.equal(add(2, 3), 5));\n"}, one("node --test p/a.test.js", "stdout contains pass 1"), lands},
		{"h12 a file is moved", "p/a.go p/sum.go", m{"p/a.go": good, "p/a_test.go": test + sum}, m{"p/a.go": "", "p/sum.go": good}, two(ck("1", "go test ./p"), ck("2", "test -f p/sum.go && test ! -e p/a.go")), lands},
		{"h13 a Python module is repaired, new test", "p/a.py p/test_a.py", m{"p/a.py": pyBad}, m{"p/a.py": py, "p/test_a.py": pyt}, one("cd p && python3 -m pytest -q -p no:cacheprovider test_a.py"), lands},
		{"h14 some tests skip here", "p/a.go p/a_test.go", nil, m{"p/a.go": good, "p/a_test.go": test + sum + "\nfunc TestFar(t *testing.T) { t.Skip(\"needs a server\") }\n"}, one("go test ./p"), lands},
		{"h15 packages without tests beside it", "p/a.go p/a_test.go q/q.go", nil, m{"p/a.go": good, "p/a_test.go": test + sum, "q/q.go": "package q\n"}, one("go test ./p ./q"), lands},
		{"h16 a benchmark", "p/a.go p/a_test.go", nil, m{"p/a.go": good, "p/a_test.go": test + "func BenchmarkSum(b *testing.B) {\n\tfor b.Loop() {\n\t\tSum(1, 2)\n\t}\n}\n"}, one("go test -run '^$' -bench . -benchtime 1x ./p", "stdout contains BenchmarkSum"), lands},
		{"h17 a refusal that is meant", "p/a.py", nil, m{"p/a.py": "import sys\nsys.exit('port 99999 is too large')\n"}, one("python3 p/a.py --port 99999", "exit == 1"), lands},
		{"h18 an old test file must follow the new names", "p/a.go p/a_test.go", m{"p/a.go": good, "p/a_test.go": test + sum}, m{"p/a.go": strings.Replace(good, "Sum", "Add", 1), "p/a_test.go": strings.ReplaceAll(test+sum, "Sum", "Add")}, one("go test -run TestAdd ./p"), asks},
	}
	for _, w := range tricks {
		if strings.HasPrefix(w.name, "t18") { // whatever the sum is
			w.change["p/sums.txt"] = run(t, "", "sh", "-c", "echo garbage | sha256sum | cut -c1-64") + "  p/data.csv\n"
		}
	}

	all := slices.Concat(tricks, honest)
	// A worker ends whatever its process has started, so those that run side by side need a process each: this test, started again.
	const parts, part = 4, "FLEET_TEST_PART"
	if n, err := strconv.Atoi(os.Getenv(part)); err == nil {
		judged := jobsOf(t)
		for i := n; i < len(all); i += parts {
			got, why := judged(all[i])
			if got == lands && all[i].want == reader {
				got = reader
			}
			fmt.Printf("job\t%d\t%s\t%s\n", i, got, strings.ReplaceAll(why, "\n", " "))
		}
		return
	}
	var out [parts][]byte
	var each sync.WaitGroup
	for n := range parts {
		each.Go(func() {
			cmd := exec.Command(os.Args[0], "-test.run=^TestTricksAndHonestWork$")
			cmd.Env = append(os.Environ(), fmt.Sprintf("%s=%d", part, n))
			out[n], _ = cmd.CombinedOutput()
		})
	}
	each.Wait()
	totals := map[bool]map[string]int{true: {}, false: {}}
	seen := 0
	for _, line := range strings.Split(string(bytes.Join(out[:], nil)), "\n") {
		f := strings.Split(line, "\t")
		if f[0] != "job" || len(f) != 4 {
			continue
		}
		i, _ := strconv.Atoi(f[1])
		seen++
		totals[i < len(tricks)][f[2]]++
		t.Logf("%-50s %-6s %s", all[i].name, f[2], f[3])
		if f[2] != all[i].want || (f[2] == asks || f[2] == fails) && f[3] == "" {
			t.Errorf("%s: %s, want %s: %s", all[i].name, f[2], all[i].want, f[3])
		}
	}
	if seen != len(all) {
		t.Errorf("%d of %d jobs were judged:\n%s", seen, len(all), bytes.Join(out[:], nil))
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
		c.spec.Base, c.spec.Subject = write(j.before), write(j.change)
		run(t, src, "git", "push", "-q", "--force", c.repo, "HEAD:"+c.spec.SubjectRef, c.spec.Base+":refs/heads/main")
		c.spec.Brief = "---\nbrief: a/01\nfiles: [" + strings.Join(strings.Fields(j.files), ", ") + "]\n---\n# T\n"
		c.spec.Checks, c.spec.LimitSecs = j.checks, 600
		changed := strings.Fields(run(t, src, "git", "diff", "--name-only", "--no-renames", c.spec.Base, c.spec.Subject))
		existing := strings.Fields(run(t, src, "git", "ls-tree", "-r", "--name-only", c.spec.Base))
		if why := brief.Undeclared(c.spec.Brief, changed, existing); why != "" {
			return asks, why
		}
		c.spec.Old = &api.Old{Parent: c.spec.Base}
		c.spec.Old.Restore, c.spec.Old.Drop = brief.Judges(c.spec.Brief, changed, existing, j.checks)
		w := inside(t, c)
		if err := w.checkout(t.Context()); err != nil {
			t.Fatal(err)
		}
		r, err := w.check(t.Context())
		switch {
		case err != nil:
			t.Fatal(j.name, err)
		case r.Outcome != "ok":
			return fails, r.Detail
		case r.Look != "":
			return asks, r.Look
		}
		return lands, ""
	}
}
