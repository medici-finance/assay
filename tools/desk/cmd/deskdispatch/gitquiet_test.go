package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/cachequiet"
	"github.com/medici-finance/assay/tools/desk/internal/cachetest"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/gitquiet"
	"github.com/medici-finance/assay/tools/desk/internal/installtest"
)

// TestMain stops git's automatic background maintenance in every repository these tests
// create, so a detached repack cannot race t.TempDir's cleanup (see package gitquiet). It
// first clears the cell's storage-admission variables, so no test reaches the operator's
// live Go-cache root through an inherited policy (see package cachequiet; #2491). A re-executed
// helper process (the admission fixture's claim tool or dispatcher) runs its role and exits first.
func TestMain(m *testing.M) {
	// Recording fixtures own the constructor and supply their own helper paths.
	resolveChild = func(name string) (string, error) { return name, nil }
	// Make every test an unheld window before anything runs, helper processes included, so no
	// test reads a holding container's real role-secret variable or mount (#6065): drop the
	// variables from this process (runCmdEnv's child strip reads it directly) and pin the two
	// seams. A role-secret test sets its own window with rsWindow or t.Setenv.
	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); deskkit.IsRoleSecretEnvName(name) {
			os.Unsetenv(name)
		}
	}
	roleSecretEnviron = func() []string { return nil }
	roleSecretMountGlob = filepath.Join(os.DevNull, "role-*")
	// A verifier dispatch prunes idle snapshots under the user cache directory; no test may
	// reach the real one (TestVerifySnapDispatchHook sets its own).
	verifySnapRoot = func() string { return "" }
	if code, ok := admitHelperMain(); ok {
		os.Exit(code)
	}
	hideEnclosingCheckout()
	cachequiet.Isolate()
	// Some tests run a desk tool that they build, which keeps answers in the cache directory.
	restoreCache := cachetest.Isolate("")
	remove := installtest.Install()
	code := gitquiet.Run(m)
	remove()
	restoreCache()
	os.Exit(code)
}

// hideEnclosingCheckout stops git discovery at the package directory, so no test reads the
// checkout that holds this source tree (#9174). The forge resolver falls back to the origin
// remote of the working directory's checkout when the roster names no forge; on a developer
// host that origin points at github.com, and a test that forgot to name its forge passed there
// and failed wherever the checkout has no origin (a verifier's history copy, a local clone).
// With discovery stopped here, the working directory is in no repository on any host, so such
// a test fails everywhere and each fixture must name its forge (pinFixtureForge, or a stubbed
// origin in its own fixture checkout). Fixture repositories under the test's temporary
// directories are not below this ceiling and are unaffected.
func hideEnclosingCheckout() {
	wd, err := os.Getwd()
	if err != nil {
		panic("hideEnclosingCheckout: " + err.Error())
	}
	if err := os.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(wd)); err != nil {
		panic("hideEnclosingCheckout: " + err.Error())
	}
}
