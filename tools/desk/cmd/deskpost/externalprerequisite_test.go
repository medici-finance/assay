package main

import (
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/cmd/deskpost/internal/bodycheck"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/reviewflow"
)

// --- fixtures & builders -----------------------------------------------------

const (
	epqPrereqObject = "example-org/tracker#42"
	epqMergeSHA     = "7071466f1dd952b9580edc5e98dbf0251fbba9b3"
	epqCRAt         = "2026-09-21T10:00:00Z"
	epqApproveAt    = "2026-09-21T11:00:00Z"
	epqMergeAt      = "2026-09-21T10:30:00Z" // strictly AFTER the CR at epqCRAt
)

func epqExternalFinding(id, object string) deskkit.Finding {
	return deskkit.Finding{
		ID: id, Class: "ext:" + id, Severity: deskkit.SeverityBlocking,
		Blocker: deskkit.BlockerExternalPrereq, State: deskkit.StateOpen,
		SharedRepair: object, Resolution: object + " lands", Failure: "blocked on " + object,
	}
}

func epqContentFinding(id string) deskkit.Finding {
	return deskkit.Finding{
		ID: id, Class: "code:" + id, Severity: deskkit.SeverityBlocking,
		Blocker: deskkit.BlockerCodeContent, State: deskkit.StateOpen,
		Failure: "nil deref at handler.go:12",
	}
}

func epqCRBody(summary string, findings ...deskkit.Finding) string {
	block := deskkit.RenderFindingBlock(deskkit.FindingBlockV1{Findings: findings})
	return "Verdict: request-changes\n\nExternal-Prereq-Only: " + summary + "\n\n" + block + "\n"
}

func epqApproveBody(clearances ...string) string {
	var b strings.Builder
	b.WriteString("Verdict: approve\n\n")
	for _, c := range clearances {
		b.WriteString("Cleared-Prereq: " + c + "\n")
	}
	return b.String()
}

func epqReview(state, commit, submittedAt, body string) reviewInfo {
	r := reviewInfo{State: state, CommitID: commit, SubmittedAt: submittedAt, Body: body}
	r.User.Login = reviewerBotDisplay()
	return r
}

// epqSatisfied is the fresh observation an honest reviewer's citation should match.
func epqSatisfied() deskkit.PrereqObservation {
	at, _ := time.Parse(time.RFC3339, epqMergeAt)
	return deskkit.PrereqObservation{
		Object: epqPrereqObject, SatisfyingRef: epqMergeSHA, ObservedAt: at, Readable: true,
	}
}

// withObserver installs a fresh-observation seam for one test and restores it after.
func withObserver(t *testing.T, obs func(deskkit.PrereqCondition) deskkit.PrereqObservation) {
	t.Helper()
	old := observePrereq
	observePrereq = obs
	t.Cleanup(func() { observePrereq = old })
}

// --- Verify row 1 ------------------------------------------------------------

// TestExternalPrerequisiteSameHead — a sole typed prerequisite becoming satisfied allows
// independent re-review at an UNCHANGED head, and the board classifier and the ready gate
// agree about it. This is the POSITIVE path, driven end-to-end through the ready-flip verb.
func TestExternalPrerequisiteSameHead(t *testing.T) {
	f, _ := setupFake(t)
	withObserver(t, func(deskkit.PrereqCondition) deskkit.PrereqObservation { return epqSatisfied() })

	cr := epqCRBody("waiting on "+epqPrereqObject+" to merge", epqExternalFinding("epq-1", epqPrereqObject))
	ap := epqApproveBody("epq-1 " + epqPrereqObject + " " + epqMergeSHA)
	f.reviews = []reviewInfo{
		epqReview("CHANGES_REQUESTED", testHead, epqCRAt, cr),
		epqReview("APPROVED", testHead, epqApproveAt, ap),
	}
	f.status = greenStatus()

	// The board's shared classifier must agree the CR is a DECLARED external-prereq
	// re-review — not a suspected forgery — so the two surfaces do not diverge.
	if !deskkit.ExternalPrereqOnlyDeclared(cr) {
		t.Fatal("board classifier: ExternalPrereqOnlyDeclared(cr) = false, want true (board would mislabel as SUSPECT-APPROVAL)")
	}

	if code := run(readyArgs(exampleRepo)); code != 0 {
		t.Fatalf("ready exit = %d, want 0 (the verified external prerequisite should clear the same-head block)", code)
	}
	if f.flips != 1 {
		t.Fatalf("flips = %d, want 1", f.flips)
	}

	// Same inputs, same direction, from the decision itself: cleared.
	out := clearedByExternalPrereq(f.reviews, testHead, false)
	if !out.declared || !out.decision.Cleared {
		t.Fatalf("decision = %+v, want declared+cleared (ready and board must agree)", out)
	}
}

