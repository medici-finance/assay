package main

import (
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// regression: #8684
func TestClaimRequiresRosterInstance(t *testing.T) {
	withClaimRoster(t, map[string]string{"ASSAY_REPO_FORGES": "team/project=github"})
	t.Setenv("GH_TOKEN", "fixture")
	if _, err := newForgeStore("team/project", "", func() (string, error) { return "https://other.invalid/team/project", nil }); err == nil {
		t.Fatal("accepted an unapproved instance")
	}
	if _, err := newForgeStore("team/project", "", func() (string, error) { return "https://github.com/team/project", nil }); err != nil {
		t.Fatalf("approved instance: %v", err)
	}
}

// regression: #8684
func TestSSHClaimPort(t *testing.T) {
	withClaimRoster(t, map[string]string{"ASSAY_REPO_FORGES": "team/project=gitlab"})
	t.Cleanup(deskkit.SetGitLabOriginForTest("https://gitlab.com:8443"))
	t.Setenv("GITLAB_API_BASE", "")
	t.Setenv("GITLAB_TOKEN", "fixture")
	store, err := newForgeStore("team/project", "", func() (string, error) { return "ssh://gitlab.com/team/project.git", nil })
	if err != nil || store.(*gogitStore).host != "gitlab.com:8443" {
		t.Fatalf("approved SSH instance did not retain its HTTPS port: %v", err)
	}
	if _, err := newForgeStore("team/project", "", func() (string, error) { return "https://gitlab.com/team/project", nil }); err == nil {
		t.Fatal("mismatched HTTPS port accepted")
	}
}
