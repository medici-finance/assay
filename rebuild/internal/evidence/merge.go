package evidence

import "strings"

// Merge puts a fragment at the end of the brief's Evidence section, which it makes when there is none. present reports
// that the section already ended in it.
func Merge(brief, fragment []byte) (merged []byte, present bool) {
	text, lines := strings.TrimSpace(string(fragment)), strings.Split(string(brief), "\n")
	start, end, ok := section(lines)
	if !ok {
		return []byte(strings.TrimRight(string(brief), "\n") + "\n\n" + title + "\n" + text + "\n"), false
	}
	held := strings.TrimRight(strings.Join(lines[start:end], "\n"), "\n")
	out := strings.Join(lines[:start], "\n") + "\n"
	if held != "" {
		out += held + "\n"
		if opensTable(text) {
			out += "\n"
		}
	}
	out += text + "\n"
	if end < len(lines) {
		if end > start {
			out += "\n"
		}
		out += strings.Join(lines[end:], "\n")
	}
	have, add := plain(held), plain(text)
	return []byte(out), add != "" && (have == add || strings.HasSuffix(have, "\n"+add))
}

func opensTable(text string) bool {
	lines := strings.SplitN(text, "\n", 3)
	return len(lines) >= 2 && strings.HasPrefix(strings.TrimSpace(lines[0]), "|") && isSeparator(lines[1])
}

// plain drops what is not seen at the ends of lines.
func plain(s string) string {
	lines := strings.Split(strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(s), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}
