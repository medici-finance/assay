package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// ruleverify_test.go pins the `holds rule <DR-id>/<rule-id>` Verify row
// (brief-v1 §4.4): verifyrun resolves the rule against the DECISIONS register
// at a trunk commit, refuses (running nothing) a rule it cannot stand behind,
// runs only a `check:` rule's Go test, and witnesses the register commit and
// the resolved rule. Every test here drives runVerifyrun on a fixture home: a
// git repository with a register, a tiny Go module whose tests are the rules'
// checks, a brief, and a refs/remotes/origin/main ref. Each check test writes
// a marker file when it runs, so a refusal is shown to have run nothing.

// ruleModule is the fixture Go module: one test per outcome, each leaving a
// marker named for itself when RULE_MARKER is set.
const ruleModule = `package rulecheck

import (
	"os"
	"testing"
)

func mark(t *testing.T) {
	if p := os.Getenv("RULE_MARKER"); p != "" {
		_ = os.WriteFile(p+"."+t.Name(), nil, 0o644)
	}
}

func TestRulePasses(t *testing.T) { mark(t) }

func TestRuleFails(t *testing.T) { mark(t); t.Fatal("the rule does not hold") }

func TestRuleSkips(t *testing.T) { mark(t); t.Skip("not here") }
`

// ruleRecordOne is the fixture's main record: one rule per outcome.
var ruleRecordOne = drRecord("DR-rule-fixture-one", `rules:
  - id: passes
    statement: "The fixture rule holds."
    check: "rulecheck:TestRulePasses"
  - id: fails
    statement: "The fixture rule is broken."
    check: "rulecheck:TestRuleFails"
  - id: skips
    statement: "The fixture rule skips."
    check: "rulecheck:TestRuleSkips"
  - id: absent
    statement: "The fixture rule names no test."
    check: "rulecheck:TestNotThere"
  - id: judged
    statement: "A reader judges this one."
    judged: prose
`)

type ruleFix struct {
	root, brief, marker string
}

// newRuleFix builds a fixture home holding records (file name → content), the
// Go module and a brief with verify as its Verify table, commits it and points
// refs/remotes/origin/main at that commit.
func newRuleFix(t *testing.T, records map[string]string, verify string) ruleFix {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("POSIX-only fixture")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go toolchain on PATH")
	}
	t.Setenv("DESK_LOOP", "")
	t.Setenv("GITHUB_ACTIONS", "")
	t.Setenv("GITHUB_ACTOR", "")
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", "")
	t.Setenv("GOTOOLCHAIN", "local")
	f := ruleFix{root: t.TempDir(), marker: filepath.Join(t.TempDir(), "ran")}
	t.Setenv("RULE_MARKER", f.marker)
	gitInit(t, f.root, "fixture", "fixture@example.invalid")
	for name, body := range records {
		ruleFile(t, filepath.Join(f.root, "docs", "streams", "decisions", name), body)
	}
	ruleFile(t, filepath.Join(f.root, "rulecheck", "go.mod"), "module example.invalid/rulecheck\n\ngo 1.21\n")
	ruleFile(t, filepath.Join(f.root, "rulecheck", "rule_test.go"), ruleModule)
	f.brief = filepath.Join(f.root, "docs", "brief.md")
	ruleFile(t, f.brief, "# Fixture\n\n## Verify\n\n"+verify+"\n## Evidence\n\n## Review\n\nnone\n")
	f.commit(t, "fixture")
	resetReadMemo()
	return f
}

// ruleFile writes a fixture file, making its directory.
func ruleFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	putFile(t, path, body)
}

// commit commits the whole tree and moves origin/main to it.
func (f ruleFix) commit(t *testing.T, msg string) string {
	t.Helper()
	runGit(t, f.root, "add", "-A")
	runGit(t, f.root, "commit", "-q", "-m", msg)
	sha := f.head(t)
	runGit(t, f.root, "update-ref", "refs/remotes/origin/main", sha)
	return sha
}

