package git

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-git/go-billy/v5"
	"github.com/go-git/go-billy/v5/helper/chroot"
	"github.com/go-git/go-billy/v5/osfs"
)

// alternatesFS is a filesystem rooted above every readable, absolute entry of info/alternates, or nil without one,
// and what is wrong with the others. go-git needs the root to lie strictly above each store, and refuses the filesystem root.
func alternatesFS(objectsDir string) (fs billy.Filesystem, problems string) {
	f, err := os.Open(filepath.Join(objectsDir, "info", "alternates"))
	if os.IsNotExist(err) {
		return nil, ""
	}
	if err != nil {
		return nil, fmt.Sprintf("objects/info/alternates is unreadable: %v", err)
	}
	defer f.Close()
	var stores, bad []string
	lines := bufio.NewScanner(f)
	for lines.Scan() {
		entry := strings.TrimSpace(lines.Text())
		store := filepath.Clean(entry)
		info, err := os.Stat(store)
		switch {
		case entry == "" || strings.HasPrefix(entry, "#"):
		case strings.HasPrefix(entry, `"`):
			bad = append(bad, fmt.Sprintf("C-quoted entry %s is not supported", entry))
		case !filepath.IsAbs(entry):
			bad = append(bad, fmt.Sprintf("relative entry %q is not supported (only absolute alternate paths are)", entry))
		case err != nil:
			bad = append(bad, fmt.Sprintf("alternate object directory %q is unreadable: %v", store, err))
		case !info.IsDir():
			bad = append(bad, fmt.Sprintf("alternate object directory %q is not a directory", store))
		default:
			stores = append(stores, store)
		}
	}
	if err := lines.Err(); err != nil {
		bad = append(bad, fmt.Sprintf("objects/info/alternates could not be read to the end: %v", err))
	}
	if len(stores) == 0 {
		return nil, strings.Join(bad, "; ")
	}
	sep := string(filepath.Separator)
	above := func(root, p string) bool { return strings.HasPrefix(p, strings.TrimSuffix(root, sep)+sep) }
	root := filepath.Dir(stores[0])
	for _, p := range stores {
		for !above(root, p) && root != filepath.Dir(root) {
			root = filepath.Dir(root)
		}
	}
	if root == filepath.Dir(root) {
		bad = append(bad, "alternate object directories share no common parent below the filesystem root")
		return nil, strings.Join(bad, "; ")
	}
	return chroot.New(osfs.Default, root), strings.Join(bad, "; ")
}
