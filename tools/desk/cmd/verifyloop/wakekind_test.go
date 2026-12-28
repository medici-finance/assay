package main

// wakekind_test.go — the hold through a source-only change. A changed source file wakes an
// implementation blocker, as it always has. Behind an environment, check-definition or
// human-action blocker it wakes only with a brief change, a closed blocker or a reply on the
// blocker; with the blocker read open and its thread read quiet, the brief stays held. Every
// read that cannot be made wakes the brief, so the narrowed hold never rests on silence.

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

const kindBrief = "docs/streams/example-stream/brief-01-example.md"

// kindReceipt is heldReceipt with a chosen blocker kind and input set.
func kindReceipt(kind string, inputs map[string]string) deskkit.WakeReceipt {
	return deskkit.NewWakeReceipt("r-kind-"+kind, "medici-finance/assay", "example-stream/01",
		"assay-verifier-app[bot]", "blocked", "0000abc", nil, inputs,
		"desk-tools/v1.0.16", kind, "#100", deskkit.WakeRelevantInputChanged, "", "", holdTS)
}

// threadIssues answers the state read with state and the activity read with activity.
type threadIssues struct {
	state    deskkit.BlockerState
	activity deskkit.BlockerActivity
}

func (s threadIssues) IssueState(deskkit.BlockerRef) (deskkit.BlockerState, string) {
	return s.state, ""
}

func (s threadIssues) IssueActivitySince(deskkit.BlockerRef, time.Time, string) (deskkit.BlockerActivity, string) {
	return s.activity, ""
}

// scopeFailWake is fakeWake whose declared-scope check fails.
type scopeFailWake struct{ fakeWake }

func (scopeFailWake) CheckReceiptScope(deskkit.WakeReceipt) error {
	return errors.New("scope key missing")
}

// sinceIssues is an open blocker that records the window start the activity read was given.
type sinceIssues struct{ since *time.Time }

func (sinceIssues) IssueState(deskkit.BlockerRef) (deskkit.BlockerState, string) {
	return deskkit.BlockerOpen, ""
}

func (s sinceIssues) IssueActivitySince(_ deskkit.BlockerRef, since time.Time, _ string) (deskkit.BlockerActivity, string) {
	*s.since = since
	return deskkit.BlockerActivityNone, ""
}