func (f ruleFix) head(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("git", "-C", f.root, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

// ran reports whether the named check test ran.
func (f ruleFix) ran(test string) bool {
	_, err := os.Stat(f.marker + "." + test)
	return err == nil
}

// run runs verifyrun over the brief, writing its Evidence, and returns the
// exit code, the console and the Evidence section.
func (f ruleFix) run(t *testing.T, extra ...string) (int, string, string) {
	t.Helper()
	resetReadMemo()
	res, out := captureVerifyrunOut(t, append([]string{"--root", f.root, "--brief", f.brief}, extra...))
	return res.code, out, evidenceOf(t, f.brief)
}

// holdsTable is a Verify table of one `holds rule` row per reference.
func holdsTable(refs ...string) string {
	b := "| # | Command | Expect |\n|---|---|---|\n"
	for i, ref := range refs {
		b += "| " + string(rune('1'+i)) + " | `" + ref + "` | holds rule " + ref + " |\n"
	}
	return b
}

// mustRefuse checks a run that refused its one row: could-not-run, the note
// containing want, the named test not run.
func mustRefuse(t *testing.T, f ruleFix, code int, out, ev, test string, want ...string) {
	t.Helper()
	if code != verifyrunExitCouldNot {
		t.Fatalf("exit %d, want %d (could-not-run)\n%s", code, verifyrunExitCouldNot, out)
	}
	if test != "" && f.ran(test) {
		t.Fatalf("the refused rule's check %s ran", test)
	}
	if !strings.Contains(ev, "| could-not-run exit=- ") {
		t.Fatalf("the witness is not could-not-run, nothing ran:\n%s", ev)
	}
	for _, w := range want {
		if !strings.Contains(ev+out, w) {
			t.Fatalf("want %q in the witness or console:\n%s\n%s", w, ev, out)
		}
	}
}

// regression: #8671
func TestHoldsRulePasses(t *testing.T) {
	pinClock(t)
	f := newRuleFix(t, map[string]string{"DR-rule-fixture-one.md": ruleRecordOne}, holdsTable("DR-rule-fixture-one/passes"))
	commit := f.head(t)
	code, out, ev := f.run(t)
	if code != verifyrunExitPass {
		t.Fatalf("exit %d, want pass\n%s\n%s", code, out, ev)
	}
	if !f.ran("TestRulePasses") {
		t.Fatal("the rule's check did not run")
	}
	want := "| pass exit=0 register=" + commit + " rule=DR-rule-fixture-one/passes check=rulecheck:TestRulePasses statement=sha256:"
	if !strings.Contains(ev, want) {
		t.Fatalf("the witness does not record the register commit and resolved rule; want %q in:\n%s", want, ev)
	}
	if strings.Contains(ev, "The fixture rule holds.") {
		t.Fatalf("record text reached the witness:\n%s", ev)
	}
	// The --check audit credits the witness as it stands, and not once the
	// register commit is gone from it.
	if res, msg := captureVerifyrun(t, []string{"--check", f.brief}); res.code != verifyrunExitPass {
		t.Fatalf("--check of the run's own witness: exit %d\n%s", res.code, msg)
	}
	putFile(t, f.brief, strings.Replace(getFile(t, f.brief), " register="+commit, "", 1))
	resetReadMemo()
	res, msg := captureVerifyrunOut(t, []string{"--check", f.brief})
	if res.code == verifyrunExitPass || !strings.Contains(msg, "does not record the register commit") {
		t.Fatalf("--check credited a holds-rule pass with no register commit: exit %d\n%s", res.code, msg)
	}
}

// regression: #8671
func TestHoldsRuleFails(t *testing.T) {
	f := newRuleFix(t, map[string]string{"DR-rule-fixture-one.md": ruleRecordOne}, holdsTable("DR-rule-fixture-one/fails"))
	code, out, ev := f.run(t)
	if code != verifyrunExitFail || !f.ran("TestRuleFails") || !strings.Contains(ev, "| fail exit=1 register=") {
		t.Fatalf("a failing check must record fail: exit %d\n%s\n%s", code, out, ev)
	}
}

// regression: #8671
func TestHoldsRuleNoVerdict(t *testing.T) {
	for _, tc := range []struct{ ref, test, want string }{
		{"DR-rule-fixture-one/skips", "TestRuleSkips", "skipped, so it produced no verdict"},
		{"DR-rule-fixture-one/absent", "", "did not run (no such test in the package)"},
	} {
		t.Run(tc.test, func(t *testing.T) {
			f := newRuleFix(t, map[string]string{"DR-rule-fixture-one.md": ruleRecordOne}, holdsTable(tc.ref))
			code, out, ev := f.run(t)
			if code != verifyrunExitCouldNot || !strings.Contains(ev, "| could-not-run exit=0 register=") || !strings.Contains(ev, tc.want) {
				t.Fatalf("a check with no verdict must be could-not-run: exit %d\n%s\n%s", code, out, ev)
			}
		})
	}
}

// regression: #8671
func TestHoldsRuleJudgedProse(t *testing.T) {
	f := newRuleFix(t, map[string]string{"DR-rule-fixture-one.md": ruleRecordOne}, holdsTable("DR-rule-fixture-one/judged"))
	code, out, ev := f.run(t)
	mustRefuse(t, f, code, out, ev, "", "rule=DR-rule-fixture-one/judged judged=prose statement=sha256:", "needs the verifier's judgement")
	if strings.Contains(ev, "| pass") {
		t.Fatalf("a judged: prose rule read as passed:\n%s", ev)
	}
}

// regression: #8671
func TestHoldsRuleLintRed(t *testing.T) {
	red := drRecord("DR-rule-fixture-red", `rules:
  - id: fine
    statement: "Holds."
    check: "rulecheck:TestRulePasses"
  - id: typo
    statement: "s"
    chek: "rulecheck:TestRulePasses"
    judged: prose
`)
	f := newRuleFix(t, map[string]string{"DR-rule-fixture-red.md": red}, holdsTable("DR-rule-fixture-red/fine"))
	code, out, ev := f.run(t)
	mustRefuse(t, f, code, out, ev, "TestRulePasses", "record DR-rule-fixture-red is lint-red")
}

// regression: #8671
func TestHoldsRuleShapeProblem(t *testing.T) {
	bad := drRecord("DR-rule-fixture-bad", `rules:
  - id: shaped
    statement: "s"
    check: "rulecheck:TestRulePasses"
    extra: "unknown key"
`)
	f := newRuleFix(t, map[string]string{"DR-rule-fixture-bad.md": bad}, holdsTable("DR-rule-fixture-bad/shaped"))
	code, out, ev := f.run(t)
	mustRefuse(t, f, code, out, ev, "TestRulePasses", "is lint-red")
}

// regression: #8671
func TestHoldsRuleCommandCheck(t *testing.T) {
	cmd := drRecord("DR-rule-fixture-cmd", `rules:
  - id: shell
    statement: "s"
    check: "go test ./rulecheck -run TestRulePasses"
`)
	f := newRuleFix(t, map[string]string{"DR-rule-fixture-cmd.md": cmd}, holdsTable("DR-rule-fixture-cmd/shell"))
	code, out, ev := f.run(t)
	mustRefuse(t, f, code, out, ev, "TestRulePasses", "check=refused", "is lint-red")
}

// regression: #8671
func TestHoldsRuleTopMergeKey(t *testing.T) {
	for name, extra := range map[string]string{
		"merge": "x-base: &m\n  rules:\n    - id: hidden\n      statement: s\n      check: \"rulecheck:TestRulePasses\"\n<<: *m\n",
		"alias": "x-k: &k rules\nx-r: &r\n  - id: hidden\n    statement: s\n    check: \"rulecheck:TestRulePasses\"\n*k : *r\n",
	} {
		t.Run(name, func(t *testing.T) {
			rec := drRecord("DR-rule-fixture-top", extra)
			f := newRuleFix(t, map[string]string{"DR-rule-fixture-top.md": rec}, holdsTable("DR-rule-fixture-top/hidden"))
			code, out, ev := f.run(t)
			mustRefuse(t, f, code, out, ev, "TestRulePasses", "record DR-rule-fixture-top is lint-red")
		})
	}
}

// regression: #8671
func TestHoldsRuleCycle(t *testing.T) {
	cyc := drRecord("DR-rule-fixture-cyc", `rules:
  - id: ca
    statement: "s"
    check: "rulecheck:TestRulePasses"
    supersedes: ["DR-rule-fixture-cyc/cb"]
  - id: cb
    statement: "s"
    judged: prose
    supersedes: ["DR-rule-fixture-cyc/ca"]
`)
	f := newRuleFix(t, map[string]string{"DR-rule-fixture-cyc.md": cyc}, holdsTable("DR-rule-fixture-cyc/ca"))
	code, out, ev := f.run(t)
	mustRefuse(t, f, code, out, ev, "TestRulePasses", "could-not-check", "supersedes cycle")
}

// regression: #8671
func TestHoldsRuleSuperseded(t *testing.T) {
	later := drRecord("DR-rule-fixture-two", `rules:
  - id: newer
    statement: "The later rule."
    judged: prose
    supersedes: ["DR-rule-fixture-one/passes"]
`)
	f := newRuleFix(t, map[string]string{"DR-rule-fixture-one.md": ruleRecordOne, "DR-rule-fixture-two.md": later},
		holdsTable("DR-rule-fixture-one/passes"))
	code, out, ev := f.run(t)
	mustRefuse(t, f, code, out, ev, "TestRulePasses", "is superseded", "cite the rule in force instead: DR-rule-fixture-two/newer")
}

// regression: #8671
func TestHoldsRuleNotFound(t *testing.T) {
	for _, tc := range []struct{ ref, want string }{
		{"DR-rule-fixture-zzz/passes", "names no record"},
		{"DR-rule-fixture-one/missing", "no rule of that id"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			f := newRuleFix(t, map[string]string{"DR-rule-fixture-one.md": ruleRecordOne}, holdsTable(tc.ref))
			code, out, ev := f.run(t)
			mustRefuse(t, f, code, out, ev, "TestRulePasses", tc.want)
		})
	}
}

// regression: #8671
func TestHoldsRuleRowForm(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "cell-ran")
	for name, table := range map[string]string{
		// The Command cell is a command, not the reference: it never runs.
		"command": "| # | Command | Expect |\n|---|---|---|\n| 1 | `touch " + outside + "` | holds rule DR-rule-fixture-one/passes |\n",
		// An Expect that cites a rule in any other form is refused, never run
		// as an ordinary row.
		"expect": "| # | Command | Expect |\n|---|---|---|\n| 1 | `touch " + outside + "` | holds rules DR-rule-fixture-one/passes and more |\n",
	} {
		t.Run(name, func(t *testing.T) {
			f := newRuleFix(t, map[string]string{"DR-rule-fixture-one.md": ruleRecordOne}, table)
			code, out, ev := f.run(t)
			mustRefuse(t, f, code, out, ev, "TestRulePasses", "holds rule:", "nothing ran")
			if _, err := os.Stat(outside); err == nil {
				t.Fatal("the holds-rule row's own Command cell ran")
			}
		})
	}
}

