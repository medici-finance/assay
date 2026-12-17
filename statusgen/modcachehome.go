package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	pathpkg "path"
	"path/filepath"
	"strings"
)

// The bracket's module-root inputs from the home: the module-roots manifest
// (moduleRootsManifest) and each listed root's go.mod and go.sum.
//
// homeTreeDigest binds a symlink in the home by its link text, never by the
// content it leads to. A read that follows a link inside the home therefore
// reads content the tree binding does not cover. Every read of these inputs
// goes through readHomeFile, which refuses a path unless each component below
// the home is a real directory and the file itself a regular file.

// homeRegularFile checks the home-relative slash path rel under home: every
// component below home must be a directory that is not a symlink, and the last
// one a regular file. It returns the file's Lstat information. A missing
// component returns an error that matches fs.ErrNotExist.
func homeRegularFile(home, rel string) (fs.FileInfo, error) {
	clean := pathpkg.Clean(filepath.ToSlash(rel))
	if !filepath.IsLocal(filepath.FromSlash(clean)) {
		return nil, fmt.Errorf("%s is not a home-relative path", rel)
	}
	parts := strings.Split(clean, "/")
	cur := home
	var info fs.FileInfo
	for i, part := range parts {
		cur = filepath.Join(cur, part)
		var err error
		if info, err = os.Lstat(cur); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil, fmt.Errorf("%s: %w", pathpkg.Join(parts[:i+1]...), fs.ErrNotExist)
			}
			return nil, err
		}
		name := pathpkg.Join(parts[:i+1]...)
		last := i == len(parts)-1
		switch {
		case info.Mode()&fs.ModeSymlink != 0:
			return nil, fmt.Errorf("%s in the home is a symlink; a module-root input is read only from a regular file the tree digest binds", name)
		case !last && !info.IsDir():
			return nil, fmt.Errorf("%s in the home is not a directory", name)
		case last && !info.Mode().IsRegular():
			return nil, fmt.Errorf("%s in the home is not a regular file; a module-root input is read only from a regular file the tree digest binds", name)
		}
	}
	return info, nil
}

// readHomeFile reads the home-relative slash path rel under home after
// homeRegularFile admits it, and refuses when the file it opened is not the
// one it checked, so a component swapped for a link between the check and the
// open is not followed.
func readHomeFile(home, rel string) ([]byte, error) {
	checked, err := homeRegularFile(home, rel)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(filepath.Join(home, filepath.FromSlash(rel)))
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }() // read-only; a close error loses nothing
	opened, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !os.SameFile(checked, opened) {
		return nil, fmt.Errorf("%s in the home changed while it was read", rel)
	}
	return io.ReadAll(f)
}

// homeModuleRoots reads the home's module-roots manifest. listed is false,
// with no error, when the manifest is absent or names no root. A manifest that
// is present but is not a regular file, or is reached through a link, is an
// error, and none of its content is used.
func homeModuleRoots(home string) (roots []string, listed bool, err error) {
	raw, err := readHomeFile(home, moduleRootsManifest)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("could-not-check — the module-roots manifest %s: %v", moduleRootsManifest, err)
	}
	roots = parseModuleRoots(raw)
	return roots, len(roots) > 0, nil
}
