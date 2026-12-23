package main

// wakekind_test.go — the hold through a source-only change. A changed source file wakes an
// implementation blocker, as it always has. Behind an environment, check-definition or
// human-action blocker it wakes only with a brief change, a closed blocker or a reply on the
// blocker; with the blocker read open and its thread read quiet, the brief stays held. Every
// read that cannot be made wakes the brief, so the narrowed hold never rests on silence.

import (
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
			if d != dispDispatch || why != "inputs changed: pkg/x.go" {
				t.Fatalf("got %v %q; want DISPATCH \"inputs changed: pkg/x.go\"", d, why)
			}
		})
	}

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
		if d != dispWaitReceipt || !strings.Contains(r, "closes or a declared input changes") {
			t.Fatalf("got %v %q; want the unchanged-input WAIT line", d, r)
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
