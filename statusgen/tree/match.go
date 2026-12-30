package tree

import (
	"path"
	"strings"
)

// Match says whether a path that a brief declares under files names this one. The declared path may
// be a file, a folder with a / at its end, or a pattern: path.Match by segment, where ** stands for
// any number of folders. An error is a pattern that nobody can read, so what it names is not known.
func Match(glob, name string) (bool, error) {
	for _, part := range strings.Split(glob, "/") {
		if _, err := path.Match(part, ""); err != nil || glob == "" || strings.ContainsAny(part, "{}") {
			return false, path.ErrBadPattern
		}
	}
	folder := strings.HasSuffix(glob, "/")
	if glob = path.Clean(glob); glob == "." {
		return true, nil
	}
	if folder {
		glob += "/**"
	}
	return segments(strings.Split(glob, "/"), strings.Split(name, "/")), nil
}

func segments(glob, name []string) bool {
	switch {
	case len(glob) == 0:
		return len(name) == 0
	case glob[0] == "**":
		return len(glob) == 1 || segments(glob[1:], name) || len(name) > 0 && segments(glob, name[1:])
	case len(name) == 0:
		return false
	}
	ok, err := path.Match(glob[0], name[0])
	return err == nil && ok && segments(glob[1:], name[1:])
}
