package main

// Issue #1805 — `statusgen verifyrun` executed the FIRST code span of a prose
// Command cell, so a row whose prose mentions a token (a function, a file, a
// namespace, a label) ahead of the command ran the mention: exit 127, and the
// check the row describes was never witnessed.
//
// These tests pin both halves of the fix:
//
//   - the explicit `cmd:` marker, which briefdoc.VerifyCommand (and so verifyrun, the
//     check:ci re-execution lane, newbrief and the row lint) prefers over the
//     first span;
//   - the `prose-led-command` lint NOTICE, which flags the #1805 shapes and
//     leaves ordinary command-first rows alone.
//
// Deliberately written against functions that existed BEFORE the fix
// (briefVerifyRows, rowFindings, checkWitnesses, runTranscribeVerdict) and
// against rule tags as string literals, so the pre-fix tree compiles and these
// tests fail on their assertions — the fail-first run the PR body quotes.
//
// The class guard (TestVerifyCommandLiftHasOneChokePoint) is the other half:
// it fails when any new site lifts a command out of a cell with briefdoc.CodeSpan
// directly, instead of through briefdoc.VerifyCommand. Its mutation spec is
// verifyrun-cmdmarker-mutations.json.

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/briefdoc"
)

const proseLedRule = "prose-led-command"

func verifyTable(rows ...string) string {
	return "| # | Command | Expect |\n|---|---------|--------|\n" + strings.Join(rows, "\n") + "\n"
}

// TestVerifyRunPrefersCmdMarker — the marked span is the command, wherever it
// sits in the cell, and however many mentions precede it.
func TestVerifyRunPrefersCmdMarker(t *testing.T) {
	cases := []struct{ name, cell, want string }{
		{"mention-led prose (desk-tools/18 r11 shape)",
			"In `PublicRepoGate` (`tools/desk/internal/deskkit/repovis.go`) change `if a {` to `if true {`, then `cmd: cd tools/desk && go test ./internal/deskkit/ -count=1`; restore",
			"cd tools/desk && go test ./internal/deskkit/ -count=1"},
		{"marker as the first span", "`cmd: go test ./x -run '^TestY$' -count=1` (post apply)", "go test ./x -run '^TestY$' -count=1"},
		{"no space after the marker", "see `x.go`: `cmd:true`", "true"},
		{"double-backtick fence", "the `Foo` path: ``cmd: echo `date` >/dev/null``", "echo `date` >/dev/null"},
		{"escaped pipe survives", "In `Foo`: `cmd: grep -c x f \\| head -1`", "grep -c x f \\| head -1"},
		{"first marker wins", "`cmd: true` or else `cmd: false`", "true"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rows := briefVerifyRows(verifyTable("| 1 | " + c.cell + " | exit 0 |"))
			if len(rows) != 1 {
				t.Fatalf("want 1 row, got %d", len(rows))
			}
			if rows[0].Command != c.want {
				t.Errorf("lifted command = %q, want the marked span %q", rows[0].Command, c.want)
			}
		})
	}
}

// TestVerifyRunNoMarkerUnchanged keeps the first span for unambiguous
// cells without a marker. TestRefusedCommandLint covers ambiguous cells.
// This also pins that neither a
// GitHub Actions `run:` quotation nor a bare `cmd:` mention is a marker.
func TestVerifyRunNoMarkerUnchanged(t *testing.T) {
	cases := []struct{ name, cell, want string }{
		{"one span", "`go test ./...`", "go test ./..."},
		{"span then parenthetical", "`make test` (post out-of-repo apply)", "make test"},
		{"prose then command", "desk-tools loop includes both: `grep -oE -e a -e b f \\| sort -u \\| wc -l`", "grep -oE -e a -e b f \\| sort -u \\| wc -l"},
		{"mention-led, unmarked, keeps legacy lift", "In `PublicRepoGate` change it, then `go test ./x`", "PublicRepoGate"},
		{"no code span at all", "go test ./...", "go test ./..."},
		{"a `run:` workflow quotation is not a marker", "a planted `run: echo hi` line, then `grep -c run f`", ""},
		{"a bare `cmd:` mention is not a marker", "the `cmd:` marker is optional: `true`", "cmd:"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rows := briefVerifyRows(verifyTable("| 1 | " + c.cell + " | exit 0 |"))
			if len(rows) != 1 {
				t.Fatalf("want 1 row, got %d", len(rows))
			}
			if rows[0].Command != c.want {
				t.Errorf("lifted command = %q, want the legacy first-span lift %q", rows[0].Command, c.want)
			}
			if got := briefdoc.CodeSpan(c.cell); c.want != "" && got != c.want {
				t.Errorf("fixture drift: briefdoc.CodeSpan(%q) = %q, want %q", c.cell, got, c.want)
			}
		})
	}
}

