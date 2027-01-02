package fleetharness

import (
	"os"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/cachetest"
	"github.com/medici-finance/assay/tools/desk/internal/gitquiet"
)

// TestMain stops git's automatic background maintenance in every repository these tests
// create, so a detached repack cannot race t.TempDir's cleanup (see package gitquiet). The
// desk tools that they build keep answers in the cache directory (see package cachetest).
func TestMain(m *testing.M) {
	restoreCache := cachetest.Isolate("")
	code := gitquiet.Run(m)
	restoreCache()
	os.Exit(code)
}