// --- Verify row 2 ------------------------------------------------------------

// TestExternalPrerequisiteMixedAndForged — mixed content findings, worker-authored
// clearance, quoted markers, unrelated objects and unreadable source data cannot clear the
// rejection.
//
// regression: #3715
func TestExternalPrerequisiteMixedAndForged(t *testing.T) {
	extFinding := epqExternalFinding("epq-1", epqPrereqObject)
	goodCite := "epq-1 " + epqPrereqObject + " " + epqMergeSHA

	t.Run("mixed content finding blocks", func(t *testing.T) {
		withObserver(t, func(deskkit.PrereqCondition) deskkit.PrereqObservation { return epqSatisfied() })
		cr := epqCRBody("waiting on upstream", extFinding, epqContentFinding("code-1"))
		reviews := []reviewInfo{
			epqReview("CHANGES_REQUESTED", testHead, epqCRAt, cr),
			epqReview("APPROVED", testHead, epqApproveAt, epqApproveBody(goodCite)),
		}
		out := clearedByExternalPrereq(reviews, testHead, false)
		if !out.declared || out.decision.Cleared {
			t.Fatalf("decision = %+v, want declared but NOT cleared (mixed content finding)", out)
		}
		if !strings.Contains(out.decision.Reason, "code/content") {
			t.Fatalf("reason = %q, want it to name the code/content blocker", out.decision.Reason)
		}
	})

	// A re-review CR that lists an earlier code finding as resolved is not mixed: only a
	// standing (unresolved) blocking code finding makes it so (#1985).
	t.Run("resolved content finding is not mixed", func(t *testing.T) {
		withObserver(t, func(deskkit.PrereqCondition) deskkit.PrereqObservation { return epqSatisfied() })
		resolved := epqContentFinding("code-1")
		resolved.State = deskkit.StateResolved
		cr := epqCRBody("waiting on upstream", extFinding, resolved)
		reviews := []reviewInfo{
			epqReview("CHANGES_REQUESTED", testHead, epqCRAt, cr),
			epqReview("APPROVED", testHead, epqApproveAt, epqApproveBody(goodCite)),
		}
		if out := clearedByExternalPrereq(reviews, testHead, false); !out.declared || !out.decision.Cleared {
			t.Fatalf("decision = %+v, want declared AND cleared (the only code finding is resolved)", out)
		}
	})

	// A resolved prerequisite is not one the CR still rests on, so a CR whose only
	// prerequisite is resolved enumerates no standing condition — and refuses.
	t.Run("resolved prerequisite is not a declared condition", func(t *testing.T) {
		withObserver(t, func(deskkit.PrereqCondition) deskkit.PrereqObservation { return epqSatisfied() })
		resolvedExt := extFinding
		resolvedExt.State = deskkit.StateResolved
		reviews := []reviewInfo{
			epqReview("CHANGES_REQUESTED", testHead, epqCRAt, epqCRBody("waiting on upstream", resolvedExt)),
			epqReview("APPROVED", testHead, epqApproveAt, epqApproveBody(goodCite)),
		}
		out := clearedByExternalPrereq(reviews, testHead, false)
		if out.decision.Cleared || !strings.Contains(out.decision.Reason, "enumerates no external-prerequisite blocker") {
			t.Fatalf("decision = %+v, want NOT cleared: no standing prerequisite is enumerated", out)
		}
	})

	// Only `resolved` retires an entry: a worker-asserted fix still stands as a blocker.
	t.Run("fixed-awaiting-review content finding still blocks", func(t *testing.T) {
		withObserver(t, func(deskkit.PrereqCondition) deskkit.PrereqObservation { return epqSatisfied() })
		pending := epqContentFinding("code-1")
		pending.State = deskkit.StateFixedAwaitingReview
		cr := epqCRBody("waiting on upstream", extFinding, pending)
		reviews := []reviewInfo{
			epqReview("CHANGES_REQUESTED", testHead, epqCRAt, cr),
			epqReview("APPROVED", testHead, epqApproveAt, epqApproveBody(goodCite)),
		}
		out := clearedByExternalPrereq(reviews, testHead, false)
		if out.decision.Cleared || !strings.Contains(out.decision.Reason, "code/content") {
			t.Fatalf("decision = %+v, want NOT cleared, naming the code/content blocker", out)
		}
	})

	t.Run("worker-authored clearance is ignored", func(t *testing.T) {
		withObserver(t, func(deskkit.PrereqCondition) deskkit.PrereqObservation { return epqSatisfied() })
		cr := epqReview("CHANGES_REQUESTED", testHead, epqCRAt, epqCRBody("waiting", extFinding))
		// A worker login posts the APPROVE + citation — not the reviewer bot.
		worker := reviewInfo{State: "APPROVED", CommitID: testHead, SubmittedAt: epqApproveAt, Body: epqApproveBody(goodCite)}
		worker.User.Login = "assay-worker-app[bot]"
		out := clearedByExternalPrereq([]reviewInfo{cr, worker}, testHead, false)
		if out.decision.Cleared {
			t.Fatalf("decision cleared on a worker-authored citation: %+v", out)
		}
	})

	t.Run("quoted declaration is not a declaration", func(t *testing.T) {
		fenced := "Verdict: request-changes\n\n```\nExternal-Prereq-Only: quoted, not real\n```\n"
		reviews := []reviewInfo{epqReview("CHANGES_REQUESTED", testHead, epqCRAt, fenced)}
		out := clearedByExternalPrereq(reviews, testHead, false)
		if out.declared {
			t.Fatalf("a fenced marker counted as a declaration: %+v", out)
		}
		if deskkit.ExternalPrereqOnlyDeclared(fenced) {
			t.Fatal("ExternalPrereqOnlyDeclared read a fenced marker as declared")
		}
	})

	t.Run("unrelated object cannot clear", func(t *testing.T) {
		withObserver(t, func(deskkit.PrereqCondition) deskkit.PrereqObservation {
			o := epqSatisfied()
			o.Object = "example-org/tracker#999" // a different object than declared
			return o
		})
		cr := epqReview("CHANGES_REQUESTED", testHead, epqCRAt, epqCRBody("waiting", extFinding))
		ap := epqReview("APPROVED", testHead, epqApproveAt, epqApproveBody(goodCite))
		out := clearedByExternalPrereq([]reviewInfo{cr, ap}, testHead, false)
		if out.decision.Cleared {
			t.Fatalf("cleared on an unrelated object: %+v", out)
		}
	})

	// The observation is the declared object's own and is correct; only the citation names
	// something else. A clearance is for the object the rejection declared.
	t.Run("cited object other than the declared one blocks", func(t *testing.T) {
		withObserver(t, func(deskkit.PrereqCondition) deskkit.PrereqObservation { return epqSatisfied() })
		cr := epqReview("CHANGES_REQUESTED", testHead, epqCRAt, epqCRBody("waiting", extFinding))
		ap := epqReview("APPROVED", testHead, epqApproveAt, epqApproveBody("epq-1 example-org/tracker#999 "+epqMergeSHA))
		out := clearedByExternalPrereq([]reviewInfo{cr, ap}, testHead, false)
		if !out.declared || out.decision.Cleared {
			t.Fatalf("decision = %+v, want declared but NOT cleared (the citation names another object)", out)
		}
	})

	t.Run("unreadable source data blocks", func(t *testing.T) {
		withObserver(t, func(deskkit.PrereqCondition) deskkit.PrereqObservation {
			return deskkit.PrereqObservation{Object: epqPrereqObject, Readable: false} // could-not-check
		})
		cr := epqReview("CHANGES_REQUESTED", testHead, epqCRAt, epqCRBody("waiting", extFinding))
		ap := epqReview("APPROVED", testHead, epqApproveAt, epqApproveBody(goodCite))
		out := clearedByExternalPrereq([]reviewInfo{cr, ap}, testHead, false)
		if out.decision.Cleared {
			t.Fatalf("cleared on unreadable evidence: %+v", out)
		}
		if !strings.Contains(out.decision.Reason, "could-not-check") {
			t.Fatalf("reason = %q, want a could-not-check", out.decision.Reason)
		}
	})
}

