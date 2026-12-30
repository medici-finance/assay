package rules

import (
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/legacy"
	"github.com/medici-finance/assay/statusgen/tree"
)

// regression: #9420
//
// A Verify row with an empty Command cell and something to expect is still a check, and lint names it
// by its number. A reader that left the row out would leave lint nothing to say. A row with a command
// stays quiet.
func TestEmptyCommandRowIsNamed(t *testing.T) {
	const named = "check-decidable checks, check-decidable-new 13"
	for _, c := range []struct{ name, cell, want string }{
		{"empty", "", named},
		{"blank", "   ", named},
		{"normal", "`make x`", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			read := legacy.Checks("## Verify\n\n| # | Command | Expect |\n|---|---|---|\n| 13 | " + c.cell + " | exit 0 |\n")
			if len(read) != 1 {
				t.Fatalf("the reader made %d checks of the row, want 1", len(read))
			}
			tr := clean()
			tr.Base = clean()
			check(read[0])(tr)
			var got []string
			for _, f := range tree.Run(tr, Table) {
				if strings.HasPrefix(f.Rule, "check-decidable") {
					got = append(got, f.Rule+" "+f.Key)
				}
			}
			slices.Sort(got)
			if s := strings.Join(got, ", "); s != c.want {
				t.Errorf("lint named %q, want %q", s, c.want)
			}
		})
	}
}
