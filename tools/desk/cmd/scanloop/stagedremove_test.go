package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/gitcore/gittest"
)

// Git removes a worktree in which something is staged that it does not see: the index still notes
// HEAD's trees, as GitPython leaves it. The lane keeps such a tree, and lets git judge any other.
// regression: stale-tree-note
func TestScanWorktreeWithStagedFileIsKept(t *testing.T) {
	root := filepath.Join(t.TempDir(), "root")
	held := filepath.Join(t.TempDir(), "held")
	if err := os.MkdirAll(filepath.Join(root, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(dir, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "docs", "guide"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	scanGit(t, root, "init", "-b", "main")
	write(root, "guide\n")
	scanGit(t, root, "add", "docs")
	scanGit(t, root, "commit", "-m", "docs")
	scanGit(t, root, "worktree", "add", "--detach", held)
	var ran []string
	remove := func(dry bool) error {
		ran = nil
		capture := func(dir, _ string, args ...string) (string, error) { return scanGit(t, dir, args...), nil }
		return removeScanWorktree(capture, func(dir, name string, args ...string) error {
			ran = append(ran, name+" "+strings.Join(args, " "))
			scanGit(t, dir, args...)
			return nil
		}, LaneRequest{Root: root, Worktree: held, DryRun: dry})
	}
	write(held, "my unsaved work\n")
	scanGit(t, held, "add", "docs")
	gittest.PlantStaleTreeNotes(t, held)
	if got := strings.TrimSpace(scanGit(t, held, "status", "--porcelain")); got != "" {
		t.Fatalf("control: git status sees it: %q", got)
	}
	if err := remove(false); err == nil || !strings.Contains(err.Error(), "docs/guide") || ran != nil {
		t.Fatalf("%v, ran %q", err, ran)
	}
	write(held, "guide\n")
	scanGit(t, held, "add", "docs") // `git reset --hard` believes the note too, and leaves the entry
	// Entries that could not be read are no reason to believe git, which reads a damaged index without
	// a word.
	file := strings.TrimSpace(scanGit(t, held, "rev-parse", "--path-format=absolute", "--git-path", "index"))
	good, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	bad := append([]byte(nil), good...)
	bad[len(bad)-1] ^= 1
	if err := os.WriteFile(file, bad, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := remove(false); err == nil || !strings.Contains(err.Error(), "damaged") || ran != nil {
		t.Fatalf("%v, ran %q", err, ran)
	}
	if err := os.WriteFile(file, good, 0o644); err != nil {
		t.Fatal(err)
	}
	// No form of a clean index keeps the tree.
	for _, form := range [][]string{{"-c", "index.skipHash=true", "update-index", "--force-write-index"}, {"update-index", "--split-index"}} {
		scanGit(t, held, form...)
		if err := remove(false); err != nil || len(ran) != 1 {
			t.Fatalf("%q: %v, ran %q", form, err, ran)
		}
		if _, err := os.Stat(held); !os.IsNotExist(err) {
			t.Fatal("the clean tree is still there", err)
		}
		scanGit(t, root, "worktree", "add", "--detach", held)
	}
	if err := remove(false); err != nil || len(ran) != 1 {
		t.Fatalf("%v, ran %q", err, ran)
	}
	if _, err := os.Stat(held); !os.IsNotExist(err) {
		t.Fatal("the clean tree is still there", err)
	}
}
