package main

import (
	"fmt"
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
// parallel sweep gives each worker, and the source is never written. A tree
// whose files are all writable takes the in-place path exactly as before.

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
func readOnlyWorkspace(srcRoot string, files []string) func(id int) (string, func(), error) {
	copyTo := newWorkspace(srcRoot)
	planted := plantedFiles(srcRoot, files)
	return func(id int) (string, func(), error) {
		dir, cleanup, err := copyTo(id)
		if err != nil {
			return "", nil, err
		}
		for _, p := range planted {
			rel, err := filepath.Rel(srcRoot, p)
			if err != nil {
				cleanup()
				return "", nil, err
			}
			cp := filepath.Join(dir, rel)
			info, err := os.Stat(cp)
			if err != nil {
				continue
			}
			if err := os.Chmod(cp, info.Mode().Perm()|0o200); err != nil {
				cleanup()
				return "", nil, fmt.Errorf("make %s writable in the copy: %w", rel, err)
			}
		}
		return dir, cleanup, nil
	}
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
