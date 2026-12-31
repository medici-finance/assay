package deskkit_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/domain"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/graphtest"
	"github.com/medici-finance/assay/workflow/contract"
)

var (
	ctx  = context.Background()
	push = contract.DispatchEffect{Kind: "push", Target: "branch"}
)

func admit(t *testing.T, w *graphtest.World) deskkit.GraphDispatch {
	t.Helper()
	d, err := w.Binding.Admit(ctx, graphtest.Item)
	if err != nil {
		t.Fatalf("admit: %v", err)
	}
	return d
}

func launch(t *testing.T, w *graphtest.World) deskkit.DispatchReceipt {
	t.Helper()
	d := admit(t, w)
	if d.Outcome != deskkit.GraphLaunch {
		t.Fatalf("outcome = %q, want launch", d.Outcome)
	}
	if err := w.Binding.Launch(ctx, d.Receipt); err != nil {
		t.Fatalf("launch: %v", err)
	}
	return d.Receipt
}

// holds asserts that err is a hold with the given reason, and that nothing was reserved.
func holds(t *testing.T, err error, reason string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), reason) {
		t.Fatalf("err = %v, want a hold for %q", err, reason)
	}
	if c := deskkit.ExitCodeOf(err); c != deskkit.ExitRefused && c != deskkit.ExitUnverifiable {
		t.Fatalf("exit code = %d, want a refusal or could-not-check", c)
	}
}

// regression: F-graph-admission-flow
func TestGraphAdmission(t *testing.T) {
	t.Run("flow", func(t *testing.T) {
		w := graphtest.New(t)
		d := admit(t, w)
		if d.Outcome != deskkit.GraphLaunch || w.Reserved != 1 || w.Entry(1).State != deskkit.GraphReserved {
			t.Fatalf("outcome %q, reserved %d, entry %q", d.Outcome, w.Reserved, w.Entry(1).State)
		}
		// Reporter text that calls itself trusted reaches the packet unresolved, and no credential
		// material reaches it at all.
		packet := string(d.Packet)
		if !strings.Contains(packet, `"disposition":"unresolved"`) {
			t.Errorf("packet promoted copied reporter text: %s", packet)
		}
		for _, word := range []string{"ghp_", "PRIVATE KEY", "GH_TOKEN"} {
			if strings.Contains(packet, word) {
				t.Errorf("packet holds %q", word)
			}
		}
		if err := w.Binding.Launch(ctx, d.Receipt); err != nil {
			t.Fatal(err)
		}
		holds(t, w.Binding.Launch(ctx, d.Receipt), "not-reserved")
		if err := w.Perform(d.Receipt, push); err != nil {
			t.Fatal(err)
		}
		committed := false
		res := deskkit.GraphResult{Candidate: w.State.Record.Candidate, Artifacts: []string{"artifact/example/1"}}
		if err := w.Binding.Accept(ctx, d.Receipt, res, func() error { committed = true; return nil }); err != nil {
			t.Fatal(err)
		}
		if !committed || w.Entry(1).State != deskkit.GraphAccepted {
			t.Fatalf("committed %v, entry %q", committed, w.Entry(1).State)
		}
	})
	t.Run("outside the cohort", func(t *testing.T) {
		w := graphtest.New(t)
		var none *deskkit.GraphBinding
		for _, b := range []*deskkit.GraphBinding{none, w.Binding} {
			d, err := b.Admit(ctx, "another--01")
			if err != nil || d.Outcome != deskkit.GraphUnbound || w.Reserved != 0 {
				t.Fatalf("outcome %q, reserved %d, err %v", d.Outcome, w.Reserved, err)
			}
		}
	})
	t.Run("failed commit accepts nothing", func(t *testing.T) {
		w := graphtest.New(t)
		r := launch(t, w)
		boom := errors.New("write failed")
		err := w.Binding.Accept(ctx, r, deskkit.GraphResult{Candidate: r.Candidate}, func() error { return boom })
		if !errors.Is(err, boom) || w.Entry(1).State != deskkit.GraphLaunched {
			t.Fatalf("err %v, entry %q", err, w.Entry(1).State)
		}
	})
}