// regression: #8671
func TestHoldsRuleSymlinkPkg(t *testing.T) {
	rec := drRecord("DR-rule-fixture-lnk", `rules:
  - id: linked
    statement: "s"
    check: "linkpkg:TestRulePasses"
`)
	f := newRuleFix(t, map[string]string{"DR-rule-fixture-lnk.md": rec}, holdsTable("DR-rule-fixture-lnk/linked"))
	if err := os.Symlink("rulecheck", filepath.Join(f.root, "linkpkg")); err != nil {
		t.Skipf("no symlinks: %v", err)
	}
	f.commit(t, "symlinked package")
	code, out, ev := f.run(t)
	mustRefuse(t, f, code, out, ev, "TestRulePasses", "not a plain directory")
}

// regression: #8671
func TestHoldsRuleOffTrunk(t *testing.T) {
	f := newRuleFix(t, map[string]string{"DR-rule-fixture-one.md": ruleRecordOne}, holdsTable("DR-rule-fixture-one/passes"))
	trunk := f.head(t)
	runGit(t, f.root, "checkout", "-q", "-b", "side")
	putFile(t, filepath.Join(f.root, "side.txt"), "x\n")
	runGit(t, f.root, "add", "side.txt")
	runGit(t, f.root, "commit", "-q", "-m", "side")
	side := f.head(t)
	runGit(t, f.root, "update-ref", "refs/remotes/origin/main", trunk)
	code, out, ev := f.run(t, "--register-commit", side)
	mustRefuse(t, f, code, out, ev, "TestRulePasses", "could-not-check", "is not on the first-parent line of refs/remotes/origin/main")
	// Merged into trunk through a merge's second parent, the side commit is
	// still not a commit trunk landed: the register never stood there on trunk.
	runGit(t, f.root, "checkout", "-q", "--", "docs/brief.md")
	runGit(t, f.root, "checkout", "-q", "-")
	runGit(t, f.root, "merge", "-q", "--no-ff", "-m", "merge side", "side")
	runGit(t, f.root, "update-ref", "refs/remotes/origin/main", f.head(t))
	code, out, ev = f.run(t, "--register-commit", side)
	mustRefuse(t, f, code, out, ev, "TestRulePasses", "could-not-check", "is not on the first-parent line")
	// A value that is not a full commit id is a usage error, running nothing.
	if code, out, _ := f.run(t, "--register-commit", "HEAD"); code != verifyrunExitUsageError || !strings.Contains(out, "40-hex") {
		t.Fatalf("--register-commit HEAD: exit %d\n%s", code, out)
	}
	if res, out := captureVerifyrun(t, []string{"--check", f.brief, "--register-commit", trunk}); res.code != verifyrunExitUsageError {
		t.Fatalf("--register-commit with --check: exit %d\n%s", res.code, out)
	}
}

