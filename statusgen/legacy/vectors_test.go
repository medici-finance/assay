package legacy

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/medici-finance/assay/statusgen/briefdoc"
)

// The desk tools take the command out of an unconverted row with briefdoc, this package with code of
// its own. Whatever this one runs, briefdoc must run too, byte for byte; it may only refuse more.
func TestBothReadersRunTheSameCommand(t *testing.T) {
	ran := 0
	same := func(cell, want string) {
		t.Helper()
		got, _ := command(cell, false)
		if got == "" {
			t.Logf("refused: %s", cell)
			return
		}
		if ran++; got != want {
			t.Errorf("%s\nruns %q, the desk tools run %q", cell, got, want)
		}
	}
	for _, file := range []string{"cmd-marker-vectors.json", "shell-comment-vectors.json"} {
		raw, err := os.ReadFile("../testdata/" + file)
		if err != nil {
			t.Fatal(err)
		}
		var v struct {
			Vectors, Cells []struct{ Cell string }
		}
		if err := json.Unmarshal(raw, &v); err != nil {
			t.Fatal(err)
		}
		for _, c := range append(v.Vectors, v.Cells...) {
			if c.Cell != "" {
				same(c.Cell, briefdoc.VerifyCommand(c.Cell))
			}
		}
	}
	if ran < 10 {
		t.Errorf("only %d commands were compared", ran)
	}
}
