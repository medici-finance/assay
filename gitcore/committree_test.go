package gitcore

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/object"

	"github.com/medici-finance/assay/gitcore/gittest"
)

// The commit is the one the git program makes from the same input, bit for bit.
func TestCommitTreeMatchesGit(t *testing.T) {
	f := gittest.NewFixture(t)
	git := func(args ...string) string {
		t.Helper()
		out, err := f.Git(args...)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(out)
	}
	write := func(p, s string, mode os.FileMode) {
		t.Helper()
		p = filepath.Join(f.Dir, p)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), mode); err != nil {
			t.Fatal(err)
		}
	}
	for p, s := range map[string]string{"a/b/c.txt": "one\n", "a/b.txt": "two\n", "a-b": "three\n", "gone/only.txt": "x\n", "keep/sub/f": "kept\n"} {
		write(p, s, 0o644)
	}
	write("a/run.sh", "#!/bin/sh\n", 0o755)
	git("add", ".")
	git("commit", "-q", "-m", "base")
	base := git("rev-parse", "HEAD")
	sub := git("rev-parse", "HEAD:keep")

	r, err := Open(f.Dir)
	if err != nil {
		t.Fatal(err)
	}
	when := time.Date(2026, 1, 2, 3, 4, 5, 0, time.FixedZone("x", 3600))
	c := TreeCommit{Parent: base, Message: "Pin it\n\nWhy.\n", Name: "A Bot", Email: "bot@example.invalid", When: when, Changes: []TreeChange{
		{Path: "a/b/c.txt", Content: []byte("changed\n")}, {Path: "a/run.sh", Content: []byte("#!/bin/sh\nexit\n")},
		{Path: "new/dir/file", Content: []byte{}}, {Path: "gone/only.txt", Delete: true}, {Path: "copy", Object: sub},
	}}
	got, err := r.CommitTree(c)
	if err != nil {
		t.Fatal(err)
	}

	write("a/b/c.txt", "changed\n", 0o644)
	write("a/run.sh", "#!/bin/sh\nexit\n", 0o755)
	write("new/dir/file", "", 0o644)
	write("copy/sub/f", "kept\n", 0o644)
	if err := os.Remove(filepath.Join(f.Dir, "gone/only.txt")); err != nil {
		t.Fatal(err)
	}
	git("add", "-A")
	want := git("write-tree")
	if tree := git("rev-parse", got+"^{tree}"); tree != want {
		t.Fatalf("tree %s, git writes %s", tree, want)
	}
	raw := git("cat-file", "commit", got)
	if wantRaw := "tree " + want + "\nparent " + base + "\nauthor A Bot <bot@example.invalid> 1767319445 +0000\ncommitter A Bot <bot@example.invalid> 1767319445 +0000\n\nPin it\n\nWhy."; raw != wantRaw {
		t.Fatalf("commit:\n%s\nwant:\n%s", raw, wantRaw)
	}
	git("fsck", "--strict", got)
	if head := git("rev-parse", "HEAD"); head != base {
		t.Fatalf("a ref moved to %s", head)
	}
	for p, want := range map[string]string{"a/run.sh": "100755 " + git("rev-parse", got+":a/run.sh"), "copy": "040000 " + sub, "gone/only.txt": "", "gone": "", "a/b/c.txt/d": ""} {
		if id, err := r.EntryID(got, p); err != nil || id != want {
			t.Errorf("%s is %q, %v; want %q", p, id, err, want)
		}
	}
	if again, err := r.CommitTree(c); err != nil || again != got {
		t.Fatalf("the same input gave %s, %v; want %s", again, err, got)
	}
}

func TestCommitTreeRefuses(t *testing.T) {
	f := gittest.NewFixture(t)
	if err := os.Mkdir(filepath.Join(f.Dir, "a"), 0o755); err != nil {
		t.Fatal(err)
	}
	base := f.CommitFile(t, "a/b", "x\n", "base")
	r, err := Open(f.Dir)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := f.Git("rev-parse", "HEAD^{tree}")
	if err != nil {
		t.Fatal(err)
	}
	ok := TreeChange{Path: "n", Content: []byte("n")}
	for name, ch := range map[string][]TreeChange{
		"no change":        {{Path: "a/b", Content: []byte("x\n")}},
		"outside":          {{Path: "../x", Content: []byte("x")}},
		"the root itself":  {{Path: ".", Object: strings.TrimSpace(tree)}},
		"absolute":         {{Path: "/x", Content: []byte("x")}},
		"git folder":       {{Path: "a/.GIT/config", Content: []byte("x")}},
		"twice":            {ok, ok},
		"below a change":   {ok, {Path: "n/m", Content: []byte("x")}},
		"below a file":     {{Path: "a/b/c", Content: []byte("x")}},
		"over a folder":    {{Path: "a", Content: []byte("x")}},
		"nothing to do":    {{Path: "a/b"}},
		"two things":       {{Path: "a/b", Content: []byte("x"), Delete: true}},
		"nothing there":    {{Path: "a/c", Delete: true}},
		"object over file": {{Path: "a/b", Object: base}},
		"object a commit":  {{Path: "c", Object: base}},
		"object missing":   {{Path: "c", Object: strings.Repeat("1", 40)}},
	} {
		c := TreeCommit{Parent: base, Message: "m", Name: "n", Email: "e", When: time.Unix(1, 0), Changes: ch}
		if h, err := r.CommitTree(c); err == nil {
			t.Errorf("%s: made %s", name, h)
		} else if errors.Is(err, ErrObjects) != (name == "object missing") {
			t.Errorf("%s: %v", name, err)
		}
	}
	missing := TreeCommit{Parent: strings.Repeat("1", 40), Message: "m", Name: "n", Email: "e", When: time.Unix(1, 0), Changes: []TreeChange{ok}}
	if _, err := r.CommitTree(missing); !errors.Is(err, ErrObjects) {
		t.Errorf("a parent that is not there: %v", err)
	}
	if h, err := r.CommitTree(TreeCommit{Parent: "HEAD", Message: "m", Name: "n", Email: "e", When: time.Unix(1, 0), Changes: []TreeChange{ok}}); err == nil {
		t.Errorf("a name instead of an id made %s", h)
	}
}