// regression: #8671
func TestHoldsRuleEditedInPlace(t *testing.T) {
	f := newRuleFix(t, map[string]string{"DR-rule-fixture-one.md": ruleRecordOne}, holdsTable("DR-rule-fixture-one/passes"))
	landed := f.head(t)
	rec := filepath.Join(f.root, "docs", "streams", "decisions", "DR-rule-fixture-one.md")
	putFile(t, rec, strings.Replace(ruleRecordOne, "The fixture rule holds.", "The fixture rule holds, reworded.", 1))
	f.commit(t, "edit a landed rule in place")
	for _, at := range []string{landed, ""} {
		args := []string{}
		if at != "" {
			args = []string{"--register-commit", at}
		}
		code, out, ev := f.run(t, args...)
		mustRefuse(t, f, code, out, ev, "TestRulePasses", "edited in place")
	}
}

// regression: #8671
func TestHoldsRuleRemoved(t *testing.T) {
	f := newRuleFix(t, map[string]string{"DR-rule-fixture-one.md": ruleRecordOne}, holdsTable("DR-rule-fixture-one/passes"))
	landed := f.head(t)
	rec := filepath.Join(f.root, "docs", "streams", "decisions", "DR-rule-fixture-one.md")
	removed := strings.Replace(ruleRecordOne, "  - id: passes\n    statement: \"The fixture rule holds.\"\n    check: \"rulecheck:TestRulePasses\"\n", "", 1)
	if removed == ruleRecordOne {
		t.Fatal("fixture: the rule was not removed")
	}
	putFile(t, rec, removed)
	f.commit(t, "drop a landed rule")
	code, out, ev := f.run(t, "--register-commit", landed)
	mustRefuse(t, f, code, out, ev, "TestRulePasses", "has been removed from its record")
	// Put back word for word, the rule still had a gap on trunk: refused.
	putFile(t, rec, ruleRecordOne)
	f.commit(t, "put the rule back")
	code, out, ev = f.run(t)
	mustRefuse(t, f, code, out, ev, "TestRulePasses", "was removed from its record and put back")
}

