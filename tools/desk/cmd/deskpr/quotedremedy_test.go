package main

import (
	"strings"
	"testing"
)

// The remedy is one line to paste, so the worktree path and the URL must each stay one word.
//
// regression: #9665
func TestPushRemedyQuoted(t *testing.T) {
	const url = "https://example.com/o/n.git"
	for _, dir := range []string{"/w/a b", "/w/a;b"} {
		got := pushRemedy(dir, "o/n", url)
		git := "git -C '" + dir + "' config "
		for _, want := range []string{
			git + "extensions.worktreeConfig true && ",
			git + "--worktree --replace-all remote.origin.pushurl '' && ",
			git + "--worktree --add remote.origin.pushurl " + url + "\n",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("remedy lacks %q in:\n%s", want, got)
			}
		}
	}
	// A host read from the fetch URL can carry anything.
	got := pushRemedy("/w", "o/n", "git@ex;ample.com:o/n.git")
	if want := "remote.origin.pushurl 'https://ex;ample.com/o/n.git'\n"; !strings.Contains(got, want) {
		t.Errorf("remedy lacks %q in:\n%s", want, got)
	}
}
