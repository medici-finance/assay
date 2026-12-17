package main

import (
	"strings"
	"testing"
)

// regression: #6099
func TestEmptyConsumerPinsDoNotSelectAnotherMode(t *testing.T) {
	root, base, delivery := derivedFixture(t, []string{"web/fixed.go: fixed-here"}, goodMarker)
	bin := buildStatusgenBinary(t)
	for _, args := range [][]string{
		{"--delivery="}, {"--delivery", "", "--base", base}, {"--base="},
		{"--delivery", delivery, "--base="}, {"--brief="},
	} {
		code, stdout, stderr := runDerivedCLI(t, bin, root, append([]string{"--brief", "alpha/01"}, args...)...)
		if code != 2 || !strings.Contains(stderr, "COULD-NOT-CHECK") || strings.Contains(stdout, "corroborated") {
			t.Errorf("%q: expected an empty pin refusal, got %d: %s %s", args, code, stdout, stderr)
		}
	}
}