// --- Verify row 3 ------------------------------------------------------------

// TestExternalPrerequisiteFreshnessAndLanes — wrong revision, a prerequisite predating the
// rejection, a later revocation and a standing security failure continue to block.
//
// regression: #3715
func TestExternalPrerequisiteFreshnessAndLanes(t *testing.T) {
	extFinding := epqExternalFinding("epq-1", epqPrereqObject)
	goodCite := "epq-1 " + epqPrereqObject + " " + epqMergeSHA
	crRev := func(sec bool, obs func(deskkit.PrereqCondition) deskkit.PrereqObservation) externalPrereqOutcome {
		reviews := []reviewInfo{
			epqReview("CHANGES_REQUESTED", testHead, epqCRAt, epqCRBody("waiting", extFinding)),
			epqReview("APPROVED", testHead, epqApproveAt, epqApproveBody(goodCite)),
		}
		return clearedByExternalPrereq(reviews, testHead, sec)
	}

	t.Run("wrong revision blocks", func(t *testing.T) {
		withObserver(t, func(deskkit.PrereqCondition) deskkit.PrereqObservation {
			o := epqSatisfied()
			o.SatisfyingRef = "deadbeefdeadbeefdeadbeefdeadbeefdeadbeef" // not the cited merge sha
			return o
		})
		if out := crRev(false, nil); out.decision.Cleared {
			t.Fatalf("cleared on a wrong revision: %+v", out)
		}
	})

	t.Run("prerequisite predating the rejection blocks", func(t *testing.T) {
		withObserver(t, func(deskkit.PrereqCondition) deskkit.PrereqObservation {
			o := epqSatisfied()
			o.ObservedAt, _ = time.Parse(time.RFC3339, "2026-09-20T09:00:00Z") // BEFORE the CR
			return o
		})
		if out := crRev(false, nil); out.decision.Cleared {
			t.Fatalf("cleared on a prerequisite that predates the rejection: %+v", out)
		}
		if !strings.Contains(crRev(false, nil).decision.Reason, "AFTER the rejection") {
			t.Fatalf("reason did not name the freshness clause")
		}
	})

	t.Run("later revocation blocks", func(t *testing.T) {
		withObserver(t, func(deskkit.PrereqCondition) deskkit.PrereqObservation {
			o := epqSatisfied()
			o.Revoked = true
			return o
		})
		if out := crRev(false, nil); out.decision.Cleared {
			t.Fatalf("cleared despite a later revocation: %+v", out)
		}
	})

	t.Run("standing security failure blocks", func(t *testing.T) {
		withObserver(t, func(deskkit.PrereqCondition) deskkit.PrereqObservation { return epqSatisfied() })
		if out := crRev(true, nil); out.decision.Cleared { // securityFail = true
			t.Fatalf("cleared over a standing Security-Review: fail: %+v", out)
		}
		if !strings.Contains(crRev(true, nil).decision.Reason, "Security-Review") {
			t.Fatalf("reason did not name the security retraction")
		}
	})

	// A citation on an approval submitted before the rejection does not answer it, even when a
	// later approval (which cites nothing) stands over the rejection.
	t.Run("citation predating the rejection blocks", func(t *testing.T) {
		withObserver(t, func(deskkit.PrereqCondition) deskkit.PrereqObservation { return epqSatisfied() })
		out := clearedByExternalPrereq([]reviewInfo{
			epqReview("APPROVED", testHead, "2026-09-21T09:30:00Z", epqApproveBody(goodCite)),
			epqReview("CHANGES_REQUESTED", testHead, epqCRAt, epqCRBody("waiting", extFinding)),
			epqReview("APPROVED", testHead, epqApproveAt, epqApproveBody()),
		}, testHead, false)
		if !out.declared || out.decision.Cleared {
			t.Fatalf("decision = %+v, want declared but NOT cleared (the citation is older than the rejection)", out)
		}
	})

	// The LAST rejection at the head is the standing one. When it declares no prerequisite, it
	// cancels an earlier declaration and only the ordinary rule applies. The ready gate and the
	// board's reduction are both asserted, over the same records, so they cannot come apart.
	declared := func(at string) reviewInfo {
		return epqReview("CHANGES_REQUESTED", testHead, at, epqCRBody("waiting", extFinding))
	}
	undeclared := func(at string) reviewInfo {
		return epqReview("CHANGES_REQUESTED", testHead, at, "Verdict: request-changes\n\nThe retry loop never exits.\n")
	}
	approve := func(at string, cites ...string) reviewInfo {
		return epqReview("APPROVED", testHead, at, epqApproveBody(cites...))
	}
	for _, tc := range []struct {
		name    string
		reviews []reviewInfo
		stands  bool // the declaration stands, and the pull request flips
	}{
		{"declaration stands with no later rejection (control)",
			[]reviewInfo{declared(epqCRAt), approve(epqApproveAt, goodCite)}, true},
		{"later rejection after the approval cancels the declaration",
			[]reviewInfo{declared(epqCRAt), approve(epqApproveAt, goodCite),
				undeclared("2026-09-21T12:00:00Z"), approve("2026-09-21T13:00:00Z")}, false},
		{"later rejection before the approval cancels the declaration",
			[]reviewInfo{declared(epqCRAt), undeclared("2026-09-21T10:15:00Z"), approve(epqApproveAt, goodCite)}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, _ := setupFake(t)
			withObserver(t, func(deskkit.PrereqCondition) deskkit.PrereqObservation { return epqSatisfied() })
			f.reviews, f.status = tc.reviews, greenStatus()

			if out := clearedByExternalPrereq(tc.reviews, testHead, false); out.declared != tc.stands || out.decision.Cleared != tc.stands {
				t.Errorf("ready decision = %+v, want declared and cleared = %v", out, tc.stands)
			}
			var facts []reviewflow.ReviewFact
			for _, r := range tc.reviews {
				facts = append(facts, reviewflow.ReviewFact{Author: r.User.Login, State: r.State, CommitID: r.CommitID,
					SubmittedAt: r.SubmittedAt, Reviewer: true, ExternalPrereq: deskkit.ExternalPrereqOnlyDeclared(r.Body)})
			}
			st := reviewflow.ReduceReviews(facts, testHead)
			if !st.Blocking || !st.SuspectNoOp || st.ExternalPrereqDeclared != tc.stands {
				t.Errorf("board reduction: blocking=%v suspect=%v declared=%v, want true, true, %v",
					st.Blocking, st.SuspectNoOp, st.ExternalPrereqDeclared, tc.stands)
			}

			code, wantFlips := run(readyArgs(exampleRepo)), 0
			if tc.stands {
				wantFlips = 1
			}
			if (code == 0) != tc.stands || f.flips != wantFlips {
				t.Errorf("ready exit = %d, flips = %d, want flipped = %v", code, f.flips, tc.stands)
			}
		})
	}

	// The honest, fully-satisfied case still clears — so the negatives above are proving a
	// discriminating gate, not one that refuses everything.
	t.Run("fully satisfied clears (control)", func(t *testing.T) {
		withObserver(t, func(deskkit.PrereqCondition) deskkit.PrereqObservation { return epqSatisfied() })
		if out := crRev(false, nil); !out.decision.Cleared {
			t.Fatalf("the fully-satisfied control did NOT clear: %+v", out)
		}
	})
}

