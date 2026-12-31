package deskkit

import (
	"strings"
	"testing"
)

func TestGitLabMergeTextLacks(t *testing.T) {
	const own = "Merge branch '%{source_branch}' into '%{target_branch}'"
	const text, start, end = "%{description} ", "first line", "last line"
	for template, want := range map[string]string{
		GitLabMergeText: "",
		own + "\n\n%{title}\n%{description}\nSee merge request %{local_reference}\n":               "",
		own + "\n \n%{title}\n\n%{description}\n\nSee merge request %{reference}":                  "",
		own + "\n%{title}\n\n%{description}\n\nSee merge request %{reference}":                     start, // git reads both lines as the first
		own + "\r\n%{title}\n\n%{description}\n\nSee merge request %{reference}":                   start,
		own + "\n\n%{title}\n\nDetails: %{description}\n\nSee merge request %{reference}":          text,
		own + "\r\n\r\n%{title}\r\n\r\n%{description}\r\n\r\nSee merge request %{reference}\r\n":   "",
		own + "\n\n%{title}\n\nSee merge request %{reference}":                                     text,
		"%{title}\n\n%{description}\n\nSee merge request %{reference}":                             start, // "The store (#12)" would give 12
		"Merged %{source_branch}\n\n%{title}\n\n%{description}\n\nSee merge request %{reference}":  start, // "(partial)" would be lost
		own + " %{title}\n\n%{title}\n\n%{description}\n\nSee merge request %{reference}":          start,
		own + "\n\n%{description}\n\nSee merge request %{reference}":                               start,
		own + "\n\n%{description}\n\n%{title}\n\nSee merge request %{reference}":                   start,
		own + "\n\nTitle: %{title}\n\n%{description}\n\nSee merge request %{reference}":            start,
		own + "\n\n%{title}\n\n%{description}":                                                     end,
		own + "\n\n%{title}\n\nSee merge request %{reference}\n\n%{description}":                   end,
		own + "\n\n%{title}\n\n%{description}\n\nSee merge request %{reference}\n\n%{approved_by}": end,
		own + "\n\n%{title}\n\n%{description}\n\nSee merge request %{url}":                         end,
		own + "\n\n%{title}\n\n%{description} See merge request %{reference}":                      text + end,
		own + "\n\n%{title} by %{merged_by}\n\n%{description}\n\nSee merge request %{reference}":   start,
		"%{title}\n" + GitLabMergeText:                                                             start,
		"%{title}":                                                                                 text + start + end,
	} {
		got := GitLabMergeTextLacks(template)
		if (got == "") != (want == "") {
			t.Errorf("%q: %q, want %q", template, got, want)
		}
		for part, says := range map[string]string{text: "%{description}", start: "as its first line", end: "as its last line"} {
			if strings.Contains(got, says) != strings.Contains(want, part) {
				t.Errorf("%q: %q, want %q", template, got, want)
			}
		}
		if want != "" && strings.Contains(got, "records no merge") != strings.Contains(want, text) {
			t.Errorf("%q: %q names the wrong harm", template, got)
		}
	}
}
