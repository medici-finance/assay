package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// regression: #8008 — a delivered row the reconcile holds on a missing record
// read as plain todo, and Next-up offered it as fresh work.

// roProblem* are the hold's own PROBLEM texts, shortened to the part the
// classifier reads (the full lines are in the reconcile commit body).
const (
	roProblemDR     = `x/brief-70: risk-gated brief at "implemented" has no design: record — a brief authored after 2026-09-05 may not move (spec/lifecycle-v1.md §4.4)`
	roProblemRuling = `docs/streams/x/README.md: decision-gate hold (lifecycle-v1 §4.5): x/70 is gate: human and this change moves it to implemented, but decision issue #41 has no recorded ruling (frontmatter ruling: is absent)`
	roProblemIssue  = `docs/streams/x/README.md: decision-gate hold (lifecycle-v1 §4.5): x/70 is gate: human and this change moves it to implemented, but no decision issue is recorded (frontmatter decision-issue: is absent)`
)

// roReconcileBody is a scheduled reconcile commit body: one written row (with
// its README path, which the held reader must skip) and two held rows.
const roReconcileBody = `reconcile --apply: wrote 1 row(s)
  assay:assay:intake:02      todo -> implemented   docs/streams/intake/README.md   [PR #6362 (merged 1d5ed86)]
reconcile --apply: held 2 row(s) — writing them would add a lint PROBLEM; not written
  assay:assay:desk-tools:43                todo -> implemented   [PR #4311 (merged c9fcaf9)]
      would add: desk-tools/brief-43: risk-gated brief at "implemented" has no design: record
  assay:assay:graph-execution:27           in-progress -> implemented   [PR #3370 (merged 207e928)]
      would add: graph-execution/brief-27: risk-gated brief at "implemented" has no design: record
`

