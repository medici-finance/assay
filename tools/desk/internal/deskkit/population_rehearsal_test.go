package deskkit

import (
	"errors"
	"testing"
)

// Instance lookup is a proposal stub. Guard checks the existing stronger
// flags in a disposable state directory, even without the iteration check.
func TestPopulationStopPreview(t *testing.T) {
	type subject struct {
		id         string
		generation int
	}
	one, two := subject{"w1", 2}, subject{"w2", 1}
	for _, flag := range []string{"", "STOP", "STOP.cell.demo", "STOP.cell.demo.worker-desk"} {
		t.Run("resume_with_"+flag, func(t *testing.T) {
			dir := setup(t)
			cellSession(t, "demo", "worker-desk")
			stopped := map[subject]bool{one: true}
			instanceHold := errors.New("instance stopped")
			tool := func(s subject) error {
				if err := Guard(); err != nil {
					return err
				}
				if stopped[s] {
					return instanceHold
				}
				return nil
			}
			if tool(one) != instanceHold || tool(two) != nil {
				t.Fatal("instance stop leaked or missed")
			}
			delete(stopped, subject{"w1", 1})
			if tool(one) != instanceHold {
				t.Fatal("stale resume cleared replacement")
			}
			if flag != "" {
				mkFlag(t, dir, flag, "rehearsal")
			}
			delete(stopped, one)
			for _, s := range []subject{one, two} {
				err := tool(s)
				if (flag == "" && err != nil) || (flag != "" && !IsDisabled(err)) {
					t.Fatalf("resume under %q: %v", flag, err)
				}
			}
		})
	}
	t.Log("Proposed exact-generation pause isolates w1. Existing Guard still blocks both peers after resume under machine, cell or role stop.")
}