// regression: #8671
func TestHoldsRuleMovedRecord(t *testing.T) {
	// A record's id is its frontmatter, not its file name, so a rule changed
	// in the same commit that moves its record to another file is still an
	// edit in place. The history check follows the record, not the path.
	f := newRuleFix(t, map[string]string{"DR-rule-fixture-one.md": ruleRecordOne}, holdsTable("DR-rule-fixture-one/passes"))
	dir := filepath.Join(f.root, "docs", "streams", "decisions")
	if err := os.Remove(filepath.Join(dir, "DR-rule-fixture-one.md")); err != nil {
		t.Fatal(err)
	}
	putFile(t, filepath.Join(dir, "DR-rule-fixture-moved.md"), strings.Replace(ruleRecordOne, "The fixture rule holds.", "The fixture rule holds, reworded.", 1))
	f.commit(t, "move a landed record and reword its rule")
	code, out, ev := f.run(t)
	mustRefuse(t, f, code, out, ev, "TestRulePasses", "edited in place")
	// A move with the rule unchanged is not an edit: the rule still runs.
	g := newRuleFix(t, map[string]string{"DR-rule-fixture-one.md": ruleRecordOne}, holdsTable("DR-rule-fixture-one/passes"))
	gdir := filepath.Join(g.root, "docs", "streams", "decisions")
	if err := os.Rename(filepath.Join(gdir, "DR-rule-fixture-one.md"), filepath.Join(gdir, "DR-rule-fixture-moved.md")); err != nil {
		t.Fatal(err)
	}
	g.commit(t, "move a landed record unchanged")
	if code, out, ev := g.run(t); code != verifyrunExitPass || !g.ran("TestRulePasses") {
		t.Fatalf("an unchanged moved record: exit %d, want pass\n%s\n%s", code, out, ev)
	}
}

