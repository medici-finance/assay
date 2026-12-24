package evidence

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// A row that an App ran must name the human it ran for. The lint reads that name from the Runner cell, and only from
// rows it recognises, while a reader sees what a Markdown renderer makes of the brief. So this package stamps the name
// itself, and refuses a landing in which the two could read a row differently.

const (
	title  = "## Evidence"
	marker = "on-behalf-of"
)

var (
	separator = regexp.MustCompile(`^[\s:|-]+$`)
	comment   = regexp.MustCompile(`(?s)<!--.*?-->`)
)

func isSeparator(line string) bool {
	return separator.MatchString(strings.Trim(strings.TrimSpace(line), "|"))
}

// bodyStart is the line after the frontmatter; closed is false when that never ends.
func bodyStart(lines []string) (from int, closed bool) {
	if strings.TrimSpace(lines[0]) != "---" {
		return 0, true
	}
	for i, l := range lines[1:] {
		if strings.TrimSpace(l) == "---" {
			return i + 2, true
		}
	}
	return 0, false
}

// section finds the lines below the first Evidence heading, the only ones the lint reads.
func section(lines []string) (start, end int, ok bool) {
	from, closed := bodyStart(lines)
	if !closed {
		return 0, 0, false
	}
	for i, l := range lines[from:] {
		if strings.TrimSpace(l) != title {
			continue
		}
		start = from + i + 1
		for end = start; end < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[end]), "## "); end++ {
		}
		return start, end, true
	}
	return 0, 0, false
}

func setOf(lines []string) map[string]bool {
	set := map[string]bool{}
	for _, l := range lines {
		set[l] = true
	}
	return set
}

// blankComments keeps every byte's place, joinedLines says which lines a comment that spans several touches.
func blankComments(s string) string {
	return comment.ReplaceAllStringFunc(s, func(m string) string {
		b := []byte(m)
		for i := range b {
			if b[i] != '\n' {
				b[i] = ' '
			}
		}
		return string(b)
	})
}

func joinedLines(s string) map[int]bool {
	joined := map[int]bool{}
	for _, m := range comment.FindAllStringIndex(s, -1) {
		first := strings.Count(s[:m[0]], "\n")
		last := first + strings.Count(s[m[0]:m[1]], "\n")
		for l := first; last > first && l <= last; l++ {
			joined[l] = true
		}
	}
	return joined
}

// row is a table line as the lint reads it.
type row struct {
	at     int
	header bool
	cells  []span
	runner int // the Runner column of the header above, or -1
}

// runnerCell is the Runner column, else the last one.
func (r row) runnerCell() int {
	if r.runner >= 0 && r.runner < len(r.cells) {
		return r.runner
	}
	return len(r.cells) - 1
}

func runnerColumn(line string, cs []span) int {
	at := -1
	for i, c := range cs {
		if strings.ToLower(c.text(line)) == "runner" {
			at = i
		}
	}
	return at
}

func lintRows(lines []string) (out []row) {
	runner := -1
	for i := 0; i < len(lines); i++ {
		if !strings.HasPrefix(strings.TrimSpace(lines[i]), "|") {
			runner = -1
			continue
		}
		if isSeparator(lines[i]) {
			continue
		}
		r := row{at: i, cells: cells(lines[i]), header: i+1 < len(lines) && isSeparator(lines[i+1])}
		if r.header {
			runner = runnerColumn(lines[i], r.cells)
			i++
		}
		if r.runner = runner; r.header || len(r.cells) > 0 {
			out = append(out, r)
		}
	}
	return out
}

func refuse(format string, a ...any) error { return kit.Refusedf("refused: "+format, a...) }

// stamping is one landing of a brief.
type stamping struct {
	lines, base  []string
	start, end   int             // the Evidence section of lines
	onBranch     map[string]bool // every line of the brief as it stands on the branch
	onBranchHere map[string]bool // those of its Evidence section, and the heading that ends it
	principal    func() (string, error)
	stamped      map[string]string
}