// TestCheckWitnessesMarkedRowRoundTrips — a witness verifyrun writes for a
// marked row records the lifted command, and --check matches it back to the
// row (so a marked row can reach `pass`, not a perpetual stale mismatch).
func TestCheckWitnessesMarkedRowRoundTrips(t *testing.T) {
	verify := verifyTable("| 1 | In `PublicRepoGate` run `cmd: go test ./x -count=1` | exit 0 |")
	rows := briefVerifyRows(verify)
	w := witness{ID: "1", Command: rows[0].Command, State: statePass, Exit: 0, OutHash: "0123456789ab",
		Date: "2026-09-27", Runner: "human:alex", Tree: "0123456789ab"}
	evidence := witnessHeader + "\n" + w.row() + "\n"
	fs := checkWitnesses(verify, evidence)
	if len(fs) != 1 || fs[0].State != statePass {
		t.Fatalf("marked row + its own witness must check pass, got %+v", fs)
	}
	if !strings.Contains(w.row(), "| `go test ./x -count=1` |") {
		t.Errorf("witness must record the lifted command, got %s", w.row())
	}
}

// TestCheckWitnessesProseLedPassIsNotPass — #1808 review A2. A pass witness an
// older binary recorded on a row now flagged prose-led measured the mention, not
// a check; --check must not audit it as pass. A fail witness is left as recorded.
func TestCheckWitnessesProseLedPassIsNotPass(t *testing.T) {
	verify := verifyTable("| 1 | `true` then run `go test ./nonexistent-pkg-1808 -count=1` | exit 0 |")
	rows := briefVerifyRows(verify)
	if len(rows) != 1 || rows[0].ProseLed == "" {
		t.Fatalf("fixture drift: the row must be flagged prose-led, got %+v", rows)
	}
	for _, c := range []struct{ state, want string }{{statePass, stateCouldNotRun}, {stateFail, stateFail}} {
		w := witness{ID: "1", Command: rows[0].Command, State: c.state, Exit: 0, OutHash: "0123456789ab",
			Date: "2026-09-27", Runner: "human:alex", Tree: "0123456789ab"}
		fs := checkWitnesses(verify, witnessHeader+"\n"+w.row()+"\n")
		if len(fs) != 1 || fs[0].State != c.want {
			t.Errorf("prose-led row with a %s witness must check %s, got %+v", c.state, c.want, fs)
		}
	}
}

func hasRule(fs []rowFinding, rule string) bool {
	for _, f := range fs {
		if f.rule == rule {
			return true
		}
	}
	return false
}

// TestProseLedCommandLintFlagsIssueShapes — every #1805 shape (the cells are
// the reported rows' shapes, trimmed) raises the NOTICE.
func TestProseLedCommandLintFlagsIssueShapes(t *testing.T) {
	cases := []struct{ name, cell string }{
		{"desk-tools/18 r11 — function name first",
			"**Mutation demonstration.** In `PublicRepoGate` (`tools/desk/internal/deskkit/repovis.go`) change `if a {` to `if true {` — then `cd tools/desk && go test ./internal/deskkit/ -count=1`; restore"},
		{"windows-port/01 r2 — extension first",
			"The two assets carry `.exe`: `grep -c 'x-amd64[.]exe' .github/workflows/release.yml`"},
		{"windows-port/01 r5 — stream/NN reference first",
			"**Dereferencing** (proves `windows-port/00`'s split landed): `cd statusgen && GOOS=windows go build -o /tmp/x.exe .`"},
		{"forge-neutral/13 r15 — camelCase function first",
			"In `runSupersededLane` (`tools/desk/cmd/deskclose/superseded.go`) disable the check — then `cd tools/desk && go test ./cmd/deskclose/... -count=1`; restore"},
		{"forge-neutral/14 r12 — lone word first, command later",
			"In the resolver, make it fall through to the `release-runner` path — then `cd tools/desk && go test ./cmd/deskrun/... -count=1`; restore"},
		{"forge-neutral/19 r3 — owner/repo first",
			"**FIXTURE REPO ONLY — never `example-org/tracker`.** On a throwaway fixture repo attempt `gh api repos/o/r/pulls/1/merge -X PUT`"},
		{"forge-neutral/19 r4 — owner/repo first, prose only",
			"**FIXTURE REPO ONLY — never `example-org/tracker`.** Same fixture, stub now posting `success`"},
		{"a .go file first", "Edit `repovis.go` then `go test ./...`"},
		{"a .go file first, no later command span", "Edit `repovis.go` and restore it"},
		{"a call-shaped identifier", "Break `check()` then `go test ./...`"},
		{"a bare `cmd:` mention ahead of the command", "`cmd:` `go test ./c`"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if fs := rowFindings(c.cell, "exit 0"); !hasRule(fs, proseLedRule) {
				t.Errorf("want a %s NOTICE for %q, got %+v", proseLedRule, c.cell, fs)
			}
		})
	}
}

