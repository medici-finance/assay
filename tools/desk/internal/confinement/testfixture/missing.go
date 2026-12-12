// Package testfixture separates missing-backend refusal tests from the
// Linux qualification runs, where the real backend must work.
package testfixture

import (
	"os"
	"runtime"
	"testing"
)

// MissingBubblewrap only recognizes an absent package. A present but broken
// installation must surface as a test failure, even on a development host.
func MissingBubblewrap(t *testing.T) bool {
	t.Helper()
	if runtime.GOOS != "linux" {
		return false
	}
	_, err := os.Stat("/usr/bin/bwrap")
	if os.IsNotExist(err) {
		if os.Getenv("ASSAY_REQUIRE_BWRAP") == "1" {
			t.Fatal("qualification requires /usr/bin/bwrap")
		}
		t.Log("checking refusal without /usr/bin/bwrap")
		return true
	}
	if err != nil {
		t.Fatal(err)
	}
	return false
}
