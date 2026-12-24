// Package evidence reads and writes the parts of a stream that a verifier run lands: the Evidence section of a brief,
// whose rows name who ran them, and the briefs table of the stream's index.
package evidence

import (
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	tableBegin = "<!-- statusgen:briefs:begin -->"
	tableEnd   = "<!-- statusgen:briefs:end -->"
	Region     = tableBegin + " / " + tableEnd
)

// The cells a landing may change in a row; the others are written with the brief.
var lifecycle = []string{"Status", "Verified", "Reviewed"}

// span is a cell's place in its line.
type span [2]int

func (s span) of(line string) string { return line[s[0]:s[1]] }

func (s span) text(line string) string { return strings.TrimSpace(s.of(line)) }

// cells splits a line at its unescaped pipes, without the empty edges.
func cells(line string) []span {
	var out []span
	from := 0
	for i := 0; i < len(line); i++ {
		if line[i] == '\\' && i+1 < len(line) && line[i+1] == '|' {
			i++
		} else if line[i] == '|' {
			out = append(out, span{from, i})
			from = i + 1
		}
	}
	out = append(out, span{from, len(line)})
	if out[0].text(line) == "" {
		out = out[1:]
	}
	if n := len(out); n > 0 && out[n-1].text(line) == "" {
		out = out[:n-1]
	}
	return out
}

func texts(line string) []string {
	var out []string
	for _, c := range cells(line) {
		out = append(out, c.text(line))
	}
	return out
}

// Briefs is the generated table of a stream's index.
type Briefs struct {
	lines        []string
	rows         map[string]int // line by brief number
	dups, header []string
}

func rowKey(line string) string {
	rest, ok := strings.CutPrefix(strings.TrimSpace(line), "|")
	key, _, _ := strings.Cut(rest, "|")
	if key = strings.TrimSpace(key); !ok || key == "#" || strings.HasPrefix(key, "---") {
		return ""
	}
	return key
}

// ReadBriefs reads the table between its marker lines. marked reports any marker, ok a whole region.
func ReadBriefs(content []byte) (t Briefs, marked, ok bool) {
	s := string(content)
	t = Briefs{lines: strings.Split(s, "\n"), rows: map[string]int{}}
	begin, end := strings.Index(s, tableBegin), strings.Index(s, tableEnd)
	marked = begin >= 0 || end >= 0
	if begin < 0 || end < begin+len(tableBegin) {
		return t, marked, false
	}
	first, last := strings.Count(s[:begin], "\n"), strings.Count(s[:end], "\n")
	if first == last || strings.TrimSpace(t.lines[first]) != tableBegin || strings.TrimSpace(t.lines[last]) != tableEnd {
		return t, marked, false
	}
	for i := first + 1; i < last; i++ {
		line := t.lines[i]
		if t.header == nil && strings.HasPrefix(strings.TrimSpace(line), "|") {
			if names := texts(line); len(names) > 0 && names[0] == "#" {
				t.header = names
				continue
			}
		}
		if key := rowKey(line); key != "" {
			if _, twice := t.rows[key]; twice && !slices.Contains(t.dups, key) {
				t.dups = append(t.dups, key)
			}
			t.rows[key] = i
		}
	}
	slices.Sort(t.dups)
	return t, marked, true
}

// RebaseRows takes the remote index and puts into the named rows the lifecycle cells of the local one. stale lists the
// other rows that differ, restated the named rows whose other cells do; neither is written.
func RebaseRows(remote, local []byte, rows []string) (out []byte, stale, restated []string, err error) {
	refuse := func(format string, a ...any) ([]byte, []string, []string, error) {
		return nil, nil, nil, kit.Refusedf("refused: "+format, a...)
	}
	theirs, _, ok := ReadBriefs(remote)
	if !ok {
		return refuse("remote content does not carry a complete " + Region + " region — cannot row-scope this landing")
	}
	ours, _, _ := ReadBriefs(local)
	if len(theirs.dups) > 0 {
		return refuse("the remote table carries row key(s) %s more than once — which row a --row names is ambiguous; fix the table first",
			strings.Join(theirs.dups, ", "))
	}
	if len(ours.dups) > 0 {
		return refuse("the local file's table carries row key(s) %s more than once — which line to land is ambiguous", strings.Join(ours.dups, ", "))
	}
	var changing []int
	for _, name := range lifecycle {
		at := slices.Index(theirs.header, name)
		if at < 0 {
			return refuse("the remote table's header does not name the %s columns — cannot row-scope this landing", strings.Join(lifecycle, " / "))
		}
		changing = append(changing, at)
	}
	var named []string
	for _, r := range rows {
		if r = strings.TrimSpace(r); r == "" || slices.Contains(named, r) {
			continue
		}
		named = append(named, r)
		if _, ok := theirs.rows[r]; !ok {
			return refuse("--row %s names a row absent from the remote table — the table changed under this landing; re-fetch and retry", r)
		}
		if _, ok := ours.rows[r]; !ok {
			return refuse("--row %s names a row absent from the local file being landed", r)
		}
	}
	slices.Sort(named)
	slices.Sort(changing)
	lines := slices.Clone(theirs.lines)
	for _, r := range named {
		old, mine := theirs.lines[theirs.rows[r]], ours.lines[ours.rows[r]]
		if i := strings.IndexByte(mine, '\r'); i >= 0 && i != len(mine)-1 {
			return refuse("--row %s: the local line carries a carriage return mid-line — it would render as more than one row", r)
		}
		was, now := cells(old), cells(mine)
		if len(was) != len(theirs.header) {
			return refuse("--row %s: the remote row has %d cells, the header %d — cannot locate its lifecycle cells", r, len(was), len(theirs.header))
		}
		if len(now) != len(theirs.header) {
			return refuse("--row %s: the local row has %d cells, the header %d — a malformed row would lose its lifecycle cells on the next regen",
				r, len(now), len(theirs.header))
		}
		line, differs := old, false
		for i := len(was) - 1; i >= 0; i-- {
			if slices.Contains(changing, i) {
				line = line[:was[i][0]] + now[i].of(mine) + line[was[i][1]:]
			} else if was[i].text(old) != now[i].text(mine) {
				differs = true
			}
		}
		if differs {
			restated = append(restated, r)
		}
		lines[theirs.rows[r]] = line
	}
	for key, at := range theirs.rows {
		if i, both := ours.rows[key]; both && !slices.Contains(named, key) && ours.lines[i] != theirs.lines[at] {
			stale = append(stale, key)
		}
	}
	slices.Sort(stale)
	return []byte(strings.Join(lines, "\n")), stale, restated, nil
}

// OtherRows lists the rows, without the named ones, in which two tables differ.
func OtherRows(a, b Briefs, named []string) (out []string) {
	line := func(t Briefs, key string) (string, bool) {
		i, ok := t.rows[key]
		if !ok {
			return "", false
		}
		return t.lines[i], true
	}
	for _, t := range []Briefs{a, b} {
		for key := range t.rows {
			was, before := line(a, key)
			now, after := line(b, key)
			if (before != after || was != now) && !slices.Contains(named, key) && !slices.Contains(out, key) {
				out = append(out, key)
			}
		}
	}
	slices.Sort(out)
	return out
}
