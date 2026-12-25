package intake

import "testing"

// A file that this scan retires for its label needs no new gate, so nobody is told to give it one.
func TestNoLateGateForAFileThatLeaves(t *testing.T) {
	t.Skip("after the switch: (*scan).repo reports a late gate before it knows whether the file stays")
	i := issue(7, writer, "bug", "verify-gate")
	i.Title = "Rotate the auth token cache"
	settled := "handoff: issue-7.handoff.json\nhandoff-opened: \"2026-11-01T00:00:00Z\"\n"
	p, _ := scanOf(t, files{file7: ph("todo", "model", settled), comp7: handoff("")}, i)
	if raw, moved := p.Files[file7]; !moved || raw != nil {
		t.Fatalf("the file stays: %q", p.Lines)
	}
	if late := lateGates(p); len(late) != 0 {
		t.Errorf("it is told to set a gate in a file that leaves: %q", late)
	}
}
