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
	// Refused: the prefix with no name, or a "name" that does not start with an
	// ASCII [0-9A-Za-z_] character.
	for _, stamp := range []string{
		"human:",
		"2026-10-25 human:",
		"human:   ",
		"2026-10-25 human: alex", // the "human:" field is bare; "alex" is a separate field
		"human::",
		"human:-",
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
		"human:_", // "_" is in the stamp parser's name class, so it parses to a name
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

// regression: #2282
// TestHumanReviewerNameStart: the name must start with a character the stamp
// parser reads (ASCII [0-9A-Za-z_]). A name that starts with punctuation, an
// invisible character or a non-ASCII character is refused even when a letter
// follows, because the parser cannot name it.
func TestHumanReviewerNameStart(t *testing.T) {
	for _, stamp := range []string{
		"human:-alex",      // leading punctuation
		"human:.alex",      // leading punctuation
		"human:(alex)",     // leading punctuation
		"human:\u200Balex", // leading zero-width space
		"human:\u200Dalex", // leading zero-width joiner
		"human:\uFEFFalex", // leading byte-order mark
		"human:\u3164",     // Hangul filler: a letter that renders blank
		"human:\u0430lex",  // Cyrillic first letter
		"human:\u00E9mile", // Latin-1 first letter
		"human:\uFF41lex",  // fullwidth first letter
		"human:\u0661",     // Arabic-Indic digit
		"2026-10-25 human:\u3164",
	} {
		if HasHumanReviewer(stamp) {
			t.Errorf("HasHumanReviewer(%q) = true; the name must start with ASCII [0-9A-Za-z_]", stamp)
		}
	}
	for _, stamp := range []string{"human:a", "human:Z", "human:0", "human:_x", "human:a\u00E9"} {
		if !HasHumanReviewer(stamp) {
			t.Errorf("HasHumanReviewer(%q) = false; an ASCII-led name must count", stamp)
		}
	}
}
