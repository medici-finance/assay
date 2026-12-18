package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// regression: #9154
func TestBaseIgnoresEvidenceOnlyEdit(t *testing.T) {
	// On merged main the merge-base with origin/main is HEAD, so the brief is
	// in no committed diff and an explicit --base run is could-not-check. A
	// verifier's own uncommitted Evidence row must not change that into a
	// vacuous exit 0: verifyrun runs the rows on the clean tree (exit 2) and a
	// hand re-run after the Evidence edit would otherwise disagree (exit 0).
	root, _, _ := historyFixture(t, []string{"web/fixed.go: fixed-here"}, historyShape{messages: []string{trailer("implement", "alpha/01")}})
	head := mustGitOut(t, root, "rev-parse", "HEAD")
	if got := runConsumers(root, head, "alpha/01"); got != 2 {
		t.Fatalf("clean tree, --base HEAD: got %d, want 2", got)
	}
	appendBrief(t, root, "| 2 | PASS (uncommitted verifier run) |\n")
	if got := runConsumers(root, head, "alpha/01"); got != 2 {
		t.Fatalf("Evidence-only uncommitted edit, --base HEAD: got %d, want 2 (the clean-tree answer)", got)
	}
}

// regression: #9154
func TestBaseCountsBriefBodyEdit(t *testing.T) {
	// The pre-commit authoring loop stays honest: an uncommitted edit to the
	// brief outside its Evidence section is the branch's own work and still
	// puts the brief in the diff.
	root, _, _ := historyFixture(t, []string{"web/fixed.go: fixed-here"}, historyShape{messages: []string{trailer("implement", "alpha/01")}})
	head := mustGitOut(t, root, "rev-parse", "HEAD")
	p := filepath.Join(root, derivedBrief)
	body := readFileT(t, p)
	if !strings.Contains(body, "\n## Evidence\n") {
		t.Fatalf("fixture brief has no Evidence section:\n%s", body)
	}
	mustWrite(t, p, strings.Replace(body, "\n## Evidence\n", "\nAn uncommitted authoring edit.\n\n## Evidence\n", 1))
	if got := runConsumers(root, head, "alpha/01"); got == 2 {
		t.Fatal("an uncommitted edit outside Evidence must still put the brief in the diff, got could-not-check")
	}
}

// regression: #9154
func TestEvidenceOnlyBriefEditShapes(t *testing.T) {
	root, _, _ := historyFixture(t, []string{"web/fixed.go: fixed-here"}, historyShape{messages: []string{trailer("implement", "alpha/01")}})
	rel := filepath.ToSlash(derivedBrief)
	if !evidenceOnlyBriefEdit(root, rel) {
		t.Fatal("an unchanged brief has no change outside Evidence")
	}
	if evidenceOnlyBriefEdit(root, "docs/streams/alpha/brief-99-new.md") {
		t.Fatal("a brief absent from HEAD is not an Evidence-only edit")
	}
	p := filepath.Join(root, derivedBrief)
	body := readFileT(t, p)
	mustWrite(t, p, strings.Replace(body, "\n## Evidence\n", "\n## Notes\n", 1))
	if evidenceOnlyBriefEdit(root, rel) {
		t.Fatal("removing the Evidence heading is not an Evidence-only edit")
	}
}
