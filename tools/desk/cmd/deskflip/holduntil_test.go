package main

// holduntil_test.go — the hold-until condition (#8391): a `Hold-until:` body line keeps a
// change in draft until the pull it names has merged, as read from the forge.

import (
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// heldStub is a fully green, APPROVED change whose body carries line, with pull 9 in state.
func heldStub(t *testing.T, line, state string) *stub {
	t.Helper()
	s := newStub()
	s.pr.Body = "## Summary\n\nLands after the other change.\n\n" + line + "\n"
	s.deps = map[int]string{9: state}
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)
	return s
}

func flipRC() int { return run([]string{"7", "--repo", privateCIRepo}) }

// wantHeld asserts the run ended with rc and wrote nothing.
func wantHeld(t *testing.T, s *stub, rc int) {
	t.Helper()
	if got := flipRC(); got != rc {
		t.Errorf("rc = %d, want %d", got, rc)
	}
	if m := s.mutated(); len(m) != 0 {
		t.Errorf("a held change was still written to: %v", m)
	}
}

// regression: #8391
func TestFlipRefusedOnHold(t *testing.T) {
	wantHeld(t, heldStub(t, "Hold-until: #9", "open"), deskkit.ExitUnverifiable)
}

// TestFlipWithoutHold is the other half of the pair: the same change, no hold line.
func TestFlipWithoutHold(t *testing.T) {
	s := heldStub(t, "Nothing is held here.", "open")
	if rc := flipRC(); rc != deskkit.ExitOK || !s.flipped() {
		t.Fatalf("rc = %d flipped = %v, want 0 and a flip", rc, s.flipped())
	}
	if s.depReads != 0 {
		t.Errorf("a body with no hold line cost %d reads of another pull", s.depReads)
	}
}

// regression: #8391
func TestFlipAfterHoldLifted(t *testing.T) {
	s := heldStub(t, "Hold-until: #9", "merged")
	if rc := flipRC(); rc != deskkit.ExitOK || !s.flipped() {
		t.Fatalf("rc = %d flipped = %v, want 0 and a flip", rc, s.flipped())
	}
	if s.depReads == 0 {
		t.Error("the flip did not read the named pull: the lift was asserted, not checked")
	}
}

// regression: #8391
func TestFlipHoldNotMerged(t *testing.T) {
	// Closed without merging is not a lift.
	wantHeld(t, heldStub(t, "Hold-until: #9", "closed"), deskkit.ExitUnverifiable)
}

// regression: #8391
func TestFlipHoldUnreadable(t *testing.T) {
	for _, state := range []string{"error", "missing"} {
		t.Run(state, func(t *testing.T) {
			wantHeld(t, heldStub(t, "Hold-until: #9", state), deskkit.ExitUnverifiable)
		})
	}
}

// regression: #8391
func TestFlipHoldUnparsable(t *testing.T) {
	for name, line := range map[string]string{
		"prose":         "Hold-until: the other change lands",
		"empty":         "Hold-until:",
		"no colon":      "Hold-until #9",
		"other repo":    "Hold-until: example-org/example-k8s#9",
		"trailing text": "Hold-until: #9 and the release",
		"zero":          "Hold-until: #0",
	} {
		t.Run(name, func(t *testing.T) {
			wantHeld(t, heldStub(t, line, "merged"), deskkit.ExitRefused)
		})
	}
}

// regression: #8391
func TestFlipHoldAddedMidRun(t *testing.T) {
	s := heldStub(t, "No hold on the first read.", "open")
	s.body2 = "Hold-until: #9\n"
	wantHeld(t, s, deskkit.ExitUnverifiable)
}

// regression: #8391
func TestFlipHeldAlreadyReady(t *testing.T) {
	s := heldStub(t, "Hold-until: #9", "open")
	s.pr.IsDraft = false
	wantHeld(t, s, deskkit.ExitUnverifiable)
}
