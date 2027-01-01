package main

import (
	"os"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/gitquiet"
	"github.com/medici-finance/assay/tools/desk/internal/installtest"
	"github.com/medici-finance/assay/tools/desk/internal/testbin"
)

// TestMain stops git's automatic background maintenance in every repository these tests
// create, so a detached repack cannot race t.TempDir's cleanup (see package gitquiet).
func TestMain(m *testing.M) {
	systemGit = installtest.Git
	os.Exit(testbin.Run(func() int { return gitquiet.Run(m) }))
}
