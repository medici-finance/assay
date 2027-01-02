package deskkit

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/cachetest"
)

// freshMemo starts t with no kept answers. The tests here write, damage and remove the kept file,
// so it ends the test where that file is not in the test's own cache directory.
func freshMemo(t *testing.T) {
	t.Helper()
	if cache, path := cachetest.Fresh(t), briefMemoPath(); !cachetest.Within(cache, path) {
		t.Fatalf("answers are kept in %q, outside %s", path, cache)
	}
}

func memoTree(t *testing.T, briefs int) (root string, brief func(int) string) {
	t.Helper()
	freshMemo(t)
	root = t.TempDir()
	dir := filepath.Join(root, "docs", "streams", "svc")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	brief = func(i int) string { return filepath.Join(dir, fmt.Sprintf("brief-%03d-a.md", i)) }
	for i := range briefs {
		raw := fmt.Sprintf("---\nbrief: %d\nwhy: |-\n  some text\nfiles:\n  - path: a/b\n    note: \"x\"\n  - path: c/d\n---\n# body\n", i)
		if err := os.WriteFile(brief(i), []byte(raw), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root, brief
}

func preflight(root string, out io.Writer) int {
	return RefuseIfTreeV2BelowV1([]string{root}, "dev", "deskpr", out)
}

// TestBriefPreflightParsesOnlyWhatChanged measures the work, not the clock: the YAML parse of
// every brief is nearly all of the preflight's allocations.
func TestBriefPreflightParsesOnlyWhatChanged(t *testing.T) {
	root, brief := memoTree(t, 200)
	full := testing.AllocsPerRun(1, func() {
		_ = os.RemoveAll(filepath.Dir(briefMemoPath()))
		if code := preflight(root, io.Discard); code != 0 {
			t.Fatalf("preflight = %d", code)
		}
	})
	again := testing.AllocsPerRun(3, func() {
		if code := preflight(root, io.Discard); code != 0 {
			t.Fatalf("preflight = %d", code)
		}
	})
	if again > full/5 {
		t.Errorf("a second preflight of an unchanged tree made %.0f allocations, the first %.0f: it parsed the briefs again", again, full)
	}
	// One brief changed into one this reader cannot serve: refused, with the full read's words.
	if err := os.WriteFile(brief(150), []byte("---\nreader-requirements: {schema: reader-requirements-v1, required: [{operation: dispatch, schemas: [], semantics: [future-v1]}]}\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var kept, fresh bytes.Buffer
	code := preflight(root, &kept)
	freshMemo(t)
	if want := preflight(root, &fresh); code != ExitRefused || code != want || kept.String() != fresh.String() {
		t.Errorf("with kept answers: %d %q; without: %d %q", code, &kept, want, &fresh)
	}
}

// TestBriefMemoUnusableFileCostsOnlyTheParse: a kept file that is damaged, writable by others,
// a link or a directory is not read, and the verdict is the full read's.
func TestBriefMemoUnusableFileCostsOnlyTheParse(t *testing.T) {
	root, _ := memoTree(t, 5)
	if code := preflight(root, io.Discard); code != 0 {
		t.Fatal(code)
	}
	path := briefMemoPath()
	good, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("the first preflight kept nothing: %v", err)
	}
	if err := secureTestRosterPaths(path); err != nil {
		t.Fatal(err)
	}
	if n := len(loadBriefMemo().known); n != 5 {
		t.Fatalf("kept %d answers, want 5", n)
	}
	flipped := bytes.Clone(good)
	flipped[len(briefMemoMagic)+4] ^= 1
	for name, plant := range map[string]func() error{
		"flipped bit":       func() error { return os.WriteFile(path, flipped, 0o600) },
		"cut short":         func() error { return os.WriteFile(path, good[:len(good)-32], 0o600) },
		"empty":             func() error { return os.WriteFile(path, nil, 0o600) },
		"another format":    func() error { return os.WriteFile(path, append([]byte("v9\n"), good...), 0o600) },
		"others may write":  func() error { return letOthersWrite(path) },
		"a symlink":         func() error { _ = os.Remove(path); return os.Symlink(filepath.Join(root, "elsewhere"), path) },
		"a directory there": func() error { _ = os.Remove(path); return os.MkdirAll(filepath.Join(path, "x"), 0o700) },
	} {
		_ = os.RemoveAll(path)
		if err := errors.Join(os.WriteFile(path, good, 0o600), secureTestRosterPaths(path)); err != nil {
			t.Fatal(err)
		}
		if n := len(loadBriefMemo().known); n != 5 {
			t.Fatalf("%s: %d answers before it, want 5", name, n)
		}
		if err := plant(); err != nil {
			t.Fatal(err)
		}
		if n := len(loadBriefMemo().known); n != 0 {
			t.Errorf("%s: %d answers were read from it", name, n)
		}
		if code := preflight(root, io.Discard); code != 0 {
			t.Errorf("%s: preflight = %d", name, code)
		}
	}
	// No cache directory at all.
	cachetest.None(t)
	if path := briefMemoPath(); path != "" {
		t.Fatalf("answers would still be kept in %s", path)
	}
	if code := preflight(root, io.Discard); code != 0 {
		t.Errorf("without a cache directory: preflight = %d", code)
	}
}

func TestBriefMemoRemovesOnlyLongUnusedBuilds(t *testing.T) {
	root, _ := memoTree(t, 1)
	dir := filepath.Dir(briefMemoPath())
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-2 * keptStale)
	names := map[string]bool{ // name: survives
		"00000000000000000000000000000000": false, ".tmp-1": false, "notes": true,
		"11111111111111111111111111111111": true,
	}
	for name := range names {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if name[0] != '1' {
			if err := os.Chtimes(p, old, old); err != nil {
				t.Fatal(err)
			}
		}
	}
	if code := preflight(root, io.Discard); code != 0 {
		t.Fatal(code)
	}
	for name, survives := range names {
		if _, err := os.Stat(filepath.Join(dir, name)); (err == nil) != survives {
			t.Errorf("%s: survives = %v, want %v", name, err == nil, survives)
		}
	}
}
