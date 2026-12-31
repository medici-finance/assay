package main

import (
	"os"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// A GitHub read credential is minted for the flip only when the origin is on github.com. A
// repository that the roster maps to GitLab has its own host, which this check leaves alone.
//
// regression: #9630
func TestFlipApprovalOriginHost(t *testing.T) {
	setupFake(t)
	mints := 0
	mintTokenFn = func(string) (deskkit.RoleCredential, error) {
		mints++
		return deskkit.RoleCredential{Token: "fixture"}, nil
	}
	repo := fixtureRepo
	for origin, want := range map[string]int{
		"https://github.com/" + repo + ".git":            1,
		"git" + "@" + "github.com:" + repo + ".git":      1,
		"ssh://" + "git" + "@" + "github.com/" + repo:    1,
		"https://other.example/" + repo + ".git":         0,
		"git" + "@" + "other.example:" + repo + ".git":   0,
		"ssh://" + "git" + "@" + "other.example/" + repo: 0,
		"https://github.com.other.example/" + repo:       0,
		"https://gitlab.com/" + repo + ".git":            0,
	} {
		root := t.TempDir()
		flGit(t, root, "init", "-q")
		flGit(t, root, "remote", "add", "origin", origin)
		mints = 0
		_, err := prepareFlipApproval(root, childOptions{acceptanceForge: true})
		if mints != want || (err == nil) != (want == 1) {
			t.Errorf("origin %q: %d mints, error %v; want %d", origin, mints, err, want)
		}
		if want == 0 && deskkit.ExitCodeOf(err) != deskkit.ExitRefused {
			t.Errorf("origin %q: error %v; want a refusal", origin, err)
		}
	}

	plantGitLabVerifierRoster(t, os.Getenv("HOME"))
	root := t.TempDir()
	flGit(t, root, "init", "-q")
	flGit(t, root, "remote", "add", "origin", "https://gitlab.example.com/"+repo+".git")
	mints = 0
	if _, err := prepareFlipApproval(root, childOptions{acceptanceForge: true}); err != nil || mints != 1 {
		t.Errorf("GitLab repository: %d mints, error %v; want 1 and none", mints, err)
	}
}
