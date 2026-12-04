package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// regression: #5877
func TestInitRefusesForeignCell(t *testing.T) {
	opHome := setupTest(t)
	opCfg := filepath.Join(opHome, ".config", "assay")
	cellCfg := filepath.Join(t.TempDir(), "cells", "p", "home", ".config", "assay")
	for _, d := range []string{opCfg, cellCfg} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	// A peer window's marker with the operator's HOME and no ASSAY_CONFIG_HOME: the head of the
	// search path is the operator's config home, which the marker does not name.
	t.Setenv(deskkit.EnvCellIdentityHome, cellCfg)

	var out, errb bytes.Buffer
	code := run([]string{"init", "--tier", "team", "--owner", "me", "--no-browser", "--dry-run"}, &out, &errb)
	if code != deskkit.ExitRefused || !strings.Contains(errb.String(), "refused: cell identity home") {
		t.Fatalf("init under a foreign config home: exit %d, stderr %q", code, errb.String())
	}
	if err := writePEM("example-act", "TEST-BYTES"); !errors.Is(err, deskkit.ErrCellIdentityHome) {
		t.Fatalf("writePEM = %v, want the cell identity refusal", err)
	}
	if err := mergeAppsEnv(map[string]string{"EXAMPLE_ACT_APP_ID": "1"}); !errors.Is(err, deskkit.ErrCellIdentityHome) {
		t.Fatalf("mergeAppsEnv = %v, want the cell identity refusal", err)
	}
	if err := saveState(&StateFile{}); !errors.Is(err, deskkit.ErrCellIdentityHome) {
		t.Fatalf("saveState = %v, want the cell identity refusal", err)
	}
	if got := readAppsEnv(); got != "" {
		t.Fatalf("readAppsEnv read %q after a refusal", got)
	}
	ents, err := os.ReadDir(opCfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(ents) != 0 {
		t.Fatalf("the operator's config home was written: %d entries", len(ents))
	}
}
