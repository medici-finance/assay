package testledger_test

import (
	"archive/tar"
	"errors"
	"flag"
	"fmt"
	"go/scanner"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/medici-finance/assay/tools/desk/internal/testledger"
)

// Test-only flags: `go test ./internal/testledger/ -run TestReportTestLedger -v -args
// -base=<rev|dir> -head=<rev|dir> [-under=<path>]`. There is no default range: on a merged
// checkout `git merge-base origin/main HEAD` is HEAD itself (#1657), so the caller names the
// base. -under walks one subtree, testdata/ included, for a module kept under testdata/.
var (
	baseFlag  = flag.String("base", "", "the earlier tree: a git revision (read via `git archive`) or a directory")
	headFlag  = flag.String("head", "", "the later tree: a git revision (read via `git archive`) or a directory")
	underFlag = flag.String("under", "", "walk only this slash path from the tree root, as its own root, so a module under testdata/ is read; oracles, briefs and trailers are still read whole-tree")
)

func fixtureLines(t *testing.T) ([]string, []testledger.Retirement) {
	t.Helper()
	base, err := testledger.Tests(os.DirFS("testdata/base"))
	if err != nil {
		t.Fatalf("Tests(testdata/base): %v", err)
	}
	headFS := os.DirFS("testdata/head")
	head, err := testledger.Tests(headFS)
	if err != nil {
		t.Fatalf("Tests(testdata/head): %v", err)
	}
	if len(base) != 6 || len(head) != 8 {
		t.Fatalf("fixture test counts: base %d (want 6: TestMain, Testhelper and the decoy excluded), head %d (want 8)", len(base), len(head))
	}
	log, err := os.ReadFile("testdata/log.txt")
	if err != nil {
		t.Fatalf("read log.txt: %v", err)
	}
	retired := testledger.ParseTrailers(string(log))
	rows := func(name string) []testledger.Row {
		rs, err := testledger.RowsNaming(headFS, name)
		if err != nil {
			t.Fatalf("RowsNaming(%s): %v", name, err)
		}
		return rs
	}
	at := func(testledger.TestFunc) string { return "fixture" }
	lines := testledger.Lines(testledger.Diff(base, head), retired, at, rows)
	return append(lines, testledger.Untriaged(head, headFS)...), retired
}

// TestLedgerFixture asserts the exact report over testdata/{base,head}: head deletes one
// tagged test (reported untrailed, with its tag) and one untagged test (covered by log.txt's
// trailer, so reported as trailed with the trailer's commit and reason, never hidden), renames
// one with an identical body and one with the same tag and a changed body, keeps two and adds
// one. TestMain, a lower-case Testhelper and a TestDecoy in a non-test .go file all leave too,
// and none of them may appear. Head also adds three tests in pkg/charz: one characterization
// test its oracle triages, one its oracle names only outside the triage table (reported
// untriaged), and one whose `characterization:` line is prose, not a tag (never reported).
func TestLedgerFixture(t *testing.T) {
	lines, retired := fixtureLines(t)
	for _, l := range lines {
		t.Log(l)
	}
	want := []string{
		"retired-untrailed: pkg/parse.TestAlpha [regression F-fixture-alpha] deleted in fixture",
		`retired-trailed: pkg/parse.TestBeta deleted in fixture; Retires-test in 111111111111: "the length check moved into TestEpsilon's table"`,
		"renamed-untrailed: pkg/parse.TestDelta → TestDeltaRewritten (same tag) in fixture",
		"renamed-untrailed: pkg/parse.TestGamma → TestGammaRenamed (body identical) in fixture",
		"verify-rows-naming: TestAlpha → docs/streams/fixture/brief-01-parse.md:1",
		"verify-rows-naming: TestBeta → docs/streams/fixture/brief-01-parse.md:5",
		"verify-rows-naming: TestGamma → docs/streams/fixture/brief-01-parse.md:2",
		"characterization-untriaged: pkg/charz.TestFixtureUntriaged (docs/investigations/2026-01-20-pkg-charz-oracle.md has no row for it)",
	}
	if got, w := strings.Join(lines, "\n"), strings.Join(want, "\n"); got != w {
		t.Errorf("report:\n%s\nwant:\n%s", got, w)
	}
	if len(retired) != 1 || retired[0].Test != "TestBeta" || retired[0].Commit != strings.Repeat("1", 40) {
		t.Errorf("trailers: got %+v, want exactly TestBeta at commit 1111… (the separator-less one dropped)", retired)
	}

	src := func(fns ...string) *fstest.MapFile {
		return &fstest.MapFile{Data: []byte("package p\n\nimport \"testing\"\n\n" + strings.Join(fns, "\n"))}
	}

	t.Run("prose after the tag prefix is not a tag", func(t *testing.T) {
		// A doc comment that wraps a sentence onto a line starting `regression: ` is prose:
		// only a line holding grammar refs (`#<N>`, `F-<slug>`, `class #<N>`) and nothing
		// else is a tag line. The first case is the seeded deskdispatch test's shape.
		fns, err := testledger.Tests(fstest.MapFS{"p/p_test.go": src(
			"// TestWrapped is the headline\n// regression: a verifier dispatched from a shared checkout carries an UNRELATED\n// identity.\n// regression: #1490\nfunc TestWrapped(t *testing.T) {}\n",
			"// TestProse is the durable-coverage\n// regression: it iterates EVERY codepoint in the set\nfunc TestProse(t *testing.T) {}\n",
			"// regression: #12 and the follow-up\nfunc TestTrailingProse(t *testing.T) {}\n",
			"// regression: F-Bad_Slug\nfunc TestBadSlug(t *testing.T) {}\n",
			"// regression: class 12\nfunc TestBadClass(t *testing.T) {}\n",
			"// regression: class #1x\nfunc TestBadClassNum(t *testing.T) {}\n",
			"// regression: #\nfunc TestNoNumber(t *testing.T) {}\n",
			"// regression: #07\nfunc TestLeadingZero(t *testing.T) {}\n",
			"// regression: #7,\nfunc TestTrailingComma(t *testing.T) {}\n",
			// Controls: every legal ref shape still reads, alone, listed, and over two lines.
			"// regression: #12, F-some-slug-2, class #34\nfunc TestListed(t *testing.T) {}\n",
			"// regression: F-fixture-alpha\n// regression: class #3\nfunc TestTwoLines(t *testing.T) {}\n",
		)})
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]string{
			"TestWrapped": "#1490", "TestProse": "", "TestTrailingProse": "", "TestBadSlug": "",
			"TestBadClass": "", "TestBadClassNum": "", "TestNoNumber": "", "TestLeadingZero": "",
			"TestTrailingComma": "", "TestListed": "#12, F-some-slug-2, class #34",
			"TestTwoLines": "F-fixture-alpha, class #3",
		}
		if len(fns) != len(want) {
			t.Fatalf("read %d tests, want %d", len(fns), len(want))
		}
		for _, f := range fns {
			if w, ok := want[f.Name]; !ok || f.Tag != w {
				t.Errorf("%s: tag %q, want %q", f.Name, f.Tag, w)
			}
		}
	})

	t.Run("shared tag is not a rename", func(t *testing.T) {
		// Two deleted tests share a tag and one added test carries it: no unique pairing,
		// so the report shows two deletions, never one rename that hides the other.
		base, err := testledger.Tests(fstest.MapFS{"p/p_test.go": src(
			"// regression: #7\nfunc TestOne(t *testing.T) { t.Log(1) }\n",
			"// regression: #7\nfunc TestTwo(t *testing.T) { t.Log(2) }\n",
		)})
		if err != nil {
			t.Fatal(err)
		}
		head, err := testledger.Tests(fstest.MapFS{"p/p_test.go": src(
			"// regression: #7\nfunc TestThree(t *testing.T) { t.Log(3) }\n",
		)})
		if err != nil {
			t.Fatal(err)
		}
		r := testledger.Diff(base, head)
		if len(r.Renamed) != 0 || len(r.Deleted) != 2 || len(r.Added) != 1 {
			t.Errorf("shared tag over-matched: renamed %d, deleted %d, added %d (want 0, 2, 1)", len(r.Renamed), len(r.Deleted), len(r.Added))
		}
	})
}

