package gitcore

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/format/packfile"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/revlist"
	"github.com/go-git/go-git/v5/storage/memory"
	"github.com/medici-finance/assay/gitcore/gittest"
)

// spoilTree makes the stored tree of folder at HEAD unreadable.
func spoilTree(t *testing.T, f *gittest.Fixture, folder, how string) {
	t.Helper()
	id := mustGitOutput(t, f, "rev-parse", "HEAD:"+folder)
	p := filepath.Join(f.Dir, ".git", "objects", id[:2], id[2:])
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	var raw bytes.Buffer
	switch how {
	case "missing":
		return
	case "malformed": // stored well, but no tree
		z := zlib.NewWriter(&raw)
		_, _ = z.Write([]byte("tree 7\x00garbage"))
		_ = z.Close()
	}
	if err := os.WriteFile(p, raw.Bytes(), 0o444); err != nil {
		t.Fatal(err)
	}
}

// Whatever walks a tree says when it cannot load a folder of it. go-git takes that for the end of the tree.
func TestUnreadableFolder(t *testing.T) {
	walks := map[string]func(r *Repo, dir, old, tip string) error{
		"Files":          func(r *Repo, _, _, tip string) error { _, err := r.Files(tip); return err },
		"TreeEntries":    func(r *Repo, _, _, tip string) error { _, err := r.TreeEntries(tip, true, false); return err },
		"DiffNames":      func(r *Repo, _, old, tip string) error { _, err := r.DiffNames(old, tip); return err },
		"DiffNames back": func(r *Repo, _, old, tip string) error { _, err := r.DiffNames(tip, old); return err },
		"DiffNameStatus": func(r *Repo, _, old, tip string) error { _, err := r.DiffNameStatus(old, tip); return err },
		"ChangedFiles":   func(r *Repo, _, old, tip string) error { _, err := r.ChangedFiles(old, tip, 0); return err },
		"Diff":           func(r *Repo, _, old, tip string) error { _, err := r.Diff(old, tip, 3); return err },
		"DiffSymmetric":  func(r *Repo, _, old, tip string) error { _, err := r.DiffSymmetric(old, tip, 3); return err },
		"DiffSymmetricBounded": func(r *Repo, _, old, tip string) error {
			_, _, err := r.DiffSymmetricBounded(old, tip, 3, 1<<20)
			return err
		},
		"HasStagedChanges":      func(r *Repo, _, _, _ string) error { _, err := r.HasStagedChanges(); return err },
		"DirtyPorcelain":        func(r *Repo, _, _, _ string) error { _, err := r.DirtyPorcelain(); return err },
		"QuickDirtyPorcelain":   func(r *Repo, _, _, _ string) error { _, err := r.QuickDirtyPorcelain(); return err },
		"DirtyTrackedPorcelain": func(r *Repo, _, _, _ string) error { _, err := r.DirtyTrackedPorcelain(); return err },
		"MaterialiseTree":       func(r *Repo, dir, _, tip string) error { _, err := r.MaterialiseTree(tip, dir); return err },
		"materialise": func(r *Repo, dir, _, tip string) error {
			tree, err := r.treeAt(tip)
			if err != nil {
				return err
			}
			_, err = materialise(r.repo.Storer, tree, dir)
			return err
		},
		"CheckoutPinnedCommit": func(r *Repo, dir, _, tip string) error {
			return CheckoutPinnedCommit(r.dir, filepath.Join(dir, "x"), tip, "refs/heads/main")
		},
		"WriteHistoryPack":  func(r *Repo, _, _, tip string) error { return WriteHistoryPack(r.dir, tip, io.Discard) },
		"WriteHistoryIndex": func(r *Repo, _, _, tip string) error { return WriteHistoryIndex(r.dir, tip) },
	}
	for name, walk := range walks {
		for _, how := range []string{"", "missing", "empty", "malformed"} {
			for _, folder := range []string{"a", "m", "m/deep"} { // z is after each of them
				if how == "" && folder != "a" {
					continue
				}
				t.Run(fmt.Sprintf("%s/%s %s", name, how, folder), func(t *testing.T) {
					f := gittest.NewFixture(t)
					old := mustGitOutput(t, f, "rev-parse", "HEAD")
					for _, p := range []string{"a/1", "m/deep/1", "z/1"} {
						if err := os.MkdirAll(filepath.Join(f.Dir, filepath.Dir(p)), 0o755); err != nil {
							t.Fatal(err)
						}
						f.CommitFile(t, p, p+"\n", p)
					}
					tip := mustGitOutput(t, f, "rev-parse", "HEAD")
					if how != "" {
						spoilTree(t, f, folder, how)
					}
					r, err := Open(f.Dir)
					if err != nil {
						t.Fatal(err)
					}
					err = walk(r, t.TempDir(), old, tip)
					if how == "" {
						if err != nil {
							t.Fatal(err)
						}
						return
					}
					if err == nil {
						t.Error("no error")
					}
				})
			}
		}
	}
}