// TestProseLedCommandLintSparesCommandRows — ordinary command-first rows, a
// single-span cell, and a marked row are NOT flagged.
func TestProseLedCommandLintSparesCommandRows(t *testing.T) {
	cases := []struct{ name, cell string }{
		{"one span", "`go test ./... -count=1`"},
		{"one bare-word span", "`make`"},
		{"one path span", "`docs/streams/x/verify.d/check.sh`"},
		{"one identifier-shaped span alone", "`PublicRepoGate`"},
		{"command then parenthetical", "`go test ./...` (post out-of-repo apply)"},
		{"prose then a real command", "desk-tools loop includes both: `grep -oE -e a -e b f \\| sort -u \\| wc -l`"},
		{"prose-led lone word, no later command", "run `make` from the root"},
		{"relative script in prose", "Run `./scripts/check.sh` from the root"},
		{"script path in prose", "Run `scripts/check.sh` from the root"},
		{"marked row with a mention first", "In `PublicRepoGate` change it, then `cmd: cd tools/desk && go test ./internal/deskkit/ -count=1`"},
		{"no code span", "go test ./..."},
		{"multi-word first span", "Build: `cd statusgen && go build .` then `file x`"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if fs := rowFindings(c.cell, "exit 0"); hasRule(fs, proseLedRule) {
				t.Errorf("an ordinary row must not raise %s: %q → %+v", proseLedRule, c.cell, fs)
			}
		})
	}
}

// TestCmdMarkerAmbiguousLint — two markers in one cell is its own NOTICE.
func TestCmdMarkerAmbiguousLint(t *testing.T) {
	if fs := rowFindings("`cmd: true` then `cmd: false`", "exit 0"); !hasRule(fs, "cmd-marker-ambiguous") {
		t.Errorf("two `cmd:` spans must raise cmd-marker-ambiguous, got %+v", fs)
	}
	if fs := rowFindings("`cmd: true`", "exit 0"); hasRule(fs, "cmd-marker-ambiguous") {
		t.Errorf("one `cmd:` span must not raise cmd-marker-ambiguous, got %+v", fs)
	}
}

// TestProseLedCommandLintReachesLintOutput — the rule is wired into the lint's
// NOTICE stream (unfailableRowNotices), not only into rowFindings.
func TestProseLedCommandLintReachesLintOutput(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "docs", "streams", "demo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	brief := "---\nbrief: demo/01\ntitle: Demo\nwave: 0\ndepends: []\nunblocks: []\neffort: S\ngate: model\n" +
		"risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}\nissues: []\nschema: brief-v1\n" +
		"authored: 2026-09-27 by fixture\nsources: [\"fixture\"]\n---\n\n# Demo\n\n## Verify\n" +
		verifyTable("| 1 | In `PublicRepoGate` change it, then `go test ./x` | exit 0 |") +
		"\n## Evidence\n\n## Review\nGate: model.\n"
	path := filepath.Join(dir, "brief-01-demo.md")
	if err := os.WriteFile(path, []byte(brief), 0o644); err != nil {
		t.Fatal(err)
	}
	// An OPEN brief gets the per-row notice, naming the row.
	open := &Stream{Name: "demo", Root: root, Dir: dir, Briefs: []Brief{{Num: "01", Status: "todo"}}}
	var hit bool
	for _, n := range unfailableRowNotices([]*Stream{open}) {
		if strings.Contains(n, "["+proseLedRule+"]") && strings.Contains(n, "Verify row 1") {
			hit = true
		}
	}
	if !hit {
		t.Errorf("a prose-led row in an open brief must surface as a per-row [%s] NOTICE, got %v", proseLedRule, unfailableRowNotices([]*Stream{open}))
	}
	// A CLOSED brief is not rewritten, but its row is still recorded: one per-row
	// line, no private aggregate (statusgen/28 — the shared reporter owns the
	// historical totals).
	closed := &Stream{Name: "demo", Root: root, Dir: dir, Briefs: []Brief{{Num: "01", Status: "done"}}}
	var perRow int
	for _, n := range unfailableRowNotices([]*Stream{closed}) {
		if !strings.Contains(n, "["+proseLedRule+"]") {
			continue
		}
		if strings.Contains(n, "Verify row 1") {
			perRow++
		}
		if strings.Contains(n, "closed brief(s)") {
			t.Errorf("a closed brief's prose-led row must not collapse into a private aggregate, got %q", n)
		}
	}
	if perRow != 1 {
		t.Errorf("a closed brief's prose-led row must keep its per-row [%s] NOTICE (perRow=%d), got %v", proseLedRule, perRow, unfailableRowNotices([]*Stream{closed}))
	}
}

