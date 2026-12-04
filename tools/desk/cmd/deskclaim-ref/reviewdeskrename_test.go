package main

import (
	"strings"
	"testing"
	"time"
)

// seedClaimMsg plants a claim with an exact message (a pre-rename claim carries no cell field).
func (f *fakeStore) seedClaimMsg(id, msg string) {
	f.claims[id] = fakeClaim{sha: f.nextSHA(), msg: msg, date: f.now.Add(-time.Minute).Format(time.RFC3339)}
}

func progressAs(t *testing.T, f *fakeStore, cell, owner string) int {
	t.Helper()
	t.Setenv("ASSAY_CELL", cell)
	run, _, _ := harness(t, f)
	return run("progress", "at--stream--07", "--repo", "medici-finance/assay", "--owner", owner, "--branch", "feat/x")
}

// TestClaimHeldByRetiredReviewSessionAdvances: a review window relaunched after the rename
// (`<cell>-review`) advances its own in-flight claim written as `<cell>-pr-review`, bound to its
// own ASSAY_CELL marker. Nothing else folds, and a recorded cell marker separates two cells
// whose session names spell the same string.
func TestClaimHeldByRetiredReviewSessionAdvances(t *testing.T) {
	legacy := "dispatch-claim at--stream--07 owner=acme-pr-review state=claimed branch=-"

	t.Run("same cell, renamed session advances", func(t *testing.T) {
		f := newStore()
		f.seedClaimMsg("at--stream--07", legacy)
		if rc := progressAs(t, f, "acme", "acme-review"); rc != exitOK {
			t.Fatalf("progress by acme-review on acme-pr-review's claim rc = %d, want 0", rc)
		}
		msg := f.claims["at--stream--07"].msg
		if !strings.Contains(msg, "owner=acme-review") || !strings.Contains(msg, "state=dispatched") || !strings.Contains(msg, "cell=acme") {
			t.Fatalf("advanced claim = %q; want owner=acme-review state=dispatched cell=acme", msg)
		}
	})

	refused := []struct{ name, msg, cell, owner string }{
		{"no cell marker folds nothing", legacy, "", "acme-review"},
		{"another cell's marker folds nothing", legacy, "other", "acme-review"},
		{"the reverse direction does not fold",
			"dispatch-claim at--stream--07 owner=acme-review state=claimed branch=-", "acme", "acme-pr-review"},
		{"another role does not fold", legacy, "acme", "acme-worker"},
		{"a claim held by acme-worker is not the review session's",
			"dispatch-claim at--stream--07 owner=acme-worker state=claimed branch=-", "acme", "acme-review"},
		{"cell acme-pr cannot advance cell acme's recorded claim though owners match",
			"dispatch-claim at--stream--07 owner=acme-pr-review state=claimed branch=- cell=acme", "acme-pr", "acme-pr-review"},
		{"recorded marker differs though owners match (acme vs acme-pr)",
			"dispatch-claim at--stream--07 owner=acme-pr-review state=claimed branch=- cell=acme-pr", "acme", "acme-pr-review"},
		{"cell acme-pr cannot advance cell acme's unmarked legacy claim though owners match",
			"dispatch-claim at--stream--07 owner=acme-pr-review state=claimed branch=-", "acme-pr", "acme-pr-review"},
		{"cell acme-pr cannot advance cell acme's unmarked legacy claim with a note",
			"dispatch-claim at--stream--07 owner=acme-pr-review state=claimed branch=- note=x", "acme-pr", "acme-pr-review"},
		{"cell acme-pr's codex session cannot advance cell acme's unmarked legacy codex claim",
			"dispatch-claim at--stream--07 owner=acme-pr-review-codex state=claimed branch=-", "acme-pr", "acme-pr-review-codex"},
		{"recorded marker blocks the fold for the colliding cell",
			"dispatch-claim at--stream--07 owner=acme-pr-review state=claimed branch=- cell=acme-pr", "acme", "acme-review"},
	}
	for _, c := range refused {
		t.Run(c.name, func(t *testing.T) {
			f := newStore()
			f.seedClaimMsg("at--stream--07", c.msg)
			if rc := progressAs(t, f, c.cell, c.owner); rc != exitRefused {
				t.Fatalf("progress rc = %d, want %d (refused)", rc, exitRefused)
			}
			if got := f.claims["at--stream--07"].msg; got != c.msg {
				t.Fatalf("a refused progress changed the claim: %q", got)
			}
		})
	}

	t.Run("matching recorded marker advances", func(t *testing.T) {
		f := newStore()
		f.seedClaimMsg("at--stream--07", "dispatch-claim at--stream--07 owner=acme-pr-review state=claimed branch=- cell=acme-pr")
		if rc := progressAs(t, f, "acme-pr", "acme-pr-review"); rc != exitOK {
			t.Fatalf("the recording cell's own session was refused: rc = %d", rc)
		}
	})

	t.Run("an operator shell with no marker advances an exact owner match", func(t *testing.T) {
		f := newStore()
		f.seedClaimMsg("at--stream--07", "dispatch-claim at--stream--07 owner=acme-review state=claimed branch=- cell=acme")
		if rc := progressAs(t, f, "", "acme-review"); rc != exitOK {
			t.Fatalf("an exact owner match from a shell with no cell marker was refused: rc = %d", rc)
		}
	})

	t.Run("an operator shell with no marker does not fold the retired name", func(t *testing.T) {
		f := newStore()
		const msg = "dispatch-claim at--stream--07 owner=acme-pr-review state=claimed branch=- cell=acme"
		f.seedClaimMsg("at--stream--07", msg)
		if rc := progressAs(t, f, "", "acme-review"); rc != exitRefused {
			t.Fatalf("progress rc = %d, want %d (refused)", rc, exitRefused)
		}
	})

	t.Run("a cell's own retired session advances its unmarked legacy claim", func(t *testing.T) {
		f := newStore()
		f.seedClaimMsg("at--stream--07", "dispatch-claim at--stream--07 owner=acme-pr-review state=claimed branch=-")
		if rc := progressAs(t, f, "acme", "acme-pr-review"); rc != exitOK {
			t.Fatalf("cell acme's own retired-name session was refused on its legacy claim: rc = %d", rc)
		}
	})

	t.Run("a cell's own retired codex session advances its unmarked legacy codex claim", func(t *testing.T) {
		f := newStore()
		f.seedClaimMsg("at--stream--07", "dispatch-claim at--stream--07 owner=acme-pr-review-codex state=claimed branch=-")
		if rc := progressAs(t, f, "acme", "acme-pr-review-codex"); rc != exitOK {
			t.Fatalf("cell acme's own retired codex session was refused on its legacy claim: rc = %d", rc)
		}
	})

	t.Run("acquire records the cell marker", func(t *testing.T) {
		f := newStore()
		t.Setenv("ASSAY_CELL", "acme")
		run, _, _ := harness(t, f)
		if rc := run("acquire", "at--stream--08", "--repo", "medici-finance/assay", "--owner", "acme-review"); rc != exitOK {
			t.Fatalf("acquire rc = %d", rc)
		}
		if msg := f.claims["at--stream--08"].msg; !strings.Contains(msg, " cell=acme") {
			t.Fatalf("new claim does not record the cell marker: %q", msg)
		}
	})
}