// Every input that is missing, stale, revoked or about something else holds, and reserves nothing.
//
// regression: F-graph-admission-holds
func TestGraphAdmissionHolds(t *testing.T) {
	for _, c := range []struct {
		name, reason string
		change       func(*testing.T, *graphtest.World)
	}{
		{"incomplete binding", "binding is incomplete", func(_ *testing.T, w *graphtest.World) { w.Binding.Facts = nil }},
		{"cohort unreadable", "could-not-check cohort", func(_ *testing.T, w *graphtest.World) {
			w.Binding.Assignment = func(context.Context, string) (deskkit.GraphAssignment, bool, error) {
				return deskkit.GraphAssignment{}, false, errors.New("unreadable")
			}
		}},
		{"launch policy wider than an agent lane", "launch-policy", func(_ *testing.T, w *graphtest.World) { w.Binding.LaunchAt = deskkit.AdmitHumanLed }},
		{"facts unavailable, with age", "could-not-check facts: source observed 1m0s ago", func(_ *testing.T, w *graphtest.World) { w.FactsErr = errors.New("source down") }},
		{"facts stale, with age", "facts-stale: source observed 48h0m0s ago", func(_ *testing.T, w *graphtest.World) { w.Facts.ObservedAt = w.Now.Add(-48 * time.Hour) }},
		{"mandatory check stale, with age", "could-not-check budget: source observed 25h0m0s ago", func(_ *testing.T, w *graphtest.World) {
			for i := range w.Facts.Assessment.Facts {
				if w.Facts.Assessment.Facts[i].Check == deskkit.HardBudget {
					w.Facts.Assessment.Facts[i].ObservedAt = w.Now.Add(-25 * time.Hour)
				}
			}
		}},
		{"mandatory check missing", "hard-missing:authority", func(_ *testing.T, w *graphtest.World) { w.Facts.Assessment.Facts = w.Facts.Assessment.Facts[1:] }},
		{"stopped", "stop-flag", func(_ *testing.T, w *graphtest.World) { w.State.Stopped = true }},
		{"lease ended", "lease-expired", func(_ *testing.T, w *graphtest.World) { w.State.LeaseExpires = w.Now }},
		{"another backend", "backend-not-assigned", func(_ *testing.T, w *graphtest.World) { w.Held.Backend = "other-backend" }},
		{"another attempt", "assignment-moved", func(_ *testing.T, w *graphtest.World) { w.Held.Work.Attempt += "0" }},
		{"another owner", "principal-not-assigned", func(_ *testing.T, w *graphtest.World) { w.State.Owner = "principal:bob" }},
		{"operation revoked", "operation-revoked: push", func(_ *testing.T, w *graphtest.World) { w.State.RevokedOperations = []string{"push"} }},
		{"category revoked", "category-revoked", func(_ *testing.T, w *graphtest.World) { w.Facts.Assessment.Category = "schema-migration" }},
		{"supervised lane without that policy", "admission: supervised-agent", func(_ *testing.T, w *graphtest.World) { w.Facts.Assessment.Category = "dependency-bump" }},
		{"head moved after the facts were read", "context-subject", func(_ *testing.T, w *graphtest.World) {
			w.BeforeTx = func(w *graphtest.World) { w.State.Record.Candidate.Commit = strings.Repeat("9", 40) }
		}},
		{"contract changed", "contract-changed", func(_ *testing.T, w *graphtest.World) { w.State.ContractDigest = "sha256:" + strings.Repeat("9", 64) }},
		{"assessment of other work", "assessment-subject", func(_ *testing.T, w *graphtest.World) { w.Facts.Assessment.Subject = "example-org/widgets#12" }},
		{"not eligible", "not-eligible", func(_ *testing.T, w *graphtest.World) {
			e := *w.Facts.Contract.Eligibility
			e.Verdict = "blocked"
			w.Facts.Contract.Eligibility = &e
		}},
		{"human node", "human-node", func(t *testing.T, w *graphtest.World) {
			v := graphtest.View(t, "valid", "merge")
			w.Facts.Contract.Role = v.Role
		}},
		{"instance of another Cell", "instance-cross-cell", func(t *testing.T, w *graphtest.World) {
			w.Facts.Contract = graphtest.View(t, "cross-cell", "implement")
		}},
		{"reporter text recorded as trusted", "instance-trust-not-authoritative", func(t *testing.T, w *graphtest.World) {
			w.Facts.Contract = graphtest.View(t, "reporter-trust-promoted", "implement")
		}},
		{"reservation unknown", "could-not-check reservation", func(_ *testing.T, w *graphtest.World) {
			w.Reserve = func(deskkit.DispatchReceipt) (string, error) { return "", errors.New("timeout") }
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := graphtest.New(t)
			c.change(t, w)
			_, err := w.Binding.Admit(ctx, graphtest.Item)
			holds(t, err, c.reason)
			if w.Reserved != 0 || len(w.State.Entries) != 0 {
				t.Fatalf("a held dispatch left %d reservations and %d entries", w.Reserved, len(w.State.Entries))
			}
		})
	}
}

