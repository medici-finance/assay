package main

// holduntil_test.go — `ready` is the second verb that flips a change out of draft, so it
// runs the same hold-until condition `deskflip` does (#8391).

import (
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// heldReady is a change that clears every other ready precondition, with prBody body and
// pull 9 in state.
func heldReady(t *testing.T, body, state string) *fakeGH {
	t.Helper()
	f, _ := setupFake(t)
	f.reviews = []reviewInfo{appReview("APPROVED", testHead, okReviewBody)}
	f.status = greenStatus()
	f.prBody = body
	f.deps = map[int]string{9: state}
	return f
}

// regression: #8391
func TestReadyRefusedOnHold(t *testing.T) {
	for name, c := range map[string]struct {
		body, state string
		rc          int
	}{
		"open":       {"Hold-until: #9", "open", deskkit.ExitUnverifiable},
		"closed":     {"Hold-until: #9", "closed", deskkit.ExitUnverifiable},
		"unreadable": {"Hold-until: #9", "error", deskkit.ExitUnverifiable},
		"unparsable": {"Hold-until: later", "merged", deskkit.ExitRefused},
	} {
		t.Run(name, func(t *testing.T) {
			f := heldReady(t, c.body, c.state)
			if code := run(readyArgs(exampleRepo)); code != c.rc {
				t.Errorf("ready exit = %d, want %d", code, c.rc)
			}
			if f.flips != 0 {
				t.Error("a held change was flipped")
			}
		})
	}
}

// TestReadyWithoutHold is the other half of the pair, and a merged pull lifts the hold.
func TestReadyWithoutHold(t *testing.T) {
	for name, body := range map[string]string{"no line": "Plain body.", "lifted": "Hold-until: #9"} {
		t.Run(name, func(t *testing.T) {
			f := heldReady(t, body, "merged")
			if code := run(readyArgs(exampleRepo)); code != 0 || f.flips != 1 {
				t.Fatalf("ready exit = %d flips = %d, want 0 and 1", code, f.flips)
			}
		})
	}
}

// regression: #8391
func TestReadyHoldAddedMidRun(t *testing.T) {
	f := heldReady(t, "Plain body.", "open")
	f.onSecondPullRead = func() { f.prBody = "Hold-until: #9" }
	if code := run(readyArgs(exampleRepo)); code != deskkit.ExitUnverifiable {
		t.Errorf("ready exit = %d, want %d", code, deskkit.ExitUnverifiable)
	}
	if f.flips != 0 {
		t.Error("a hold added during the run was flipped over")
	}
}
