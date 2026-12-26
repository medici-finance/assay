package board

import (
	"fmt"
	"strings"
)

// md writes markdown. Every block is followed by exactly one blank line.
type md struct{ strings.Builder }

func (w *md) put(format string, a ...any) { fmt.Fprintf(&w.Builder, format, a...) }

func (w *md) line(format string, a ...any) { w.put(format+"\n\n", a...) }

func (w *md) heading(level int, format string, a ...any) {
	w.line(strings.Repeat("#", level)+" "+format, a...)
}

// note is a warning a reader must not miss.
func (w *md) note(format string, a ...any) { w.line("> "+format, a...) }

func (w *md) list(items []string) {
	if len(items) == 0 {
		w.line("_none_")
		return
	}
	for _, i := range items {
		w.put("- %s\n", i)
	}
	w.WriteString("\n")
}

// column is one column of a table over T.
type column[T any] struct {
	name string
	cell func(T) string
}

func table[T any](w *md, cols []column[T], rows []T) {
	if len(rows) == 0 {
		w.line("_None._")
		return
	}
	rule := "|"
	w.WriteString("|")
	for _, c := range cols {
		w.put(" %s |", c.name)
		rule += "---|"
	}
	w.WriteString("\n" + rule + "\n")
	for _, r := range rows {
		w.WriteString("|")
		for _, c := range cols {
			w.put(" %s |", cell(c.cell(r)))
		}
		w.WriteString("\n")
	}
	w.WriteString("\n")
}

var cellEscapes = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ", `\|`, `\|`, "|", `\|`)

func cell(s string) string {
	if s == "" {
		return "—"
	}
	return cellEscapes.Replace(s)
}
