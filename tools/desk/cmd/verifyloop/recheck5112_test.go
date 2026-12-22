package main

// recheck5112_test.go — fail-first coverage for the receipt-only recheck lane (#5112).
//
// THE DEFECT. A human/risk-flagged brief whose Evidence is already gathered returned
// awaiting-human from the human arm of classifyItem before the wake state was read, so a complete
// explicit-recheck receipt could never move it. The brief had no lane back into an
// Evidence-only run. The ruling allows exactly one trigger: the latest outcome record is a
// COMPLETE explicit-recheck-with-reason receipt for this repository whose verifier names the
// bound verifier App. The run it admits is Evidence-only and never flip-eligible. Everything else stays awaiting-human.

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/loopengine"
)

const recheckBrief = "example-stream/01"

// filledRiskBrief is a risk sensitive-data, gate:model brief whose Evidence is already gathered.
func filledRiskBrief() string {
	return strings.Replace(planBrief("model", "no", "no", "no", "yes"),
		"<!-- appended at verification time -->\n",
		"<!-- appended at verification time -->\n| 1 | `go test ./...` | 1 | FAIL | 2026-09-19 | assay-verifier-app[bot] |\n", 1)
}

// recheckReceipt is a complete explicit-recheck receipt for the fixture brief.
func recheckRcpt(id, verifier, reason, ts string) deskkit.WakeReceipt {
	return deskkit.NewWakeReceipt(id, "medici-finance/assay", recheckBrief, verifier,
		"verify-fail", "0000abc", nil, map[string]string{"file:pkg/x.go": "rev1"},
		"desk-tools/v1.0.16", deskkit.BlockerImplementation, "#100",
		deskkit.WakeExplicitRecheck, "", reason, ts)
}

// holdReceipt is a complete relevant-input-changed receipt whose inputs are unchanged.
func holdReceipt(id, ts string) deskkit.WakeReceipt {
	return deskkit.NewWakeReceipt(id, "medici-finance/assay", recheckBrief, "assay-verifier-app[bot]",
		"verify-fail", "0000abc", nil, map[string]string{"file:pkg/x.go": "rev1"},
		"desk-tools/v1.0.16", deskkit.BlockerImplementation, "#100",
		deskkit.WakeRelevantInputChanged, "", "", ts)
}

func recheckLoop(root string) *VerifyLoop {
	return &VerifyLoop{Root: root, RootRepo: "medici-finance/assay", Issues: openIssues, Now: fixedClock("2026-09-20T12:00:00Z"),
		WakeReader: fakeWake{revs: map[string]string{"file:pkg/x.go": "rev1"}}}
}

// regression: #5112
func TestRecheckFlaggedDispatches(t *testing.T) {
	plantAllowedRoster(t, "medici-finance/assay")
	for _, gate := range []struct{ name, brief, why string }{
		{"risk sensitive-data", filledRiskBrief(), "risk: sensitive-data"},
		{"gate:human", strings.Replace(filledRiskBrief(), "gate: model", "gate: human", 1), "risk: sensitive-data"},
		{"gate:human only", strings.Replace(strings.Replace(filledRiskBrief(), "gate: model", "gate: human", 1),
			"sensitive-data: yes", "sensitive-data: no", 1), "gate: human"},
	} {
		root := planFixtureRoot(t, map[string]string{"01": gate.brief})
		writeReceipts(t, root, recheckRcpt("r-01", "assay-verifier-app[bot]", "fixture rebuilt", "2026-09-20T00:00:00Z"))
		v := recheckLoop(root)
		disp, reason, _ := dispositionsOf(t, v)
		if disp[recheckBrief] != dispDispatchForEvidence {
			t.Fatalf("%s: classified %v (reason %q); want dispatch-for-evidence", gate.name, disp[recheckBrief], reason[recheckBrief])
		}
		if want := gate.why + "; recheck: fixture rebuilt"; reason[recheckBrief] != want {
			t.Fatalf("%s: reason %q, want %q", gate.name, reason[recheckBrief], want)
		}

		// Evidence-only, never flip-eligible: the plan carries the evidence-only authority at
		// the local tier, and the engine tier stays TierHuman.
		doc, err := buildPlan(v, planOpts{root: root})
		if err != nil {
			t.Fatalf("%s: buildPlan: %v", gate.name, err)
		}
		found := false
		for _, it := range doc.Items {
			if it.ID != recheckBrief {
				continue
			}
			found = true
			if it.Kind != kindForEvidence || it.Authority != authEvidenceOnly || it.Tier != loopengine.TierLocal.String() {
				t.Fatalf("%s: plan item kind=%s authority=%s tier=%s; want %s/%s/%s", gate.name,
					it.Kind, it.Authority, it.Tier, kindForEvidence, authEvidenceOnly, loopengine.TierLocal)
			}
			if !strings.HasPrefix(it.Prompt, "EVIDENCE-ONLY (") || !strings.Contains(it.Prompt, "NEVER flip its status") {
				t.Fatalf("%s: prompt lacks the no-flip clause:\n%s", gate.name, it.Prompt)
			}
		}
		if !found {
			t.Fatalf("%s: plan has no item for %s", gate.name, recheckBrief)
		}
		items, err := v.SelectQueue()
		if err != nil {
			t.Fatal(err)
		}
		for _, it := range items {
			if tier, _ := v.TierPolicy(it); tier != loopengine.TierHuman {
				t.Fatalf("%s: TierPolicy = %v; a flagged brief must stay TierHuman", gate.name, tier)
			}
			cd := &captureDurable{}
			v.DurableSink = cd
			if err := v.Land(loopengine.Result{Item: it, Verdict: loopengine.VerdictRouteHuman}); err != nil {
				t.Fatalf("%s: Land: %v", gate.name, err)
			}
			if cd.flipped {
				t.Fatalf("%s: Land flipped a flagged brief on the recheck lane", gate.name)
			}
		}
	}
}

