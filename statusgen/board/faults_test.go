package board

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/gate"
	"github.com/medici-finance/assay/statusgen/report/milestone"
	"github.com/medici-finance/assay/statusgen/tree"
)

// TestWholePage compares a board that has something in every section with testdata/status.md,
// which was read line by line. Run it with WRITE_PAGE=1 to write the page again, and read what changed.
func TestWholePage(t *testing.T) {
	model := fact.Check{ID: "1", Class: "model"}
	set := func(f func(*tree.Brief)) func(*tree.Brief) { return f }
	gated := set(func(b *tree.Brief) { b.Gate = "human" })
	a := stream("a", "P0",
		brief("a/01", fact.Todo, 3, set(func(b *tree.Brief) { b.ExecTier, b.Wave = "strong", 2 })),
		brief("a/02", fact.Todo, 3),
		brief("a/03", fact.Done, 9, set(func(b *tree.Brief) { b.Risk.Customer = true }), checks(model)),
		brief("a/04", fact.Withdrawn, 9),
		brief("a/05", fact.Todo, 3, depends("b/01"), set(func(b *tree.Brief) { b.HomedIn = "o/far" })),
		brief("a/06", fact.Verified, 2, gated, checks(model), ran(3, fact.Pass, nil), ran(1, fact.Fail, nil)),
		brief("a/07", fact.InProgress, 1), brief("a/08", fact.Todo, 1), brief("a/09", fact.Todo, 1),
	)
	a.Track, a.Tiering, a.MaxConcurrent = "product", "implement=cheap", 2
	b := stream("b", "P1", brief("b/01", fact.Implemented, 5, gated, checks(model)), brief("b/02", fact.Implemented, 0, gated, checks(model)),
		brief("b/03", fact.Implemented, 5, checks(fact.Check{ID: "1", Class: "ci", Run: "true"})), brief("b/04", fact.Todo, 1, depends("b/03")))
	b.Briefs[2].Handoffs = []fact.Handoff{{Consumer: "b/04", Contract: "1"}}
	b.External, b.LastTouch = "https://forge.example/o/b", time.Time{}
	c := stream("c", "P2", brief("c/01", fact.Implemented, 5, checks(model)), brief("c/02", fact.Todo, 5))
	c.Status = "parked"
	d := stream("d", "P2", brief("d/01", fact.Todo, 5))
	d.Status = "paused"
	w := world(d, c, b, a)
	w.Reg.Drives = []tree.Record{drive("go", nil, map[string]any{"brief": "a/02"}, map[string]any{"brief": "a/07"}, map[string]any{"brief": "b/01"},
		map[string]any{"owner": "operator", "unblocks": "a/05", "since": "2026-11-28"}), drive("late", map[string]any{"expires": "2026-11-29"})}
	w.Reg.Findings = []tree.Record{{ID: "F-1", Title: "One", Date: ago(4), Affects: []string{"a/08", "c/02", "a/03"}}, {ID: "F-2", Title: "Two", Status: "resolved"},
		{ID: "F-3", Title: "Three", Fields: map[string]any{"date": "soon"}}}
	w.Reg.Intake = []tree.Record{{ID: "I-1", Date: ago(9)}, {ID: "I-2", Date: ago(1)}, {ID: "I-3"}}
	w.Forge = nil
	x := Build(w, Options{Limits: Limits{Span: 2, PerStream: 2}, Landed: []fact.Event{{Kind: fact.KDelivery, Brief: "a/09", Delivery: &fact.Delivery{PR: 4}}}})
	x.Claims.Stale = "some pages were not read"
	got := x.Status()
	const page = "testdata/status.md"
	if os.Getenv("WRITE_PAGE") != "" {
		if err := os.WriteFile(page, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile(page)
	if err != nil {
		t.Fatal(err)
	}
	want, have := strings.Split(string(raw), "\n"), strings.Split(got, "\n")
	for i := range max(len(want), len(have)) {
		if i >= len(want) || i >= len(have) || want[i] != have[i] {
			t.Fatalf("line %d differs\n%s", i+1, strings.Join(have[min(i, len(have)):min(i+3, len(have))], "\n"))
		}
	}
}

// A quiet board says nothing it has no reason to say.
func TestQuietPage(t *testing.T) {
	w := world(stream("a", "P1", brief("a/01", fact.Todo, 1), brief("a/02", fact.Todo, 1), brief("a/03", fact.Done, 1), brief("a/04", fact.Blocked, 1)))
	w.Streams[0].Track = "platform"
	w.Forge.Branches = tree.Read[string]()
	w.Reg.Drives = []tree.Record{drive("go", nil, map[string]any{"brief": "a/01"})}
	got := Build(w, Options{}).Status()
	for _, no := range []string{"DEGRADED", "COULD NOT", "INCOMPLETE", "record owed", "held back", "limit (", "Parked", "Product", "Other\n", "Signed off", "owes", "Could-not-check", "paused or parked", "Waiting on you", "NOT APPLIED"} {
		if strings.Contains(got, no) {
			t.Errorf("%q in\n%s", no, got)
		}
	}
	for _, want := range []string{"### Platform\n", "| a | 01 — T a/01 | 0 | 2010 + 1200 (drive:go) |\n| a | 02 — T a/02 | 0 | 2010 |\n", "_0 untriaged entries._", "(0: 0 for the driver · 0 for workers · 0 for an operator · 0 runner-pending · 0 for the desk)"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	w.Repo, w.Reg.Intake, w.Gaps = "", []tree.Record{{ID: "I-1"}}, nil
	b := Build(w, Options{Limits: Limits{Span: 1}})
	if got = b.Status(); strings.Contains(got, "_Repo:") || !strings.Contains(got, "_1 untriaged, none with a readable date._") ||
		!strings.Contains(got, "_Next-up: 1 of 2 that could start; held back: span-cap (1). At most 1 at a time, and 4 of a stream unless it sets less._") || strings.Contains(got, "stream's limit") {
		t.Error(got)
	}
	if b.Drive("go") == "" || b.Drive("no") != "" {
		t.Error("the section of one drive")
	}
	w.Gaps = []tree.Gap{{Path: "docs/streams/intake/1.md", Why: "torn"}}
	if got = Build(w, Options{}).Status(); !strings.Contains(got, "_COULD NOT CHECK — docs/streams/intake/1.md: torn._") {
		t.Error(got)
	}
}

// What the runs of a brief say together: the last answer, and what still stands in the way.
func TestVerdict(t *testing.T) {
	const p, f, h, u = fact.Pass, fact.Fail, fact.Held, fact.Unknown
	type run struct {
		days    int
		verdict fact.Result
		blocker string
		tool    string
		checks  string // one letter for each of the checks 1, 2: p, f, h, u
	}
	for name, c := range map[string]struct {
		runs  []run
		moved int // days ago it became verified, 0 = never
		want  string
	}{
		"none":                                  {nil, 0, "unknown "},
		"a pass":                                {[]run{{1, p, "", "", "pp"}}, 0, "pass "},
		"a pass over a failed check":            {[]run{{1, p, "", "", "pf"}}, 0, "fail "},
		"a failure":                             {[]run{{1, f, "", "", "pf"}}, 0, "fail "},
		"a pass, then a hold":                   {[]run{{2, p, "", "", "pp"}, {1, h, "", "", "hh"}}, 0, "pass "},
		"a pass, then a hold with a failure":    {[]run{{2, p, "", "", "pp"}, {1, h, "", "", "hf"}}, 0, "fail "},
		"a failure, then a hold with a failure": {[]run{{2, f, "", "", "pp"}, {1, h, "", "", "hf"}}, 0, "fail "},
		"a blocker":                             {[]run{{1, h, "x", "", "ph"}}, 0, "unknown x"},
		"moved on after it":                     {[]run{{2, h, "x", "", "ph"}}, 1, "unknown "},
		"moved on before it":                    {[]run{{1, h, "x", "", "ph"}}, 2, "unknown x"},
		"its check passed":                      {[]run{{2, h, "x", "", "ph"}, {1, h, "", "", "up"}}, 0, "unknown "},
		"its check passed and failed again":     {[]run{{3, h, "x", "", "ph"}, {2, h, "", "", "up"}, {1, h, "", "", "uf"}}, 0, "fail x"},
		"its check had passed before":           {[]run{{3, h, "", "", "pp"}, {2, h, "x", "", "p"}, {1, h, "", "", "pp"}}, 0, "unknown x"},
		"it named one, the other never passed":  {[]run{{2, h, "x", "", "h"}, {1, h, "", "", "p"}}, 0, "unknown "},
		"a pass that stops, one check open":     {[]run{{2, p, "x", "", "pu"}, {1, h, "", "", "pp"}}, 0, "pass x"},
		"it stopped before any check":           {[]run{{2, h, "x", "", ""}, {1, h, "", "", "pp"}}, 0, "unknown "},
		"a tool's run that did not finish":      {[]run{{2, h, "x", "", "ph"}, {1, h, "", "sg", "ph"}}, 0, "unknown x"},
		"a tool that is not on record":          {[]run{{2, p, "x", "", "pp"}, {1, p, "", "sg", "pp"}}, 0, "pass "},
		"a pass for the table":                  {[]run{{2, h, "x", "", "ph"}, {1, p, "", "", "uu"}}, 0, "pass "},
		"unknown beside a hold":                 {[]run{{2, h, "x", "", "ph"}, {1, h, "", "", "uu"}}, 0, "unknown x"},
	} {
		b := brief("a/01", fact.Implemented, 9, checks(fact.Check{ID: "1", Class: "ci"}, fact.Check{ID: "2", Class: "ci"}))
		for _, r := range c.runs {
			e := fact.Event{Kind: fact.KRun, At: ago(r.days), Run: &fact.Run{Verdict: r.verdict, Tool: r.tool}}
			if r.blocker != "" {
				e.Run.Blocker = &fact.Blocker{Ref: r.blocker}
			}
			for i, l := range r.checks {
				e.Run.Checks = append(e.Run.Checks, fact.CheckResult{ID: fmt.Sprint(i + 1), Result: map[rune]fact.Result{'p': p, 'f': f, 'h': h, 'u': u}[l]})
			}
			event(e)(b)
		}
		if c.moved > 0 {
			event(fact.Event{Kind: fact.KState, At: ago(c.moved), State: &fact.StateChange{To: fact.Verified}})(b)
		}
		last, blocker, runs := verdict(b)
		got := last.String() + " "
		if blocker != nil {
			got += blocker.Ref
		}
		if got != c.want || len(runs) != len(c.runs) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// Rows of the bucket table that no brief of the other tests reaches.
func TestBucketRows(t *testing.T) {
	ci := fact.Check{ID: "1", Class: "ci", Run: "a"}
	person := fact.Check{ID: "2", Class: "human"}
	at := func(kind, ref string) *fact.Blocker { return &fact.Blocker{Kind: kind, Ref: ref} }
	asked := func(state string, labels ...string) *tree.Forge {
		return &tree.Forge{Issues: map[int]*tree.Issue{3: {Number: 3, State: state, Labels: labels}}}
	}
	risky := func(b *tree.Brief) { b.Risk.Irreversible = true }
	gated := func(b *tree.Brief) { b.Gate = "human" }
	env := func(b *tree.Brief) { b.BlockedBy = "env" }
	silent := func(b *tree.Brief) { b.Events[1].Run.Checks[0].Output = "" }
	words := fact.Check{ID: "1", Class: "ci", Text: "it builds"}
	shell := ci
	shell.Tags = []string{"shell:pwsh"}
	for name, c := range map[string]struct {
		at    fact.Status
		with  []func(*tree.Brief)
		says  says
		forge *tree.Forge
		want  string
	}{
		"a yes with no card":               {fact.Implemented, []func(*tree.Brief){checks(ci), ran(1, fact.Pass, nil)}, says{yes: true}, nil, "human gate|driver|sign-off|"},
		"a yes on a card":                  {fact.Implemented, []func(*tree.Brief){gated, checks(ci), ran(1, fact.Pass, at("human-action", "o/here#3 and more"))}, says{yes: true}, nil, "human gate|driver|close-card|o/here#3"},
		"a check only a person answers":    {fact.Implemented, []func(*tree.Brief){checks(person)}, says{yes: true}, nil, "human gate|driver|close-card|"},
		"a risk, passed with no witness":   {fact.Implemented, []func(*tree.Brief){risky, checks(ci), ran(1, fact.Pass, nil)}, says{}, nil, "desk-actionable|verify-desk|gather-witness|1"},
		"the same when verified":           {fact.Verified, []func(*tree.Brief){risky, gated, checks(ci), ran(1, fact.Pass, nil)}, says{}, nil, "runner-pending|CI auto-flip|next-flip|"},
		"an issue is open":                 {fact.Implemented, []func(*tree.Brief){checks(ci), ran(1, fact.Fail, at("human-action", "#3"))}, says{}, asked("open", tree.AsksAPerson), "only a person|driver|human-action|#3"},
		"open, nobody marked it":           {fact.Implemented, []func(*tree.Brief){checks(ci), ran(1, fact.Fail, at("human-action", "#3"))}, says{}, asked("open"), "desk-actionable|verify-desk|do-or-ask|#3"},
		"closed":                           {fact.Implemented, []func(*tree.Brief){checks(ci), ran(1, fact.Fail, at("Human-Action", "#3"))}, says{}, asked("CLOSED"), "desk-actionable|verify-desk|run-after-act|#3"},
		"an act with no issue":             {fact.Implemented, []func(*tree.Brief){checks(ci), ran(1, fact.Fail, at("human-action", "call them"))}, says{}, asked("open"), "desk-actionable|verify-desk|file-blocker|call them"},
		"blocked by nothing named":         {fact.Implemented, []func(*tree.Brief){checks(ci), ran(1, fact.Fail, at("implementation", "none"))}, says{}, nil, "desk-actionable|verify-desk|triage|"},
		"a blocker of no kind":             {fact.Implemented, []func(*tree.Brief){checks(ci), ran(1, fact.Fail, at("", "x"))}, says{}, nil, "desk-actionable|verify-desk|judge|"},
		"environment, by the brief":        {fact.Implemented, []func(*tree.Brief){env, checks(ci)}, says{}, nil, "environment-blocked|operator|environment|"},
		"a shell the runner does not have": {fact.Implemented, []func(*tree.Brief){checks(shell)}, says{}, nil, "desk-actionable|verify-desk|run-unanswered|1"},
		"a person's gate, never run":       {fact.Implemented, []func(*tree.Brief){gated, checks(ci)}, says{}, nil, "desk-actionable|verify-desk|run-unanswered|1"},
		"no command to run":                {fact.Implemented, []func(*tree.Brief){checks(words)}, says{}, nil, "desk-actionable|verify-desk|run-unanswered|1"},
		"no witness, and nobody signs":     {fact.Implemented, []func(*tree.Brief){checks(ci), ran(1, fact.Pass, nil), silent}, says{}, nil, "runner-pending|CI auto-flip|next-flip|"},
		"no witness, and a person signs":   {fact.Implemented, []func(*tree.Brief){gated, checks(ci), ran(1, fact.Pass, nil), silent}, says{}, nil, "desk-actionable|verify-desk|gather-witness|1"},
		"a question, but no yes counts":    {fact.Implemented, []func(*tree.Brief){checks(ci)}, says{open: []tree.Hold{{ID: "A5", Typed: true}}}, nil, "runner-pending|verify runner|verify-run|"},
		"what the gate asks, unproven":     {fact.Implemented, []func(*tree.Brief){checks(ci), ran(1, fact.Pass, nil)}, says{before: []gate.Reason{{Owner: "verifier", Code: "no-run", Result: fact.Unknown, Detail: "look"}}}, nil, "desk-actionable|verify-desk|satisfy-gate|look"},
		"no checks at all":                 {fact.Implemented, nil, says{}, nil, "desk-actionable|verify-desk|triage|"},
		"verified, with a review":          {fact.Verified, []func(*tree.Brief){checks(ci), ran(1, fact.Pass, nil), event(fact.Event{Kind: fact.KReview, At: ago(0), By: human("bob")})}, says{}, nil, "runner-pending|CI auto-flip|next-flip|"},
		"verified, a person's check open":  {fact.Verified, []func(*tree.Brief){checks(ci, person), ran(1, fact.Pass, nil), func(b *tree.Brief) { b.Events[1].Run.Checks = b.Events[1].Run.Checks[:1] }}, says{before: []gate.Reason{{Owner: "reviewer", Detail: "look"}}}, nil, "desk-actionable|verify-desk|satisfy-gate|look"},
		"the forge was not asked":          {fact.Implemented, []func(*tree.Brief){checks(ci), ran(1, fact.Pass, nil)}, says{before: []gate.Reason{{Owner: "operator", Code: "blocked", Result: fact.Unknown}}}, nil, "runner-pending|CI auto-flip|next-flip|"},
	} {
		br := brief("a/01", c.at, 3, c.with...)
		w := world(stream("a", "P1", br))
		w.Forge = c.forge
		k, owner, act := bucketOf(c.says, w, br, nil)
		if got := fmt.Sprintf("%s|%s|%s|%s", k, owner, act.Kind, act.Ref); got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
		if again := act.Kind == actFile || act.Kind == actHuman || act.Kind == actMark || act.Kind == actAfter || act.Kind == actApproved; act.Then != "" != again {
			t.Errorf("%s: then %q", name, act.Then)
		}
	}
}

func TestBranchNames(t *testing.T) {
	w := world(stream("desk", "P1", brief("desk/01", fact.Todo, 1)), stream("tools-v2", "P1", brief("tools-v2/02", fact.Todo, 1), brief("tools-v2/2024", fact.Todo, 1)),
		stream("side-a", "P1", brief("side-a/01", fact.Todo, 1)), stream("side-b", "P1", brief("side-b/01", fact.Todo, 1)),
		stream("issues", "P1", brief("issues/x-7", fact.Todo, 1, func(b *tree.Brief) { b.Placeholder = true }), brief("issues/8", fact.Todo, 1)))
	for name, want := range map[string]fact.ID{
		"desk/brief-01": "desk/01", "desk/brief-01-more": "desk/01", "fix/desk-01": "desk/01", "feature/desk-01-3-words": "desk/01",
		"feat/tools-v2-02-x": "tools-v2/02", "tools/brief-02": "tools-v2/02", "chore/tools-2024": "tools-v2/2024", // the one stream it abbreviates
		"side/brief-01": "", "fix/side-01": "", "desk/brief-02": "", "desk/brief-1": "", "main": "", "fix/desk": "",
		"fix/issue-7": "issues/x-7", "fix/issue-7-words": "issues/x-7", "fix/issue-8": "", "fix/issue-x": "",
	} {
		w.Forge.Branches = tree.Read(name)
		got := fact.ID("")
		for id, branch := range Build(w, Options{}).Claims.Branch {
			if got = id; branch != name {
				t.Errorf("%s holds %s", branch, id)
			}
		}
		if got != want {
			t.Errorf("%s claims %q, want %q", name, got, want)
		}
	}
}

// A branch that only stayed behind after its pull request holds nothing back. Where anything of that is
// not known, it still does.
func TestMergedBranchHoldsNothing(t *testing.T) {
	const branch, tip, merge = "feat/a-01", "1111", "2222"
	bot := fact.Actor{Login: "worker-bot", UID: 21, Kind: "human"} // what GitLab says of it
	type list = []tree.BranchPR
	for name, c := range map[string]struct {
		with  func(w *tree.Tree, p *tree.BranchPR) list // the other pull requests
		claim bool
	}{
		"merged": {func(*tree.Tree, *tree.BranchPR) list { return nil }, false},
		"merged without a commit": {func(w *tree.Tree, p *tree.BranchPR) list {
			p.Merge, w.Git.ByHash = "", map[string]*tree.Commit{tip: {}}
			return nil
		}, false},
		"pushed to since": {func(w *tree.Tree, _ *tree.BranchPR) list {
			w.Forge.Tips = tree.Read(tree.Tip{Branch: branch, SHA: "3333"})
			return nil
		}, true},
		"where it stands is not known":      {func(w *tree.Tree, _ *tree.BranchPR) list { w.Forge.Tips = tree.List[tree.Tip]{}; return nil }, true},
		"its head is not known":             {func(_ *tree.Tree, p *tree.BranchPR) list { p.Commit = ""; return nil }, true},
		"merged somewhere else":             {func(w *tree.Tree, _ *tree.BranchPR) list { w.Git.ByHash = nil; return nil }, true},
		"no history was read":               {func(w *tree.Tree, _ *tree.BranchPR) list { w.Git = nil; return nil }, true},
		"open":                              {func(_ *tree.Tree, p *tree.BranchPR) list { p.State, p.Merge = "OPEN", ""; return nil }, true},
		"closed without a merge":            {func(_ *tree.Tree, p *tree.BranchPR) list { p.State, p.Merge = "CLOSED", ""; return nil }, false},
		"closed, and its head is not known": {func(_ *tree.Tree, p *tree.BranchPR) list { p.State, p.Merge, p.Commit = "CLOSED", "", ""; return nil }, true},
		"another branch's":                  {func(_ *tree.Tree, p *tree.BranchPR) list { p.Branch = "feat/a-02"; return nil }, true},
		"of a fork":                         {func(_ *tree.Tree, p *tree.BranchPR) list { p.From = "fork"; return nil }, true},
		"a second one is open": {func(*tree.Tree, *tree.BranchPR) list {
			return list{{Number: 8, State: "OPEN", Branch: branch, Commit: tip, From: "same"}}
		}, true},
		"an older one was closed": {func(*tree.Tree, *tree.BranchPR) list {
			return list{{Number: 6, State: "CLOSED", Branch: branch, Commit: "0000", From: "same", Author: bot}}
		}, false},
		"closed, and nobody knows its author": {func(_ *tree.Tree, p *tree.BranchPR) list {
			p.State, p.Merge, p.Author = "CLOSED", "", fact.Actor{}
			return nil
		}, true},
	} {
		w := world(stream("a", "P1", brief("a/01", fact.Todo, 1)))
		p := tree.BranchPR{Number: 7, State: "MERGED", Branch: branch, Commit: tip, Merge: merge, From: "same", Into: "main", Author: bot}
		w.Config = &tree.Config{Trusted: []fact.Actor{{Login: "worker-bot", UID: 21, Kind: "app"}}}
		w.Git.ByHash = map[string]*tree.Commit{merge: {}}
		w.Forge = &tree.Forge{Branches: tree.Read(branch), Tips: tree.Read(tree.Tip{Branch: branch, SHA: tip})}
		others := c.with(w, &p)
		w.Forge.Made = tree.Read(append(others, p)...)
		if got := Build(w, Options{}).Claims.Branch["a/01"] != ""; got != c.claim {
			t.Errorf("%s: claimed %v, want %v", name, got, c.claim)
		}
	}
}

// What has waited longest for the operator is asked first, wherever the manifest lists it. An act of
// no date waits since the drive's start, and acts of one day keep the manifest's order.
//
// regression: #10180
func TestDriveActsOldestFirst(t *testing.T) {
	act := func(ref, since string) map[string]any {
		return map[string]any{"owner": "operator", "unblocks": ref, "since": since}
	}
	w := world(stream("a", "P1", brief("a/01", fact.Todo, 1)))
	w.Reg.Drives = []tree.Record{drive("go", nil, map[string]any{"owner": "operator", "unblocks": "undated"},
		act("newer", "2026-11-28"), act("oldest", "2026-11-20"), act("newer too", "2026-11-28"))}
	b := Build(w, Options{})
	if len(b.Drives.Status) != 1 {
		t.Fatal(b.Drives.Refused)
	}
	var got []string
	for _, a := range b.Drives.Status[0].Acts {
		got = append(got, a.Ref)
	}
	if want := []string{"oldest", "undated", "newer", "newer too"}; !slices.Equal(got, want) {
		t.Errorf("asked in the order %q, want %q", got, want)
	}
}

// Where a drive stands follows from its briefs and from what is asked of the operator.
func TestDriveState(t *testing.T) {
	act := map[string]any{"owner": "operator", "unblocks": "a/09"}
	gap := map[string]any{"needs": "brief"}
	of := func(id string) map[string]any { return map[string]any{"brief": id} }
	for name, c := range map[string]struct {
		items []any
		want  string
	}{
		"nothing in it":            {nil, "ROLLING 0/0 0 acts"},
		"finished":                 {[]any{of("a/03")}, "ROLLING 1/1 0 acts"},
		"ready":                    {[]any{of("a/01"), act}, "ROLLING 0/1 1 acts"},
		"under way":                {[]any{of("a/02"), act}, "ROLLING 0/1 1 acts"},
		"a brief nobody has":       {[]any{of("a/05"), gap, act}, "ROLLING 0/1 1 acts"},
		"an operator's act":        {[]any{of("a/05"), act}, "WAITING-ON-OPERATOR 0/1 1 acts"},
		"to be checked":            {[]any{of("a/04"), of("a/05")}, "WAITING-ON-REVIEW 0/2 0 acts"},
		"stuck":                    {[]any{of("a/05")}, "STUCK 0/1 0 acts"},
		"stuck by its state":       {[]any{of("a/06")}, "STUCK 0/1 0 acts"},
		"somebody has it":          {[]any{of("a/07"), act}, "ROLLING 0/1 1 acts"},
		"a stream and one of them": {[]any{map[string]any{"stream": "b"}}, "ROLLING 0/1 0 acts"},
	} {
		w := world(stream("a", "P1", brief("a/01", fact.Todo, 1), brief("a/02", fact.InProgress, 1), brief("a/03", fact.Done, 1), brief("a/04", fact.Implemented, 1),
			brief("a/05", fact.Todo, 1, depends("a/01")), brief("a/06", fact.Blocked, 1), brief("a/07", fact.Todo, 1)), stream("b", "P1", brief("b/01", fact.Todo, 1)))
		w.Forge.Branches = tree.Read("fix/a-07")
		w.Reg.Drives = []tree.Record{drive("go", nil, c.items...)}
		b := Build(w, Options{})
		if len(b.Drives.Status) != 1 {
			t.Fatalf("%s: %v", name, b.Drives.Refused)
		}
		s := b.Drives.Status[0]
		if got := fmt.Sprintf("%s %d/%d %d acts", s.State, s.Progress[0], s.Progress[1], len(s.Acts)); got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
	}
	for name, item := range map[string]map[string]any{
		"brief a/99": of("a/99"), "issue 4": {"issue": "four"}, "an issue of no repository": {"issue": "o#4"}, "an act for nothing": {"owner": "operator"},
		"an act of no date": {"owner": "operator", "unblocks": "a/01", "since": "soon"}, "somebody else's act": {"owner": "ann", "unblocks": "a/01"},
		"a cap below zero": {"stream": "a", "drive-stream-cap": -1}, "nothing": {},
	} {
		w := world(stream("a", "P1", brief("a/01", fact.Todo, 1)))
		w.Reg.Drives = []tree.Record{drive("go", nil, item)}
		if b := Build(w, Options{}); len(b.Drives.Refused) != 1 || !strings.HasPrefix(b.Drives.Refused[0], "go: item 1 ") {
			t.Errorf("%s: %+v", name, b.Drives)
		}
	}
	w := world(stream("a", "P1", brief("a/01", fact.Todo, 1)))
	w.Reg.Drives = []tree.Record{drive("go", nil, map[string]any{"issue": "o/r#4"}), drive("none", map[string]any{"state": ""})}
	if b := Build(w, Options{}); len(b.Drives.Active) != 1 || len(b.Drives.Refused) != 1 {
		t.Errorf("%+v", b.Drives)
	}
}

// In a drive, a brief that three others need on both ends of the edge comes first, and so does the
// one that an open finding names as its cure.
func TestCriticalWorkComesFirst(t *testing.T) {
	needs := func(id string) *tree.Brief { return brief(id, fact.Todo, 1, depends("b/01")) }
	for name, c := range map[string]struct {
		unblocks []string
		finding  tree.Record
		want     bool
	}{
		"both ends say it":    {[]string{"b/02", "b/03", "b/04"}, tree.Record{}, true},
		"two are not enough":  {[]string{"b/02", "b/03"}, tree.Record{}, false},
		"a finding's cure":    {nil, tree.Record{Fields: map[string]any{"control": "b/brief-01"}}, true},
		"a finding is closed": {nil, tree.Record{Status: "resolved", Fields: map[string]any{"control": "b/brief-01"}}, false},
	} {
		first := brief("b/01", fact.Todo, 1, func(b *tree.Brief) { b.Unblocks = c.unblocks })
		w := world(stream("a", "P0", many("a", 1)...), stream("b", "P2", first, needs("b/02"), needs("b/03"), needs("b/04")))
		w.Reg.Drives = []tree.Record{drive("go", map[string]any{"intensity": "focus"}, map[string]any{"brief": "a/01"})}
		w.Reg.Findings = []tree.Record{c.finding}
		b := Build(w, Options{})
		if d := b.Decision("b/01"); d.Critical() != c.want || d.Rank == 1 != c.want {
			t.Errorf("%s: critical %v, rank %d", name, d.Critical(), d.Rank)
		}
	}
}

func TestLandedNames(t *testing.T) {
	for want, e := range map[string]fact.Event{
		"PR #4":                {Kind: fact.KDelivery, Delivery: &fact.Delivery{PR: 4}},
		"PR #5":                {Kind: fact.KDelivery, Delivery: &fact.Delivery{PR: 5, Repo: "o/here", Merge: "abc"}},
		"PR o/far#4":           {Kind: fact.KDelivery, Delivery: &fact.Delivery{PR: 4, Repo: "o/far"}},
		"commit 012345678":     {Kind: fact.KDelivery, Delivery: &fact.Delivery{Merge: "0123456789ab"}},
		"commit abc":           {Kind: fact.KDelivery, Basis: fact.Inferred, Delivery: &fact.Delivery{Merge: "abc"}},
		"a delivery on record": {Kind: fact.KDelivery, Delivery: &fact.Delivery{}},
		"":                     {Kind: fact.KRun, Basis: fact.Inferred, Run: &fact.Run{}},
	} {
		w := world(stream("a", "P1", brief("a/01", fact.Todo, 1, event(e))))
		if got := landed(w, nil)["a/01"]; got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
	w := world(stream("a", "P1", brief("a/01", fact.Todo, 1)))
	found := fact.Event{Kind: fact.KRun, Brief: "a/01"}
	if got := landed(w, []fact.Event{found}); len(got) != 0 {
		t.Errorf("a run is no delivery: %v", got)
	}
}

// Nobody waits for a brief that only finished work names.
func TestOwedOnlyWhereSomebodyWaits(t *testing.T) {
	landed := event(fact.Event{Kind: fact.KDelivery, At: ago(1), Delivery: &fact.Delivery{PR: 4}})
	frees := func(id string) func(*tree.Brief) { return func(b *tree.Brief) { b.Unblocks = []string{id} } }
	b := Build(world(stream("a", "P1", brief("a/01", fact.Todo, 1, landed), brief("a/02", fact.Todo, 1, landed, frees("a/05")), brief("a/03", fact.Todo, 1, landed, frees("a/06")),
		brief("a/04", fact.Withdrawn, 1, depends("a/01")), brief("a/05", fact.Done, 1, depends("a/01")), brief("a/06", fact.Todo, 1), brief("a/07", fact.Todo, 1, landed, frees("a/07"), frees("a/99")))), Options{})
	var got []string
	for _, o := range b.Owed {
		got = append(got, fmt.Sprintf("%s %t %s", o.ID, o.Wanted, o.Act.Kind))
	}
	if want := []string{"a/01 false none", "a/02 false none", "a/03 true record-delivery", "a/07 false none"}; !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
}

func TestOnlyAPersonIsLeft(t *testing.T) {
	r := func(owner string, x fact.Result) gate.Reason {
		return gate.Reason{Owner: owner, Result: x, Detail: owner}
	}
	for name, c := range map[string]struct {
		why         []gate.Reason
		person      bool
		agentsFirst string
	}{
		"nothing":            {nil, false, ""},
		"a person":           {[]gate.Reason{r("human", fact.Fail)}, true, ""},
		"not known":          {[]gate.Reason{r("human", fact.Unknown)}, false, ""},
		"an agent too":       {[]gate.Reason{r("human", fact.Fail), r("author", fact.Fail)}, false, "author"},
		"an agent, unproven": {[]gate.Reason{r("author", fact.Unknown)}, false, ""},
	} {
		v := gate.Verdict{Reasons: c.why}
		if onlyPerson(v) != c.person || agentFirst(v) != c.agentsFirst {
			t.Errorf("%s: %t %q", name, onlyPerson(v), agentFirst(v))
		}
	}
}

func TestIntakeAge(t *testing.T) {
	w := world()
	w.Reg.Intake = []tree.Record{{ID: "new", Status: "new", Date: ago(3)}, {ID: "old", Date: ago(4)}, {ID: "middle", Date: ago(2)}, {ID: "judged", Status: "scoped", Date: ago(90)}, {ID: "undated"}}
	if got, want := readIntake(w), (Intake{Untriaged: 4, Late: 1, Oldest: "old", OldestAge: 4}); got != want {
		t.Errorf("%+v", got)
	}
	w.Reg.Intake = w.Reg.Intake[4:]
	w.Reg.Intake = append(w.Reg.Intake, tree.Record{ID: "today", Date: now}, tree.Record{ID: "too"})
	if got := readIntake(w); got.Oldest != "today" || got.Untriaged != 3 {
		t.Errorf("%+v", got)
	}
	w.Gaps = []tree.Gap{{Path: "docs/streams/intake-notes.md", Why: "x"}}
	if readIntake(w).Why != "" {
		t.Error("a gap somewhere else")
	}
}

func TestAges(t *testing.T) {
	for d, want := range map[time.Duration]string{-time.Hour: "<1h", 59 * time.Minute: "<1h", time.Hour: "1h", 47 * time.Hour: "47h", 48 * time.Hour: "2d", 71 * time.Hour: "2d"} {
		if got := fact.Age(d); got != want {
			t.Errorf("%v: %s, want %s", d, got, want)
		}
	}
	for n, d := range map[int]Debt{1: {Desk: 0, Done: 0}, 2: {Desk: 3, Done: 3}, 3: {Desk: debtLimit, Done: 50}} {
		if d.Breached() {
			t.Errorf("%d: %+v is over the limit", n, d)
		}
	}
	for n, d := range map[int]Debt{1: {Desk: 1, Done: 0}, 2: {Desk: debtLimit + 1, Done: 50}} {
		if !d.Breached() {
			t.Errorf("%d: %+v is within the limit", n, d)
		}
	}
}

func TestRefsOutsideTheRepository(t *testing.T) {
	w := world(stream("a", "P1", brief("a/01", fact.Todo, 1)))
	far := world(stream("b", "P1", brief("b/01", fact.Done, 1), brief("b/02", fact.Todo, 1))).Streams
	w.Reg.Aliases = map[string]tree.Alias{"near": {Repo: "o/near", Streams: far}, "gone": {Repo: "o/gone"}, "why": {Repo: "o/why", Why: "it was not read"}, "hidden": {Unpublished: true, Repo: "o/hidden", Streams: far}}
	for ref, want := range map[string]string{
		"a/01": "fail it is todo", "a/02": "unknown no such brief in this repository", "near:b/01": "pass ", "near:b/02": "fail it is todo", "near:b/03": "unknown no such brief in o/near",
		"near:c/01": "unknown no such brief in o/near", "gone:b/01": "unknown no checkout of gone next to this one", "why:b/01": "unknown it was not read",
		"hidden:b/01": "unknown alias hidden names a repository this tree does not publish", "other:b/01": "unknown alias other is not in docs/streams/graph-repos.yaml",
	} {
		r, detail := edgeState(gate.New(w), milestone.NewWaits(w), w, ref)
		if got := r.String() + " " + detail; got != want {
			t.Errorf("%s: %s, want %s", ref, got, want)
		}
	}
	for s, want := range map[string]bool{"#4": true, "o/r#4": true, "https://f/o/r/issues/4#c": true, "https://f/o/r/issues/": false, "https://f/o/r/issues/new": false, "o/r#": false, "o/r#x": false, "4": false} {
		if issueRef(s) != want {
			t.Errorf("%s: %t", s, !want)
		}
	}
}

// Work may begin on a brief that only waits for a signature, and on no other open one.
func TestWhatHoldsADependent(t *testing.T) {
	ci, other := fact.Check{ID: "1", Class: "ci", Run: "a"}, fact.Check{ID: "2", Class: "ci", Run: "b"}
	gated := func(b *tree.Brief) { b.Gate = "human" }
	hands := func(b *tree.Brief) { b.Handoffs = []fact.Handoff{{Consumer: "a/02", Contract: "9"}} }
	for name, c := range map[string]struct {
		at   fact.Status
		with []func(*tree.Brief)
		want string
	}{
		"passed, waits for a signature": {fact.Implemented, []func(*tree.Brief){gated, checks(ci), ran(1, fact.Pass, nil)}, ""},
		"passed, still under way":       {fact.InProgress, []func(*tree.Brief){gated, checks(ci), ran(1, fact.Pass, nil)}, "depends fail it is in-progress"},
		"passed, a model decides":       {fact.Implemented, []func(*tree.Brief){checks(ci), ran(1, fact.Pass, nil)}, "depends fail it is implemented"},
		"never run":                     {fact.Implemented, []func(*tree.Brief){gated, checks(ci, other)}, "depends fail no pass for checks 1, 2 and its last run is not a pass"},
		"failed on something":           {fact.Implemented, []func(*tree.Brief){gated, checks(ci), ran(1, fact.Fail, &fact.Blocker{Ref: "o/r#3 since May"})}, "depends fail no pass for check 1 and its last answer was a failure (o/r#3)"},
		"failed on nothing named":       {fact.Implemented, []func(*tree.Brief){gated, checks(ci), ran(1, fact.Fail, &fact.Blocker{Ref: "None"})}, "depends fail no pass for check 1 and its last answer was a failure"},
		"no checks":                     {fact.Implemented, []func(*tree.Brief){gated}, "depends fail it has no checks and its last run is not a pass"},
		"a contract that is no check":   {fact.Implemented, []func(*tree.Brief){hands, checks(ci), ran(1, fact.Pass, nil)}, "handoff unknown contract check 9 is not one of the producer's checks"},
	} {
		b := Build(world(stream("a", "P1", brief("a/01", c.at, 1, c.with...), brief("a/02", fact.Todo, 1, depends("a/01")))), Options{})
		got := ""
		for _, r := range b.Decision("a/02").Reasons {
			got += fmt.Sprintf("%s %s %s", r.Code, r.State, r.Detail)
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	edited := func(b *tree.Brief) { b.Checks = []fact.Check{{ID: "1", Class: "ci", Run: "a -v"}} }
	b := Build(world(stream("a", "P1", brief("a/01", fact.Implemented, 1, gated, checks(ci), ran(1, fact.Pass, nil), edited),
		brief("a/02", fact.Todo, 1, depends("a/01")), brief("a/03", fact.Todo, 1, depends("a/01"), func(b *tree.Brief) { b.BlockedBy = "env" }))), Options{})
	if len(b.Reruns) != 1 || b.Reruns[0].Frees != 1 || len(b.Reruns[0].Holds) != 2 {
		t.Errorf("a run frees only what nothing else holds: %+v", b.Reruns)
	}
}

func TestWhatElseHoldsABrief(t *testing.T) {
	queue := func(q string) func(*tree.Brief) { return func(b *tree.Brief) { b.Measures = &q } }
	for name, c := range map[string]struct {
		at   fact.Status
		edit func(*tree.Brief)
		want string
	}{
		"nothing":                       {fact.Todo, func(*tree.Brief) {}, ""},
		"an answer on an issue":         {fact.Todo, func(b *tree.Brief) { b.Blocked = "#4" }, "awaiting-issue-reply #4"},
		"an entry nobody judged":        {fact.Todo, func(b *tree.Brief) { b.Intake, b.IntakeWhy = "I-1", "it is new" }, "untriaged it is new"},
		"no file":                       {fact.Todo, func(b *tree.Brief) { b.Path = "" }, "no-brief-file the board lists it but there is no brief file"},
		"a queue that is not there":     {fact.Todo, queue("lint-debt"), "drain-first no such queue"},
		"a queue within its limit":      {fact.Todo, queue(" verification-debt "), ""},
		"a queue, but it has begun":     {fact.InProgress, queue("lint-debt"), ""},
		"an edge that is no reference":  {fact.Todo, func(b *tree.Brief) { b.Gates = []fact.Edge{{Ref: "what?", Type: "x"}} }, "gate not a reference to a brief, issue or milestone"},
		"an issue nobody read":          {fact.Todo, func(b *tree.Brief) { b.Gates = []fact.Edge{{Ref: "#4"}} }, "gate the issue was not read"},
		"a milestone behind a gate":     {fact.Todo, func(b *tree.Brief) { b.Gates = []fact.Edge{{Ref: "a:m-01@1"}} }, "gate the records of a:m-01@1 could not be read: no docs/streams/graph-repos.yaml alias registry"},
		"another version than it has":   {fact.Todo, func(b *tree.Brief) { b.Gates = []fact.Edge{{Ref: "a/03@2"}} }, "gate version 2 is asked for, and the brief has version 1"},
		"the version it has":            {fact.Todo, func(b *tree.Brief) { b.Gates = []fact.Edge{{Ref: "a/03@1"}} }, ""},
		"the reason given for the edge": {fact.Todo, func(b *tree.Brief) { b.Gates = []fact.Edge{{Ref: "a/02", Reason: "first"}} }, "gate it is todo"},
	} {
		b := Build(world(stream("a", "P1", brief("a/01", c.at, 1, c.edit), brief("a/02", fact.Todo, 1), brief("a/03", fact.Done, 1, func(b *tree.Brief) { b.Revision = 1 }))), Options{})
		got := ""
		for _, r := range b.Decision("a/01").Reasons {
			got += fmt.Sprintf("%s %s", r.Code, r.Detail)
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

func TestWhyAClosedBriefIsMarked(t *testing.T) {
	ci := fact.Check{ID: "1", Class: "ci", Run: "true"}
	nobody := func(b *tree.Brief) { b.Events[len(b.Events)-1].By = fact.Actor{} }
	mine := func(b *tree.Brief) { b.Events[len(b.Events)-1].By = fact.Actor{Login: "w", UID: 11} }
	by := func(uid int64) func(*tree.Brief) {
		return event(fact.Event{Kind: fact.KDelivery, At: ago(1), Delivery: &fact.Delivery{PR: 4, Author: fact.Actor{Login: "d", UID: uid}}})
	}
	review := event(fact.Event{Kind: fact.KReview, At: ago(0), By: human("bob")})
	said := func(scope string, r fact.Result) func(*tree.Brief) {
		return event(fact.Event{Kind: fact.KApproval, At: ago(0), Approval: &fact.Approval{Scope: scope, Verdict: r}})
	}
	for name, c := range map[string]struct {
		b    *tree.Brief
		want string
	}{
		"no review":       {brief("a/01", fact.Done, 1, checks(ci), ran(1, fact.Pass, nil)), "no review"},
		"signed off":      {brief("a/01", fact.Done, 1, checks(ci), ran(1, fact.Pass, nil), said("delivery", fact.Pass)), ""},
		"sent back":       {brief("a/01", fact.Done, 1, checks(ci), ran(1, fact.Pass, nil), said("delivery", fact.Fail)), "no review"},
		"a design only":   {brief("a/01", fact.Done, 1, checks(ci), ran(1, fact.Pass, nil), said("design", fact.Pass)), "no review"},
		"not done yet":    {brief("a/01", fact.Verified, 1, checks(ci), ran(1, fact.Pass, nil)), ""},
		"its author's":    {brief("a/01", fact.Done, 1, checks(ci), by(11), ran(1, fact.Pass, nil), mine, review), "no run by somebody other than the author"},
		"another's":       {brief("a/01", fact.Done, 1, checks(ci), by(12), ran(1, fact.Pass, nil), mine, review), ""},
		"a run of nobody": {brief("a/01", fact.Done, 1, checks(ci), ran(1, fact.Pass, nil), nobody, review), "no run by somebody other than the author"},
	} {
		c.b.State = fact.Reduce(c.b.Checks, c.b.Events)
		if got := strings.Join(marksOf(c.b).Unbacked, "; "); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// The room a stream has: the least of the default, its own limit and the caps of the drives on it.
func TestRoom(t *testing.T) {
	cap := func(n int) map[string]any { return map[string]any{"stream": "a", "drive-stream-cap": n} }
	free := map[string]any{"stream": "a"}
	for name, c := range map[string]struct {
		own    int
		drives [][]any
		a, b   int
	}{
		"the default":                  {0, nil, 4, 4},
		"its own is wider":             {9, nil, 4, 4},
		"its own is narrower":          {3, nil, 3, 4},
		"a drive narrows its stream":   {3, [][]any{{cap(2)}}, 2, 4},
		"the narrower of two drives":   {0, [][]any{{cap(2)}, {cap(3)}}, 2, 4},
		"a drive with no cap after it": {0, [][]any{{cap(2)}, {free}}, 2, 4},
	} {
		a := stream("a", "P1", many("a", 6)...)
		a.MaxConcurrent = c.own
		w := world(a, stream("b", "P1", many("b", 6)...))
		w.Forge.Branches = tree.Read[string]()
		for i, items := range c.drives {
			w.Reg.Drives = append(w.Reg.Drives, drive(fmt.Sprint("d", i), nil, items...))
		}
		n := map[string]int{}
		for _, d := range Build(w, Options{}).Queue {
			n[d.ID.Stream()]++
		}
		if n["a"] != c.a || n["b"] != c.b {
			t.Errorf("%s: %v", name, n)
		}
	}
}

func TestADriveLeavesRoomForOtherWork(t *testing.T) {
	w := world(stream("a", "P1", many("a", 30)...), stream("b", "P2", many("b", 30)...))
	w.Reg.Drives = []tree.Record{drive("go", nil, map[string]any{"stream": "a"})}
	b := Build(w, Options{Limits: Limits{Span: 18, PerStream: 30}})
	got := queued(b)
	if strings.Count(got, "a/") != driveSlots || strings.Count(got, "b/") != 3 || b.Decision("a/30").Reasons[0].Code != DriveCap || b.Decision("b/30").Reasons[0].Code != SpanCap {
		t.Errorf("%s; %s %s", got, codes(b.Decision("a/30")), codes(b.Decision("b/30")))
	}
}

func TestViewsInOrder(t *testing.T) {
	w := world()
	w.Reg.Findings = []tree.Record{{ID: "F-a", Title: "New", Date: ago(1), Path: "docs/streams/findings/a.md"}, {ID: "F-c", Title: "Twin", Date: ago(2), Body: " \n", Path: "docs/streams/findings/c.md"},
		{ID: "F-b", Title: "Old", Date: ago(2), Status: "resolved", Affects: []string{"a/01"}, Body: "Text [a](b.md\n```\n[a](b.md)\n```\n[a](b.md)", Path: "docs/streams/findings/b.md"}}
	got := Findings(w)
	if want := "## F-b — 2026-11-28 — Old\n\nText [a](b.md\n```\n[a](b.md)\n```\n[a](findings/b.md)\n\nAffects: a/01\nResolved: yes\n\n## F-c — 2026-11-28 — Twin\n\nResolved: no\n\n## F-a — 2026-11-29 — New\n\nResolved: no\n\n"; !strings.HasSuffix(got, want) {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	w.Reg.Intake = []tree.Record{{ID: "I-1", Status: "decision-needed"}, {ID: "I-2"}}
	if got := IntakeView(w); strings.Count(got, "# I-1 ") != 1 || strings.Count(got, "# I-2 ") != 1 {
		t.Error(got)
	}
}

func TestHowAnActReads(t *testing.T) {
	for want, a := range map[string]Act{
		"close the sign-off card": {Kind: actCard},
		"close the sign-off card; the run that passed says that a person is needed at #3": {Kind: actCard, Ref: "#3"},
		"rule on the hold h1, then lift it":                                               {Kind: actLift, Ref: "h1"},
		"fix, cite nothing recorded":                                                      {Kind: actFix},
		"none":                                                                            {Kind: actRunner, Ref: "x"},
		"fix, cite #3; then run check 1":                                                  {Kind: actFix, Ref: "#3", Then: "run check 1"},
		"mend what made checks 2, 3 fail: the work, or the check where it asks for the wrong thing; then look": {Kind: actMend, Ref: "2, 3", Then: "look"},
		"run where it can: `go test`":                                 {Kind: actRunCheck, Ref: "`go test`"},
		"environment blocker, cite o/r#3; then run checks 1, 2 again": {Kind: actEnvironment, Ref: "o/r#3", Then: "run checks 1, 2 again"},
	} {
		if got := a.String(); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

// A person is asked only for an act that is his, on work that is still open.
func TestWhatIsNotAskedOfAPerson(t *testing.T) {
	person := []string{tree.AsksAPerson}
	old := func(n int) func(*tree.Brief) {
		return func(b *tree.Brief) {
			b.Gate, b.DecisionIssue, b.Authored = "human", n, time.Date(2026, 9, 5, 0, 0, 0, 0, time.UTC)
		}
	}
	x := world(stream("a", "P1", brief("a/01", fact.Done, 1, old(6)), brief("a/02", fact.Todo, 1, old(8)), brief("a/03", fact.Todo, 1, old(7)),
		brief("a/04", fact.Implemented, 1, func(b *tree.Brief) { b.Gate = "human" }, checks(fact.Check{ID: "1", Class: "ci", Run: "x"}), ran(1, fact.Pass, nil), onHold, func(b *tree.Brief) {
			b.Holds = append(b.Holds, tree.Hold{ID: "A5", Why: "on the card", State: tree.HoldOpen, OnCard: true})
		})))
	x.Forge.Issues = map[int]*tree.Issue{}
	for n, title := range map[int]string{6: "Decide a/01", 7: "Decide a/03"} {
		x.Forge.Issues[n] = &tree.Issue{Number: n, Title: title, State: "open", Labels: person, History: true, Comments: tree.Read[tree.Comment](), LabelLog: tree.Read[tree.LabelEvent]()}
	}
	var got []string
	for _, a := range Build(x, Options{}).OnlyYou {
		got = append(got, string(a.ID)+" "+a.Act)
	}
	if len(got) != 2 || !strings.HasPrefix(got[0], "a/03 decide on #7: ") || got[1] != "a/04 rule on h1: remarks are open" {
		t.Errorf("%q", got)
	}
}

// What a person wrote on the decision issue shows: a no holds the brief back, and of an answer that
// does not count the board says more than of none.
func TestAnAnswerOnTheDecisionIssue(t *testing.T) {
	const about = "\nRuling-Subject: a/01@1 card=none"
	ann, silent := fact.Actor{Login: "ann", UID: 7, Kind: "human"}, ""
	for _, c := range []struct {
		name, says string
		by         fact.Actor
		edited     bool
		offered    bool
		asked      func(act string) bool
	}{
		{"nothing", "", ann, false, true, func(act string) bool { silent = act; return act != "" }},
		{"a yes", "approve a/01 design" + about, ann, false, true, func(act string) bool { return act == "" }},
		{"a yes by a stranger", "approve a/01 design" + about, human("eve"), false, true, func(act string) bool { return act == silent }},
		{"an edited yes", "approve a/01 design" + about, ann, true, true, func(act string) bool { return len(act) > len(silent) }},
		{"a yes to another revision", "approve a/01 design\nRuling-Subject: a/01@2 card=none", ann, false, true, func(act string) bool { return len(act) > len(silent) }},
		{"a no", "no a/01", ann, false, false, func(act string) bool { return act != "" && act != silent }},
		{"a yes with a limit", "Approve a/01, and never on a Monday." + about, ann, false, false, func(act string) bool { return strings.Contains(act, "what holds") }},
		{"wait", "hold a/01", ann, false, false, func(act string) bool { return act != "" && act != silent }},
	} {
		x := world(stream("a", "P1", brief("a/01", fact.Todo, 1, func(b *tree.Brief) {
			b.Gate, b.DecisionIssue, b.Authored = "human", 7, time.Date(2026, 9, 5, 0, 0, 0, 0, time.UTC)
		})))
		x.Config = &tree.Config{Humans: map[string]fact.Actor{"Ann": ann}}
		said := tree.Read[tree.Comment]()
		if c.says != "" {
			said = tree.Read(tree.Comment{ID: 1, Author: c.by, Body: c.says, At: ago(0), Edited: c.edited})
		}
		if strings.Contains(c.name, "limit") { // from then on a no is heard anywhere in a line
			x.Now = time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
			said = tree.Read(tree.Comment{ID: 1, Author: c.by, Body: c.says, At: x.Now})
		}
		x.Forge.Issues = map[int]*tree.Issue{7: {Number: 7, Title: "Decide a/01", State: "open", History: true, Comments: said, LabelLog: tree.Read[tree.LabelEvent]()}}
		b, act := Build(x, Options{}), ""
		for _, a := range b.OnlyYou {
			act = a.Act
		}
		if d := b.Decision("a/01"); d.Eligible() != c.offered || !c.asked(act) {
			t.Errorf("%s: %s, asked %q", c.name, codes(d), act)
		}
	}
}

// decides is a gate that answers with what it was asked.
type decides struct{ says }

func (decides) BeforeYes(*tree.Brief) []gate.Reason {
	return []gate.Reason{{Owner: "verifier", Detail: "before a yes"}}
}

func (decides) Decide(_ fact.ID, to fact.Status) gate.Verdict {
	return gate.Verdict{Reasons: []gate.Reason{{Owner: "operator", Code: "blocked", Result: fact.Fail, Detail: "for " + string(to)}}}
}

func TestWhatTheGateIsAsked(t *testing.T) {
	ci, person := fact.Check{ID: "1", Class: "ci", Run: "a"}, fact.Check{ID: "2", Class: "human"}
	review := event(fact.Event{Kind: fact.KReview, At: ago(0), By: human("bob")})
	for name, c := range map[string]struct {
		at   fact.Status
		with []func(*tree.Brief)
		want string
	}{
		"a model decides":            {fact.Implemented, []func(*tree.Brief){checks(ci), ran(1, fact.Pass, nil)}, "for verified"},
		"the last step":              {fact.Verified, []func(*tree.Brief){checks(ci), ran(1, fact.Pass, nil), review}, "for done"},
		"a person decides":           {fact.Implemented, []func(*tree.Brief){func(b *tree.Brief) { b.Gate = "human" }, checks(ci), ran(1, fact.Pass, nil)}, "before a yes"},
		"a person answers one check": {fact.Implemented, []func(*tree.Brief){checks(ci), ran(1, fact.Pass, nil), checks(ci, person)}, "before a yes"},
	} {
		br := brief("a/01", c.at, 3, c.with...)
		w := world(stream("a", "P1", br))
		if _, _, act := bucketOf(decides{}, w, br, nil); act.Ref != c.want {
			t.Errorf("%s: %+v, want %q", name, act, c.want)
		}
	}
}

// A run whose pass waits for somebody's word is not asked for again: the board says whose word.
func TestOnlyAWordIsMissing(t *testing.T) {
	word := func(owner string, r fact.Result) gate.Reason {
		return gate.Reason{Owner: owner, Detail: "say it", Result: r}
	}
	for name, c := range map[string]struct {
		why    []gate.Reason
		bucket Bucket
		act    string
	}{
		"a person's":          {[]gate.Reason{word("human", fact.Held)}, OnlyYou, actGate},
		"a second agent's":    {[]gate.Reason{word("reviewer", fact.Held)}, Desk, actGate},
		"a run as well":       {[]gate.Reason{word("human", fact.Held), word("verifier", fact.Held)}, Desk, actWitness},
		"nobody could see it": {[]gate.Reason{word("human", fact.Unknown)}, Desk, actWitness},
		"nothing":             {nil, Desk, actWitness},
	} {
		br := brief("a/01", fact.Implemented, 3, checks(fact.Check{ID: "1", Class: "ci", Run: "a"}), ran(1, fact.Pass, nil), checks(fact.Check{ID: "1", Class: "ci", Run: "b"}),
			func(b *tree.Brief) { b.Gate, b.DecisionIssue = "human", 7 })
		b := Build(world(stream("a", "P1", br)), Options{})
		b.Waiting = nil
		b.wait(says{before: c.why})
		w := b.Waiting[0]
		if w.Bucket != c.bucket || w.Act.Kind != c.act {
			t.Errorf("%s: %s %+v", name, w.Bucket, w.Act)
		}
		if c.bucket == OnlyYou { // their no took the run away
			br.Events, br.State.Result, br.State.ByCheck = nil, nil, nil
			if got, _, _ := bucketOf(says{before: c.why}, world(stream("a", "P1", br)), br, nil); got != OnlyYou {
				t.Errorf("%s, without a run: %s", name, got)
			}
		}
		if asks := asksOf(b, says{}); c.bucket == OnlyYou && (len(asks) != 1 || asks[0].Ref != "#7") {
			t.Errorf("%s: %+v", name, asks)
		}
	}
}

// A flip run brings no review: the board names who owes the word and does not call the brief stuck.
func TestAVerifiedBriefWaitsForItsReview(t *testing.T) {
	for code, want := range map[string]string{"needs-review reviewer": "verify-desk|" + actGate, "review-stale reviewer": "verify-desk|" + actGate,
		"changes-requested implementer": "worker|" + actGate, "review-unproven operator": "CI auto-flip|" + actFlip} {
		code, owner, _ := strings.Cut(code, " ")
		br := brief("a/01", fact.Verified, 3, checks(fact.Check{ID: "1", Class: "ci", Run: "a"}), ran(1, fact.Pass, nil))
		g := says{before: []gate.Reason{{Code: code, Owner: owner, Detail: "say it", Result: fact.Held}}}
		if _, who, act := bucketOf(g, world(stream("a", "P1", br)), br, nil); who+"|"+act.Kind != want {
			t.Errorf("%s: %s|%s, want %s", code, who, act.Kind, want)
		}
		g.back = []tree.Hold{{ID: "q"}} // what somebody has to answer or explain first stays first
		_, _, sent := bucketOf(g, world(stream("a", "P1", br)), br, nil)
		g.back = nil
		br.Events = slices.Insert(br.Events, 0, fact.Event{Kind: fact.KRun, At: ago(0), Run: &fact.Run{Verdict: fact.Fail}})
		if _, _, fell := bucketOf(g, world(stream("a", "P1", br)), br, nil); sent.Kind == actGate || fell.Kind == actGate {
			t.Errorf("%s: %s after a question sent back, %s after a failed run", code, sent.Kind, fell.Kind)
		}
	}
}

// A check that nothing here can start waits for an operator, or for the person who may take the run
// without it. Once they did, nobody is asked for anything.
func TestARunThatMayBeTaken(t *testing.T) {
	br := brief("a/01", fact.Implemented, 3, checks(fact.Check{ID: "1", Class: "service", Env: "service:x", Run: "a"}),
		ran(1, fact.Held, &fact.Blocker{Kind: "environment", Ref: "no login", Lacks: fact.LacksLogin}))
	for want, g := range map[string]says{"environment-blocked []": {}, "environment-blocked [take it]": {untaken: "take it"}, "runner-pending []": {enough: true},
		"implementer rework []": {enough: true, back: []tree.Hold{{ID: "A1"}}}} {
		b := Build(world(stream("a", "P1", br)), Options{})
		b.Waiting = nil
		b.wait(g)
		asked := []string{}
		for _, a := range asksOf(b, g) {
			asked = append(asked, a.Act)
		}
		if got := fmt.Sprint(b.Waiting[0].Bucket, " ", asked); got != want {
			t.Errorf("%s, want %s", got, want)
		}
	}
}

// Where nobody signs, a check that passed once is not asked for again.
func TestNoWitnessWhereNobodySigns(t *testing.T) {
	br := brief("a/01", fact.Implemented, 3, checks(fact.Check{ID: "1", Class: "ci", Run: "a"}), ran(1, fact.Pass, &fact.Blocker{Kind: "environment", Ref: "#3"}), func(b *tree.Brief) { b.Events[1].Run.Checks[0].Output = "" })
	if _, _, act := bucketOf(says{}, world(stream("a", "P1", br)), br, nil); act.Kind != actEnvironment || act.Then != "" {
		t.Errorf("%+v", act)
	}
}

func TestTheStrongerDriveCounts(t *testing.T) {
	for _, order := range [][]string{{"focus", "surge"}, {"surge", "focus"}} {
		w := world(stream("a", "P1", many("a", 4)...))
		for _, i := range order {
			w.Reg.Drives = append(w.Reg.Drives, drive(i, map[string]any{"intensity": i}, map[string]any{"brief": "a/01"}))
		}
		if d := Build(w, Options{}).Decision("a/01"); d.Drive != "surge" || d.Boost != intensityPoints["surge"] {
			t.Errorf("%v: %s %d", order, d.Drive, d.Boost)
		}
	}
}

// The words that desk tools compare with.
func TestEligibilityWords(t *testing.T) {
	ci := fact.Check{ID: "3", Class: "ci", Run: "true"}
	p := brief("a/01", fact.Implemented, 1, checks(ci), func(b *tree.Brief) {
		b.Handoffs = []fact.Handoff{{Consumer: "a/09", Needs: "other", Contract: "1"}, {Consumer: "a/02", Needs: "landed", Contract: "3"}}
	})
	odd := brief("a/03", fact.Implemented, 1, checks(ci), func(b *tree.Brief) { b.Handoffs = []fact.Handoff{{Consumer: "a/04", Contract: "7"}} })
	gates := func(refs ...string) func(*tree.Brief) {
		return func(b *tree.Brief) {
			for _, r := range refs {
				b.Gates = append(b.Gates, fact.Edge{Ref: r, Type: "soft"})
			}
		}
	}
	b := Build(world(stream("a", "P1", p, brief("a/02", fact.Todo, 1, depends("a/01")), odd, brief("a/04", fact.Todo, 1, depends("a/03")),
		brief("a/05", fact.Todo, 1, func(b *tree.Brief) { b.Feathers, b.Blocked = []fact.Edge{{Ref: "a/02", Type: "hint"}}, "#1" }),
		brief("a/06", fact.Todo, 1, gates("a/99", "a/02")), brief("a/07", fact.Todo, 1, gates("a/02", "a/99")), brief("a/08", fact.Todo, 1, gates("a/98", "a/99")))), Options{})
	for id, want := range map[fact.ID]string{
		"a/02": "held; a/01 build-dep awaiting-delivery unsatisfied producer's worker; a/01>a/02 landed 3 unsatisfied awaiting-delivery",
		"a/04": "could-not-check; a/03 build-dep contract check 7 is not one of the producer's checks could-not-check producer's author; a/03>a/04  7 could-not-check ",
		"a/05": "eligible; notice a/02",
		"a/06": "held; a/99 soft no such brief in this repository could-not-check ; a/02 soft it is todo unsatisfied ",
		"a/07": "held; a/02 soft it is todo unsatisfied ; a/99 soft no such brief in this repository could-not-check ",
		"a/08": "could-not-check; a/98 soft no such brief in this repository could-not-check ; a/99 soft no such brief in this repository could-not-check ",
	} {
		e := b.Eligibility(b.Decision(id))
		got := e.Verdict
		for _, h := range e.Holds {
			got += fmt.Sprintf("; %s %s %s %s %s", h.Ref, h.Type, h.Reason, h.State, h.Owner)
		}
		for _, h := range e.Notices {
			got += "; notice " + h.Ref
		}
		for _, h := range e.Handoffs {
			got += fmt.Sprintf("; %s>%s %s %s %s %s", h.Producer, h.Consumer, h.Needs, h.Contract, h.State, h.Hold)
		}
		if got != want {
			t.Errorf("%s: %q\nwant %q", id, got, want)
		}
	}
}

// Where nobody could see who works on what, a stream that states a limit offers nothing: the limit
// may be used up. One that states none keeps the default.
func TestNoRoomWhereClaimsWereNotRead(t *testing.T) {
	a := stream("a", "P1", many("a", 2)...)
	a.MaxConcurrent = 3
	w := world(a, stream("b", "P1", many("b", 2)...))
	if got := queued(Build(w, Options{})); strings.Contains(got, "a/") || !strings.Contains(got, "b/") {
		t.Errorf("claims unread: %q", got)
	}
	w.Forge.Branches = tree.Read[string]()
	if got := queued(Build(w, Options{})); !strings.Contains(got, "a/") {
		t.Errorf("claims read: %q", got)
	}
}

func TestNextDoorNotSearched(t *testing.T) {
	for _, unread := range [][]string{nil, {"no clone of o/far"}} {
		w := world(stream("a", "P1", brief("a/01", fact.Todo, 1)))
		w.NextDoorBy(func() (map[fact.ID][]tree.Landing, []string) { return nil, unread })
		b := Build(w, Options{})
		page := b.Status()
		if b.Beside != (unread != nil) || strings.Contains(page, "work next door") != b.Beside || strings.Contains(page, "o/far") || !b.Decision("a/01").Offered {
			t.Errorf("%q: %t\n%s", unread, b.Beside, page)
		}
	}
}
