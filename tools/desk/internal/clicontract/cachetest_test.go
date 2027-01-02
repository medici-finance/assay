package clicontract

import (
	"os"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/cachetest"
)

// TestMain keeps the desk tools that these tests build off the operator's cache directory (see
// package cachetest).
func TestMain(m *testing.M) {
	restoreCache := cachetest.Isolate("")
	code := m.Run()
	restoreCache()
	os.Exit(code)
}
