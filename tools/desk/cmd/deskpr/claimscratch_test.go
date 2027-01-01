package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// A body file in another claim's scratch folder is refused; the run's own is read.
//
// regression: #9799
func TestBodyFileInClaimFolder(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	paths := map[string]string{}
	for _, key := range []string{"example--07", "example--08"} {
		dir, err := deskkit.MakeClaimScratchDir(key)
		if err != nil {
			t.Fatal(err)
		}
		paths[key] = filepath.Join(dir, "body.md")
		if err := os.WriteFile(paths[key], []byte("1. decision: a\n   alternative: b\n   cost: c\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	defer deskkit.SetRunKeyForTest("example--07")()
	for what, read := range map[string]func(p string) error{
		"--body-file": func(p string) error { _, err := readBody(p, ""); return err },
		"--decided":   func(p string) error { _, err := readDecidedItems(p); return err },
	} {
		if err := read(paths["example--07"]); err != nil {
			t.Errorf("%s: the run's own file: %v", what, err)
		}
		if err := read(paths["example--08"]); deskkit.ExitCodeOf(err) != deskkit.ExitRefused {
			t.Errorf("%s: another claim's file gave %v, want a refusal", what, err)
		}
	}
}
