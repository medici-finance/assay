package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/tools/desk/internal/briefstore"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/loopengine"
)

const recordBrief = `---
brief: a:b:made:01
title: "One"
wave: 1
effort: S
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
files: [src/a.txt]
schema: brief-v2
checks:
  - {id: "1", class: ci, run: "true", expect: [{kind: exit, op: ==, value: "0"}]}
  - {id: "2", class: host, run: "test -f src/a.txt", expect: [{kind: exit, op: ==, value: "0"}]}
---

# Brief 01 — One

files:
- ` + "`src/a.txt`" + `

## Verify

## Evidence
`

func writeAt(t *testing.T, root, rel, text string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeEvent(t *testing.T, root string, e fact.Event) string {
	t.Helper()
	e.V, e.Basis, e.Brief = 1, fact.Recorded, "made/01"
	if err := e.Validate(); err != nil {
		t.Fatal(err)
	}
	raw, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	rel := "docs/streams/made/records/01/" + e.FileName()
	writeAt(t, root, rel, string(raw)+"\n")
	return rel
}

// recordRoot is a converted stream whose one brief is implemented; it returns its commit.
func recordRoot(t *testing.T) (root, head string) {
	t.Helper()
	root = t.TempDir()
	writeAt(t, root, "docs/streams/made/README.md", "---\nstream: made\ntitle: Made\nstatus: active\n---\n# Made\n\n## Briefs\n\n| # | Status |\n|--|--|\n| 01 | done |\n")
	writeAt(t, root, "docs/streams/made/brief-01-one.md", recordBrief)
	writeAt(t, root, "src/a.txt", "a\n")
	writeEvent(t, root, fact.Event{Kind: fact.KState, At: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC),
		By: fact.Actor{Login: "x"}, State: &fact.StateChange{To: fact.Implemented}})
	gitT(t, root, "init", "-q")
	gitT(t, root, "add", ".")
	gitT(t, root, "-c", "user.name=f", "-c", "user.email=f@example.invalid", "commit", "-qm", "source")
	out, err := pendingGit(root, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	return root, strings.TrimSpace(string(out))
}

func TestScanReadsRecords(t *testing.T) {
	checks, err := scheduledRows(recordBrief)
	if err != nil || len(checks) != 2 {
		t.Fatalf("%v %v", checks, err)
	}
	hash := func(id, class, run string) fact.CheckResult {
		c := fact.Check{ID: id, Class: class, Run: run, Expect: []fact.Expect{{Kind: "exit", Op: "==", Value: "0"}}}
		return fact.CheckResult{ID: id, Hash: c.Hash()}
	}
	one, two := hash("1", "ci", "true"), hash("2", "host", "test -f src/a.txt")
	run := func(verdict, a, b fact.Result, blocker *fact.Blocker) *fact.Run {
		x, y := one, two
		x.Result, y.Result = a, b
		return &fact.Run{Verdict: verdict, Checks: []fact.CheckResult{x, y}, Blocker: blocker}
	}
	ref := &fact.Blocker{Kind: "environment", Ref: "example-org/tracker#7"}
	for _, c := range []struct {
		name    string
		run     *fact.Run
		change  string // file changed after the run
		commit  string // the run's commit, when not the current one
		blocker deskkit.BlockerState
		want    map[string]string
		disp    disposition
		holds   string
	}{
		{name: "on hold", holds: "holds: [{id: A5, why: rule on it}]\n", want: map[string]string{holdKey: "on hold for a human — A5: rule on it"}, disp: dispAwaitingHuman},
		{name: "on hold, ruled on by the card", holds: "holds: [{id: A5, why: rule on it, on-card: true}]\n", want: map[string]string{holdKey: ""}, disp: dispDispatch},
		{name: "never run", want: map[string]string{"evidence_empty": "yes", "wake_state": ""}, disp: dispDispatch},
		{name: "passed", run: run(fact.Pass, fact.Pass, fact.Pass, nil), want: map[string]string{"sidecar_outcome": "verified"}, disp: dispStuckFlip},
		{name: "passed in part", run: run(fact.Pass, fact.Pass, fact.Unknown, nil), want: map[string]string{"sidecar_outcome": ""}, disp: dispDispatch},
		{name: "failed", run: run(fact.Fail, fact.Pass, fact.Fail, nil), want: map[string]string{"wake_state": "hold"}, disp: dispWaitReceipt},
		{name: "failed, code changed", run: run(fact.Fail, fact.Pass, fact.Fail, nil), change: "src/a.txt",
			want: map[string]string{"wake_state": "fire"}, disp: dispDispatch},
		{name: "failed, other code changed", run: run(fact.Fail, fact.Pass, fact.Fail, nil), change: "src/b.txt",
			want: map[string]string{"wake_state": "hold"}, disp: dispWaitReceipt},
		{name: "failed at an unknown commit", run: run(fact.Fail, fact.Pass, fact.Fail, nil), commit: strings.Repeat("a", 40),
			want: map[string]string{"wake_state": "could-not-check"}, disp: dispCouldNotCheck},
		{name: "blocked, issue open", run: run(fact.Unknown, fact.Pass, fact.Unknown, ref), blocker: deskkit.BlockerOpen,
			want: map[string]string{"wake_state": "hold"}, disp: dispWaitReceipt},
		{name: "blocked, issue closed", run: run(fact.Unknown, fact.Pass, fact.Unknown, ref), blocker: deskkit.BlockerClosed,
			want: map[string]string{"wake_state": "fire"}, disp: dispDispatch},
		{name: "blocked, issue unread", run: run(fact.Unknown, fact.Pass, fact.Unknown, ref), blocker: deskkit.BlockerCouldNotCheck,
			want: map[string]string{"wake_state": "could-not-check"}, disp: dispCouldNotCheck},
	} {
		t.Run(c.name, func(t *testing.T) {
			root, head := recordRoot(t)
			if c.run != nil {
				writeEvent(t, root, fact.Event{Kind: fact.KRun, At: time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC),
					By: fact.Actor{Login: "v"}, Commit: firstNonEmpty(c.commit, head), Run: c.run})
			}
			if c.change != "" {
				writeAt(t, root, c.change, "changed\n")
			}
			if c.holds != "" {
				writeAt(t, root, "docs/streams/made/brief-01-one.md", strings.Replace(recordBrief, "schema:", c.holds+"schema:", 1))
			}
			items, err := scanAwaitingIn(deskkit.RootConfig{Path: root}, "example-org/tracker", head, nil, fixedBlocker(c.blocker), time.Date(2026, 1, 4, 0, 0, 0, 0, time.UTC))
			if err != nil || len(items) != 1 {
				t.Fatalf("%v, %d items", err, len(items))
			}
			it := items[0]
			delete(it.Payload, "could_not_check") // the association needs a real checkout
			if it.ID != "made/01" || it.Payload["status"] != "implemented" || it.Payload[recordsKey] != "yes" {
				t.Errorf("%s %v", it.ID, it.Payload)
			}
			for k, v := range c.want {
				if it.Payload[k] != v {
					t.Errorf("%s = %q, want %q (%s)", k, it.Payload[k], v, it.Payload["wake_reason"])
				}
			}
			if d, why := classifyItem(it, loopengine.TierLocal); d != c.disp {
				t.Errorf("%s (%s), want %s", d, why, c.disp)
			}
		})
	}
}