// TestTrailerGrammar pins the Retires-test: grammar: `<TestName> — <why>`, the rename form
// `<Old> — renamed <New>; <why>`, ` -- ` for the em dash, and the malformed shapes dropped.
func TestTrailerGrammar(t *testing.T) {
	cases := []struct {
		in            string
		ok            bool
		test, nn, why string
	}{
		{"TestFoo — superseded by TestBar", true, "TestFoo", "", "superseded by TestBar"},
		{"TestFoo -- superseded by TestBar", true, "TestFoo", "", "superseded by TestBar"},
		{"TestOld — renamed TestNew; the behaviour name changed", true, "TestOld", "TestNew", "the behaviour name changed"},
		{"BenchmarkScan — the hot path was deleted", true, "BenchmarkScan", "", "the hot path was deleted"},
		{"TestOld — renamed TestNew", false, "", "", ""},           // rename without a reason
		{"TestOld — renamed not-an-ident; why", false, "", "", ""}, // rename target not a name
		{"TestFoo — ", false, "", "", ""},                          // no reason
		{"TestFoo superseded", false, "", "", ""},                  // no separator
		{"pkg.TestFoo — qualified", false, "", "", ""},             // not an identifier
	}
	for _, c := range cases {
		r, ok := testledger.ParseRetirement(c.in)
		if ok != c.ok || r.Test != c.test || r.NewName != c.nn || r.Why != c.why {
			t.Errorf("ParseRetirement(%q) = %+v, %v; want test %q new %q why %q, %v", c.in, r, ok, c.test, c.nn, c.why, c.ok)
		}
	}
	log := "aaaa\nTestOld — renamed TestNew; clearer name\nTestGone — duplicate of TestKept\n--\nbbbb\n--\n"
	got := testledger.ParseTrailers(log)
	if len(got) != 2 || got[0].Commit != "aaaa" || got[0].NewName != "TestNew" || got[1].Test != "TestGone" || got[1].Commit != "aaaa" {
		t.Errorf("ParseTrailers: got %+v", got)
	}
}

// probeTrees is one base and one head over two packages. pkg/a keeps an untagged TestParse;
// pkg/b deletes TestGone (#5), TestParse (#7) and the untagged TestRe, renames TestOld (#8)
// to TestActual with an identical body, adds TestReNew (TestRe rewritten, so no pairing),
// keeps TestKeep while dropping its tag and keeps TestList while dropping one of its refs.
func probeTrees(t *testing.T) (base, head []testledger.TestFunc) {
	t.Helper()
	read := func(files map[string]string) []testledger.TestFunc {
		m := fstest.MapFS{}
		for p, body := range files {
			m[p] = &fstest.MapFile{Data: []byte("package p\n\nimport \"testing\"\n\n" + body)}
		}
		fns, err := testledger.Tests(m)
		if err != nil {
			t.Fatal(err)
		}
		return fns
	}
	base = read(map[string]string{
		"pkg/a/a_test.go": "func TestParse(t *testing.T) { t.Log(\"a\") }\n",
		"pkg/b/b_test.go": "// regression: #5\nfunc TestGone(t *testing.T) { t.Log(\"gone\") }\n" +
			"// regression: #7\nfunc TestParse(t *testing.T) { t.Log(\"b\") }\n" +
			"func TestRe(t *testing.T) { t.Log(\"re\") }\n" +
			"// regression: #8\nfunc TestOld(t *testing.T) { t.Log(\"old\") }\n" +
			"// regression: #9\nfunc TestKeep(t *testing.T) { t.Log(\"keep\") }\n" +
			"// regression: #1, #2\nfunc TestList(t *testing.T) { t.Log(\"list\") }\n",
	})
	head = read(map[string]string{
		"pkg/a/a_test.go": "func TestParse(t *testing.T) { t.Log(\"a\") }\n",
		"pkg/b/b_test.go": "func TestReNew(t *testing.T) { t.Log(\"re, rewritten\") }\n" +
			"// regression: #8\nfunc TestActual(t *testing.T) { t.Log(\"old\") }\n" +
			"func TestKeep(t *testing.T) { t.Log(\"keep\") }\n" +
			"// regression: #1\nfunc TestList(t *testing.T) { t.Log(\"list\") }\n",
	})
	return base, head
}

// TestTrailerCoverage pins what a Retires-test: trailer does to a departure. A trailer never
// hides one: a covered departure is shown under its own label with the trailer's commit and
// reason, so a trailer naming a same-named test in another package (P1) is visible. A rename
// trailer covers a rename only when its new name is the test's new name, and a deletion only
// when that name was added in the same package; otherwise the departure stays untrailed. A
// kept test that loses a tag ref is shown too.
func TestTrailerCoverage(t *testing.T) {
	base, head := probeTrees(t)
	at := func(testledger.TestFunc) string { return "X" }
	rows := func(string) []testledger.Row { return nil }
	untrailed := []string{
		"retired-untrailed: pkg/b.TestGone [regression #5] deleted in X",
		"retired-untrailed: pkg/b.TestParse [regression #7] deleted in X",
		"retired-untrailed: pkg/b.TestRe deleted in X",
		"renamed-untrailed: pkg/b.TestOld → TestActual (body identical) in X",
	}
	dropped := []string{
		"tag-dropped: pkg/b.TestKeep [regression #9] → untagged",
		"tag-dropped: pkg/b.TestList [regression #1, #2] → [regression #1]",
	}
	cases := []struct {
		name, log string
		want      []string
	}{
		{"no trailer", "", append(append([]string{}, untrailed...), dropped...)},
		{
			"wrong or absent new names cover nothing; a bare name shows its reason",
			"c1\nTestParse — obsolete after the a-side rewrite\nTestOld — renamed TestSomethingElse; tidy\n" +
				"TestGone — renamed TestNowhere; tidy\nTestRe — renamed TestReNew; body rewritten\n--\n",
			append([]string{
				untrailed[0],
				`retired-trailed: pkg/b.TestParse [regression #7] deleted in X; Retires-test in c1: "obsolete after the a-side rewrite"`,
				`retired-trailed: pkg/b.TestRe deleted in X; Retires-test in c1: renamed TestReNew, "body rewritten"`,
				untrailed[3],
			}, dropped...),
		},
		{
			"a matching rename trailer shows every trailer naming the test",
			"c2\nTestOld — renamed TestActual; clearer name\n--\nc3\nTestOld — superseded\n--\n",
			append(append(append([]string{}, untrailed[:3]...),
				`renamed-trailed: pkg/b.TestOld → TestActual (body identical) in X; Retires-test in c2: renamed TestActual, "clearer name"; Retires-test in c3: "superseded"`),
				dropped...),
		},
	}
	for _, c := range cases {
		got := testledger.Lines(testledger.Diff(base, head), testledger.ParseTrailers(c.log), at, rows)
		if g, w := strings.Join(got, "\n"), strings.Join(c.want, "\n"); g != w {
			t.Errorf("%s:\n%s\nwant:\n%s", c.name, g, w)
		}
	}
}

