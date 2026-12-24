package git

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-git/go-billy/v5"
	"github.com/go-git/go-billy/v5/helper/chroot"
	"github.com/go-git/go-billy/v5/osfs"
)

// alternatesFS is a filesystem rooted above every readable, absolute entry of info/alternates, or nil without one.
// go-git needs the root to lie strictly above each store, and refuses the filesystem root.
func alternatesFS(objectsDir string) billy.Filesystem {
	f, err := os.Open(filepath.Join(objectsDir, "info", "alternates"))
	if err != nil {
		return nil
	}
	defer f.Close()
	var stores []string
	for lines := bufio.NewScanner(f); lines.Scan(); {
		entry := strings.TrimSpace(lines.Text())
		if info, err := os.Stat(filepath.Clean(entry)); filepath.IsAbs(entry) && err == nil && info.IsDir() {
			stores = append(stores, filepath.Clean(entry))
		}
	}
	if len(stores) == 0 {
		return nil
	}
	above := func(root, p string) bool { return strings.HasPrefix(p, strings.TrimSuffix(root, "/")+"/") }
	root := filepath.Dir(stores[0])
	for _, p := range stores {
		for !above(root, p) {
			root = filepath.Dir(root)
		}
	}
	if root == "/" {
		return nil
	}
	return chroot.New(osfs.Default, root)
}
