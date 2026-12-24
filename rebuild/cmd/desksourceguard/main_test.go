package main

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

func TestCheckCommit(t *testing.T) {
	good := strings.Repeat("a1", 20)
	if err := checkCommit("d", good); err != nil {
		t.Error(err)
	}
	for _, bad := range []string{"", good[:39], good + "0", strings.ToUpper(good), "refs/heads/main"} {
		if err := checkCommit("d", bad); !kit.IsUnverifiable(err) || !strings.Contains(err.Error(), "git reported a HEAD that is not a 40-hex commit for d: ") {
			t.Errorf("%q: %v", bad, err)
		}
	}
}
