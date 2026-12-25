package legacy

import (
	"regexp"
	"slices"
	"strings"
)

// table is one markdown table inside a section. Line numbers index the section.
type table struct {
	head     []string // lower case, no emphasis, no parenthetical
	from, to int      // [from, to) covers header, separator and rows
	rows     []row
}

type row struct {
	line  int
	cells []string
}

// Cells cuts a table line into trimmed cells. `\|` is content, never a delimiter.
func Cells(line string) []string { return texts(line, bounds(line)) }

// bounds is where each cell stands in the line, before trimming.
func bounds(line string) (out [][2]int) {
	out = make([][2]int, 0, 8)
	from := len(line) - len(strings.TrimLeft(line, " \t"))
	if from < len(line) && line[from] == '|' {
		from++
	}
	for i := from; i < len(line); i++ {
		switch line[i] {
		case '\\':
			if i+1 < len(line) && line[i+1] == '|' {
				i++
			}
		case '|':
			out = append(out, [2]int{from, i})
			from = i + 1
		}
	}
	if strings.TrimSpace(line[from:]) != "" {
		out = append(out, [2]int{from, len(line)})
	}
	return out
}

func texts(line string, at [][2]int) []string {
	out := make([]string, len(at))
	for i, c := range at {
		out[i] = strings.TrimSpace(line[c[0]:c[1]])
	}
	return out
}

var markRe = regexp.MustCompile("`cmd:[ \t]*")

// SameRow reports that two lines of a Verify table ask the same thing in another layout: a mark
// for the command, empty cells, and a class that only one of them states or that stands in another
// column do not count. stated says that only is has a class.
func SameRow(was, is string) (same, stated bool) {
	read := func(line string) (cells []string, class string) {
		for i, c := range Cells(line) {
			words := strings.Fields(strings.ToLower(strings.Trim(c, "`*_ ")))
			known := i > 0 && len(words) > 0 && (classes[words[0]] != "" || words[0][0] == '+')
			for j, w := range words {
				known = known && (j == 0 && w[0] != '+' || slices.Contains(Obligations(), strings.TrimPrefix(w, "+")))
			}
			switch {
			case known && class == "":
				class = strings.Join(words, " ")
			case !blank(c):
				cells = append(cells, markRe.ReplaceAllString(c, "`"))
			}
		}
		return cells, class
	}
	a, from := read(was)
	b, to := read(is)
	return len(a) > 1 && slices.Equal(a, b) && (from == to || from == "" || to == ""), from == "" && to != ""
}

func isTableLine(l string) bool { return strings.HasPrefix(strings.TrimSpace(l), "|") }

func isSeparator(l string) bool {
	l = strings.TrimSpace(l)
	return strings.HasPrefix(l, "|") && strings.Contains(l, "-") && strings.Trim(l, "|:- \t") == ""
}

// readTable reads the table whose header is lines[at]; ok is false when no separator follows.
func readTable(lines []string, at int) (t table, ok bool) {
	if at+1 >= len(lines) || !isTableLine(lines[at]) || !isSeparator(lines[at+1]) {
		return t, false
	}
	for _, c := range Cells(lines[at]) {
		t.head = append(t.head, headName(c))
	}
	t.from, t.to = at, at+2
	for ; t.to < len(lines) && isTableLine(lines[t.to]); t.to++ {
		if isSeparator(lines[t.to]) {
			continue
		}
		if t.to+1 < len(lines) && isSeparator(lines[t.to+1]) {
			break // the header of the next table, with no line between
		}
		at := bounds(lines[t.to])
		if len(at) > len(t.head) {
			at = rejoin(lines[t.to], at, len(t.head))
		}
		cells := texts(lines[t.to], at)
		if strings.Join(cells, "") != "" {
			t.rows = append(t.rows, row{t.to, cells})
		}
	}
	return t, true
}

// rejoin undoes an unescaped pipe inside a code span: cells are merged, bytes and all, while
// a backtick stays open. When that does not give the header's width the row keeps its raw
// cells, and its reader reports it.
func rejoin(line string, at [][2]int, width int) [][2]int {
	var out [][2]int
	open := false
	for _, c := range at {
		if open {
			out[len(out)-1][1] = c[1]
		} else {
			out = append(out, c)
		}
		if strings.Count(line[c[0]:c[1]], "`")%2 == 1 {
			open = !open
		}
	}
	if len(out) == width {
		return out
	}
	return at
}

func headName(c string) string {
	c = strings.ToLower(strings.Trim(c, "*_` "))
	if i := strings.IndexByte(c, '('); i > 0 {
		c = c[:i]
	}
	return strings.TrimSpace(c)
}

// col is the first column with one of the names, or -1.
func (t table) col(names ...string) int {
	for _, n := range names {
		for i, h := range t.head {
			if h == n {
				return i
			}
		}
	}
	return -1
}

func (r row) at(i int) string {
	if i < 0 || i >= len(r.cells) {
		return ""
	}
	return r.cells[i]
}