// What a walk could read comes only to who asks for it. The rest of a tree is read past a folder that is not.
func TestPartRead(t *testing.T) {
	f := gittest.NewFixture(t)
	for _, d := range []string{"a", "m", "z"} {
		if err := os.Mkdir(filepath.Join(f.Dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
		f.CommitFile(t, d+"/1", d+"\n", d)
	}
	old := mustGitOutput(t, f, "rev-parse", "HEAD")
	for _, p := range []string{"a/1", "m/1", "z/1", "z/new"} {
		f.CommitFile(t, p, "changed "+p+"\n", p)
	}
	r, err := Open(f.Dir)
	if err != nil {
		t.Fatal(err)
	}
	check := func(name string, got any, err error, part any, want ...string) {
		t.Helper()
		if !reflect.ValueOf(got).IsZero() || err == nil || strings.Contains(err.Error(), "changed z") {
			t.Errorf("%s: result %v, error %v", name, got, err)
		}
		for _, w := range want {
			if !strings.Contains(fmt.Sprint(part), w) {
				t.Errorf("%s: no %q in %v", name, w, part)
			}
		}
	}
	all := func() {
		diff, err := r.Diff(old, "HEAD", 0)
		check("Diff", diff, err, PartRead(diff, err), "+changed a/1", "+changed z/1", "+changed z/new")
		diff, err = r.DiffSymmetric(old, "HEAD", 0)
		check("DiffSymmetric", diff, err, PartRead(diff, err), "+changed a/1", "+changed z/1")
		changed, err := r.ChangedFiles(old, "HEAD", 0)
		check("ChangedFiles", changed, err, PartRead(changed, err), "{M a/1}", "+changed z/1", "{A z/new}", "m/1")
	}
	id := mustGitOutput(t, f, "rev-parse", "HEAD:m/1")
	blob := filepath.Join(f.Dir, ".git", "objects", id[:2], id[2:])
	if err := os.Rename(blob, blob+"x"); err != nil { // a changed file that is not there
		t.Fatal(err)
	}
	all()
	if err := os.Rename(blob+"x", blob); err != nil {
		t.Fatal(err)
	}
	spoilTree(t, f, "m", "missing")
	all()
	names, err := r.DiffNames(old, "HEAD")
	check("DiffNames", names, err, PartRead(names, err), "a/1", "z/1", "z/new")
	status, err := r.DiffNameStatus(old, "HEAD")
	check("DiffNameStatus", status, err, PartRead(status, err), "{M a/1}", "{M z/1}", "{A z/new}")
	files, err := r.Files("HEAD")
	check("Files", files, err, PartRead(files, err), "a/1", "z/1", "z/new")
	// to know a rename takes the text of both files, and one of them is not there
	gone := mustGitOutput(t, f, "rev-parse", "HEAD:z/1")
	mustGitOutput(t, f, "rm", "-q", "z/1")
	f.CommitFile(t, "z/moved", "changed z/1 a bit\n", "moved")
	if err := os.Remove(filepath.Join(f.Dir, ".git", "objects", gone[:2], gone[2:])); err != nil {
		t.Fatal(err)
	}
	names, err = r.DiffNames("HEAD~1", "HEAD")
	check("DiffNames with a rename", names, err, PartRead(names, err), "z/1", "z/moved")
	if got := PartRead("x", nil) + PartRead("", io.EOF); got != "x" {
		t.Errorf("%q", got)
	}
}

// An unchanged folder is no part of a diff, but go-git loads it, and stops there when it cannot.
func TestDiffBesideAnUnreadableFolder(t *testing.T) {
	f := gittest.NewFixture(t)
	if err := errors.Join(os.Mkdir(filepath.Join(f.Dir, "a"), 0o755), os.Mkdir(filepath.Join(f.Dir, "z"), 0o755)); err != nil {
		t.Fatal(err)
	}
	f.CommitFile(t, "a/1", "1\n", "a")
	old := mustGitOutput(t, f, "rev-parse", "HEAD")
	f.CommitFile(t, "z/1", "1\n", "z")
	spoilTree(t, f, "a", "missing")
	r, err := Open(f.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if names, err := r.DiffNames(old, "HEAD"); !errors.Is(err, ErrObjectStoreIncomplete) {
		t.Errorf("%v, %v", names, err)
	}
}

// A pack that lacks only one folder is no complete history.
func TestHistoryMissingFolder(t *testing.T) {
	f := gittest.NewFixture(t)
	if err := os.Mkdir(filepath.Join(f.Dir, "a"), 0o755); err != nil {
		t.Fatal(err)
	}
	head := f.CommitFile(t, "a/1", "1\n", "a")
	folder := plumbing.NewHash(mustGitOutput(t, f, "rev-parse", "HEAD:a"))
	r, err := Open(f.Dir)
	if err != nil {
		t.Fatal(err)
	}
	objects, err := revlist.Objects(r.repo.Storer, []plumbing.Hash{plumbing.NewHash(head)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, without := range []plumbing.Hash{plumbing.ZeroHash, folder} {
		var kept []plumbing.Hash
		for _, h := range objects {
			if h != without {
				kept = append(kept, h)
			}
		}
		var pack bytes.Buffer
		if _, err := packfile.NewEncoder(&pack, r.repo.Storer, false).Encode(kept, 0); err != nil {
			t.Fatal(err)
		}
		if err := ReadHistoryPack(filepath.Join(t.TempDir(), "x"), head, &pack); (err != nil) != (without == folder) {
			t.Errorf("without %s: %v", without, err)
		}
	}
}

// Only a folder counts: a file that is not there is reported by whoever reads it.
func TestTreeLoadsRemembersFolders(t *testing.T) {
	l := &treeLoads{EncodedObjectStorer: memory.NewStorage()}
	_, _ = object.GetBlob(l, plumbing.NewHash("01"))
	if err := l.problem(); err != nil {
		t.Error(err)
	}
	_, _ = object.GetTree(l, plumbing.NewHash("02"))
	if err := l.problem(); !errors.Is(err, ErrObjectStoreIncomplete) {
		t.Error(err)
	}
}
