// Package publication writes complete files relative to an open directory.
// Each name passed to this package must identify one directory entry.
package publication

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func checkName(name string) error {
	if !filepath.IsLocal(name) || filepath.Base(name) != name || name == "." {
		return fmt.Errorf("expected a single file name, got %q", name)
	}
	return nil
}

// Child opens a real directory, refusing even links within parent.
func Child(parent *os.Root, name string) (*os.Root, error) {
	if err := checkName(name); err != nil {
		return nil, err
	}
	st, err := parent.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		return nil, fmt.Errorf("%s must be a directory", name)
	}
	dir, err := parent.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	if opened, err := dir.Stat("."); err != nil || !os.SameFile(st, opened) {
		return nil, errors.Join(fmt.Errorf("%s changed while opening directory", name), err, dir.Close())
	}
	return dir, nil
}

// Create publishes a complete private file only if the name is still unused.
// Link creates a directory entry atomically and cannot replace an existing one.
func Create(dir *os.Root, name string, data []byte) error {
	if err := checkName(name); err != nil {
		return err
	}
	tmp, err := stage(dir, data, 0o600)
	if err != nil {
		return err
	}
	err = dir.Link(tmp, name)
	if cleanupErr := dir.Remove(tmp); cleanupErr != nil {
		return errors.Join(err, cleanupErr)
	}
	return err
}

// Replace updates a regular file or creates a missing file. A caller editing an
// existing file supplies its identity so a changed or missing input is refused.
func Replace(dir *os.Root, name string, data []byte, mode os.FileMode, original os.FileInfo) error {
	if err := checkName(name); err != nil {
		return err
	}
	tmp, err := stage(dir, data, mode)
	if err != nil {
		return err
	}
	st, err := dir.Lstat(name)
	switch {
	case err != nil && (original != nil || !os.IsNotExist(err)):
		return errors.Join(err, dir.Remove(tmp))
	case st != nil && (!st.Mode().IsRegular() || original != nil && !os.SameFile(st, original)):
		err = fmt.Errorf("%s must be a regular, unchanged file", name)
	default:
		err = dir.Rename(tmp, name)
	}
	if err != nil {
		return errors.Join(err, dir.Remove(tmp))
	}
	return nil
}

func stage(dir *os.Root, data []byte, mode os.FileMode) (string, error) {
	name := ".publish-" + rand.Text()
	f, err := dir.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	if _, err = f.Write(data); err == nil {
		err = f.Chmod(mode)
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", errors.Join(err, dir.Remove(name))
	}
	return name, nil
}
