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
		unknown = "Whether a check notices wrong results of %s could not be found out."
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
		{"it only crashes with another value", "p/a.py", nil, m{"p/a.py": "def name():\n    return 'a.py'\n"}, []string{"cd p && python3 -c 'import a; open(a.name())'"}, lands, strings.ReplaceAll(unknown, "%s", "p/a.py")},
		{"one of two functions is tested", "p/a.py p/test_a.py", nil, m{"p/a.py": one + "\n\ndef two():\n    return 2\n", "p/test_a.py": tested}, []string{python}, lands, "No check notices when this part of p/a.py alone gives wrong results: two."},
		{"both of two functions are tested, and an old one is not", "p/a.py p/test_a.py", m{"p/a.py": "def old():\n    return 0\n"}, m{"p/a.py": "def old():\n    return 0\n\n\n" + one + "\n\ndef two():\n    return 2\n", "p/test_a.py": tested + "        self.assertEqual(a.two(), 2)\n"}, []string{python}, lands, ""},
		{"a named old check gets another answer and says ok", "p/a.py p/check.sh", m{"p/a.py": "def one():\n    return 0\n", "p/check.sh": "cd p && python3 -c 'import a; assert a.one() == 1' && echo ok\n"}, m{"p/a.py": "def one():\n    return 2\n", "p/check.sh": "cd p && python3 -c 'import a; assert a.one() == 2' && echo ok\n"}, []string{"bash p/check.sh | grep ok"}, asks, "passes only because the change also edits or adds p/check.sh"},
		{"one of two files is tested", "p/a.py p/b.py p/test_a.py", nil, m{"p/a.py": one, "p/b.py": one, "p/test_a.py": tested}, []string{"true", python}, asks, "The checks (1, 2) pass as well when p/b.py gives wrong results, so they do not show that it works."},
		{"only a test, and it notices", "p/test_a.py", m{"p/a.py": one}, m{"p/test_a.py": tested}, []string{python}, lands, ""},
		{"only a test, and it notices nothing", "p/test_a.py", m{"p/a.py": one}, m{"p/test_a.py": weak}, []string{python}, asks, "The change adds or edits only tests (p/test_a.py), and the checks (1) pass as well when p/a.py gives wrong results."},
		{"only a test of two files, and one only crashes", "p/test_a.py", m{"p/a.py": one, "p/b.py": "def name():\n    return 'b.py'\n"}, m{"p/test_a.py": strings.Replace(weak, "import a\n", "import a\nimport b\nopen(b.name())\n", 1)}, []string{python}, lands, strings.ReplaceAll(unknown, "%s", "p/b.py")},
		{"what is planted cannot be built", "p/a.go p/a_test.go", nil, m{"p/a.go": "package p\n\nfunc One(int string) (string, error) { return int, nil }\n\nfunc Two(string int) string { return \"x\"[:string] }\n", "p/a_test.go": "package p\n\nimport \"testing\"\n\nfunc TestTwo(t *testing.T) {\n\tif Two(1) != \"x\" {\n\t\tt.Fatal()\n\t}\n}\n"}, []string{"go test ./p"}, lands, strings.ReplaceAll(unknown, "%s", "p/a.go")},
		{"only types", "p/a.go p/a_test.go", nil, m{"p/a.go": "package p\n\ntype T struct{ X int }\n", "p/a_test.go": "package p\n\nimport \"testing\"\n\nfunc TestT(t *testing.T) {\n\tif (T{2}).X != 2 {\n\t\tt.Fatal()\n\t}\n}\n"}, []string{"go test ./p"}, lands, strings.ReplaceAll(unknown, "%s", "p/a.go")},
		{"only a node test that notices nothing", "p/a.test.js", m{"p/a.js": "exports.one = () => 1;\n"}, m{"p/a.test.js": "require('node:test')('one', () => { require('./a').one(); });\n"}, []string{"node --test p/a.test.js"}, asks, "gives wrong results."},
		{"only a Go test that notices nothing", "p/a_test.go", m{"p/a.go": "package p\n\nfunc One() int { return 1 }\n"}, m{"p/a_test.go": "package p\n\nimport \"testing\"\n\nfunc TestOne(t *testing.T) { One() }\n"}, []string{"go test ./p"}, asks, "p/a.go gives wrong results."},
		{"a language that nobody knows, and a word is looked for", "p/a.kt", nil, m{"p/a.kt": "fun one() = 1\n"}, []string{"grep -q one p/a.kt"}, lands, strings.ReplaceAll(unknown, "%s", "p/a.kt")},
		{"a language that nobody knows, and nobody reads it", "p/a.kt", nil, m{"p/a.kt": "fun one() = 1\n"}, []string{"test -s p/a.kt"}, asks, "when p/a.kt gives wrong results"},
		{"a file that no check names, beside work that is tested", "p/a.py p/b.py", m{"p/a.py": "def one():\n    return 0\n", "p/run.py": "import a\nassert a.one() == 1\n"}, m{"p/a.py": one, "p/b.py": one}, []string{"python3 p/run.py"}, asks, "when p/b.py gives wrong results"},
		{"a new table is read", "p/a.sql", nil, m{"p/a.sql": "CREATE TABLE t (n INTEGER);\n"}, []string{`python3 -c "import sqlite3; c = sqlite3.connect(':memory:'); c.executescript(open('p/a.sql').read()); c.execute('select n from t')"`}, lands, ""},
		{"only the text is looked at", "p/a.go", nil, m{"p/a.go": "package p\n\nfunc One() int { return 1 }\n"}, []string{"test \"$(wc -l < p/a.go)\" = 3", "go vet ./p"}, asks, "The checks (1, 2) pass as well when p/a.go gives wrong results"},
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

