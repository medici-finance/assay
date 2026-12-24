package main

import (
	"strings"
)

const blockedOnHuman = "BLOCKED-ON-HUMAN"

func fenced(line string) bool { return strings.HasPrefix(strings.TrimSpace(line), "```") }

func hasFence(body string) bool {
	for line := range strings.SplitSeq(body, "\n") {
		if fenced(line) {
			return true
		}
	}
	return false
}

// hasEvidence finds a fenced block somewhere below a heading that starts with "evidence".
func hasEvidence(body string) bool {
	seen := false
	for line := range strings.SplitSeq(body, "\n") {
		t := strings.TrimSpace(line)
		if title := strings.TrimLeft(t, "#"); title != t && strings.HasPrefix(strings.ToLower(strings.TrimSpace(title)), "evidence") {
			seen = true
		} else if seen && fenced(line) {
			return true
		}
	}
	return false
}

// handsOff reports a filing that hands the human an act: by its label, or by how its first line opens.
func (r *request) handsOff() bool {
	first := strings.TrimLeft(firstLine(r.text), "#*_> \t")
	return has(r.labels, humanOnly) || len(first) >= len(blockedOnHuman) && strings.EqualFold(first[:len(blockedOnHuman)], blockedOnHuman)
}

func firstLine(body string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(body), "\n")
	return strings.TrimSpace(line)
}

// indent measures leading blanks in columns, with tab stops at every fourth.
func indent(line string) (col int, rest string) {
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case ' ':
			col++
		case '\t':
			col += 4 - col%4
		default:
			return col, line[i:]
		}
	}
	return col, ""
}

// fence is the run of at least three backticks or tildes that s starts with, or "".
func fence(s string) string {
	if s == "" || s[0] != '`' && s[0] != '~' {
		return ""
	}
	if run := s[:len(s)-len(strings.TrimLeft(s, s[:1]))]; len(run) >= 3 {
		return run
	}
	return ""
}

// closes reports a line that ends the block opened with fence open.
func closes(line, open string) bool {
	run := fence(line)
	return run != "" && run[0] == open[0] && len(run) >= len(open) && strings.TrimSpace(line[len(run):]) == ""
}

// listItem reads a list marker at column col: where the item's content starts, and that content.
func listItem(s string, col int) (content int, rest string, ok bool) {
	n := 0
	if s != "" && strings.IndexByte("-*+", s[0]) >= 0 {
		n = 1
	} else {
		for n < len(s) && n < 9 && s[n] >= '0' && s[n] <= '9' {
			n++
		}
		if n == 0 || n == len(s) || s[n] != '.' && s[n] != ')' {
			return 0, "", false
		}
		n++
	}
	if n == len(s) {
		return col + n + 1, "", true
	}
	if s[n] != ' ' && s[n] != '\t' {
		return 0, "", false
	}
	if gap, after := indent(s[n:]); after != "" && gap <= 4 {
		return col + n + gap, after, true
	}
	return col + n + 1, s[n+1:], true
}

// hasActBlock finds a closed, non-empty block marked sh or url, as Markdown shows it: a fence indented by four columns
// or more is no fence, counted from the list item it stands in.
func hasActBlock(body string) bool {
	var (
		open               string // the fence of the block we are in
		act, content       bool
		base               int   // the column of the list item that holds the block
		items              []int // content columns of the open list items
		afterBlank, inList = true, 0
	)
	for line := range strings.SplitSeq(body, "\n") {
		col, rest := indent(line)
		t := strings.TrimSpace(rest)
		if open != "" {
			if closes(t, open) && col-base <= 3 {
				if act && content {
					return true
				}
				open, afterBlank = "", false
			} else if t != "" {
				content = true
			}
			continue
		}
		if t == "" {
			afterBlank = true
			continue
		}
		_, _, marker := listItem(rest, col)
		for len(items) > 0 && col < items[len(items)-1] && (afterBlank || marker || fence(t) != "") {
			items = items[:len(items)-1]
		}
		afterBlank, inList = false, 0
		if len(items) > 0 {
			inList = items[len(items)-1]
		}
		for col-inList <= 3 {
			at, inner, ok := listItem(rest, col)
			if !ok {
				break
			}
			items = append(items, at)
			gap, r := indent(inner)
			col, rest, inList = at+gap, r, at
		}
		t = strings.TrimSpace(rest)
		run := fence(t)
		if run == "" || col-inList > 3 {
			continue
		}
		info := strings.Fields(t[len(run):])
		open, base, content = run, inList, false
		act = len(info) > 0 && (strings.EqualFold(info[0], "sh") || strings.EqualFold(info[0], "url"))
	}
	return false
}
