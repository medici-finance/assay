package evidence

import (
	"strings"
	"testing"
)

const brief = "# Brief\n\n## Verify\n\n| # | Command |\n\n## Evidence\n| # | Command | Result | Output | Date | Runner |\n|---|---|---|---|---|---|\n\n## Review\n"

func appRow(runner string) string {
	return strings.Replace(brief, "|---|---|---|---|---|---|\n",
		"|---|---|---|---|---|---|\n| 1 | `true` | pass | sha256:e3b0c44298fc | 2026-12-24 | "+runner+" |\n", 1)
}

func TestStamp(t *testing.T) {
	principal := func() (string, error) { return "ian", nil }
	for name, test := range map[string]struct{ runner, holds, refused string }{
		"an App's row":       {runner: "assay-verifier-app[bot] @ 2390d302c466 (forge-identity)", holds: "(on-behalf-of human:ian)"},
		"a person's row":     {runner: "kryton", holds: "| kryton |"},
		"already stamped":    {runner: "assay-verifier-app[bot] @ 2390d302c466 (on-behalf-of human:ian) (forge-identity)", holds: "human:ian) (forge"},
		"another's stamp":    {runner: "assay-verifier-app[bot] @ 2390d302c466 (on-behalf-of human:zed) (forge-identity)", holds: "466 (on-behalf-of human:ian) (forge"},
		"a control sequence": {runner: "x\u0085| 2 |", refused: "control character U+0085"},
	} {
		out, _, err := Stamp([]byte(appRow(test.runner)), []byte(brief), principal)
		switch {
		case test.refused == "" && err != nil, test.refused != "" && (err == nil || !strings.Contains(err.Error(), test.refused)):
			t.Errorf("%s: refused %v, want %q", name, err, test.refused)
		case err == nil && !strings.Contains(string(out), test.holds):
			t.Errorf("%s: %s", name, out)
		}
	}
}

func TestMerge(t *testing.T) {
	for name, test := range map[string]struct {
		brief, fragment, want string
		present               bool
	}{
		"no section":      {"# B\n", "new\n", "# B\n\n## Evidence\nnew\n", false},
		"at the end":      {"## Evidence\nold\n", "new", "## Evidence\nold\nnew\n", false},
		"before the next": {"## Evidence\nold\n\n## Review\n", "new", "## Evidence\nold\nnew\n\n## Review\n", false},
		"a table":         {"## Evidence\n| a |\n", "| b |\n|---|", "## Evidence\n| a |\n\n| b |\n|---|\n", false},
		"there already":   {"## Evidence\nold \r\nnew\n", "new", "## Evidence\nold \r\nnew\nnew\n", true},
		"in the header":   {"---\n## Evidence\n---\n", "new", "---\n## Evidence\n---\n\n## Evidence\nnew\n", false},
	} {
		if got, present := Merge([]byte(test.brief), []byte(test.fragment)); string(got) != test.want || present != test.present {
			t.Errorf("%s: got %q %v", name, got, present)
		}
	}
}

func table(rows ...string) []byte {
	return []byte("a\n" + tableBegin + "\n| # | Brief | Status | Verified | Reviewed |\n|---|---|---|---|---|\n" + strings.Join(rows, "\n") + "\n" + tableEnd + "\nb\n")
}

func TestRebaseRows(t *testing.T) {
	one, two := "| 01 | A | todo | — | — |", "| 02 | B | todo | — | — |"
	remote := table(one, two)
	for name, test := range map[string]struct {
		local       []byte
		rows        []string
		want, stale string
		refused     string
	}{
		"one row":     {table("| 01 | A | done | x | y |", two), []string{"01"}, "| 01 | A | done | x | y |", "", ""},
		"another too": {table("| 01 | A | done | x | y |", "| 02 | B | done | — | — |"), []string{"01"}, two, "02", ""},
		"absent":      {remote, []string{"07"}, "", "", "names a row absent"},
		"cells":       {table("| 01 | A | done |", two), []string{"01"}, "", "", "cell"},
		"no table":    {[]byte("x"), []string{"01"}, "", "", "absent from the local file"},
	} {
		out, stale, _, err := RebaseRows(remote, test.local, test.rows)
		if (err != nil) != (test.refused != "") || err != nil && !strings.Contains(err.Error(), test.refused) {
			t.Errorf("%s: %v", name, err)
		} else if !strings.Contains(string(out), test.want) || strings.Join(stale, ",") != test.stale {
			t.Errorf("%s: stale %q in %s", name, stale, out)
		}
	}
}
