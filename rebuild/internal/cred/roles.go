package cred

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const provisioningDoc = "docs/github-apps-setup.md"

// Roles are the App identities, sorted.
var Roles = []string{"auditor", "cell-issues", "desk", "intake-loop", "issue-loop", "release-runner", "reviewer", "verifier", "worker"}

func KnownRole(role string) bool { return slices.Contains(Roles, role) }

func unknownRole(role string) error {
	return kit.Refused("unknown role " + role + "; valid: " + strings.Join(Roles, ", "))
}

func expandHome(p string) string {
	if h, err := os.UserHomeDir(); err == nil && strings.HasPrefix(p, "~/") {
		return filepath.Join(h, p[2:])
	}
	return p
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
