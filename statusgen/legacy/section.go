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

// EvidenceLines is what the Evidence section says, line by line: no blank lines, no comments and no
// heading of a table.
func EvidenceLines(body string) (out []string) {
	lines := strings.Split(Section(body, "Evidence"), "\n")
	for i, l := range mask(lines) {
		if t := strings.TrimSpace(l); t != "" && strings.Trim(t, "|-: ") != "" && (i+1 == len(lines) || !strings.HasPrefix(t, "|") || strings.Trim(lines[i+1], "|-: ") != "" || !strings.Contains(lines[i+1], "-")) {
			out = append(out, lines[i])
		}
	}
	return out
}

// Verdicts lists the verdicts a brief's evidence states, in the order of the text.
func Verdicts(body string) []string {
	return readEvidence(mask(strings.Split(Section(body, "Evidence"), "\n")), nil).words
}

var pull = regexp.MustCompile(`\]\((https://github\.com/([\w.-]+/[\w.-]+)/pull/(\d+))[^)\s]*\)`)

// PullLinks lists the page's links to pull requests, each once. The page may call them what it
// likes; the list calls them by repository and number.
func PullLinks(body string) (out []string) {
	seen := map[string]bool{}
	for _, m := range pull.FindAllStringSubmatch(body, -1) {
		if url := m[1]; !seen[url] {
			seen[url] = true
			out = append(out, "["+m[2]+"#"+m[3]+"]("+url+")")
		}
	}
	return out
}
