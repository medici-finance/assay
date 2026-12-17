package main

// holduntil_test.go — the auto-approve lane is the one non-human merge path, so it refuses
// a change holding itself on a `Hold-until:` line (#8391).

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

func heldLane(t *testing.T, line, state string) *env {
	t.Helper()
	e := install(t, fixtureLaneKeys, rulingsSigned)
	e.fg.pr.Body += line + "\n"
	e.fg.merged[9] = deskkit.PullRequest{Number: 9, State: state}
	return e
}

func (e *env) dryMerge() (int, string) {
	code, _, stderr := e.run(verbMerge, "7", "--dry-run", "--fpy-file", e.fpy(healthyFPY))
	return code, stderr
}

// regression: #8391
func TestLaneRefusedOnHold(t *testing.T) {
	for name, c := range map[string]struct {
		line       string
		unreadable int
		rc         int
	}{
		"open":       {"Hold-until: #9", 0, deskkit.ExitUnverifiable},
		"unreadable": {"Hold-until: #9", 9, deskkit.ExitUnverifiable},
		"unparsable": {"Hold-until: later", 0, deskkit.ExitRefused},
	} {
		t.Run(name, func(t *testing.T) {
			e := heldLane(t, c.line, "open")
			e.fg.unreadable = c.unreadable
			code, stderr := e.dryMerge()
			if code != c.rc || !strings.Contains(stderr, "hold-until") {
				t.Errorf("exit %d, want %d naming hold-until; stderr %q", code, c.rc, stderr)
			}
		})
	}
}

// TestLaneHoldLifted is the other half of the pair: the named pull has merged.
func TestLaneHoldLifted(t *testing.T) {
	e := heldLane(t, "Hold-until: #9", "open")
	e.fg.merged[9] = mergedPR(9, fxTextMerged)
	if code, stderr := e.dryMerge(); code != deskkit.ExitOK {
		t.Fatalf("exit %d, want 0; stderr %q", code, stderr)
	}
}

// regression: #8391
func TestLaneHoldAddedMidRun(t *testing.T) {
	e := heldLane(t, "No hold on the first read.", "open")
	e.fg.body2 = "Hold-until: #9\n"
	if code, stderr := e.dryMerge(); code != deskkit.ExitUnverifiable {
		t.Errorf("exit %d, want %d; stderr %q", code, deskkit.ExitUnverifiable, stderr)
	}
}
