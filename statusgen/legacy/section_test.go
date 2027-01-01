package legacy

import (
	"slices"
	"strings"
	"testing"
)

func TestSection(t *testing.T) {
	body := "## Context\na\n## Verify (3 rows)\nb\n### more\nc\r\n## Trade-offs and limits\nd\n## Evidence\ne\n## Evidence log\nf\n"
	for title, want := range map[string]string{"Verify": "b\n### more\nc", "Trade-offs": "d", "Evidence": "e", "Review": ""} {
		if got := Section(body, title); got != want {
			t.Errorf("%s: %q, want %q", title, got, want)
		}
	}
}

func TestPullLinks(t *testing.T) {
	body := "[x] [#1](https://github.com/o/n/pull/1) and [a](b) [#1](https://github.com/o/n/pull/1)\n](https://github.com/pull/2) [yes\n\nyes](https://github.com/o/n/pull/3#top) [c](https://github.com/o/n/pull/4 [#5](https://h/o/n/pull/5)"
	if got, want := PullLinks(body), []string{"[o/n#1](https://github.com/o/n/pull/1)", "[o/n#3](https://github.com/o/n/pull/3)"}; !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
}

func TestVerdicts(t *testing.T) {
	const passed = "## Evidence\nA run.\n\nVERIFY: PASS\n"
	for body, want := range map[string]string{
		"## Evidence\nnothing yet\n": "",
		passed:                       "PASS",
		passed + "\nAgain.\n\n**VERIFY: BLOCKED** no runner\n":                "PASS BLOCKED",
		passed + "\n~~VERIFY: BLOCKED~~\n<!-- VERIFY: FAIL -->\n":             "PASS",
		passed + "\n```\nVERIFY: FAIL\n```\n`VERIFY: FAIL` is what it said\n": "PASS",
		passed + "\nVERIFY: NEEDS-CONTEXT\n## Review\nVERIFY: PASS\n":         "PASS NEEDS-CONTEXT",
	} {
		if got := strings.Join(Verdicts(body), " "); got != want {
			t.Errorf("%q says %q, want %q", body, got, want)
		}
	}
}
