package git

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/storage/memory"
)

var fullID = regexp.MustCompile(`^[0-9a-f]{40}$`)

// FetchTree writes the files of one commit into dest, without a repository on disk. Links and submodules are left out.
func (r Remote) FetchTree(refspec, commit, dest string) error {
	if !fullID.MatchString(commit) {
		return fmt.Errorf("gitcore: fetch-tree: %q is not a full 40-hex commit id", commit)
	}
	store := memory.NewStorage()
	repo, err := gogit.Init(store, nil)
	if err != nil {
		return fmt.Errorf("gitcore: fetch-tree: init in-memory repository: %w", err)
	}
	if err := r.fetch(store, []config.RefSpec{config.RefSpec(refspec)}); err != nil {
		return fmt.Errorf("gitcore: fetch-tree: fetch: %w", err)
	}
	c, err := repo.CommitObject(plumbing.NewHash(commit))
	if err != nil {
		return fmt.Errorf("gitcore: fetch-tree: commit %s is not in what was fetched: %w", commit, err)
	}
	tree, err := c.Tree()
	if err != nil {
		return fmt.Errorf("gitcore: fetch-tree: tree of %s: %w", commit, err)
	}
	return writeTree(tree, dest)
}

func writeTree(tree *object.Tree, dest string) error {
	walk := object.NewTreeWalker(tree, true, nil)
	defer walk.Close()
	for {
		name, entry, err := walk.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("gitcore: materialise: walk tree: %w", err)
		}
		perm := os.FileMode(0o644)
		switch entry.Mode {
		case filemode.Executable:
			perm = 0o755
		case filemode.Regular, filemode.Deprecated:
		default:
			continue
		}
		if !filepath.IsLocal(name) {
			return fmt.Errorf("gitcore: materialise: refusing tree entry %q: not a path inside the destination", name)
		}
		for part := range strings.SplitSeq(name, "/") {
			if strings.EqualFold(part, ".git") || part == "" {
				return fmt.Errorf("gitcore: materialise: refusing tree entry %q: it has a .git or empty path element", name)
			}
		}
		f, err := tree.TreeEntryFile(&entry)
		if err != nil {
			return fmt.Errorf("gitcore: materialise: read %s: %w", name, err)
		}
		if err := writeFile(filepath.Join(dest, filepath.FromSlash(name)), name, f, perm); err != nil {
			return err
		}
	}
}

func writeFile(path, name string, f *object.File, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("gitcore: materialise: mkdir for %s: %w", name, err)
	}
	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return fmt.Errorf("gitcore: materialise: create %s: %w", name, err)
	}
	in, err := f.Reader()
	if err != nil {
		_ = out.Close()
		return fmt.Errorf("gitcore: materialise: read %s: %w", name, err)
	}
	_, err = io.Copy(out, in)
	for _, c := range []io.Closer{in, out} {
		if e := c.Close(); err == nil {
			err = e
		}
	}
	if err != nil {
		return fmt.Errorf("gitcore: materialise: write %s: %w", name, err)
	}
	return nil
}
