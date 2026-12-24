package kit

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/medici-finance/assay/rebuild/internal/ownfile"
)

// SystemPath is the search path of children that must not run a program from a user's own directories.
const SystemPath = "/usr/bin:/bin"

// ErrOwnerUnverified says that owners read here may be remapped, so none can be trusted.
var ErrOwnerUnverified = ownfile.ErrUnverified

// OwnedBy checks that only uid can change path, or root the directories above it.
func OwnedBy(path string, uid uint32) error { return ownfile.OwnedBy(path, uid) }

// TrustedFile checks that only root can change an installed file: its path holds no link and every directory is root's.
func TrustedFile(path string) (os.FileInfo, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return nil, errors.New("expected a canonical absolute installation path")
	}
	var dirs []string
	for d := filepath.Dir(path); ; d = filepath.Dir(d) {
		dirs = append(dirs, d)
		if d == filepath.Dir(d) {
			break
		}
	}
	slices.Reverse(dirs)
	for _, d := range dirs {
		fi, err := os.Lstat(d)
		if err != nil {
			return nil, err
		}
		if !fi.IsDir() || OwnedBy(d, 0) != nil {
			return nil, fmt.Errorf("untrusted installation directory %s", d)
		}
	}
	fi, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() || fi.Mode().Perm()&0o022 != 0 {
		return nil, fmt.Errorf("invalid installed file %s", path)
	}
	return fi, OwnedBy(path, 0)
}

// TrustedExecutable checks a program that is about to be given a credential.
func TrustedExecutable(path string) error {
	fi, err := TrustedFile(path)
	if err == nil && fi.Mode().Perm()&0o111 == 0 {
		err = fmt.Errorf("callout %q is not executable (mode %04o)", path, fi.Mode().Perm())
	}
	return err
}