func TestSourceOnlyChangeHoldsByBlockerKind(t *testing.T) {
	recorded := map[string]string{"file:pkg/x.go": "rev1", "brief:" + kindBrief: "b1"}
	sourceMoved := fakeWake{revs: map[string]string{"file:pkg/x.go": "rev2", "brief:" + kindBrief: "b1"}}
	quiet := threadIssues{state: deskkit.BlockerOpen, activity: deskkit.BlockerActivityNone}

	for _, kind := range []string{deskkit.BlockerEnvironment, deskkit.BlockerCheckDef, deskkit.BlockerHumanAction} {
		t.Run("held/"+kind, func(t *testing.T) {
			d, r, _ := holdCase(t, sourceMoved, quiet, kindReceipt(kind, recorded))
			if d != dispWaitReceipt || !strings.Contains(r, "#100") || !strings.Contains(r, "pkg/x.go changed, which cannot clear this blocker") {
				t.Fatalf("got %v %q; want WAIT naming #100 and the source change that cannot clear it", d, r)
			}
		})
	}
	for _, kind := range []string{deskkit.BlockerImplementation, deskkit.BlockerUnknown} {
		t.Run("wakes/"+kind, func(t *testing.T) {
			d, _, why := holdCase(t, sourceMoved, quiet, kindReceipt(kind, recorded))
			if d != dispDispatch || why != "inputs changed: pkg/x.go" {
				t.Fatalf("got %v %q; want DISPATCH \"inputs changed: pkg/x.go\"", d, why)
			}
		})
	}

	wakes := map[string]deskkit.IssueStateSource{
		"reply-on-blocker":           threadIssues{state: deskkit.BlockerOpen, activity: deskkit.BlockerActivitySeen},
		"thread-could-not-check":     threadIssues{state: deskkit.BlockerOpen, activity: deskkit.BlockerActivityCouldNotCheck},
		"source-without-thread-read": openIssues,
		"blocker-closed":             threadIssues{state: deskkit.BlockerClosed, activity: deskkit.BlockerActivityNone},
		"blocker-could-not-check":    threadIssues{state: deskkit.BlockerCouldNotCheck, activity: deskkit.BlockerActivityNone},
		"no-forge-source-at-all":     nil,
	}
	for name, src := range wakes {
		t.Run("wakes/"+name, func(t *testing.T) {
			d, _, why := holdCase(t, sourceMoved, src, kindReceipt(deskkit.BlockerEnvironment, recorded))
			if d != dispDispatch || !strings.HasPrefix(why, "inputs changed: pkg/x.go") {
				t.Fatalf("got %v %q; want DISPATCH \"inputs changed: pkg/x.go\"", d, why)
			}
			// A thread that could not be read is named, so the plan says why the brief woke.
			unread := name == "thread-could-not-check" || name == "source-without-thread-read"
			if unread != strings.Contains(why, "replies on #100 could-not-check") {
				t.Fatalf("got %q; an unread thread is named, and only then", why)
			}
		})
	}

	// The hold is taken only on a full read of the receipt's inputs. Each shortfall wakes.
	both := map[string]string{"file:pkg/x.go": "rev1", "file:pkg/y.go": "y1", "brief:" + kindBrief: "b1"}
	bothMoved := map[string]string{"file:pkg/x.go": "rev2", "file:pkg/y.go": "y1", "brief:" + kindBrief: "b1"}
	unreadInputs := []struct {
		name   string
		inputs map[string]string
		reader deskkit.WakeInputs
	}{
		{"another-source-input-unreadable", both, fakeWake{revs: bothMoved, unreadable: map[string]bool{"file:pkg/y.go": true}}},
		{"brief-input-unreadable", recorded, fakeWake{revs: sourceMoved.revs, unreadable: map[string]bool{"brief:" + kindBrief: true}}},
		{"declared-scope-check-failed", recorded, scopeFailWake{sourceMoved}},
		{"receipt-names-no-brief-input", map[string]string{"file:pkg/x.go": "rev1"}, fakeWake{revs: map[string]string{"file:pkg/x.go": "rev2"}}},
	}
	for _, tc := range unreadInputs {
		t.Run("wakes/"+tc.name, func(t *testing.T) {
			d, _, why := holdCase(t, tc.reader, quiet, kindReceipt(deskkit.BlockerEnvironment, tc.inputs))
			if d != dispDispatch || why != "inputs changed: pkg/x.go" {
				t.Fatalf("got %v %q; want DISPATCH \"inputs changed: pkg/x.go\"", d, why)
			}
		})
	}
	t.Run("wakes/held-row-missing-from-the-verify-table", func(t *testing.T) {
		rec := kindReceipt(deskkit.BlockerEnvironment, recorded)
		if err := json.Unmarshal([]byte(`{"rows":[5]}`), &rec); err != nil {
			t.Fatal(err)
		}
		d, _, why := holdCase(t, sourceMoved, quiet, rec)
		if d != dispDispatch || why != "inputs changed: pkg/x.go" {
			t.Fatalf("got %v %q; want DISPATCH, not a could-not-check hold", d, why)
		}
	})

	t.Run("wakes/brief-changed", func(t *testing.T) {
		briefMoved := fakeWake{revs: map[string]string{"file:pkg/x.go": "rev2", "brief:" + kindBrief: "b2"}}
		d, _, why := holdCase(t, briefMoved, quiet, kindReceipt(deskkit.BlockerCheckDef, recorded))
		if d != dispDispatch || !strings.HasPrefix(why, "inputs changed: ") || !strings.Contains(why, kindBrief) {
			t.Fatalf("got %v %q; want DISPATCH naming the brief", d, why)
		}
	})
	t.Run("wakes/older-receipt-brief-file-changed", func(t *testing.T) {
		older := map[string]string{"file:pkg/x.go": "rev1", "file:" + kindBrief: "f1"}
		moved := fakeWake{revs: map[string]string{"file:pkg/x.go": "rev1", "file:" + kindBrief: "f2"}}
		d, _, why := holdCase(t, moved, quiet, kindReceipt(deskkit.BlockerCheckDef, older))
		if d != dispDispatch || why != "inputs changed: "+kindBrief {
			t.Fatalf("got %v %q; want DISPATCH on the brief file of a receipt with no brief: key", d, why)
		}
	})
	t.Run("unchanged-inputs-keep-the-existing-hold", func(t *testing.T) {
		same := fakeWake{revs: recorded}
		d, r, _ := holdCase(t, same, quiet, kindReceipt(deskkit.BlockerEnvironment, recorded))
		if d != dispWaitReceipt || !strings.Contains(r, "wakes when #100 closes, the brief changes, or a source input changes after a reply on #100") {
			t.Fatalf("got %v %q; want the unchanged-input WAIT line for a blocker that holds through source changes", d, r)
		}
		d, r, _ = holdCase(t, same, quiet, kindReceipt(deskkit.BlockerImplementation, recorded))
		if d != dispWaitReceipt || !strings.Contains(r, "closes or a declared input changes") {
			t.Fatalf("got %v %q; want the unchanged-input WAIT line for an implementation blocker", d, r)
		}
	})
}

