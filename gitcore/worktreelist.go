package gitcore

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// LinkedWorktree is git's record of one linked worktree, whether or not its folder is
// still there.
type LinkedWorktree struct {
	// Path is the folder as git recorded it.
	Path string
	// Head is the object id a detached HEAD holds and Branch the full name of the ref HEAD
	// names. Both are empty when the record has no HEAD that reads as either.
	Head, Branch string
	// Locked says that the worktree is locked, and LockReason why; a lock can have none.
	Locked     bool
	LockReason string
}

// LinkedWorktrees reads the linked worktrees of the repository containing dir, matching what
// `git worktree list` prints after the main worktree, but as recorded: a branch is named, not
// resolved. A record with no path in it is not a worktree, to git either, and is left out.
// Anything there that cannot be read is an error, so that no record is missing unsaid. It
// spawns no git process.
func LinkedWorktrees(dir string) ([]LinkedWorktree, error) {
	common, err := CommonDir(dir)
	if err != nil {
		return nil, err
	}
	root := filepath.Join(common, "worktrees")
	ents, err := os.ReadDir(root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("gitcore: list worktrees of %s: %w", common, err)
	}
	var out []LinkedWorktree
	for _, e := range ents {
		admin := filepath.Join(root, e.Name())
		if !isDir(admin) {
			continue
		}
		path, err := readAdminFile(admin, "gitdir")
		if err != nil {
			return nil, err
		}
		if path == "" {
			continue
		}
		w := LinkedWorktree{Path: worktreePath(admin, path)}
		head, err := readAdminFile(admin, "HEAD")
		if err != nil {
			return nil, err
		}
		if ref, ok := strings.CutPrefix(head, "ref:"); ok {
			w.Branch = strings.TrimSpace(ref)
		} else if isHexObjectID(head) {
			w.Head = head
		}
		// The file is the lock; its content is only the reason.
		if _, err := os.Lstat(filepath.Join(admin, "locked")); err == nil {
			raw, err := os.ReadFile(filepath.Join(admin, "locked"))
			if err != nil {
				return nil, fmt.Errorf("gitcore: read the lock of worktree %s: %w", w.Path, err)
			}
			w.Locked, w.LockReason = true, strings.TrimSpace(string(raw))
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("gitcore: read the lock of worktree %s: %w", w.Path, err)
		}
		out = append(out, w)
	}
	return out, nil
}

// worktreePath is the folder a worktree's gitdir file leads to: the file names the folder's
// .git, absolute, or relative to the admin directory (worktree.useRelativePaths).
func worktreePath(admin, gitdir string) string {
	p := filepath.FromSlash(strings.TrimSuffix(gitdir, "/.git"))
	if !filepath.IsAbs(p) {
		p = filepath.Join(admin, p)
	}
	return filepath.Clean(p)
}