// --- Verify row 4 ------------------------------------------------------------

// TestExternalPrerequisiteRestartAndCheckOnly — restart preserves the exact condition and
// observation (the decision is deterministic over the same durable records), and the
// existing check-only behaviour plus the rejection of unchanged content findings remain
// intact.
func TestExternalPrerequisiteRestartAndCheckOnly(t *testing.T) {
	extFinding := epqExternalFinding("epq-1", epqPrereqObject)
	goodCite := "epq-1 " + epqPrereqObject + " " + epqMergeSHA
	reviews := []reviewInfo{
		epqReview("CHANGES_REQUESTED", testHead, epqCRAt, epqCRBody("waiting", extFinding)),
		epqReview("APPROVED", testHead, epqApproveAt, epqApproveBody(goodCite)),
	}

	t.Run("deterministic across restart", func(t *testing.T) {
		withObserver(t, func(deskkit.PrereqCondition) deskkit.PrereqObservation { return epqSatisfied() })
		a := clearedByExternalPrereq(reviews, testHead, false)
		b := clearedByExternalPrereq(reviews, testHead, false) // a "restart": re-derive from the same records
		if a.decision.Cleared != b.decision.Cleared || a.decision.Reason != b.decision.Reason {
			t.Fatalf("non-deterministic decision across restart:\n a=%+v\n b=%+v", a, b)
		}
		if !a.decision.Cleared {
			t.Fatalf("the deterministic case did not clear: %+v", a)
		}
	})

	t.Run("check-only exemption is untouched", func(t *testing.T) {
		// A check-only CR is a DIFFERENT exemption. Its marker still parses, and it is NOT
		// read as an external-prerequisite declaration — the two exemptions never cross-fire.
		checkOnly := "Verdict: request-changes\n\nBlocked-On-Check: changelog\n"
		if deskkit.BlockedOnCheckName(checkOnly) != "changelog" {
			t.Fatal("check-only marker no longer parses — the sibling exemption regressed")
		}
		if deskkit.ExternalPrereqOnlyDeclared(checkOnly) {
			t.Fatal("a check-only CR read as an external-prerequisite declaration")
		}
		out := clearedByExternalPrereq([]reviewInfo{
			epqReview("CHANGES_REQUESTED", testHead, epqCRAt, checkOnly),
		}, testHead, false)
		if out.declared {
			t.Fatalf("check-only CR classified as an external-prereq declaration: %+v", out)
		}
	})

	t.Run("unchanged content findings still block", func(t *testing.T) {
		// A CR with a content blocker and NO external declaration is an ordinary rejection:
		// declared=false, so the unchanged-head rule stands unchanged.
		withObserver(t, func(deskkit.PrereqCondition) deskkit.PrereqObservation { return epqSatisfied() })
		contentCR := "Verdict: request-changes\n\n" +
			deskkit.RenderFindingBlock(deskkit.FindingBlockV1{Findings: []deskkit.Finding{epqContentFinding("code-1")}}) + "\n"
		out := clearedByExternalPrereq([]reviewInfo{
			epqReview("CHANGES_REQUESTED", testHead, epqCRAt, contentCR),
			epqReview("APPROVED", testHead, epqApproveAt, epqApproveBody(goodCite)),
		}, testHead, false)
		if out.declared || out.decision.Cleared {
			t.Fatalf("an unchanged content finding cleared or declared: %+v", out)
		}
	})
}

