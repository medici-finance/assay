package main

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/testledger"
)

// residueask_test.go — the class guard for an ask a runbook prescribes but this verb refuses.
// docs/incident-refactor-run.md §The one ask prescribes the residue's `needs-decision` body;
// these tests file exactly that body through `deskfile new`, gates unchanged, so a
// prescription and the gates it must pass cannot drift apart again.

const residueClassLine = "Class issue #1: class: example-module — a refused attempt is counted"

var residueRows = []testledger.TriageRow{{
	Test: "TestCharExampleBehaviour", Verdict: "unknown",
	Reason: "the module does something no record explains", MapsTo: "none: no source settles it",
}}

const residueEvidence = "$ sed -n '/^## 3\\./,/^## 4\\./p' docs/investigations/example-oracle.md | grep -E '^[|] *Test'\n" +
	"| TestCharExampleBehaviour | unknown | the module does something no record explains | none: no source settles it |"

// TestResidueAskFilesOnNeedsDecision: the body ResidueAsk renders, which the runbook
// prescribes, files under `needs-decision` and stays there: never refused, never moved to the
// notice lane.
//
// FAIL-FIRST: with ResidueAsk rendering the earlier prescription (the class line, then
// DecisionBody(rows), nothing else), this went red with the refusal a rehearsal run met:
//
//	rc = 5, want 0; out=refused: a `needs-decision` filing must carry a well-formed `### Fork test` block ... no `### Fork test` section found
//
// regression: #8566
func TestResidueAskFilesOnNeedsDecision(t *testing.T) {
	withEnv(t)
	t.Setenv("FAKEGH_SEARCH_HITS", "[]")
	t.Setenv("FAKEGH_LABELS", labelsJSON(t, needsDecisionLabel, deskDecidedLabel))
	ask, err := testledger.ResidueAsk(residueClassLine, residueRows, residueEvidence)
	if err != nil {
		t.Fatalf("ResidueAsk: %v", err)
	}
	rc, out := runCapture([]string{"new", "-R", allowedRepo,
		"--title", "Residue of the example-module refactor oracle: one question",
		"--body-file", bodyFileWith(t, ask), "--label", needsDecisionLabel})
	if rc != deskkit.ExitOK {
		t.Fatalf("rc = %d, want 0; out=%s", rc, out)
	}
	if curForge.filed == nil {
		t.Fatal("the residue ask was not filed")
	}
	got := curForge.finalLabels()
	if !hasLabel(got, needsDecisionLabel) || hasLabel(got, deskDecidedLabel) {
		t.Errorf("final labels %v, want needs-decision and never %s", got, deskDecidedLabel)
	}
	if strings.Contains(curForge.filed.Body, deskDecidedMarker) {
		t.Errorf("the residue ask took the notice lane:\n%s", curForge.filed.Body)
	}
	if n := strings.Count("\n"+curForge.filed.Body, "\n## Question "); n != 1 {
		t.Errorf("filed body has %d `## Question` lines, want 1", n)
	}
}

// TestResidueAskWithoutForkTestRefused pins the other half: the gate is unchanged, so the
// earlier prescription (no fork-test block) is still refused. A fix that loosened the gate
// instead of the prescription turns this red.
//
// regression: #8566
func TestResidueAskWithoutForkTestRefused(t *testing.T) {
	withEnv(t)
	t.Setenv("FAKEGH_SEARCH_HITS", "[]")
	t.Setenv("FAKEGH_LABELS", labelsJSON(t, needsDecisionLabel))
	old := residueClassLine + "\n\n" + testledger.DecisionBody(residueRows)
	rc, out := runCapture([]string{"new", "-R", allowedRepo,
		"--title", "Residue of the example-module refactor oracle: one question",
		"--body-file", bodyFileWith(t, old), "--label", needsDecisionLabel})
	if rc != deskkit.ExitRefused || !strings.Contains(out, "Fork test") {
		t.Errorf("rc = %d, want %d naming the Fork test block; out=%s", rc, deskkit.ExitRefused, out)
	}
	if curForge.filed != nil {
		t.Error("a body with no fork-test block was filed")
	}
}