// departureLine is a report line about one test: its label, then `<pkg>.<Name>`.
var departureLine = regexp.MustCompile(`^([a-z]+(?:-[a-z]+)*): (\S+)\.([A-Za-z0-9_]+)(?: |$)`)

// TestEveryDepartureIsShown is the class guard for a departure that leaves no line, the
// shape that let a trailer turn a deleted tagged test into `clean`. It works out the
// departures from the two trees without Diff (a base test whose package and name are gone
// from head; a kept test whose tag lost a ref) and requires exactly one report line for each,
// and no line for anything else, both with no trailers and with a trailer covering every
// departure in every form. So a label that a trailer, a rename or a tag change can silence
// fails here, wherever in Lines it is added.
func TestEveryDepartureIsShown(t *testing.T) {
	fixBase, err := testledger.Tests(os.DirFS("testdata/base"))
	if err != nil {
		t.Fatal(err)
	}
	fixHead, err := testledger.Tests(os.DirFS("testdata/head"))
	if err != nil {
		t.Fatal(err)
	}
	pBase, pHead := probeTrees(t)
	at := func(testledger.TestFunc) string { return "X" }
	rows := func(string) []testledger.Row { return []testledger.Row{{File: "f.md", ID: "1"}} }
	for _, tr := range []struct {
		name       string
		base, head []testledger.TestFunc
	}{{"fixture", fixBase, fixHead}, {"probe", pBase, pHead}, {"unchanged", pBase, pBase}} {
		inHead := map[string]testledger.TestFunc{}
		for _, f := range tr.head {
			inHead[f.Pkg+"."+f.Name] = f
		}
		want := map[string]bool{}
		var all []testledger.Retirement
		for _, f := range tr.base {
			h, kept := inHead[f.Pkg+"."+f.Name]
			if !kept {
				want[f.Pkg+"."+f.Name] = true
				all = append(all, testledger.Retirement{Commit: "c", Test: f.Name, Why: "w"})
				for _, a := range tr.head {
					all = append(all, testledger.Retirement{Commit: "c", Test: f.Name, NewName: a.Name, Why: "w"})
				}
				continue
			}
			for _, ref := range strings.Split(f.Tag, ", ") {
				if ref != "" && !slicesContains(strings.Split(h.Tag, ", "), ref) {
					want[f.Pkg+"."+f.Name] = true
				}
			}
		}
		for _, set := range []struct {
			name    string
			retired []testledger.Retirement
		}{{"no trailers", nil}, {"every departure trailed", all}} {
			lines := testledger.Lines(testledger.Diff(tr.base, tr.head), set.retired, at, rows)
			seen := map[string]int{}
			for _, l := range lines {
				m := departureLine.FindStringSubmatch(l)
				if m == nil {
					if !strings.HasPrefix(l, "verify-rows-naming: ") {
						t.Errorf("%s, %s: line names no test: %q", tr.name, set.name, l)
					}
					continue
				}
				seen[m[2]+"."+m[3]]++
				if !want[m[2]+"."+m[3]] {
					t.Errorf("%s, %s: line for a test that did not depart: %q", tr.name, set.name, l)
				}
			}
			for k := range want {
				if seen[k] != 1 {
					t.Errorf("%s, %s: %s departed and has %d report lines, want 1:\n%s", tr.name, set.name, k, seen[k], strings.Join(lines, "\n"))
				}
			}
			if len(want) == 0 && len(lines) != 0 {
				t.Errorf("%s, %s: nothing departed and the report is not clean: %q", tr.name, set.name, lines)
			}
		}
		if tr.name != "unchanged" && len(want) == 0 {
			t.Errorf("%s: no departure worked out, so this check saw nothing", tr.name)
		}
	}
}

func slicesContains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

