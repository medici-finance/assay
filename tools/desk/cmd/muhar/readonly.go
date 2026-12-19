package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Read-only source trees (#9274).
//
// A sequential sweep plants each mutant in the source file itself and writes
// the original back afterwards. In a read-only tree (a read-only container
// mount, or files without a write bit) the write fails, the restore fails
// with it, and the positive control turns COULD_NOT_MUTATE: the run is
// discarded as HARNESS BROKEN although nothing is wrong with the suite.
//
// So before the sweep starts, muhar asks whether every file it would plant a
// mutant in can be opened for writing. If one inside the tree cannot, the
// sweep runs in a throwaway copy of the tree instead, the same copy a
// parallel sweep gives each worker. A file the spec names by a relative path
// is written only in the copy; a planted path that resolves out of the copy
// through a symlink makes provisioning fail (readOnlyWorkspace), so nothing
// is written through it. A file named by an absolute path is used where it
// is, as under -j (README, "Use relative file paths"). A tree whose files are
// all writable takes the in-place path exactly as before.

// unwritableFile returns the first file the spec would mutate that lies
// inside srcRoot, exists, and cannot be opened for writing, with the error.
// It returns "" when there is none. A missing file is left to the sweep, which
// already reports it as COULD_NOT_MUTATE. A file outside srcRoot is left alone
// too: a copy of the tree would not hold it, so copying cannot help.
//
// The probe opens for writing without O_TRUNC or O_CREATE, the same check the
// schemata planner makes; it changes nothing on disk.
func unwritableFile(srcRoot string, files []string) (string, error) {
	for _, f := range plantedFiles(srcRoot, files) {
		if _, err := os.Stat(f); err != nil {
			continue
		}
		w, err := os.OpenFile(f, os.O_WRONLY, 0)
		if err != nil {
			return f, err
		}
		_ = w.Close()
	}
	return "", nil
}

// plantedFiles resolves each spec file against srcRoot and keeps the distinct
// ones inside it, in spec order.
func plantedFiles(srcRoot string, files []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, f := range files {
		p := resolve(srcRoot, f)
		if !within(srcRoot, p) || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

// readOnlyWorkspace is newWorkspace for a tree muhar may not write: the same
// copy, plus an owner write bit on each copied file the spec mutates. The copy
// keeps the source's file modes, so a file without a write bit would stay
// unwritable in the copy and the sweep would break there instead. Nothing
// else is loosened: a restore that still fails in the copy reports
// COULD_NOT_MUTATE, and a failed control still discards the run.
//
// copyTree recreates symlinks with their link text, so a planted file that is
// an absolute symlink, or that sits under a directory symlink, still names the
// original from inside the copy. Following it would loosen the original's mode
// and write every mutant into it. So each planted path is resolved first, and
// provisioning fails unless it resolves to a regular file inside the copy
// (insideCopy); only that resolved file is ever chmodded.
func readOnlyWorkspace(srcRoot string, files []string) func(id int) (string, func(), error) {
	copyTo := newWorkspace(srcRoot)
	planted := plantedFiles(srcRoot, files)
	return func(id int) (string, func(), error) {
		dir, cleanup, err := copyTo(id)
		if err != nil {
			return "", nil, err
		}
		realDir, err := filepath.EvalSymlinks(dir)
		if err != nil {
			cleanup()
			return "", nil, err
		}
		for _, p := range planted {
			rel, err := filepath.Rel(srcRoot, p)
			if err != nil {
				cleanup()
				return "", nil, err
			}
			target, info, err := insideCopy(realDir, rel)
			if err != nil {
				cleanup()
				return "", nil, err
			}
			if target == "" {
				continue // missing: the sweep reports it COULD_NOT_MUTATE
			}
			if err := os.Chmod(target, info.Mode().Perm()|0o200); err != nil {
				cleanup()
				return "", nil, fmt.Errorf("make %s writable in the copy: %w", rel, err)
			}
		}
		return dir, cleanup, nil
	}
}

// insideCopy resolves rel under the copy at realDir (itself symlink-free) and
// returns the regular file it names, with its Lstat info. It returns "" with
// no error when nothing exists there, and an error when the path, through any
// symlink in it, leads out of the copy or to something that is not a regular
// file: the sweep must never write such a path.
func insideCopy(realDir, rel string) (string, os.FileInfo, error) {
	cp := filepath.Join(realDir, rel)
	if _, err := os.Lstat(cp); errors.Is(err, fs.ErrNotExist) {
		// Nothing at the path itself (a missing file, or a missing parent).
		// A dangling symlink is not this case: Lstat finds the link.
		return "", nil, nil
	}
	target, err := filepath.EvalSymlinks(cp)
	if err != nil {
		return "", nil, fmt.Errorf("resolve %s in the copy: %w", rel, err)
	}
	if !within(realDir, target) {
		return "", nil, fmt.Errorf("%s resolves outside the isolated copy (to %s); muhar will not write through it", rel, target)
	}
	info, err := os.Lstat(target)
	if err != nil {
		return "", nil, err
	}
	if !info.Mode().IsRegular() {
		return "", nil, fmt.Errorf("%s in the copy is not a regular file", rel)
	}
	return target, info, nil
}

// specFiles lists the files a spec plants mutants in: the control first, then
// each mutation.
func specFiles(s spec) []string {
	files := []string{s.Control.File}
	for _, m := range s.Mutations {
		files = append(files, m.File)
	}
	return files
}