// The provider refuses a caller that skipped admission, however well-formed its receipt is.
//
// regression: F-graph-admission-bypass
func TestGraphAdmissionDirectBypassDenied(t *testing.T) {
	other := graphtest.New(t)
	forged := launch(t, other) // valid elsewhere: this world's authority never recorded it

	w := graphtest.New(t)
	holds(t, w.Perform(forged, push), "not-admitted")
	holds(t, w.Perform(deskkit.DispatchReceipt{GraphAssignment: w.Held}, push), "not-admitted")
	if err := w.Binding.Accept(ctx, forged, deskkit.GraphResult{Candidate: forged.Candidate}, func() error {
		t.Error("a bypassed result was committed")
		return nil
	}); err == nil {
		t.Error("a bypassed result was accepted")
	}

	r := admit(t, w).Receipt
	holds(t, w.Perform(r, push), "not-launched")
	if err := w.Binding.Launch(ctx, r); err != nil {
		t.Fatal(err)
	}
	altered := r
	altered.Operations = append(slices.Clone(r.Operations), "review")
	holds(t, w.Perform(altered, push), "not-admitted")
	holds(t, w.Perform(r, contract.DispatchEffect{Kind: "push", Target: "main"}), "effect-undeclared")
	holds(t, w.Perform(r, contract.DispatchEffect{Kind: "push", Target: "merge-commit"}), "human-floor:merge")
	w.State.RevokedOperations = []string{"push"}
	holds(t, w.Perform(r, push), "operation-revoked")
	if len(w.Effects) != 0 {
		t.Fatalf("the provider performed %v", w.Effects)
	}
	w.State.RevokedOperations = nil
	if err := w.Perform(r, push); err != nil || len(w.Effects) != 1 {
		t.Fatalf("the admitted effect: %v, performed %v", err, w.Effects)
	}
}

// The receipt records the policy, the advice and the inputs, not only the lane they led to.
//
// regression: F-graph-admission-receipt
func TestGraphAdmissionDispatchReceipt(t *testing.T) {
	w := graphtest.New(t)
	w.Facts.Assessment.Advice = []deskkit.AdvisoryAssessment{{
		Dimension: "semantic-risk",
		Prediction: deskkit.Prediction{Subject: w.Facts.Assessment.Subject, ProviderVersion: "provider/example@1",
			CalibratorVersion: "calibrator/example@1", EvidenceRefs: []string{"example-evidence://advice"}},
	}}
	r := admit(t, w).Receipt
	if r.Admission.Decision != string(deskkit.AdmitBoundedAgentWork) || r.Admission.PolicyVersion != "example-admission-policy-1" ||
		r.Admission.InputDigest != r.Fingerprint {
		t.Errorf("admission = %+v", r.Admission)
	}
	if len(r.Predictions) != 1 || r.Predictions[0].ProviderVersion != "provider/example@1" || r.Predictions[0].Digest == "" {
		t.Errorf("predictions = %+v", r.Predictions)
	}
	if r.Reason != "new-work" || r.GraphAssignment != w.Held || r.Candidate != w.State.Record.Candidate ||
		r.AcceptanceVersion != 3 || r.Profiles != w.Facts.Profiles || !slices.Equal(r.Operations, []string{"pr-open", "push"}) {
		t.Errorf("receipt = %+v", r)
	}
	for name, v := range map[string]string{"fingerprint": r.Fingerprint, "contract": r.ContractDigest, "admission policy": r.AdmissionPolicyDigest,
		"contract policy": r.ContractPolicyRevision, "evaluation policy": r.EvaluationPolicyDigest, "reservation": r.Reservation} {
		if v == "" {
			t.Errorf("no %s reference", name)
		}
	}
	b, err := json.Marshal(r)
	var back deskkit.DispatchReceipt
	if err != nil || json.Unmarshal(b, &back) != nil || back.Fingerprint != r.Fingerprint {
		t.Errorf("the receipt does not survive its own encoding: %v", err)
	}
}