// TestRangeProbes runs the report end to end, in revision mode, over a synthetic repository:
// each probe is a range that removes or renames a tagged test and must never print `clean`.
// A trailer anywhere in the range (the deleting commit, a later commit, a merge) is shown with
// its own commit beside the deleting one, so the reviewer can see whose reason it is.
func TestRangeProbes(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=probe", "-c", "user.email=probe@example.invalid",
			"-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(p, body string) {
		t.Helper()
		f := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	src := func(fns ...string) string {
		return "package b\n\nimport \"testing\"\n\n" + strings.Join(fns, "\n")
	}
	parse := "// regression: #7\nfunc TestParse(t *testing.T) { t.Log(\"b\") }\n"
	old := "// regression: #8\nfunc TestOld(t *testing.T) { t.Log(\"old\") }\n"
	actual := "// regression: #8\nfunc TestActual(t *testing.T) { t.Log(\"old\") }\n"
	keep := "// regression: #9\nfunc TestKeep(t *testing.T) { t.Log(\"keep\") }\n"
	untaggedKeep := "func TestKeep(t *testing.T) { t.Log(\"keep\") }\n"

	run("init", "-q", "-b", "main")
	write("tools/desk/go.mod", "module probe\n")
	write("pkg/a/a_test.go", "package a\n\nimport \"testing\"\n\nfunc TestParse(t *testing.T) { t.Log(\"a\") }\n")
	write("pkg/b/b_test.go", src(parse, old, keep))
	run("add", "-A")
	run("commit", "-q", "-m", "base")
	base := run("rev-parse", "HEAD")
	t.Chdir(dir)

	// commit checks out base, rewrites pkg/b and commits with the given message paragraphs.
	commit := func(body string, msg ...string) string {
		t.Helper()
		run("checkout", "-q", "--detach", base)
		write("pkg/b/b_test.go", body)
		args := []string{"commit", "-q", "-a"}
		for _, m := range msg {
			args = append(args, "-m", m)
		}
		run(args...)
		return run("rev-parse", "HEAD")
	}
	short := func(c string) string { // as report's own git call abbreviates it
		out, err := git(dir, "log", "-1", "--format=%h", c)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(out)
	}
	trailer := func(c, v string) string { return "Retires-test in " + c[:12] + ": " + v }

	type probe struct {
		name, tip string
		want      string // the line the report must carry; it is never clean
	}
	var probes []probe
	ctl := commit(src(old, keep), "drop parse")
	probes = append(probes, probe{"control: untrailed deletion", ctl,
		"retired-untrailed: pkg/b.TestParse [regression #7] deleted in " + short(ctl)})
	p1 := commit(src(old, keep), "drop parse", "Retires-test: TestParse — obsolete after the a-side rewrite")
	probes = append(probes, probe{"P1: a bare-name trailer is shown, never clean", p1,
		"retired-trailed: pkg/b.TestParse [regression #7] deleted in " + short(p1) + "; " + trailer(p1, `"obsolete after the a-side rewrite"`)})
	p2 := commit(src(parse, actual, keep), "rename old", "Retires-test: TestOld — renamed TestSomethingElse; tidy")
	probes = append(probes, probe{"P2: a rename trailer naming another new name covers nothing", p2,
		"renamed-untrailed: pkg/b.TestOld → TestActual (body identical) in " + short(p2)})
	p2ok := commit(src(parse, actual, keep), "rename old", "Retires-test: TestOld — renamed TestActual; clearer name")
	probes = append(probes, probe{"P2 control: a matching rename trailer is shown", p2ok,
		"renamed-trailed: pkg/b.TestOld → TestActual (body identical) in " + short(p2ok) + "; " + trailer(p2ok, `renamed TestActual, "clearer name"`)})
	p2b := commit(src(parse, keep), "drop old", "Retires-test: TestOld — renamed TestNowhere; tidy")
	probes = append(probes, probe{"P2b: a rename trailer on a deletion covers nothing", p2b,
		"retired-untrailed: pkg/b.TestOld [regression #8] deleted in " + short(p2b)})
	del := commit(src(old, keep), "drop parse")
	run("commit", "-q", "--allow-empty", "-m", "later", "-m", "Retires-test: TestParse — said later")
	p3c := run("rev-parse", "HEAD")
	probes = append(probes, probe{"P3c: a trailer on a later commit shows its own commit", p3c,
		"retired-trailed: pkg/b.TestParse [regression #7] deleted in " + short(del) + "; " + trailer(p3c, `"said later"`)})
	run("checkout", "-q", "-b", "side", base)
	run("commit", "-q", "--allow-empty", "-m", "side")
	run("checkout", "-q", "--detach", del)
	run("merge", "-q", "--no-ff", "-m", "merge side", "-m", "Retires-test: TestParse — said in the merge", "side")
	p3 := run("rev-parse", "HEAD")
	probes = append(probes, probe{"P3: a trailer on a merge commit shows its own commit", p3,
		"retired-trailed: pkg/b.TestParse [regression #7] deleted in " + short(del) + "; " + trailer(p3, `"said in the merge"`)})
	a4 := commit(src(parse, old, untaggedKeep), "untag keep")
	probes = append(probes, probe{"A4: a tag removed in place is shown", a4,
		"tag-dropped: pkg/b.TestKeep [regression #9] → untagged"})

	for _, p := range probes {
		lines, _, err := report(base, p.tip)
		if err != nil {
			t.Errorf("%s: could-not-check (%v)", p.name, err)
			continue
		}
		if !slicesContains(lines, p.want) {
			t.Errorf("%s: report\n%s\nwant a line\n%s", p.name, strings.Join(lines, "\n"), p.want)
		}
	}

	// A2: a symbolic name that is also a directory where the command runs is ambiguous, so it
	// is could-not-check, never read as whichever one tree() tries first.
	write("HEAD/pkg/b/b_test.go", src(parse, old, keep))
	if lines, _, err := report(base, "HEAD"); err == nil || len(lines) != 0 {
		t.Errorf("-head=HEAD with a directory named HEAD in the working directory: %q, %v; want could-not-check", lines, err)
	} else if !strings.Contains(err.Error(), "both a directory and a revision") {
		t.Errorf("-head=HEAD ambiguity: reason %q does not say so", err)
	}
}

// TestReportTestLedger is the report: it logs every departure between -base and -head (an
// untrailed one for the reviewer to judge, a trailed one with its trailer's commit and reason,
// a tag dropped in place) and every head characterization test its oracle has no triage row
// for, or `clean` when there is neither. It never fails on what it finds —
// a reported line is for the reviewer to judge (review kit §4) — and it skips with
// `could-not-check (<reason>)` when a side cannot be read, so an unreadable range never passes
// as clean. Without -base and -head it skips.
func TestReportTestLedger(t *testing.T) {
	if *baseFlag == "" || *headFlag == "" {
		t.Skip("could-not-check (no range: pass -args -base=<rev|dir> -head=<rev|dir>)")
	}
	root, err := repoRoot()
	if err != nil {
		t.Skipf("could-not-check (%v)", err)
	}
	lines, notes, err := reportIn(root, *baseFlag, *headFlag, *underFlag)
	for _, n := range notes {
		t.Log(n)
	}
	if err != nil {
		t.Skipf("could-not-check (%v)", err)
	}
	if len(lines) == 0 {
		t.Log("clean")
	}
	for _, l := range lines {
		t.Log(l)
	}
}

