package fact

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// IsRow: the line belongs to a table.
func IsRow(l string) bool { return strings.HasPrefix(strings.TrimSpace(l), "|") }

// Cells are the texts of a table line. `\|` is content and stays escaped.
func Cells(l string) []string { return CellTexts(l, CellsAt(l)) }

// CellTexts are the texts that stand at these places of the line.
func CellTexts(l string, at [][2]int) []string {
	out := make([]string, len(at))
	for i, c := range at {
		out[i] = strings.TrimSpace(l[c[0]:c[1]])
	}
	return out
}

// CellsAt is where each cell of a table line stands, spaces and all.
func CellsAt(l string) [][2]int {
	out := make([][2]int, 0, 8)
	from := len(l) - len(strings.TrimLeft(l, " \t"))
	if from < len(l) && l[from] == '|' {
		from++
	}
	for i := from; i < len(l); i++ {
		if l[i] == '\\' && i+1 < len(l) && l[i+1] == '|' {
			i++
		} else if l[i] == '|' {
			out = append(out, [2]int{from, i})
			from = i + 1
		}
	}
	if strings.TrimSpace(l[from:]) != "" {
		out = append(out, [2]int{from, len(l)})
	}
	return out
}

// CheckOf is the check of that id, or nil.
func CheckOf(checks []Check, id string) *Check {
	if i := slices.IndexFunc(checks, func(c Check) bool { return c.ID == id }); i >= 0 {
		return &checks[i]
	}
	return nil
}

// HasWord finds w in text where no letter, digit or underscore stands next to it.
func HasWord(text, w string) bool {
	in := func(c byte) bool {
		return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
	}
	for at := 0; ; at++ {
		i := strings.Index(text[at:], w)
		if i < 0 {
			return false
		}
		at += i
		if end := at + len(w); (at == 0 || !in(text[at-1])) && (end == len(text) || !in(text[end])) {
			return true
		}
	}
}

// Age is a waiting time in its short form.
func Age(d time.Duration) string {
	switch {
	case d < time.Hour:
		return "<1h"
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}
