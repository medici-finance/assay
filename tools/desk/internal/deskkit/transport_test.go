package deskkit

import (
	"net/url"
	"testing"
)

func withGitLabOrigin(t *testing.T, origin string) {
	t.Helper()
	t.Cleanup(SetGitLabOriginForTest(origin))
}

// regression: #8684
func TestGitLabOriginBeforePAT(t *testing.T) {
	prev := readGitLabPAT
	t.Cleanup(func() { readGitLabPAT = prev })
	calls := 0
	readGitLabPAT = func(string) (string, string, error) { calls++; return "fixture", "", nil }
	for _, origin := range []string{"", "http://example.invalid", (&url.URL{Scheme: "https", User: url.User("user"), Host: "example.invalid"}).String(), "https://example.invalid?", "https://example.invalid#", "https://example.invalid/other"} {
		withGitLabOrigin(t, origin)
		if _, _, err := gitlabCustody("worker"); err == nil || calls != 0 {
			t.Fatal("invalid operator endpoint reached custody")
		}
	}
	withGitLabOrigin(t, "https://git.example.invalid")
	for _, base := range []string{"https://other.invalid/api/v4", "https://git.example.invalid:8443", "http://git.example.invalid", "https://git.example.invalid/api/v4?x"} {
		t.Setenv("GITLAB_API_BASE", base)
		if _, _, err := gitlabCustody("worker"); err == nil || calls != 0 {
			t.Fatal("mismatched endpoint reached custody")
		}
	}
	t.Setenv("GITLAB_API_BASE", "https://GIT.example.invalid:443/api/v4")
	if tok, base, err := gitlabCustody("worker"); err != nil || tok != "fixture" || base != "https://git.example.invalid" || calls != 1 {
		t.Fatalf("approved endpoint: %s %v", base, err)
	}
}

// regression: #8684
func TestWindowsTransportDefaults(t *testing.T) {
	settings, err := transportSettingsFor("windows")
	if err != nil || settings != (TransportSettings{}) {
		t.Fatalf("Windows should use absent transport settings, got %+v, %v", settings, err)
	}
}