// Stamp annotates each App-run row that content adds to base with the principal it ran for. rows tells, for each row
// changed, how it lands.
func Stamp(content, base []byte, principal func() (string, error)) (out []byte, rows map[string]string, err error) {
	s := &stamping{lines: strings.Split(string(content), "\n"), base: strings.Split(string(base), "\n"), onBranchHere: map[string]bool{},
		principal: principal, stamped: map[string]string{}}
	s.onBranch = setOf(s.base)
	if err := s.checkHeadings(); err != nil {
		return nil, nil, err
	}
	var ok bool
	if s.start, s.end, ok = section(s.lines); !ok {
		s.start, s.end = -1, -1
		return content, nil, s.checkOutside()
	}
	baseSection := ""
	if from, to, ok := section(s.base); ok {
		s.onBranchHere = setOf(s.base[from:min(to+1, len(s.base))])
		baseSection = strings.Join(s.base[from:to], "\n")
	}
	for i := s.start; i < min(s.end+1, len(s.lines)); i++ {
		if r, bad := controlCharacter(s.lines[i]); bad && !s.onBranchHere[s.lines[i]] {
			return nil, nil, refuse("the added Evidence line %d is one this tool cannot read the way the lint does (it holds the control "+
				"character U+%04X, which a renderer can show as a line break, putting a row the lint never reads on screen) — nothing was "+
				"written. Land the line without it: %s", i+1, r, strings.TrimSpace(s.lines[i]))
		}
	}
	for _, step := range []func() error{s.stampRows, s.checkRendered, func() error { return s.checkLanded(baseSection) }, s.checkLayout, s.checkOutside} {
		if err := step(); err != nil {
			return nil, nil, err
		}
	}
	if len(s.stamped) == 0 {
		return content, nil, nil
	}
	return []byte(strings.Join(s.lines, "\n")), s.stamped, nil
}

func controlCharacter(line string) (rune, bool) {
	for _, r := range strings.TrimSuffix(line, "\r") {
		if r != '\t' && unicode.IsControl(r) {
			return r, true
		}
	}
	return 0, false
}

func (s *stamping) section() []string { return s.lines[s.start:s.end] }

func (s *stamping) stampRows() error {
	text := strings.Join(s.section(), "\n")
	joined, view := joinedLines(text), strings.Split(blankComments(text), "\n")
	for _, r := range lintRows(view) {
		if r.header {
			if !s.adds(view, r.at) {
				continue
			}
			if why := unreadableHeader(view[r.at], s.section()[r.at], r.cells); why != "" {
				return refuse("the added Evidence header at line %d is one this tool cannot read the way the lint does (%s), so the column a "+
					"reader takes as Runner may not be the one the lint reads — nothing was written. Land the header with plain ASCII column "+
					"names and one `Runner` column: %s", s.start+r.at+1, why, strings.TrimSpace(s.section()[r.at]))
			}
			continue
		}
		if !s.onBranch[s.section()[r.at]] {
			if err := s.stampRow(view[r.at], r, joined[r.at]); err != nil {
				return err
			}
		}
	}
	return nil
}

// adds reports a table, whose header is at h, of which some line is new.
func (s *stamping) adds(view []string, h int) bool {
	for j := h; j < len(view); j++ {
		if j > h+1 && !strings.HasPrefix(strings.TrimSpace(view[j]), "|") {
			break
		}
		if !s.onBranchHere[s.section()[j]] {
			return true
		}
	}
	return false
}

func canonical(principal string) string { return "(" + marker + " human:" + principal + ")" }

func (s *stamping) stampRow(view string, r row, joined bool) error {
	n := s.start + r.at
	orig, c := s.lines[n], r.cells[r.runnerCell()]
	cell, asLanded, whole := c.of(view), c.of(orig), strings.TrimSpace(orig)
	if !isApp(strings.TrimSpace(cell)) {
		if !showsApp(asLanded) {
			return nil
		}
		return refuse("the Evidence row at line %d has a Runner cell this tool cannot read the way the lint does (it holds %s, and a renderer "+
			"shows it as an App-run Runner cell the lint does not read as one), so it cannot check or stamp its on-behalf-of principal — nothing "+
			"was written. Land the row with a plain Runner cell: %s", n+1, shownMarkup(asLanded), whole)
	}
	if why := unreadableRunner(cell, asLanded, joined); why != "" {
		return refuse("the App-run Evidence row at line %d has a Runner cell this tool cannot read the way the lint does (%s), so it cannot check "+
			"or stamp its on-behalf-of principal — nothing was written. Land the row with a plain Runner cell: %s", n+1, why, whole)
	}
	who, err := s.principal()
	if err != nil {
		return err
	}
	named := principals(cell)
	for _, p := range named {
		if login := humanLogin(p); login != "" && login != humanLogin(who) {
			return refuse("the App-run Evidence row at line %d names a different recognised roster human (%s) than the principal the roster "+
				"resolves for this target; this tool never overwrites one human's attribution with another's — nothing was written. Leave the "+
				"Runner cell unannotated and land again, or have that human land it: %s", n+1, p, whole)
		}
	}
	if stampedFor(cell, strings.ToLower(strings.TrimSpace(who)), who) {
		return nil
	}
	cuts := annotations(cell)
	bare := cell
	for _, cut := range cuts {
		bare = bare[:cut[0]] + bare[cut[1]:]
	}
	at, gap := stampPosition(cell, bare, cuts)
	landed := bare[:at] + gap + canonical(who) + bare[at:]
	if !stampedFor(landed, strings.ToLower(who), who) {
		return kit.Unverifiablef(nil, "on-behalf-of stamp: the restamped Runner cell at line %d does not read back as one annotation naming the "+
			"resolved principal — refusing rather than land it: %s", n+1, whole)
	}
	s.lines[n] = orig[:c[0]] + landed + orig[c[1]:]
	s.stamped[whole] = strings.TrimSpace(s.lines[n])
	return nil
}