// TestTranscribeVerdictCheckCIReexecutesLiftedCommand — the check:ci
// re-execution lane hands the runner the LIFTED command, never the raw cell.
// The raw cell of a backticked row is "`true`", which a shell reads as command
// substitution: it runs `true`, then runs its (empty) OUTPUT as the command.
func TestTranscribeVerdictCheckCIReexecutesLiftedCommand(t *testing.T) {
	for _, c := range []struct{ name, cell string }{
		{"backticked row", "`true`"},
		{"marked prose row", "Re-run the gate in `Foo`: `cmd: true`"},
	} {
		t.Run(c.name, func(t *testing.T) {
			scanWithRoster(t, verdictRoster())
			key := verdictTestKey(t)
			root := verdictBaseRepo(t, r6Armed)
			rel := writeVerdictBrief(t, root, "01", "model", false)
			abs := filepath.Join(root, rel)
			b, err := os.ReadFile(abs)
			if err != nil {
				t.Fatal(err)
			}
			nb := strings.Replace(string(b), "| 1 | check:ci | true | exit 0 |", "| 1 | check:ci | "+c.cell+" | exit 0 |", 1)
			if nb == string(b) {
				t.Fatal("fixture drift: the check:ci row was not found to rewrite")
			}
			if err := os.WriteFile(abs, []byte(nb), 0o644); err != nil {
				t.Fatal(err)
			}
			body := signVerdictBody(t, key, okPayload(okEntry(rel, "| 1 | check:ci | true | 0 | PASS | 2026-09-27 | verifier |")))
			list := fixtureLister(map[string][]ghIssue{verdictTestRepo: {{Number: 611}}}, "")
			resolve := fixtureVerdictResolver(map[string]verdictIssue{verdictTestRepo + "#611": {Author: verifierIdent, Body: body}})
			var got []string
			rec := func(_ string, command string) checkCIResult {
				got = append(got, command)
				return checkCIResult{Passed: true, Reason: "exit 0"}
			}
			out := captureRun(t, func() int {
				return runTranscribeVerdict(root, true, "", list, resolve, rec, noHealthHold, blessR6Resolver)
			})
			if len(got) != 1 || got[0] != "true" {
				t.Errorf("check:ci runner must receive the lifted command %q, got %q\n%s", "true", got, out.log)
			}
		})
	}
}

