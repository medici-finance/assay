package gitcore

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/format/packfile"
	"github.com/go-git/go-git/v5/plumbing/revlist"
	"github.com/medici-finance/assay/gitcore/gittest"
)

func TestHistoryPackNoNative(t *testing.T) {
	f := gittest.NewFixture(t)
	base, err := f.Git("rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	head := f.CommitFile(t, "delivered.txt", "delivered\n", "delivery")
	if _, err := f.Git("config", "credential.helper", "host-config-canary"); err != nil {
		t.Fatal(err)
	}
	// No native binary or helper is available during either library operation.
	t.Setenv("PATH", t.TempDir())
	var pack bytes.Buffer
	if err := WriteHistoryPack(f.Dir, head, &pack); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "imported")
	if err := ReadHistoryPack(dest, head, bytes.NewReader(pack.Bytes())); err != nil {
		t.Fatal(err)
	}
	r, err := Open(dest)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := r.Resolve("HEAD"); err != nil || got.String() != head {
		t.Fatalf("source binding: %v %v", got, err)
	}
	if got, err := r.FileAt(base, "seed.txt"); err != nil || got != "seed\n" {
		t.Fatalf("baseline history incomplete: %q %v", got, err)
	}
	config, err := os.ReadFile(filepath.Join(dest, ".git", "config"))
	if err != nil || bytes.Contains(config, []byte("host-config-canary")) {
		t.Fatalf("host configuration crossed the transport: %s %v", config, err)
	}
}

