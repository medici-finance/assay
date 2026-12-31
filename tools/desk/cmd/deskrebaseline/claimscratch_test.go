package main

import (
	"os"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// The PR body this tool mints and hands to deskpr passes deskpr's scratch-folder check.
//
// regression: #9799
func TestRebaselineBodyInFolder(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	if _, err := deskkit.MakeClaimScratchDir("example--07"); err != nil {
		t.Fatal(err)
	}
	defer deskkit.SetRunKeyForTest("example--07")()
	body, err := writePRBody("example", "07", 1, Classification{}, RowFacts{}, "old", "new", "unknown", "")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(body)
	if err := deskkit.CheckClaimScratchFile("--body-file", body); err != nil {
		t.Errorf("deskpr would refuse the body file this tool wrote: %v", err)
	}
}