// TestTranscribeVerdictRefusesProseLedCheckCI — #1808 review CR-1808-3. verifyrun
// never executes a prose-led row (its lifted first span is a mention), so the
// transcribe-verdict re-execution must not either: re-running the mention can
// exit 0 (`true`, `gh`) and turn a verdict the gate should refuse into a PASS.
// The row is refused under clause-6 WITHOUT reaching the runner, and a `cmd:`
// marker still clears it (the marked command is what runs).
func TestTranscribeVerdictRefusesProseLedCheckCI(t *testing.T) {
	for _, c := range []struct {
		name, cell string
		wantRun    []string
	}{
		{"prose-led row is refused unrun", "`true` then run `go test ./nonexistent-pkg-1808 -count=1`", nil},
		{"reviewer repro cell", "Check `true` first, then run `go test ./nonexistent -count=1`", nil},
		{"marked row still re-executes", "`true` then run `cmd: go test ./nonexistent-pkg-1808 -count=1`", []string{"go test ./nonexistent-pkg-1808 -count=1"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			scanWithRoster(t, verdictRoster())
			key := verdictTestKey(t)
			root := verdictBaseRepo(t, r6Armed)
			rel := writeVerdictBrief(t, root, "01", "model", false)
			abs := filepath.Join(root, rel)
			b, err := os.ReadFile(abs)
			if err != nil {
				t.Fatal(err)
			}
			nb := strings.Replace(string(b), "| 1 | check:ci | true | exit 0 |", "| 1 | check:ci | "+c.cell+" | exit 0 |", 1)
			if nb == string(b) {
				t.Fatal("fixture drift: the check:ci row was not found to rewrite")
			}
			if err := os.WriteFile(abs, []byte(nb), 0o644); err != nil {
				t.Fatal(err)
			}
			body := signVerdictBody(t, key, okPayload(okEntry(rel, "| 1 | check:ci | true | 0 | PASS | 2026-09-30 | verifier |")))
			list := fixtureLister(map[string][]ghIssue{verdictTestRepo: {{Number: 612}}}, "")
			resolve := fixtureVerdictResolver(map[string]verdictIssue{verdictTestRepo + "#612": {Author: verifierIdent, Body: body}})
			var got []string
			rec := func(_ string, command string) checkCIResult {
				got = append(got, command)
				return checkCIResult{Passed: true, Reason: "exit 0"}
			}
			out := captureRun(t, func() int {
				return runTranscribeVerdict(root, true, "", list, resolve, rec, noHealthHold, blessR6Resolver)
			})
			if strings.Join(got, "\n") != strings.Join(c.wantRun, "\n") {
				t.Errorf("check:ci runner calls = %q, want %q\n%s", got, c.wantRun, out.log)
			}
			refused := strings.Contains(out.log, "REFUSE "+verdictTestRepo+"#612 — clause-6 (check:ci)")
			if c.wantRun == nil && (!refused || !strings.Contains(out.log, ruleProseLedCommand)) {
				t.Errorf("a prose-led check:ci row must be REFUSED under clause-6 naming %s; log:\n%s", ruleProseLedCommand, out.log)
			}
			if c.wantRun == nil && strings.Contains(out.log, "CONSUME") {
				t.Errorf("a prose-led check:ci verdict must not be consumed:\n%s", out.log)
			}
			if c.wantRun != nil && refused {
				t.Errorf("a marked row must not be refused:\n%s", out.log)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Class guard — one choke point for lifting a Verify command
// ---------------------------------------------------------------------------

// liftPrimitiveAllowList is, per span-scanning primitive, every non-test
// function permitted to call it. briefdoc.VerifyCommand is THE Verify-cell lift; every
// other entry reads spans for a purpose that is not "the command to run": a
// witness row's own Command cell, the lint's JUDGEMENT of a cell (never the
// text it then lints), or the marker scan itself. A new entry needs the same
// justification — a site that lifts a Verify command must call briefdoc.VerifyCommand.
//
// rowFindings is deliberately NOT on any list (#1808 review, CR-1808-1): it
// lints whatever briefdoc.VerifyCommand returns, and the NOTICE text names the span
// briefdoc.ProseLedCommandWhy hands back, so it never calls a primitive itself. A
// function-keyed allow-list cannot tell a message-text call from a lift inside
// one function, so the lint function must hold no call at all.
var liftPrimitiveAllowList = map[string]map[string]string{
	"CodeSpan": {
		"witnessRowCommand": "reads a WITNESS row's Command cell, which verifyrun wrote as exactly one span",
	},
	"CodeSpans": {},
	"RenderedCodeSpans": {
		"transitionContext": "judges unique visible span and unchanged context; the executable Command remains briefdoc.VerifyCommand output",
	},
}

// primitiveCallers parses every non-test .go file in dir and returns, per
// primitive name in allow, "file:func" for each function body that calls it.
func primitiveCallers(t *testing.T, dir string, allow map[string]map[string]string) map[string][]string {
	t.Helper()
	fset := token.NewFileSet()
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]string{}
	for _, e := range ents {
		n := e.Name()
		if e.IsDir() || !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, n), nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", n, err)
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(nd ast.Node) bool {
				call, ok := nd.(*ast.CallExpr)
				if !ok {
					return true
				}
				// The span primitives live in briefdoc (tool-refactoring/03): a
				// call is a briefdoc.<Name> selector. A local identifier of the
				// same name is not the primitive.
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
					if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "briefdoc" {
						if _, watched := allow[sel.Sel.Name]; watched {
							out[sel.Sel.Name] = append(out[sel.Sel.Name], n+":"+fn.Name.Name)
						}
					}
				}
				return true
			})
		}
	}
	for k := range out {
		sort.Strings(out[k])
	}
	return out
}

