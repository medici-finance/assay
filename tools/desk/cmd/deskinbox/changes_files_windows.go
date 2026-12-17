//go:build windows

package main

import (
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

// openStateFile opens a cursor-state file for reading, or for locking when create is set.
// It opens a reparse point itself rather than its target and rejects it by handle, so a
// planted link cannot redirect the lock or the cursor.
func openStateFile(path string, create bool) (*os.File, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	access, disposition := uint32(windows.GENERIC_READ), uint32(windows.OPEN_EXISTING)
	if create {
		access |= windows.GENERIC_WRITE
		disposition = windows.OPEN_ALWAYS
	}
	h, err := windows.CreateFile(name, access, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, disposition, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open inbox cursor state", Path: path, Err: err}
	}
	f := os.NewFile(uintptr(h), path)
	var info windows.ByHandleFileInformation
	err = windows.GetFileInformationByHandle(h, &info)
	if err == nil && info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		err = fmt.Errorf("inbox cursor state %s must not be a reparse point", path)
	}
	if err == nil {
		var st os.FileInfo
		st, err = f.Stat()
		if err == nil && !st.Mode().IsRegular() {
			err = fmt.Errorf("inbox cursor state %s is not a regular file", path)
		}
	}
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}

// checkStateDir refuses a scope directory that is a link. Windows reports synthetic
// permission bits, so owner-only access follows from the per-user state root's ACL.
func checkStateDir(dir string) error {
	st, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !st.IsDir() {
		return fmt.Errorf("inbox cursor scope %s is not a directory", dir)
	}
	return nil
}
