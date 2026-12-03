package main

// How the notice ratchet names a row and decides a brief's standing: which "#"
// cell a finding belongs to, which base the closed-at-base lookup reads, and
// which briefs count as compared.

import (
	"context"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/gitquiet/goquiet"
)

// regression: #4273
func TestTaggedRowCellIsNewRow(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "docs", "streams", "demo")
	mustMkdirAll(t, dir)
	rel := "docs/streams/demo/brief-01-a.md"
	body := strings.Replace(noticeFixtureBrief("01", "a", false), "| 1 |", "| 1 [trivially-green] |", 1)
	body = strings.Replace(body, "| 2 |", "| 2 [trivially-green] |", 1)
	body = strings.Replace(body, "f.txt", "/tmp/f.txt", 1)
	if strings.Count(body, "[trivially-green] |") != 2 {
		t.Fatalf("fixture rows were not tagged:\n%s", body)
	}
	if err := os.WriteFile(filepath.Join(root, rel), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	streams := []*Stream{{Name: "demo", Dir: dir}}
	_, strength := unfailableRowAudit(streams, nil, true, true)
	emitters := map[string][]string{
		"row audit":   strength,
		"portability": verifyPortabilityNotices(streams),
	}
	// The base carries a trivially-green finding on the PLAIN rows 1 and 2.
	base := []string{
		rowNotice(ratchetBaseRoot, rel, "1", ruleTriviallyGreen, "x"),
		rowNotice(ratchetBaseRoot, rel, "2", ruleTriviallyGreen, "x"),
	}
	for name, notices := range emitters {
		var head []string
		for _, n := range notices {
			if !strings.Contains(n, "Verify row ") {
				continue
			}
			head = append(head, n)
			f, ok := parseLintNotice(n, root)
			if !ok || f.row == "1" || f.row == "2" || f.rule == ruleTriviallyGreen && !strings.Contains(n, "] ["+ruleTriviallyGreen+"] ") {
				t.Errorf("%s: the cell's tag was read as the finding's: row=%q rule=%q ok=%v line=%s", name, f.row, f.rule, ok, n)
			}
			if got := noticeRuleOf(n); got != f.rule {
				t.Errorf("%s: report files the line under %q, the ratchet under %q: %s", name, got, f.rule, n)
			}
		}
		if len(head) == 0 {
			t.Fatalf("%s: the fixture tripped no row finding", name)
		}
		res := evaluateNoticeRatchet(head, base, root, ratchetBaseRoot, map[string]string{rel: rel})
		if res.carried != 0 || len(res.introduced) == 0 {
			t.Errorf("%s: a new finding on a tagged row was carried: %+v", name, res)
		}
	}
}

// rawCellRenders counts the places a file puts a row's raw "#" cell next to the
// words "Verify row", where the notice classifiers would read it.
func rawCellRenders(f *ast.File) (hits []token.Pos) {
	isLead := func(e ast.Expr) bool {
		if b, ok := e.(*ast.BinaryExpr); ok {
			e = b.Y
		}
		l, ok := e.(*ast.BasicLit)
		if !ok || l.Kind != token.STRING {
			return false
		}
		s, err := strconv.Unquote(l.Value)
		return err == nil && (strings.HasSuffix(s, "Verify row ") || strings.Contains(s, "Verify row %"))
	}
	isRaw := func(e ast.Expr) bool {
		s, ok := e.(*ast.SelectorExpr)
		return ok && s.Sel.Name == "Num"
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.BinaryExpr:
			if isLead(x.X) && isRaw(x.Y) {
				hits = append(hits, x.Pos())
			}
		case *ast.CallExpr:
			lead := false
			for _, a := range x.Args {
				if lead && isRaw(a) {
					hits = append(hits, a.Pos())
				}
				lead = lead || isLead(a)
			}
		}
		return true
	})
	return hits
}

// regression: #4273
func TestRowCellOneRenderer(t *testing.T) {
	fset := token.NewFileSet()
	plant, err := parser.ParseFile(fset, "plant.go", "package p\nfunc planted(p string, r row) {\n"+
		"\t_ = \"Verify row \" + r.Num\n\t_ = fmt.Sprintf(\"%s: Verify row %s [x] y\", p, r.Num)\n}\n", 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(rawCellRenders(plant)); got != 2 {
		t.Fatalf("the scan must see both planted shapes, saw %d", got)
	}
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("no sources to scan: %v", err)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range rawCellRenders(f) {
			t.Errorf("%s: raw \"#\" cell in a Verify-row line; render it with verifyRowCell", fset.Position(p))
		}
	}
}

