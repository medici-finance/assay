package main

import (
	"os"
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
	if b.RecordOwed.PR != "PR #7" || strings.Join(b.RecordOwed.Missing, "|") != "design record" || b.RecordOwed.Owner != ownerDriver {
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
		"> **Delivered, record owed — held out of dispatch (1):** desktools-v2/70.",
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
