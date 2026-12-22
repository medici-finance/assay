package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// statusrepos_test.go — #7921: a live `status` with no --repo built a forge endpoint from the
// empty slug and failed with `cannot list refs/dispatch/* on : … repo "" is not an owner/name
// slug`. With no --repo it must read the roster's repo set; with no roster repo set it must
// refuse and name --repo. The claim-namespace reader itself refuses an empty slug, so no other
// caller can repeat the defect.

// withRosterFile installs roster.env content into a private config home and reloads.
func withRosterFile(t *testing.T, content string) {
	t.Helper()
	home := t.TempDir()
	dir := filepath.Join(home, ".config", "assay")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "roster.env"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv(deskkit.EnvConfigHome, "")
	t.Setenv("DESK_LOOP", "the-desk")
	deskkit.ReloadConfig()
	t.Cleanup(deskkit.ReloadConfig)
}

// regression: #7921
func TestStatusReposFromRoster(t *testing.T) {
	withRosterFile(t, deskkit.EnvBlessLogin+"=ada:2001\n"+
		deskkit.EnvTrustedLogins+"=ada:2001\n"+
		deskkit.EnvAllowedRepos+"=example-org/b:ci:private,example-org/a:ci:public\n")

	got, err := statusRepos("")
	if err != nil {
		t.Fatalf("statusRepos(\"\"): %v", err)
	}
	if want := []string{"example-org/a", "example-org/b"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("statusRepos(\"\") = %q, want the roster set %q", got, want)
	}
	got, err = statusRepos("example-org/c")
	if err != nil || !reflect.DeepEqual(got, []string{"example-org/c"}) {
		t.Fatalf("statusRepos(explicit) = %q, %v; want only the explicit repo", got, err)
	}
}

// regression: #7921
func TestStatusNoRepoNamesFlag(t *testing.T) {
	withRosterFile(t, deskkit.EnvBlessLogin+"=ada:2001\n"+
		deskkit.EnvTrustedLogins+"=ada:2001\n")

	err := cmdStatus([]string{"--stops"})
	if err == nil {
		t.Fatal("status --stops with no --repo and no roster repo set succeeded; want a refusal")
	}
	msg := err.Error()
	if !strings.Contains(msg, "--repo") {
		t.Fatalf("refusal does not name --repo: %v", err)
	}
	if strings.Contains(msg, `repo ""`) || strings.Contains(msg, "* on :") {
		t.Fatalf("status still built an endpoint from the empty slug: %v", err)
	}
	if code := deskkit.ExitCodeOf(err); code != deskkit.ExitRefused {
		t.Fatalf("exit code = %d, want %d (refused): %v", code, deskkit.ExitRefused, err)
	}
}

// regression: #7921
// TestClaimListEmptySlugRefused pins the choke point: every claim-namespace read goes through
// claimListOpts, so any caller passing an empty slug is refused with the flag it lacks.
func TestClaimListEmptySlugRefused(t *testing.T) {
	withForgeFixture(t, "example-org/private", "github")
	withFixtureGitHubMinter(t, "fixture-installation-token", nil)

	for _, repo := range []string{"", "  "} {
		_, err := claimListOpts(repo)
		if err == nil {
			t.Fatalf("claimListOpts(%q) succeeded; want a refusal", repo)
		}
		if !strings.Contains(err.Error(), "--repo") || strings.Contains(err.Error(), `repo ""`) {
			t.Fatalf("claimListOpts(%q) error does not name --repo: %v", repo, err)
		}
		if code := deskkit.ExitCodeOf(err); code != deskkit.ExitRefused {
			t.Fatalf("claimListOpts(%q) exit code = %d, want %d", repo, code, deskkit.ExitRefused)
		}
	}
	if _, _, err := readLiveClaimsPage("", mustParseTS(t, "2026-09-02T12:00:00Z"), 1, ""); err == nil ||
		!strings.Contains(err.Error(), "--repo") {
		t.Fatalf("readLiveClaimsPage(\"\") = %v; want the --repo refusal", err)
	}
}
