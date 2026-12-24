package cred

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	appsFile        = "apps.env"
	provisioningDoc = "docs/github-apps-setup.md"
)

// Roles are the App identities, sorted.
var Roles = []string{"auditor", "cell-issues", "desk", "intake-loop", "issue-loop", "release-runner", "reviewer", "verifier", "worker"}

func KnownRole(role string) bool { return slices.Contains(Roles, role) }

func unknownRole(role string) error {
	return kit.Refused("unknown role " + role + "; valid: " + strings.Join(Roles, ", "))
}

func envName(name string) string { return strings.ToUpper(strings.ReplaceAll(name, "-", "_")) }

func appEnvPrefix(app string) string {
	return strings.TrimSuffix(envName(strings.TrimSpace(app)), "_APP")
}

func expandHome(p string) string {
	if h, err := os.UserHomeDir(); err == nil && strings.HasPrefix(p, "~/") {
		return filepath.Join(h, p[2:])
	}
	return p
}

// appSetting reads one value from the environment, then from apps.env.
func appSetting(key string) (value string, searched []string) {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v, nil
	}
	path, searched, _ := kit.FindConfigFile(appsFile)
	f, err := os.Open(path)
	if err != nil {
		return "", searched
	}
	defer f.Close()
	for sc := bufio.NewScanner(f); sc.Scan(); {
		line := strings.TrimSpace(sc.Text())
		k, v, ok := strings.Cut(strings.TrimSpace(strings.TrimPrefix(line, "export ")), "=")
		if ok && !strings.HasPrefix(line, "#") && strings.TrimSpace(k) == key {
			return strings.TrimSpace(strings.Trim(strings.TrimSpace(v), `"'`)), searched
		}
	}
	return "", searched
}

// AppBinding names the App a role acts as.
func AppBinding(role string) string {
	if v, _ := appSetting(envName(role) + "_APP"); v != "" {
		return v
	}
	return role + "-app"
}

func appID(kind, name, key string) (string, error) {
	v, searched := appSetting(key)
	if v == "" {
		return "", fmt.Errorf("no App ID for %s %q: set %s, or add it to %s in one of: %s", kind, name, key, appsFile, strings.Join(searched, ", "))
	}
	return v, nil
}

// InstallID names a role's configured installation for an account.
func InstallID(role, owner string) (string, error) {
	single := envName(role) + "_INSTALL_ID"
	perOwner := single + "_" + envName(owner)
	for _, key := range []string{single, perOwner} {
		if v, _ := appSetting(key); v != "" {
			return v, nil
		}
	}
	path, _, _ := kit.FindConfigFile(appsFile)
	return "", fmt.Errorf("no installation id for role %q owner %q: set %s (single installation) or %s (per-owner), in the environment or %s",
		role, owner, single, perOwner, path)
}

func pemPath(app, prefix string) (string, error) {
	if err := kit.CellIdentityRefusal(); err != nil {
		return "", err
	}
	if v := strings.TrimSpace(os.Getenv(prefix + "_PEM")); v != "" {
		return expandHome(v), nil
	}
	name := app + ".pem"
	path, searched, found := kit.FindConfigFile(name)
	if found {
		return path, nil
	}
	return path, kit.Unverifiable(fmt.Sprintf("private key not found: no %s on the App-credential search path. Searched: %s. If this "+
		"deployment provisions role pems and apps.env elsewhere (its walkthrough records where: %s), set %s to that directory, or set %s_PEM "+
		"to the key path. A fresh shell cannot mint any App token until this is closed (#794).",
		name, strings.Join(searched, ", "), provisioningDoc, kit.EnvConfigHome, prefix), nil)
}
