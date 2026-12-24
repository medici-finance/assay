package change

import (
	"bufio"
	"bytes"
	"slices"
	"strings"
)

// ParseSurfaces reads the patterns of an .assay-surfaces file, up to the first line that is over a megabyte.
func ParseSurfaces(data []byte) (globs []string) {
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		if line := strings.TrimSpace(sc.Text()); line != "" && line[0] != '#' {
			globs = append(globs, line)
		}
	}
	return globs
}

// CoreSurfaces lists the patterns that match one of the files.
func CoreSurfaces(globs, files []string) (matched []string) {
	for _, g := range globs {
		if slices.ContainsFunc(files, func(f string) bool { return strings.TrimSpace(f) != "" && MatchGlob(g, f) }) {
			matched = append(matched, g)
		}
	}
	return matched
}

// MatchGlob matches a path: "*" stands for any text within a segment and "**" for any number of whole segments.
func MatchGlob(glob, path string) bool { return matchSegments(segments(glob), segments(path)) }

func segments(p string) []string {
	if p = strings.Trim(p, "/"); p == "" {
		return nil
	}
	return strings.Split(p, "/")
}

func matchSegments(glob, path []string) bool {
	if len(glob) == 0 {
		return len(path) == 0
	}
	if glob[0] != "**" {
		return len(path) > 0 && matchSegment(glob[0], path[0]) && matchSegments(glob[1:], path[1:])
	}
	for len(glob) > 1 && glob[1] == "**" {
		glob = glob[1:]
	}
	for i := range len(path) + 1 {
		if len(glob) == 1 || matchSegments(glob[1:], path[i:]) {
			return true
		}
	}
	return false
}

func matchSegment(glob, name string) bool {
	parts := strings.Split(glob, "*")
	last := len(parts) - 1
	if last == 0 {
		return glob == name
	}
	name, ok := strings.CutPrefix(name, parts[0])
	for _, part := range parts[1:last] {
		if ok {
			_, name, ok = strings.Cut(name, part)
		}
	}
	return ok && strings.HasSuffix(name, parts[last])
}