// TestContentDefectLaneSplit — the deskpost content-defect gate reads the ledger with each
// review's lane taken from its body. The correctness and security reviewers each number
// their own findings, so a security-lane resolution of its A3 must not clear the
// correctness lane's A3, and a body claiming both verdicts resolves neither lane — whether
// or not its block states a lane.
func TestContentDefectLaneSplit(t *testing.T) {
	plantForgeRoster(t)
	login, ok := deskkit.RoleAppLogin("reviewer")
	if !ok {
		t.Fatal("test roster binds no reviewer App")
	}
	finding := func(id, class, state, lane string) string {
		return deskkit.RenderFindingBlock(deskkit.FindingBlockV1{Findings: []deskkit.Finding{{
			ID: id, Lane: lane, Class: class, Severity: deskkit.SeverityBlocking, Blocker: deskkit.BlockerCodeContent,
			State: deskkit.FindingState(state), OriginHead: "h", EvidenceHead: "h", Failure: "repro"}}})
	}
	reviewL := func(marker, class, state, lane string) reviewInfo {
		r := reviewInfo{CommitID: "h", Body: marker + "\n\n" + finding("A3", class, state, lane)}
		r.User.Login = login
		return r
	}
	review := func(marker, class, state string) reviewInfo { return reviewL(marker, class, state, "") }
	const both = "Security-Review: pass\nVerdict: approve"
	corOpen := review("Verdict: request-changes", "stale-dir", "open")
	corDone := review("Verdict: approve", "stale-dir", "resolved")
	secOpen := review("Security-Review: fail", "read-scopes", "open")
	secDone := review("Security-Review: pass", "read-scopes", "resolved")
	bothDone := review(both, "read-scopes", "resolved")
	bothDoneSec := reviewL(both, "read-scopes", "resolved", "security")
	bothDoneCor := reviewL(both, "stale-dir", "resolved", "correctness")

	cases := []struct {
		name    string
		reviews []reviewInfo
		want    bool
	}{
		{"security resolution leaves the correctness A3 open", []reviewInfo{corOpen, secOpen, secDone}, true},
		{"correctness resolution leaves the security A3 open", []reviewInfo{secOpen, corOpen, corDone}, true},
		{"both lanes resolved", []reviewInfo{corOpen, secOpen, secDone, corDone}, false},
		{"a body claiming both verdicts resolves neither lane", []reviewInfo{secOpen, bothDone}, true},
		{"a both-verdict body stating lane security cannot resolve the security A3", []reviewInfo{secOpen, bothDoneSec}, true},
		{"a both-verdict body stating lane correctness cannot resolve the correctness A3", []reviewInfo{corOpen, bothDoneCor}, true},
	}
	for _, tc := range cases {
		if got := hasOpenContentDefect(tc.reviews); got != tc.want {
			t.Errorf("%s: hasOpenContentDefect = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestContentDefectReadGate — the gate re-applies the reviewer write gate's rules on read,
// so a review the App posted outside deskpost cannot slip a block deskpost would have
// refused past the content-defect check, and any record the fold reports could-not-check
// blocks too. Each body below carries only a RESOLVED finding, so a reader that skipped
// these rules would report no open defect.
func TestContentDefectReadGate(t *testing.T) {
	plantForgeRoster(t)
	login, ok := deskkit.RoleAppLogin("reviewer")
	if !ok {
		t.Fatal("test roster binds no reviewer App")
	}
	body := func(id, lane string, sev deskkit.Severity) reviewInfo {
		r := reviewInfo{CommitID: "h", Body: "Verdict: approve\n\n" + deskkit.RenderFindingBlock(deskkit.FindingBlockV1{
			Findings: []deskkit.Finding{{ID: id, Lane: lane, Class: "c", Severity: sev,
				Blocker: deskkit.BlockerCodeContent, State: deskkit.StateResolved, OriginHead: "h", EvidenceHead: "h"}}})}
		r.User.Login = login
		return r
	}
	adv := deskkit.SeverityAdvisory
	cases := []struct {
		name string
		r    reviewInfo
		want bool
	}{
		{"a clean advisory reads clean", body("A1", "", adv), false},
		{"an unknown lane word fails closed", body("A1", "sec", adv), true},
		{"the reserved ambiguous lane fails closed", body("A1", deskkit.LaneAmbiguous, adv), true},
		{"the key separator in an id fails closed", body("security/A1", "", adv), true},
		// Pins the read-side Validate on its own: the fold reads this record cleanly.
		{"a blocking finding with no basis fails closed", body("A1", "", deskkit.SeverityBlocking), true},
		// Pins the fold's could-not-check on its own: Validate accepts a published lane.
		{"a correctness record stating lane security fails closed", body("A1", "security", adv), true},
	}
	for _, tc := range cases {
		if got := hasOpenContentDefect([]reviewInfo{tc.r}); got != tc.want {
			t.Errorf("%s: hasOpenContentDefect = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestReviewLaneNeverEmpty — every body classification maps to a non-empty ledger lane, and
// a body claiming both verdicts maps to the reserved lane no block can name. A lane-less
// reviewer record would take its block's lane.
func TestReviewLaneNeverEmpty(t *testing.T) {
	cases := []struct{ body, want string }{
		{"Verdict: approve", deskkit.LaneCorrectness.Name},
		{"prose with no verdict line", deskkit.LaneCorrectness.Name},
		{"Security-Review: pass", deskkit.LaneSecurity.Name},
		{"Security-Review: fail\nVerdict: request-changes", deskkit.LaneAmbiguous},
	}
	for _, tc := range cases {
		if got := reviewLane(tc.body); got != tc.want {
			t.Errorf("reviewLane(%q) = %q, want %q", tc.body, got, tc.want)
		}
	}
}

// TestLaneGatesAgree is the class guard over the write and read lane gates: for every lane a
// block may name, and for each verdict verb, the write gate admits a block stating that lane
// exactly when the content-defect check reads a lone RESOLVED advisory stating it as clean.
// A lane the write gate admits but the read side reports could-not-check would leave a
// permanent could-not-check entry on any PR whose review stated it. The vocabulary is read
// from deskkit, so a lane added there is covered here without an edit.
func TestLaneGatesAgree(t *testing.T) {
	plantForgeRoster(t)
	login, ok := deskkit.RoleAppLogin("reviewer")
	if !ok {
		t.Fatal("test roster binds no reviewer App")
	}
	verbs := []struct{ kind, marker string }{
		{bodycheck.KindCorrectness, "Verdict: approve"},
		{bodycheck.KindSecurity, "Security-Review: pass"},
	}
	for _, v := range verbs {
		for _, lane := range append([]string{""}, deskkit.FindingLaneNames()...) {
			body := v.marker + "\n\n" + deskkit.RenderFindingBlock(deskkit.FindingBlockV1{Findings: []deskkit.Finding{{
				ID: "A1", Lane: lane, Class: "c", Severity: deskkit.SeverityAdvisory, Blocker: deskkit.BlockerCodeContent,
				State: deskkit.StateResolved, OriginHead: "h", EvidenceHead: "h"}}})
			admitted := findingLaneRefusal([]byte(body), v.kind) == nil
			r := reviewInfo{CommitID: "h", Body: body}
			r.User.Login = login
			readClean := !hasOpenContentDefect([]reviewInfo{r})
			if admitted != readClean {
				t.Errorf("%s verb, block lane %q: write gate admits = %v, read side clean = %v — the gates disagree",
					v.kind, lane, admitted, readClean)
			}
		}
	}
}

// TestContentDefectEmptyLane pins the empty-lane fail-closed on its own: a record whose lane
// could not be established reads as an open defect even when its only finding is a clean,
// resolved advisory that the fold would otherwise read as clean.
func TestContentDefectEmptyLane(t *testing.T) {
	plantForgeRoster(t)
	login, ok := deskkit.RoleAppLogin("reviewer")
	if !ok {
		t.Fatal("test roster binds no reviewer App")
	}
	r := reviewInfo{CommitID: "h", Body: "Verdict: approve\n\n" + deskkit.RenderFindingBlock(deskkit.FindingBlockV1{
		Findings: []deskkit.Finding{{ID: "A1", Class: "c", Severity: deskkit.SeverityAdvisory,
			Blocker: deskkit.BlockerCodeContent, State: deskkit.StateResolved, OriginHead: "h", EvidenceHead: "h"}}})}
	r.User.Login = login
	if contentDefectBy([]reviewInfo{r}, reviewLane) {
		t.Fatal("control: a clean advisory with an established lane read as an open defect")
	}
	if !contentDefectBy([]reviewInfo{r}, func(string) string { return "" }) {
		t.Error("a record with no established lane did not fail closed")
	}
}

// TestContentDefectBlindNeverRetired pins the documented cost of failing closed: a
// could-not-check entry anywhere in the PR's reviewer history keeps the exemption withheld,
// even after the finding it concerns is resolved again at the current head.
func TestContentDefectBlindNeverRetired(t *testing.T) {
	plantForgeRoster(t)
	login, ok := deskkit.RoleAppLogin("reviewer")
	if !ok {
		t.Fatal("test roster binds no reviewer App")
	}
	rev := func(marker, state, evidence string) reviewInfo {
		r := reviewInfo{CommitID: "h2", Body: marker + "\n\n" + deskkit.RenderFindingBlock(deskkit.FindingBlockV1{
			Findings: []deskkit.Finding{{ID: "C1", Class: "c", Severity: deskkit.SeverityBlocking,
				Blocker: deskkit.BlockerCodeContent, State: deskkit.FindingState(state), OriginHead: "h1",
				EvidenceHead: evidence, Failure: "repro"}}})}
		r.User.Login = login
		return r
	}
	opened := rev("Verdict: request-changes", "open", "h2")
	fresh := rev("Verdict: approve", "resolved", "h2")
	stale := rev("Verdict: approve", "resolved", "h1")
	if hasOpenContentDefect([]reviewInfo{opened, fresh}) {
		t.Fatal("control: a finding resolved at the current head still reads open")
	}
	if !hasOpenContentDefect([]reviewInfo{opened, stale, fresh}) {
		t.Error("a superseded stale-head resolution was retired; the documented behaviour keeps it blocking")
	}
}
