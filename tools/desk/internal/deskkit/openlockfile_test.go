package deskkit

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// An open that is told "no such file" although it asks to create the file, as macOS does to
// processes that create it together, is tried again. Any other error, and one that stays, is
// the caller's.
func TestOpenLockFileTriesAgain(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	missing := &fs.PathError{Op: "openat", Path: "x.lock", Err: fs.ErrNotExist}
	denied := &fs.PathError{Op: "openat", Path: "x.lock", Err: fs.ErrPermission}
	for _, tc := range []struct {
		name  string
		fails int
		err   error
		opens int
		want  error
	}{
		{"at once", 0, nil, 1, nil},
		{"second time", 1, missing, 2, nil},
		{"never", 99, missing, 5, fs.ErrNotExist},
		{"denied", 99, denied, 1, fs.ErrPermission},
	} {
		opens := 0
		f, err := openLockFile(func(_ string, flag int, mode os.FileMode) (*os.File, error) {
			if opens++; opens <= tc.fails {
				return nil, tc.err
			}
			return os.OpenFile(path, flag, mode)
		}, "x.lock")
		if opens != tc.opens || !errors.Is(err, tc.want) || (f == nil) != (tc.want != nil) {
			t.Errorf("%s: %d opens, file %v, error %v; want %d opens and error %v", tc.name, opens, f != nil, err, tc.opens, tc.want)
		}
		if f != nil {
			_ = f.Close()
		}
	}
}