// Duplicate ticks launch once. A failed launch is retried as a new attempt, an unknown one is not
// replayed, and a changed input is new work.
//
// regression: F-graph-admission-duplicate
func TestGraphAdmissionDuplicateAndRetry(t *testing.T) {
	w := graphtest.New(t)
	first := launch(t, w)
	for range 3 {
		if d := admit(t, w); d.Outcome != deskkit.GraphCoalesced || d.Receipt.Reservation != first.Reservation || d.Packet != nil {
			t.Fatalf("a duplicate tick gave %q", d.Outcome)
		}
	}
	if w.Reserved != 1 {
		t.Fatalf("reserved %d times", w.Reserved)
	}

	if err := w.Binding.Settle(ctx, first, false, "launch failed"); err != nil {
		t.Fatal(err)
	}
	_, err := w.Binding.Admit(ctx, graphtest.Item)
	holds(t, err, "attempt-used")
	w.NextAttempt(t, 2)
	second := launch(t, w)
	if second.Reason != "retry" || second.Work.Attempt == first.Work.Attempt || second.Fingerprint != first.Fingerprint || w.Reserved != 2 {
		t.Fatalf("retry = %+v, reserved %d", second, w.Reserved)
	}

	if err := w.Binding.Settle(ctx, second, true, "connection lost"); err != nil {
		t.Fatal(err)
	}
	w.NextAttempt(t, 3)
	_, err = w.Binding.Admit(ctx, graphtest.Item)
	holds(t, err, "launch-outcome-unknown")

	// A changed input while an attempt runs is held, not started beside it.
	w = graphtest.New(t)
	launch(t, w)
	w.NextAttempt(t, 2)
	w.Facts.Profiles.Prompt = "prompt/example@2"
	_, err = w.Binding.Admit(ctx, graphtest.Item)
	holds(t, err, "attempt-in-flight")
}

// The head moves after the result was produced. The comparison and the write share a transaction,
// so the result is kept for revalidation and never accepted.
//
// regression: F-graph-admission-moved-head
func TestGraphAdmissionMovedHeadAtAcceptance(t *testing.T) {
	w := graphtest.New(t)
	r := launch(t, w)
	produced := deskkit.GraphResult{Candidate: r.Candidate, Artifacts: []string{"artifact/example/1"}}

	// Every source agrees on the new head; only the result still speaks for the old one.
	moved := r.Candidate
	moved.Commit = strings.Repeat("9", 40)
	w.State.Record.Candidate = moved
	acc := *w.State.Record.Acceptance
	acc.Candidate = moved
	w.State.Record.Acceptance = &acc
	w.Facts.Judged.Candidate = moved
	w.Facts.Assessment.SubjectRevision = moved.Commit
	for _, c := range []*domain.EvaluationContext{&w.Facts.Evaluated, &w.Facts.Current} {
		c.Candidate, c.Acceptance.Candidate = moved, moved
	}
	w.Facts.Claims[0].Candidate = moved
	w.Trust(w.Facts.Claims[0])

	err := w.Binding.Accept(ctx, r, produced, func() error { t.Error("a stale result was committed"); return nil })
	holds(t, err, "head-moved: the result")
	if e := w.Entry(1); e.State != deskkit.GraphRevalidate || !slices.Equal(e.Artifacts, produced.Artifacts) {
		t.Fatalf("entry = %q with %v", e.State, e.Artifacts)
	}
	w.NextAttempt(t, 2)
	if again := launch(t, w); again.Reason != "revalidation" {
		t.Fatalf("reason = %q", again.Reason)
	}
	// The same comparison protects a claim that moved: that caller cannot even mark the entry.
	w.State.ClaimGeneration++
	holds(t, w.Binding.Accept(ctx, w.Entry(2).Receipt, deskkit.GraphResult{Candidate: moved}, func() error {
		t.Error("a fenced result was committed")
		return nil
	}), "claim-generation-stale")
	if w.Entry(2).State != deskkit.GraphLaunched {
		t.Fatalf("a fenced caller changed the entry to %q", w.Entry(2).State)
	}
}

// Time and access change while every source digest stays the same.
//
// regression: F-graph-admission-context
func TestAdmissionContext(t *testing.T) {
	if d := admit(t, graphtest.New(t)); d.Outcome != deskkit.GraphLaunch {
		t.Fatalf("a current context gave %q", d.Outcome)
	}
	for _, c := range []struct {
		name, reason string
		change       func(*graphtest.World)
	}{
		{"expired", "context-expired", func(w *graphtest.World) {
			w.Now = w.Now.Add(30 * time.Minute)
			w.State.LeaseExpires = w.Now.Add(time.Minute)
		}},
		{"access changed at the source", "access-epoch", func(w *graphtest.World) { w.State.AccessEpoch++ }},
		{"access changed in the context", "context-currency-changed", func(w *graphtest.World) {
			w.Facts.Current.AccessEpoch++
			w.State.AccessEpoch++
		}},
		{"incomplete", "context-", func(w *graphtest.World) { w.Facts.Current.Coverage = "partial" }},
		{"policy changed", "context-inputs-changed", func(w *graphtest.World) {
			w.Facts.Current.PolicyDigest = "sha256:" + strings.Repeat("a", 64)
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := graphtest.New(t)
			c.change(w)
			// The cached eligibility still says yes. It must not matter.
			if w.Facts.Contract.Eligibility.Verdict != "eligible" {
				t.Fatal("setup: the cached verdict is not eligible")
			}
			_, err := w.Binding.Admit(ctx, graphtest.Item)
			holds(t, err, c.reason)
		})
	}
	// An admission does not outlive its context: the same check runs again at the effect.
	w := graphtest.New(t)
	r := launch(t, w)
	w.State.AccessEpoch++
	holds(t, w.Perform(r, push), "access-epoch")
}