// regression: #5112
func TestRecheckWithoutTrustHolds(t *testing.T) {
	trusted := "assay-verifier-app[bot]"
	noSchema := recheckRcpt("r-01", trusted, "fixture rebuilt", "2026-09-20T00:00:00Z")
	noSchema.Schema = ""
	noID := recheckRcpt("", trusted, "fixture rebuilt", "2026-09-20T00:00:00Z")
	inputsChanged := holdReceipt("r-01", "2026-09-20T00:00:00Z")
	// A complete, trusted receipt on another predicate that also carries a recheck_reason:
	// only the predicate check holds it. An empty reason would hold it for another cause.
	strayReason := func(predicate string) []deskkit.WakeReceipt {
		rec := recheckRcpt("r-01", trusted, "stray reason", "2026-09-20T00:00:00Z")
		rec.WakePredicate, rec.Deadline = predicate, "2026-09-19T00:00:00Z"
		if !rec.Complete() {
			t.Fatalf("fixture: the %s receipt must be complete", predicate)
		}
		return []deskkit.WakeReceipt{rec}
	}
	verified := recheckRcpt("r-01", trusted, "fixture rebuilt", "2026-09-20T00:00:00Z")
	verified.Outcome = "verified"
	otherRepo := recheckRcpt("r-01", trusted, "fixture rebuilt", "2026-09-20T00:00:00Z")
	otherRepo.Repo = "medici-finance/other"
	absentRepo := recheckRcpt("r-01", trusted, "fixture rebuilt", "2026-09-20T00:00:00Z")
	absentRepo.Repo = ""
	cases := []struct {
		name     string
		roster   bool
		receipts []deskkit.WakeReceipt
		revs     map[string]string
	}{
		{"no receipt", true, nil, nil},
		{"recheck reason empty", true, []deskkit.WakeReceipt{recheckRcpt("r-01", trusted, "  ", "2026-09-20T00:00:00Z")}, nil},
		{"recheck missing schema", true, []deskkit.WakeReceipt{noSchema}, nil},
		{"recheck missing id", true, []deskkit.WakeReceipt{noID}, nil},
		{"stale: newer hold supersedes", true, []deskkit.WakeReceipt{
			recheckRcpt("r-01", trusted, "fixture rebuilt", "2026-09-19T00:00:00Z"),
			holdReceipt("r-02", "2026-09-20T00:00:00Z")}, nil},
		{"untrusted App writer", true, []deskkit.WakeReceipt{recheckRcpt("r-01", "other-app[bot]", "fixture rebuilt", "2026-09-20T00:00:00Z")}, nil},
		{"untrusted human writer", true, []deskkit.WakeReceipt{recheckRcpt("r-01", "ada", "fixture rebuilt", "2026-09-20T00:00:00Z")}, nil},
		{"unbound verifier role", false, []deskkit.WakeReceipt{recheckRcpt("r-01", trusted, "fixture rebuilt", "2026-09-20T00:00:00Z")}, nil},
		{"other predicate fires", true, []deskkit.WakeReceipt{inputsChanged}, map[string]string{"file:pkg/x.go": "rev2"}},
		{"inputs predicate, stray reason", true, strayReason(deskkit.WakeRelevantInputChanged), map[string]string{"file:pkg/x.go": "rev2"}},
		{"action predicate, stray reason", true, strayReason(deskkit.WakeReferencedActionDone), nil},
		{"deadline predicate, stray reason", true, strayReason(deskkit.WakeDeadlineReached), nil},
		{"verified outcome", true, []deskkit.WakeReceipt{verified}, nil},
		{"another repository's receipt", true, []deskkit.WakeReceipt{otherRepo}, nil},
		{"receipt names no repository", true, []deskkit.WakeReceipt{absentRepo}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.roster {
				plantAllowedRoster(t, "medici-finance/assay")
			} else {
				t.Setenv("HOME", t.TempDir())
				deskkit.ReloadConfig()
				t.Cleanup(deskkit.ReloadConfig)
			}
			root := planFixtureRoot(t, map[string]string{"01": filledRiskBrief()})
			if c.receipts != nil {
				writeReceipts(t, root, c.receipts...)
			}
			v := recheckLoop(root)
			if c.revs != nil {
				v.WakeReader = fakeWake{revs: c.revs}
			}
			disp, reason, _ := dispositionsOf(t, v)
			if disp[recheckBrief] != dispAwaitingHuman {
				t.Fatalf("classified %v (reason %q); want awaiting-human", disp[recheckBrief], reason[recheckBrief])
			}
		})
	}
	// An unknown root repository cannot bind the receipt, even to one that names no repository.
	plantAllowedRoster(t, "medici-finance/assay")
	root := planFixtureRoot(t, map[string]string{"01": filledRiskBrief()})
	writeReceipts(t, root, absentRepo)
	v := recheckLoop(root)
	v.RootRepo = ""
	if disp, _, _ := dispositionsOf(t, v); disp[recheckBrief] != dispAwaitingHuman {
		t.Errorf("unknown root repository: classified %v; want awaiting-human", disp[recheckBrief])
	}
}

