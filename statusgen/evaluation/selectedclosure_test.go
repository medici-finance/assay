package evaluation

import "testing"

func TestSelectedClosureProfiles(t *testing.T) {
	good := SelectedClosure{Status: "verified", Stamp: "2026-10-25 human:fixture", Claims: []ClosureClaim{{ID: "1", State: "pass"}}}
	if e := ValidateSelectedClosure(good); e != nil {
		t.Fatal(e)
	}
	bad := good
	bad.Claims = []ClosureClaim{{ID: "1", State: "author-added"}}
	if ValidateSelectedClosure(bad) == nil {
		t.Fatal("supplemental-only rows granted acceptance")
	}
	bad = good
	bad.Stamp = "2026-10-25 model:fixture"
	bad.HumanRows = []string{"1"}
	if ValidateSelectedClosure(bad) == nil {
		t.Fatal("human row admitted under model stamp")
	}
	bad = good
	bad.FailFirstProblems = []string{"missing Base"}
	if ValidateSelectedClosure(bad) == nil {
		t.Fatal("fail-first refusal erased")
	}
	if FailFirstProblem(FailFirst{Required: true, Found: true, State: "unsupported"}) == "" {
		t.Fatal("unsupported Base state admitted")
	}
}

// regression: #2282
func TestHumanReviewerNeedsName(t *testing.T) {
	// Refused: the prefix with no name, or a "name" with no letter or digit.
	for _, stamp := range []string{
		"human:",
		"2026-10-25 human:",
		"human:   ",
		"2026-10-25 human: alex", // the "human:" field is bare; "alex" is a separate field
		"human::",
		"human:-",
		"human:_",
		"human:\u200B",
		"reviewed by human: and nobody",
	} {
		if HasHumanReviewer(stamp) {
			t.Errorf("HasHumanReviewer(%q) = true; a human: prefix with no name names nobody", stamp)
		}
	}
	// Still accepted: every human:<name> form that named a human before.
	for _, stamp := range []string{
		"human:alex",
		"2026-10-25 human:alex",
		"human:alex-b",
		"human:Alex_1",
		"human:7",
		"human:alex,",
		"human:alex:",
		"human:alex (on-behalf-of human:ada)",
		"2026-10-25 opus-verifier; human:ada",
		"human: human:ada",
	} {
		if !HasHumanReviewer(stamp) {
			t.Errorf("HasHumanReviewer(%q) = false; a named human:<name> must still count", stamp)
		}
	}
	// The closure gate reads the same predicate: a bare prefix cannot close a gate:human row.
	bare := SelectedClosure{Status: "verified", Stamp: "2026-10-25 human:", HumanRows: []string{"1"}, Claims: []ClosureClaim{{ID: "1", State: "pass"}}}
	if ValidateSelectedClosure(bare) == nil {
		t.Error("gate:human row admitted under a bare human: stamp")
	}
}
