package main

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

func TestLabelNeedsARole(t *testing.T) {
	for _, label := range []string{vocabulary[0].label, "nonsense"} {
		_, err := authorize(label, " \t")
		if !kit.IsRefused(err) || !strings.Contains(err.Error(), "refused: no session role resolved") {
			t.Errorf("%s with no role: %v; want a refusal", label, err)
		}
	}
}
