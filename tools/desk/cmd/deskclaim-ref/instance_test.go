package main

import "testing"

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