// A pass that the gate refuses is none, so the brief is verified again. One that only the forge
// can confirm starts no second run.
func TestScanCountsOnlyPassesThatStand(t *testing.T) {
	checks, _, err := briefstore.Checks(recordBrief)
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		by, landed int64
		disp       disposition
		doubt      bool
	}{
		"written and landed by one account": {by: 7, landed: 7, disp: dispStuckFlip, doubt: true},
		"landed by another account":         {by: 7, landed: 9, disp: dispDispatch},
	} {
		t.Run(name, func(t *testing.T) {
			root, head := recordRoot(t)
			run := &fact.Run{Verdict: fact.Pass}
			for _, x := range checks {
				run.Checks = append(run.Checks, fact.CheckResult{ID: x.ID, Hash: x.Hash(), Result: fact.Pass})
			}
			writeEvent(t, root, fact.Event{Kind: fact.KRun, At: time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC),
				By: fact.Actor{Kind: "human", Login: "v", UID: c.by}, Commit: head, Run: run})
			gitT(t, root, "add", ".")
			gitT(t, root, "-c", "user.name=v", "-c", fmt.Sprintf("user.email=%d+v@users.noreply.github.com", c.landed), "commit", "-qm", "a run")
			items, err := scanAwaitingIn(deskkit.RootConfig{Path: root}, "example-org/tracker", head, nil, nil, time.Date(2026, 1, 4, 0, 0, 0, 0, time.UTC))
			if err != nil || len(items) != 1 {
				t.Fatalf("%v, %d items", err, len(items))
			}
			delete(items[0].Payload, "could_not_check") // the association needs a real checkout
			if d, why := classifyItem(items[0], loopengine.TierLocal); d != c.disp || (items[0].Payload[doubtKey] != "") != c.doubt {
				t.Errorf("%s (%s), doubt %q", d, why, items[0].Payload[doubtKey])
			}
		})
	}
}