// regression: #4273
func TestFailedLookupNotHistorical(t *testing.T) {
	root := noticeFixtureRoot(t)
	withBase(t, false)
	resetNoticeReportState(t)
	lintJSONMode = true
	_, out, _ := lintFixture(t, root)
	var rep noticeReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out)
	}
	if rep.Totals.Historical != 0 {
		t.Errorf("an unresolved base must make nothing historical, got %d", rep.Totals.Historical)
	}
	for _, f := range rep.Actionable {
		if f.Path == "demo/brief-02-predone.md" && f.Status != "closed-base-unknown" {
			t.Errorf("standing claimed without a base: %s", f.Status)
		}
	}
}

// standingRepo is a one-stream git repository whose brief 02 row has the given
// status, committed, with origin/main at that commit.
func standingRepo(t *testing.T, status string) (root, briefDir string) {
	t.Helper()
	root = t.TempDir()
	briefDir = filepath.Join(root, "docs", "streams", "demo")
	mustMkdirAll(t, briefDir)
	standingBoard(t, briefDir, status)
	dhWrite(t, root, map[string]string{"docs/streams/demo/brief-02-old.md": noticeFixtureBrief("02", "old", false)})
	gitRun(t, root, "init", "-q")
	standingCommit(t, root, "base")
	gitRun(t, root, "update-ref", remoteMainRef, "HEAD")
	return root, briefDir
}

func standingBoard(t *testing.T, briefDir, status string) {
	t.Helper()
	stamp := "—"
	if status == "done" {
		stamp = "2026-09-23 human:fixture"
	}
	readme := "---\nstream: demo\nstatus: active\npriority: P2\ntrack: platform\n---\n\n# demo\n\n" +
		"| # | Brief | Wave | Effort | Status | Verified | Reviewed |\n|---|-------|------|--------|--------|----------|----------|\n" +
		"| 02 | [Old](./brief-02-old.md) | 0 | S | " + status + " | " + stamp + " | " + stamp + " |\n"
	if err := os.WriteFile(filepath.Join(briefDir, "README.md"), []byte(readme), 0o644); err != nil {
		t.Fatal(err)
	}
}

func standingCommit(t *testing.T, root, msg string) {
	t.Helper()
	gitRun(t, root, "add", "-A")
	gitRun(t, root, "commit", "-q", "-m", msg)
}

// standingOf lints root and returns, per brief file, how many findings were
// historical and how many stayed actionable.
func standingOf(t *testing.T, root string) (historical, actionable map[string]int) {
	t.Helper()
	resetNoticeReportState(t)
	lintJSONMode = true
	_, out, stderr := lintFixture(t, root)
	var rep noticeReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("not JSON: %v\n%s\n%s", err, out, stderr)
	}
	historical, actionable = map[string]int{}, map[string]int{}
	for _, f := range rep.Historical {
		historical[f.Path]++
	}
	for _, f := range rep.Actionable {
		actionable[f.Path]++
	}
	return historical, actionable
}

// regression: #4273
func TestReusedNumberNotHistorical(t *testing.T) {
	t.Run("added_beside_closed", func(t *testing.T) {
		root, _ := standingRepo(t, "done")
		dhWrite(t, root, map[string]string{"docs/streams/demo/brief-02-new.md": noticeFixtureBrief("02", "new", false)})
		hist, act := standingOf(t, root)
		if hist["demo/brief-02-new.md"] != 0 || act["demo/brief-02-new.md"] == 0 {
			t.Errorf("an added brief reusing a closed number is not history: historical=%v actionable=%v", hist, act)
		}
		if hist["demo/brief-02-old.md"] == 0 {
			t.Errorf("the closed brief itself stays historical: %v", hist)
		}
	})
	t.Run("renamed_stays", func(t *testing.T) {
		root, _ := standingRepo(t, "done")
		gitRun(t, root, "mv", "docs/streams/demo/brief-02-old.md", "docs/streams/demo/brief-02-renamed.md")
		hist, _ := standingOf(t, root)
		if hist["demo/brief-02-renamed.md"] == 0 {
			t.Errorf("a renamed closed brief is the same record: %v", hist)
		}
	})
}

