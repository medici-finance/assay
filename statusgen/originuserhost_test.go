package main

import (
	"strings"
	"testing"
)

// regression: #9630
func TestOriginUserHostChars(t *testing.T) {
	scanWithRoster(t, witnessVisibilityRoster())
	t.Setenv("GITHUB_REPOSITORY", "")
	at := "@" + "github.com"
	refused := "[other.example]" + at + ":"
	for prefix, want := range map[string]string{
		"git" + at + ":":       originRepoFixture,
		"org-1_2.x" + at + ":": originRepoFixture,
		"github.com:":          originRepoFixture,
		refused:                "",
		"a%5Bb" + at + ":":     "",
	} {
		origin := prefix + originRepoFixture + ".git"
		root := originRoot(t, origin)
		if got := repoFromOriginAt(root); got != want {
			t.Errorf("repoFromOriginAt with origin %q = %q, want %q", origin, got, want)
		}
		if got := doraTargetRepo(root); got != want {
			t.Errorf("doraTargetRepo with origin %q = %q, want %q", origin, got, want)
		}
		if got, err := attestationTrackingRepo(root); got != want || (err == nil) != (want != "") {
			t.Errorf("attestationTrackingRepo with origin %q = %q, %v, want %q", origin, got, err, want)
		}
	}

	root, _ := vfFixture(t, vfDefaults())
	runGit(t, root, "remote", "add", "origin", refused+rlRepo+".git")
	for _, origin := range []string{
		refused + rlRepo + ".git",
		"ssh://" + "git" + at + "/" + rlRepo + "?@" + "[other.example]/x",
		"ssh://" + "git" + at + "/" + rlRepo + "#x",
	} {
		runGit(t, root, "remote", "set-url", "origin", origin)
		if repo, _, why := approvalAuthority(vfBrief(root)); repo != "" || !strings.Contains(why, "origin URL form is unsupported") {
			t.Errorf("approvalAuthority with origin %q = %q, %q; want no repository and an unsupported form", origin, repo, why)
		}
	}
	runGit(t, root, "remote", "set-url", "origin", refused+adoptRepo+".git")
	if _, err := coordinatorHistory(root); err == nil || err.Error() != "cannot determine GitHub repository" {
		t.Errorf("coordinatorHistory error = %v, want the repository undetermined", err)
	}
}