// TestReportUnderReadsTestdataModule: the whole-tree walk skips testdata/, so a test retired
// from a module kept there (a rehearsal fixture) leaves no line and the report reads clean;
// -under walks that module as its own root and shows the retirement with its trailer and
// commit, while the whole-tree walk is unchanged.
//
// FAIL-FIRST: with scopedTests ignoring under (the walk before this test), the scoped report
// read clean like the whole-tree one:
//
//	scoped report has no "retired-trailed: pkg/testdata/mod.TestRetired deleted in <head>" line: [], <nil>
//
// regression: #8566
func TestReportUnderReadsTestdataModule(t *testing.T) {
	root := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid",
			"-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = root
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(name, src string) {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const hdr = "import \"testing\"\n\nfunc TestKept(t *testing.T) {}\n"
	run("init", "-q")
	write("pkg/a_test.go", "package pkg\n\n"+hdr)
	write("pkg/testdata/mod/m_test.go", "package mod\n\n"+hdr+"\nfunc TestRetired(t *testing.T) {}\n")
	run("add", "-A")
	run("commit", "-q", "-m", "base")
	base := run("rev-parse", "HEAD")
	write("pkg/testdata/mod/m_test.go", "package mod\n\n"+hdr)
	run("commit", "-q", "-a", "-m", "retire\n\nRetires-test: TestRetired — accident per oracle §3")
	head := run("rev-parse", "HEAD")

	whole, _, err := reportIn(root, base, head, "")
	if err != nil || len(whole) != 0 {
		t.Errorf("whole-tree report = %q, %v; want clean (testdata/ is not walked)", whole, err)
	}
	scoped, _, err := reportIn(root, base, head, "pkg/testdata/mod/")
	want := "retired-trailed: pkg/testdata/mod.TestRetired deleted in " + run("rev-parse", "--short", head)
	if err != nil || len(scoped) != 1 || !strings.HasPrefix(scoped[0], want) {
		t.Errorf("scoped report has no %q line: %q, %v", want, scoped, err)
	}
	for _, bad := range []string{"../x", "/abs", "pkg/none", "."} {
		if lines, _, err := reportIn(root, base, head, bad); err == nil {
			t.Errorf("-under %q: %q, want a could-not-check reason", bad, lines)
		}
	}
}

// TestUnresolvableBaseIsCouldNotCheck: a base that names no commit is a could-not-check
// reason, never an empty (clean) report.
func TestUnresolvableBaseIsCouldNotCheck(t *testing.T) {
	lines, _, err := report("deadbeefdeadbeef", "testdata/head")
	if err == nil || len(lines) != 0 {
		t.Errorf("report(deadbeefdeadbeef, testdata/head) = %q, %v; want no lines and a could-not-check reason", lines, err)
	}
}

// tagLine is a tag line as docs/contracts.md spells it, matched over the raw text so the
// check below does not share the parser it checks.
var tagLine = regexp.MustCompile(`^// regression: \s*((?:#[1-9][0-9]*|F-[a-z0-9]+(?:-[a-z0-9]+)*|class #[1-9][0-9]*)(?:\s*,\s*(?:#[1-9][0-9]*|F-[a-z0-9]+(?:-[a-z0-9]+)*|class #[1-9][0-9]*))*)\s*$`)

// withoutFiles is a tree with some files left out. It notes the last file opened, which is the
// file a parse error from Tests is about: the error's own position follows //line directives.
type withoutFiles struct {
	fs.FS
	out  map[string]bool
	last string
}

func (w *withoutFiles) Open(name string) (fs.File, error) {
	w.last = name
	return w.FS.Open(name)
}

func (w *withoutFiles) ReadDir(name string) ([]fs.DirEntry, error) {
	all, err := fs.ReadDir(w.FS, name)
	var kept []fs.DirEntry
	for _, e := range all {
		if !w.out[path.Join(name, e.Name())] {
			kept = append(kept, e)
		}
	}
	return kept, err
}

// parsedTests is Tests over the files that parse, plus one line naming each file that does not.
// Any other error is returned as it is.
func parsedTests(fsys fs.FS) (fns []testledger.TestFunc, unparsed []string, err error) {
	w := &withoutFiles{FS: fsys, out: map[string]bool{}}
	for {
		fns, err := testledger.Tests(w)
		var syntax scanner.ErrorList
		if !errors.As(err, &syntax) || w.out[w.last] {
			return fns, unparsed, err
		}
		w.out[w.last] = true
		unparsed = append(unparsed, err.Error())
	}
}

// tagCheck is what comparing one tree's tags with its tag lines found.
type tagCheck struct {
	read, tagged int
	misread      []string // tags that differ from the tag lines above the func
	unparsed     []string // could-not-check: files that do not parse, each named
}

// checkTags compares every tag Tests reads in fsys with the tag lines in the raw text. A tree
// it cannot read, or one with no test in it, is an error.
func checkTags(fsys fs.FS) (tagCheck, error) {
	fns, unparsed, err := parsedTests(fsys)
	c := tagCheck{read: len(fns), unparsed: unparsed}
	if err != nil {
		return c, err
	}
	if len(fns) == 0 {
		return c, fmt.Errorf("no tests read (files that do not parse: %q)", unparsed)
	}
	files := map[string][]string{}
	for _, f := range fns {
		lines, ok := files[f.File]
		if !ok {
			b, err := fs.ReadFile(fsys, f.File)
			if err != nil {
				return c, err
			}
			lines = strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
			files[f.File] = lines
		}
		decl := -1
		for i, l := range lines {
			if strings.HasPrefix(l, "func "+f.Name+"(") {
				if decl >= 0 {
					decl = -2 // declared twice in the text (once in a string): not checkable here
					break
				}
				decl = i
			}
		}
		if decl < 0 {
			continue
		}
		var want []string
		for i := decl - 1; i >= 0 && strings.HasPrefix(lines[i], "//"); i-- {
			if m := tagLine.FindStringSubmatch(lines[i]); m != nil {
				var refs []string
				for _, r := range strings.Split(m[1], ",") {
					refs = append(refs, strings.TrimSpace(r))
				}
				want = append(refs, want...)
			}
		}
		if w := strings.Join(want, ", "); f.Tag != w {
			c.misread = append(c.misread, fmt.Sprintf("%s.%s (%s): tag read as %q, the tag lines say %q", f.Pkg, f.Name, f.File, f.Tag, w))
		}
		if f.Tag != "" {
			c.tagged++
		}
	}
	return c, nil
}

// TestRepoTagsReadAsWritten is the class guard for prose read as a tag: over every test in
// this repository it checks that the tag Tests reads is exactly the refs of the tag lines in
// the comment block above the func, so a doc comment anywhere whose wrapped prose starts a
// line with `regression: ` adds nothing. Verify row 10 counts tag lines and cannot see a tag
// read wrongly; this can.
//
// It reads the live tree, so a test file there can change its result. A malformed tag line is
// untagged on both sides and changes nothing. A tag the two reads disagree on fails it. A file
// that does not parse is could-not-check: it is named and left out, and the tags in every other
// file are still compared. Any other read error, or a tree with no test or no tag, fails it.
func TestRepoTagsReadAsWritten(t *testing.T) {
	root, err := repoRoot()
	if err != nil {
		t.Skipf("could-not-check (%v)", err)
	}
	c, err := checkTags(os.DirFS(root))
	if err != nil {
		t.Fatalf("checkTags(%s): %v", root, err)
	}
	for _, m := range c.misread {
		t.Error(m)
	}
	if c.tagged == 0 {
		t.Errorf("%d tests read, none tagged: the seeded tags were not seen, so this check saw nothing", c.read)
	}
	t.Logf("%d tests read, %d tagged", c.read, c.tagged)
	if len(c.unparsed) > 0 {
		// After an Error above, the test still reports FAIL, not SKIP.
		t.Skipf("could-not-check (%d files do not parse):\n%s", len(c.unparsed), strings.Join(c.unparsed, "\n"))
	}
}

// TestTagCheckUnparsedFile pins what checkTags does with a file that does not parse: the file
// is named, and a tag read wrongly in another file is still reported. Tests itself keeps
// refusing such a tree, or the report of removed tests would show the file's tests as removed.
//
// regression: #10207
func TestTagCheckUnparsedFile(t *testing.T) {
	const hdr = "package p\n\nimport \"testing\"\n\n"
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	good := file(hdr + "// regression: #7\nfunc TestGood(t *testing.T) {}\n")
	// The tag line is inside a block comment: the parser reads no tag, the raw text shows one.
	misread := file(hdr + "/*\n// regression: #8\n// */\nfunc TestMisread(t *testing.T) {}\n")
	broken := file(hdr + "func TestBroken(t *testing.T) {\n")
	// A //line directive renames the position in the parse error; the real file is named still.
	moved := file(hdr + "//line other.go:1\nfunc TestMoved(t *testing.T) {\n")

	tree := fstest.MapFS{"a/broken_test.go": broken, "b/misread_test.go": misread, "c/good_test.go": good, "d/moved_test.go": moved}
	if fns, err := testledger.Tests(tree); err == nil || len(fns) != 0 {
		t.Errorf("Tests on a tree with a file that does not parse: %d tests, %v; want an error", len(fns), err)
	}
	c, err := checkTags(tree)
	if err != nil {
		t.Fatalf("checkTags: %v", err)
	}
	if len(c.unparsed) != 2 || !strings.HasPrefix(c.unparsed[0], "parse a/broken_test.go: ") || !strings.HasPrefix(c.unparsed[1], "parse d/moved_test.go: ") {
		t.Errorf("could-not-check files = %q, want a/broken_test.go and d/moved_test.go named", c.unparsed)
	}
	if len(c.misread) != 1 || !strings.HasPrefix(c.misread[0], "b.TestMisread (b/misread_test.go): ") {
		t.Errorf("misread = %q, want b.TestMisread alone", c.misread)
	}
	if c.read != 2 || c.tagged != 1 {
		t.Errorf("%d tests read, %d tagged; want 2 and 1", c.read, c.tagged)
	}

	for name, fsys := range map[string]fs.FS{
		"empty tree":            fstest.MapFS{},
		"no file parses":        fstest.MapFS{"a/broken_test.go": broken},
		"file cannot be opened": unreadable{fstest.MapFS{"a/bad_test.go": good, "c/good_test.go": good}, "a/bad_test.go"},
	} {
		if c, err := checkTags(fsys); err == nil {
			t.Errorf("%s: %+v and no error, want an error", name, c)
		}
	}
}

// unreadable is a tree in which one file cannot be opened.
type unreadable struct {
	fs.FS
	name string
}

func (u unreadable) Open(name string) (fs.File, error) {
	if name == u.name {
		return nil, fs.ErrPermission
	}
	return u.FS.Open(name)
}

// report reads both sides of this repository and renders the lines. A non-nil error is a
// could-not-check reason.
func report(base, head string) (lines, notes []string, err error) {
	root, err := repoRoot()
	if err != nil {
		return nil, nil, err
	}
	return reportIn(root, base, head, "")
}

// reportIn is report over the repository at root, walking only the subtree under when it is
// set (scopedTests).
func reportIn(root, base, head, under string) (lines, notes []string, err error) {
	baseFS, baseRev, err := tree(root, base)
	if err != nil {
		return nil, nil, err
	}
	headFS, headRev, err := tree(root, head)
	if err != nil {
		return nil, nil, err
	}
	baseTests, err := scopedTests(baseFS, under)
	if err != nil {
		return nil, nil, fmt.Errorf("base %s: %v", base, err)
	}
	headTests, err := scopedTests(headFS, under)
	if err != nil {
		return nil, nil, fmt.Errorf("head %s: %v", head, err)
	}
	if len(baseTests) == 0 || len(headTests) == 0 {
		return nil, nil, fmt.Errorf("no _test.go functions in %s (%d) or %s (%d)", base, len(baseTests), head, len(headTests))
	}
	var retired []testledger.Retirement
	at := func(testledger.TestFunc) string { return head }
	if baseRev != "" && headRev != "" {
		out, err := git(root, "log", "--format=%H%n%(trailers:key=Retires-test,valueonly,unfold)%n--", baseRev+".."+headRev)
		if err != nil {
			return nil, nil, fmt.Errorf("git log %s..%s: %v", base, head, err)
		}
		retired = testledger.ParseTrailers(out)
		at = func(f testledger.TestFunc) string {
			out, err := git(root, "log", "-1", "--format=%h", "-S", "func "+f.Name+"(", baseRev+".."+headRev, "--", f.Pkg)
			if c := strings.TrimSpace(out); err == nil && c != "" {
				return c
			}
			return head
		}
	} else {
		notes = append(notes, "note: Retires-test: trailers are read only when -base and -head are both revisions")
	}
	var rowErr error
	rows := func(name string) []testledger.Row {
		rs, err := testledger.RowsNaming(headFS, name)
		if err != nil && rowErr == nil {
			rowErr = err
		}
		return rs
	}
	lines = testledger.Lines(testledger.Diff(baseTests, headTests), retired, at, rows)
	lines = append(lines, testledger.Untriaged(headTests, headFS)...)
	if rowErr != nil {
		notes = append(notes, fmt.Sprintf("note: Verify rows partly unread: %v", rowErr))
	}
	return lines, notes, nil
}

// scopedTests is testledger.Tests over fsys, or, when under is set, over that subtree walked
// as its own root: the walk skips testdata/ below its root, never the root itself, so a
// module kept under testdata/ (a rehearsal fixture) is read. Each test's package and file are
// given back as paths from the tree root, so the lines, the trailer lookup and the oracle and
// Verify reads stay whole-tree. Without under the walk is unchanged.
func scopedTests(fsys fs.FS, under string) ([]testledger.TestFunc, error) {
	if under == "" {
		return testledger.Tests(fsys)
	}
	under = strings.TrimSuffix(filepath.ToSlash(under), "/")
	if !fs.ValidPath(under) || under == "." {
		return nil, fmt.Errorf("-under %q is not a slash path below the tree root", under)
	}
	if st, err := fs.Stat(fsys, under); err != nil || !st.IsDir() {
		return nil, fmt.Errorf("-under %q is not a directory in the tree", under)
	}
	sub, err := fs.Sub(fsys, under)
	if err != nil {
		return nil, err
	}
	tests, err := testledger.Tests(sub)
	for i := range tests {
		tests[i].Pkg = path.Join(under, tests[i].Pkg)
		tests[i].File = path.Join(under, tests[i].File)
	}
	return tests, err
}

// tree reads arg as a directory or as a revision (returning its commit id). A name that is
// both is could-not-check: which one it reads would depend on where the command runs.
func tree(root, arg string) (fs.FS, string, error) {
	st, err := os.Stat(arg)
	isDir := err == nil && st.IsDir()
	rev := ""
	if !strings.HasPrefix(arg, "-") {
		out, _ := git(root, "rev-parse", "--verify", "--quiet", arg+"^{commit}")
		rev = strings.TrimSpace(out)
	}
	switch {
	case isDir && rev != "":
		return nil, "", fmt.Errorf("%q is both a directory and a revision in %s; pass a full commit id or an absolute directory", arg, root)
	case isDir:
		return os.DirFS(arg), "", nil
	case rev == "":
		return nil, "", fmt.Errorf("%q is neither a directory nor a revision in %s", arg, root)
	}
	fsys, err := archive(root, rev)
	if err != nil {
		return nil, "", fmt.Errorf("git archive %s: %v", arg, err)
	}
	return fsys, rev, nil
}

// archive reads the files the report needs (every *_test.go, every Markdown file: the briefs
// and any oracle a characterization tag names) out of `git archive` in-process; nothing is
// written to disk.
func archive(root, rev string) (fs.FS, error) {
	cmd := exec.Command("git", "archive", "--format=tar", rev)
	cmd.Dir = root
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	fsys := fstest.MapFS{}
	tr := tar.NewReader(stdout)
	var readErr error
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			readErr = err
			break
		}
		name := h.Name
		if h.Typeflag != tar.TypeReg || !fs.ValidPath(name) {
			continue
		}
		if !strings.HasSuffix(name, "_test.go") && !strings.HasSuffix(name, ".md") {
			continue
		}
		b, err := io.ReadAll(tr)
		if err != nil {
			readErr = err
			break
		}
		fsys[name] = &fstest.MapFile{Data: b}
	}
	if readErr != nil {
		_, _ = io.Copy(io.Discard, stdout)
	}
	if err := cmd.Wait(); err != nil {
		return nil, err
	}
	return fsys, readErr
}

