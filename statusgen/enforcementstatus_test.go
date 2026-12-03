package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
	"testing"
)

// TestEnforcementStatusThreeValueSet — the generated block must carry all three
// enforcement statuses. Two, not three, is the honesty failure the spec's
// non-coverage rule (D6) exists to prevent: "not enforced" is a real state and
// eliding it tells authors a convention is a gate or a gate is a convention.
func TestEnforcementStatusThreeValueSet(t *testing.T) {
	block, err := renderEnforcementBlock(lintRuleRegistry)
	if err != nil {
		t.Fatalf("renderEnforcementBlock: %v", err)
	}
	for _, want := range []string{"| fatal |", "| advisory |", "| not enforced |"} {
		if !strings.Contains(block, want) {
			t.Errorf("generated block does not carry a %q row — the three-value status set is not fully represented", want)
		}
	}
	// And the header must NAME the boundary (task step 7): the block reports what
	// the lint enforces, not what the methodology requires.
	if !strings.Contains(block, "what the methodology") {
		t.Errorf("generated block header does not state the coverage boundary")
	}
}

// TestEnforcementStatusStableOrder — the render is a pure function (same input,
// same bytes) and its rows are sorted by tag. An unstable order would turn every
// unrelated registry change into a diff and defeat the byte-diff gate.
func TestEnforcementStatusStableOrder(t *testing.T) {
	a, err := renderEnforcementBlock(lintRuleRegistry)
	if err != nil {
		t.Fatalf("renderEnforcementBlock: %v", err)
	}
	b, err := renderEnforcementBlock(lintRuleRegistry)
	if err != nil {
		t.Fatalf("renderEnforcementBlock: %v", err)
	}
	if a != b {
		t.Fatalf("render is not deterministic: two calls produced different bytes")
	}

	// Rows sorted by tag, ascending.
	var tags []string
	for _, ln := range strings.Split(a, "\n") {
		if strings.HasPrefix(ln, "| `") {
			tag := ln[strings.Index(ln, "`")+1:]
			tag = tag[:strings.Index(tag, "`")]
			tags = append(tags, tag)
		}
	}
	if len(tags) != len(lintRuleRegistry) {
		t.Fatalf("rendered %d rule rows, registry has %d", len(tags), len(lintRuleRegistry))
	}
	for i := 1; i < len(tags); i++ {
		if tags[i-1] >= tags[i] {
			t.Errorf("rows not in ascending tag order: %q before %q", tags[i-1], tags[i])
		}
	}
}

// TestEnforcementStatusTracksTheLint — THE derivation proof. Flipping one rule's
// enforcement status in the SOURCE (the registry) changes the generated block. A
// block that did not change when the source did would be merely PRESENT, not
// derived — exactly the failure this brief closes.
func TestEnforcementStatusTracksTheLint(t *testing.T) {
	base, err := renderEnforcementBlock(lintRuleRegistry)
	if err != nil {
		t.Fatalf("renderEnforcementBlock: %v", err)
	}

	// Copy the registry and flip the one fatal rule to advisory.
	flipped := make([]LintRule, len(lintRuleRegistry))
	copy(flipped, lintRuleRegistry)
	var target string
	for i := range flipped {
		if flipped[i].Status == StatusFatal {
			target = flipped[i].Tag
			flipped[i].Status = StatusAdvisory
			break
		}
	}
	if target == "" {
		t.Fatal("registry has no fatal rule to flip — cannot prove the block tracks status")
	}

	after, err := renderEnforcementBlock(flipped)
	if err != nil {
		t.Fatalf("renderEnforcementBlock(flipped): %v", err)
	}
	if base == after {
		t.Fatal("flipping a rule's status did not change the generated block: the block is not derived from the registry")
	}
	// And the change is exactly the flipped rule's row losing its fatal status.
	if strings.Contains(after, "| `"+target+"` |") && strings.Contains(lineFor(after, target), "| fatal |") {
		t.Errorf("rule %q still reads fatal after being flipped to advisory", target)
	}
}

