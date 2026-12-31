package main

import (
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/hotfixreaders"
)

// regression: #4405
// TestUpgradeAssayHotfixReaders: only a bare vX.Y.Z is a resolvable upgrade target; a
// hotfix tag is refused.
func TestUpgradeAssayHotfixReaders(t *testing.T) {
	m, err := hotfixreaders.Load("upgrade-assay")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range m.Cases {
		got := "refuse"
		if bareUmbrella.MatchString(c.Tag) {
			got = "accept"
		}
		if want := c.Verdicts["upgrade-assay"]; got != want {
			t.Errorf("upgrade-assay reads %q as %s, matrix says %s", c.Tag, got, want)
		}
	}
}

// regression: #9460
func TestToInstalledHotfixReaders(t *testing.T) {
	m, err := hotfixreaders.Load("upgrade-assay-installed")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range m.Cases {
		got := "refuse"
		if noCatchupTarget(c.Tag) == "" {
			got = "accept"
		}
		if want := c.Verdicts["upgrade-assay-installed"]; got != want {
			t.Errorf("--to-installed reads %q as %s, matrix says %s", c.Tag, got, want)
		}
	}
}
