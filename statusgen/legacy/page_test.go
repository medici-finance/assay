package legacy

import "testing"

func TestDocState(t *testing.T) {
	for in, want := range map[string]string{
		"# T\n**Status:** approved — on a date\n":       "approved",
		"**Status:** Routed.\n":                         "routed",
		"**Status:** approved? not yet":                 "approved?",
		"**Status:**\n**Status:** approved":             "",
		"**Date:** x **Status:** approved":              "",
		"## Section\n**Status:** approved\n":            "",
		"```\n**Status:** approved\n```\n":              "",
		"<!--\n**Status:** approved\n-->\n# T\nwords\n": "",
	} {
		if got := DocState(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestDrills(t *testing.T) {
	const head = "## Drill Rows\n| # | Action | Evidence |\n|---|---|---|\n"
	for _, c := range []struct {
		name, in         string
		total, undrilled int
		bad              bool
	}{
		{"no section", "## Steps\n| Evidence |\n|---|\n| |\n", 0, 0, false},
		{"no table", "## Drill rows\nnone yet\n", 0, 0, false},
		{"mixed", head + "| 1 | a | 2026-01-01 ann pass |\n| 2 | b | |\n| 3 | c | — |\n| 4 | d |\n## Next\n| x |\n", 4, 3, false},
		{"pipe in code", head + "| 1 | `a | b` | ran |\n", 1, 0, false},
		{"escaped pipe", head + `| 1 | a \| b | ran |`, 1, 0, false},
		{"shifted cells", head + "| 1 | a | b | ran |\n", 1, 1, true},
		{"no evidence column", "## Drill rows\n| # | Result |\n|---|---|\n| 1 | ok |\n", 1, 1, true},
		{"no header", "## Drill rows\n| 1 | a | ran |\n| 2 | b | |\n", 1, 1, true},
		{"commented out", "## Drill rows\n<!--\n| Evidence |\n|---|\n| |\n-->\n", 0, 0, false},
	} {
		total, undrilled, err := Drills(c.in)
		if total != c.total || undrilled != c.undrilled || (err != nil) != c.bad {
			t.Errorf("%s: %d %d %v", c.name, total, undrilled, err)
		}
	}
}