func lineFor(block, tag string) string {
	for _, ln := range strings.Split(block, "\n") {
		if strings.Contains(ln, "| `"+tag+"` |") {
			return ln
		}
	}
	return ""
}

// TestEnforcementStatusRegistryCoversVerifyRowRules — the visibility guard. Every
// stable rule-tag the Verify-row lint declares must be registered, so a tagged
// rule added without registration reddens the suite rather than reading as
// silently absent from the guidance (task step 1).
func TestEnforcementStatusRegistryCoversVerifyRowRules(t *testing.T) {
	registered := map[string]bool{}
	for _, r := range lintRuleRegistry {
		registered[r.Tag] = true
	}
	for _, tag := range []string{
		ruleERELiteralPipe, ruleGrepZeroCount, ruleExitSwallowed, ruleRE2LiteralPipe,
		ruleMetavar, ruleGoRunExit, ruleBREAlternation, ruleShreddedCell,
		ruleMovingRef, rulePortability, ruleGoTestRunVacuous, ruleGrepPipeZeroCount,
		ruleProseLedCommand, ruleCmdMarkerAmbiguous, ruleCmdMarkerOverrides, ruleCmdMarkerNotHonoured, ruleCmdMarkerVacuous,
		ruleTriviallyGreen, ruleNoOutputAssert, ruleTableNoFiles,
	} {
		if !registered[tag] {
			t.Errorf("Verify-row rule %q is not in lintRuleRegistry — it would be invisible in the generated block", tag)
		}
	}
}

// TestEnforcementStatusRejectsInvalidStatus — a malformed registry (a status
// outside the three-value set, an empty tag, a duplicate) is a programming error
// and must red the render, never ship a false claim.
func TestEnforcementStatusRejectsInvalidStatus(t *testing.T) {
	cases := [][]LintRule{
		{{Tag: "x", Checks: "c", Status: EnforcementStatus("maybe")}},
		{{Tag: "", Checks: "c", Status: StatusAdvisory}},
		{{Tag: "dup", Checks: "c", Status: StatusAdvisory}, {Tag: "dup", Checks: "c", Status: StatusFatal}},
	}
	for i, rules := range cases {
		if _, err := renderEnforcementBlock(rules); err == nil {
			t.Errorf("case %d: renderEnforcementBlock accepted a malformed registry", i)
		}
	}
}

// regression: #5166
//
// TestEnforcementStatusCoversPatternRules — the class guard for workflow-pattern
// rules. The Verify-row guard above lists its tags by hand, so a pattern rule
// added in patterns.go and never listed anywhere stayed absent from the
// generated block while skillslint kept passing (the block is generated FROM the
// registry, so a rule missing from both matches itself). This reads patterns.go
// and requires every `rulePattern*` string const to be registered, so a new
// pattern rule cannot skip the guidance table.
func TestEnforcementStatusCoversPatternRules(t *testing.T) {
	registered := map[string]bool{}
	for _, r := range lintRuleRegistry {
		registered[r.Tag] = true
	}
	f, err := parser.ParseFile(token.NewFileSet(), "patterns.go", nil, 0)
	if err != nil {
		t.Fatalf("parse patterns.go: %v", err)
	}
	seen := 0
	for _, decl := range f.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.CONST {
			continue
		}
		for _, spec := range gd.Specs {
			vs := spec.(*ast.ValueSpec)
			for i, name := range vs.Names {
				if !strings.HasPrefix(name.Name, "rulePattern") || i >= len(vs.Values) {
					continue
				}
				lit, ok := vs.Values[i].(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					continue
				}
				tag, err := strconv.Unquote(lit.Value)
				if err != nil {
					t.Fatalf("unquote %s: %v", name.Name, err)
				}
				seen++
				if !registered[tag] {
					t.Errorf("pattern rule %s (%q) is not in lintRuleRegistry — it would be invisible in the generated block", name.Name, tag)
				}
			}
		}
	}
	if seen < 16 {
		t.Fatalf("found only %d rulePattern consts in patterns.go; the scan is not reading them (positive control)", seen)
	}
}
