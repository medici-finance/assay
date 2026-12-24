package legacy

import (
	"regexp"
	"strings"
)

// Section is the text under the first level-2 heading that starts with title. "Verify" and
// "Evidence" are found as Facts finds them.
func Section(body, title string) string {
	match := func(t string) bool { return strings.HasPrefix(t, title) }
	switch title {
	case "Verify":
		match = isVerify
	case "Evidence":
		match = isEvidence
	}
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	from, to, ok := section(lines, match)
	if !ok {
		return ""
	}
	return strings.Join(lines[from:to], "\n")
}

var link = regexp.MustCompile(`\[[^\]]+\]\(([^)]+)\)`)

// PullLinks lists the page's links to pull requests, each once, as they are written.
func PullLinks(body string) (out []string) {
	seen := map[string]bool{}
	for _, m := range link.FindAllStringSubmatch(body, -1) {
		if url := m[1]; strings.Contains(url, "/pull/") && !seen[url] {
			seen[url] = true
			out = append(out, m[0])
		}
	}
	return out
}
