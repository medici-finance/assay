package main

// removetree.go — deleting a worktree's folder: all of it, or none.
//
// A plain recursive delete stops at the first folder it cannot empty, such as the read-only
// folders of a Go module cache, and by then .git and the sources can be gone. So the folders
// are made writable first, which also finds one that belongs to another user, and the
// worktree is renamed aside before the delete. Up to the rename every failure leaves it whole.
// Nothing here needs disk space: a full disk is a reason to prune.

import (
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// removingPrefix starts the name a worktree is renamed to before its delete.
const removingPrefix = ".deskwt-removing-"

// canEmptyFolder says whether this user can delete what is in the folder p, its mode aside.
// A package var so a test can refuse a folder without root; production never assigns it.
var canEmptyFolder = folderCanBeEmptied

// renameAside is os.Rename; a package var so a test can fill the disk.
var renameAside = os.Rename

// openFolders makes every folder under rt one that this user can empty. undo gives back the
// modes it changed; on an error it has done so already. With dryRun it changes nothing and
// returns the same error.
func openFolders(rt string, dryRun bool) (undo func(), err error) {
	type folder struct {
		path string
		mode fs.FileMode
	}
	var changed []folder
	undo = func() {
		for i := len(changed) - 1; i >= 0; i-- {
			_ = os.Chmod(changed[i].path, changed[i].mode)
		}
	}
	err = filepath.WalkDir(rt, func(p string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil // another process is deleting too
		}
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		fi, err := d.Info()
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := canEmptyFolder(p, fi); err != nil {
			return fmt.Errorf("folder %s cannot be emptied: %w", p, err)
		}
		if mode := fi.Mode(); mode.Perm()&0o700 != 0o700 {
			if dryRun {
				if mode.Perm()&0o500 != 0o500 {
					return filepath.SkipDir // unreadable until the real run opens it
				}
				return nil
			}
			if err := os.Chmod(p, mode|0o700); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
			changed = append(changed, folder{p, mode})
		}
		return nil
	})
	if err != nil {
		undo()
	}
	return undo, err
}

// deleteWorktreeTree deletes the worktree folder rt. An error means that rt is whole and in its
// place, unless the disk is too full even for a rename: then rt is deleted where it is.
func deleteWorktreeTree(guard *pathGuard, rt string) error {
	undo, err := openFolders(rt, false)
	if err != nil {
		return fmt.Errorf("it is left whole: %w", err)
	}
	// A leftover is easy to find at the top of the worktree folders; the folder of rt itself
	// is the second choice, for a rt that is on another file system.
	top := guard.tmpDir
	if strings.HasPrefix(rt, guard.worktreesDir+string(filepath.Separator)) {
		top = guard.worktreesDir
	}
	name := removingPrefix + strconv.FormatUint(uint64(rand.Uint32()), 36)
	aside := filepath.Join(top, name)
	if err = renameAside(rt, aside); err != nil {
		aside = filepath.Join(filepath.Dir(rt), name)
		err = renameAside(rt, aside)
	}
	switch {
	case err == nil:
		_ = os.Chtimes(aside, time.Now(), time.Now()) // so no sweep takes it for an old leftover
	case errors.Is(err, fs.ErrNotExist):
		return nil // somebody else has removed it
	case errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EDQUOT):
		aside = rt
	default:
		undo()
		return fmt.Errorf("it is left whole: %w", err)
	}
	if err := os.RemoveAll(aside); err != nil {
		// Every gate has passed, so nothing of value is in what is left.
		if aside == rt {
			return fmt.Errorf("the disk was too full to move it aside, and only part of it is deleted: %w", err)
		}
		fmt.Fprintf(os.Stderr, "deskwt: %s is removed, but part of it is left in %s; delete that folder by hand: %v\n", rt, aside, err)
	}
	return nil
}

// leftoverRemovals names the folders an interrupted delete left behind, which no registration
// shows. A young one may be another process's delete at work. They are reported and not
// deleted: a name alone is no proof of what a folder holds.
func leftoverRemovals(guard *pathGuard, now time.Time) []string {
	var warns []string
	for _, parent := range []string{guard.tmpDir, guard.worktreesDir} {
		entries, _ := os.ReadDir(parent) // a missing folder holds no leftovers
		for _, e := range entries {
			if !strings.HasPrefix(e.Name(), removingPrefix) {
				continue
			}
			if fi, err := e.Info(); err == nil && now.Sub(fi.ModTime()) > freshWorktreeSafetyWindow {
				warns = append(warns, filepath.Join(parent, e.Name())+" is what an interrupted removal left; delete that folder by hand")
			}
		}
	}
	return warns
}

// removalBlocked is deleteWorktreeTree's first refusal, without a change: what a dry run reports.
func removalBlocked(rt string) error {
	if _, err := openFolders(rt, true); err != nil {
		return deskkit.Unverifiable("cannot remove the worktree directory "+rt+": it would be left whole", err)
	}
	return nil
}
