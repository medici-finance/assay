// Package sandboxtest is the one place where a test gives up for want of a sandbox.
package sandboxtest

import (
	"context"
	"os"
	"path/filepath"
	"strings"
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

// ShowGo puts the whole folder of Go on PATH, for TestMain. Of what is no system folder a check in
// a sandbox sees only the folders on PATH, and go looks for its library beside its own folder bin.
func ShowGo() error {
	path := os.Getenv("PATH")
	for _, bin := range filepath.SplitList(path) {
		if _, err := os.Stat(filepath.Join(bin, "go")); err != nil {
			continue
		}
		root := filepath.Dir(bin)
		if _, err := os.Stat(filepath.Join(root, "src", "runtime")); err != nil {
			return nil // the first go counts, and this one has its library elsewhere
		}
		return os.Setenv("PATH", strings.Join([]string{root, path}, string(filepath.ListSeparator)))
	}
	return nil
}
