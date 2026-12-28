package runner

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// traces is what stands in some folders, to see afterwards what a check did there. A sandbox with a
// root of its own needs none of this.
type traces struct {
	kept, swept []string // the runner's own folders, and those that are cleared after every check
	skip        []string
	seen        map[string]stamp
}

func (t *traces) walk(see func(path string, now stamp)) error {
	for _, top := range slices.Concat(t.kept, t.swept) {
		err := filepath.WalkDir(top, func(p string, d fs.DirEntry, err error) error {
			if slices.Contains(t.skip, p) {
				return filepath.SkipDir
			}
			if _, known := t.seen[p]; !known && d != nil && errors.Is(err, fs.ErrPermission) {
				return filepath.SkipDir // new and closed by the check: seen already, and it goes as a whole
			}
			if err != nil {
				return err
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			see(p, stampOf(info))
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (t *traces) look() error {
	t.seen = map[string]stamp{}
	return t.walk(func(p string, now stamp) { t.seen[p] = now })
}

// clear removes what is new since look, and names the first thing that cannot be put right: a file
// that was there before and is another one now.
func (t *traces) clear() (spoiled string, err error) {
	var fresh []string
	left := map[string]bool{}
	err = t.walk(func(p string, now stamp) {
		was, ok := t.seen[p]
		left[p] = true
		switch {
		case !ok && (len(fresh) == 0 || !strings.HasPrefix(p, fresh[len(fresh)-1]+string(filepath.Separator))):
			fresh = append(fresh, p)
		case ok && was != now && spoiled == "":
			spoiled = p
		}
	})
	if err != nil {
		return "", err
	}
	for p := range t.seen {
		if !left[p] && spoiled == "" {
			spoiled = p
		}
	}
	for _, p := range fresh {
		if removeAll(p); exists(p) {
			return p, nil
		}
	}
	return spoiled, nil
}

func exists(p string) bool { _, err := os.Lstat(p); return err == nil }

func isDir(p string) bool { st, err := os.Stat(p); return err == nil && st.IsDir() }
