package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// This fixture has no working credential helper. A claim uses its own transport.
func claimTransportFixture(t *testing.T) {
	t.Helper()
	t.Setenv("GIT_CONFIG_COUNT", "10")
	for i, host := range []string{"first.example.org", "second.example.org"} {
		scope := "https://" + host + "/org/repo"
		cred, http := "credential."+scope+".", "http."+scope+"."
		for j, kv := range [][2]string{
			{cred + "helper", ""}, {cred + "helper", "fixture-only"},
			{cred + "useHttpPath", "true"}, {http + "proactiveAuth", "auto"},
			{http + "followRedirects", "false"},
		} {
			n := strconv.Itoa(i*5 + j)
			t.Setenv("GIT_CONFIG_KEY_"+n, kv[0])
			t.Setenv("GIT_CONFIG_VALUE_"+n, kv[1])
		}
	}
}

// regression: #8799
func TestClaimTransportProfile(t *testing.T) {
	withClaimRoster(t, map[string]string{"ASSAY_REPO_FORGES": "example-org/selected=github"})
	for _, pin := range []string{"", "https://github.com:443/example-org/example-repo.git"} {
		t.Run("pin="+pin, func(t *testing.T) {
			pinnedOrigin(t, pin)
			claimTransportFixture(t)
			// Use native git only as a test oracle on the offline repository.
			t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
			t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
			out, err := exec.Command("git", "remote", "get-url", "--all", "origin").Output()
			if err != nil {
				t.Fatal(err)
			}
			const origin = "https://github.com/example-org/example-repo.git"
			want := origin
			if pin != "" {
				want = pin
			}
			if strings.TrimSpace(string(out)) != want {
				t.Fatal("unexpected native origin")
			}
			got, err := checkedOriginURL(".")
			if err != nil || got != origin {
				t.Fatalf("claim origin = %q, %v", got, err)
			}
			if !gitcore.OriginConfigInjected() || gitcore.CommandConfigQualified() {
				t.Fatal("broadened general command profile")
			}
			repo, err := gitcore.Open(".")
			if err != nil {
				t.Fatal(err)
			}
			if _, err = deskkit.SlugRemoteURL(repo, "origin"); !errors.Is(err, gitcore.ErrRemoteScopeUnmerged) {
				t.Fatal("broadened other slug readers")
			}
			t.Setenv("GH_TOKEN", "offline-fixture")
			store, err := newForgeStore("example-org/selected", "", func() (string, error) { return checkedOriginURL(".") })
			if err != nil {
				t.Fatal(err)
			}
			if store.(*gogitStore).url != "https://github.com/example-org/selected.git" {
				t.Fatal("transport settings chose the claim endpoint")
			}
			if os.Getenv("GIT_CONFIG_COUNT") != "10" || os.Getenv("GIT_CONFIG_VALUE_1") != "fixture-only" {
				t.Fatal("environment changed")
			}
		})
	}
}

func TestClaimTransportRefusesOtherConfig(t *testing.T) {
	pinnedOrigin(t, "")
	claimTransportFixture(t)
	for _, tc := range []struct{ name, key, value string }{
		{"bad-count", "GIT_CONFIG_COUNT", "010"},
		{"partial", "GIT_CONFIG_COUNT", "5"},
		{"extra", "GIT_CONFIG_COUNT", "11"},
		{"include", "GIT_CONFIG_KEY_2", "include.path"},
		{"scope", "GIT_CONFIG_KEY_8", "http.https://third.example.org/org/repo.proactiveAuth"},
		{"unscoped", "GIT_CONFIG_KEY_0", "credential.helper"},
		{"missing-reset", "GIT_CONFIG_VALUE_5", "fixture-only"},
		{"no-helper", "GIT_CONFIG_VALUE_1", ""},
		{"redirect", "GIT_CONFIG_VALUE_9", "true"},
		{"path", "GIT_CONFIG_VALUE_2", "false"},
		{"auth", "GIT_CONFIG_VALUE_3", "none"},
		{"rewrite", "GIT_CONFIG_KEY_9", "url.https://other.example.org/.insteadOf"},
		{"config", "GIT_CONFIG", "fixture-only"},
		{"parameters", "GIT_CONFIG_PARAMETERS", "fixture-only"},
		{"worktree", "GIT_WORK_TREE", "fixture-only"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(tc.key, tc.value)
			requireClaimScopeRefusal(t)
		})
	}
	t.Run("absent-reset", func(t *testing.T) {
		t.Setenv("GIT_CONFIG_VALUE_0", "")
		if err := os.Unsetenv("GIT_CONFIG_VALUE_0"); err != nil {
			t.Fatal(err)
		}
		requireClaimScopeRefusal(t)
	})
	for _, tc := range []struct{ name, from, to string }{
		{"duplicate-host", "second.example.org", "first.example.org"},
		{"different-path", "second.example.org/org/repo", "second.example.org/other"},
		{"cleartext", "https://", "http://"},
		{"userinfo", "second.example.org", "example@second.example.org"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for i := 5; i < 10; i++ {
				key := "GIT_CONFIG_KEY_" + strconv.Itoa(i)
				t.Setenv(key, strings.ReplaceAll(os.Getenv(key), tc.from, tc.to))
			}
			requireClaimScopeRefusal(t)
		})
	}
	for i := range 10 {
		t.Run("remote-at-"+strconv.Itoa(i), func(t *testing.T) {
			t.Setenv("GIT_CONFIG_KEY_"+strconv.Itoa(i), "remote.origin.url")
			requireClaimScopeRefusal(t)
		})
	}
}

func TestClaimTransportRefusesRepositoryInclude(t *testing.T) {
	pinnedOrigin(t, "")
	f, err := os.OpenFile(filepath.Join(".git", "config"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.WriteString("[include]\n path = fixture-only\n")
	if closeErr := f.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if err != nil {
		t.Fatal(err)
	}
	claimTransportFixture(t)
	requireClaimScopeRefusal(t)
}

func TestClaimTransportRefusesForeignPin(t *testing.T) {
	pinnedOrigin(t, "https://github.com/example-org/other.git")
	claimTransportFixture(t)
	requireClaimScopeRefusal(t)
}

func requireClaimScopeRefusal(t *testing.T) {
	t.Helper()
	_, err := newForgeStore("example-org/selected", filepath.Join(t.TempDir(), "absent"), func() (string, error) { return checkedOriginURL(".") })
	if !errors.Is(err, gitcore.ErrRemoteScopeUnmerged) || strings.Contains(err.Error(), "fixture-only") {
		t.Fatalf("want scope refusal before credential access, got %v", err)
	}
}
