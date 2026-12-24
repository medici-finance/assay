package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/rebuild/internal/forge"
)

// The lane merges without a person, and only where the GitHub App token answers for it.
func TestNoTokenForAnotherForge(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	dir := filepath.Join(home, ".config", "assay")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "roster.env"), []byte("ASSAY_REPO_FORGES=o/r=gitlab\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := forge.AppToken("reviewer", "o/r"); err == nil || !strings.Contains(err.Error(), "not GitHub") {
		t.Errorf("%v", err)
	}
}
