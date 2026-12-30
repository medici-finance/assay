package legacy

import (
	"errors"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
)

// DocState is the first word after "**Status:**" in a document's header, in lower case. Closing
// punctuation goes; a doubt such as "approved?" stays.
func DocState(body string) string {
	word, _, _ := strings.Cut(DocHeader(body, "**Status:**"), " ")
	return strings.ToLower(strings.TrimRight(word, ".,;:"))
}

// DocHeader is what follows a label in a document's header, the part above its first section.
func DocHeader(body, label string) string {
	if !strings.Contains(body, label) {
		return ""
	}
	lines := strings.Split(body, "\n")
	for i, l := range lines {
		if n, _ := heading(l); n == 2 {
			lines = lines[:i]
			break
		}
	}
	for _, l := range mask(lines) {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(l), label); ok {
			return strings.TrimSpace(rest)
		}
	}
	return ""
}

// Drills counts the rows under "## Drill rows" and those whose Evidence cell is empty. A row
// whose evidence cannot be told apart counts as undrilled, and err says why.
func Drills(body string) (total, undrilled int, err error) {
	lines := strings.Split(body, "\n")
	from, to, ok := section(lines, func(t string) bool { return strings.EqualFold(t, "Drill rows") })
	if !ok {
		return 0, 0, nil
	}
	lines = mask(lines[from:to])
	for i := 0; i < len(lines); {
		if !fact.IsRow(lines[i]) {
			i++
			continue
		}
		t, ok := readTable(lines, i)
		if !ok {
			total, undrilled = total+1, undrilled+1
			err = errors.Join(err, errors.New("a drill table has no header"))
			for i < len(lines) && fact.IsRow(lines[i]) {
				i++
			}
			continue
		}
		at := t.col("evidence")
		if at < 0 {
			err = errors.Join(err, errors.New("a drill table has no Evidence column"))
		}
		for _, r := range t.rows {
			total++
			wide := len(r.cells) > len(t.head)
			if wide {
				err = errors.Join(err, errors.New("a drill row has more cells than its header"))
			}
			if wide || blank(r.at(at)) {
				undrilled++
			}
		}
		i = t.to
	}
	return total, undrilled, err
}

// DrillRows reads the drill rows that Drills counts: one map a row, keyed by column name.
func DrillRows(body string) (out []map[string]string) {
	lines := strings.Split(body, "\n")
	from, to, ok := section(lines, func(h string) bool { return strings.EqualFold(h, "Drill rows") })
	if !ok {
		return nil
	}
	lines = mask(lines[from:to])
	for i := 0; i < len(lines); i++ {
		t, ok := readTable(lines, i)
		if !ok {
			continue
		}
		i = t.to - 1
		if t.col("evidence") < 0 {
			continue
		}
		for _, r := range t.rows {
			m := map[string]string{}
			for j, h := range t.head {
				m[h] = unescape(r.at(j))
			}
			out = append(out, m)
		}
	}
	return out
}
