package main

// holduntil_test.go — the board shows a `Hold-until:` hold from the same parse the ready
// gate runs, so it recommends neither a flip nor a merge for a held change (#8391).

import (
	"strings"
	"testing"
)

// held gives the swept pull the body and names pull 9 in state.
func held(body, state string) func(*prBase, *forgeHookSet) {
	return func(p *prBase, h *forgeHookSet) {
		p.Body += "\n" + body + "\n"
		h.deps = map[int]string{9: state}
	}
}

// regression: #8391
func TestBoardShowsHold(t *testing.T) {
	for name, c := range map[string]struct{ body, state string }{
		"open":       {"Hold-until: #9", "open"},
		"unreadable": {"Hold-until: #9", "error"},
		"unparsable": {"Hold-until: later", "merged"},
	} {
		t.Run(name, func(t *testing.T) {
			for _, draft := range []bool{true, false} {
				row, obs := dhSweep(t, draft, "Verdict: approve", held(c.body, c.state))
				if row.Action != actBlocked || !strings.Contains(row.Note, "hold-until") {
					t.Errorf("draft=%v row = %q (%s), want BLOCKED naming hold-until", draft, row.Action, row.Note)
				}
				if obs != actBlocked {
					t.Errorf("draft=%v observation = %q, want BLOCKED", draft, obs)
				}
			}
		})
	}
}

// TestBoardHoldLifted is the other half of the pair: the named pull has merged.
func TestBoardHoldLifted(t *testing.T) {
	for _, draft := range []bool{true, false} {
		row, _ := dhSweep(t, draft, "Verdict: approve", held("Hold-until: #9", "merged"))
		if row.Action != actFlip && row.Action != actMergeNow {
			t.Errorf("draft=%v row = %q (%s), want FLIP or MERGE-NOW", draft, row.Action, row.Note)
		}
	}
}