// One run reads one base commit: the inner lints and the parent get the same
// one even if the ref moves while the run is going.
//
// regression: #4273
func TestDiffBaseResolvedOnce(t *testing.T) {
	stub := filepath.Join(t.TempDir(), "lint")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\nprintf 'NOTICE: %s\\n' \"$*\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	old := diffLintExeFn
	t.Cleanup(func() { diffLintExeFn = old })
	diffLintExeFn = func() (string, error) { return stub, nil }

	root, _ := standingRepo(t, "todo")
	gitRun(t, root, "branch", "rel")
	if err := os.WriteFile(filepath.Join(root, "later.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	standingCommit(t, root, "later")

	cfg := diffLintProductionConfig(root, "refs/heads/rel", nil, "", "")
	recordBaseOf := func(run func(string, []string, string, string) ([]string, []string, error)) string {
		_, notices, err := run(root, nil, "", "")
		if err != nil || len(notices) != 1 {
			t.Fatalf("stub lint: %v %q", err, notices)
		}
		_, after, ok := strings.Cut(notices[0], "--record-base ")
		if !ok || len(strings.Fields(after)) == 0 {
			t.Fatalf("no --record-base in %q", notices[0])
		}
		return strings.Fields(after)[0]
	}
	head := recordBaseOf(cfg.lintRunner)
	gitRun(t, root, "update-ref", "refs/heads/rel", "HEAD")
	parent, _, err := cfg.resolveBase(root, "refs/heads/rel")
	if err != nil {
		t.Fatal(err)
	}
	base := recordBaseOf(cfg.baseLintRunner)
	if !isObjectID(head) || parent != head || base != head {
		t.Errorf("one run read more than one base: head lint %s, parent %s, base lint %s", head, parent, base)
	}
}

// The parent runs in this process with its production wiring; only the inner
// lint is a built binary.
//
// regression: #4273
func TestRecordLookupFollowsDiffBase(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "statusgen")
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	if out, err := goquiet.Cmd(exec.CommandContext(ctx, "go", "build", "-o", bin, ".")).CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	old := diffLintExeFn
	t.Cleanup(func() { diffLintExeFn = old })
	diffLintExeFn = func() (string, error) { return bin, nil }
	resetNoticeReportState(t)

	// rel: brief 02 open. origin/main: closed. HEAD: adds a row to the brief.
	root, briefDir := standingRepo(t, "todo")
	gitRun(t, root, "branch", "rel")
	standingBoard(t, briefDir, "done")
	standingCommit(t, root, "close")
	gitRun(t, root, "update-ref", remoteMainRef, "HEAD")
	brief := filepath.Join(briefDir, "brief-02-old.md")
	raw, err := os.ReadFile(brief)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(raw), "\n## Evidence", "| 3 | `go test ./y/... -run TestFixtureAdded` | PASS |\n\n## Evidence", 1)
	if err := os.WriteFile(brief, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	standingCommit(t, root, "add a row")

	run := func(ref string) diffLintResult {
		res, err := runDiffLintOne(diffLintProductionConfig(root, ref, nil, "", ""))
		if err != nil {
			t.Fatal(err)
		}
		if res.couldNotCheck != "" || res.ratchetUnavailable != "" {
			t.Fatalf("%s: could not check: %s %s", ref, res.couldNotCheck, res.ratchetUnavailable)
		}
		return res
	}
	rel := run("refs/heads/rel")
	if joined := strings.Join(rel.ratchetIntroduced, "\n"); !strings.Contains(joined, "Verify row 3 ") {
		t.Errorf("open at the --diff-base: the new row must be compared, introduced=%q", joined)
	}
	if rel.ratchetExamined != 1 {
		t.Errorf("open at the --diff-base: want 1 compared brief, got %d", rel.ratchetExamined)
	}
	closed := run(remoteMainRef)
	if closed.ratchetExamined != 0 {
		t.Errorf("closed at the base: the brief is not compared, summary counts %d", closed.ratchetExamined)
	}
}