type fixedBlocker deskkit.BlockerState

func (f fixedBlocker) IssueState(deskkit.BlockerRef) (deskkit.BlockerState, string) {
	return deskkit.BlockerState(f), "fixed"
}

func TestRunBeforeConversionComparesChecks(t *testing.T) {
	root, head := recordRoot(t)
	writeAt(t, root, "docs/streams/made/brief-01-one.md", strings.Replace(recordBrief, "schema:", "unlocks: []\nschema:", 1))
	now := fact.Check{ID: "1", Class: "ci", Run: "true"}
	for _, c := range []struct {
		basis fact.Basis
		hash  string
		want  string
	}{
		{fact.Recorded, now.Hash(), "fire"},
		{fact.Imported, now.Hash(), "hold"},
		{fact.Imported, "", "hold"},
		{fact.Imported, "0123456789abcdef", "fire"},
	} {
		run := fact.Event{Brief: "made/01", Kind: fact.KRun, Basis: c.basis, Commit: head, At: time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC),
			Run: &fact.Run{Verdict: fact.Fail, Checks: []fact.CheckResult{{ID: "1", Hash: c.hash, Result: fact.Fail}}}}
		p := map[string]string{}
		deriveRunPayload(p, briefRow{BriefPath: "docs/streams/made/brief-01-one.md", run: &run, checks: []fact.Check{now}}, root, "",
			deskkit.NewRootRevisionReader(root, deskkit.ReleaseTagOrDev()), nil, time.Date(2026, 1, 4, 0, 0, 0, 0, time.UTC))
		if p["wake_state"] != c.want {
			t.Errorf("%s %q: %v", c.basis, c.hash, p)
		}
	}
}

