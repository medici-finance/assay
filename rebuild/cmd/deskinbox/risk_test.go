package main

import "testing"

func TestDeclaresRisk(t *testing.T) {
	for text, want := range map[string]bool{
		"Class: x": true, "cl&#97;ss: y": true, "c**l**ass: y": true, "one – way": true, "irre<!-- x -->versible": true,
		"<!-- irreversible": true, "one&nbsp;way": true, "irreversible": true,
		"subclass: y": false, "classes: y": false, "done-way": false, "": false,
	} {
		if got := declaresRisk(text); got != want {
			t.Errorf("declaresRisk(%q) = %v", text, got)
		}
	}
}
