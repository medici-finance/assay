package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// regression: #5877
func TestProvisionRefusesForeignCell(t *testing.T) {
	r := recordFleet(t)
	cellCfg := filepath.Join(t.TempDir(), "cells", "p", "home", ".config", "assay")
	if err := os.MkdirAll(cellCfg, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv(deskkit.EnvConfigHome, "")
	// A peer window's marker with the operator's HOME: the default output directory would be the
	// operator's config home, which the marker does not name.
	t.Setenv(deskkit.EnvCellIdentityHome, cellCfg)
	code, _, stderr := r.exec(pBase()...)
	if code != exitRefused || r.calls != 0 || !strings.Contains(stderr, "refused: cell identity home") {
		t.Fatalf("provision under a foreign config home: exit %d, calls %d\n%s", code, r.calls, stderr)
	}
}
