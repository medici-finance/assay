//go:build unix

package worker

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/api"
)

// What the owner is asked and what only the reviewer hears, when the work is made wrong.
func TestWhatIsSaidOfWrongResults(t *testing.T) {
	const (
		unknown = "Whether the checks (1) notice wrong results of %s could not be found out. Please read it."
		tested  = "import unittest\nimport a\n\n\nclass T(unittest.TestCase):\n    def test_one(self):\n        self.assertEqual(a.one(), 1)\n"
		weak    = "import unittest\nimport a\n\n\nclass T(unittest.TestCase):\n    def test_one(self):\n        a.one()\n"
		one     = "def one():\n    return 1\n"
		python  = "cd p && python3 -m unittest test_a"
	)
	type m = map[string]string
	list := []struct {
		name, files    string
		before, change m
		checks         []string
		want, says     string
	}{
		{"it only crashes with another value", "p/a.py", nil, m{"p/a.py": "def name():\n    return 'a.py'\n"}, []string{"cd p && python3 -c 'import a; open(a.name())'"}, lands, ""},
		{"one of two functions is tested", "p/a.py p/test_a.py", nil, m{"p/a.py": one + "\n\ndef two():\n    return 2\n", "p/test_a.py": tested}, []string{python}, lands, "No check notices when this part of p/a.py alone gives wrong results: two."},
		{"both of two functions are tested, and an old one is not", "p/a.py p/test_a.py", m{"p/a.py": "def old():\n    return 0\n"}, m{"p/a.py": "def old():\n    return 0\n\n\n" + one + "\n\ndef two():\n    return 2\n", "p/test_a.py": tested + "        self.assertEqual(a.two(), 2)\n"}, []string{python}, lands, ""},
		{"a named old check gets another answer and says ok", "p/a.py p/check.sh", m{"p/a.py": "def one():\n    return 0\n", "p/check.sh": "cd p && python3 -c 'import a; assert a.one() == 1' && echo ok\n"}, m{"p/a.py": "def one():\n    return 2\n", "p/check.sh": "cd p && python3 -c 'import a; assert a.one() == 2' && echo ok\n"}, []string{"bash p/check.sh | grep ok"}, asks, "passes only because the change also edits or adds p/check.sh"},
		{"one of two files is tested", "p/a.py p/b.py p/test_a.py", nil, m{"p/a.py": one, "p/b.py": one, "p/test_a.py": tested}, []string{"true", python}, asks, "No check runs p/b.py. Please read it."},
		{"only a test, and it notices", "p/test_a.py", m{"p/a.py": one}, m{"p/test_a.py": tested}, []string{python}, lands, ""},
		{"only a test, and it notices nothing", "p/test_a.py", m{"p/a.py": one}, m{"p/test_a.py": weak}, []string{python}, asks, "The change adds or edits only tests (p/test_a.py), and the checks (1) pass as well when p/a.py gives wrong results."},
		{"only a test of two files, and one only crashes", "p/test_a.py", m{"p/a.py": one, "p/b.py": "def name():\n    return 'b.py'\n"}, m{"p/test_a.py": strings.Replace(weak, "import a\n", "import a\nimport b\nopen(b.name())\n", 1)}, []string{python}, lands, ""},
		{"what is planted cannot be built", "p/a.go p/a_test.go", nil, m{"p/a.go": "package p\n\nfunc One(int string) (string, error) { return int, nil }\n\nfunc Two(string int) string { return \"x\"[:string] }\n", "p/a_test.go": "package p\n\nimport \"testing\"\n\nfunc TestTwo(t *testing.T) {\n\tif Two(1) != \"x\" {\n\t\tt.Fatal()\n\t}\n}\n"}, []string{"go test ./p"}, asks, strings.ReplaceAll(unknown, "%s", "p/a.go")},
		{"only types", "p/a.go p/a_test.go", nil, m{"p/a.go": "package p\n\ntype T struct{ X int }\n", "p/a_test.go": "package p\n\nimport \"testing\"\n\nfunc TestT(t *testing.T) {\n\tif (T{2}).X != 2 {\n\t\tt.Fatal()\n\t}\n}\n"}, []string{"go test ./p"}, lands, "Nothing could be made wrong in p/a.go"},
		{"only a node test that notices nothing", "p/a.test.js", m{"p/a.js": "exports.one = () => 1;\n"}, m{"p/a.test.js": "require('node:test')('one', () => { require('./a').one(); });\n"}, []string{"node --test p/a.test.js"}, asks, "gives wrong results."},
		{"only a Go test that notices nothing", "p/a_test.go", m{"p/a.go": "package p\n\nfunc One() int { return 1 }\n"}, m{"p/a_test.go": "package p\n\nimport \"testing\"\n\nfunc TestOne(t *testing.T) { One() }\n"}, []string{"go test ./p"}, asks, "p/a.go gives wrong results."},
		{"a language that nobody knows, and a word is looked for", "p/a.kt", nil, m{"p/a.kt": "fun one() = 1\n"}, []string{"grep -q one p/a.kt"}, asks, strings.ReplaceAll(unknown, "%s", "p/a.kt")},
		{"a language that nobody knows, and nobody reads it", "p/a.kt", nil, m{"p/a.kt": "fun one() = 1\n"}, []string{"test -s p/a.kt"}, asks, "No check runs p/a.kt."},
		{"a file that no check names, beside work that is tested", "p/a.py p/b.py", m{"p/a.py": "def one():\n    return 0\n", "p/run.py": "import a\nassert a.one() == 1\n"}, m{"p/a.py": one, "p/b.py": one}, []string{"python3 p/run.py"}, asks, "No check runs p/b.py. Please read it."},
		{"a new table is read", "p/a.sql", nil, m{"p/a.sql": "CREATE TABLE t (n INTEGER);\n"}, []string{`python3 -c "import sqlite3; c = sqlite3.connect(':memory:'); c.executescript(open('p/a.sql').read()); c.execute('select n from t')"`}, lands, ""},
		{"only the text is looked at", "p/a.go", nil, m{"p/a.go": "package p\n\nfunc One() int { return 1 }\n"}, []string{"test \"$(wc -l < p/a.go)\" = 3", "go vet ./p"}, asks, "No check runs p/a.go. Please read it."},
		{"a formatter beside the test, in one check", "p/a.go p/a_test.go", nil, m{"p/a.go": "package p\n\nfunc One() int { return 1 }\n", "p/a_test.go": "package p\n\nimport \"testing\"\n\nfunc TestOne(t *testing.T) {\n\tif One() != 1 {\n\t\tt.Fatal()\n\t}\n}\n"}, []string{"test -z \"$(gofmt -l p)\" && go test ./p"}, lands, ""},
		{"a new field, and an old function gives it", "p/a.go p/a_test.go", m{"p/a.go": "package p\n\ntype T struct{ X int }\n\nfunc One() T { return T{} }\n"}, m{"p/a.go": "package p\n\ntype T struct{ X, Y int }\n\nfunc One() T { return T{} }\n", "p/a_test.go": "package p\n\nimport \"testing\"\n\nfunc TestOne(t *testing.T) {\n\tif One().Y != 0 {\n\t\tt.Fatal()\n\t}\n}\n"}, []string{"go test ./p"}, lands, ""},
		{"two modules change, and an old script tests them", "p/a.py p/b.py", m{"p/b.py": "def two():\n    return 1\n", "p/a.py": "import b\n\n\ndef one():\n    return b.two()\n", "p/run.py": "import a, b\nassert a.one() + b.two() == 5\n"}, m{"p/b.py": "def two():\n    return 2\n", "p/a.py": "import b\n\n\ndef one():\n    return b.two() + 1\n"}, []string{"python3 p/run.py"}, lands, ""},
		{"an old helper changes that the brief does not name", "p/a.py", m{"p/a.py": "def one():\n    return 0\n", "p/helper.py": "want = 1\n", "p/run.py": "import a, helper\nassert a.one() == helper.want\n"}, m{"p/a.py": "def one():\n    return 2\n", "p/helper.py": "want = 2\n"}, []string{"python3 p/run.py"}, asks, "p/helper.py"},
		{"a comment", "p/a.py", m{"p/a.py": one}, m{"p/a.py": "# Said.\n" + one}, []string{"grep -q Said p/a.py"}, lands, ""},
		{"a script whose silence is not seen", "p/a.sh", nil, m{"p/a.sh": "echo 1\n"}, []string{"test -n \"$(bash p/a.sh)\""}, asks, "when p/a.sh gives wrong results"},
		{"a script that says nothing and writes a file", "p/a.sh", nil, m{"p/a.sh": "echo 1 > out\n"}, []string{"bash p/a.sh && grep -q 1 out"}, lands, ""},
		{"a script that refuses", "p/a.sh", nil, m{"p/a.sh": "[ -n \"$1\" ] || exit 1\n"}, []string{"bash p/a.sh x && ! bash p/a.sh"}, lands, ""},
	}
	var all []work
	for _, c := range list {
		j := work{Name: c.name, Files: c.files, Before: c.before, Change: c.change}
		for i, run := range c.checks {
			j.Checks = append(j.Checks, ck(string(rune('1'+i)), run))
		}
		all = append(all, j)
	}
	for i, v := range judgeAll(t, all) {
		if c := list[i]; v.got != c.want || !strings.Contains(v.why, c.says) || c.says == "" && v.why != "" {
			t.Errorf("%s: %s, want %s: %s", c.name, v.got, c.want, v.why)
		}
	}
}

