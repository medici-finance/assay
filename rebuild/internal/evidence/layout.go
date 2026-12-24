package evidence

import (
	"fmt"
	"html"
	"regexp"
	"slices"
	"strings"
)

// Where the lint and a Markdown renderer can disagree about which lines are Evidence rows, and under which header.

var (
	rawTable      = regexp.MustCompile(`(?i)<\s*/?\s*(?:table|thead|tbody|tfoot|tr|td|th|h[1-6])\b`)
	delimiterCell = regexp.MustCompile(`^:?-+:?$`)
	atxHeading    = regexp.MustCompile(`^#{1,6}(?:[ \t]+(.*?))?(?:[ \t]+#+)?[ \t]*$`)
	underline     = regexp.MustCompile(`^ {0,3}(?:=+|-+)[ \t]*$`)
	htmlHeading   = regexp.MustCompile(`(?i)<h([1-6])\b[^>]*>(.*)`)
)

const rawTableWhy = "it holds a raw HTML table or heading tag, which a renderer shows as a table or heading the lint never reads"

// fence follows code fences; in reports a line that belongs to one.
type fence string

func (f *fence) in(line string) bool {
	t := strings.TrimLeft(line, " ")
	if len(line)-len(t) <= 3 && (strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~")) {
		mark := t[:len(t)-len(strings.TrimLeft(t, t[:1]))]
		if *f == "" {
			*f = fence(mark)
			return true
		}
		if mark[0] == (*f)[0] && len(mark) >= len(*f) && strings.Trim(strings.TrimSpace(line), mark[:1]) == "" {
			*f = ""
			return true
		}
	}
	return *f != ""
}

type heading struct {
	line, level int
	text        string
}

func headings(lines []string) (out []heading) {
	from, _ := bodyStart(lines)
	var at []int
	var pieces []string // a lone carriage return also ends a line
	for i := from; i < len(lines); i++ {
		for _, p := range strings.Split(lines[i], "\r") {
			at, pieces = append(at, i), append(pieces, p)
		}
	}
	var code fence
	for k, p := range pieces {
		if code.in(p) || strings.HasPrefix(p, "    ") || strings.HasPrefix(p, "\t") {
			continue
		}
		t := strings.TrimSpace(p)
		if m := atxHeading.FindStringSubmatch(t); m != nil {
			out = append(out, heading{at[k], len(t) - len(strings.TrimLeft(t, "#")), m[1]})
		} else if m := htmlHeading.FindStringSubmatch(t); m != nil {
			out = append(out, heading{at[k], int(m[1][0] - '0'), m[2]})
		} else if k+1 < len(pieces) && t != "" && underline.MatchString(pieces[k+1]) {
			level := 2
			if strings.Contains(pieces[k+1], "=") {
				level = 1
			}
			out = append(out, heading{at[k], level, t})
		}
	}
	return out
}

func (h heading) showsEvidence() bool {
	for _, c := range withoutComments(h.text) {
		for _, l := range linkReadings(c) {
			if letters(html.UnescapeString(htmlTag.ReplaceAllString(l, ""))) == "evidence" {
				return true
			}
		}
	}
	return false
}

// unread lists the headings, one per line, that show as Evidence besides the one the lint reads.
func unread(lines []string) (out []heading) {
	read := -1
	if start, _, ok := section(lines); ok {
		read = start - 1
	}
	for _, h := range headings(lines) {
		if h.line != read && (len(out) == 0 || out[len(out)-1].line != h.line) && h.showsEvidence() {
			out = append(out, h)
		}
	}
	return out
}

func (s *stamping) checkHeadings() error {
	if _, closed := bodyStart(s.lines); !closed && slices.ContainsFunc(s.lines, func(l string) bool { return strings.TrimSpace(l) == title }) {
		return refuse("the landed brief opens a frontmatter block that never closes, so the lint cannot read its Evidence section and this " +
			"tool cannot check or stamp an on-behalf-of principal in it — nothing was written. Close the frontmatter with a `---` line and " +
			"land again")
	}
	if h, under, ok := s.addsUnread(); ok {
		where := ""
		if under != h {
			where = fmt.Sprintf(" (the landing adds line %d under it)", under+1)
		}
		return refuse("line %d of the landed brief is a heading a renderer shows as Evidence%s, but the lint reads only the first `## Evidence` "+
			"section, so rows under that heading would show as Evidence and never be checked or stamped — nothing was written. Land every row "+
			"in that one section, under no second Evidence heading: %q", h+1, where, strings.TrimSpace(s.lines[h]))
	}
	for _, h := range headings(s.lines) {
		text := html.UnescapeString(h.text)
		if i := strings.IndexFunc(text, foreignLetter); i >= 0 && !s.onBranch[s.lines[h.line]] {
			return refuse("line %d of the landed brief is a heading holding the non-ASCII letter or mark U+%04X, which can show as an ASCII "+
				"one, so a reader can see a heading the lint and this tool read as other text — nothing was written. Land the heading in ASCII "+
				"letters: %q", h.line+1, []rune(text[i:])[0], strings.TrimSpace(s.lines[h.line]))
		}
	}
	return nil
}

