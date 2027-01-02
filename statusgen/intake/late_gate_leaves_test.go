package intake

import (
	"strings"
	"testing"
)

// A file that this scan retires for its label needs no new gate, so nobody is told to give it one.
// The label alone does not settle that: a file that stays in spite of it is still told.
// regression: #10207
func TestNoLateGateForAFileThatLeaves(t *testing.T) {
	const settled = "handoff: issue-7.handoff.json\nhandoff-opened: \"2026-11-01T00:00:00Z\"\n"
	const title = "Rotate the auth token cache"
	for name, c := range map[string]struct {
		extra, title string
		labels       []string
		says         string // why the file stays, "" if it leaves
	}{
		"it leaves":                {settled, title, []string{"bug", "verify-gate"}, ""},
		"nobody has classified it": {"", title, []string{"bug", "verify-gate"}, "nobody has classified it yet"},
		"an owner has to end it":   {settled, "A title", []string{"risk:high", "verify-gate"}, "o/n#7 stays: "},
	} {
		i := issue(7, writer, c.labels...)
		i.Title = c.title
		p, _ := scanOf(t, files{file7: ph("todo", "model", c.extra), comp7: handoff("")}, i)
		raw, planned := p.Files[file7]
		if leaves := planned && raw == nil; leaves != (c.says == "") || !strings.Contains(strings.Join(p.Errs, "\n"), c.says) {
			t.Errorf("%s: the file leaves: %v\n%q\n%q", name, leaves, p.Lines, p.Errs)
			continue
		}
		switch late := lateGates(p); {
		case c.says == "" && len(late) != 0:
			t.Errorf("%s: it is told to set a gate in a file that leaves: %q", name, late)
		case c.says != "" && len(late) != 1:
			t.Errorf("%s: the file stays, and it is told %d times to set its gate: %q", name, len(late), p.Errs)
		}
	}
}
