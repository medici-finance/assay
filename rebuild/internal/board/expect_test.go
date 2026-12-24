package board

import "testing"

func TestRowExpect(t *testing.T) {
	for _, c := range []struct {
		cell   string
		ran    bool
		exit   int
		output string
		want   string
	}{
		{"exit 0", true, 0, "", RowPass},
		{"exit 0", true, 1, "", RowFail},
		{"exit 5", true, 5, "x", RowPass},
		{"exit 0", false, 0, "", RowNotRun},
		{"looks right", true, 0, "", RowUndecided},
		{"non-zero", true, 1, "", RowUndecided},
	} {
		if got := ReadRowExpect(c.cell).Judge(c.ran, c.exit, c.output); got != c.want {
			t.Errorf("%q after exit %d: %s, want %s", c.cell, c.exit, got, c.want)
		}
	}
}
