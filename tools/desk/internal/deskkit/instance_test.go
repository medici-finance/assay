package deskkit

import "testing"

// regression: #8684
func TestGitLabRequiresInstalledOrigin(t *testing.T) {
	plantCustody(t, "worker", "fixture")
	t.Setenv("GITLAB_API_BASE", "https://other.invalid/api/v4")
	if _, _, err := gitlabCustody("worker"); err == nil {
		t.Fatal("selected an instance from the invocation")
	}
}