// regression: #8671
func TestHoldsRuleMergedEdit(t *testing.T) {
	// A rule changed on a side branch and merged into trunk is an edit in
	// place: every first-parent version of the register is read, so a change
	// that reaches trunk only through a merge is seen at the merge commit.
	f := newRuleFix(t, map[string]string{"DR-rule-fixture-one.md": ruleRecordOne}, holdsTable("DR-rule-fixture-one/passes"))
	landed := f.head(t)
	runGit(t, f.root, "checkout", "-q", "-b", "side")
	rec := filepath.Join(f.root, "docs", "streams", "decisions", "DR-rule-fixture-one.md")
	putFile(t, rec, strings.Replace(ruleRecordOne, "rulecheck:TestRulePasses", "rulecheck:TestRuleFails", 1))
	runGit(t, f.root, "commit", "-q", "-am", "change a landed rule's check on a side branch")
	runGit(t, f.root, "checkout", "-q", "-")
	putFile(t, filepath.Join(f.root, "trunk.txt"), "x\n")
	f.commit(t, "trunk moves on")
	runGit(t, f.root, "merge", "-q", "--no-ff", "-m", "merge side", "side")
	runGit(t, f.root, "update-ref", "refs/remotes/origin/main", f.head(t))
	for _, args := range [][]string{{"--register-commit", landed}, nil} {
		code, out, ev := f.run(t, args...)
		mustRefuse(t, f, code, out, ev, "", "edited in place")
		if f.ran("TestRulePasses") || f.ran("TestRuleFails") {
			t.Fatal("a rule changed through a merge ran its check")
		}
	}
}

// regression: #8671
func TestHoldsRuleTwoRecords(t *testing.T) {
	// Two files on one trunk version carrying the same record id: the history
	// cannot say which one is the record, so the rule is could-not-check.
	f := newRuleFix(t, map[string]string{"DR-rule-fixture-one.md": ruleRecordOne}, holdsTable("DR-rule-fixture-one/passes"))
	dir := filepath.Join(f.root, "docs", "streams", "decisions")
	putFile(t, filepath.Join(dir, "DR-rule-fixture-copy.md"), strings.Replace(ruleRecordOne, "The fixture rule holds.", "The fixture rule holds, reworded.", 1))
	f.commit(t, "a second file with the same record id")
	if err := os.Remove(filepath.Join(dir, "DR-rule-fixture-copy.md")); err != nil {
		t.Fatal(err)
	}
	f.commit(t, "drop the copy")
	code, out, ev := f.run(t)
	mustRefuse(t, f, code, out, ev, "TestRulePasses", "more than one file")
}