// A partial receipt at a changed source dispatches the full run: PASS rows seen at the old
// source are never handed to the verifier as rows to skip.
func TestSourceOnlyChangeNeverReusesEarlierPassRows(t *testing.T) {
	root := planFixtureRoot(t, map[string]string{"01": planBriefRows(3)})
	recorded := map[string]string{"file:pkg/x.go": "rev1", "brief:" + kindBrief: "b1"}
	rec := kindReceipt(deskkit.BlockerEnvironment, recorded)
	if err := json.Unmarshal([]byte(`{"rows":[2],"rows_total":3,"rows_passed":1,"row_results":[{"row":1,"result":"pass"},{"row":2,"result":"could-not-run"},{"row":3,"result":"deferred"}]}`), &rec); err != nil {
		t.Fatal(err)
	}
	writeReceipts(t, root, rec)
	plan := func(revs map[string]string) (disposition, map[string]string, string) {
		v := &VerifyLoop{Root: root, WakeReader: fakeWake{revs: revs}, Now: fixedClock("2026-09-20T12:00:00Z"),
			Issues: threadIssues{state: deskkit.BlockerOpen, activity: deskkit.BlockerActivityNone}}
		items, err := v.SelectQueue()
		if err != nil || len(items) != 1 {
			t.Fatalf("select: %v %#v", err, items)
		}
		tier, _ := v.TierPolicy(items[0])
		d, _ := classifyItem(items[0], tier)
		return d, items[0].Payload, renderDispatchPrompt(items[0], tier)
	}
	d, got, prompt := plan(map[string]string{"file:pkg/x.go": "rev2", "brief:" + kindBrief: "b1"})
	if d != dispDispatch || got["wake_reason"] != "inputs changed: pkg/x.go" {
		t.Fatalf("got %v %q; want the full DISPATCH on the changed source", d, got["wake_reason"])
	}
	for _, k := range []string{"wake_runnable_rows", "wake_passed_rows", "wake_held_rows"} {
		if got[k] != "" {
			t.Fatalf("%s=%q on a changed source; a partial run would reuse rows seen at the old source", k, got[k])
		}
	}
	if strings.Contains(prompt, "unchanged partial receipt") {
		t.Fatalf("the prompt calls the receipt unchanged at a changed source: %s", prompt)
	}
	// The partial run is still what unchanged inputs give.
	if d, got, _ := plan(recorded); d != dispDispatch || got["wake_runnable_rows"] != "3" || got["wake_passed_rows"] != "1" {
		t.Fatalf("unchanged inputs: got %v %#v; want the partial run", d, got)
	}
}

