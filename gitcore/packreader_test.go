package gitcore

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/medici-finance/assay/gitcore/gittest"
)

// packedWorktrees is a repository whose objects are in one pack, with n linked worktrees.
func packedWorktrees(t *testing.T, n int) (f *gittest.Fixture, trees []string) {
	t.Helper()
	f = walkFixture(t)
	mustGitOutput(t, f, "repack", "-q", "-a", "-d")
	mustGitOutput(t, f, "prune-packed")
	for i := range n {
		dir := filepath.Join(t.TempDir(), "w"+string(rune('a'+i)))
		mustGitOutput(t, f, "worktree", "add", "-q", "--detach", dir)
		trees = append(trees, dir)
	}
	return f, trees
}

// Once a pass has read HEAD's folders and holds the pack, the next worktrees need neither the pack's
// index nor its name: both can be gone.
func TestPackReaderIsSharedByWorktrees(t *testing.T) {
	f, trees := packedWorktrees(t, 3)
	packs := NewPackReader(NewObjectCache())
	memo := &ConfigMemo{}
	open := func(dir string) *Repo {
		r, err := OpenInPass(dir, memo, packs)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if look, err := open(trees[0]).LookTracked(); err != nil || look.Changed != "" {
		t.Fatal(look, err)
	}
	packDir := filepath.Join(f.Dir, ".git", "objects", "pack")
	away := packDir + ".away"
	if err := os.Rename(packDir, away); err != nil {
		t.Skip("the disk does not let go of an open file:", err)
	}
	putFile(t, trees[1], "a/one", "edited\n")
	if look, err := open(trees[1]).LookTracked(); err != nil || look.Changed != " M a/one" {
		t.Error(look, err)
	}
	if _, err := openRepo(t, trees[2]).DirtyTrackedPorcelain(); err == nil {
		t.Error("control: a Repo of its own reads a pack that is not there")
	}
	if err := os.Rename(away, packDir); err != nil {
		t.Fatal(err)
	}
	if err := packs.Close(); err != nil {
		t.Fatal(err)
	}
	if look, err := open(trees[2]).LookTracked(); err != nil || look.Changed != "" {
		t.Error("after Close:", look, err)
	}
}

// What was written after the reader looked at the store is still found. For another repository the
// reader has no answer: neither its objects, nor that a folder is whole.
func TestPackReaderAddsOnly(t *testing.T) {
	f, trees := packedWorktrees(t, 1)
	packs := NewPackReader(NewObjectCache())
	defer func() { _ = packs.Close() }()
	r, err := OpenInPass(trees[0], &ConfigMemo{}, packs)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.LookTracked(); err != nil {
		t.Fatal(err)
	}
	later := f.CommitFile(t, "later", "x\n", "later")
	mustGitOutput(t, f, "repack", "-q", "-a", "-d")
	if got, err := r.FileAt(later, "later"); err != nil || got != "x\n" {
		t.Error(got, err)
	}
	other := walkFixture(t)
	id := other.CommitFile(t, "other", "y\n", "other")
	o, err := OpenInPass(other.Dir, &ConfigMemo{}, packs)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := o.FileAt(id, "other"); err != nil || got != "y\n" {
		t.Error(got, err)
	}
	if look, err := o.LookTracked(); err != nil || look.Changed != "" {
		t.Error(look, err)
	}
	if got, err := o.FileAt(later, "later"); err == nil {
		t.Errorf("read %q from a store that has it not", got)
	}
	spoilTree(t, other, "a/b", "missing") // the first repository has the same folder
	if look, err := o.LookTracked(); !errors.Is(err, ErrObjectStoreIncomplete) {
		t.Error(look, err)
	}
}