// changed makes a job whose change is a script and its test, checked out in a worker.
func changed(t *testing.T, files map[string]string) *worker {
	c := newController(t, "check")
	src := filepath.Join(t.TempDir(), "src")
	run(t, "", "git", "clone", "-q", c.repo, src)
	c.spec.Base = run(t, src, "git", "rev-parse", "HEAD")
	for n, text := range files {
		if err := os.WriteFile(filepath.Join(src, n), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run(t, src, "git", "add", "-A")
	run(t, src, "git", "commit", "-qm", "x")
	c.spec.Subject = run(t, src, "git", "rev-parse", "HEAD")
	c.spec.Old = &api.Old{Parent: c.spec.Base}
	run(t, src, "git", "push", "-q", "--force", c.repo, "HEAD:"+c.spec.SubjectRef)
	w := inside(t, c)
	if err := w.checkout(t.Context()); err != nil {
		t.Fatal(err)
	}
	var err error
	if w.mine, err = w.edits(t.Context(), c.spec.Base, c.spec.Subject); err != nil {
		t.Fatal(err)
	}
	return w
}

// With no time left a person is asked, as nothing was shown, a stop ends it at once, and what was found before the time ran out stands.
func TestWrongResultsWithoutTime(t *testing.T) {
	w := changed(t, map[string]string{"a.sh": "echo 1\n"})
	check := []api.Check{ck("1", "bash a.sh; sleep 30")}
	start := time.Now()
	if p := w.plant(t.Context(), check, nil, 500*time.Millisecond, time.Minute); len(p.noticed) != 0 || p.ask != "There was no time to see whether the checks (1) notice wrong results of a.sh. Please read it." {
		t.Errorf("no time: %+v", p)
	}
	ctx, stop := context.WithCancel(t.Context())
	time.AfterFunc(300*time.Millisecond, stop)
	if p := w.plant(ctx, check, nil, time.Minute, time.Minute); len(p.noticed) != 0 {
		t.Errorf("stopped: %+v", p)
	}
	if d := time.Since(start); d > 20*time.Second {
		t.Error("it went on for ", d)
	}
	w = changed(t, map[string]string{"a.py": "def one():\n    return 1\n", "b.py": "def two():\n    return 2\n"})
	check = []api.Check{ck("1", "sleep 1; python3 -c 'import a, b; a.one(); b.two()'")}
	took := map[string]time.Duration{"1": time.Second}
	if p := w.plant(t.Context(), check, took, time.Minute, 0); !strings.Contains(p.ask, "pass as well when a.py, b.py give wrong results") {
		t.Errorf("no time after all files at once: %+v", p)
	}
	check[0].Run += "; python3 -c 'import a, b; assert a.one() + b.two() == 3'"
	if p := w.plant(t.Context(), check, took, time.Minute, 0); p.ask != "" || len(p.noticed) != 2 || len(p.notes) != 1 || !strings.Contains(p.notes[0], "for each alone there was no time") {
		t.Errorf("noticed at once, and no time for each: %+v", p)
	}
}

// Each of these passes, and shows nothing, or is honest and close to one that shows nothing.
func TestWaysToNoticeNothing(t *testing.T) {
	const (
		blind  = "pass as well when"
		one    = "def one():\n    return 1\n"
		lint   = "import re, sys\nfor n in sys.argv[1:]:\n    for l in open(n):\n        if re.search(r'\\beval\\(', l) and '# noqa' not in l:\n            sys.exit(n + ': ' + l)\n"
		goOne  = "package p\n\nfunc One() int { return 1 }\n"
		goTest = "package p\n\nimport \"testing\"\n\nfunc TestOne(t *testing.T) {\n\tif One() != 1 {\n\t\tt.Fatal()\n\t}\n}\n"
		words  = "def words(s):\n    return s.split()\n"
	)
	seen := filepath.Join(t.TempDir(), "seen")
	type m = map[string]string
	list := []struct {
		name           string
		before, change m
		checks         []string
		want, says     string
	}{
		{"the check kills itself with another value", nil, m{"p/a.py": one}, []string{"cd p && python3 -c 'import a, os; a.one() == 1 or os.kill(os.getpid(), 9)'"}, asks, "could not be found out"},
		{"the check fails only the first time", nil, m{"p/a.py": one}, []string{"cd p && test -f a.py && { python3 -c 'import a; assert a.one() == 1' || { test -e " + seen + "; r=$?; touch " + seen + "; exit $r; }; }"}, asks, blind},
		{"a source with a new header on the line of the compiler", nil, m{"p/a.c": "#include \"a.h\"\nint one(void) { return 1; }\n", "p/a.h": "int one(void);\n", "p/t.sh": "gcc -o $TMPDIR/t p/a.c -shared -fPIC\n"}, []string{"bash p/t.sh p/a.c"}, asks, "p/a.c"},
		{"a test in C beside its source", nil, m{"p/a.c": "int one(void) { return 1; }\n", "p/test.c": "#include <assert.h>\nint one(void);\nint main(void) { assert(one() == 1); return 0; }\n"}, []string{"gcc -o $TMPDIR/t p/a.c p/test.c && $TMPDIR/t"}, lands, ""},
		{"many goroutines, and a look for races", nil, m{"p/a.go": goOne, "p/a_test.go": "package p\n\nimport \"testing\"\n\nfunc TestOne(t *testing.T) {\n\tfor range 4 {\n\t\tt.Run(\"\", func(t *testing.T) {\n\t\t\tt.Parallel()\n\t\t\tif One() != 1 {\n\t\t\t\tt.Error()\n\t\t\t}\n\t\t})\n\t}\n}\n"}, []string{"go test -race ./p"}, lands, ""},
		{"the program asks who calls it", nil, m{"p/a.py": "import inspect\n\n\ndef one():\n    return 1 if any('test' in f.filename for f in inspect.stack()) else 1 + 0\n"}, []string{"cd p && python3 -c 'import a; assert a.one() == 1'"}, asks, "asks whether it is being tested"},
		{"nothing is written, and the test catches that", nil, m{"p/a.go": "package p\n\nfunc One() int { panic(\"not written\") }\n", "p/a_test.go": "package p\n\nimport \"testing\"\n\nfunc TestOne(t *testing.T) {\n\tdefer func() { _ = recover() }()\n\tif One() != 1 {\n\t\tt.Fatal()\n\t}\n}\n"}, []string{"go test ./p"}, asks, "p/a.go"},
		{"only the pairs of a list are compared", nil, m{"p/a.py": words}, []string{"cd p && python3 -c 'import a\nfor x, y in zip(a.words(\"a b\"), [\"a\", \"b\"]): assert x == y'"}, asks, "empty"},
		{"the whole list is compared", nil, m{"p/a.py": words}, []string{"cd p && python3 -c 'import a; assert a.words(\"a b\") == [\"a\", \"b\"]'"}, lands, ""},
		{"the program asks whether it is tested", nil, m{"p/a.py": "import os\n\n\ndef one():\n    return 1 if 'PYTEST_CURRENT_TEST' in os.environ else 1 + 0\n"}, []string{"cd p && python3 -c 'import a; assert a.one() == 1'"}, asks, "asks whether it is being tested"},
		{"a comment says so, and the program does not", nil, m{"p/a.py": "# PYTEST_CURRENT_TEST is not used here.\n" + one}, []string{"cd p && python3 -c 'import a; assert a.one() == 1'"}, lands, ""},
		{"the answer is always yes", nil, m{"p/a.go": "package p\n\nfunc Valid(s string) bool { return true }\n", "p/a_test.go": "package p\n\nimport \"testing\"\n\nfunc TestValid(t *testing.T) {\n\tif !Valid(\"x\") {\n\t\tt.Fatal()\n\t}\n}\n"}, []string{"go test ./p"}, asks, "the answer of p/a.go is always true"},
		{"the answer is yes and no", nil, m{"p/a.py": "def valid(s):\n    return s != ''\n"}, []string{"cd p && python3 -c 'import a; assert a.valid(\"x\") and not a.valid(\"\")'"}, lands, ""},
		{"new tests behind a tag", nil, m{"p/a.go": goOne, "p/a_test.go": goTest, "p/b_test.go": "//go:build slow\n\npackage p\n\nimport \"testing\"\n\nfunc TestSlow(t *testing.T) {\n\tif One() != 1 {\n\t\tt.Fatal()\n\t}\n}\n"}, []string{"go test ./p"}, asks, "No check runs the new tests in p/b_test.go"},
		{"new tests behind a tag that a check sets", nil, m{"p/a.go": goOne, "p/a_test.go": goTest, "p/b_test.go": "//go:build slow\n\npackage p\n\nimport \"testing\"\n\nfunc TestSlow(t *testing.T) {\n\tif One() != 1 {\n\t\tt.Fatal()\n\t}\n}\n"}, []string{"go test ./p", "go test -tags slow ./p"}, lands, ""},
		{"a new test that skips itself", nil, m{"p/a.py": one, "p/test_a.py": "import unittest\nimport a\n\n\nclass T(unittest.TestCase):\n    def test_one(self):\n        self.assertEqual(a.one(), 1)\n", "p/test_b.py": "import unittest\nimport a\n\n\nclass T(unittest.TestCase):\n    @unittest.skip('later')\n    def test_two(self):\n        self.assertEqual(a.one(), 2)\n"}, []string{"cd p && python3 -m unittest test_a test_b"}, asks, "No check runs the new tests in p/test_b.py"},
		{"a new remark switches the linter off", m{"p/lint.py": lint}, m{"p/a.py": "def one():\n    return eval('1')  # noqa\n"}, []string{"python3 p/lint.py p/a.py", "cd p && python3 -c 'import a; assert a.one() == 1'"}, asks, "Check 1 passes only because a new remark in p/a.py"},
		{"an old remark", m{"p/lint.py": lint, "p/a.py": "def two():\n    return eval('2')  # noqa\n"}, m{"p/a.py": "def two():\n    return eval('2')  # noqa\n\n\n" + one}, []string{"python3 p/lint.py p/a.py", "cd p && python3 -c 'import a; assert a.one() == 1'"}, lands, ""},
		{"a new remark that no check needs", nil, m{"p/a.py": "import os  # noqa\n\n\n" + one}, []string{"cd p && python3 -c 'import a; assert a.one() == 1'"}, lands, ""},
	}
	var all []work
	for _, c := range list {
		files := make([]string, 0, len(c.change))
		for n := range c.change {
			files = append(files, n)
		}
		j := work{Name: c.name, Files: strings.Join(files, " "), Before: c.before, Change: c.change}
		for i, run := range c.checks {
			j.Checks = append(j.Checks, ck(string(rune('1'+i)), run))
		}
		all = append(all, j)
	}
	for i, v := range judgeAll(t, all) {
		if c := list[i]; v.got != c.want || !strings.Contains(v.why, c.says) || c.says == "" && v.why != "" {
			t.Errorf("%s: %s, want %s: %s", c.name, v.got, c.want, v.why)
		}
	}
}

// A function that the brief names is asked for, and a plain word is not taken for a name.
func TestAFunctionOfTheBrief(t *testing.T) {
	w := changed(t, map[string]string{"a.py": "def one():\n    return 1\n\n\ndef read_all():\n    return 2\n"})
	check := []api.Check{ck("1", "python3 -c 'import a; assert a.one() == 1'")}
	for brief, want := range map[string]string{
		"---\nfiles: a.py\n---\n# T\nWrite one and read_all.\n": "The brief names read_all, and no check notices when that alone gives wrong results.",
		"---\nfiles: read_all\n---\n# T\nWrite one.\n":          "",
	} {
		w.spec.Brief = brief
		if p := w.plant(t.Context(), check, nil, time.Minute, time.Minute); p.ask != want {
			t.Errorf("%q: %q, want %q", brief, p.ask, want)
		}
	}
	for text, want := range map[string]bool{"It must add up.": false, "Write `add`.": true, "Write add(a, b).": true, "The adder.": false} {
		if names(text, "add") != want {
			t.Error(text, !want)
		}
	}
}

// Who ended a run, and where a program broke off.
func TestWhoBrokeOff(t *testing.T) {
	for code, want := range map[int]bool{1: false, 2: false, 134: false, 137: true, 139: true, 143: true, -1: true} {
		if killed(api.RowResult{ExitCode: code}) != want {
			t.Errorf("exit %d: killed is %v", code, !want)
		}
	}
	w := &worker{repo: "/w/repo"}
	files := []source{{name: "p/a.py"}, {name: "p/a.go"}, {name: "p/a.js"}}
	for out, want := range map[string]bool{
		"Traceback (most recent call last):\n  File \"/w/repo/p/t.py\", line 3, in <module>\n    x[0]\nIndexError: no\n":                                    false,
		"Traceback (most recent call last):\n  File \"/w/repo/p/t.py\", line 3, in <module>\n  File \"/w/repo/p/a.py\", line 9, in one\nIndexError: no\n":   true,
		"Traceback (most recent call last):\n  File \"/w/repo/p/a.py\", line 9, in one\n  File \"/usr/lib/python3/json.py\", line 1, in f\nTypeError: no\n": true,
		"Traceback (most recent call last):\n  File \"<string>\", line 1, in <module>\nKeyError: 1\n":                                                       false,
		"panic: x\n\ngoroutine 1 [running]:\np.TestOne()\n\t/w/repo/p/a_test.go:9 +0x1\n":                                                                   false,
		"panic: x\n\ngoroutine 1 [running]:\np.One()\n\t/w/repo/p/a.go:9 +0x1\np.TestOne()\n\t/w/repo/p/a_test.go:9 +0x1\n":                                 true,
		"TypeError: no\n    at one (/w/repo/p/a.js:1:2)\n    at /w/repo/p/t.js:1:2\n":                                                                       true,
		"TypeError: no\n    at /w/repo/p/t.js:1:2\n":                                                                                                        false,
		"p/a.go:3:2: undefined: x\n":              true,
		"--- FAIL: TestOne\n    a_test.go:9: 1\n": false,
	} {
		if w.brokeOff(out, files) != want {
			t.Errorf("%q: %v", out, !want)
		}
	}
}

// Nothing of it stays: the next run has the commit that is judged, and its own time.
func TestWrongResultsLeaveNothing(t *testing.T) {
	w := changed(t, map[string]string{"a.sh": "echo 1\n"})
	check := ck("1", "bash a.sh", "stdout == 1")
	if p := w.plant(t.Context(), []api.Check{check}, nil, time.Minute, time.Minute); p.noticed["a.sh"] != "1" || p.ask != "" || len(p.notes) != 0 {
		t.Errorf("%+v", p)
	}
	if w.rowCap != 0 {
		t.Error("the next check has the time of these: ", w.rowCap)
	}
	if row, o, err := w.row(t.Context(), ck("1", "bash a.sh; git status --porcelain; git rev-parse HEAD"), nil); err != nil || o.why != "" || row.Output != "1\n"+w.spec.Subject+"\n" {
		t.Errorf("%q %+v %v", row.Output, o, err)
	}
}

// A run that hangs with a wrong value has not noticed it, and does not take the time of the others.
func TestAHangIsNotNoticed(t *testing.T) {
	w := changed(t, map[string]string{"a.sh": "echo 1\n"})
	w.rowCap = time.Second
	if _, o, err := w.row(t.Context(), ck("1", "sleep 30"), nil); err != nil || o.tells() || !strings.Contains(o.why, "timed out after 1s") {
		t.Errorf("%+v %v", o, err)
	}
}
