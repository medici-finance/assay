package main

import (
	"os"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/cachequiet"
	"github.com/medici-finance/assay/tools/desk/internal/gitquiet"
	"github.com/medici-finance/assay/tools/desk/internal/testbin"
)

// TestMain stops git's automatic background maintenance in every repository these tests
// create (the origin-remote fixtures), so a detached repack cannot race t.TempDir's cleanup
// (see package gitquiet). It first clears the cell's storage-admission variables, so no test
// reaches the operator's live Go-cache root through an inherited policy (see package
// cachequiet).
func TestMain(m *testing.M) {
	cachequiet.Isolate()
	os.Exit(testbin.Run(func() int { return gitquiet.Run(m) }))
}