// A name that some file system reads as another one is refused, and one that only looks alike is not.
func TestCommitTreeNames(t *testing.T) {
	f := gittest.NewFixture(t)
	base := f.CommitFile(t, "a", "x\n", "base")
	r, err := Open(f.Dir)
	if err != nil {
		t.Fatal(err)
	}
	commit := func(p string) error {
		_, err := r.CommitTree(TreeCommit{Parent: base, Message: "m", Name: "n", Email: "e", When: time.Unix(1, 0), Changes: []TreeChange{{Path: p, Content: []byte("x")}}})
		return err
	}
	for _, name := range []string{
		".git", ".GIT", "git~1", "GIT~1", "git~2", "git~1 ", ".git ", ".git.", ".git. .", ".git:x", ".git::$INDEX_ALLOCATION", ".git ::$INDEX_ALLOCATION",
		".gitmodules", ".GitModules", ".gitmodules ", ".gitmodules.", ".gitmodules::$DATA", "gitmod~1", "GITMOD~4", "gi7eba~1", "GI7EBA~9", "gi7eb~10", "g~100000", "~1000000",
		".g\u200cit", "\u200e.git", ".git\ufeff", ".gitmod\u200dules", "a\u206ab",
		"...", ". ", ".. ", ".:x", " ",
		"a\nb", "a\rb", "a\tb", "a\x1bb", "a\x7fb", "a\u0085b", ".git\ufffe", ".git\uffff", `x\.git`, `a\b`, "a\x00b", "a\xffb", "a\xe2\x80",
	} {
		for _, p := range []string{name, name + "/config", "sub/" + name} {
			if err := commit(p); err == nil || !strings.Contains(err.Error(), "not a plain relative path") {
				t.Errorf("%q: %v", p, err)
			}
		}
	}
	// The same rule for what lies in a folder that is copied by its id.
	blob, err := f.Git("rev-parse", "HEAD:a")
	if err != nil {
		t.Fatal(err)
	}
	copied := func(mode filemode.FileMode, name, id string) error {
		inner, err := r.store(&object.Tree{Entries: []object.TreeEntry{{Name: name, Mode: mode, Hash: plumbing.NewHash(id)}}})
		if err != nil {
			t.Fatal(err)
		}
		outer, err := r.store(&object.Tree{Entries: []object.TreeEntry{{Name: "sub", Mode: filemode.Dir, Hash: inner}}})
		if err != nil {
			t.Fatal(err)
		}
		_, err = r.CommitTree(TreeCommit{Parent: base, Message: "m", Name: "n", Email: "e", When: time.Unix(1, 0), Changes: []TreeChange{{Path: "copy", Object: outer.String()}}})
		return err
	}
	blob = strings.TrimSpace(blob)
	for _, mode := range []filemode.FileMode{filemode.Regular, filemode.Executable} {
		if err := copied(mode, "ok.txt", blob); err != nil {
			t.Errorf("a copied folder with a file of mode %s: %v", mode, err)
		}
	}
	for _, name := range []string{".git", "git~1", ".gitmodules", ".git\ufffe", `x\.git`} {
		if err := copied(filemode.Regular, name, blob); err == nil || errors.Is(err, ErrObjects) || !strings.Contains(err.Error(), "has the name") {
			t.Errorf("a copied folder with %q: %v", name, err)
		}
	}
	for _, mode := range []filemode.FileMode{filemode.Symlink, filemode.Submodule} {
		if err := copied(mode, "link", blob); err == nil || !strings.Contains(err.Error(), "no regular file") {
			t.Errorf("a copied folder with mode %s: %v", mode, err)
		}
	}
	if err := copied(filemode.Dir, "gone", strings.Repeat("1", 40)); !errors.Is(err, ErrObjects) {
		t.Errorf("a copied folder that can't be read whole: %v", err)
	}
	for _, p := range []string{".gitignore", ".gitattributes", ".github/workflows/x.yml", "git", "git~", "git~1.txt", "x.git", ".git-blame-ignore-revs", "gitmodules", "a b.txt", ".x", "ä/ß"} {
		if err := commit(p); err != nil {
			t.Errorf("%q: %v", p, err)
		}
	}
}