func git(root string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	out, err := cmd.Output()
	return string(out), err
}

// repoRoot walks up from the package directory to the directory holding tools/desk/go.mod.
func repoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "tools", "desk", "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("no repository root above the package directory")
		}
		dir = parent
	}
}

// caseOrRoot resolves a characterization tag's oracle path in the case directory first, then
// from the repository root. A case's own tests name its `oracle.md`; a rehearsal run's tests
// name the oracle it writes from the repository root (docs/incident-refactor-rehearsal.md
// §Outputs). Both must resolve, so neither shape reads as untriaged for want of a path (#8774).
type caseOrRoot struct{ caseFS, rootFS fs.FS }

func (c caseOrRoot) Open(name string) (fs.File, error) {
	f, err := c.caseFS.Open(name)
	if err == nil || !errors.Is(err, fs.ErrNotExist) {
		return f, err
	}
	return c.rootFS.Open(name)
}

// residueOf reads one rehearsal fixture's oracle and checks its module against it: every
// characterization test in the fixture module has a §3 row in the oracle its tag names.
func residueOf(t *testing.T, name string) []testledger.TriageRow {
	t.Helper()
	dir := filepath.Join("testdata", "rehearsal", name)
	b, err := os.ReadFile(filepath.Join(dir, "oracle.md"))
	if err != nil {
		t.Fatalf("read %s oracle: %v", name, err)
	}
	root, err := repoRoot()
	if err != nil {
		t.Fatalf("repository root: %v", err)
	}
	fsys := os.DirFS(dir)
	tests, err := testledger.Tests(fsys)
	if err != nil || len(tests) == 0 {
		t.Fatalf("Tests(%s): %d tests, %v", dir, len(tests), err)
	}
	if u := testledger.Untriaged(tests, caseOrRoot{fsys, os.DirFS(root)}); len(u) != 0 {
		t.Errorf("%s: characterization tests with no §3 row: %v", name, u)
	}
	return testledger.Residue(string(b))
}

