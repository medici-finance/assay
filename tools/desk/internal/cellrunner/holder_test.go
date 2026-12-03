//go:build darwin || linux

package cellrunner

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/cellcache"
)

// holderCell is the env var naming the cell dir a holder helper launches in.
// The policy travels as a path, never as the cache variables TestMain clears.
const holderCell = "CELLRUNNER_HOLDER_CELL"

// holderClose is the env var that makes the helper's grandchild close the
// inherited holder lock, as a runtime spawn or a descriptor-closing tool does.
const holderClose = "CELLRUNNER_HOLDER_CLOSE"

func holderPolicy(t *testing.T, cell string) cellcache.Policy {
	t.Helper()
	p, err := cellcache.Resolve(cell, func(k string) string {
		switch k {
		case "CELL_GO_CACHE":
			return "on"
		case "CELL_GO_CACHE_MIN_FREE":
			return "0"
		}
		return ""
	})
	if err != nil {
		t.Fatal(err)
	}
	return *p
}

// TestCacheHolderHelper is not a test: TestCacheHolderTree re-executes the
// test binary into it as a supervisor that launches a consumer tree through
// the real runner and is then killed before it can finish the lease.
func TestCacheHolderHelper(t *testing.T) {
	cell := os.Getenv(holderCell)
	if cell == "" {
		t.Skip("helper process only")
	}
	p := holderPolicy(t, cell)
	pids := filepath.Join(cell, "pids")
	// The child records its own pid and a background grandchild's, then
	// becomes a long sleep. The child keeps the descriptors it inherited; the
	// grandchild keeps them too, unless holderClose asks it to close fd 3
	// (the holder lock, the only extra descriptor the runner passes).
	grand := `sleep 300`
	if os.Getenv(holderClose) != "" {
		grand = `sleep 300 3>&-`
	}
	script := grand + ` </dev/null >/dev/null 2>&1 & echo $! >"$1.g"; echo $$ >"$1.c"; exec sleep 300 </dev/null >/dev/null 2>&1`
	_, _, err := Run(context.Background(), []string{"/bin/sh", "-c", script, "sh", pids}, p.Env(), "", io.Discard, io.Discard)
	t.Fatal("helper supervisor returned", err)
}

func readPid(t *testing.T, path string) int {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		b, err := os.ReadFile(path)
		if pid, perr := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && perr == nil && pid > 0 {
			return pid
		}
		if time.Now().After(deadline) {
			t.Fatalf("no pid in %s: %v", path, err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func killAndWait(t *testing.T, pid int) {
	t.Helper()
	_ = syscall.Kill(pid, syscall.SIGKILL)
	deadline := time.Now().Add(20 * time.Second)
	for !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
		if time.Now().After(deadline) {
			t.Fatalf("pid %d did not exit", pid)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func records(t *testing.T, p cellcache.Policy) int {
	t.Helper()
	// A record is "active-" and 32 hex digits; the lock's owner record beside
	// it ("<record>.holder") is not one.
	m, err := filepath.Glob(filepath.Join(p.Root, "active-"+strings.Repeat("?", 32)))
	if err != nil {
		t.Fatal(err)
	}
	return len(m)
}

func modFile(p cellcache.Policy) string { return filepath.Join(p.Root, "mod", "module", "file") }

// pinned asserts that no deletion path sweeps the record or the cache under it.
func pinned(t *testing.T, p cellcache.Policy, when string) {
	t.Helper()
	if r, err := cellcache.Check(p, false); err != nil || len(r.SkippedActive) != 1 {
		t.Fatalf("%s: clean swept a held record: %+v %v", when, r, err)
	}
	// A wipe keeps a held record's data; with no pressure left it records
	// clean, so the pin is the kept record, not an error (#8132).
	if r, err := cellcache.Wipe(p, false); err != nil || len(r.SkippedActive) != 1 {
		t.Fatalf("%s: wipe did not keep the held record: %+v %v", when, r, err)
	}
	if ok, err := cellcache.Reap(p); ok || err == nil {
		t.Fatalf("%s: reap accepted under a held record", when)
	}
	if _, err := os.Stat(modFile(p)); err != nil || records(t, p) != 1 {
		t.Fatalf("%s: held cache touched: %v", when, err)
	}
}

// regression: #8133
func TestCacheHolderTree(t *testing.T) { holderTree(t, false) }

// TestCacheHolderFdClosed is the tree whose grandchild closed the holder
// lock: once the child exits no process holds the lock, and only the child's
// process group, which the grandchild is still in, keeps the record live.
//
// regression: #8133
func TestCacheHolderFdClosed(t *testing.T) { holderTree(t, true) }

func holderTree(t *testing.T, closeFD bool) {
	cell, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p := holderPolicy(t, cell)
	if _, err = cellcache.Check(p, false); err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(filepath.Dir(modFile(p)), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(modFile(p), []byte("module"), 0600); err != nil {
		t.Fatal(err)
	}
	// Launch admits only fresh accounting past the timestamp safety margin.
	time.Sleep(cellcache.AdmitMtimeSlack)
	if _, err = cellcache.Check(p, false); err != nil {
		t.Fatal(err)
	}
	helper := exec.Command(os.Args[0], "-test.run=^TestCacheHolderHelper$", "-test.count=1")
	helper.Env = append(os.Environ(), holderCell+"="+cell)
	if closeFD {
		helper.Env = append(helper.Env, holderClose+"=1")
	}
	var out strings.Builder
	helper.Stdout, helper.Stderr = &out, &out
	t.Cleanup(func() {
		if t.Failed() {
			t.Log("helper output:\n" + out.String())
		}
	})
	if err = helper.Start(); err != nil {
		t.Fatal(err)
	}
	pids := filepath.Join(cell, "pids")
	child, grandchild := readPid(t, pids+".c"), readPid(t, pids+".g")
	t.Cleanup(func() {
		_ = syscall.Kill(child, syscall.SIGKILL)
		_ = syscall.Kill(grandchild, syscall.SIGKILL)
	})
	// The supervisor dies without finishing the lease (a crash): its record
	// stays, and only the tree's inherited holder lock can say it is live.
	_ = helper.Process.Kill()
	_ = helper.Wait()
	pinned(t, p, "supervisor gone, child and grandchild alive")
	killAndWait(t, child)
	pinned(t, p, "child gone, grandchild alive")
	killAndWait(t, grandchild)

	// The whole tree has exited: the record is stale and is swept.
	if r, err := cellcache.Check(p, false); err != nil || len(r.SkippedActive) != 0 {
		t.Fatalf("exited tree's record not swept: %+v %v", r, err)
	}
	if records(t, p) != 0 {
		t.Fatal("stale record left in place")
	}
	if r, err := cellcache.Wipe(p, false); err != nil || r.Outcome == "storage-deferred" {
		t.Fatalf("wipe refused after the tree exited: %+v %v", r, err)
	}
	if _, err = os.Stat(modFile(p)); !os.IsNotExist(err) {
		t.Fatal("wipe kept mod/ after the tree exited", err)
	}
	if ok, err := cellcache.Reap(p); !ok || err != nil {
		t.Fatal("reap refused after the tree exited", ok, err)
	}
}
