package tree

import (
	"context"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Entry is one name in a directory of the working tree, as it is now.
type Entry struct {
	Name string
	Mode fs.FileMode // type bits only: a link is not followed
	Raw  []byte      // of a regular file
	Err  error       // why Raw is missing
}

// Entries reads the files directly in dir, by name.
func (t *Tree) Entries(dir string) ([]Entry, error) {
	r, err := os.OpenRoot(t.Root)
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	es, err := fs.ReadDir(r.FS(), path.Clean(dir))
	out := make([]Entry, 0, len(es))
	for _, e := range es {
		x := Entry{Name: e.Name(), Mode: e.Type()}
		if x.Mode.IsRegular() {
			x.Raw, x.Err = r.ReadFile(filepath.Join(dir, x.Name))
		}
		out = append(out, x)
	}
	return out, err
}

// Version is a directory as one commit left it.
type Version struct {
	Commit string
	At     time.Time
	Files  map[string][]byte // by name; nil = it is there and is not a readable file
}

// Versions reads dir at every commit of the first-parent line that changed it, oldest first.
// In a shallow clone the list starts where the clone does: see Git.Shallow.
func (t *Tree) Versions(ctx context.Context, dir string) ([]Version, error) {
	rev := t.Rev
	if rev == "" {
		rev = "HEAD"
	}
	log, err := git(ctx, t.Root, "log", "--first-parent", "--reverse", "--format=%H %ct", rev, "--", dir)
	if err != nil {
		return nil, err
	}
	cat, err := openCat(ctx, t.Root)
	if err != nil {
		return nil, err
	}
	defer cat.close()
	var out []Version
	for l := range strings.Lines(string(log)) {
		hash, sec, _ := strings.Cut(strings.TrimSpace(l), " ")
		at, err := strconv.ParseInt(sec, 10, 64)
		if err != nil {
			return nil, err
		}
		v := Version{Commit: hash, At: time.Unix(at, 0).UTC(), Files: map[string][]byte{}}
		list, err := git(ctx, t.Root, "ls-tree", "-z", hash, "--", path.Clean(dir)+"/")
		if err != nil {
			return nil, err
		}
		for _, e := range strings.Split(string(list), "\x00") {
			meta, p, ok := strings.Cut(e, "\t")
			f := strings.Fields(meta)
			if !ok || len(f) != 3 || f[1] == "tree" {
				continue
			}
			v.Files[path.Base(p)] = nil
			if !strings.HasPrefix(f[0], "100") {
				continue
			}
			got, err := cat.get(f[2:])
			if err != nil {
				return nil, err
			}
			v.Files[path.Base(p)] = got[0].data
		}
		out = append(out, v)
	}
	return out, nil
}