// regression: #8671
func TestHoldsRuleIDChanged(t *testing.T) {
	dir := func(f ruleFix) string { return filepath.Join(f.root, "docs", "streams", "decisions") }
	// A landed record whose id changes drops its rules from the cited record.
	f := newRuleFix(t, map[string]string{"DR-rule-fixture-one.md": ruleRecordOne}, holdsTable("DR-rule-fixture-one/passes"))
	landed := f.head(t)
	putFile(t, filepath.Join(dir(f), "DR-rule-fixture-one.md"), strings.Replace(ruleRecordOne, "id: DR-rule-fixture-one\n", "id: DR-rule-fixture-two\n", 1))
	f.commit(t, "change a landed record's id")
	code, out, ev := f.run(t, "--register-commit", landed)
	mustRefuse(t, f, code, out, ev, "TestRulePasses", "has been removed from its record")
	// An id changed before the rule existed does not touch the rule: the
	// history follows the cited id, so the older id's versions are not it.
	g := newRuleFix(t, map[string]string{"DR-rule-fixture-one.md": drRecord("DR-rule-fixture-old", "")}, holdsTable("DR-rule-fixture-one/passes"))
	putFile(t, filepath.Join(dir(g), "DR-rule-fixture-one.md"), ruleRecordOne)
	g.commit(t, "rename the record id, then add the rule")
	if code, out, ev := g.run(t); code != verifyrunExitPass || !g.ran("TestRulePasses") {
		t.Fatalf("a rule added after its record's id changed: exit %d, want pass\n%s\n%s", code, out, ev)
	}
}

// regression: #8671
func TestHoldsRuleShallow(t *testing.T) {
	f := newRuleFix(t, map[string]string{"DR-rule-fixture-one.md": ruleRecordOne}, holdsTable("DR-rule-fixture-one/passes"))
	putFile(t, filepath.Join(f.root, "later.txt"), "x\n")
	f.commit(t, "a second commit, so the clone below is cut short")
	clone := filepath.Join(t.TempDir(), "shallow")
	runGit(t, f.root, "clone", "-q", "--depth", "1", "file://"+f.root, clone)
	runGit(t, clone, "config", "user.name", "fixture")
	runGit(t, clone, "config", "user.email", "fixture@example.invalid")
	runGit(t, clone, "update-ref", "refs/remotes/origin/main", "HEAD")
	s := ruleFix{root: clone, brief: filepath.Join(clone, "docs", "brief.md"), marker: f.marker}
	code, out, ev := s.run(t)
	mustRefuse(t, s, code, out, ev, "TestRulePasses", "could-not-check", "shallow")
}

// regression: #8671
func TestHoldsRuleRunAnchored(t *testing.T) {
	// `-run` is anchored: a check naming a prefix of another test runs only a
	// test of exactly that name, here none, so the longer test never runs.
	rec := drRecord("DR-rule-fixture-pre", `rules:
  - id: prefix
    statement: "s"
    check: "rulecheck:TestRuleP"
`)
	f := newRuleFix(t, map[string]string{"DR-rule-fixture-pre.md": rec}, holdsTable("DR-rule-fixture-pre/prefix"))
	code, out, ev := f.run(t)
	if code != verifyrunExitCouldNot || !strings.Contains(ev, "| could-not-run ") {
		t.Fatalf("exit %d, want could-not-run\n%s\n%s", code, out, ev)
	}
	if f.ran("TestRulePasses") {
		t.Fatal("a check naming TestRuleP ran TestRulePasses")
	}
}

// regression: #8671
func TestHoldsRuleLinkRecord(t *testing.T) {
	// A record that is a symlink is not read through: the register at that
	// commit, and so every trunk history holding it, cannot be checked.
	f := newRuleFix(t, map[string]string{"DR-rule-fixture-one.md": ruleRecordOne}, holdsTable("DR-rule-fixture-one/passes"))
	landed := f.head(t)
	dir := filepath.Join(f.root, "docs", "streams", "decisions")
	if err := os.Symlink("DR-rule-fixture-one.md", filepath.Join(dir, "DR-rule-fixture-link.md")); err != nil {
		t.Fatal(err)
	}
	f.commit(t, "a symlinked record")
	code, out, ev := f.run(t)
	mustRefuse(t, f, code, out, ev, "TestRulePasses", "not a regular file")
	code, out, ev = f.run(t, "--register-commit", landed)
	mustRefuse(t, f, code, out, ev, "TestRulePasses", "could-not-check", "not a regular file")
}