// addsUnread finds a second Evidence heading that the landing adds, or adds a line under.
func (s *stamping) addsUnread() (at, under int, ok bool) {
	left := map[string]int{}
	for _, h := range unread(s.base) {
		left[s.base[h.line]]++
	}
	start, end, _ := section(s.lines)
	all := headings(s.lines)
	for _, h := range unread(s.lines) {
		line := s.lines[h.line]
		if left[line]--; left[line] < 0 || !s.onBranch[line] {
			return h.line, h.line, true
		}
		stop := len(s.lines)
		if n := slices.IndexFunc(all, func(n heading) bool { return n.line > h.line && n.level <= h.level }); n >= 0 {
			stop = all[n].line
		}
		for j := h.line + 1; j < stop; j++ {
			if (j < start || j >= end) && strings.TrimSpace(s.lines[j]) != "" && !s.onBranch[s.lines[j]] {
				return h.line, j, true
			}
		}
	}
	return 0, 0, false
}

func (s *stamping) checkOutside() error {
	from, _ := bodyStart(s.lines)
	var code fence
	for i := from; i < len(s.lines); i++ {
		line := s.lines[i]
		if code.in(line) || i >= s.start-1 && i < s.end || s.onBranch[line] {
			continue
		}
		if why := outsideProblem(line); why != "" {
			return refuse("the added line %d is outside the Evidence section the lint reads (%s), so it would never be checked or stamped — "+
				"nothing was written. Land every row in the one `## Evidence` section: %s", i+1, why, strings.TrimSpace(line))
		}
	}
	return nil
}

func outsideProblem(line string) string {
	other := line // an escaped backtick opens no code span, but the short pattern would take it
	if !strings.Contains(line, `\`) {
		other = shortCode.ReplaceAllString(line, "")
	}
	if rawTable.MatchString(other) || rawTable.MatchString(without(line, codeSpans(line))) {
		return rawTableWhy
	}
	t := strings.TrimSpace(line)
	if hasPipe(t) && slices.ContainsFunc(cells(t), func(c span) bool { return showsApp(c.of(t)) }) {
		return "it shows an App-run Runner cell in a table row, and the lint reads Evidence only in the first `## Evidence` section"
	}
	return ""
}

func hasPipe(s string) bool { return len(cells("x"+s+"x")) > 1 }

func columnNames(line string) []string {
	out := []string{}
	for _, c := range cells(line) {
		out = append(out, strings.ToLower(c.text(line)))
	}
	return out
}

// endsTable reports a line that a table cannot run past.
func endsTable(t string) bool {
	return t == "" || strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") || strings.HasPrefix(t, ">") || atxHeading.MatchString(t)
}

// tableAdds reports a new line between at and the end of the table there.
func (s *stamping) tableAdds(view []string, at, offset int) bool {
	for j := at; j < len(view); j++ {
		if endsTable(strings.TrimSpace(view[j])) {
			return false
		}
		if !s.onBranchHere[s.lines[offset+j]] {
			return true
		}
	}
	return false
}

// checkRendered finds rows that a renderer shows and the lint does not read, or reads without their header.
func (s *stamping) checkRendered() error {
	fail := func(i int, why string) error {
		return refuse("the added Evidence line %d is one this tool cannot read the way the lint does (%s) — nothing was written. Begin every "+
			"table row with `|`, and put a blank line between a table and any other line: %s", i+1, why, strings.TrimSpace(s.lines[i]))
	}
	inTable, lost := false, false // lost: a line without a leading | made the lint drop the header
	var header []string
	for i := s.start; i < s.end; i++ {
		t := strings.TrimSpace(s.lines[i])
		if endsTable(t) {
			inTable, lost = false, false
			continue
		}
		next, piped := "", hasPipe(t)
		if i+1 < s.end {
			next = strings.TrimSpace(s.lines[i+1])
		}
		if !inTable {
			if !piped || !strings.Contains(next, "-") || !separator.MatchString(next) {
				continue
			}
			inTable, lost, header = true, false, columnNames(t)
		}
		added := !s.onBranchHere[s.lines[i]]
		if !strings.HasPrefix(t, "|") {
			if added && piped {
				return fail(i, "a renderer reads it as a table row, but it does not begin with `|`, so the lint never reads it")
			}
			lost = true
			continue
		}
		if lost && isSeparator(next) {
			if slices.Equal(columnNames(t), header) {
				lost = false
				i++
				continue
			}
			if s.tableAdds(s.lines[:s.end], i, 0) {
				return fail(i, "the lint reads it as a new table header, but no blank line separates it from the table above, so a renderer "+
					"shows it as a row under that table's different header; put a blank line above it")
			}
		}
		if lost && added && !lastIsRunner(header, len(cells(t))) {
			return fail(i, "a renderer reads it as a table row under the table's header, but a line above it in the same table does not begin "+
				"with `|`, so the lint has dropped that header and reads the row's last cell as its Runner cell; repeat the table's header and "+
				"its delimiter row above the rows")
		}
	}
	return nil
}