// The receipt binds to the scanned root's own repository: a configured root's Repo when the plan
// runs over configured roots, else the home repository. The match ignores case.
// regression: #5112
func TestRecheckRootBinding(t *testing.T) {
	plantAllowedRoster(t, "medici-finance/assay", "medici-finance/other")
	const home, second = "medici-finance/assay", "medici-finance/other"
	for _, c := range []struct {
		name, configured, receipt string
		want                      disposition
	}{
		{"configured root, its own receipt", second, second, dispDispatchForEvidence},
		{"configured root, home receipt", second, home, dispAwaitingHuman},
		{"configured root, no repo", second, "", dispAwaitingHuman},
		{"home root, mixed case", "", "Medici-Finance/Assay", dispDispatchForEvidence},
		{"configured root, mixed case", second, "Medici-Finance/Other", dispDispatchForEvidence},
	} {
		root := planFixtureRoot(t, map[string]string{"01": filledRiskBrief()})
		rec := recheckRcpt("r-01", "assay-verifier-app[bot]", "fixture rebuilt", "2026-09-20T00:00:00Z")
		rec.Repo = c.receipt
		writeReceipts(t, root, rec)
		v, id := recheckLoop(root), recheckBrief
		if c.configured != "" {
			v.Roots = []deskkit.RootConfig{{Repo: c.configured, Path: root}}
			id = c.configured + ":" + recheckBrief
		}
		disp, reason, _ := dispositionsOf(t, v)
		if got, ok := disp[id]; !ok || got != c.want {
			t.Errorf("%s: classified %v (found %v, reason %q); want %v", c.name, got, ok, reason[id], c.want)
		}
	}
}

// regression: #5112
func TestRecheckLaneGuards(t *testing.T) {
	marked := map[string]string{"evidence_empty": "no", "recheck_receipt": "fixture rebuilt"}
	with := func(k, v string) map[string]string {
		m := map[string]string{}
		for key, val := range marked {
			m[key] = val
		}
		m[k] = v
		return m
	}
	cases := []struct {
		name string
		it   loopengine.Item
		want disposition
	}{
		{"marked + gathered -> for-evidence",
			item("s/01", "model", loopengine.RiskFlags{Irreversible: true}, marked), dispDispatchForEvidence},
		{"marked + unknown Evidence -> awaiting-human",
			item("s/02", "human", loopengine.RiskFlags{}, map[string]string{"recheck_receipt": "x"}), dispAwaitingHuman},
		{"marked + in-repair -> awaiting-human",
			item("s/03", "human", loopengine.RiskFlags{}, with("in_repair", "repair/1")), dispAwaitingHuman},
		{"marked + online lane -> awaiting-human",
			item("s/04", "human", loopengine.RiskFlags{}, with("verify_lane", "cluster")), dispAwaitingHuman},
		{"wake fire alone -> awaiting-human",
			item("s/05", "human", loopengine.RiskFlags{}, map[string]string{"evidence_empty": "no", "wake_state": "fire", "wake_reason": "recheck: x"}), dispAwaitingHuman},
		{"empty Evidence path unchanged",
			item("s/06", "human", loopengine.RiskFlags{}, map[string]string{"evidence_empty": "yes"}), dispDispatchForEvidence},
	}
	v := &VerifyLoop{}
	for _, c := range cases {
		tier, _ := v.TierPolicy(c.it)
		if got, _ := classifyItem(c.it, tier); got != c.want {
			t.Errorf("%s: classified %v, want %v", c.name, got, c.want)
		}
	}
	if _, reason := classifyItem(cases[5].it, loopengine.TierHuman); reason != "gate: human" {
		t.Errorf("empty-Evidence reason = %q, want \"gate: human\" (unchanged)", reason)
	}
}
