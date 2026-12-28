package deskkit

import "testing"

// Renewal moves an evidence landing onto a freshly resolved backend of the same role and
// kind, keeping its publication snapshot; anything else is refused and changes nothing.
func TestRenewLandingCredential(t *testing.T) {
	repo := ForgeRepo{Owner: "o", Name: "r"}
	landingOf := func() (Forge, *evidenceLandingForge) {
		f := EvidenceLandingForge(OutboundChecked(&GitHubForge{Token: "old"}, "verifier"), repo, "a.md", "main")
		e := f.(*outboundForge).Forge.(*evidenceLandingForge)
		e.prior = &FileContent{Exists: true, SHA: "blob"}
		return f, e
	}

	landing, e := landingOf()
	if err := RenewLandingCredential(landing, OutboundChecked(&GitHubForge{Token: "new"}, "verifier")); err != nil {
		t.Fatal(err)
	}
	if got := backendOf(landing).(*GitHubForge).Token; got != "new" || landing.(*outboundForge).Forge != e || e.prior.SHA != "blob" {
		t.Fatalf("after renewal: token %q, snapshot kept %v", got, landing.(*outboundForge).Forge == e && e.prior.SHA == "blob")
	}

	plain := OutboundChecked(&GitHubForge{Token: "old"}, "verifier")
	if err := RenewLandingCredential(plain, OutboundChecked(&GitHubForge{Token: "new"}, "verifier")); err != nil ||
		backendOf(plain).(*GitHubForge).Token != "new" {
		t.Fatalf("plain checked forge not renewed: %v", err)
	}

	for name, next := range map[string]Forge{
		"other role": OutboundChecked(&GitHubForge{Token: "new"}, "worker"),
		"other kind": OutboundChecked(&GitLabForge{Token: "new"}, "verifier"),
		"unchecked":  &GitHubForge{Token: "new"},
		"a landing":  EvidenceLandingForge(OutboundChecked(&GitHubForge{Token: "new"}, "verifier"), repo, "a.md", "main"),
		"nil":        nil,
	} {
		landing, _ := landingOf()
		if err := RenewLandingCredential(landing, next); ExitCodeOf(err) != ExitRefused {
			t.Errorf("%s: err %v, want a refusal", name, err)
		}
		if got := backendOf(landing).(*GitHubForge).Token; got != "old" {
			t.Errorf("%s: refused renewal still moved the landing to %q", name, got)
		}
	}
}
