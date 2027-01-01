package rules

import (
	"fmt"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// A brief can say in its text that its work belongs elsewhere or must wait, while no field says so and
// the board offers it. Lint names it, and is silent about words that only look like that.
// regression: #10029
func TestABriefsOwnWords(t *testing.T) {
	for _, c := range []struct {
		name, text, want string
		do               func(*tree.Brief)
	}{
		{"lands elsewhere", "## Context\nThe deliverable lands in the config of the console, not here.\n", "homed-in", nil},
		{"lands here", "## Deliverable\nAdd a check in this repository.\n", "", nil},
		{"moved out", "This brief was de-housed to another repository.\n", "homed-in", nil},
		{"moved out, in one word", "Dehoused; owned elsewhere now.\n", "homed-in", nil},
		{"moved out, says its row", "Build it.\n", "homed-in", func(b *tree.Brief) { b.Legacy = &tree.Legacy{Cell: "Move it (dehoused; owned elsewhere now)"} }},
		{"a house is no move", "This is a house-layer brief.\n", "", nil},
		{"source that moved", "Any statusgen SOURCE change for this brief must be made in the other tree, not here.\n", "homed-in", nil},
		{"source that is here", "Any statusgen source change must be made in org/here.\n", "", nil},
		{"made in a repository beside it", "The change must be made in the org/far tree.\n", "homed-in", nil},
		{"made in this one", "The change must be made in the org/here tree.\n", "", nil},
		{"made in a folder", "The change must be made in statusgen/board.\n", "", nil},
		{"deferred", "STATUS: DEFERRED / optional.\n", "depends", nil},
		{"not ahead of", "Do not dispatch ahead of the first brief.\n", "depends", nil},
		{"not until", "Do not dispatch until the order is settled.\n", "depends", nil},
		{"ready", "Ready to dispatch. No dependencies.\n", "", nil},
		{"elsewhere before waiting", "De-housed. Do not dispatch until it is settled.\n", "homed-in", nil},
		{"homed there already", "This brief was de-housed.\n", "", func(b *tree.Brief) { b.HomedIn = "org/far" }},
		{"homed there, and must wait", "De-housed. Do not dispatch until it is settled.\n", "depends", func(b *tree.Brief) { b.HomedIn = "org/far" }},
		{"begun", "This brief was de-housed.\n", "", func(b *tree.Brief) { b.State.Status = fact.InProgress }},
		{"built", "This brief was de-housed.\n", "", func(b *tree.Brief) { b.State.Status = fact.Implemented }},
	} {
		tr := clean()
		tr.ReadBy(inBriefs(c.text))
		if c.do != nil {
			c.do(tr.ByID["alpha/02"])
		}
		var got string
		for _, f := range tree.Run(tr, stateRules) {
			if f.Rule == "own-words" {
				got += fmt.Sprintf("%s %s %s", f.Brief, f.Key, f.Sev)
			}
		}
		want := ""
		if c.want != "" {
			want = fmt.Sprintf("alpha/02 %s %s", c.want, tree.Notice)
		}
		if got != want {
			t.Errorf("%s: got %q, want %q", c.name, got, want)
		}
	}
}
