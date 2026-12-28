// Package sandboxtest is the one place where a test gives up for want of a sandbox.
package sandboxtest

import (
	"context"
	"os"
	"testing"
)

// Var set to Required makes a machine without a sandbox fail the test. Otherwise a suite that
// skipped every test of the sandbox reads like one that passed them.
const (
	Var      = "ASSAY_TEST_SANDBOX"
	Required = "required"
)

// Need ends the test when the sandbox that ready asks about does not start here.
func Need(t testing.TB, ready func(context.Context) error) {
	t.Helper()
	err := ready(t.Context())
	switch want := os.Getenv(Var); {
	case want != "" && want != Required:
		t.Fatalf("%s is %q; it is %q or not set", Var, want, Required)
	case err == nil:
	case want == Required:
		t.Fatalf("no sandbox on this machine, and %s=%s: %v", Var, Required, err)
	default:
		t.Skipf("no sandbox on this machine: %v", err)
	}
}
