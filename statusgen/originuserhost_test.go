package main

import (
	"strings"
	"testing"
)

// regression: #9630
func TestOriginUserHostChars(t *testing.T) {
	scanWithRoster(t, witnessVisibilityRoster())
	t.Setenv("GITHUB_REPOSITORY", "")
	const refused = "[other.example]@github.com:"
	for prefix, want := range map[string]string{
		"git@github.com:":       originRepoFixture,
		"org-1_2.x@github.com:": originRepoFixture,
		"github.com:":           originRepoFixture,
		refused:                 "",
		"a%5Bb@github.com:":     "",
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
	if repo, _, why := approvalAuthority(vfBrief(root)); repo != "" || !strings.Contains(why, "origin URL form is unsupported") {
		t.Errorf("approvalAuthority = %q, %q; want no repository and an unsupported form", repo, why)
	}
	runGit(t, root, "remote", "set-url", "origin", refused+adoptRepo+".git")
	if _, err := coordinatorHistory(root); err == nil || err.Error() != "cannot determine GitHub repository" {
		t.Errorf("coordinatorHistory error = %v, want the repository undetermined", err)
	}
}
