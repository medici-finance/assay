package intake

import (
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
)

// A placeholder that does not say its gate or effort gets them from its labels; what it says counts.
func TestWhatAPlaceholderSaysCounts(t *testing.T) {
	const at = loop + "issue-"
	b := board(t, files{loop + "README.md": readmeText,
		at + "300.md": stored("issue-300", "o/n", 300, "todo", "", "bug", ""),
		at + "301.md": stored("issue-301", "o/n", 301, "todo", "", "bug, security", ""),
		at + "302.md": stored("issue-302", "o/n", 302, "todo", "model", "security", "effort: L\n"),
	}).ByID
	for id, want := range map[fact.ID]struct{ gate, effort, issue string }{
		"issue-loop/issue-300": {"model", "M", "o/n#300"},
		"issue-loop/issue-301": {"human", "M", "o/n#301"},
		"issue-loop/issue-302": {"model", "L", "o/n#302"},
	} {
		p := b[id]
		if p == nil || p.Gate != want.gate || p.Effort != want.effort || p.Wave != 0 || p.State.Status != fact.Todo || len(p.Issues) != 1 || p.Issues[0] != want.issue {
			t.Errorf("%s reads as %+v, want %+v", id, p, want)
		}
	}
}
