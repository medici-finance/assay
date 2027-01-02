package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// A source tree is read as git reads it, and no process is started for it: the second half runs
// with no git to start.
func TestPendingTreeReadsWithoutGit(t *testing.T) {
	root := t.TempDir()
	gitT(t, root, "init", "-q")
	for _, p := range []string{"docs/a.md", "docs/sub/b.md", "tools/x.go"} {
		writeFileAt(t, root, p, p+"\n")
	}
	if err := os.Symlink("a.md", filepath.Join(root, "docs", "link")); err != nil {
		t.Fatal(err)
	}
	gitT(t, root, "add", ".")
	gitT(t, root, "update-index", "--add", "--cacheinfo", "160000,"+strings.Repeat("1", 40)+",docs/module")
	gitT(t, root, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "one")
	raw, err := pendingGit(root, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	sha := strings.TrimSpace(string(raw))
	paths := []string{"docs", "docs/", "docs/a.md", "docs/sub", "docs/sub/b.md", "docs/link", "docs/module", "docs/module/", "tools/x.go", "absent", "docs/absent"}
	kinds, lists := map[string]string{}, map[string]string{}
	for _, p := range paths {
		out, err := pendingGit(root, "ls-tree", sha, "--", strings.TrimSuffix(p, "/"))
		if err != nil {
			t.Fatal(err)
		}
		if f := strings.Fields(string(out)); len(f) > 2 {
			kinds[p] = f[1]
		}
		if out, err = pendingGit(root, "ls-tree", "-r", "--name-only", "-z", sha, "--", strings.TrimSuffix(p, "/")+"/"); err != nil {
			t.Fatal(err)
		}
		lists[p] = string(out)
	}

	t.Setenv("PATH", t.TempDir())
	if _, err := pendingGit(root, "version"); err == nil {
		t.Fatal("git can still be started")
	}
	tree := pendingTree{root: root, sha: sha}
	for _, p := range paths {
		if !strings.HasSuffix(p, "/") { // such a path is git's to read
			if got, err := tree.PathKind(p); err != nil || got != kinds[p] {
				t.Errorf("%s: kind %q (%v), want %q", p, got, err, kinds[p])
			}
		}
		got, err := tree.ListFiles(p)
		if want := strings.FieldsFunc(lists[p], func(r rune) bool { return r == 0 }); err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: files %q (%v), want %q", p, got, err, want)
		}
	}
	if lists["docs/module"] == "" {
		t.Error("git does not list the submodule")
	}
	if got, err := tree.PathKind("docs\x00"); err == nil {
		t.Errorf("a path that git cannot be asked about has the kind %q", got)
	}
	if got, err := tree.ListFiles("docs\x00"); err == nil {
		t.Errorf("a path that git cannot be asked about has the files %q", got)
	}
	if got, err := tree.ReadFile("docs/sub/b.md"); err != nil || string(got) != "docs/sub/b.md\n" {
		t.Errorf("content %q, %v", got, err)
	}
	if got, err := deskkit.CheckoutHead(root); err != nil || got != sha {
		t.Errorf("HEAD %q, %v", got, err)
	}
	for _, p := range []string{"docs", "docs/link", "absent"} { // no regular file: git decides, and is not there
		if got, err := tree.ReadFile(p); err == nil {
			t.Errorf("%s was read: %q", p, got)
		}
	}
}
