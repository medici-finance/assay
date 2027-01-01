// Package testbin builds the binaries that tests drive, and removes their folders when the test
// binary ends (#10416). A folder that serves every test of a package cannot come from t.TempDir, and
// a defer in a TestMain does not run past os.Exit, so a package's TestMain hands its run to Run:
//
//	func TestMain(m *testing.M) {
//		os.Exit(testbin.Run(func() int { return gitquiet.Run(m) }))
//	}
//
// A test run that is killed, times out or panics never returns from Run and leaves its folders.
package testbin

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/medici-finance/assay/gitquiet/goquiet"
)

type binary struct {
	path string
	err  error
}

var (
	mu      sync.Mutex
	running bool
	dirs    []string
	built   = map[string]binary{}
)

// Run calls run, which runs the package's tests, then removes every folder that Dir and Build made.
func Run(run func() int) int {
	mu.Lock()
	running = true
	mu.Unlock()
	defer remove()
	return run()
}

func remove() {
	mu.Lock()
	defer mu.Unlock()
	for _, dir := range dirs {
		if err := os.RemoveAll(dir); err != nil {
			fmt.Fprintf(os.Stderr, "testbin: %v\n", err)
		}
	}
	running, dirs, built = false, nil, map[string]binary{}
}

// Dir makes a folder under the temp root that lasts until Run returns. It refuses outside Run, where
// nothing would remove the folder.
func Dir(pattern string) (string, error) {
	mu.Lock()
	defer mu.Unlock()
	return dirLocked(pattern)
}

func dirLocked(pattern string) (string, error) {
	if !running {
		return "", errors.New("testbin: this package's TestMain must run its tests through testbin.Run")
	}
	dir, err := os.MkdirTemp("", pattern)
	if err != nil {
		return "", err
	}
	dirs = append(dirs, dir)
	return dir, nil
}

// Build builds the package in the working directory as a binary called name, once per test process,
// and returns its path.
func Build(t testing.TB, name string) string {
	t.Helper()
	mu.Lock()
	defer mu.Unlock()
	b, ok := built[name]
	if !ok {
		b = build(name)
		built[name] = b
	}
	if b.err != nil {
		t.Fatalf("building the binary under test: %v", b.err)
	}
	return b.path
}

func build(name string) binary {
	dir, err := dirLocked(name + "-bin-")
	if err != nil {
		return binary{err: err}
	}
	out := filepath.Join(dir, name)
	if runtime.GOOS == "windows" {
		out += ".exe"
	}
	if b, err := goquiet.Cmd(exec.Command("go", "build", "-o", out, ".")).CombinedOutput(); err != nil {
		return binary{err: fmt.Errorf("go build: %v\n%s", err, b)}
	}
	return binary{path: out}
}