// TestResidueFixtures pins the one-ask rule on the two rehearsal records: the complete record
// settles every behaviour (no ask), the gap record leaves exactly the one behaviour no record
// explains (one ask, one question).
func TestResidueFixtures(t *testing.T) {
	complete, gap := residueOf(t, "complete"), residueOf(t, "gap")
	t.Logf("residue: complete=%d gap=%d", len(complete), len(gap))
	if len(complete) != 0 || len(gap) != 1 {
		t.Fatalf("residue: want complete=0 gap=1, got complete=%v gap=%v", complete, gap)
	}
	if gap[0].Test != "TestCharKeyCaseFolded" || !strings.HasPrefix(gap[0].Reason, "`Allow` lower-cases every key") {
		t.Errorf("gap residue is %+v, want the unexplained TestCharKeyCaseFolded, its reason whole", gap[0])
	}
	if testledger.DecisionBody(complete) != "" {
		t.Error("a record with no residue renders an ask")
	}
	if n := strings.Count(testledger.DecisionBody(gap), "\n## Question "); n != 1 {
		t.Errorf("gap ask has %d questions, want 1", n)
	}
}

// TestResidueRootTagResolves pins caseOrRoot: a tag naming the case's own oracle and a tag
// naming an oracle from the repository root both resolve, and a test neither oracle triages
// is still listed, so the fallback never hides an untriaged test.
//
// regression: #8774
func TestResidueRootTagResolves(t *testing.T) {
	src := func(name, oracle string) string {
		return "package c\n\nimport \"testing\"\n\n// characterization: c " + oracle + "\nfunc " + name + "(t *testing.T) {}\n"
	}
	table := func(names ...string) string {
		s := "## 3. Current behaviour\n\n| test | verdict | reason | maps to |\n|---|---|---|---|\n"
		for _, n := range names {
			s += "| " + n + " | keep | sourced | S-c |\n"
		}
		return s + "\n## 4. Invariants\n"
	}
	caseFS := fstest.MapFS{
		"local_test.go": {Data: []byte(src("TestCharLocal", "oracle.md"))},
		"root_test.go":  {Data: []byte(src("TestCharRoot", "docs/investigations/c-oracle.md"))},
		"stray_test.go": {Data: []byte(src("TestCharStray", "docs/investigations/c-oracle.md"))},
		"oracle.md":     {Data: []byte(table("TestCharLocal"))},
	}
	rootFS := fstest.MapFS{"docs/investigations/c-oracle.md": {Data: []byte(table("TestCharRoot"))}}
	tests, err := testledger.Tests(caseFS)
	if err != nil || len(tests) != 3 {
		t.Fatalf("Tests: %d tests, %v", len(tests), err)
	}
	got := testledger.Untriaged(tests, caseOrRoot{caseFS, rootFS})
	if len(got) != 1 || !strings.Contains(got[0], ".TestCharStray (docs/investigations/c-oracle.md has no row for it)") {
		t.Errorf("Untriaged = %q, want only TestCharStray listed as having no row", got)
	}
}

// TestResidueRows pins what Residue counts: §3 rows only, by verdict and by source.
func TestResidueRows(t *testing.T) {
	oracle := strings.Join([]string{
		"## 2. Failure modes", "| ref | what broke | test | package |", "|---|---|---|---|",
		"| TestOutside | unknown | a §2 row is not triage | none |",
		"## 3. Current behaviour", "| test | verdict | reason | maps to |", "|---|---|---|---|",
		"| TestKeep | keep | sourced | S-x |",
		"| `TestDrop` | drop | sourced | DR-x decided |",
		"| TestUnknown | unknown | nothing says | none: no source settles it |",
		"| TestUnsourcedDrop | drop | looks accidental |  |",
		"| TestDashKeep | keep | no source named | — |",
		"| TestNAKeep | keep | no source named | n/a |",
		"| TestOtherWord | maybe | not a verdict | S-x |",
		"## 4. Invariants", "| TestAfter | unknown | a §4 row is not triage | none |",
	}, "\n")
	var got []string
	for _, r := range testledger.Residue(oracle) {
		got = append(got, r.Test+"="+r.Verdict)
	}
	want := "TestUnknown=unknown TestUnsourcedDrop=drop TestDashKeep=keep TestNAKeep=keep TestOtherWord=maybe"
	if strings.Join(got, " ") != want {
		t.Errorf("Residue = %q, want %q", strings.Join(got, " "), want)
	}
}

