package forge

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Only this package may take a role's GitHub token without asking first which forge serves the repository; a command calls AppToken.
func TestNoCommandTakesATokenUnchecked(t *testing.T) {
	files, _ := filepath.Glob("../../*/*/*.go")
	deeper, _ := filepath.Glob("../../internal/*/*/*.go")
	files = append(files, deeper...)
	if len(files) < 100 {
		t.Fatalf("only %d source files found", len(files))
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") || filepath.Base(filepath.Dir(f)) == "forge" {
			continue
		}
		if raw, err := os.ReadFile(f); err != nil || strings.Contains(string(raw), "cred.RoleToken(") {
			t.Errorf("%s: calls cred.RoleToken (or cannot be read: %v); use forge.AppToken", f, err)
		}
	}
}
