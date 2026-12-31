package deskkit

import (
	"strings"
	"testing"
)

func TestGitLabMergeTextLacks(t *testing.T) {
	for template, want := range map[string]string{
		GitLabMergeText: "",
		"%{title}\n\n%{description}\n\nSee merge request %{local_reference}\n": "",
		"%{title}\n\nSee merge request %{reference}":                           "without %{description}",
		"%{title}\n\n%{description}":                                           "last line",
		"See merge request %{reference}\n\n%{description}":                     "last line",
		"%{description}\n\nSee merge request %{reference}\n\n%{approved_by}":   "last line",
		"%{description}\n\nSee merge request %{url}":                           "last line",
		"%{description} See merge request %{reference}":                        "last line",
	} {
		if got := GitLabMergeTextLacks(template); !strings.Contains(got, want) || (got == "") != (want == "") {
			t.Errorf("%q lacks %q, want %q", template, got, want)
		}
	}
}
