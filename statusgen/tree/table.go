package tree

import (
	"fmt"
	"strconv"
	"strings"
)

// row is one line of a stream README's brief table.
type row struct {
	num, title, cell, effort, status, verified, reviewed string
	wave                                                 int
}

// cells splits a table line. An escaped pipe is content and stays escaped.
func cells(l string) []string {
	l = strings.TrimSpace(l)
	var out []string
	from := 0
	for i := 0; i < len(l); i++ {
		if l[i] == '\\' && i+1 < len(l) && l[i+1] == '|' {
			i++
		} else if l[i] == '|' {
			out = append(out, l[from:i])
			from = i + 1
		}
	}
	out = append(out, l[from:])
	for len(out) > 0 && out[0] == "" {
		out = out[1:]
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	for i := range out {
		out[i] = strings.TrimSpace(out[i])
	}
	return out
}

func isRow(l string) bool { return strings.HasPrefix(strings.TrimSpace(l), "|") }

// briefTable reads the first table with a Brief and a Status column. One unreadable row does not
// hide the rest: it is reported and skipped.
func briefTable(body string) (rows []row, bad []string) {
	lines := strings.Split(body, "\n")
	for i, l := range lines {
		if !isRow(l) {
			continue
		}
		col := map[string]int{}
		head := cells(l)
		for j, c := range head {
			col[strings.ToLower(c)] = j
		}
		if _, ok := col["brief"]; !ok {
			continue
		}
		if _, ok := col["status"]; !ok {
			continue
		}
		for _, need := range []string{"#", "wave", "verified", "reviewed"} {
			if _, ok := col[need]; !ok {
				bad = append(bad, fmt.Sprintf("the brief table has no %q column", need))
			}
		}
		if bad != nil {
			return nil, bad
		}
		for _, l := range lines[min(i+2, len(lines)):] {
			if !isRow(l) {
				break
			}
			c := cells(l)
			if len(c) != len(head) {
				bad = append(bad, fmt.Sprintf("a table row has %d cells, the header has %d: %.80q", len(c), len(head), l))
				continue
			}
			r := row{num: c[col["#"]], cell: c[col["brief"]], status: strings.ToLower(c[col["status"]]),
				verified: unmark(c[col["verified"]]), reviewed: unmark(c[col["reviewed"]])}
			r.title = unlink(r.cell)
			if j, ok := col["effort"]; ok {
				r.effort = c[j]
			}
			var err error
			if r.wave, err = strconv.Atoi(c[col["wave"]]); err != nil {
				bad = append(bad, fmt.Sprintf("row %s: wave %q is not a whole number", r.num, c[col["wave"]]))
			}
			rows = append(rows, r)
		}
		return rows, bad
	}
	return nil, nil
}

// unmark turns the dashes people type for "nothing here" into "".
func unmark(s string) string {
	if s == "—" || s == "-" || s == "–" {
		return ""
	}
	return s
}

// unlink returns the text of the first markdown link in a cell, or the cell.
func unlink(s string) string {
	for from := 0; ; {
		j := strings.Index(s[from:], "](")
		if j < 0 {
			return s
		}
		j += from
		open, ok := match(s, j-1, -1, ']', '[')
		if _, end := match(s, j+2, 1, '(', ')'); ok && end {
			return s[open+1 : j]
		}
		from = j + 2
	}
}

// match walks from i by step to the bracket that closes the one already open.
func match(s string, i, step int, deeper, closer byte) (int, bool) {
	for depth := 0; i >= 0 && i < len(s); i += step {
		switch s[i] {
		case deeper:
			depth++
		case closer:
			if depth == 0 {
				return i, true
			}
			depth--
		}
	}
	return 0, false
}
