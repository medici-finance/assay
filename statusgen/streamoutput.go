package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// A register backfill reads and replaces a brief through the same directory.
// Generated views and dated reports may also create a new file there.
type streamOutput struct {
	dir  *os.Root
	name string
	prev os.FileInfo
}

func openStreamOutput(root, path string) (*streamOutput, error) {
	rel, err := filepath.Rel(root, path)
	if err != nil || !filepath.IsLocal(rel) {
		return nil, fmt.Errorf("output %q is not under %q", path, root)
	}
	dir, err := openOutputDir(root, filepath.Dir(rel))
	if err != nil {
		return nil, err
	}
	name := filepath.Base(rel)
	info, err := dir.Lstat(name)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		_ = dir.Close()
		return nil, err
	}
	if info != nil && !info.Mode().IsRegular() {
		_ = dir.Close()
		return nil, fmt.Errorf("output %q is not a regular file", path)
	}
	return &streamOutput{dir, name, info}, nil
}

func (o *streamOutput) close() { _ = o.dir.Close() }

func writeStreamOutput(root, path string, body []byte) error {
	output, err := openStreamOutput(root, path)
	if err != nil {
		return err
	}
	defer output.close()
	return output.replace(body)
}

// Stage a sibling so refreshing one directory entry does not modify other
// names for the same file. Keep the caller's umask on first creation.
func (o *streamOutput) replace(body []byte) error {
	tmp := ".statusgen-" + rand.Text()
	mode := os.FileMode(0o644)
	if o.prev != nil {
		mode = o.prev.Mode().Perm()
	}
	f, err := o.dir.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	if o.prev != nil {
		err = f.Chmod(mode)
	}
	if err == nil {
		_, err = f.Write(body)
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = o.dir.Rename(tmp, o.name)
	}
	if err != nil {
		_ = o.dir.Remove(tmp)
	}
	return err
}