func TestRecordOwedParseHeldList(t *testing.T) {
	got, ok := parseReconcileHeld(roReconcileBody)
	if !ok {
		t.Fatal("a body with a reconcile report must read as one")
	}
	want := []heldCand{
		{Stream: "desk-tools", Num: "43", PR: 4311, SHA: "c9fcaf9"},
		{Stream: "graph-execution", Num: "27", PR: 3370, SHA: "207e928"},
	}
	if len(got) != len(want) {
		t.Fatalf("held rows = %+v, want %+v (the written row must not be read as held)", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("held[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
	if _, ok := parseReconcileHeld("chore(board): reconcile 2026-11-25"); ok {
		t.Error("a merge body that only repeats the subject carries no report")
	}
	if got, ok := parseReconcileHeld("reconcile --apply: wrote 0 row(s)\n"); !ok || len(got) != 0 {
		t.Errorf("a report with no held list holds nothing; got %+v ok=%v", got, ok)
	}
}

func TestRecordOwedClassify(t *testing.T) {
	ruled := &BriefFile{DecisionIssue: 4072, Ruling: "https://github.com/o/r/issues/4072#issuecomment-1"}
	unruled := &BriefFile{DecisionIssue: 41}
	cases := []struct {
		name     string
		problems []string
		bf       *BriefFile
		doubt    string
		blocking bool
		owner    string
		missing  []string
		act      []string
	}{
		{"design record only, ruling on the issue", []string{roProblemDR}, ruled, "", true,
			ownerDriver, []string{"design record"},
			[]string{"post a comment on #4072 naming DR-x-70-example", "§7.5 condition 5", "the desk then lands design: and ruling: in one push"}},
		{"ruling only", []string{roProblemRuling}, unruled, "", true,
			ownerDriver, []string{"ruling on decision issue #41"},
			[]string{"rule on #41 in a comment naming x/70", "links it in ruling:"}},
		{"design record and ruling", []string{roProblemDR, roProblemRuling}, unruled, "", true,
			ownerDriver, []string{"design record", "ruling on decision issue #41"},
			[]string{"rule on #41 in one comment naming x/70 and DR-x-70-example", "in one push"}},
		{"no decision issue", []string{roProblemDR, roProblemIssue}, &BriefFile{}, "", true,
			roOwnerDesk, []string{"design record", "decision issue"},
			[]string{"file the decision issue for x/70", "the driver then rules in a comment naming DR-x-70-example"}},
		{"witness in doubt", []string{roProblemDR}, ruled, "PR #9 changed only docs or changelog files", true,
			roOwnerBrief, []string{"design record"},
			[]string{"confirm PR #9 delivered x/70"}},
		{"not blocking (#5145)", []string{roProblemDR, roProblemRuling}, unruled, "", false,
			roOwnerNone, []string{"design record", "ruling on decision issue #41"},
			[]string{notBlockingAct}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			bf := c.bf
			if bf != nil {
				cp := *bf
				cp.Design = "DR-x-70-example"
				bf = &cp
			}
			ro := classifyRecordOwed("x/70", "PR #9", c.problems, bf, c.doubt, c.blocking)
			if ro.Owner != c.owner {
				t.Errorf("owner = %q, want %q (act %q)", ro.Owner, c.owner, ro.NextAct)
			}
			if strings.Join(ro.Missing, "|") != strings.Join(c.missing, "|") {
				t.Errorf("missing = %q, want %q", ro.Missing, c.missing)
			}
			wantContains(t, "next act", ro.NextAct, c.act...)
		})
	}
	// The DR-only, ruled case is the driver's act, never the desk's alone
	// (registers-v1 §7.5 condition 5).
	if ro := classifyRecordOwed("x/70", "PR #9", []string{roProblemDR}, ruled, "", true); ro.Owner != ownerDriver {
		t.Errorf("ruling exists, record missing: owner = %q, want the driver", ro.Owner)
	}
}

func TestRecordOwedSuggestedDR(t *testing.T) {
	if got := suggestedDR("desktools-v2/70", nil); got != "DR-desktools-v2-70" {
		t.Errorf("got %q", got)
	}
	if got := suggestedDR("intake-class-routing/02", nil); got != "DR-<slug>" {
		t.Errorf("an over-long slug must fall back to the placeholder, got %q", got)
	}
}

func TestRecordOwedDocsOnly(t *testing.T) {
	for _, c := range []struct {
		files []string
		want  bool
	}{
		{nil, false},
		{[]string{"docs/streams/x/README.md", "changelog/a.md", "STATUS.md"}, true},
		{[]string{"docs/streams/x/README.md", "statusgen/main.go"}, false},
		// A skill or prompt file is behaviour, not documentation.
		{[]string{"docs/streams/x/README.md", "skills/x/SKILL.md"}, false},
		{[]string{"skills/x/references/y.md"}, false},
	} {
		if got := docsOnlyChange(c.files); got != c.want {
			t.Errorf("docsOnlyChange(%q) = %v, want %v", c.files, got, c.want)
		}
	}
}

// roSeams stubs the reconcile-commit reader and the witness diff.
func roSeams(t *testing.T, held []heldCand, changed []string) {
	t.Helper()
	oh, ow := reconcileHeldFn, witnessChangedFn
	t.Cleanup(func() { reconcileHeldFn, witnessChangedFn = oh, ow })
	reconcileHeldFn = func(string) []heldCand { return held }
	witnessChangedFn = func(string, string) ([]string, error) { return changed, nil }
}

// roEdit rewrites one fixture file, failing if old is absent.
func roEdit(t *testing.T, path, old, new string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), old) {
		t.Fatalf("fixture shape changed: %q not in %s", old, path)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(b), old, new, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}

// roApply loads root, applies the holds, and returns the named row.
func roApply(t *testing.T, root, stream, num string) ([]*Stream, *Stream, Brief) {
	t.Helper()
	streams := flipFixtureStreams(t, root)
	checkBriefFiles(streams, streams) // wires depends:/unblocks: as run() does
	applyPhantomHolds(root, streams, nil, nil)
	s, b := flipRow(t, streams, stream, num)
	return streams, s, b
}

// The design-record case, end to end: dg/05 (risk-gated, no record) is in the
// reconcile's held list, and a live brief waits on it.
func TestRecordOwedDesignRecordRow(t *testing.T) {
	root := copyDesignGateFixture(t)
	roEdit(t, filepath.Join(root, "docs", "streams", "dg", "brief-05-todo.md"), "unblocks: []", "unblocks: [dg/03]")
	roSeams(t, []heldCand{{Stream: "dg", Num: "05", PR: 7, SHA: "abc1234"}}, []string{"statusgen/x.go"})

	streams, s, b := roApply(t, root, "dg", "05")
	if b.RecordOwed == nil {
		t.Fatal("dg/05 is delivered and held on §4.4: it must read as delivered, record owed")
	}
	// dg/05 records no decision issue, so there is none to comment on yet:
	// filing it is the desk's act.
	if b.RecordOwed.PR != "PR #7" || strings.Join(b.RecordOwed.Missing, "|") != "design record" || b.RecordOwed.Owner != roOwnerDesk {
		t.Errorf("entry = %+v", b.RecordOwed)
	}
	if b.Status != "todo" {
		t.Errorf("the row must not be written: status %q", b.Status)
	}
	if eligibleBase(streams, s, b, map[string]bool{}, nil) {
		t.Error("a record-owed row must stay out of dispatch")
	}
	nu := nextUp(streams, ClaimView{}, nil)
	for _, p := range nu.Picks {
		if p.Stream.Name == "dg" && p.Brief.Num == "05" {
			t.Error("Next-up offered the record-owed row as fresh work")
		}
	}
	if strings.Join(nu.RecordOwed, ",") != "dg/05" {
		t.Errorf("Next-up must name the held row; got %v", nu.RecordOwed)
	}
	readme := readFixtureReadme(t, root)
	if !strings.Contains(readme, "| 05 | [Risk-gated, todo, no record](./brief-05-todo.md) | 0 | S | todo |") {
		t.Error("reporting only: the README row must be unchanged")
	}
}

// With no live dependent the row is named but not routed (#5145, option A).
func TestRecordOwedNotBlockingRow(t *testing.T) {
	root := copyDesignGateFixture(t)
	roSeams(t, []heldCand{{Stream: "dg", Num: "05", PR: 7}}, nil)
	streams, s, b := roApply(t, root, "dg", "05")
	if b.RecordOwed == nil || b.RecordOwed.NextAct != notBlockingAct || b.RecordOwed.Owner != roOwnerNone {
		t.Fatalf("entry = %+v, want named and not routed", b.RecordOwed)
	}
	if eligibleBase(streams, s, b, map[string]bool{}, nil) {
		t.Error("a not-blocking held row is still delivered: never fresh work")
	}
}

// A docs-only delivery PR puts the witness in doubt: the brief owner's act.
func TestRecordOwedWitnessDoubt(t *testing.T) {
	root := copyDesignGateFixture(t)
	roEdit(t, filepath.Join(root, "docs", "streams", "dg", "brief-05-todo.md"), "unblocks: []", "unblocks: [dg/03]")
	roSeams(t, []heldCand{{Stream: "dg", Num: "05", PR: 7, SHA: "abc1234"}}, []string{"docs/streams/dg/README.md"})
	_, _, b := roApply(t, root, "dg", "05")
	if b.RecordOwed == nil || b.RecordOwed.Owner != roOwnerBrief || b.RecordOwed.Doubt == "" {
		t.Fatalf("entry = %+v, want the brief owner on a docs-only witness", b.RecordOwed)
	}
}

// A listed row the reconcile would admit today is never named: the commit body
// cannot show a row the gate does not hold.
func TestRecordOwedAdmittedRowNotNamed(t *testing.T) {
	root := copyDesignGateFixture(t)
	roSeams(t, []heldCand{{Stream: "dg", Num: "03", PR: 8}, {Stream: "dg", Num: "05", PR: 7}}, nil)
	addDesignRecord(t, root)
	streams := flipFixtureStreams(t, root)
	applyPhantomHolds(root, streams, nil, nil)
	for _, num := range []string{"03", "05"} {
		if _, b := flipRow(t, streams, "dg", num); b.RecordOwed != nil {
			t.Errorf("dg/%s: the reconcile admits the row, so it must not read as record owed: %+v", num, b.RecordOwed)
		}
	}
}

// A dispatch read (--next-up, --roadmap) holds a row only the reconcile commit
// names out of Next-up without the hold's re-judge: no reconcile evaluation runs
// (F1 on #8020: that batch cost minutes per dispatch read). The board render
// still re-judges it and names only what the gate holds today.
func TestRecordOwedDispatchReadSkipsRejudge(t *testing.T) {
	root := copyDesignGateFixture(t)
	roSeams(t, []heldCand{{Stream: "dg", Num: "05", PR: 7}}, nil)
	addDesignRecord(t, root) // the gate admits dg/05 today: the render names nothing
	evals := 0
	prev := planFlipWrites
	planFlipWrites = func(root string, cells []BriefCell) ([]appliedRow, []heldRow, error) {
		evals++
		return prev(root, cells)
	}
	t.Cleanup(func() { planFlipWrites = prev })

	streams := flipFixtureStreams(t, root)
	applyPhantomHoldsWith(root, streams, nil, nil, true)
	s, b := flipRow(t, streams, "dg", "05")
	if evals != 0 {
		t.Errorf("a dispatch read ran %d reconcile evaluation(s), want none", evals)
	}
	if b.RecordOwed == nil || !b.RecordOwed.Unjudged || b.RecordOwed.Owner != roOwnerNone {
		t.Fatalf("entry = %+v, want held, unjudged and not routed", b.RecordOwed)
	}
	if eligibleBase(streams, s, b, map[string]bool{}, nil) {
		t.Error("a delivered row the reconcile names is not fresh work on a dispatch read")
	}

	render := flipFixtureStreams(t, root)
	applyPhantomHolds(root, render, nil, nil)
	if _, b := flipRow(t, render, "dg", "05"); b.RecordOwed != nil {
		t.Errorf("the render re-judges: the gate admits dg/05, so it must not be named: %+v", b.RecordOwed)
	}
	if evals == 0 {
		t.Error("the render must re-judge the row through the reconcile's hold")
	}
}

// roTwoWitnessRoot is the design-gate fixture with two held todo rows: dg/05,
// which the merge walk finds delivered (witness 1, roDGMerged), and dg/02, which
// only the reconcile commit lists (witness 2). Both are risk-gated with no record.
func roTwoWitnessRoot(t *testing.T) string {
	t.Helper()
	root := copyDesignGateFixture(t)
	roEdit(t, filepath.Join(root, "docs", "streams", "dg", "README.md"),
		"| 02 | [Risk-gated, in-progress, no record](./brief-02-no-record.md) | 0 | S | in-progress |",
		"| 02 | [Risk-gated, in-progress, no record](./brief-02-no-record.md) | 0 | S | todo |")
	roSeams(t, []heldCand{{Stream: "dg", Num: "02", PR: 8}}, nil)
	return root
}

var roDGMerged = []mergedPR{{Number: 7, Subject: "feat: dg/05 (#7)", Briefs: []string{"dg/05"}, Delivers: []string{"dg/05"}}}

// regression: #8020 F6
// The board render judges witness 2's rows in the walk's one verdict batch: a
// run pays one reconcile hold evaluation however many callers ask (F1 on #8020).
// The fixture has a witness-1 row as well, so the walk's batch is not empty: a
// render that judged witness 2 apart from the walk would pay two.
func TestRecordOwedRenderOneBatch(t *testing.T) {
	root := roTwoWitnessRoot(t)
	n := countFlipEvals(t)
	streams := flipFixtureStreams(t, root)
	checkBriefFiles(streams, streams)
	end := beginFlipMemo()
	boardHonestyNotices(root, streams, roDGMerged, nil)
	applyPhantomHolds(root, streams, roDGMerged, nil)
	end()
	if *n != 1 {
		t.Errorf("the render must evaluate the hold once; evaluated %d times", *n)
	}
	for _, num := range []string{"02", "05"} {
		if _, b := flipRow(t, streams, "dg", num); b.RecordOwed == nil || b.RecordOwed.Unjudged {
			t.Errorf("dg/%s: the render names the re-judged row: %+v", num, b.RecordOwed)
		}
	}
}

// regression: #8020 F6
// A dispatch read with a forge credential has witness-1 rows. Their verdicts
// come from the walk's batch through the memo the dispatch read opens itself;
// applyRecordOwed must not judge them a second time.
func TestRecordOwedDispatchMemo(t *testing.T) {
	root := roTwoWitnessRoot(t)
	n := countFlipEvals(t)
	streams := flipFixtureStreams(t, root)
	applyPhantomHoldsWith(root, streams, roDGMerged, nil, true)
	if *n != 1 {
		t.Errorf("a dispatch read must evaluate the hold once; evaluated %d times", *n)
	}
	if _, b := flipRow(t, streams, "dg", "05"); b.RecordOwed == nil || b.RecordOwed.Unjudged {
		t.Errorf("dg/05 is witness 1: judged by the walk and named: %+v", b.RecordOwed)
	}
	if _, b := flipRow(t, streams, "dg", "02"); b.RecordOwed == nil || !b.RecordOwed.Unjudged {
		t.Errorf("dg/02 is witness 2 only: held unjudged on a dispatch read: %+v", b.RecordOwed)
	}
}

// roBrief is a complete brief-v1 sdlc/<num> file; extra adds frontmatter lines.
func roBrief(num, depends, extra string) string {
	return "---\nschema: brief-v1\nbrief: sdlc/" + num + "\ntitle: Brief " + num + "\nwave: 1\n" +
		"depends: [" + depends + "]\nunblocks: []\neffort: M\n" + extra +
		"issues: []\nsources: [\"fixture\"]\n---\n\n# Brief " + num + "\n"
}

// roDependent is brief sdlc/19, a live brief that depends on sdlc/18.
var roDependent = roBrief("19", "sdlc/18", "gate: model\nrisk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}\nauthored: 2026-09-10 by fixture\n")

// The ruling case, end to end: sdlc/18 is gate: human with decision issue #41
// and no ruling, and sdlc/19 depends on it.
func TestRecordOwedRulingRow(t *testing.T) {
	dhSeams(t, nil)
	files := unruledBase()
	files[dhReadmePath] = dhReadme(dhRow("18", "todo"), dhRow("19", "todo"))
	files["docs/streams/"+dhStream+"/brief-19.md"] = roDependent
	root := dhFixture(t, files)
	roSeams(t, []heldCand{{Stream: dhStream, Num: "18", PR: 7}}, nil)

	_, _, b := roApply(t, root, dhStream, "18")
	if b.RecordOwed == nil {
		t.Fatal("sdlc/18 is delivered and held on §4.5: it must read as delivered, record owed")
	}
	if strings.Join(b.RecordOwed.Missing, "|") != "ruling on decision issue #41" || b.RecordOwed.Owner != ownerDriver {
		t.Errorf("entry = %+v", b.RecordOwed)
	}
	wantContains(t, "next act", b.RecordOwed.NextAct, "rule on #41")
}

// Both records missing, end to end: the same brief also risk-gated after the
// cutover with no design record.
func TestRecordOwedBothMissingRow(t *testing.T) {
	dhSeams(t, nil)
	files := unruledBase()
	files[dhReadmePath] = dhReadme(dhRow("18", "todo"), dhRow("19", "todo"))
	files[dhBriefPath] = roBrief("18", "", "gate: human\ngate-why: fixture\ndecision-issue: 41\n"+
		"risk: {regulatory: no, customer: no, irreversible: yes, sensitive-data: no}\nauthored: 2026-09-10 by fixture\n")
	files["docs/streams/"+dhStream+"/brief-19.md"] = roDependent
	root := dhFixture(t, files)
	roSeams(t, []heldCand{{Stream: dhStream, Num: "18", PR: 7}}, nil)

	_, _, b := roApply(t, root, dhStream, "18")
	if b.RecordOwed == nil {
		t.Fatal("sdlc/18 held on §4.4 and §4.5 must read as delivered, record owed")
	}
	if strings.Join(b.RecordOwed.Missing, "|") != "design record|ruling on decision issue #41" || b.RecordOwed.Owner != ownerDriver {
		t.Errorf("entry = %+v", b.RecordOwed)
	}
	wantContains(t, "next act", b.RecordOwed.NextAct, "rule on #41 in one comment naming sdlc/18 and DR-<slug>")
}

// The board renders the row as delivered, record owed — never plain todo, never
// in the verify lane — and names it once in Next-up.
func TestRecordOwedBoardRender(t *testing.T) {
	ro := classifyRecordOwed("desktools-v2/70", "PR #4074", []string{roProblemDR}, &BriefFile{DecisionIssue: 4072, Ruling: "u"}, "", true)
	s := &Stream{Name: "desktools-v2", Status: "active", Priority: "P1", Briefs: []Brief{
		{Num: "70", Title: "Held brief", Status: "todo", Wave: 1, RecordOwed: ro,
			PhantomHeld: "already-merged-unflipped (merged PR #4074, Brief: trailer; flip held: x)", PhantomFlip: phantomFlipHeld},
	}}
	streams := []*Stream{s}
	nu := NextUp{RecordOwed: []string{"desktools-v2/70"},
		PhantomElsewhere: map[string]string{"desktools-v2/70": s.Briefs[0].PhantomHeld},
		PhantomFlip:      map[string]phantomFlipState{"desktools-v2/70": phantomFlipHeld}}
	out := emit(streams, nil, nu, nil, nil, IntakeAlarmResult{}, nil, "")

	wantContains(t, "board", out,
		"> **Delivered, record owed — held out of dispatch (1 in active streams):** desktools-v2/70.",
		"## Delivered, record owed (1)",
		"| desktools-v2/70 | todo | PR #4074 | design record | post a comment on #4072 naming DR-desktools-v2-70",
		"| driver |",
		"- 70 Held brief — delivered, record owed (row: todo) (wave 1)",
	)
	if strings.Contains(out, "- 70 Held brief — todo (wave") {
		t.Error("a record-owed row must never render as plain todo")
	}
	if strings.Contains(out, "flip held by the reconcile's lint hold — held out of dispatch") {
		t.Error("the row is named once, on the record-owed line, not again as flip-held")
	}
	if awaiting, _, _, _, _ := debtCounts(streams); awaiting != 0 {
		t.Errorf("a held row is not unverified delivery: awaiting = %d", awaiting)
	}
	if strings.Contains(recordOwedSection(nil), "record owed") {
		t.Error("a board with no held row renders no section")
	}
}

// roRevParse is `git rev-parse <rev>` in dir.
func roRevParse(t *testing.T, dir, rev string) string {
	t.Helper()
	cmd := exec.Command("git", "rev-parse", rev)
	cmd.Dir = dir
	cmd.Env = fixtureGitEnv(os.Environ())
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("rev-parse %s: %v", rev, err)
	}
	return strings.TrimSpace(string(out))
}