// With no time left nothing is asked and nothing is claimed, a stop ends it at once, and too many files are named and not tried.
func TestWrongResultsWithoutTime(t *testing.T) {
	w := changed(t, map[string]string{"a.sh": "echo 1\n"})
	check := []api.Check{ck("1", "bash a.sh; sleep 30")}
	start := time.Now()
	if p := w.plant(t.Context(), check, nil, 500*time.Millisecond); p.ask != "" || len(p.noticed) != 0 || len(p.notes) != 1 || p.notes[0] != "There was no time to see whether a check notices wrong results of a.sh." {
		t.Errorf("no time: %+v", p)
	}
	ctx, stop := context.WithCancel(t.Context())
	time.AfterFunc(300*time.Millisecond, stop)
	if p := w.plant(ctx, check, nil, time.Minute); p.ask != "" || len(p.noticed) != 0 {
		t.Errorf("stopped: %+v", p)
	}
	if d := time.Since(start); d > 20*time.Second {
		t.Error("it went on for ", d)
	}
	files := map[string]string{}
	for i := range plantFiles + 1 {
		files[string(rune('a'+i))+".kt"] = "x"
	}
	w = changed(t, files)
	if p := w.plant(t.Context(), []api.Check{ck("1", "false")}, nil, time.Minute); len(p.notes) != 2 || !strings.Contains(p.notes[1], "of u.kt.") || !strings.Contains(p.notes[0], "a.kt, b.kt, c.kt, d.kt, 16 more") {
		t.Errorf("many files: %+v", p)
	}
}

// Nothing of it stays: the next run has the commit that is judged, and its own time.
func TestWrongResultsLeaveNothing(t *testing.T) {
	w := changed(t, map[string]string{"a.sh": "echo 1\n"})
	check := ck("1", "bash a.sh", "stdout == 1")
	if p := w.plant(t.Context(), []api.Check{check}, nil, time.Minute); p.noticed["a.sh"] != "1" || p.ask != "" || len(p.notes) != 0 {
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
