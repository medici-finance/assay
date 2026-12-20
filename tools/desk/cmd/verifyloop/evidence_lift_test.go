package main

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/loopengine"
)

// A human-gated or irreversible PASS the close gate would refuse for a missing
// witness is planned as DISPATCH-FOR-EVIDENCE (a fail-first verifyrun for the
// named rows), not as a sign-off ask; a brief whose witnesses are present still
// routes to the driver.

// regression: #9453
func TestPlanCloseGapEvidence(t *testing.T) {
	root := flowRoot(t)
	stubPreflight(t, func(string) error { return nil })
	t.Setenv(deskkit.RootsEnv, "")
	serveBase(t, map[string][]baseRow{root: flowGolden(t)})
	doc, _ := planJSON(t, "--root", root, "--base-queue")
	by := map[string]planItem{}
	for _, it := range doc.Items {
		by[it.ID] = it
	}
	for _, id := range []string{"flowq/11", "flowq/12"} {
		it := by[id]
		if it.Disposition != dispDispatchForEvidence.String() || it.Authority != authEvidenceOnly || it.Kind != kindForEvidence {
			t.Errorf("%s: disposition/kind/authority = %q/%q/%q, want Evidence-only dispatch", id, it.Disposition, it.Kind, it.Authority)
		}
		if it.Overlay != dispAwaitingHuman.String() {
			t.Errorf("%s: overlay %q, want the lifted %q recorded", id, it.Overlay, dispAwaitingHuman)
		}
		if !strings.Contains(it.Prompt, "statusgen verifyrun --fail-first --brief") || !strings.Contains(it.Prompt, "#1") {
			t.Errorf("%s: prompt does not carry the fail-first run for the named rows:\n%s", id, it.Prompt)
		}
	}
	for _, id := range []string{"flowq/01", "flowq/10"} {
		if it := by[id]; it.Disposition != dispAwaitingHuman.String() || it.Authority == authFlip {
			t.Errorf("%s: witnesses present, disposition/authority = %q/%q, want %q", id, it.Disposition, it.Authority, dispAwaitingHuman)
		}
	}
}

// regression: #9453
func TestBaseLiftsOnlyAwaiting(t *testing.T) {
	it := loopengine.Item{ID: "flowq/11"}
	look := func(class string, valid bool) *baseLookup {
		return &baseLookup{state: "canonical", rows: map[string]baseRow{
			"flowq/11": {Brief: "flowq/11", QueueVersion: queueContractVersion, QueueClass: class, QueueValid: valid,
				QueueNextAct: "gather the close-gate witnesses before sign-off: run `statusgen verifyrun --fail-first --brief b.md`"},
		}}
	}
	if got, why, _ := applyBase(it, dispAwaitingHuman, "overlay", look("dispatch-for-evidence", true)); got != dispDispatchForEvidence ||
		!strings.Contains(why, "verifyrun --fail-first") {
		t.Errorf("awaiting-human under an Evidence base = %v (%q), want dispatch-for-evidence naming the run", got, why)
	}
	// Never a lift to flip dispatch, never of another hold, never on an invalid row.
	if got, _, _ := applyBase(it, dispStuckFlip, "overlay", look("dispatch-for-evidence", true)); got != dispStuckFlip {
		t.Errorf("stuck-flip under an Evidence base = %v, want it kept", got)
	}
	if got, _, _ := applyBase(it, dispAwaitingHuman, "overlay", look("dispatch-for-evidence", false)); got == dispDispatchForEvidence || got == dispDispatch {
		t.Errorf("awaiting-human under an invalid Evidence row = %v, want no lift", got)
	}
	if got, _, _ := applyBase(it, dispDispatch, "r", look("dispatch-for-evidence", true)); got == dispDispatch {
		t.Errorf("flip dispatch under an Evidence base = %v, want it demoted", got)
	}
}
