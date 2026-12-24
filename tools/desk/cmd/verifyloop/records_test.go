package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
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
	for _, old := range []string{"--outcome-record", "--evidence-file", "--open-bracket", "--rule51", "row_results"} {
		if strings.Contains(got, old) {
			t.Errorf("still names %q", old)
		}
	}
	it.Payload = nil
	if old := renderDispatchPrompt(it, loopengine.TierLocal); strings.Contains(old, "--run-record") || !strings.Contains(old, "--open-bracket") {
		t.Error("the prompt of a stream without records changed")
	}
	if text := verifyTableText(recordBrief); !strings.Contains(text, "- 1 (check:ci): true") {
		t.Errorf("%s", text)
	}
}
