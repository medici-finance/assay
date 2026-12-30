package rules

import (
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

func TestWaitsIsOneLine(t *testing.T) {
	for waits, bad := range map[string]int{"": 0, "the fixture needs a second file": 0, "  ": 1, "one\ntwo": 1} {
		said := 0
		checkSchema(&tree.Tree{Config: &tree.Config{}}, &tree.Brief{Checks: []fact.Check{{ID: "1", Class: "ci", Run: "x", Waits: waits}}}, func(string, string, ...any) { said++ })
		if said != bad {
			t.Errorf("%q: %d problems, want %d", waits, said, bad)
		}
	}
}