// regression: #8671
func TestHoldsRuleRederive(t *testing.T) {
	pinClock(t)
	f := newRuleFix(t, map[string]string{"DR-rule-fixture-one.md": ruleRecordOne}, holdsTable("DR-rule-fixture-one/passes"))
	commit := f.head(t)
	if code, out, ev := f.run(t); code != verifyrunExitPass {
		t.Fatalf("exit %d, want pass\n%s\n%s", code, out, ev)
	}
	ran := getFile(t, f.brief)
	if res, msg := captureVerifyrun(t, []string{"--check", f.brief}); res.code != verifyrunExitPass {
		t.Fatalf("--check of the run's own witness: exit %d\n%s", res.code, msg)
	}
	// --check reads the register again at the recorded commit: a witness whose
	// check or statement is not the rule's there, or whose register cannot be
	// read, is not a pass.
	digest := regexp.MustCompile(`statement=sha256:[0-9a-f]{12}`)
	for name, forged := range map[string]string{
		"statement": digest.ReplaceAllString(ran, "statement=sha256:000000000000"),
		"check":     strings.Replace(ran, "check=rulecheck:TestRulePasses", "check=rulecheck:TestRuleOther", 1),
		"register":  strings.Replace(ran, "register="+commit, "register="+strings.Repeat("0", 40), 1),
	} {
		t.Run(name, func(t *testing.T) {
			if forged == ran {
				t.Fatal("the forgery changed nothing")
			}
			putFile(t, f.brief, forged)
			resetReadMemo()
			res, msg := captureVerifyrunOut(t, []string{"--check", f.brief})
			if res.code == verifyrunExitPass || !strings.Contains(msg, "is not re-derived") {
				t.Fatalf("--check credited a %s the register does not give: exit %d\n%s", name, res.code, msg)
			}
		})
	}
}

// regression: #8671
func TestHoldsRuleCheckCI(t *testing.T) {
	table := "| # | Command | Expect | Class |\n|---|---|---|---|\n| 1 | `DR-rule-fixture-one/passes` | holds rule DR-rule-fixture-one/passes | check:ci |\n"
	defer func(orig func() ([]string, bool, string)) { networkOffWrapperFn = orig }(networkOffWrapperFn)
	// No network-off sandbox: a check:ci rule row is could-not-run, never run
	// with the network on.
	networkOffWrapperFn = func() ([]string, bool, string) { return nil, false, "planted: no sandbox" }
	f := newRuleFix(t, map[string]string{"DR-rule-fixture-one.md": ruleRecordOne}, table)
	code, out, ev := f.run(t)
	mustRefuse(t, f, code, out, ev, "TestRulePasses", "requires a network-off sandbox")
	// With one, the rule's go test runs inside the wrapper.
	seen := filepath.Join(t.TempDir(), "wrapped")
	wrap := filepath.Join(t.TempDir(), "wrap.sh")
	ruleFile(t, wrap, "#!/bin/sh\n: > '"+seen+"'\nexec \"$@\"\n")
	if err := os.Chmod(wrap, 0o755); err != nil {
		t.Fatal(err)
	}
	networkOffWrapperFn = func() ([]string, bool, string) { return []string{wrap}, true, "" }
	f = newRuleFix(t, map[string]string{"DR-rule-fixture-one.md": ruleRecordOne}, table)
	code, out, ev = f.run(t)
	if code != verifyrunExitPass || !f.ran("TestRulePasses") || !strings.Contains(ev, "| pass exit=0 sandbox=unshare register=") {
		t.Fatalf("a check:ci rule row under the sandbox: exit %d\n%s\n%s", code, out, ev)
	}
	if _, err := os.Stat(seen); err != nil {
		t.Fatal("the check:ci rule's go test did not run inside the network-off wrapper")
	}
}
