package legacy

import (
	"slices"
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
	body := "[x] [#1](https://h/o/n/pull/1) and [a](b) [#1](https://h/o/n/pull/1)\n](https://h/pull/2) [b](https://h/o/n/pull/3) [c](https://h/pull/4"
	if got, want := PullLinks(body), []string{"[#1](https://h/o/n/pull/1)", "[b](https://h/o/n/pull/3)"}; !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
}