// heading reads an ATX heading; level 0 is not one.
func heading(line string) (level int, text string) {
	t := strings.TrimSpace(line)
	rest := strings.TrimLeft(t, "#")
	n := len(t) - len(rest)
	if n < 1 || n > 6 || rest != "" && rest[0] != ' ' && rest[0] != '\t' {
		return 0, ""
	}
	return n, strings.TrimSpace(rest)
}

// section returns the line range under the first level-2 heading match accepts.
func section(lines []string, match func(string) bool) (from, to int, ok bool) {
	for i, l := range lines {
		if !strings.HasPrefix(strings.TrimLeft(l, " \t"), "##") {
			continue
		}
		n, t := heading(l)
		if n != 2 {
			continue
		}
		if ok {
			return from, i, true
		}
		if match(t) {
			from, ok = i+1, true
		}
	}
	return from, len(lines), ok
}

func isVerify(t string) bool {
	return len(t) >= 6 && strings.EqualFold(t[:6], "verify") && (len(t) == 6 || t[6] == ' ')
}

func isEvidence(t string) bool { return t == "Evidence" }

// mask blanks HTML comments and fenced blocks, keeping every line in place, so
// what a page does not show as text is never read as a fact.
func mask(lines []string) []string {
	out, _ := masked(lines)
	return out
}

// masked also names a comment or fence that nothing closes: it hides the rest of the section.
func masked(lines []string) (out []string, open string) {
	out = make([]string, len(lines))
	comment, fence := false, ""
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if !comment && (strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~")) {
			if fence == "" {
				fence = t[:3]
			} else if strings.HasPrefix(t, fence) {
				fence = ""
			}
			continue
		}
		if fence != "" {
			continue
		}
		if !comment && !strings.Contains(l, "<!--") {
			out[i] = l
			continue
		}
		var b strings.Builder
		ticks := 0 // backticks passed on this line; odd means a code span is open
		for l != "" {
			if comment {
				j := strings.Index(l, "-->")
				if j < 0 {
					break
				}
				l, comment = l[j+3:], false
				continue
			}
			j := strings.Index(l, "<!--")
			if j < 0 {
				b.WriteString(l)
				break
			}
			if ticks += strings.Count(l[:j], "`"); ticks%2 == 1 && strings.Contains(l[j:], "`") {
				b.WriteString(l[:j+4])
				l = l[j+4:]
				continue
			}
			b.WriteString(l[:j])
			l, comment = l[j+4:], true
		}
		out[i] = b.String()
	}
	if comment {
		return out, "<!--"
	}
	return out, fence
}

// span is one inline code span.
type span struct {
	text     string
	from, to int // of the whole span in the cell, fences included
}

func spans(cell string) (out []span) {
	for i := 0; i < len(cell); {
		if cell[i] != '`' {
			i++
			continue
		}
		n := 1
		for i+n < len(cell) && cell[i+n] == '`' {
			n++
		}
		j := strings.Index(cell[i+n:], cell[i:i+n])
		if j < 0 {
			return out
		}
		out = append(out, span{strings.TrimSpace(cell[i+n : i+n+j]), i, i + n + j + n})
		i += n + j + n
	}
	return out
}

// unquoted blanks code spans, keeping offsets.
func unquoted(cell string) string {
	if !strings.Contains(cell, "`") {
		return cell
	}
	b := []byte(cell)
	for _, s := range spans(cell) {
		for i := s.from; i < s.to; i++ {
			b[i] = ' '
		}
	}
	return string(b)
}

func unescape(s string) string { return strings.ReplaceAll(s, `\|`, "|") }

func blank(s string) bool { return strings.Trim(s, " -–—*_`") == "" }

// leadWord is the first word of a cell under any emphasis, in lower case, and
// whether it stands inside a code span.
func leadWord(cell string) (word string, quoted bool) {
	t := strings.TrimLeft(cell, " *_`")
	quoted = strings.Contains(cell[:len(cell)-len(t)], "`")
	end := 0
	for end < len(t) && (t[end] >= 'a' && t[end] <= 'z' || t[end] >= 'A' && t[end] <= 'Z' || t[end] == '-') {
		end++
	}
	if end < len(t) && (t[end] == '/' || t[end] >= '0' && t[end] <= '9' || t[end] == '=') {
		return "", quoted
	}
	return strings.ToLower(strings.TrimRight(t[:end], "-")), quoted
}

func isHex(s string, min, max int) bool {
	if len(s) < min || len(s) > max {
		return false
	}
	for i := 0; i < len(s); i++ {
		if c := s[i]; (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return false
		}
	}
	return true
}

// field returns the value of the first `key=value` word.
func field(s, key string) string {
	for i := 0; ; {
		j := strings.Index(s[i:], key+"=")
		if j < 0 {
			return ""
		}
		at := i + j
		if at == 0 || strings.IndexByte(" \t(`*", s[at-1]) >= 0 {
			v := s[at+len(key)+1:]
			if k := strings.IndexAny(v, " \t),;`*"); k >= 0 {
				v = v[:k]
			}
			return v
		}
		i = at + 1
	}
}
