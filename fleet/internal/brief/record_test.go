package brief

import (
	"strings"
	"testing"
)

func TestAddEvidence(t *testing.T) {
	entry := Evidence("### E", "Says.", "v[bot]", "kim", strings.Repeat("a", 40), "2026-01-02", []Witness{{ID: "6a", Raw: "grep '`x`' f \\| wc -l", OutputSHA: strings.Repeat("b", 64)}, {ID: "7", Raw: "`x`"}})
	for _, want := range []string{"| 6a | ``grep '`x`' f \\| wc -l`` | pass exit=0 | sha256:bbbbbbbbbbbb | 2026-01-02 | v[bot] @ aaaaaaaaaaaa (on-behalf-of human:kim) |", "| 7 | `` `x` `` |", "\n**VERIFY: PASS** — 2 of 2"} {
		if !strings.Contains(entry, want) {
			t.Errorf("no %q in\n%s", want, entry)
		}
	}
	const fenced = "# T\n\n```\n## Evidence\n```\n"
	for name, c := range map[string][2]string{
		"in the middle":      {"# T\n\n## Evidence\n<!-- c -->\n\n\n## Review\nx\n", "# T\n\n## Evidence\n<!-- c -->\n\n" + entry + "\n## Review\nx\n"},
		"at the end":         {"# T\n\n## Evidence\n\n### old\n**VERIFY: FAIL**\n", "# T\n\n## Evidence\n\n### old\n**VERIFY: FAIL**\n\n" + entry},
		"no section":         {fenced, fenced + "\n## Evidence\n\n" + entry},
		"heading in a fence": {"## Evidence\n```\n## Not a heading\n```\n## Review\n", "## Evidence\n```\n## Not a heading\n```\n\n" + entry + "\n## Review\n"},
	} {
		got := AddEvidence(c[0], entry)
		if got != c[1] {
			t.Errorf("%s:\n%q\nwant\n%q", name, got, c[1])
		}
		if has, last := HasEvidence(c[0], "### E"); has || last {
			t.Errorf("%s: found before it was there", name)
		}
		if has, last := HasEvidence(got, "### E"); !has || !last {
			t.Errorf("%s: has %v last %v", name, has, last)
		}
		if has, last := HasEvidence(AddEvidence(got, "### later\n\n**VERIFY: FAIL**\n"), "### E"); !has || last {
			t.Errorf("%s: a later verdict was not seen", name)
		}
	}
}

func TestSetVerified(t *testing.T) {
	const in = "x\n\n| # | Brief | Status | Verified | Reviewed |\n|---|---|---|---|---|\n| 1 | a \\| b | implemented |  —  | — |\n| 11 | c | todo | — | — |\n"
	got, err := SetVerified(in, "1", "2026-01-02 v @ abc")
	if want := strings.Replace(in, "implemented |  —  |", "verified |  2026-01-02 v @ abc  |", 1); err != nil || got != want {
		t.Errorf("%v\n%s", err, got)
	}
	if _, err := SetVerified(in, "2", "x"); err == nil {
		t.Error("a row that is not there was set")
	}
	if s, v, err := BoardRow(in, "11"); s != "todo" || v != "" || err != nil {
		t.Error(s, v, err)
	}
}