// checkLanded reads the finished section exactly as the lint does: with its comments removed.
func (s *stamping) checkLanded(baseSection string) error {
	type key struct{ line, runner string }
	read := func(text string) (out []key) {
		lines := strings.Split(comment.ReplaceAllString(text, ""), "\n")
		for i := range lines {
			lines[i] = strings.TrimSpace(lines[i])
		}
		for _, r := range lintRows(lines) {
			if !r.header {
				out = append(out, key{lines[r.at], r.cells[r.runnerCell()].text(lines[r.at])})
			}
		}
		return out
	}
	before := read(baseSection)
	for _, r := range read(strings.Join(s.section(), "\n")) {
		if !isApp(r.runner) || slices.Contains(before, r) {
			continue
		}
		who, err := s.principal()
		if err != nil {
			return err
		}
		if why := landedProblem(r.runner, who); why != "" {
			return refuse("read the way the lint reads it (closed HTML comments removed, which joins the lines around one), the landed Evidence "+
				"section has an App-run row whose Runner cell %s — nothing was written. Land the rows with plain Runner cells and no HTML "+
				"comment crossing a line break: %s", why, r.line)
		}
	}
	return nil
}

func landedProblem(runner, who string) string {
	p := lastPrincipal(runner)
	switch {
	case p == "":
		return "carries no on-behalf-of principal the lint reads"
	case p != strings.ToLower(who):
		return fmt.Sprintf("names principal %q, not the one the roster resolves for this target", p)
	case !stampedFor(runner, p, who):
		return "does not carry exactly one annotation, in the exact form this tool writes"
	}
	return ""
}

// stampedFor reports a cell with one annotation, in this package's own form, that the lint reads as want.
func stampedFor(cell, want, who string) bool {
	return want != "" && lastPrincipal(cell) == want && strings.Count(strings.ToLower(cell), marker) == 1 && strings.Count(cell, canonical(who)) == 1
}

// isApp is the lint's own test of a Runner cell.
func isApp(runner string) bool {
	if strings.HasPrefix(strings.ToLower(runner), "human:") {
		return false
	}
	if i := strings.IndexAny(runner, " ("); i >= 0 {
		runner = runner[:i]
	}
	return strings.HasSuffix(runner, "[bot]")
}

// humanLogin is the roster's login for a login or a neutral name.
func humanLogin(principal string) string {
	c, p := kit.EffectiveConfig(), strings.ToLower(strings.TrimSpace(principal))
	for _, login := range []string{p, c.HumanLogins[p]} {
		if _, human := c.Humans[login]; human && p != "" {
			return login
		}
	}
	return ""
}

// principals lists what follows each marker of a cell, "" included.
func principals(cell string) (out []string) {
	const key = marker + " human:"
	lower := strings.ToLower(cell)
	for at := 0; ; {
		i := strings.Index(lower[at:], key)
		if i < 0 {
			return out
		}
		at += i + len(key)
		name := cell[at:]
		if end := strings.IndexAny(name, ") \t\n|"); end >= 0 {
			name = name[:end]
		}
		out = append(out, strings.ToLower(strings.TrimSpace(name)))
	}
}

func lastPrincipal(cell string) string {
	if all := principals(cell); len(all) > 0 {
		return all[len(all)-1]
	}
	return ""
}

func isBlank(b byte) bool { return b == ' ' || b == '\t' }

// annotations finds every on-behalf-of phrase of a cell, last first, with its parentheses and the blank before it.
func annotations(cell string) (out []span) {
	lower, stop := strings.ToLower(cell), len(strings.TrimRight(cell, " \t"))
	for from := 0; from < stop; {
		i := strings.Index(lower[from:], marker)
		if i < 0 {
			break
		}
		i += from
		start, end := i, stop
		before := i - 1
		for before >= from && isBlank(cell[before]) {
			before--
		}
		opened := before >= from && cell[before] == '('
		if opened {
			start = before
		}
		closes, opens := strings.IndexByte(cell[i:stop], ')'), strings.IndexByte(cell[i:stop], '(')
		if opened && closes >= 0 && (opens < 0 || closes < opens) {
			end = i + closes + 1
		} else {
			after := i + len(marker)
			if k := strings.IndexAny(cell[after:stop], "()"); k >= 0 {
				end = after + k
			}
			for end > start && isBlank(cell[end-1]) {
				end--
			}
		}
		if start > from && isBlank(cell[start-1]) {
			start--
		}
		out = append(out, span{start, end})
		if from = end; end <= i {
			from = i + len(marker)
		}
	}
	slices.Reverse(out)
	return out
}

