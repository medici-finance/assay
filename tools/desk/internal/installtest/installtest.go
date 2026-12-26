// Package installtest gives a test binary an installation of its own. The desk programs read the
// operator's hooks and run git only from folders that belong to root, and trust no owner outside the
// initial user namespace. That rule is deskkit's, and nothing here changes it. A test that is not about
// the machine's installation says here what stands in for it, so its answer is the same on a developer's
// machine, in a container and in the check runner's sandbox.
//
// Only _test.go files import this package (TestOnlyTestsUseIt). It reaches deskkit's unexported parts by
// name, so that no shipped program holds a way to replace them.
package installtest

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	_ "unsafe" // for go:linkname

	_ "github.com/medici-finance/assay/tools/desk/internal/deskkit"
	_ "github.com/medici-finance/assay/tools/desk/internal/gitmaintenance"
)

//go:linkname readHookConfig github.com/medici-finance/assay/tools/desk/internal/deskkit.readHookConfig
var readHookConfig func() ([]byte, error)

//go:linkname resolveGit github.com/medici-finance/assay/tools/desk/internal/gitmaintenance.resolveGit
var resolveGit func() (string, error)

// Install is for TestMain. It makes an empty folder the installation of this test binary: hooks are read
// from etc/hooks.yaml in it, and maintenance runs the git that the test itself finds. The returned
// function removes the folder.
func Install() (remove func()) {
	mustTest()
	dir, err := os.MkdirTemp("", "desk-install-")
	if err != nil {
		panic("installtest: " + err.Error())
	}
	readHookConfig = func() ([]byte, error) { return os.ReadFile(filepath.Join(dir, "etc", "hooks.yaml")) }
	resolveGit = Git
	return func() { _ = os.RemoveAll(dir) }
}

// Git is the git that the test itself finds. It stands in for deskkit.SystemGit in the variable that a
// program keeps for its tests.
func Git() (string, error) {
	mustTest()
	return exec.LookPath("git")
}

func mustTest() {
	if !testing.Testing() {
		panic("installtest: only a test may bring its own installation")
	}
}
