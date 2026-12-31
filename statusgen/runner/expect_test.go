package runner

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
)

func TestMatchers(t *testing.T) {
	tree := t.TempDir()
	for name, body := range map[string]string{"a": "same\n", "b": "same\n", "c": "other\n"} {
		if err := os.WriteFile(filepath.Join(tree, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("/etc/passwd", filepath.Join(tree, "out")); err != nil {
		t.Fatal(err)
	}
	const sameSum = "sha256:05c3d3b87fc8b6bdd3b2b9e0ffbd2f1c0ea8b1a4f1cd0bcb7dbd6c5a3f2b6d1b"
	x := func(kind, op, path, value string) fact.Expect {
		return fact.Expect{Kind: kind, Op: op, Path: path, Value: value}
	}
	const p, f, u = fact.Pass, fact.Fail, fact.Unknown
	for _, c := range []struct {
		exit        int
		out, errOut string
		x           fact.Expect
		want        fact.Result
	}{
		{0, "", "", x("exit", "", "", "0"), p},
		{1, "", "", x("exit", "==", "", "0"), f},
		{2, "", "", x("exit", ">=", "", "1"), p},
		{0, "", "", x("exit", ">=", "", "1"), f},
		{2, "", "", x("exit", "<=", "", "1"), f},

		{0, " a b \n", "", x("stdout", "==", "", "a b"), p},
		{0, "a b\nc\n", "", x("stdout", "==", "", "a b"), f},
		{0, "", "", x("stdout", "==", "", ""), p},
		{0, "x", "", x("stdout", "==", "", ""), f},
		{0, "abc", "", x("stdout", "contains", "", "b"), p},
		{0, "", "abc", x("stdout", "contains", "", "b"), f},
		{0, "", "abc", x("stderr", "contains", "", "b"), p},
		{0, "", "abc", x("output", "contains", "", "b"), p},
		{0, "abc", "", x("stdout", "excludes", "", "b"), f},
		{0, "abc", "", x("stdout", "excludes", "", "d"), p},
		{0, "a1\nb2\n", "", x("stdout", "regex", "", `(?m)^b\d$`), p},
		{0, "a1\n", "", x("stdout", "regex", "", `(?m)^b\d$`), f},
		{0, "x\nfile.go:12\n\n", "", x("stdout", ">=", "", "12"), p},
		{0, "12\n3\n", "", x("stdout", ">=", "", "12"), f},
		{0, "3\n", "", x("stdout", "<=", "", "3"), p},
		{0, "no number\n", "", x("stdout", ">=", "", "1"), u},
		{0, "99999999999999999999999\n", "", x("stdout", ">=", "", "1"), u},
		{1, "abc", "", x("stdout", "contains", "", "b"), f}, // exit 0 is implied

		{0, "a\n\nb\n", "", x("lines", "==", "", "2"), p},
		{0, "a\n\nb\n", "", x("lines", ">=", "", "3"), f},
		{0, "a\nrc=0\n", "", x("lines", "contains", "", "rc=0"), p},
		{0, "xrc=0\n", "", x("lines", "contains", "", "rc=0"), f},
		{0, "xrc=0\n", "", x("lines", "excludes", "", "rc=0"), p},
		{0, "", "a\n", x("lines", "==", "stderr", "1"), p},
		{0, "a", "", x("lines", "==", "nowhere", "1"), u},

		{0, `{"a":{"b":[1,{"c":"v"}]}}`, "", x("jsonpath", "==", "$.a.b[1].c", "v"), p},
		{0, `{"a":{"b":[1,2]}}`, "", x("jsonpath", ">=", "a.b[1]", "2"), p},
		{0, `{"a":[1,2]}`, "", x("jsonpath", "==", "a", "[1,2]"), p},
		{0, `{"a":1}`, "", x("jsonpath", "==", "a", "2"), f},
		{0, `{"a":1}`, "", x("jsonpath", "==", "b", "2"), u},
		{0, `not json`, "", x("jsonpath", "==", "a", "2"), u},
		{0, `{"a":1} trailing`, "", x("jsonpath", "==", "a", "1"), u},

		{0, "", "", x("digest", "==", "", "sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"), p},
		{0, "x", "", x("digest", "==", "", "sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"), f},
		{0, "", "", x("digest", "==", "a", sameSum), f},
		{0, "", "", x("digest", "==", "missing", sameSum), u},
		{0, "", "", x("digest", "==", "out", sameSum), u}, // a link out of the tree
		{0, "", "", x("compare", "==", "a", "b"), p},
		{0, "", "", x("compare", "==", "a", "c"), f},
		{0, "", "", x("compare", "==", "a", "../a"), u},
	} {
		e := evidence{Outcome: Outcome{Exit: c.exit, Stdout: []byte(c.out), Stderr: []byte(c.errOut)}, tree: tree}
		if err := Validate(one("1", "ci", "true", c.x)); err != nil {
			t.Errorf("%+v: %v", c.x, err)
		}
		if got, why := judge([]fact.Expect{c.x}, e); got != c.want {
			t.Errorf("%+v on exit %d %q %q: got %v (%s), want %v", c.x, c.exit, c.out, c.errOut, got, why, c.want)
		}
	}
}

func TestSeveralMatchers(t *testing.T) {
	x := func(kind, op, value string) fact.Expect { return fact.Expect{Kind: kind, Op: op, Value: value} }
	held := x("exit", "unknown", "4")
	for _, c := range []struct {
		exit int
		out  string
		xs   []fact.Expect
		want fact.Result
	}{
		{0, "a", []fact.Expect{x("exit", "", "0"), x("stdout", "contains", "a"), x("stdout", "contains", "b")}, fact.Fail},
		{0, "a", []fact.Expect{x("stdout", ">=", "1"), x("stdout", "contains", "b")}, fact.Fail}, // a known failure outranks an unreadable part
		{0, "a", []fact.Expect{x("stdout", "contains", "a"), x("stdout", ">=", "1")}, fact.Unknown},
		{4, "", []fact.Expect{x("exit", "", "0"), held}, fact.Unknown},
		{3, "", []fact.Expect{x("exit", "", "0"), held}, fact.Fail},
		{0, "", []fact.Expect{x("exit", "", "0"), held}, fact.Pass},
		{4, "", []fact.Expect{x("exit", "", "4"), held}, fact.Unknown},
	} {
		if got, why := judge(c.xs, evidence{Outcome: Outcome{Exit: c.exit, Stdout: []byte(c.out)}}); got != c.want {
			t.Errorf("%+v on exit %d %q: got %v (%s), want %v", c.xs, c.exit, c.out, got, why, c.want)
		}
	}
}

func TestValidateRefuses(t *testing.T) {
	for _, x := range []fact.Expect{
		{Kind: "vibes", Value: "good"},
		{Kind: "exit", Op: "contains", Value: "0"},
		{Kind: "exit", Value: "zero"},
		{Kind: "exit", Op: "unknown", Value: "4"}, // alone it never says what passes
		{Kind: "exit", Value: "99999999999999999999"},
		{Kind: "stdout", Op: ">=", Value: "many"},
		{Kind: "stdout", Op: "contains"}, // everything contains nothing
		{Kind: "stdout", Op: "regex", Value: "("},
		{Kind: "lines", Value: "text"},
		{Kind: "digest", Op: ">=", Value: "1"},
	} {
		if Validate(one("1", "ci", "true", x)) == nil {
			t.Errorf("%+v was accepted", x)
		}
	}
	c := one("1", "ci", "  ")
	if Validate(c) == nil {
		t.Error("an empty command was accepted")
	}
	c = one("1", "ci", "true")
	c.Needs = []string{"luck"}
	if Validate(c) == nil {
		t.Error("a need nobody can grant was accepted")
	}
	for limit, ok := range map[string]bool{"": true, "5m": true, "45m": true, "46m": false, "0s": false, "-5m": false, "35": false, "soon": false} {
		c := one("1", "ci", "true")
		c.Timeout = limit
		if err := Validate(c); (err == nil) != ok {
			t.Errorf("timeout %q: %v", limit, err)
		}
	}
	c = one("1", "ci", "dir")
	c.Tags = []string{"shell:zsh"}
	if Validate(c) == nil {
		t.Error("a check for another shell was accepted")
	}
}

func TestVacuousGoTest(t *testing.T) {
	for out, want := range map[string]bool{
		"ok  \tm/a\t0.003s [no tests to run]\n":                                                           true,
		"testing: warning: no tests to run\nPASS\nok  \tm/a\t0.003s [no tests to run]\n":                  true,
		"?   \tm/a\t[no test files]\n":                                                                    true,
		"ok  \tm/a\t0.003s [no tests to run]\nok  \tm/b\t1.2s\n":                                          false,
		"?   \tm/a\t[no test files]\nok  \tm/b\t(cached)\n":                                               false,
		"ok  \tm/a\t0.003s\tcoverage: 80.0% of statements\nok  \tm/b\t0.1s [no tests to run]\n":           false,
		"ok  \tm/a\t0.003s\tcoverage: 0.0% of statements [no tests to run]\n":                             true,
		"=== RUN   TestX\n--- PASS: TestX (0.00s)\nPASS\nok  \tm/a\t0.003s\n?   \tm/b\t[no test files]\n": false,
		"built\n": false,
	} {
		if got := RanNoTests("go test -run 'TestX|TestY' ./...", Outcome{Stdout: []byte(out)}); got != want {
			t.Errorf("%q: got %v", out, got)
		}
	}
}

func TestVacuousGoTestBesideARealOne(t *testing.T) {
	const (
		none = "testing: warning: no tests to run\nPASS\nok  \tm/b\t0.003s [no tests to run]\n"
		a    = "=== RUN   TestA\n--- PASS: TestA (0.00s)\nPASS\nok  \tm/a\t0.003s\n"
		b    = "--- PASS: TestB (0.00s)\n    --- PASS: TestB/one (0.00s)\nPASS\nok  \tm/a\t0.003s\n"
	)
	for _, c := range []struct {
		run, out string
		want     bool
	}{
		{`go test -v -run '^TestA$' ./a && go test -v -run '^TestB$' ./b`, a + none, true},
		{`go test -v -run '^TestA$' ./a && go test -v -run '^TestB$' ./b`, a + b, false},
		{`go test -v -run=TestA ./... && go -C x test -v -run "TestB/one" ./...`, a + none + b + none, false},
		{`go test -v -run TestA ./... ./b`, a + none, false},
		{`go test -run TestA ./a && go test -run TestB ./b`, "ok  \tm/a\t0.1s\nok  \tm/b\t0.1s [no tests to run]\n", true},
		{`go test -run '^$' ./... && go test -v -run TestA ./a`, none + a, false},
		{`for t in TestA TestB; do go test -v -run "^$t$" ./a; done`, a + none, true},
		{`for t in TestA TestB; do go test -v -run $t ./a; done`, a + none, true},
		{`for t in TestA TestB; do go test -v -run $t ./a; done`, a + b, false},
		{`go test -run '(' ./a; go test ./b`, a + none, true},
	} {
		if got := RanNoTests(c.run, Outcome{Stdout: []byte(c.out)}); got != c.want {
			t.Errorf("%s: got %v", c.run, got)
		}
	}
}

// What is gone stands in the reason and changes no result.
func TestGoneIsSaid(t *testing.T) {
	const none = "testing: warning: no tests to run\nPASS\nok  \tm/a\t0.003s [no tests to run]\n"
	named := one("1", "ci", "go test -v -run '^TestA$' ./a")
	named.Expect = []fact.Expect{{Kind: "stdout", Op: "contains", Value: "--- PASS: TestA"}}
	couldNotLook := one("1", "ci", "grep -q x docs/gone.md")
	couldNotLook.Expect = []fact.Expect{{Kind: "exit", Op: "==", Value: "0"}, {Kind: "exit", Op: "unknown", Value: "2"}}
	for name, c := range map[string]struct {
		check  fact.Check
		exit   int
		said   string
		result fact.Result
		want   string // the end of the reason
	}{
		"a test":               {named, 0, none, fact.Fail, "; a go test found no tests to run"},
		"a test that fails":    {named, 1, "--- FAIL: TestA (0.00s)\nFAIL\n", fact.Fail, `exit: want == "0", got "1"`},
		"a file":               {one("1", "ci", "grep -q x docs/gone.md"), 2, "grep: docs/gone.md:   No such file or directory\n", fact.Fail, "; it names what is not there: grep: docs/gone.md: No such file or directory"},
		"a file, not looked":   {couldNotLook, 2, "grep: docs/gone.md: No such file or directory\n", fact.Unknown, "; it names what is not there: grep: docs/gone.md: No such file or directory"},
		"a package":            {one("1", "ci", "go test ./gone"), 1, "stat /src/gone: directory not found\n", fact.Fail, "; it names what is not there: stat /src/gone: directory not found"},
		"a line that is long":  {one("1", "ci", "cat x"), 1, "cat: " + strings.Repeat("x", 300) + ": No such file or directory\n", fact.Fail, "; it names what is not there, as its output says"},
		"only that it is said": {one("1", "ci", "sh x"), 0, "cat: y: No such file or directory\n", fact.Pass, ""},
		"a granted value":      {one("1", "ci", "cat x"), 1, "cat: a\tb  c: No such file or directory\n", fact.Fail, "; it names what is not there: cat: [redacted]: No such file or directory"},
	} {
		got := decide(c.check, evidence{Outcome: Outcome{Exit: c.exit, Stdout: []byte(c.said)}, hide: []string{"a\tb  c"}}, false, nil, false)
		if got.result != c.result || !strings.HasSuffix(got.why, c.want) || c.want == "" && got.why != "" {
			t.Errorf("%s: %v %q", name, got.result, got.why)
		}
		if b := got.blocker; b != nil && strings.Contains(b.Ref, "gone.md") {
			t.Errorf("%s: the record gets a line of the output: %q", name, b.Ref)
		}
	}
}

func TestModuleGapIsNotAFailure(t *testing.T) {
	c := one("1", "ci", "go test ./...")
	e := evidence{Outcome: Outcome{Exit: 1, Stderr: []byte("m.go:3:8: module lookup disabled by GOPROXY=off")}}
	if got := decide(c, e, true, []string{"tools/x: 403"}, false); got.result != fact.Unknown {
		t.Errorf("with a gap: %v", got.result)
	}
	if got := decide(c, e, true, nil, false); got.result != fact.Fail {
		t.Errorf("without a gap the missing requirement is the work's own: %v", got.result)
	}
}

func TestWhatASandboxLacksIsNotAFailure(t *testing.T) {
	c := one("1", "ci", "./ask.sh")
	for said, inside := range map[string]fact.Result{
		"curl: (6) Could not resolve host: a.test":                         fact.Unknown,
		"cat: /opt/tools/list: No such file or directory":                  fact.Unknown,
		"FileNotFoundError: [Errno 2] No such file or directory: '/opt/x'": fact.Unknown,
		"cat: docs/opt/list: No such file or directory":                    fact.Fail,
		"dial tcp 127.0.0.1:80: connect: connection refused":               fact.Fail,
	} {
		e := evidence{Outcome: Outcome{Exit: 6, Stderr: []byte(said)}}
		if got := decide(c, e, true, nil, false); got.result != inside {
			t.Errorf("%s: %v in a sandbox", said, got.result)
		}
		if got := decide(c, e, false, nil, false); got.result != fact.Fail {
			t.Errorf("%s: %v on the machine itself", said, got.result)
		}
	}
}

// Neither this test nor the next prints got.why: it can hold the words of a refusal, and the rule
// would then read its own red test as "could not check".
func TestWhatNoTestGetsHereIsNotAFailure(t *testing.T) {
	const (
		end   = "FAIL\nFAIL\texample.org/m/a\t0.12s\nFAIL\n"
		crash = "FAIL\texample.org/m/a\t0.12s\nFAIL\n" // the tests themselves did not say FAIL
		bwrap = "--- FAIL: TestA (0.01s)\n    a_test.go:9: bwrap: setting up uid map: Read-only file system\n"
		netns = "--- FAIL: TestN (0.01s)\n    n_test.go:9: no sandbox on this machine, and ASSAY_TEST_SANDBOX=required: could not start the sandbox: fork/exec /proc/self/exe: read-only file system\n"
		chown = "--- FAIL: TestB (0.01s)\n    b_test.go:9: chown /tmp/x/foreign.sock: invalid argument\n"
		root  = "--- FAIL: TestC (0.02s)\n    --- FAIL: TestC/one (0.01s)\n        c_test.go:9: exit status 5\n            git: untrusted installation directory /. Nothing was claimed.\n"
		real  = "--- FAIL: TestD (0.00s)\n    d_test.go:9: got 1, want 2\n"
		// what go test says of one refused test: with -v, and what comes behind the FAIL of the tests
		verbose = "=== RUN   TestA\n    a_test.go:9: bwrap: setting up uid map: Read-only file system\n--- FAIL: TestA (0.00s)\n"
		leak    = "leak check: 3 temporary folders were left behind\n"
		fatal   = "2026/12/28 00:55:21 teardown failed\n"
	)
	between := func(printed string) string { // one refused test prints it, and then has an error of its own
		return strings.Replace(verbose, "\n---", "\n"+printed+"    a_test.go:11: got 1, want 2\n---", 1) + end
	}
	behind := func(printed string) string { // one refused test prints it, and then fails without a message
		return strings.Replace(verbose, "\n---", "\n"+printed+"---", 1) + end
	}
	for name, x := range map[string]struct {
		out  string
		want fact.Result
	}{
		"a sandbox of its own":        {bwrap + end, fact.Unknown},
		"a sandbox of statusgen":      {netns + end, fact.Unknown},
		"another user":                {chown + end, fact.Unknown},
		"root's folder":               {root + end, fact.Unknown},
		"all, among others that pass": {"ok  \texample.org/m/b\t0.1s\n" + bwrap + chown + root + end[:len(end)-5] + "?   \texample.org/m/c\t[no test files]\nFAIL\n", fact.Unknown},
		"two packages":                {bwrap + end + chown + end, fact.Unknown},
		"with -v": {"=== RUN   TestD\n    d_test.go:3: fine\n--- PASS: TestD (0.00s)\n=== RUN   TestA\n" +
			"    a_test.go:9: bwrap: setting up uid map: Read-only file system\n--- FAIL: TestA (0.01s)\n" + end, fact.Unknown},

		"a package with -v behind it": {bwrap + end[:len(end)-5] + "=== RUN   TestE\n    e_test.go:3: fine\n--- PASS: TestE (0.00s)\nPASS\nok  \texample.org/m/b\t0.1s\nFAIL\n", fact.Unknown},
		"each message has the words":  {bwrap + "    a_test.go:12: bwrap: setting up uid map: Read-only file system\n" + end, fact.Unknown},
		"words below the message":     {"--- FAIL: TestA (0.01s)\n    a_test.go:9: exit status 1\n        \n        git: chown /tmp/x: invalid argument\n" + end, fact.Unknown},

		"with -cover, which no check has": {bwrap + "FAIL\ncoverage: 0.0% of statements\n" + crash, fact.Fail},
		"in the folder of a package":      {bwrap + "FAIL\nexit status 1\nFAIL\texample.org/m/a\t0.12s\n", fact.Unknown},
		"two folders":                     {"PASS\nok  \texample.org/m/b\t0.1s\n" + bwrap + "FAIL\nexit status 1\nFAIL\texample.org/m/a\t0.12s\n", fact.Unknown},
		"one of them has no tests":        {"\ntesting: warning: no tests to run\nPASS\nok  \texample.org/m/b\t0.1s [no tests to run]\n" + verbose + end, fact.Unknown},
		"lines without -v":                {"an open line\n" + bwrap + "an open line\n" + end, fact.Unknown},
		"tests beside each other": {"=== RUN   TestC\n=== PAUSE TestC\n=== RUN   TestE\n=== PAUSE TestE\n=== CONT  TestC\n=== RUN   TestC/a\n=== PAUSE TestC/a\n" +
			"=== RUN   TestC/b\n=== PAUSE TestC/b\n=== CONT  TestC/a\n=== CONT  TestE\n--- PASS: TestE (0.00s)\n=== CONT  TestC/b\n=== NAME  TestC/a\n" +
			"    c_test.go:3: bwrap: setting up uid map: Read-only file system\n--- FAIL: TestC (0.00s)\n    --- PASS: TestC/b (0.00s)\n    --- FAIL: TestC/a (0.00s)\n" + end, fact.Unknown},

		// with -v a test prints between its own messages, so no printed line is accepted
		"-v, a line before the test":                   {"3 files are read\n" + verbose + end, fact.Unknown},
		"-v, a line in another test":                   {"=== RUN   TestE\na line\n--- PASS: TestE (0.00s)\n" + verbose + end, fact.Fail},
		"-v, a line between two messages":              {between("some output\n"), fact.Fail},
		"-v, a line of log":                            {between("2026/12/28 04:06:07 some output\n"), fact.Fail},
		"-v, an empty line":                            {between("\n"), fact.Fail},
		"-v, a line set in a little":                   {between("  some output\n"), fact.Fail},
		"-v, a line set in like a message":             {between("    some output\n"), fact.Fail},
		"-v, a line set in more":                       {behind("      got 1, want 2\n"), fact.Fail},
		"-v, one blank less than a further line":       {behind("       got 1, want 2\n"), fact.Fail},
		"-v, a line before all messages":               {"=== RUN   TestA\n        got 1, want 2\n" + verbose[len("=== RUN   TestA\n"):] + end, fact.Fail},
		"-v, an error behind a print set in":           {behind("        some output    a_test.go:11: got 1, want 2\n"), fact.Fail},
		"-v, an attribute":                             {between("=== ATTR  TestA key value\n"), fact.Fail},
		"-v, the end of a package":                     {between("ok  \texample.org/m/x\t0.1s\n"), fact.Fail},
		"-v, the same before all messages":             {"=== RUN   TestA\nok  \texample.org/m/x\t0.1s\n" + verbose[len("=== RUN   TestA\n"):] + end, fact.Fail},
		"-v, FAIL, and then it ends all":               {verbose + "=== RUN   TestE\n" + end, fact.Fail},
		"-v, a word of the end":                        {between("PASS\n"), fact.Fail},
		"-v, the other one, in another test":           {"=== RUN   TestE\nFAIL\n--- PASS: TestE (0.00s)\n" + verbose + end, fact.Fail},
		"-v, blanks before the error":                  {behind("        a_test.go:11: got 1, want 2\n"), fact.Fail},
		"-v, a race":                                   {strings.Replace(verbose, "\n---", "\n==================\nWARNING: DATA RACE\n==================\n    testing.go:1712: race detected during execution of test\n---", 1) + end, fact.Fail},
		"-v, behind a print before all":                {"some output" + verbose + end, fact.Fail},
		"-v, the same, and a part of the test":         {"some output=== RUN   TestC\n    got 1, want 2\n=== RUN   TestC/a\n    c_test.go:9: chown /x: invalid argument\n--- FAIL: TestC (0.00s)\n    --- FAIL: TestC/a (0.00s)\n" + end, fact.Fail},
		"-v, behind a print before a test that passes": {"some output=== RUN   TestE\n--- PASS: TestE (0.00s)\n" + verbose + end, fact.Fail},
		"-v, a test beside it has the error":           {"=== RUN   TestD\n=== PAUSE TestD\n" + verbose + "=== CONT  TestD\n    d_test.go:9: chown /x: invalid argument\nsome output\n    d_test.go:9: got 1, want 2\n--- FAIL: TestD (0.00s)\n" + end, fact.Fail},
		"-v, an error by t.Output":                     {behind("    got 1, want 2\n"), fact.Fail},
		"-v, an error in a file of yacc":               {behind("    expr.y:9: got 1, want 2\n"), fact.Fail},
		"an error by t.Output":                         {bwrap + "    got 1, want 2\n" + end, fact.Fail},
		"an error in a file of yacc":                   {bwrap + "    expr.y:9: got 1, want 2\n" + end, fact.Fail},
		"an error by t.Output behind blanks":           {"  --- FAIL: TestC (0.00s)\n    got 1, want 2\n    --- FAIL: TestC/a (0.00s)\n        c_test.go:9: chown /x: invalid argument\n" + end, fact.Fail},
		"-race, a race outside of the tests":           {"==================\nWARNING: DATA RACE\nRead at 0x00c000012345 by goroutine 7:\n==================\n" + bwrap + end, fact.Fail},
		"-count, the first run says nothing":           {"--- FAIL: TestA (0.00s)\n" + bwrap + end, fact.Fail},
		"-count, the second run says nothing":          {bwrap + "--- FAIL: TestA (0.00s)\n" + end, fact.Fail},
		"-count, a part and then the whole":            {root + "--- FAIL: TestC (0.00s)\n" + end, fact.Fail},
		"-count, the first run passes":                 {"=== RUN   TestA\n--- PASS: TestA (0.00s)\n" + verbose + end, fact.Fail},
		"-count, the first passes and logs it":         {strings.Replace(verbose, "--- FAIL", "--- PASS", 1) + "=== RUN   TestA\n--- FAIL: TestA (0.00s)\n" + end, fact.Fail},
		"a package says FAIL without a test":           {bwrap + end[:len(end)-5] + "FAIL\nFAIL\texample.org/m/b\t0.1s\nFAIL\n", fact.Fail},
		"the same, before the refused package":         {"FAIL\nFAIL\texample.org/m/b\t0.1s\n" + bwrap + end, fact.Fail},
		"it says PASS, and then it fails":              {bwrap + "PASS\n" + crash, fact.Fail},
		"a line with a tab before the FAIL":            {bwrap + "one\ttwo\n" + end, fact.Unknown},
		"lines without -v, behind one with it":         {"=== RUN   TestE\n--- PASS: TestE (0.00s)\nPASS\nok  \texample.org/m/b\t0.1s\nan open line\n" + bwrap + end, fact.Fail},
		"one fails and prints the end of another":      {"--- FAIL: TestD (0.00s)\nok  \texample.org/m/x\t0.1s\n" + bwrap + end, fact.Fail},
		"a test says FAIL before an exit":              {"FAIL\n" + bwrap + crash, fact.Fail},
		"the same, and it is the refused one":          {bwrap + "FAIL\n--- FAIL: TestB (0.00s)\n    b_test.go:9: chown /x: invalid argument\n" + crash, fact.Fail},
		"-v, a test says FAIL before an exit":          {verbose + "=== RUN   TestE\nFAIL\n=== RUN   TestF\n" + crash, fact.Fail},

		// a line that go test writes too, but not there; and one that it could have written there hides no message
		"-v, a result of no test":                         {behind("--- PASS: TestQ (0.00s)\n"), fact.Fail},
		"-v, the same between two messages":               {between("--- PASS: TestQ (0.00s)\n"), fact.Fail},
		"-v, no test was left out":                        {between("--- SKIP: TestQ (0.00s)\n"), fact.Fail},
		"-v, an error, its own end and its own start":     {"=== RUN   TestA\n    a_test.go:7: got 1, want 2\n--- PASS: TestA (0.00s)\n" + verbose + end, fact.Fail},
		"-v, the same with the end of a package":          {"=== RUN   TestA\n    a_test.go:7: got 1, want 2\n--- PASS: TestA (0.00s)\nPASS\nok  \texample.org/m\t0.1s\n" + verbose + end, fact.Fail},
		"-v, an error behind the end of a package":        {"=== RUN   TestA\n--- PASS: TestA (0.00s)\nPASS\nok  \texample.org/m\t0.1s\n    a_test.go:7: got 1, want 2\n" + verbose + end, fact.Fail},
		"-v, the same without a file":                     {"=== RUN   TestA\n--- PASS: TestA (0.00s)\nPASS\nok  \texample.org/m\t0.1s\n    got 1, want 2\n" + verbose + end, fact.Fail},
		"-v, the end of a package too early":              {"=== RUN   TestE\n--- PASS: TestE (0.00s)\nok  \texample.org/m\t0.1s\n" + verbose + end, fact.Fail},
		"-v, a package that passes before it":             {"=== RUN   TestE\n    e_test.go:3: fine\n--- PASS: TestE (0.00s)\nPASS\nok  \texample.org/m\t0.1s\n?   \texample.org/m/x\t[no test files]\n" + verbose + end, fact.Unknown},
		"a message of no test":                            {"    a_test.go:7: got 1, want 2\n" + bwrap + end, fact.Fail},
		"two printed results of one name":                 {"--- PASS: TestE (0.00s)\n--- PASS: TestE (0.00s)\n" + bwrap + end, fact.Unknown},
		"one fails and prints the good end of a package":  {"--- FAIL: TestD (0.00s)\nPASS\nok  \texample.org/m/x\t0.1s\n" + bwrap + end, fact.Fail},
		"the words behind a printed result, then no word": {"--- PASS: TestD (0.00s)\n    d_test.go:9: chown /x: invalid argument\n--- FAIL: TestD (0.00s)\n" + end, fact.Fail},
		"-v, its own result":                              {behind("--- PASS: TestA (0.00s)\n"), fact.Fail},
		"-v, the result of one that has one":              {"=== RUN   TestE\n--- PASS: TestE (0.00s)\n" + behind("--- PASS: TestE (0.00s)\n"), fact.Fail},
		"-v, the result of a part too early":              {behind("=== RUN   TestA/x\n    --- PASS: TestA/x (0.00s)\n"), fact.Fail},
		"-v, a part of no test":                           {behind("=== RUN   TestQ/x\n"), fact.Fail},
		"-v, a part of one that has a result":             {"=== RUN   TestE\n--- PASS: TestE (0.00s)\n" + behind("=== RUN   TestE/x\n    --- PASS: TestE/x (0.00s)\n"), fact.Fail},
		"-v, a test starts and does not end":              {behind("=== RUN   TestQ\n"), fact.Fail},
		"-v, it starts again":                             {behind("=== RUN   TestA\n"), fact.Fail},
		"it goes on with a test that never started":       {strings.Replace(verbose, "RUN  ", "NAME ", 1) + end, fact.Fail},
		"-v, a name as long as it may be":                 {strings.ReplaceAll(verbose, "TestA", "Test"+strings.Repeat("A", maxName-4)) + end, fact.Unknown},
		"-v, a longer one":                                {strings.ReplaceAll(verbose, "TestA", "Test"+strings.Repeat("A", maxName-3)) + end, fact.Fail},
		"-v, it goes on with no test":                     {behind("=== NAME  TestQ\n=== NAME  TestA\n"), fact.Fail},
		"-v, it goes on with one that is over":            {"=== RUN   TestE\n--- PASS: TestE (0.00s)\n" + behind("=== CONT  TestE\n=== NAME  TestA\n"), fact.Fail},
		"-v, a whole test and then an error":              {between("=== RUN   TestQ\n--- PASS: TestQ (0.00s)\n"), fact.Fail},
		"-v, the same, and the test is a part":            {between("=== RUN   TestA/x\n"), fact.Fail},
		"-v, a whole test, and it goes on":                {between("=== RUN   TestQ\n--- PASS: TestQ (0.00s)\n=== NAME  TestA\n"), fact.Fail},
		"-v, a message behind a result":                   {verbose + "    a_test.go:9: bwrap: setting up uid map: Read-only file system\n" + end, fact.Fail},
		"-v, an error behind such a line":                 {behind("=== NAME  TestA    a_test.go:11: got 1, want 2\n"), fact.Fail},
		"-v, an error behind a like message":              {behind("    a_test.go:9: bwrap: setting up uid map: Read-only file system    a_test.go:11: got 1, want 2\n"), fact.Fail},
		"-v, the words go on in another test":             {"=== RUN   TestC\n=== RUN   TestC/a\n    c_test.go:9: got 1, want 2\n=== NAME  TestC\n        chown /x: invalid argument\n--- FAIL: TestC (0.00s)\n    --- FAIL: TestC/a (0.00s)\n" + end, fact.Fail},
		"-v, a whole part of no test":                     {behind("=== RUN   TestQ/x\n    --- PASS: TestQ/x (0.00s)\n"), fact.Fail},
		"-v, a test beside it says more":                  {"=== RUN   TestE\n=== PAUSE TestE\n=== RUN   TestA\n=== PAUSE TestA\n=== CONT  TestA\n    a_test.go:9: chown /x: invalid argument\n=== CONT  TestE\n    e_test.go:3: fine\n--- PASS: TestE (0.00s)\n--- FAIL: TestA (0.00s)\n" + end, fact.Fail},
		"-v, a test before it is left out":                {"=== RUN   TestE\n    e_test.go:3: not on this machine\n--- SKIP: TestE (0.00s)\n" + verbose + end, fact.Unknown},
		"-v, a test behind it says more":                  {verbose + "=== RUN   TestE\n    e_test.go:3: fine\n--- PASS: TestE (0.00s)\n" + end, fact.Unknown},
		"-v, the same behind a package":                   {"=== RUN   TestF\n--- PASS: TestF (0.00s)\nPASS\nok  \texample.org/m/b\t0.1s\n=== RUN   TestE\n    e_test.go:3: fine\n--- PASS: TestE (0.00s)\n" + verbose + end, fact.Unknown},
		"the root folder, with its owner":                 {strings.Replace(root, "directory /. Nothing was claimed.", "directory: / is owned by uid 65534, not 0", 1) + end, fact.Unknown},
		"-v, a part is refused":                           {"=== RUN   TestC\n=== RUN   TestC/a\n    c_test.go:9: chown /x: invalid argument\n=== RUN   TestC/b\n--- FAIL: TestC (0.00s)\n    --- FAIL: TestC/a (0.00s)\n    --- PASS: TestC/b (0.00s)\n" + end, fact.Unknown},
		"an error and then the words, twice":              {strings.Replace(bwrap, "\n    ", "\n    a_test.go:7: got 1, want 2\n    ", 1) + "    a_test.go:9: bwrap: setting up uid map: Read-only file system\n" + end, fact.Fail},

		"the package itself says something": {bwrap + "FAIL\n" + leak + crash, fact.Fail},
		"the same with -v":                  {verbose + "FAIL\n" + leak + crash, fact.Fail},
		"the same with a word of go":        {verbose + "FAIL\ncoverage: 50.0% is below the 80% this package needs\n" + crash, fact.Fail},
		"the same in its folder":            {bwrap + "FAIL\n" + leak + "exit status 1\nFAIL\texample.org/m/a\t0.12s\n", fact.Fail},
		"the same, set in":                  {bwrap + "FAIL\n        " + leak + crash, fact.Fail},
		"log.Fatal behind the tests":        {bwrap + "FAIL\n" + fatal + crash, fact.Fail},
		"the same, and -v":                  {verbose + "FAIL\n" + fatal + crash, fact.Fail},
		"an exit of the package's own":      {bwrap + "FAIL\nexit status 3\nFAIL\texample.org/m/a\t0.12s\n", fact.Fail},
		"an exit behind all":                {bwrap + end + "exit status 1\n", fact.Fail},
		"tests that came to no package":     {bwrap + end + "PASS\n", fact.Fail},
		"the same with a FAIL":              {bwrap + "FAIL\nFAIL\n" + crash, fact.Fail},
		"a word like FAIL behind all":       {bwrap + end + "FAILED\n", fact.Fail},
		"a FAIL behind all":                 {bwrap + end + "FAIL\n", fact.Fail},
		"the words before any message":      {"=== RUN   TestA\n    bwrap: setting up uid map: Read-only file system\n--- FAIL: TestA (0.00s)\n" + end, fact.Fail},

		"something else failed behind it":       {bwrap + end + "3 files are not formatted\n", fact.Fail},
		"the same, and it says FAIL":            {bwrap + end + "3 files are not formatted\nFAIL\n", fact.Fail},
		"an error behind all":                   {bwrap + end + "make: *** No rule to make target 'x'.  Stop.\n", fact.Fail},
		"a passing test behind it":              {bwrap + end + "--- PASS: TestE (0.00s)\n", fact.Fail},
		"a passing package behind it":           {bwrap + end + "ok  \texample.org/m/b\t0.1s\n", fact.Fail},
		"an error before the words":             {strings.Replace(bwrap, "\n    ", "\n    a_test.go:7: got 1, want 2\n    ", 1) + end, fact.Fail},
		"an error after the words":              {bwrap + "    a_test.go:12: got 1, want 2\n" + end, fact.Fail},
		"an error after them in a part":         {root + "        c_test.go:12: got 1, want 2\n" + end, fact.Fail},
		"the words without a message":           {"--- FAIL: TestA (0.01s)\nbwrap: setting up uid map: Read-only file system\n" + end, fact.Fail},
		"the words beside an error":             {"=== RUN   TestA\nchown /tmp/x: invalid argument\n    a_test.go:9: got 1, want 2\n--- FAIL: TestA (0.01s)\n" + end, fact.Fail},
		"one that failed stands behind a print": {bwrap + "working ..." + real + end, fact.Fail},
		"the same before the refused one":       {"working ..." + real + bwrap + end, fact.Fail},
		"one that prints its reason and fails":  {bwrap + "got 1, want 2--- FAIL: TestD (0.00s)\n" + end, fact.Fail},
		"the same with -v, one that prints":     {verbose + "=== RUN   TestD\ngot 1, want 2--- FAIL: TestD (0.00s)\n" + end, fact.Fail},
		"an error stands behind a print":        {strings.Replace(verbose, "\n---", "\nworking ...    a_test.go:11: got 1, want 2\n---", 1) + end, fact.Fail},
		"a turn stands behind a print":          {strings.Replace(verbose, "\n---", "\nworking ...=== NAME  TestD\n    d_test.go:9: got 1, want 2\n---", 1) + end, fact.Fail},
		"one failed for another reason":         {bwrap + real + end, fact.Fail},
		"another word for a sandbox":            {"--- FAIL: TestN (0.01s)\n    n_test.go:9: could not start the sandbox: exit status 1\n" + end, fact.Fail},
		"another package did":                   {bwrap + end + real + end, fact.Fail},
		"another part of the same test did":     {root + "    --- FAIL: TestC/two (0.01s)\n        c_test.go:9: got 1, want 2\n" + end, fact.Fail},
		"the test itself did, beside a part":    {root + "    c_test.go:20: got 1, want 2\n" + end, fact.Fail},
		"one says nothing":                      {bwrap + "--- FAIL: TestD (0.00s)\n" + end, fact.Fail},
		"the words stand beside the tests":      {real + "bwrap: setting up uid map: Read-only file system\n" + end, fact.Fail},
		"the words are of a test that passed":   {"=== RUN   TestA\n    a_test.go:9: chown /x: invalid argument\n--- PASS: TestA (0.01s)\n=== RUN   TestD\n    d_test.go:9: got 1\n--- FAIL: TestD (0.00s)\n" + end, fact.Fail},
		"a package does not build":              {bwrap + end + "FAIL\texample.org/m/b [build failed]\n", fact.Fail},
		"a panic":                               {bwrap + "--- FAIL: TestD (0.00s)\npanic: no map [recovered, repanicked]\n\ngoroutine 1 [running]:\n" + crash, fact.Fail},
		"it never came to an end":               {bwrap, fact.Fail},
		"a crash":                               {bwrap + "fatal error: concurrent map writes\n" + crash, fact.Fail},
		"a crash that says nothing":             {bwrap + crash, fact.Fail},
		"a crash in the next go test":           {bwrap + end + bwrap + crash, fact.Fail},
		"a test printed the end of another":     {real + "ok  \texample.org/m/x\t0.1s\n" + bwrap + end, fact.Fail},
		"no go test at all":                     {"bwrap: setting up uid map: Read-only file system\n", fact.Fail},
		"a folder below root":                   {"--- FAIL: TestC (0.02s)\n    c_test.go:9: untrusted installation directory /opt/desk-tools\n" + end, fact.Fail},
		"a folder below root, with its owner":   {strings.Replace(root, "directory /. Nothing was claimed.", "directory: /opt is owned by uid 65534, not 0", 1) + end, fact.Fail},
		"another word for a chown":              {"--- FAIL: TestB (0.02s)\n    c_test.go:9: chown /x: operation not permitted\n" + end, fact.Fail},
	} {
		e := evidence{Outcome: Outcome{Exit: 1, Stdout: []byte(x.out)}}
		c := one("1", "ci", "go test ./...")
		if got := decide(c, e, true, nil, false); got.result != x.want {
			t.Errorf("%s: %v, want %v", name, got.result, x.want)
		}
		if got := decide(c, e, false, nil, false); got.result != fact.Fail {
			t.Errorf("%s: %v on the machine itself", name, got.result)
		}
		e.Exit = 0
		if got := decide(c, e, true, nil, false); got.result != fact.Pass {
			t.Errorf("%s: a pass became %v", name, got.result)
		}
	}
}

// The output comes from the tests that are judged, and nothing limits the runner that reads it. So eight times the
// output may not take 64 times the work. The bound of 24 is far from both. A busy machine can only make a run look
// slower, so the best of three runs counts, and a bad result is measured again.
func TestALongOutputIsReadInLine(t *testing.T) {
	const words = "a_test.go:9: chown /x: invalid argument\n"
	many := func(n int, format string) string {
		var b strings.Builder
		for i := range n {
			fmt.Fprintf(&b, format, i)
		}
		return b.String()
	}
	for name, output := range map[string]func(n int) string{
		"parts that run, and then messages": func(n int) string {
			return "=== RUN   TestA\n" + many(n, "=== RUN   TestA/%d\n") + many(n, "    a_test.go:%d: chown /x: invalid argument\n")
		},
		"the same without the words": func(n int) string {
			return "=== RUN   TestA\n" + many(n, "=== RUN   TestA/%d\n") + many(n, "    a_test.go:%d: fine\n")
		},
		"parts that each say something": func(n int) string {
			return "=== RUN   TestA\n" + many(n, "=== RUN   TestA/%d\n    a_test.go:9: fine\n") + "--- FAIL: TestA (0.00s)\n" + many(n, "    --- PASS: TestA/%d (0.00s)\n") + "FAIL\nFAIL\tm/a\t0.1s\nFAIL\n"
		},
		"messages of a test that passed, and then packages": func(n int) string {
			return "--- PASS: TestB (0.00s)\n" + many(4*n, "    b_test.go:%d: fine\n") + "PASS\nok  \tm/b\t0.1s\n" + many(n, "--- FAIL: TestA (0.00s)\n    "+words+"FAIL\nFAIL\tm/%d\t0.1s\n") + "FAIL\n"
		},
		"a long name, and then lines of a message": func(n int) string {
			return many(10, "=== RUN   Test%d\n") + "=== RUN   Test" + strings.Repeat("x", 400*n) + "\n    " + words + many(20*n, "        %d\n")
		},
		"packages of refused tests with -v": func(n int) string {
			return many(n, "=== RUN   TestA\n    "+words+"--- FAIL: TestA (0.00s)\nFAIL\nFAIL\tm/%d\t0.1s\n") + "FAIL\n"
		},
	} {
		c := one("1", "ci", "go test ./...")
		cost := func(n int) (took time.Duration, bytes uint64) {
			e := evidence{Outcome: Outcome{Exit: 1, Stdout: []byte(output(n))}}
			for i := range 3 {
				var before, after runtime.MemStats
				runtime.ReadMemStats(&before)
				start := time.Now()
				decide(c, e, true, nil, false)
				d := time.Since(start)
				runtime.ReadMemStats(&after)
				if b := after.TotalAlloc - before.TotalAlloc; i == 0 {
					took, bytes = d, b
				} else {
					took, bytes = min(took, d), min(bytes, b)
				}
			}
			return took, bytes
		}
		for try := 1; ; try++ {
			took, bytes := cost(500)
			took8, bytes8 := cost(4000)
			if took8 <= 24*took && bytes8 <= 24*bytes {
				break
			} else if try == 3 {
				t.Errorf("%s: %v and %d bytes, and for eight times the output %v and %d bytes", name, took, bytes, took8, bytes8)
				break
			}
		}
	}
}

// Only a command whose refused tests are the last thing that ran can be excused by them.
func TestOnlyAPlainCommandIsExcused(t *testing.T) {
	const out = "--- FAIL: TestA (0.01s)\n    a_test.go:9: bwrap: setting up uid map: Read-only file system\nFAIL\nFAIL\texample.org/m/a\t0.12s\nFAIL\n"
	ask := func(run, in string) fact.Result {
		c := one("1", "ci", run)
		c.In = in
		return decide(c, evidence{Outcome: Outcome{Exit: 1, Stdout: []byte(out)}}, true, nil, false).result
	}
	for _, run := range []string{
		"go test ./...", " go test\n",
		"cd tools/desk && GOWORK=off GOFLAGS=-buildvcs=false go test ./cmd/a ./cmd/b/... -run '^(TestA|TestB)$/^x$' -count=1 -v -race -timeout 5m",
		`go -C tools/desk test -run "^(TestA|TestB)$" ./cmd/a && go vet ./cmd/a`,
		`go test -run "^(TestA$|TestB$)" -skip="TestC|TestD$" ./a`,
		"cd a &&\ngo build ./... && go list ./... && export GOWORK=off && CLI_OWNER='a b' go test ./a &&go vet .",
		`cd tools/desk && test -z "$(gofmt -l cmd/a/ cmd/b/)" && go vet ./cmd/a/ && go test ./cmd/a/ -count=1`,
		`[ -z "$(gofmt -l .)" ] && go test ./...`,
		"GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=grep.patternType GIT_CONFIG_VALUE_0=default GIT_NO_REPLACE_OBJECTS=1 GOWORK=off go test ./a",
		"bash tools/desk/internal/regression/check-floor.sh",
	} {
		if got := ask(run, ""); got != fact.Unknown {
			t.Errorf("%q: %v", run, got)
		}
	}
	for _, run := range []string{
		// another command that runs tests and more
		"./all.sh && go test ./ok", "go test ./ok && ./all.sh", "./all.sh # runs go test ./...", "bash all.sh", "make test && go test ./a",
		"bash -c 'rc=0; ./lint.sh || rc=1; go test ./a || rc=1; exit $rc'", "! go test ./a >&2 && ./lint.sh", "! go test ./a",
		"go run ./all && go test ./a", "go generate ./... && go test ./a", "go tool x && go test ./a", "eval go test ./a", "env go test ./a", "time go test ./a",
		// a flag or a variable that puts one in the place of go's
		"go test -exec ./all.sh ./a", "go test -exec=./all.sh ./a", "go test '-exec=./all.sh' ./a", `go test "-exec=./all.sh" ./a`, "go test -run A''-exec ./a", "go test ''-exec=./all.sh ./a",
		"go test -toolexec ./all.sh ./a", "go vet -vettool=./all.sh ./a && go test ./a", "go test --exec ./all.sh ./a", "go test -v -args -x",
		"PATH=bin go test ./a", "export PATH=bin && go test ./a", "GOFLAGS=-exec=./all.sh go test ./a", "GOFLAGS='-exec=./all.sh' go test ./a", "GOROOT=x go test ./a", "GOENV=x go test ./a", "CC=./all.sh go test ./a",
		"LD_PRELOAD=x go test ./a", "BASH_ENV=x go test ./a", "CGO_LDFLAGS=x go test ./a", "XDG_CONFIG_HOME=x go test ./a", "GIT_EXEC_PATH=x go test ./a", "GIT_CONFIG_KEY_0=core.fsmonitor go test ./a", "GIT_CONFIG_GLOBAL=x go test ./a",
		// a sign of the shell
		"rc=0; ./lint.sh || rc=1; go test ./a || rc=1; exit $rc", "./lint.sh; go test ./a", "go vet .\ngo test ./a", "go vet . & go test ./a", "go test ./a &", "go test ./a || go test ./b",
		`[ -n "$(date)" ] && ./lint.sh || rc=1; go test ./a || rc=1; [ "$rc" = "" ]`, `go test -run "$(echo Test)" ./bad ./a | ./last.sh && echo "done"`,
		"go test ./bad ./a > >(./last.sh)", "go test ./a | tail -3", "go test ./a 2>&1 | tee log", "go test ./a >log", "go test ./a 2>&1", "go test ./a <(x)", "go test ./a # b",
		"(go test ./a)", "{ go test ./a; }", "f() { go test ./a; }; f", "go test ./a <<X\nX", "go test $X", `go test "$X"`, `go test "${X}"`, "go test ${X}", "go test `x`", "go test \"`x`\"", "go test $(x)", `go test "$(x)"`,
		`go test -run "a\"$(x)" ./a`, `go test -run "a$'b" ./a`, "go test $'a'", `go test -run A\|B ./a`, "go test ./*", "go test ./{a,b}", "go test ~", "go test 'a", "go test ./a &&", "&& go test ./a", "go test ./a && && go vet .",
		// a look at the format in another form
		`test -z "$(gofmt -l ./a; ./x)" && go test ./a`, `test -z "$(gofmt -l $(x))" && go test ./a`, `test -z "$(gofmt -d a)" && go test ./a`, `test -z "$(gofmt -l -w a)" && go test ./a`,
		`test -z "$(gofmt -l)" && go test ./a`, `test -z $(gofmt -l a) && go test ./a`, `test -z "$(./gofmt -l a)" && go test ./a`, `test -n "$(gofmt -l a)" && go test ./a`, `test -z "$(gofmt -l a)" -o -f x && go test ./a`,
		`test -z "$(gofmt -l a | x)" && go test ./a`, `test -z "$(gofmt -l a)$(x)" && go test ./a`, `[ -z "$(gofmt -l a)" && go test ./a`, `test -f a && go test ./a`,
		// the script in another form
		"bash tools/desk/internal/regression/check-floor.sh other.md", "bash ./tools/desk/internal/regression/check-floor.sh", "./tools/desk/internal/regression/check-floor.sh",
		"cd x && bash tools/desk/internal/regression/check-floor.sh", "bash tools/desk/internal/regression/check-floor.sh && go test ./a", "CLI_OWNER=1 bash tools/desk/internal/regression/check-floor.sh",
	} {
		if got := ask(run, ""); got != fact.Fail {
			t.Errorf("%q: %v", run, got)
		}
	}
	if got := ask(floorRun, "example/other"); got != fact.Fail {
		t.Errorf("the script of another repository: %v", got)
	}
}

// What a check expects and did not get has to be the word of a test that was refused, or the check failed.
func TestARefusedTestExplainsOnlyItsOwnLines(t *testing.T) {
	const out = "--- PASS: TestE (0.00s)\n--- FAIL: TestA (0.01s)\n    a_test.go:9: bwrap: setting up uid map: Read-only file system\n" +
		"--- FAIL: TestC (0.02s)\n    --- FAIL: TestC/one (0.01s)\n        c_test.go:9: chown /tmp/x: invalid argument\nFAIL\nFAIL\texample.org/m/a\t0.12s\nFAIL\n"
	x := func(kind, op, value string) fact.Expect { return fact.Expect{Kind: kind, Op: op, Value: value} }
	if got := decide(one("1", "ci", "go test ./..."), evidence{Outcome: Outcome{Exit: 1, Stdout: []byte(out)}}, true, nil, false); !strings.Contains(got.why, "bwrap: ") {
		t.Error("the reason is not the one of the first message")
	}
	for name, c := range map[string]struct {
		want   fact.Result
		expect []fact.Expect
	}{
		"the exit":                      {fact.Unknown, []fact.Expect{x("exit", "==", "0")}},
		"a refused test passes":         {fact.Unknown, []fact.Expect{x("exit", "==", "0"), x("stdout", "regex", `(?m)^--- PASS: TestA \(`)}},
		"the same as a word":            {fact.Unknown, []fact.Expect{x("stdout", "contains", "--- PASS: TestA")}},
		"the test around a refused one": {fact.Unknown, []fact.Expect{x("stdout", "regex", `(?m)^--- PASS: TestC \(`)}},
		"a part of a refused one":       {fact.Unknown, []fact.Expect{x("stdout", "regex", `(?m)^ *--- PASS: TestA/not_reached \(`)}},
		"one of two refused ones":       {fact.Unknown, []fact.Expect{x("output", "regex", `--- PASS: (TestA|TestC/one) `)}},
		"what is there, too":            {fact.Unknown, []fact.Expect{x("stdout", "regex", `(?m)^--- PASS: TestE \(`), x("stdout", "contains", "PASS: TestA")}},
		"an exit nobody has":            {fact.Unknown, []fact.Expect{x("exit", "==", "0"), x("exit", "unknown", "3")}},

		"a test that is not there":       {fact.Fail, []fact.Expect{x("exit", "==", "0"), x("stdout", "regex", `(?m)^--- PASS: TestF \(`)}},
		"one that only begins like it":   {fact.Fail, []fact.Expect{x("stdout", "contains", "--- PASS: TestAlso")}},
		"another part beside a refused":  {fact.Fail, []fact.Expect{x("stdout", "regex", `--- PASS: TestC/two \(`)}},
		"a refused one and another":      {fact.Fail, []fact.Expect{x("stdout", "regex", `--- PASS: (TestA|TestF) `)}},
		"a line of no test":              {fact.Fail, []fact.Expect{x("lines", "contains", "42 files are the same")}},
		"a count":                        {fact.Fail, []fact.Expect{x("lines", ">=", "40")}},
		"a value that is not there":      {fact.Fail, []fact.Expect{x("jsonpath", "==", "3")}},
		"a word that must not be there":  {fact.Fail, []fact.Expect{x("stdout", "excludes", "--- PASS: TestE")}},
		"a refused one's own FAIL":       {fact.Fail, []fact.Expect{x("stdout", "excludes", "--- FAIL: TestA")}},
		"another exit":                   {fact.Fail, []fact.Expect{x("exit", "==", "3")}},
		"a refused one and another line": {fact.Fail, []fact.Expect{x("stdout", "contains", "PASS: TestA"), x("stdout", "contains", "PASS: TestF")}},
	} {
		check := one("1", "ci", "go test -v ./...")
		check.Expect = c.expect
		if err := Validate(check); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if got := decide(check, evidence{Outcome: Outcome{Exit: 1, Stdout: []byte(out)}}, true, nil, false); got.result != c.want {
			t.Errorf("%s: %v, want %v", name, got.result, c.want)
		}
		if got := decide(check, evidence{Outcome: Outcome{Exit: 1, Stdout: []byte(out + "3 files are not formatted\n")}}, true, nil, false); got.result != fact.Fail {
			t.Errorf("%s, and something else failed: %v", name, got.result)
		}
	}
}