// The tags by which a runner cell says where its identity was read.
var sourceTags = []string{"(forge-identity)", "(ci-env)", "(git-config)"}

// stampPosition is where the annotation goes into the cell without its old ones, and what stands before it: the place of
// the last old one, else the end, before a source tag.
func stampPosition(cell, bare string, cuts []span) (at int, gap string) {
	if len(cuts) > 0 {
		at = cuts[0][0]
		head := at
		for _, c := range cuts[1:] {
			at -= c[1] - c[0]
			if c[1] == head {
				head = c[0]
			}
		}
		if isBlank(cell[head]) {
			gap = cell[head : head+1]
		}
		return at, gap
	}
	text := strings.TrimRight(bare, " \t")
	for _, tag := range sourceTags {
		if lower := strings.ToLower(text); len(lower) == len(text) && strings.HasSuffix(lower, tag) {
			tagAt := len(text) - len(tag)
			if at = len(strings.TrimRight(text[:tagAt], " \t")); at < tagAt {
				gap = " "
			}
			return at, gap
		}
	}
	return len(text), " "
}

func unreadableRunner(view, orig string, joined bool) string {
	if joined {
		return "an HTML comment on its line crosses a line break, and the lint reads the lines around it as one"
	}
	if view != orig {
		return "an HTML comment sits inside the cell"
	}
	foreign := rune(0)
	for i := 0; i < len(orig); {
		r, size := utf8.DecodeRuneInString(orig[i:])
		i += size
		switch {
		case r == utf8.RuneError && size == 1:
			return "it is not valid UTF-8"
		case unicode.Is(unicode.Cf, r):
			return fmt.Sprintf("it holds the invisible format character U+%04X", r)
		case utf8.RuneLen(unicode.ToLower(r)) != size:
			return fmt.Sprintf("it holds U+%04X, whose lowercase form has a different byte length, which shifts the lint's "+
				"case-insensitive reading of the annotation", r)
		case r > unicode.MaxASCII && foreign == 0:
			foreign = r
		}
	}
	if foreign != 0 {
		return fmt.Sprintf("it holds the non-ASCII character U+%04X, so the rendered text can differ from what the lint reads", foreign)
	}
	if i := strings.IndexAny(orig, "<>&~\\"); i >= 0 {
		return fmt.Sprintf("it holds the markup character `%c`, which a renderer can read as HTML or Markdown (a struck-through or hidden "+
			"annotation, an entity or escape that shows another character), so the rendered text can differ from what the lint reads", orig[i])
	}
	if withoutLinks(orig, true, false) != orig {
		return "it holds Markdown link or image syntax, which a renderer shows as its link text, not as written, so " +
			"the rendered text can differ from what the lint reads"
	}
	return ""
}

func unreadableHeader(view, orig string, cs []span) string {
	for i := 0; i < len(orig); {
		r, size := utf8.DecodeRuneInString(orig[i:])
		i += size
		switch {
		case r == utf8.RuneError && size == 1:
			return "it is not valid UTF-8"
		case unicode.Is(unicode.Cf, r):
			return fmt.Sprintf("it holds the invisible format character U+%04X", r)
		case foreignLetter(r):
			return fmt.Sprintf("it holds the non-ASCII letter or mark U+%04X, which can show as an ASCII one", r)
		}
	}
	runners := 0
	for _, c := range cs {
		if name := strings.ToLower(c.text(view)); name == "runner" {
			runners++
		} else if letters(name) == "runner" {
			return fmt.Sprintf("its cell %q renders as Runner, but the lint does not read it as the Runner column", c.text(view))
		}
	}
	if runners > 1 {
		return "it has more than one Runner column; the lint reads the last, and a reader may take the first"
	}
	return ""
}

func foreignLetter(r rune) bool {
	return r > unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsMark(r))
}

func letters(s string) string {
	return strings.Map(func(r rune) rune {
		if !unicode.IsLetter(r) {
			return -1
		}
		return unicode.ToLower(r)
	}, s)
}

// StampFragment puts the stamped rows into the fragment they came from.
func StampFragment(fragment []byte, rows map[string]string) []byte {
	lines := strings.Split(string(fragment), "\n")
	for i, l := range lines {
		if to, ok := rows[strings.TrimSpace(l)]; ok {
			lines[i] = strings.Replace(l, strings.TrimSpace(l), to, 1)
		}
	}
	return []byte(strings.Join(lines, "\n"))
}
