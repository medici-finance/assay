package deskkit

// reviewdeskrename_test.go — proof that renaming pr-review-desk to review-desk cannot orphan
// a held stop flag, in the loop-wide and the cell-scoped form, in either direction.

import (
	"testing"
)

type reviewStopCase struct {
	name, flag, loop, cell string
}

var reviewStopCases = []reviewStopCase{
	{"old loop-wide flag halts the new name", "STOP.pr-review-desk", "review-desk", ""},
	{"old cell-scoped flag halts the new name", "STOP.cell.acme.pr-review-desk", "review-desk", "acme"},
	{"new loop-wide flag halts the old name", "STOP.review-desk", "pr-review-desk", ""},
}

func runReviewStopCase(t *testing.T, c reviewStopCase) error {
	t.Helper()
	dir := setup(t)
	mkFlag(t, dir, c.flag, "human halted the review desk")
	t.Setenv(loopEnv, c.loop)
	t.Setenv(CellMarkerEnv, c.cell)
	return Guard()
}

// TestReviewDeskRenameAliasHolds is the positive control for the rename.
func TestReviewDeskRenameAliasHolds(t *testing.T) {
	for _, c := range reviewStopCases {
		t.Run(c.name, func(t *testing.T) {
			if err := runReviewStopCase(t, c); !IsDisabled(err) {
				t.Fatalf("Guard() = %v (exit %d); want Disabled — %s must halt DESK_LOOP=%s",
					err, ExitCodeOf(err), c.flag, c.loop)
			}
		})
	}

	for _, name := range []string{"review-desk", "pr-review-desk"} {
		if got, ok := CanonicalLoopName(name); !ok || got != "review-desk" {
			t.Errorf("CanonicalLoopName(%q) = %q, %v; want review-desk", name, got, ok)
		}
		if role, ok := TokenRoleForLoop(name); !ok || role != "reviewer" {
			t.Errorf("TokenRoleForLoop(%q) = %q, %v; want reviewer", name, role, ok)
		}
	}

	t.Run("no flag is not halted", func(t *testing.T) {
		setup(t)
		t.Setenv(loopEnv, "review-desk")
		t.Setenv(CellMarkerEnv, "acme")
		if err := Guard(); err != nil {
			t.Fatalf("Guard() = %v; want nil with no flag held", err)
		}
	})

	t.Run("an unknown name stays exit 6", func(t *testing.T) {
		setup(t)
		t.Setenv(loopEnv, "reviewer-desk")
		if err := Guard(); !IsUnverifiable(err) {
			t.Fatalf("Guard() = %v (exit %d); want Unverifiable", err, ExitCodeOf(err))
		}
	})
}

// TestReviewDeskAliasRemovedTurnsRed is the negative control: with the pr-review-desk alias
// deleted from a copy of the registry, the held old-name flags no longer halt review-desk.
// Row-1's passes therefore depend on the alias, not on a coincidence.
func TestReviewDeskAliasRemovedTurnsRed(t *testing.T) {
	savedCanon, savedRetired := canonicalLoopNames, retiredLoopNames
	t.Cleanup(func() { canonicalLoopNames, retiredLoopNames = savedCanon, savedRetired })

	mutated := map[string][]string{}
	for k, v := range savedCanon {
		mutated[k] = v
	}
	mutated["review-desk"] = nil
	reverse := map[string]string{}
	for canonical, retired := range mutated {
		for _, r := range retired {
			reverse[r] = canonical
		}
	}
	canonicalLoopNames, retiredLoopNames = mutated, reverse

	for _, c := range reviewStopCases[:2] {
		t.Run(c.name, func(t *testing.T) {
			if err := runReviewStopCase(t, c); IsDisabled(err) {
				t.Fatalf("Guard() halted on %s with the alias removed; the positive control would be vacuous", c.flag)
			}
		})
	}
}