// TestVerifyCommandLiftHasOneChokePoint — the #1805 CLASS guard: "a site lifts
// the command out of a Verify Command cell by a rule other than briefdoc.VerifyCommand's"
// (the verifyrun first-span lift was one; the check:ci re-execution lane handing
// the RAW cell to the shell was a second). Any caller of a span-scanning
// primitive outside its allow-list fails here, naming the site. The positive
// controls prove the walker still sees calls, so a broken matcher cannot report
// clean.
func TestVerifyCommandLiftHasOneChokePoint(t *testing.T) {
	callers := primitiveCallers(t, ".", liftPrimitiveAllowList)
	for prim, sites := range callers {
		for _, c := range sites {
			fn := c[strings.Index(c, ":")+1:]
			if _, ok := liftPrimitiveAllowList[prim][fn]; !ok {
				t.Errorf("%s calls %s directly — lift a Verify command through briefdoc.VerifyCommand (the #1805 choke point), or add the site to liftPrimitiveAllowList with the reason it is not a Verify-command lift", c, prim)
			}
		}
	}
	// Positive controls: the choke point and the marker scan must be visible.
	for prim, fn := range map[string]string{"CodeSpan": "witnessRowCommand", "RenderedCodeSpans": "transitionContext"} {
		seen := false
		for _, c := range callers[prim] {
			if strings.HasSuffix(c, ":"+fn) {
				seen = true
			}
		}
		if !seen {
			t.Errorf("positive control: the walker no longer sees %s's %s call (callers: %v) — the guard is blind", fn, prim, callers[prim])
		}
	}
}

// ---------------------------------------------------------------------------
// #1808 review — the marker must agree with the rendered table
// ---------------------------------------------------------------------------

type cmdMarkerVector struct {
	Name    string  `json:"name"`
	Cell    string  `json:"cell"`
	Marked  *string `json:"marked"`
	Refused bool    `json:"refused"`
}

// loadCmdMarkerVectors reads the vector table tools/desk's executors are held
// to as well (tools/desk/internal/verifycmd reads the same file).
func loadCmdMarkerVectors(t *testing.T) []cmdMarkerVector {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "cmd-marker-vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Vectors []cmdMarkerVector `json:"vectors"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Vectors) < 10 {
		t.Fatalf("positive control: only %d vectors loaded", len(doc.Vectors))
	}
	return doc.Vectors
}

// TestCmdMarkerSharedVectors — statusgen's marker scan and lift satisfy the
// shared table: the honoured marker, visible first span, or refusal.
func TestCmdMarkerSharedVectors(t *testing.T) {
	for _, v := range loadCmdMarkerVectors(t) {
		t.Run(v.Name, func(t *testing.T) {
			m := briefdoc.MarkedCommands(v.Cell)
			switch {
			case v.Marked == nil && len(m) != 0:
				t.Errorf("briefdoc.MarkedCommands(%q) = %q, want no honoured marker", v.Cell, m)
			case v.Marked != nil && (len(m) == 0 || m[0] != *v.Marked):
				t.Errorf("briefdoc.MarkedCommands(%q) = %q, want first %q", v.Cell, m, *v.Marked)
			}
			want := briefdoc.CodeSpan(v.Cell)
			if v.Marked != nil {
				want = *v.Marked
			}
			if v.Refused {
				want = ""
			}
			if got := briefdoc.VerifyCommand(v.Cell); got != want {
				t.Errorf("briefdoc.VerifyCommand(%q) = %q, want %q", v.Cell, got, want)
			}
		})
	}
}

// sr1808Probes are the security review's probe cells: a visible, failing,
// command-shaped first span, then a `cmd: true` the rendered table either
// shows as prose-adjacent code (probe 0) or does not show as code at all.
var sr1808Probes = []string{
	"`go test ./nonexistent-pkg-1808 -count=1` (see `cmd: true`)",
	"`go test ./nonexistent-pkg-1808 -count=1` <!-- `cmd: true` -->",
	"`go test ./nonexistent-pkg-1808 -count=1` then \\`cmd: true #\\`",
	// rr3: GitHub renders a dollar-wrapped span as math, not code.
	"`go test ./nonexistent-pkg-1808 -count=1` $`cmd: true`$",
	"`go test ./nonexistent-pkg-1808 -count=1` $$`cmd: true`$$",
	// rr4: escaped and reference dollars still open math, an autolink runs
	// through a backtick, and strikethrough glues onto one.
	"`go test ./nonexistent-pkg-1808 -count=1` \\$`cmd: true`\\$",
	"`go test ./nonexistent-pkg-1808 -count=1` \\$\\$`cmd: true`\\$\\$",
	"`go test ./nonexistent-pkg-1808 -count=1` &#36;`cmd: true`&#36;",
	"`go test ./nonexistent-pkg-1808 -count=1` &#x24;`cmd: true`&#x24;",
	"`go test ./nonexistent-pkg-1808 -count=1` &dollar;`cmd: true`&dollar;",
	"`go test ./nonexistent-pkg-1808 -count=1` \\$`cmd: true \\phantom{;false;true }`\\$",
	"`go test ./nonexistent-pkg-1808 -count=1` https://example.com/`cmd: true`",
	"`go test ./nonexistent-pkg-1808 -count=1` www.example.com/`cmd: true`",
	"`go test ./nonexistent-pkg-1808 -count=1` ~~`cmd: true`~~",
}