// lastIsRunner reports a row of n cells whose last cell is its Runner cell with and without the header.
func lastIsRunner(header []string, n int) bool {
	if n == 0 || n != len(header) {
		return false
	}
	at := slices.Index(header, "runner")
	return at < 0 || header[n-1] == "runner"
}

// checkLayout finds tables whose rows or headers the lint and a renderer tell apart differently.
func (s *stamping) checkLayout() error {
	text := strings.Join(s.section(), "\n")
	if at, why := s.layoutProblem(strings.Split(blankComments(text), "\n"), joinedLines(text)); why != "" {
		i := s.start + at
		return refuse("the added Evidence line %d is one this tool cannot read the way the lint does (%s) — nothing was written. Land Evidence "+
			"as `|`-led rows under a header and a `|---|` delimiter row, blank lines, and plain note lines: %s", i+1, why, strings.TrimSpace(s.lines[i]))
	}
	return nil
}

func (s *stamping) layoutProblem(view []string, joined map[int]bool) (int, string) {
	at := func(k int) string { return s.lines[s.start+k] } // an empty section still has one line, the next heading
	added := func(k int) bool { return !s.onBranchHere[at(k)] }
	separates := func(k int) bool { return k < len(view) && isSeparator(view[k]) }
	appCell := func(k int, c span) bool {
		return showsAppBesidesCode(c.of(view[k])) || showsAppBesidesCode(c.of(at(k)))
	}
	inTable, split := false, false // split: the lint started a table at a line that shows as a row
	var header []string
	for k := 0; k < len(view); k++ {
		t, isNew, line := strings.TrimSpace(view[k]), added(k), at(k)
		if isNew && rawTable.MatchString(line) {
			return k, rawTableWhy
		}
		if isNew && joined[k] && t != "" {
			return k, "an HTML comment that crosses a line break shares the line with other text, and the lint reads the lines around it as one"
		}
		if endsTable(t) {
			if isNew && strings.HasPrefix(t, ">") && hasPipe(t) {
				return k, "it is a table line inside a block quote, which a renderer shows as a table the lint never reads"
			}
			inTable = false
			continue
		}
		if !strings.HasPrefix(t, "|") {
			if inTable && isNew && showsAttribution(line) {
				return k, "it closes a table without a blank line, so a renderer shows it as a one-cell row, and it shows App-run or " +
					"on-behalf-of text the lint never reads as a row"
			}
			continue
		}
		if separates(k) {
			if isNew && inTable {
				return k, "the lint reads it as a table separator, but it stands inside a table, where a renderer shows it as a row"
			}
			if isNew {
				return k, "the lint reads it as a table separator, but no table header stands directly above it"
			}
			continue
		}
		cs, names := cells(view[k]), columnNames(view[k])
		if separates(k + 1) {
			switch {
			case !inTable:
				if (isNew || s.tableAdds(view, k+1, s.start)) && !isDelimiter(view[k+1], len(cs)) {
					return k + 1, fmt.Sprintf("the lint reads it as the delimiter row of the %d-column header above it, but a renderer accepts "+
						"a delimiter row only of dashes with optional edge colons, one cell per header cell, so it shows no table there", len(cs))
				}
				inTable, split, header = true, false, names
			case !slices.Equal(names, header):
				if isNew || added(k+1) {
					return k, "the lint reads it as a new table header, since a separator line follows it, but a renderer shows it as a row of " +
						"the table above, whose header differs; put a blank line above it to start a new table"
				}
				split = true
				continue // the separator is read next, as a line of the table
			}
			k++
			continue
		}
		if !isNew {
			continue
		}
		if !inTable {
			for j, c := range cs[:max(len(cs)-1, 0)] {
				if appCell(k, c) {
					return k, fmt.Sprintf("it begins with `|` under no table header, so the lint reads its Runner cell from its last cell, but "+
						"its cell %d shows as an App-run Runner cell", j+1)
				}
			}
			continue
		}
		if split {
			return k, "the lint reads it under a header a renderer shows as a row, so the two read its Runner cell from different headers"
		}
		r := row{cells: cs, runner: -1}
		for j, name := range header {
			if name == "runner" {
				r.runner = j
			}
		}
		if r.runner < 0 && len(cs) > len(header) {
			return k, fmt.Sprintf("it has %d cells under a %d-column header with no `Runner` column, so the lint reads its Runner cell from its "+
				"last cell, which a renderer drops", len(cs), len(header))
		}
		for j, c := range cs {
			if j != r.runnerCell() && appCell(k, c) {
				return k, fmt.Sprintf("its cell %d shows as an App-run Runner cell, but the lint reads its Runner cell from cell %d",
					j+1, r.runnerCell()+1)
			}
		}
	}
	return 0, ""
}

// isDelimiter reports a line that a renderer takes as the delimiter row of an n-column table.
func isDelimiter(line string, n int) bool {
	cs := texts(line)
	return len(cs) == n && !slices.ContainsFunc(cs, func(c string) bool { return !delimiterCell.MatchString(c) })
}