// The reply window opens when the held run began, not when its receipt landed: a reply made in
// between is in neither the run's result nor a window that opens at ts.
func TestReplyWindowOpensAtTheObservation(t *testing.T) {
	recorded := map[string]string{"file:pkg/x.go": "rev1", "brief:" + kindBrief: "b1"}
	const started, finished = "2026-09-19T10:00:00Z", "2026-09-19T11:00:00Z"
	for _, tc := range []struct{ name, times, want string }{
		{"started", `{"started":"` + started + `","finished":"` + finished + `"}`, started},
		{"finished-when-no-started", `{"finished":"` + finished + `"}`, finished},
		{"ts-when-neither", `{}`, holdTS},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := kindReceipt(deskkit.BlockerCheckDef, recorded)
			if err := json.Unmarshal([]byte(tc.times), &rec); err != nil {
				t.Fatal(err)
			}
			var since time.Time
			if act, why := deskkit.ReadBlockerActivity(rec, "medici-finance/assay", sinceIssues{&since}); act != deskkit.BlockerActivityNone {
				t.Fatalf("got %v (%q), want none", act, why)
			}
			if want, _ := time.Parse(time.RFC3339, tc.want); !since.Equal(want) {
				t.Fatalf("window opens at %s, want %s", since.Format(time.RFC3339), tc.want)
			}
		})
	}
	t.Run("unparsable-observation-time", func(t *testing.T) {
		rec := kindReceipt(deskkit.BlockerCheckDef, recorded)
		rec.Started = "yesterday"
		var since time.Time
		if act, _ := deskkit.ReadBlockerActivity(rec, "medici-finance/assay", sinceIssues{&since}); act != deskkit.BlockerActivityCouldNotCheck {
			t.Fatalf("got %v, want could-not-check", act)
		}
	})
}

// threadForge answers the issue read as an open issue (or a change) and the typed thread read
// with a fixed thread, recording the kind each thread read named.
type threadForge struct {
	deskkit.Forge
	change   bool
	comments []deskkit.Comment
	err      error
	kinds    *[]deskkit.TargetKind
}

func (f threadForge) GetIssue(_ deskkit.ForgeRepo, n int) (*deskkit.Issue, error) {
	return &deskkit.Issue{Number: n, State: "open", IsPullRequest: f.change}, nil
}

func (f threadForge) GetIssueTyped(_ deskkit.ForgeRepo, n int, kind deskkit.TargetKind) (*deskkit.Issue, error) {
	return &deskkit.Issue{Number: n, State: "open", IsPullRequest: kind == deskkit.TargetChange}, nil
}

func (f threadForge) ListCommentsTyped(_ deskkit.ForgeRepo, _ int, kind deskkit.TargetKind) ([]deskkit.Comment, error) {
	if f.kinds != nil {
		*f.kinds = append(*f.kinds, kind)
	}
	return f.comments, f.err
}

func comment(login, at string) deskkit.Comment {
	return deskkit.Comment{Author: deskkit.Account{Login: login}, CreatedAt: at}
}

