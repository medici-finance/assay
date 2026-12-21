package deskkit

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
)

// TreeDeclaresHandoffs reports whether any stream brief's frontmatter has a top-level
// `handoffs:` key. It is the cheap gate in front of the forge-backed derivation.
func TreeDeclaresHandoffs(streams string) bool {
	paths, _ := filepath.Glob(filepath.Join(streams, "*", "brief-*.md"))
	for _, p := range paths {
		if frontmatterHasKey(p, "handoffs:") {
			return true
		}
	}
	return false
}

func frontmatterHasKey(path, key string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }() // read-only; a close error changes no answer
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for n := 0; sc.Scan(); n++ {
		line := strings.TrimRight(sc.Text(), "\r")
		if n == 0 {
			if line != "---" {
				return false
			}
			continue
		}
		if line == "---" {
			return false
		}
		if strings.HasPrefix(line, key) {
			return true
		}
	}
	return false
}
