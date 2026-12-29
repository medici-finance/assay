package gitcore

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/medici-finance/assay/gitcore/gittest"
)

func TestHasDir(t *testing.T) {
	fx := gittest.NewFixture(t)
	commit := func(name, text, subject string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(fx.Dir, filepath.Dir(name)), 0o755); err != nil {
			t.Fatal(err)
		}
		fx.CommitFile(t, name, text, subject)
	}
	commit("docs/a/page.md", "x\n", "page")
	commit("docs/b/records/1/x.json", "{}\n", "record")
	commit("docs/c/plain", "a file\n", "file")
	repo, err := Open(fx.Dir)
	if err != nil {
		t.Fatal(err)
	}
	for pattern, want := range map[string]bool{
		"docs": true, "docs/*/records": true, "docs/b/records/1": true, "*/b": true,
		"docs/a/records": false, "docs/*/plain": false, "docs/*/records/1/x.json": false, "other/*": false,
	} {
		if got, err := repo.HasDir("HEAD", pattern); got != want || err != nil {
			t.Errorf("%s: %v %v", pattern, got, err)
		}
	}
	if _, err := repo.HasDir("nowhere", "docs"); err == nil {
		t.Error("a revision that is not there has no answer")
	}
	if _, err := repo.HasDir("HEAD", "docs/[/x"); err == nil {
		t.Error("a pattern that cannot be read has no answer")
	}
	id, err := fx.Git("rev-parse", "HEAD:docs/a")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(fx.Dir, ".git", "objects", id[:2], id[2:40])); err != nil {
		t.Fatal(err)
	}
	if repo, err = Open(fx.Dir); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.HasDir("HEAD", "docs/*/records"); !errors.Is(err, ErrObjectStoreIncomplete) {
		t.Errorf("a folder that cannot be read: %v", err)
	}
	if got, err := repo.HasDir("HEAD", "docs/b"); !got || err != nil {
		t.Errorf("a folder that nobody asks for is missing: %v %v", got, err)
	}
}
