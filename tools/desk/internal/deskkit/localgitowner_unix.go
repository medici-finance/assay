//go:build unix

package deskkit

import (
	"os"
	"path/filepath"
	"syscall"

	"github.com/medici-finance/assay/gitcore"
)

// gitTrustsOwner says that git reads the checkout at top without a safe.directory entry: the
// checkout, its .git and the Git folder that names belong to uid. False leaves the question to git.
func gitTrustsOwner(top string, uid int) bool {
	gitDir, err := gitcore.GitDir(top)
	if err != nil {
		return false
	}
	for _, path := range []string{top, filepath.Join(top, ".git"), gitDir} {
		fi, err := os.Lstat(path)
		if err != nil {
			return false
		}
		if st, ok := fi.Sys().(*syscall.Stat_t); !ok || int(st.Uid) != uid {
			return false
		}
	}
	return true
}