func TestHistoryPackRejects(t *testing.T) {
	f := gittest.NewFixture(t)
	head := f.CommitFile(t, "new.txt", "new\n", "head")
	r, err := Open(f.Dir)
	if err != nil {
		t.Fatal(err)
	}
	var partial bytes.Buffer
	// A valid Git pack containing the source commit, but not its trees, blobs
	// or parents, must not be mistaken for complete admitted history.
	if _, err := packfile.NewEncoder(&partial, r.repo.Storer, false).Encode([]plumbing.Hash{plumbing.NewHash(head)}, 10); err != nil {
		t.Fatal(err)
	}
	if err := ReadHistoryPack(filepath.Join(t.TempDir(), "partial"), head, bytes.NewReader(partial.Bytes())); err == nil {
		t.Fatal("accepted a source commit with missing reachable objects")
	}
	var pack bytes.Buffer
	if err := WriteHistoryPack(f.Dir, head, &pack); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"corrupt": []byte("not a pack"), "truncated": pack.Bytes()[:pack.Len()/2]} {
		if err := ReadHistoryPack(filepath.Join(t.TempDir(), name), head, bytes.NewReader(data)); err == nil {
			t.Fatalf("accepted %s history", name)
		}
	}
	if err := ReadHistoryPack(filepath.Join(t.TempDir(), "wrong"), strings.Repeat("b", 40), bytes.NewReader(pack.Bytes())); err == nil {
		t.Fatal("accepted history without the admitted source")
	}
	if err := os.WriteFile(filepath.Join(f.Dir, ".git", "shallow"), []byte(head+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteHistoryPack(f.Dir, head, &bytes.Buffer{}); err == nil {
		t.Fatal("exported shallow history")
	}
}

func TestHistoryMissingBlob(t *testing.T) {
	f := gittest.NewFixture(t)
	head := f.CommitFile(t, "delivered.txt", "delivery\n", "delivery")
	r, err := Open(f.Dir)
	if err != nil {
		t.Fatal(err)
	}
	commit, err := r.repo.CommitObject(plumbing.NewHash(head))
	if err != nil {
		t.Fatal(err)
	}
	tree, err := commit.Tree()
	if err != nil {
		t.Fatal(err)
	}
	file, err := tree.File("seed.txt")
	if err != nil {
		t.Fatal(err)
	}
	objects, err := revlist.Objects(r.repo.Storer, []plumbing.Hash{commit.Hash}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var kept []plumbing.Hash
	for _, hash := range objects {
		if hash != file.Hash {
			kept = append(kept, hash)
		}
	}
	if len(kept) != len(objects)-1 {
		t.Fatal("fixture did not omit exactly one reachable blob")
	}
	var pack bytes.Buffer
	if _, err := packfile.NewEncoder(&pack, r.repo.Storer, false).Encode(kept, 0); err != nil {
		t.Fatal(err)
	}
	if err := ReadHistoryPack(filepath.Join(t.TempDir(), "missing-blob"), head, bytes.NewReader(pack.Bytes())); err == nil {
		t.Fatal("accepted a pack missing only a reachable blob, with all commits and trees present")
	}
}

func TestHistorySourceGuards(t *testing.T) {
	f := gittest.NewFixture(t)
	base, err := f.Git("rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	head := f.CommitFile(t, "new.txt", "new\n", "head")
	if err := WriteHistoryPack(f.Dir, base, &bytes.Buffer{}); err == nil {
		t.Fatal("export accepted a source different from HEAD")
	}
	r, err := Open(f.Dir)
	if err != nil {
		t.Fatal(err)
	}
	commit, err := r.repo.CommitObject(plumbing.NewHash(head))
	if err != nil {
		t.Fatal(err)
	}
	tree, err := commit.Tree()
	if err != nil {
		t.Fatal(err)
	}
	file, err := tree.File("new.txt")
	if err != nil {
		t.Fatal(err)
	}
	var pack bytes.Buffer
	if _, err := packfile.NewEncoder(&pack, r.repo.Storer, false).Encode([]plumbing.Hash{file.Hash}, 0); err != nil {
		t.Fatal(err)
	}
	if err := ReadHistoryPack(filepath.Join(t.TempDir(), "blob-source"), file.Hash.String(), bytes.NewReader(pack.Bytes())); err == nil {
		t.Fatal("import accepted a blob as its source commit")
	}
}

// regression: #9263
// TestHistoryPackTags: tags under the named namespace travel with every
// object they reach and nothing else does; a ref outside it, or a pack that
// lacks a tag's objects, is refused before any ref is installed.
func TestHistoryPackTags(t *testing.T) {
	f := gittest.NewFixture(t)
	head, err := f.Git("rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	side := func(path, tag string) string {
		id := f.CommitFile(t, path, path+"\n", path)
		for _, args := range [][]string{{"tag", "-a", "-m", tag, tag, id}, {"reset", "-q", "--hard", head}} {
			if out, err := f.Git(args...); err != nil {
				t.Fatalf("%v: %v %s", args, err, out)
			}
		}
		return id
	}
	corpus := side("corpus.txt", "corpus/flipcorpus/fx-1")
	other := side("other.txt", "other/v1")
	const prefix = "refs/tags/corpus/flipcorpus/"

	tags, err := HistoryTags(f.Dir, prefix)
	if err != nil || len(tags) != 1 || tags[0].Name != prefix+"fx-1" {
		t.Fatalf("HistoryTags: %+v %v", tags, err)
	}
	var pack bytes.Buffer
	if err := WriteHistoryPackTags(f.Dir, head, prefix, tags, &pack); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "imported")
	if err := ReadHistoryPackTags(dest, head, prefix, tags, bytes.NewReader(pack.Bytes())); err != nil {
		t.Fatal(err)
	}
	r, err := Open(dest)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := r.FileAt(corpus, "corpus.txt"); err != nil || got != "corpus.txt\n" {
		t.Fatalf("tagged commit not carried: %q %v", got, err)
	}
	if _, err := r.repo.Storer.EncodedObject(plumbing.AnyObject, plumbing.NewHash(other)); err == nil {
		t.Fatal("an object only an unlisted tag reaches crossed the transport")
	}
	if ref, err := r.repo.Reference(plumbing.ReferenceName(prefix+"fx-1"), false); err != nil || ref.Hash().String() != tags[0].Hash {
		t.Fatalf("tag ref not installed: %v %v", ref, err)
	}

	for name, bad := range map[string][]HistoryRef{
		"outside the namespace": {{Name: "refs/heads/main", Hash: head}},
		"namespace itself":      {{Name: prefix, Hash: head}},
		"short id":              {{Name: prefix + "x", Hash: head[:12]}},
	} {
		if err := WriteHistoryPackTags(f.Dir, head, prefix, bad, &bytes.Buffer{}); err == nil {
			t.Errorf("%s: export accepted %+v", name, bad)
		}
	}
	if _, err := HistoryTags(f.Dir, "refs/heads/"); err == nil {
		t.Error("HistoryTags accepted a namespace outside refs/tags/")
	}

	// A source-only pack does not carry the tag's objects: refused, no HEAD.
	var plain bytes.Buffer
	if err := WriteHistoryPack(f.Dir, head, &plain); err != nil {
		t.Fatal(err)
	}
	short := filepath.Join(t.TempDir(), "short")
	if err := ReadHistoryPackTags(short, head, prefix, tags, bytes.NewReader(plain.Bytes())); err == nil {
		t.Fatal("accepted a pack missing a listed tag's objects")
	}
	if _, err := os.Stat(filepath.Join(short, ".git", "refs", "heads", "verification-source")); err == nil {
		t.Fatal("installed the source ref from a pack missing a tag's objects")
	}
}

// regression: #9263
// TestHistoryTagShapes: a lightweight corpus tag travels like an annotated
// one, while a symbolic ref or a tag of a non-commit under the namespace
// refuses the whole listing, and the reader refuses a listed tag that does not
// peel to a commit before it installs any ref.
func TestHistoryTagShapes(t *testing.T) {
	const prefix = "refs/tags/corpus/flipcorpus/"
	setup := func(t *testing.T) (*gittest.Fixture, string) {
		f := gittest.NewFixture(t)
		head, err := f.Git("rev-parse", "HEAD")
		if err != nil {
			t.Fatal(err)
		}
		return f, head
	}
	git := func(t *testing.T, f *gittest.Fixture, args ...string) string {
		t.Helper()
		out, err := f.Git(args...)
		if err != nil {
			t.Fatalf("%v: %v %s", args, err, out)
		}
		return out
	}

	t.Run("lightweight", func(t *testing.T) {
		f, head := setup(t)
		id := f.CommitFile(t, "lw.txt", "lw\n", "lw")
		git(t, f, "tag", "corpus/flipcorpus/lw", id)
		git(t, f, "reset", "-q", "--hard", head)
		tags, err := HistoryTags(f.Dir, prefix)
		if err != nil || len(tags) != 1 || tags[0].Hash != id {
			t.Fatalf("HistoryTags: %+v %v", tags, err)
		}
		var pack bytes.Buffer
		if err := WriteHistoryPackTags(f.Dir, head, prefix, tags, &pack); err != nil {
			t.Fatal(err)
		}
		dest := filepath.Join(t.TempDir(), "imported")
		if err := ReadHistoryPackTags(dest, head, prefix, tags, bytes.NewReader(pack.Bytes())); err != nil {
			t.Fatal(err)
		}
		r, err := Open(dest)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := r.FileAt(id, "lw.txt"); err != nil || got != "lw\n" {
			t.Fatalf("lightweight-tagged commit not carried: %q %v", got, err)
		}
	})

	t.Run("symbolic", func(t *testing.T) {
		f, _ := setup(t)
		git(t, f, "symbolic-ref", prefix+"sym", "refs/heads/main")
		_, err := HistoryTags(f.Dir, prefix)
		if err == nil || !strings.Contains(err.Error(), "is a symbolic ref") {
			t.Fatalf("symbolic ref under the namespace: %v", err)
		}
	})

	t.Run("non-commit", func(t *testing.T) {
		f, _ := setup(t)
		tree := git(t, f, "rev-parse", "HEAD^{tree}")
		git(t, f, "tag", "-a", "-m", "tree", "corpus/flipcorpus/tree", tree)
		_, err := HistoryTags(f.Dir, prefix)
		if err == nil || !strings.Contains(err.Error(), "not a commit or a tag of one") {
			t.Fatalf("tag of a tree under the namespace: %v", err)
		}
	})

	t.Run("reader peel", func(t *testing.T) {
		f, head := setup(t)
		tree := git(t, f, "rev-parse", "HEAD^{tree}")
		// Listed by hand: HistoryTags would refuse it, so this reaches the
		// reader's own peel check with every object present in the pack.
		tags := []HistoryRef{{Name: prefix + "tree", Hash: tree}}
		var pack bytes.Buffer
		if err := WriteHistoryPackTags(f.Dir, head, prefix, tags, &pack); err != nil {
			t.Fatal(err)
		}
		dest := filepath.Join(t.TempDir(), "imported")
		err := ReadHistoryPackTags(dest, head, prefix, tags, bytes.NewReader(pack.Bytes()))
		if err == nil || !strings.Contains(err.Error(), "history pack tag") {
			t.Fatalf("reader accepted a tag that does not peel to a commit: %v", err)
		}
		if _, err := os.Stat(filepath.Join(dest, ".git", "refs", "heads", "verification-source")); err == nil {
			t.Fatal("installed the source ref alongside a tag of a tree")
		}
	})
}