// roClock hands out strictly increasing commit dates, one per call, so a
// date-ordered walk sees the fixture's commits in the order they were made.
func roClock() func() []string {
	n := 0
	return func() []string {
		n++
		d := fmt.Sprintf("2026-12-01T00:%02d:00Z", n)
		return []string{"GIT_AUTHOR_DATE=" + d, "GIT_COMMITTER_DATE=" + d}
	}
}

// roCommitFile writes rel and commits it with msg at the date env names.
func roCommitFile(t *testing.T, dir string, env []string, rel, body, msg string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "--", rel)
	// The fixture identity rides in the command's env: a runner with no git
	// identity of its own cannot auto-detect one.
	runGitEnv(t, dir, env, "commit", "-q", "-m", msg)
}

// regression: #8020 F7
// Witness 2 reads only the reconcile's landing path: a reconcile-subject commit
// buried in another branch is not read, even when it is newer. Every commit
// carries its own later date (roClock), so the forged commit IS newer than the
// real reconcile and a date-ordered walk over all ancestry would reach it
// first. The abbreviated merge id in the body expands to the first-parent
// commit it names, and the witness diff is read in-process against that
// merge's first parent.
func TestRecordOwedReconcileLandingPath(t *testing.T) {
	isolateGit(t)
	dir := gitRepo(t, nil)
	runGit(t, dir, "config", "commit.gpgsign", "false")
	at := roClock()
	roCommitFile(t, dir, at(), "README.md", "x\n", "init")

	// A delivery merge that changed only docs.
	runGit(t, dir, "checkout", "-q", "-b", "feat")
	roCommitFile(t, dir, at(), "docs/streams/x/brief-43.md", "b\n", "deliver x/43")
	runGit(t, dir, "checkout", "-q", "main")
	runGitEnv(t, dir, at(), "merge", "-q", "--no-ff", "-m", "Merge pull request #4311 from o/feat", "feat")
	delivery := roRevParse(t, dir, "HEAD")

	// The scheduled reconcile, landed from board/reconcile.
	body := "chore(board): reconcile 2026-12-02\n\nreconcile --apply: held 1 row(s) — writing them would add a lint PROBLEM; not written\n" +
		"  assay:assay:desk-tools:43                todo -> implemented   [PR #4311 (merged " + delivery[:7] + ")]\n"
	runGit(t, dir, "checkout", "-q", "-b", "board/reconcile")
	roCommitFile(t, dir, at(), "STATUS.md", "s\n", body)
	runGit(t, dir, "checkout", "-q", "main")
	runGitEnv(t, dir, at(), "merge", "-q", "--no-ff", "-m", "Merge pull request #8055 from o/board/reconcile\n\nchore(board): reconcile", "board/reconcile")

	// Newer: a reconcile-subject commit inside an ordinary branch.
	forged := "chore(board): reconcile 2026-12-03\n\nreconcile --apply: held 1 row(s) — writing them would add a lint PROBLEM; not written\n" +
		"  assay:assay:desk-tools:52                todo -> implemented   [PR #9 (merged " + delivery[:7] + ")]\n"
	runGit(t, dir, "checkout", "-q", "-b", "topic")
	roCommitFile(t, dir, at(), "a.txt", "a\n", forged)
	roCommitFile(t, dir, at(), "b.txt", "b\n", "topic tip")
	runGit(t, dir, "checkout", "-q", "main")
	runGitEnv(t, dir, at(), "merge", "-q", "--no-ff", "-m", "Merge pull request #9 from o/topic", "topic")

	got := latestReconcileHeld(dir)
	if len(got) != 1 || got[0].Stream != "desk-tools" || got[0].Num != "43" || got[0].PR != 4311 {
		t.Fatalf("held = %+v, want desk-tools/43 from the board/reconcile landing only", got)
	}
	if got[0].SHA != delivery {
		t.Errorf("merge id = %q, want the full first-parent id %q", got[0].SHA, delivery)
	}
	files, err := witnessChangedFiles(dir, got[0].SHA)
	if err != nil || !docsOnlyChange(files) {
		t.Errorf("witness diff = %v (%v), want the docs-only delivery", files, err)
	}
	if _, err := witnessChangedFiles(dir, delivery[:7]); err == nil {
		t.Error("an abbreviated id must not be read: no doubt is claimed from it")
	}
}

func TestRecordOwedFullWindowSHA(t *testing.T) {
	w := []string{"abc1234000000000000000000000000000000000", "abc1239000000000000000000000000000000000", "def5678000000000000000000000000000000000"}
	if got := fullWindowSHA(w, "def5678"); got != w[2] {
		t.Errorf("unique prefix: got %q", got)
	}
	if got := fullWindowSHA(w, "abc123"); got != "" {
		t.Errorf("a too-short or ambiguous prefix expands to nothing; got %q", got)
	}
	if got := fullWindowSHA(w, "0000000"); got != "" {
		t.Errorf("no match expands to nothing; got %q", got)
	}
}
