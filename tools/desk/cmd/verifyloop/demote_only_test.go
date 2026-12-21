package main

import (
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/loopengine"
)

// The canonical base may only demote (DR-desk-tools-45): a dispatch-for-evidence base row
// never promotes an item the overlays hold for a human into model work of any kind.

// regression: #9453
func TestEvidenceBaseNoPromote(t *testing.T) {
	it := loopengine.Item{ID: "flowq/11"}
	look := &baseLookup{state: "canonical", rows: map[string]baseRow{
		"flowq/11": {Brief: "flowq/11", QueueVersion: queueContractVersion, QueueClass: "dispatch-for-evidence", QueueValid: true,
			QueueNextAct: "gather the close-gate witnesses before sign-off: run `statusgen verifyrun --fail-first --brief b.md`"},
	}}
	if got, _, pb := applyBase(it, dispAwaitingHuman, "overlay", look); got != dispAwaitingHuman || pb == nil || pb.Class != "dispatch-for-evidence" {
		t.Errorf("awaiting-human under a dispatch-for-evidence base = %v (base %+v), want awaiting-human with the base recorded", got, pb)
	}
	if got, _, _ := applyBase(it, dispDispatch, "r", look); got == dispDispatch || got == dispDispatchForEvidence {
		t.Errorf("flip dispatch under a dispatch-for-evidence base = %v, want it demoted", got)
	}
}

// regression: #9453
func TestPlanEvidenceNoPromote(t *testing.T) {
	root := flowRoot(t)
	stubPreflight(t, func(string) error { return nil })
	t.Setenv(deskkit.RootsEnv, "")
	serveBase(t, map[string][]baseRow{root: flowGolden(t)})
	doc, _ := planJSON(t, "--root", root, "--base-queue")
	seen := 0
	for _, it := range doc.Items {
		if it.ID != "flowq/11" && it.ID != "flowq/12" {
			continue
		}
		seen++
		if it.Disposition != dispAwaitingHuman.String() || it.Authority == authFlip || it.Authority == authEvidenceOnly || it.Prompt != "" {
			t.Errorf("%s: disposition/authority = %q/%q, want awaiting-human with no model authority", it.ID, it.Disposition, it.Authority)
		}
	}
	if seen != 2 {
		t.Fatalf("plan carried %d of the two dispatch-for-evidence fixtures", seen)
	}
}
