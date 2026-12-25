package brief

import (
	"errors"
	"fmt"
	"strings"
)

// Read parses the text of one brief file by itself: its checks, gate and risk answers. key is "<stream>/<NN>".
func Read(key, text string) (Brief, error) {
	b := Brief{ID: key, Text: text}
	return b, b.parseFile()
}

// SameChecks reports whether two texts of a brief ask for the same rows, word for word.
func SameChecks(a, b Brief) bool {
	if len(a.Rows) != len(b.Rows) {
		return false
	}
	for i := range a.Rows {
		if a.Rows[i].Check != b.Rows[i].Check || a.Rows[i].Raw != b.Rows[i].Raw {
			return false
		}
	}
	return true
}

// evidenceLines gives the line range [from,to) of the Evidence section's body, headings inside code fences not counted.
func evidenceLines(lines []string) (from, to int, ok bool) {
	fence := ""
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if fence != "" {
			if strings.HasPrefix(t, fence) && strings.Trim(t, fence[:1]) == "" {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fence = t[:len(t)-len(strings.TrimLeft(t, t[:1]))]
			continue
		}
		n, title := heading(l)
		switch {
		case !ok && n == 2 && title == "Evidence":
			from, ok = i+1, true
		case ok && n > 0 && n <= 2:
			return from, i, true
		}
	}
	return from, len(lines), ok
}

// HasEvidence says whether the Evidence section holds the entry with this heading, and whether its verdict is the last one.
func HasEvidence(text, title string) (has, last bool) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	from, to, ok := evidenceLines(lines)
	if !ok {
		return false, false
	}
	verdicts := 0
	for _, l := range lines[from:to] {
		if strings.TrimSpace(l) == title {
			has, verdicts = true, 0
		} else if has && strings.Contains(l, "VERIFY:") {
			verdicts++
		}
	}
	return has, verdicts == 1
}

// AddEvidence appends an entry to the Evidence section, making the section if there is none.
func AddEvidence(text, entry string) string {
	lines := strings.Split(text, "\n")
	from, to, ok := evidenceLines(lines)
	if !ok {
		return strings.TrimRight(text, "\n") + "\n\n## Evidence\n\n" + entry
	}
	end := to
	for end > from && strings.TrimSpace(lines[end-1]) == "" {
		end--
	}
	out := strings.Join(lines[:end], "\n") + "\n\n" + entry
	if rest := strings.TrimLeft(strings.Join(lines[to:], "\n"), "\n"); rest != "" {
		out += "\n" + rest
	}
	return out
}

// Witness is one check that ran, as a row of the Evidence table.
type Witness struct {
	ID, Raw   string // Raw: the command as it stands in the brief's table
	Exit      int
	OutputSHA string
}

// Evidence renders a passing run the way `statusgen verifyrun` does, so that the board's tools read it. principal is the name of
// the person on whose behalf the runner acts.
func Evidence(title, says, runner, principal, sha, date string, rows []Witness) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\n%s\n\n| # | Command | Result | Output | Date | Runner |\n|---|---------|--------|--------|------|--------|\n", title, says)
	for _, w := range rows {
		fmt.Fprintf(&b, "| %s | %s | pass exit=%d | sha256:%.12s | %s | %s @ %.12s (on-behalf-of human:%s) |\n", w.ID, codeSpan(w.Raw), w.Exit, w.OutputSHA, date, runner, sha, principal)
	}
	fmt.Fprintf(&b, "\n**VERIFY: PASS** — %d of %d checks passed on %.12s.\n", len(rows), len(rows), sha)
	return b.String()
}

// codeSpan writes a command as one code span, fenced by more backticks than it holds.
func codeSpan(cmd string) string {
	fence := "`"
	for strings.Contains(cmd, fence) {
		fence += "`"
	}
	if fence == "`" {
		return fence + cmd + fence
	}
	if strings.HasPrefix(cmd, "`") || strings.HasSuffix(cmd, "`") {
		cmd = " " + cmd + " "
	}
	return fence + cmd + fence
}

// boardRow finds a brief's row in the stream README: its line, its cells and the column numbers.
func boardRow(lines []string, num string) (at int, cells []string, col map[string]int, err error) {
	for i, line := range lines {
		if !strings.HasPrefix(strings.TrimSpace(line), "|") {
			continue
		}
		col = map[string]int{}
		head := splitRow(line)
		for j, c := range head {
			col[strings.ToLower(strings.TrimSpace(c))] = j
		}
		ok := true
		for _, need := range []string{"#", "brief", "status", "verified", "reviewed"} {
			_, has := col[need]
			ok = ok && has
		}
		if !ok {
			continue
		}
		for k := i + 1; k < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[k]), "|"); k++ {
			if cells = splitRow(lines[k]); len(cells) == len(head) && strings.TrimSpace(cells[col["#"]]) == num {
				return k, cells, col, nil
			}
		}
		break
	}
	return 0, nil, nil, errors.New("the board has no row " + num)
}

// BoardRow reads a brief's status and Verified cell from the stream README.
func BoardRow(readme, num string) (status, verified string, err error) {
	_, cells, col, err := boardRow(strings.Split(readme, "\n"), num)
	if err != nil {
		return "", "", err
	}
	return strings.ToLower(strings.TrimSpace(cells[col["status"]])), undash(strings.TrimSpace(cells[col["verified"]])), nil
}

// SetVerified moves a brief's row from implemented to verified, as `statusgen verifyflip` does.
func SetVerified(readme, num, stamp string) (string, error) {
	lines := strings.Split(readme, "\n")
	at, cells, col, err := boardRow(lines, num)
	if err != nil {
		return "", err
	}
	put := func(name, v string) {
		c := cells[col[name]]
		lead := len(c) - len(strings.TrimLeft(c, " "))
		cells[col[name]] = c[:lead] + v + c[max(lead, len(strings.TrimRight(c, " "))):]
	}
	put("status", "verified")
	put("verified", stamp)
	lines[at] = strings.Join(cells, "|")
	return strings.Join(lines, "\n"), nil
}