// TestHiddenMarkerRefusesCell — a marker the rendered cell does not show
// as code is not honoured: verifyrun refuses the cell, and the lint
// says the marker was ignored.
// regression: #8680
func TestHiddenMarkerRefusesCell(t *testing.T) {
	for _, cell := range sr1808Probes[1:] {
		rows := briefVerifyRows(verifyTable("| 1 | " + cell + " | exit 0 |"))
		if len(rows) != 1 || rows[0].Command != "" {
			t.Errorf("hidden marker must not replace the visible span: %q lifted %+v", cell, rows)
		}
		if fs := rowFindings(cell, "exit 0"); !hasRule(fs, "cmd-marker-not-honoured") {
			t.Errorf("want a cmd-marker-not-honoured NOTICE for %q, got %+v", cell, fs)
		}
	}
	if fs := rowFindings("In `Foo` then `cmd: true`", "exit 0"); hasRule(fs, "cmd-marker-not-honoured") {
		t.Errorf("an honoured marker must not raise cmd-marker-not-honoured, got %+v", fs)
	}
}

// TestCmdMarkerOverridesLint — a visible marker behind a command-shaped first
// span is honoured (the author wrote it) but NOTICEd, so the override is never
// silent; the shape the marker exists for (mentions first) is not.
func TestCmdMarkerOverridesLint(t *testing.T) {
	if fs := rowFindings(sr1808Probes[0], "exit 0"); !hasRule(fs, "cmd-marker-overrides-command") {
		t.Errorf("want cmd-marker-overrides-command for %q, got %+v", sr1808Probes[0], fs)
	}
	for _, cell := range []string{
		"In `PublicRepoGate` (`repovis.go`) change it, then `cmd: go test ./x -count=1`",
		"`cmd: true` then `go test ./x`",
		"`cmd: true`",
	} {
		if fs := rowFindings(cell, "exit 0"); hasRule(fs, "cmd-marker-overrides-command") {
			t.Errorf("%q must not raise cmd-marker-overrides-command, got %+v", cell, fs)
		}
	}
}

// TestRowLintJudgesMarkedCommand — CR-1808-1: the row rules judge the command
// the marker names, not the first span. Each cell's marked command trips an
// existing rule that its first span (`Foo`) does not.
func TestRowLintJudgesMarkedCommand(t *testing.T) {
	for _, c := range []struct{ cell, rule string }{
		{"In `Foo` change it, then `cmd: kubectl -n <ns> get pods`", ruleMetavar},
		{"In `Foo` change it, then `cmd: go test ./x -run TestY -count=1`", ruleGoTestRunVacuous},
	} {
		if fs := rowFindings(c.cell, "exit 0"); !hasRule(fs, c.rule) {
			t.Errorf("the marked command of %q must raise %s, got %+v", c.cell, c.rule, fs)
		}
	}
}

// TestProseLedRowNotExecuted — #1808 review A1: a prose-led row is recorded
// could-not-run WITHOUT executing its first span. The fixture's mention is
// `true`, which exits 0: executed, it would record a PASS for a check that
// never ran (the `gh` shape — `gh` with no arguments also exits 0). The same
// cell with the command marked runs the marked command.
func TestProseLedRowNotExecuted(t *testing.T) {
	rows := briefVerifyRows(verifyTable(
		"| 1 | Check `true` first, then run `go test ./nonexistent -count=1` | exit 0 |",
		"| 2 | Check `x` first, then `cmd: true` | exit 0 |",
	))
	if len(rows) != 2 {
		t.Fatalf("want 2 rows, got %d", len(rows))
	}
	ws := runWitnesses(t.TempDir(), rows, "human:tester", "", "0000", "2026-09-30", 30*time.Second, false)
	if len(ws) != 2 {
		t.Fatalf("want 2 witnesses, got %d", len(ws))
	}
	if ws[0].State != stateCouldNotRun || ws[0].Exit != -1 || !strings.Contains(ws[0].Note, proseLedRule) {
		t.Errorf("a prose-led row must be could-not-run, not executed, with a %s note; got state=%s exit=%d note=%q",
			proseLedRule, ws[0].State, ws[0].Exit, ws[0].Note)
	}
	if ws[1].State != statePass || ws[1].Exit != 0 {
		t.Errorf("the marked row must execute its marked command and pass; got state=%s exit=%d note=%q",
			ws[1].State, ws[1].Exit, ws[1].Note)
	}
}

