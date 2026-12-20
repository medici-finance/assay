package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/medici-finance/assay/gitquiet/goquiet"
)

// The CLI tests run this package as a built binary. Each used to build its own
// copy with `go build [flags] -o <tempdir>/statusgen .`, about fifty builds of
// the same source in one package run (#8639). They now share one build per set
// of flags per test binary: the first caller builds it with that same command,
// every later caller with the same flags gets the same path, and TestMain
// removes them all when the run ends.
//
// Each binary sits alone in its own directory, named statusgen, as each test's
// own copy did, so a test that puts that directory on PATH still finds only it.
// No test writes to it. A failed build fails every caller with the same output.
type sharedBuild struct {
	once sync.Once
	dir  string
	path string
	out  []byte
	err  error
}

var (
	sharedBuildsMu sync.Mutex
	sharedBuilds   = map[string]*sharedBuild{}
	// sharedBuildTmp is the temp root taken before any test runs, so a test
	// that sets TMPDIR for itself does not decide where the shared builds go.
	sharedBuildTmp = os.TempDir()
)

// sharedStatusgenBinary returns the path of this package's CLI built with
// `go build -o <path> .`, once per test binary.
func sharedStatusgenBinary(t *testing.T) string {
	t.Helper()
	return sharedStatusgenBuild(t)
}

// sharedStatusgenBuild returns the path of this package's CLI built with
// `go build <flags> -o <path> .`, once per distinct flags per test binary.
func sharedStatusgenBuild(t *testing.T, flags ...string) string {
	t.Helper()
	key := strings.Join(flags, "\x00")
	sharedBuildsMu.Lock()
	b := sharedBuilds[key]
	if b == nil {
		b = &sharedBuild{}
		sharedBuilds[key] = b
	}
	sharedBuildsMu.Unlock()
	b.once.Do(func() {
		dir, err := os.MkdirTemp(sharedBuildTmp, "statusgen-bin-")
		if err != nil {
			b.err = err
			return
		}
		b.dir = dir
		path := filepath.Join(dir, "statusgen")
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		args := append(append([]string{"build"}, flags...), "-o", path, ".")
		b.out, b.err = goquiet.Cmd(exec.CommandContext(ctx, "go", args...)).CombinedOutput()
		if b.err == nil {
			b.path = path
		}
	})
	if b.err != nil {
		t.Fatalf("go build: %v\n%s", b.err, b.out)
	}
	return b.path
}

// removeSharedStatusgenBinaries deletes the shared builds. TestMain calls it
// after the tests have run.
func removeSharedStatusgenBinaries() {
	sharedBuildsMu.Lock()
	defer sharedBuildsMu.Unlock()
	for _, b := range sharedBuilds {
		if b.dir != "" {
			_ = os.RemoveAll(b.dir)
		}
	}
	if skewBaseline.dir != "" {
		_ = os.RemoveAll(skewBaseline.dir)
	}
}