// A run from before the conversion may name a commit of another repository, or a page nobody can
// read any more. Then its blocker decides, and without one the brief is run again.
func TestRunBeforeConversionOfALostSource(t *testing.T) {
	root, _ := recordRoot(t)
	now := fact.Check{ID: "1", Class: "ci", Run: "true"}
	blocker := &fact.Blocker{Kind: deskkit.BlockerEnvironment, Ref: "example-org/tracker#7"}
	for name, c := range map[string]struct {
		basis   fact.Basis
		blocker *fact.Blocker
		state   deskkit.BlockerState
		hash    string
		want    string
	}{
		"blocker open":     {basis: fact.Imported, blocker: blocker, state: deskkit.BlockerOpen, want: "hold"},
		"blocker closed":   {basis: fact.Imported, blocker: blocker, state: deskkit.BlockerClosed, want: "fire"},
		"blocker not read": {basis: fact.Imported, blocker: blocker, state: deskkit.BlockerCouldNotCheck, want: "could-not-check"},
		"check reworded":   {basis: fact.Imported, blocker: blocker, state: deskkit.BlockerOpen, hash: "0123456789abcdef", want: "fire"},
		"no blocker":       {basis: fact.Imported, want: "fire"},
		"a later run":      {basis: fact.Recorded, blocker: blocker, state: deskkit.BlockerClosed, want: "could-not-check"},
	} {
		run := fact.Event{Brief: "made/01", Kind: fact.KRun, Basis: c.basis, Commit: strings.Repeat("d", 40), At: time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC),
			Run: &fact.Run{Verdict: fact.Fail, Blocker: c.blocker, Checks: []fact.CheckResult{{ID: "1", Hash: c.hash}}}}
		p := map[string]string{}
		deriveRunPayload(p, briefRow{BriefPath: "docs/streams/made/brief-01-one.md", run: &run, checks: []fact.Check{now}}, root, "example-org/tracker",
			deskkit.NewRootRevisionReader(root, deskkit.ReleaseTagOrDev()), fixedBlocker(c.state), time.Date(2026, 1, 4, 0, 0, 0, 0, time.UTC))
		if p["wake_state"] != c.want {
			t.Errorf("%s: %v, want %s", name, p, c.want)
		}
	}
}

// A changed source file alone starts no new run while an open, quiet blocker of the right kind
// holds every check that is left. Whatever fails or cannot be read starts one.
func TestSourceChangeAndHeldRecord(t *testing.T) {
	now, err := scheduledRows(recordBrief)
	if err != nil {
		t.Fatal(err)
	}
	const issue = "example-org/tracker#7"
	why := func(kind, ref string) *fact.Blocker { return &fact.Blocker{Kind: kind, Ref: ref} }
	env := why(deskkit.BlockerEnvironment, issue)
	quiet := threadIssues{state: deskkit.BlockerOpen, activity: deskkit.BlockerActivityNone}
	began := time.Date(2026, 1, 2, 20, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name    string
		first   fact.Result
		own     *fact.Blocker // of check 2, which has no answer
		blocker *fact.Blocker // of the run
		undated bool
		one     bool // only check 2 ran
		change  string
		issues  deskkit.IssueStateSource
		want    string
	}{
		{name: "held", first: fact.Pass, blocker: env, issues: quiet, want: "hold"},
		{name: "held, said by the check", first: fact.Pass, own: env, blocker: why(deskkit.BlockerEnvironment, "2: "+issue), issues: quiet, want: "hold"},
		{name: "a definition", first: fact.Pass, blocker: why(deskkit.BlockerCheckDef, issue), issues: quiet, want: "hold"},
		{name: "a person", first: fact.Pass, blocker: why(deskkit.BlockerHumanAction, issue), issues: quiet, want: "hold"},
		{name: "an implementation", first: fact.Pass, blocker: why(deskkit.BlockerImplementation, issue), issues: quiet, want: "fire"},
		{name: "no kind", first: fact.Pass, blocker: why("", issue), issues: quiet, want: "fire"},
		{name: "no issue named", first: fact.Pass, blocker: why(deskkit.BlockerEnvironment, "there is no container tool"), issues: quiet, want: "fire"},
		{name: "one check failed", first: fact.Fail, blocker: env, issues: quiet, want: "fire"},
		{name: "one check did not run", one: true, blocker: env, issues: quiet, want: "fire"},
		{name: "no start", first: fact.Pass, blocker: env, undated: true, issues: quiet, want: "fire"},
		{name: "closed", first: fact.Pass, blocker: env, issues: threadIssues{state: deskkit.BlockerClosed, activity: deskkit.BlockerActivityNone}, want: "fire"},
		{name: "not read", first: fact.Pass, blocker: env, issues: threadIssues{state: deskkit.BlockerCouldNotCheck}, want: "fire"},
		{name: "a reply", first: fact.Pass, blocker: env, issues: threadIssues{state: deskkit.BlockerOpen, activity: deskkit.BlockerActivitySeen}, want: "fire"},
		{name: "thread not read", first: fact.Pass, blocker: env, issues: threadIssues{state: deskkit.BlockerOpen}, want: "fire"},
		{name: "no thread source", first: fact.Pass, blocker: env, issues: fixedBlocker(deskkit.BlockerOpen), want: "fire"},
		{name: "offline", first: fact.Pass, blocker: env, want: "fire"},
		{name: "the brief changed", first: fact.Pass, blocker: env, change: "docs/streams/made/brief-01-one.md", issues: quiet, want: "fire"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root, head := recordRoot(t)
			writeAt(t, root, "src/a.txt", "changed\n")
			if c.change != "" {
				writeAt(t, root, c.change, strings.Replace(recordBrief, "One", "Two", 1))
			}
			run := fact.Event{Brief: "made/01", Kind: fact.KRun, Basis: fact.Recorded, Commit: head, At: began.Add(4 * time.Hour), By: fact.Actor{Login: "v"},
				Run: &fact.Run{Verdict: fact.Unknown, Blocker: c.blocker, Started: began, Checks: []fact.CheckResult{{ID: "1", Result: c.first}, {ID: "2", Blocker: c.own}}}}
			if c.one {
				run.Run.Checks = run.Run.Checks[1:]
			}
			if c.undated {
				run.Run.Started = time.Time{}
			}
			row := briefRow{BriefPath: "docs/streams/made/brief-01-one.md", run: &run}
			for _, r := range now {
				row.verifyRows = append(row.verifyRows, r.ID)
			}
			p := map[string]string{}
			deriveRunPayload(p, row, root, "example-org/tracker", deskkit.NewRootRevisionReader(root, deskkit.ReleaseTagOrDev()), c.issues, began.Add(24*time.Hour))
			if p["wake_state"] != c.want {
				t.Errorf("%v, want %s", p, c.want)
			}
		})
	}
	var since time.Time
	rec := deskkit.WakeReceipt{BlockerRef: issue, Started: began.Format(time.RFC3339), TS: began.Add(4 * time.Hour).Format(time.RFC3339)}
	if deskkit.ReadBlockerActivity(rec, "", sinceIssues{&since}); !since.Equal(began) {
		t.Errorf("replies are read from %s on, want the start of the run", since)
	}
}

