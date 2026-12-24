package main

import (
	"path"
	"strings"
)

func clean(p string) string { return strings.TrimPrefix(strings.TrimSpace(p), "/") }

// isIn reports whether p is dir, or has it as a directory anywhere.
func isIn(p, dir string) bool {
	p = clean(p)
	return p == dir || strings.Contains(p, "/"+dir+"/") || strings.HasPrefix(p, dir+"/")
}

func isFixture(p string) bool { return isIn(p, "testdata") }

func isBrief(p string) bool {
	p = clean(p)
	return strings.HasPrefix(p, "docs/streams/") && strings.HasSuffix(p, ".md") && strings.HasPrefix(path.Base(p), "brief-")
}

func isProtected(p string) bool {
	for _, dir := range []string{".github/workflows/", ".claude/guardrails/", "tools/skillslint/"} {
		if strings.HasPrefix(clean(p), dir) {
			return true
		}
	}
	return isIn(p, "verify.d") || isFixture(p)
}