// TestDecisionBodyShape pins the ask's shape: one `## Question` per residue row, each with
// what it observes, the recommendation and default first, two options; the immutable-options
// line and the reply grammar once.
func TestDecisionBodyShape(t *testing.T) {
	rows := []testledger.TriageRow{
		{Test: "TestCharA", Verdict: "unknown", Reason: "observes A", MapsTo: "none"},
		{Test: "TestCharB", Verdict: "unknown", Reason: "observes B (recommend: drop)", MapsTo: "none"},
	}
	body := testledger.DecisionBody(rows)
	lines := strings.Split(body, "\n")
	count := func(prefix string) (n int) {
		for _, l := range lines {
			if strings.HasPrefix(l, prefix) {
				n++
			}
		}
		return n
	}
	for prefix, want := range map[string]int{
		"## Question": 2, "Observes: ": 2, "Recommended: ": 2, "Default: ": 2,
		"- A. ": 2, "- B. ": 2, "Options are immutable": 1,
	} {
		if n := count(prefix); n != want {
			t.Errorf("%d lines start %q, want %d:\n%s", n, prefix, want, body)
		}
	}
	for _, s := range []string{
		"## Question 1 of 2: TestCharA\n", "## Question 2 of 2: TestCharB\n",
		"Recommended: keep\nDefault: keep\n", "Recommended: drop\nDefault: drop\n",
		"- A. drop: accident; the test leaves with `Retires-test: TestCharB — accident per oracle §3` (recommended)\n",
		"`residue: default`, `residue: keep <test…>; drop rest` or `residue: drop <test…>; keep rest`",
	} {
		if !strings.Contains(body, s) {
			t.Errorf("ask lacks %q:\n%s", s, body)
		}
	}
	if testledger.DecisionBody(nil) != "" {
		t.Error("zero residue rows render an ask")
	}
}

// TestResidueAskShape pins the body the runbook prescribes: the class line, DecisionBody once,
// an `### Evidence` fence holding the evidence whole, and a fork-test block that keeps the
// filing on `needs-decision` (caught-by: nothing, no subject). That `deskfile new` files it is
// pinned beside the gate itself (cmd/deskfile, TestResidueAskFilesOnNeedsDecision).
func TestResidueAskShape(t *testing.T) {
	rows := []testledger.TriageRow{{Test: "TestCharA", Verdict: "unknown", Reason: "observes A", MapsTo: "none"}}
	const class = "Class issue #1: class: example — a refused attempt is counted"
	evidence := "$ grep -c x f\n```inner fence```\n1"
	body, err := testledger.ResidueAsk(class, rows, evidence)
	if err != nil {
		t.Fatalf("ResidueAsk: %v", err)
	}
	if !strings.HasPrefix(body, class+"\n\n"+testledger.DecisionBody(rows)) {
		t.Errorf("ask does not open with the class line, then DecisionBody:\n%s", body)
	}
	for _, s := range []string{
		"\n### Evidence\n\n````\n" + evidence + "\n````\n",
		"\n### Fork test\n\noption: A — ", "\noption: B — ", "\ndefault: A\n",
		"\ncaught-by: nothing — ", "\nruled-check: Residue over the oracle's §3 table → 1 row(s) ",
	} {
		if !strings.Contains(body, s) {
			t.Errorf("ask lacks %q:\n%s", s, body)
		}
	}
	if strings.Count("\n"+body, "\n## Question ") != 1 || strings.Contains(body, "\nsubject:") {
		t.Errorf("ask has a second question or a subject line:\n%s", body)
	}
	if b, err := testledger.ResidueAsk(class, nil, evidence); b != "" || err != nil {
		t.Errorf("zero rows: %q, %v; want no ask", b, err)
	}
	for name, in := range map[string][2]string{
		"no class": {"", evidence}, "two-line class": {class + "\nmore", evidence}, "no evidence": {class, " \n"},
	} {
		if b, err := testledger.ResidueAsk(in[0], rows, in[1]); b != "" || err == nil {
			t.Errorf("%s: rendered %q, want an error", name, b)
		}
	}
}

// TestResidueReplyIgnoresNonDriver pins the one control that turns a `residue:` line into
// applied verdicts: the forge author must be the driver's own login.
func TestResidueReplyIgnoresNonDriver(t *testing.T) {
	const driver = "the-driver"
	stranger := testledger.Comment{Author: "someone-else", Body: "residue: keep TestCharKeyCaseFolded; drop rest", URL: "u1"}
	spoof := testledger.Comment{Author: "someone-else", Body: "the-driver says:\nresidue: default", URL: "u2"}
	chatter := testledger.Comment{Author: driver, Body: "looking at this now", URL: "u3"}
	reply := testledger.Comment{Author: driver, Body: "residue: default\n", URL: "u4"}

	got, ok := testledger.ResidueReply([]testledger.Comment{stranger, spoof, chatter, reply}, driver)
	if !ok || got.URL != "u4" || !got.Default {
		t.Fatalf("with the driver's reply behind a stranger's: got %+v, %v; want u4 default", got, ok)
	}
	for name, cs := range map[string][]testledger.Comment{
		"stranger alone":     {stranger},
		"stranger and spoof": {stranger, spoof, chatter},
		"case-variant login": {{Author: "The-Driver", Body: "residue: default"}},
	} {
		if got, ok := testledger.ResidueReply(cs, driver); ok {
			t.Errorf("%s: returned %+v, want none", name, got)
		}
	}
	if got, ok := testledger.ResidueReply([]testledger.Comment{{Author: "", Body: "residue: default"}}, ""); ok {
		t.Errorf("an empty driver matched: %+v", got)
	}
}

// TestResidueGrammar pins the reply grammar: one line, default or a named list and its inverse.
func TestResidueGrammar(t *testing.T) {
	for body, want := range map[string]string{
		"residue: default":                      "default",
		"  residue: default  ":                  "default",
		"residue: keep TestA TestB; drop rest":  "keep TestA,TestB",
		"residue: drop TestA, TestB; keep rest": "drop TestA,TestB",
		"residue: keep TestA; keep rest":        "",
		"residue: keep ; drop rest":             "",
		"residue: keep TestA":                   "",
		"residue: keep Test-A; drop rest":       "",
		"residue: keep TestA\nTestB; drop rest": "",
		"residue: default\nresidue: drop TestA": "",
		"Residue: default":                      "",
		"I think residue: default":              "",
		"residue: defaults":                     "",
	} {
		r, ok := testledger.ParseResidue(body)
		got := ""
		switch {
		case ok && r.Default:
			got = "default"
		case ok:
			got = r.Verdict + " " + strings.Join(r.Named, ",")
		}
		if got != want {
			t.Errorf("ParseResidue(%q) = %q, want %q", body, got, want)
		}
	}
}

func TestRowsNamingTypedChecks(t *testing.T) {
	brief := "---\nbrief: a:b:made:01\nchecks:\n" +
		"  - {id: \"1\", class: ci, run: go test -run TestOne ./..., expect: [{kind: exit, op: ==, value: \"0\"}]}\n" +
		"  - {id: \"2\", class: ci, run: go test -run TestOneMore ./..., expect: [{kind: exit, op: ==, value: \"0\"}]}\n---\n# One\n\n## Verify\n"
	rows, err := testledger.RowsNaming(fstest.MapFS{"docs/streams/made/brief-01-one.md": {Data: []byte(brief)}}, "TestOne")
	if err != nil || len(rows) != 1 || rows[0].ID != "1" || rows[0].Line != 4 {
		t.Fatalf("%v, %v", rows, err)
	}
}