func TestScanHoldsAnEditedRecord(t *testing.T) {
	root, head := recordRoot(t)
	rel := writeEvent(t, root, fact.Event{Kind: fact.KRun, At: time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC), By: fact.Actor{Login: "v"},
		Commit: head, Run: &fact.Run{Verdict: fact.Fail, Checks: []fact.CheckResult{{ID: "1"}}}})
	raw, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	writeAt(t, root, rel, strings.Replace(string(raw), `"fail"`, `"pass"`, 1))
	items, err := scanAwaitingIn(deskkit.RootConfig{Path: root}, "", head, nil, nil, time.Time{})
	if err != nil || len(items) != 1 || !strings.Contains(items[0].Payload["could_not_check"], "records unreadable") {
		t.Fatalf("%v %+v", err, items)
	}
}

func TestRecordPromptNamesOneRoute(t *testing.T) {
	it := loopengine.Item{ID: "made/01", BriefPath: "docs/streams/made/brief-01-one.md", Payload: map[string]string{recordsKey: "yes", nonDecisiveKey: nonDecisiveOutcomeOnly}}
	got := renderEvidenceOnlyPrompt(it, "gate")
	for _, want := range []string{"deskdispatch --run-checks", it.BriefPath, "--run-record"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q", want)
		}
	}
	for _, old := range []string{"--outcome-record", "--evidence-file", "migrate records-v1", "row_results"} {
		if strings.Contains(got, old) {
			t.Errorf("still names %q", old)
		}
	}
	it.Payload = nil
	if old := renderDispatchPrompt(it, loopengine.TierLocal); strings.Contains(old, "--run-record") || !strings.Contains(old, "migrate records-v1") {
		t.Error("the prompt of a stream without records changed")
	}
	if text := verifyTableText(recordBrief); !strings.Contains(text, "- 1 (check:ci): true") {
		t.Errorf("%s", text)
	}
}