// Independence is a property of corroborated principals, not of role labels, keys or claims.
//
// regression: F-graph-admission-duty
func TestAdmissionDuty(t *testing.T) {
	world := func(t *testing.T, review string, trust bool) *graphtest.World {
		w := graphtest.New(t)
		w.Binding.Duties[0].Against = []string{"review"}
		p := w.Claim(t, review, "review")
		w.Facts.Claims = append(w.Facts.Claims, p)
		if trust {
			w.Trust(p)
		}
		return w
	}
	admit(t, world(t, "review-independent", true))
	for _, c := range []struct {
		name, review string
		trust        bool
		reason       string
	}{
		{"one principal, two role labels", "review-overlap", true, "principal-overlap"},
		{"lineage not corroborated", "review-uncorroborated", true, "uncorroborated"},
		{"provenance the source never recorded", "review-independent", false, "provenance-"},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := world(t, c.review, c.trust)
			_, err := w.Binding.Admit(ctx, graphtest.Item)
			holds(t, err, c.reason)
			if c.reason == "principal-overlap" {
				if a, r := w.Facts.Claims[0], w.Facts.Claims[1]; a.Duty == r.Duty || a.Key == r.Key {
					t.Fatal("setup: the two records must differ in role and key")
				}
			}
		})
	}
	// The model-facing check is bypassed: a caller goes to the provider with a receipt it holds,
	// after the reviewer turned out to be the author.
	w := world(t, "review-independent", true)
	r := launch(t, w)
	overlap := w.Claim(t, "review-overlap", "review")
	w.Facts.Claims[1] = overlap
	w.Trust(overlap)
	holds(t, w.Perform(r, push), "principal-overlap")
	if len(w.Effects) != 0 {
		t.Fatalf("the provider performed %v", w.Effects)
	}
}

// An agent node that declares an ordinary dispatch onto a merge commit asks for a merge. The view
// is built by hand because the validator would refuse it; this is the layer below. The instance
// records a decision whose outcome is "merged", and that authorizes nothing either.
//
// regression: F-graph-admission-human-floor
func TestGraphAdmissionHumanFloorMerge(t *testing.T) {
	bypassed := contract.DispatchEffect{Kind: "dispatch", Target: "merge-commit"}
	world := func() *graphtest.World {
		w := graphtest.New(t)
		c := w.Binding.Policy.Categories["docs-change"]
		c.PermittedOperations = append(slices.Clone(c.PermittedOperations), "dispatch")
		w.Binding.Policy.Categories["docs-change"] = c
		w.Facts.Contract.Effects = []contract.DispatchEffect{{Kind: "dispatch", Target: "branch"}}
		return w
	}
	admit(t, world()) // the category really permits dispatch

	for _, at := range []deskkit.AdmissionDisposition{"", deskkit.AdmitBoundedAgentWork, deskkit.AdmitSupervisedAgent} {
		w := world()
		w.Binding.LaunchAt = at
		w.Facts.Contract.Effects = []contract.DispatchEffect{bypassed}
		_, err := w.Binding.Admit(ctx, graphtest.Item)
		holds(t, err, "human-floor:merge")
	}
	w := world()
	w.Facts.Contract.Outputs = append(slices.Clone(w.Facts.Contract.Outputs), " Merge-Commit ")
	_, err := w.Binding.Admit(ctx, graphtest.Item)
	holds(t, err, "human-floor:merge")

	// The effect boundary derives the floor for itself, for a dispatch that was admitted.
	w = world()
	r := launch(t, w)
	w.Facts.Contract.Effects = []contract.DispatchEffect{bypassed}
	holds(t, w.Perform(r, bypassed), "human-floor:merge")
}
