//go:build unix

package tree

import (
	"fmt"
	"os"
	"syscall"
)

// ownFile refuses a roster someone else could have written.
func ownFile(p string) error {
	fi, err := os.Stat(p)
	if err != nil {
		return err
	}
	if fi.Mode().Perm()&0o022 != 0 {
		return fmt.Errorf("%s can be written by others (mode %04o): remove group and world write", p, fi.Mode().Perm())
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); !ok || int(st.Uid) != os.Getuid() {
		return fmt.Errorf("%s does not belong to the user running this", p)
	}
	return nil
}
