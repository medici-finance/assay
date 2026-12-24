package main

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

func TestSweepWithoutAnAnswer(t *testing.T) {
	err := printSweep("o/r", nil, nil, 100, false)
	if kit.ExitCodeOf(err) != kit.ExitUnverifiable || !strings.Contains(err.Error(), "sweep: could-not-check for o/r") ||
		!strings.Contains(err.Error(), "sweep: the forge returned no open-change result") {
		t.Errorf("%v; want could-not-check for the whole repository", err)
	}
	if err := printSweep("o/r", &forge.OpenChanges{}, nil, 100, false); err != nil {
		t.Errorf("an empty queue: %v", err)
	}
}