// TestCmdMarkerVacuousLint — #1808 review A3: a marked command that cannot
// fail passes whatever the tree holds; the lint NOTICEs it. A real command,
// and an unmarked cell, do not raise it.
func TestCmdMarkerVacuousLint(t *testing.T) {
	for _, cell := range []string{
		"`cmd: true`",
		"In `Foo` change it, then `cmd: exit  0`",
		"see `x.go`: `cmd::`",
		"`cmd: /usr/bin/true`",
		"`cmd: true;`",
		"`cmd: true # placeholder`",
		"`cmd: echo ok`",
		"`cmd: printf done`",
	} {
		if fs := rowFindings(cell, "exit 0"); !hasRule(fs, "cmd-marker-vacuous") {
			t.Errorf("%q must raise cmd-marker-vacuous, got %+v", cell, fs)
		}
	}
	for _, cell := range []string{
		"`cmd: go test ./x -count=1`",
		"`cmd: true && go test ./x -count=1`",
		"`true`",
		"`cmd: true; go test ./x -count=1`",
		"`cmd: echo ok | grep -q ok`",
		"`cmd: echo \"$(go test ./x -count=1)\"`",
		"`cmd: go test ./x -count=1 # the real check`",
	} {
		if fs := rowFindings(cell, "exit 0"); hasRule(fs, "cmd-marker-vacuous") {
			t.Errorf("%q must not raise cmd-marker-vacuous, got %+v", cell, fs)
		}
	}
}

// TestWitnessRowRoundTripsBacktickCommand — #1808 review A4: a marked command
// that contains backticks is written into the witness row as ONE code span that
// witnessCommandOf lifts back whole, so --check matches it to its row. A
// command with no backtick keeps the single-backtick cell byte for byte.
func TestWitnessRowRoundTripsBacktickCommand(t *testing.T) {
	for _, cmd := range []string{
		"echo `date` >/dev/null",
		"echo ``a`` b",
		"`date`",
	} {
		w := witness{ID: "1", Command: cmd, State: statePass, Exit: 0, OutHash: "0123456789ab",
			Date: "2026-09-30", Runner: "human:alex", Tree: "0123456789ab"}
		if got := witnessCommandOf(w.row()); got != cmd {
			t.Errorf("witness row for %q lifts back %q; row: %s", cmd, got, w.row())
		}
	}
	w := witness{ID: "1", Command: "go test ./x -count=1", State: statePass, Exit: 0, OutHash: "0123456789ab",
		Date: "2026-09-30", Runner: "human:alex", Tree: "0123456789ab"}
	if !strings.Contains(w.row(), "| `go test ./x -count=1` |") {
		t.Errorf("a backtick-free command must keep the single-backtick cell, got %s", w.row())
	}
	// End to end: the double-fence marked row checks pass against its own witness.
	verify := verifyTable("| 1 | the `Foo` path: ``cmd: echo `date` >/dev/null`` | exit 0 |")
	rows := briefVerifyRows(verify)
	w = witness{ID: "1", Command: rows[0].Command, State: statePass, Exit: 0, OutHash: "0123456789ab",
		Date: "2026-09-30", Runner: "human:alex", Tree: "0123456789ab"}
	if fs := checkWitnesses(verify, witnessHeader+"\n"+w.row()+"\n"); len(fs) != 1 || fs[0].State != statePass {
		t.Errorf("a backtick-bearing marked row must check pass against its own witness, got %+v (row %s)", fs, w.row())
	}
}

// regression: #8680
func TestRefusedCommandLint(t *testing.T) {
	for _, cell := range []string{
		"`go test ./...` — **`main` remains protected**",
		"`go test ./...` then `go vet ./...`",
		"`go test ./...` [details](notes.md)",
		"go test ./... <!-- details -->",
	} {
		if got := briefdoc.VerifyCommand(cell); got != "" {
			t.Fatalf("expected refusal for %q, got %q", cell, got)
		}
		if !hasRule(rowFindings(cell, "exit 0"), ruleCmdMarkerAmbiguous) {
			t.Errorf("lint did not report refused command %q", cell)
		}
	}
	for _, cell := range []string{"`cmd: go test ./...` — `main` remains protected", "`go test ./...`", "go test ./..."} {
		if got := briefdoc.VerifyCommand(cell); got != "go test ./..." || hasRule(rowFindings(cell, "exit 0"), ruleCmdMarkerAmbiguous) {
			t.Errorf("clear command %q lifted %q", cell, got)
		}
	}
}