func TestIssueActivitySinceReadsTheWholeTypedThread(t *testing.T) {
	plantAllowedRoster(t, "medici-finance/assay")
	since, _ := time.Parse(time.RFC3339, holdTS)
	const before, after = "2026-09-19T00:00:00Z", "2026-09-21T00:00:00Z"
	const verifier = "assay-verifier-app[bot]"
	cases := []struct {
		name     string
		comments []deskkit.Comment
		err      error
		want     deskkit.BlockerActivity
	}{
		{"empty-thread", nil, nil, deskkit.BlockerActivityNone},
		{"only-the-verifier-replied", []deskkit.Comment{comment(verifier, after)}, nil, deskkit.BlockerActivityNone},
		{"another-account-before-the-hold", []deskkit.Comment{comment("ada", before)}, nil, deskkit.BlockerActivityNone},
		{"another-account-after-the-hold", []deskkit.Comment{comment(verifier, after), comment("ada", after)}, nil, deskkit.BlockerActivitySeen},
		{"another-account-at-the-window-start", []deskkit.Comment{comment("ada", holdTS)}, nil, deskkit.BlockerActivityNone},
		{"undated-reply", []deskkit.Comment{comment("ada", "")}, nil, deskkit.BlockerActivityCouldNotCheck},
		{"thread-read-failed", nil, errors.New("HTTP 502"), deskkit.BlockerActivityCouldNotCheck},
	}
	ref, _ := deskkit.ParseBlockerRef("#100", "medici-finance", "assay")
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := &forgeIssueSource{forgeFor: func(deskkit.ForgeRepo) (deskkit.Forge, error) {
				return threadForge{comments: tc.comments, err: tc.err}, nil
			}}
			src.IssueState(ref)
			if got, why := src.IssueActivitySince(ref, since, verifier); got != tc.want {
				t.Fatalf("got %v (%q), want %v", got, why, tc.want)
			}
		})
	}

	// The receipt's verifier and the bound verifier App are each excluded on their own.
	t.Run("each-verifier-identity-is-excluded-alone", func(t *testing.T) {
		const receiptVerifier = "other-verifier[bot]"
		for _, login := range []string{receiptVerifier, verifier} {
			src := &forgeIssueSource{forgeFor: func(deskkit.ForgeRepo) (deskkit.Forge, error) {
				return threadForge{comments: []deskkit.Comment{comment(login, after)}}, nil
			}}
			src.IssueState(ref)
			if got, why := src.IssueActivitySince(ref, since, receiptVerifier); got != deskkit.BlockerActivityNone {
				t.Errorf("%s: got %v (%q), want none", login, got, why)
			}
		}
	})

	t.Run("kind-comes-from-the-reference-or-the-issue-read", func(t *testing.T) {
		for _, tc := range []struct {
			raw    string
			change bool
			want   deskkit.TargetKind
		}{
			{"#100", false, deskkit.TargetIssue},
			{"#100", true, deskkit.TargetChange},
			{"https://github.com/medici-finance/assay/issues/100", true, deskkit.TargetIssue},
			{"https://github.com/medici-finance/assay/pull/100", false, deskkit.TargetChange},
		} {
			var kinds []deskkit.TargetKind
			src := &forgeIssueSource{forgeFor: func(deskkit.ForgeRepo) (deskkit.Forge, error) {
				return threadForge{change: tc.change, kinds: &kinds}, nil
			}}
			r, _ := deskkit.ParseBlockerRef(tc.raw, "medici-finance", "assay")
			src.IssueState(r)
			src.IssueActivitySince(r, since, verifier)
			if len(kinds) != 1 || kinds[0] != tc.want {
				t.Errorf("%s (change=%v): thread read as %v, want %v", tc.raw, tc.change, kinds, tc.want)
			}
		}
	})

	t.Run("bare-reference-without-a-state-read-is-could-not-check", func(t *testing.T) {
		src := &forgeIssueSource{forgeFor: func(deskkit.ForgeRepo) (deskkit.Forge, error) {
			return threadForge{comments: []deskkit.Comment{comment("ada", after)}}, nil
		}}
		if got, _ := src.IssueActivitySince(ref, since, verifier); got != deskkit.BlockerActivityCouldNotCheck {
			t.Fatalf("got %v, want could-not-check: no state read resolved the kind", got)
		}
	})

	t.Run("outside-the-repository-set-is-not-read", func(t *testing.T) {
		src := &forgeIssueSource{forgeFor: func(deskkit.ForgeRepo) (deskkit.Forge, error) {
			t.Fatal("a repository outside the configured set was resolved")
			return nil, nil
		}}
		other, _ := deskkit.ParseBlockerRef("someone/else#7", "", "")
		if got, _ := src.IssueActivitySince(other, since, verifier); got != deskkit.BlockerActivityCouldNotCheck {
			t.Fatalf("got %v, want could-not-check", got)
		}
	})
}
