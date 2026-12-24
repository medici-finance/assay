package board

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

// Which lines of an Evidence section a later run answers. Rows are told apart by the key their table gives them.

// evidenceLine is how one line is to be read when looking for a refusal.
type evidenceLine struct {
	skip     bool // a table's head
	prose    bool
	plain    bool     // not HTML
	aside    [][2]int // cells that hold no result
	observed [][2]int // result cells of a row that exited clean
	key      string
}

type evidenceTable struct {
	head, end, keyCol int
	aside             []bool
}

type heldScope struct {
	lines   []evidenceLine
	from    int // where the answering entry starts, or -1
	covered map[string]bool
	whole   bool // it answers every row there is
	latest  bool // it answers everything above it
	pass    int  // where a plain PASS starts that turns what is above it into history
}

// answers is whether every refused line above the answering entry is one it speaks for.
func (s *heldScope) answers(hits []int) bool {
	return s.from >= 0 && (s.latest || !slices.ContainsFunc(hits, func(i int) bool {
		l := s.lines[i]
		return i < s.from && !(l.key != "" && s.covered[l.key]) && !(s.whole && l.plain)
	}))
}

// cellSpans are the cells of a table line; text outside the outer pipes counts as a cell.
func cellSpans(line string) (out [][2]int) {
	at, first := 0, true
	add := func(to int, outer bool) {
		if !outer || strings.TrimSpace(line[at:to]) != "" {
			out = append(out, [2]int{at, to})
		}
	}
	for i := 0; i < len(line); i++ {
		if line[i] == '\\' && i+1 < len(line) && line[i+1] == '|' {
			i++
		} else if line[i] == '|' {
			add(i, first)
			at, first = i+1, false
		}
	}
	if first {
		return nil
	}
	add(len(line), true)
	return out
}

func columnWord(cell string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.Trim(strings.TrimSpace(cell), "*_ \t"))), " ")
}

func rowKey(head, cell string) string {
	if k := columnWord(cell); k != "" {
		return columnWord(head) + "\x1f" + k
	}
	return ""
}

var (
	keyColumns  = []string{"#", "row", "no.", "no", "verify row", "command", "cmd"}
	whenColumns = []string{"expect", "expected", "date", "runner", "date / runner", "date/runner", "date · runner", "date runner"}

	notedKeyRe  = regexp.MustCompile(`^(\d+)[ \t]*\(([^()]*)\)$`)
	keyDigitsRe = regexp.MustCompile(`\d+`)
	tableTagRe  = regexp.MustCompile(`(?i)</?(?:table|thead|tbody|tfoot|tr|td|th)\b`)
	pipesRe     = regexp.MustCompile(`^[|: \t-]*$`)

	runTrailerRe = regexp.MustCompile(`^(?:(?:Tree-Digest|Tracking-Tree-Digest|Container-Image|Kubernetes-Observation|Module-Cache|Npm-Cache|Npm-Staging): sha256:[0-9a-f]{64}|` +
		`Verification-Attestation: [A-Za-z0-9._-]+/[A-Za-z0-9._-]+#[0-9]+ run=[0-9a-f]{64} (?:source-repo=[A-Za-z0-9._-]+/[A-Za-z0-9._-]+ )?` +
		`source=[0-9a-f]{40} (?:tracking-source=[0-9a-f]{40} )?brief=[A-Za-z0-9._/-]+ model=[A-Za-z0-9._:\[\]-]+ tier=[a-z]+|` +
		`Admission-Bracket: run=[0-9a-f]{64} source=[0-9a-f]{40} tree=sha256:[0-9a-f]{64} witness=sha256:[0-9a-f]{64} ` +
		`opened=[0-9TZ:+.-]+ closed=[0-9TZ:+.-]+ before=receipt after=check-verifier)$`)
)

// notedKey splits "3 (again)" into the row and the note, when the note names no other row.
func notedKey(key string) (base, note string) {
	head, cell, _ := strings.Cut(key, "\x1f")
	m := notedKeyRe.FindStringSubmatch(cell)
	if m == nil || slices.ContainsFunc(keyDigitsRe.FindAllString(m[2], -1), func(n string) bool { return n != m[1] }) {
		return key, ""
	}
	return head + "\x1f" + m[1], strings.TrimSpace(m[2])
}

// joinNoted gives rows above the last entry their plain key where only one note is ever used for it.
func joinNoted(lines []evidenceLine, keys [][]string) {
	last := keys[len(keys)-1]
	notes, split := map[string]map[string]bool{}, map[string]bool{}
	for _, entry := range keys {
		seen := map[string]string{}
		for _, k := range entry {
			base, note := notedKey(k)
			if was, dup := seen[base]; dup && was != note {
				split[base] = true
			}
			if seen[base] = note; note != "" {
				if notes[base] == nil {
					notes[base] = map[string]bool{}
				}
				notes[base][note] = true
			}
		}
	}
	plain := func(k string) string {
		base, _ := notedKey(k)
		if len(keys) > 1 && slices.Contains(last, k) || split[base] || len(notes[base]) > 1 {
			return k
		}
		return base
	}
	for i := range lines {
		lines[i].key = plain(lines[i].key)
	}
	for _, entry := range keys[:len(keys)-1] {
		for i, k := range entry {
			entry[i] = plain(k)
		}
	}
}

// oneLiner is a line that is a paragraph of its own, which no reader can take for part of a table.
func (r *record) oneLiner(i int, items bool) bool {
	if i == 0 || i+1 >= len(r.lines) || r.fenced[i] {
		return false
	}
	l, before, after := r.lines[i], r.lines[i-1], r.lines[i+1]
	item := func(s string) bool {
		return len(s) >= 3 && strings.Contains("-*+", s[:1]) && s[1] == ' ' && !strings.Contains(s, "\r") && !pipesRe.MatchString(s[2:])
	}
	empty := func(s string) bool { return strings.Trim(s, " \t") == "" }
	if items && item(l) {
		return !r.fenced[i-1] && !r.fenced[i+1] && (empty(before) || item(before)) && (empty(after) || item(after))
	}
	return l != "" && !strings.Contains(l, "\r") && l[0] != '|' && uncontained(l) == l && empty(before) && empty(after)
}

// pipeOutsideCode is whether a line has a pipe that is not in a code span.
func pipeOutsideCode(line string) bool {
	ticks := func(at int) int { return leading(line[at:], func(c byte) bool { return c == '`' }) }
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '\\':
			i++
		case '|':
			return true
		case '`':
			n := ticks(i)
			i += n - 1
			for j := i + 1; j < len(line); j++ {
				if m := ticks(j); m == n {
					i = j + n - 1
					break
				} else if m > 0 {
					j += m - 1
				}
			}
		}
	}
	return false
}

// readTables marks the lines of an entry's tables and notes their rows' keys; aligned is whether nothing in the entry escaped them.
func (r *record) readTables(lines []evidenceLine, lo, hi int, items bool) (tables []evidenceTable, keys []string, aligned bool) {
	aligned = true
	table := func(i int) bool { return i < hi && !r.fenced[i] && isTableRow(r.lines[i]) }
	for i := lo; i < hi; i++ {
		if !table(i) {
			continue
		}
		j := i
		for table(j) {
			j++
		}
		at, l := i, r.lines[i]
		i = j - 1
		if j-at < 2 || !strings.Contains(strings.Trim(strings.TrimSpace(r.lines[at+1]), "|"), "-") || !isRuleLine(r.lines[at+1]) {
			continue
		}
		head := cellSpans(l)
		t, results := evidenceTable{head: at, end: j, keyCol: -1, aside: make([]bool, len(head))}, false
		for c, s := range head {
			w := columnWord(l[s[0]:s[1]])
			if in(w, keyColumns...) && t.keyCol < 0 {
				t.keyCol = c
			}
			t.aside[c] = in(w, keyColumns...) || in(w, whenColumns...)
			results = results || !t.aside[c]
		}
		if t.keyCol < 0 || !results {
			continue
		}
		next := j
		for runnerHead(l) && next < hi && !r.fenced[next] && runTrailerRe.MatchString(r.lines[next]) {
			next++
		}
		aligned = aligned && (next >= hi || blank(r.lines[next]))
		tables = append(tables, t)
		lines[at].skip, lines[at+1].skip = true, true
		for n := at + 2; n < j; n++ {
			row, cells := r.lines[n], cellSpans(r.lines[n])
			if len(cells) != len(head) {
				aligned = false
				continue
			}
			for c, s := range cells {
				if t.aside[c] {
					lines[n].aside = append(lines[n].aside, s)
				}
			}
			h, k := head[t.keyCol], cells[t.keyCol]
			if lines[n].key = rowKey(l[h[0]:h[1]], row[k[0]:k[1]]); lines[n].key == "" {
				aligned = false
				continue
			}
			keys = append(keys, lines[n].key)
			lines[n].observed = observedCells(l, head, row, cells, t.aside)
		}
	}
	for i := lo; i < hi; i++ {
		l := &lines[i]
		l.plain = r.html[i] != htmlOther
		if !r.fenced[i] && (tableTagRe.MatchString(r.lines[i]) ||
			!l.skip && l.key == "" && !r.oneLiner(i, items) && pipeOutsideCode(r.lines[i])) {
			aligned = false
		}
		l.prose = len(tables) > 0 && !r.fenced[i] && !isTableRow(r.lines[i])
	}
	return tables, keys, aligned
}

func (v *View) heldScope(evidence string, latestRun bool) *heldScope {
	r := readRecord(strings.Split(evidence, "\n"))
	s := &heldScope{lines: make([]evidenceLine, len(r.lines)), from: -1, pass: -1}
	var tables []evidenceTable
	entries := len(r.starts)
	keys, aligned := make([][]string, entries), make([]bool, entries)
	for e, lo := range r.starts {
		var found []evidenceTable
		found, keys[e], aligned[e] = r.readTables(s.lines, lo, r.end(e), latestRun && e == entries-1)
		tables = append(tables, found...)
	}
	last := r.last()
	joinNoted(s.lines[:last], keys)
	if entries > 1 {
		if at := r.plainPass(last, len(r.lines)); at >= 0 && !r.verdictAfter(at) {
			if latestRun && aligned[entries-1] && r.cleanRun(s.lines, tables, last) && runDated(r.lines[last:], r.fenced[last:]) &&
				!r.doubtful(last, last, len(r.lines)) && v.witnessBelow(evidence) {
				s.from, s.latest = last, true
			}
			clean, bad, _, ok := r.ran(s.lines, tables, last)
			for k := range bad {
				delete(clean, k)
			}
			if ok && len(clean) > 0 {
				s.from, s.covered = last, clean
				all := 0
				s.whole = !slices.Contains(aligned[:entries-1], false)
				for _, k := range slices.Concat(keys[:entries-1]...) {
					all++
					s.whole = s.whole && clean[k]
				}
				s.whole = s.whole && all > 0 && !r.openTag() && !r.containedDoubt() && !r.openElement()
			}
		}
	}
	if from, ok := r.exactPass(); ok {
		if _, err := v.latestPass(evidence); !latestRun && err != nil || v.witnessBelow(evidence) {
			s.pass = from
		}
	}
	return s
}

var (
	verdictTokenRe = regexp.MustCompile(`VERIFY:[ \t]*[A-Za-z-]`)
	verifyWordRe   = regexp.MustCompile(`(?i)verify`)
)

// plainPass is the line of an entry's PASS when it stands alone, plainly shown, and no other verdict shares it or follows.
func (r *record) plainPass(lo, hi int) int {
	at := -1
	for i := lo + 1; i < hi; i++ {
		m := boldVerdictRe.FindStringSubmatchIndex(r.lines[i])
		if m != nil && m[0] == 0 && r.lines[i][m[2]:m[3]] == "PASS" && r.live[i] &&
			!strings.ContainsAny(r.lines[i][:m[1]], "`<[\\~|") && (i-1 == lo || blank(r.lines[i-1])) {
			at = i
		}
	}
	if at < 0 {
		return -1
	}
	for i := at; i < hi; i++ {
		if n := len(verdictTokenRe.FindAllStringIndex(r.lines[i], -1)); n > 1 || i > at && n > 0 {
			return -1
		}
	}
	return at
}

func wordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// otherVerdict is whether text states a verdict that is not a clear PASS, however loosely it is written.
func otherVerdict(s string) bool {
	pad := func(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune("*_`", r) }
	for _, m := range verifyWordRe.FindAllStringIndex(s, -1) {
		before, _ := utf8.DecodeLastRuneInString(s[:m[0]])
		after, _ := utf8.DecodeRuneInString(s[m[1]:])
		if m[0] > 0 && wordRune(before) || m[1] < len(s) && wordRune(after) {
			continue
		}
		rest := strings.TrimLeftFunc(s[m[1]:], pad)
		padded, parted := len(rest) < len(s)-m[1], false
		for _, p := range []string{":", "—", "–", "--"} {
			if cut, ok := strings.CutPrefix(rest, p); ok {
				rest, parted = cut, true
				break
			}
		}
		if cut, ok := strings.CutPrefix(rest, "-"); ok && !parted && padded && cut != strings.TrimLeftFunc(cut, pad) {
			rest, parted = cut, true
		}
		if !parted && s[m[0]:m[1]] != "VERIFY" {
			continue
		}
		rest = strings.TrimLeftFunc(rest, pad)
		end := strings.IndexFunc(rest, func(r rune) bool { return !unicode.IsLetter(r) })
		if end < 0 {
			end = len(rest)
		}
		joined, _ := utf8.DecodeRuneInString(strings.TrimLeft(rest[end:], "*_`.,;:!)]"))
		if !strings.EqualFold(rest[:end], "PASS") || strings.TrimLeft(rest[end:], "*_`.,;:!)]") != "" && !unicode.IsSpace(joined) {
			return true
		}
	}
	return false
}

func (r *record) verdictAfter(at int) bool {
	m := boldVerdictRe.FindStringSubmatchIndex(r.lines[at])
	return m == nil || otherVerdict(r.lines[at][m[3]:]) || slices.ContainsFunc(r.lines[at+1:], otherVerdict)
}

// exactPass is the start of the latest entry with a verdict, when that is a bare PASS nothing puts in doubt.
func (r *record) exactPass() (from int, ok bool) {
	for e := len(r.starts) - 1; e >= 1; e-- {
		lo, hi := r.starts[e], r.end(e)
		if !slices.ContainsFunc(r.lines[lo:hi], boldVerdictRe.MatchString) {
			continue
		}
		at := r.plainPass(lo, hi)
		return lo, at >= 0 && strings.HasPrefix(r.lines[at], "**VERIFY: PASS**") && !r.verdictAfter(at) && !r.doubtful(lo, lo, len(r.lines))
	}
	return -1, false
}

// witnessBelow is whether the run a PASS credits lies in its own entry, with no credited row above the entry's heading.
func (v *View) witnessBelow(evidence string) bool {
	if commentHidesLive(evidence) {
		return false
	}
	p, err := v.latestPass(evidence)
	if err != nil {
		return false
	}
	if s, _ := stripComments(p.text); s != p.text {
		return false
	}
	run, head := strings.Split(p.text, "\n"), -1
	for i, l := range run {
		if entryHeading(strings.TrimLeft(l, " \t>")) {
			head = i
		}
	}
	if head < 0 {
		return true
	}
	if protectedTable(evidence) && !protectedRun(evidence) {
		return false
	}
	if rows, _ := datedRows(run[:head]); len(rows) > 0 {
		return false
	}
	for _, rows := range evidenceRows(strings.Join(run[:head], "\n")) {
		if lastWitness(rows) != nil {
			return false
		}
	}
	return true
}

// commentHidesLive is whether an HTML comment over several lines covers one that is shown as text.
func commentHidesLive(evidence string) bool {
	live := liveLines(strings.Split(evidence, "\n"))
	for _, m := range commentRe.FindAllStringIndex(evidence, -1) {
		first, last := strings.Count(evidence[:m[0]], "\n"), strings.Count(evidence[:m[1]-1], "\n")
		if first != last && slices.Contains(live[first:last+1], true) {
			return true
		}
	}
	return false
}

// runDated is whether the lines hold a run and every row of it says when and by whom.
func runDated(lines []string, fenced []bool) bool {
	kept := slices.Clone(lines)
	for i := range kept {
		if fenced[i] {
			kept[i] = ""
		}
	}
	text, open := stripComments(strings.Join(kept, "\n"))
	rows, _ := datedRows(strings.Split(text, "\n"))
	return open < 0 && len(rows) > 0 && !slices.ContainsFunc(rows, func(r datedRow) bool { return !r.dated() })
}

func (r datedRow) dated() bool { return unmark(r.date) != "" && r.runner != "" }

var (
	holdKeyRe  = regexp.MustCompile(`(?i)\b(?:held|hold\w*|could-not-\w+|deferr\w*)\b`)
	holdWordRe = regexp.MustCompile(`(?i)\b(?:blocked|fail\w*|skip\w*|unrun|deferred|pending|awaiting|awaits?|waiting|needs?|needed|still|open|` +
		`remain\w*|outstanding|incomplete|partial\w*|offline|unavailable|unreachable|unverified|not[ \t]+(?:yet|exercised|executed|available|` +
		`checked|re-?run|run)|no[ \t]+runner|cannot|can't|unable|todo)\b`)
	contrastRe = regexp.MustCompile(`(?i)\b(?:errors?|err|wrong|mismatch\w*|broken|break\w*|panic\w*|timeouts?|timed|regress\w*|missing|absent|` +
		`differ\w*|unexpected\w*|flak\w*|but|however|except\w*|although|though|yet|not|no|never|none|without|only|instead|unless|warn\w*|` +
		`refused|denied|crash\w*|abort\w*|exit[ \t]*[:=]?[ \t]*[1-9][0-9]*|rc[ \t]*[:=]?[ \t]*[1-9][0-9]*)\b|❌|✗|✘|⚠`)
	digestRe    = regexp.MustCompile(`^sha256:[0-9a-f]{12}$`)
	baseStateRe = regexp.MustCompile(`^base=(?:[0-9a-f]{7,40}|-) (?:(?:red|green) rc=(?:-|[0-9]+) · head=(?:[0-9a-f]{7,40}(?:\+dirty|\+unknown)?|no-git)` +
		`(?: · delivering=[0-9a-f]{7,40})?(?: output=sha256:[0-9a-f]{64} log=row-[0-9]{6}\.log)?|absent · head=(?:[0-9a-f]{7,40}(?:\+dirty|\+unknown)?|no-git)` +
		`(?: · delivering=[0-9a-f]{7,40})?|(?:unproven|not-selected) · head=(?:[0-9a-f]{7,40}(?:\+dirty|\+unknown)?|no-git))$`)
	expectColumnRe = regexp.MustCompile(`^(expect(ed)?( (exit( code| status)?|outcome|result|output|status))?|(pass |acceptance )?criteri(a|on))$`)
	passCellRe     = regexp.MustCompile(`^pass exit=[0-9]+(?: sandbox=(?:unshare|container-netns))?$`)
	passWordRe     = regexp.MustCompile(`^(?:ok|pass(?:ed|es)?|green|clean|success(?:ful)?|exit(?:[ \t]+code)?[ \t]*[:=]?[ \t]*0|rc[ \t]*[:=]?[ \t]*0|✓|✔|✅)`)
	struckRe       = regexp.MustCompile(`~~[^~ \t](?:[^~]*[^~ \t])?~~`)
	detailSepRe    = regexp.MustCompile("^[ \t,;:.()\\[\\]·—–*_`-]+")
	detailRes      = []*regexp.Regexp{
		regexp.MustCompile(`^(\d+)[ \t]+(?:tests?|subtests?|checks?|cases?|files?|rows?|assertions?|packages?)(?:[ \t]+(?:passed|passing|ok|green|run|ran))?`),
		regexp.MustCompile(`^(\d+)[ \t]+(?:passed|passing)`),
		regexp.MustCompile(`^(\d+)[ \t]*/[ \t]*(\d+)(?:[ \t]+(?:passed|passing|ok|green))?`),
		regexp.MustCompile(`^(\d+)[ \t]+of[ \t]+(\d+)(?:[ \t]+(?:tests?|subtests?|checks?|cases?|rows?))?[ \t]+(?:passed|passing|ok|green)`),
		regexp.MustCompile(`^(?:0[ \t]+(?:failures?|failed|fails|errors?|findings?)|no[ \t]+(?:failures|errors|findings))`),
		regexp.MustCompile(`^(?:in[ \t]+)?\d+(?:\.\d+)?[ \t]*(?:minutes?|mins?|ms|m|seconds?|secs?|s)`),
		regexp.MustCompile(`^sandbox=(?:unshare|container-netns)(?:[ \t,;]|$)`),
		passWordRe,
	}
)

type columnRole int

const (
	otherColumn columnRole = iota
	exitColumn
	resultColumn
	expectColumn
)

func roleOf(head string) columnRole {
	switch w := columnWord(head); {
	case in(w, "exit", "exit code", "exit status", "rc"):
		return exitColumn
	case in(w, "result", "results", "observed", "output", "outcome", "status", "actual", "actual result", "observed result", "verdict"):
		return resultColumn
	case expectColumnRe.MatchString(w):
		return expectColumn
	}
	return otherColumn
}

type cellState int

const (
	noOutcome cellState = iota
	passCell
	otherCell
)

// outcomeOf reads a result cell: it passes only when nothing but clean detail follows the word that says so.
func outcomeOf(cell string, exit bool) cellState {
	if !exit && passCellRe.MatchString(strings.TrimSpace(cell)) {
		return passCell
	}
	t := strings.Trim(columnWord(struckRe.ReplaceAllString(cell, "")), "`*_ ")
	switch {
	case t == "":
		return noOutcome
	case exit && t == "0":
		return passCell
	}
	said := passWordRe.FindString(t)
	if said == "" {
		return otherCell
	}
	for t = t[len(said):]; ; {
		if t = detailSepRe.ReplaceAllString(t, ""); t == "" {
			return passCell
		}
		at := slices.IndexFunc(detailRes, func(re *regexp.Regexp) bool { return re.MatchString(t) })
		if at < 0 {
			return otherCell
		}
		m := detailRes[at].FindStringSubmatch(t)
		if !fullCount(m[1:]) {
			return otherCell
		}
		t = t[len(m[0]):]
	}
}

// fullCount is whether counts are above nothing, and a pair of them is all of all.
func fullCount(n []string) bool {
	for _, s := range n {
		if k, err := strconv.Atoi(s); err != nil || k == 0 {
			return false
		}
	}
	return len(n) < 2 || n[0] == n[1]
}

func observedCells(headLine string, head [][2]int, line string, cells [][2]int, aside []bool) (out [][2]int) {
	exited := false
	for c, s := range cells {
		if aside[c] {
			continue
		}
		switch roleOf(headLine[head[c][0]:head[c][1]]) {
		case exitColumn:
			if outcomeOf(line[s[0]:s[1]], true) != passCell {
				return nil
			}
			exited = true
		case resultColumn:
			out = append(out, s)
		}
	}
	if !exited {
		return nil
	}
	return out
}

// passNote is a remark that repeats the pass and holds nothing against it.
func passNote(cell string) bool {
	if strings.ContainsAny(cell, "<>&\\~") || strings.ContainsFunc(cell, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) {
		return false
	}
	t := strings.Trim(columnWord(cell), "`*_ ")
	return passWordRe.MatchString(t) && !holdWordRe.MatchString(t) && !holdKeyRe.MatchString(t) && !contrastRe.MatchString(t)
}

// ran sorts the row keys of the last entry into those that plainly passed and the rest. backed are the rest that a runner's own row
// of the same key passed, and that only repeat it.
func (r *record) ran(lines []evidenceLine, tables []evidenceTable, last int) (clean, bad, backed map[string]bool, ok bool) {
	clean, bad, backed = map[string]bool{}, map[string]bool{}, map[string]bool{}
	byRunner, unbacked := map[string]bool{}, map[string]bool{}
	for _, t := range tables {
		if t.head <= last {
			continue
		}
		shown := t.head-1 == last || blank(r.lines[t.head-1])
		for i := t.head; i < t.end; i++ {
			shown = shown && r.live[i] && strings.HasPrefix(r.lines[i], "|")
		}
		headLine := r.lines[t.head]
		head := cellSpans(headLine)
		for n := t.head + 2; n < t.end; n++ {
			key := lines[n].key
			if key == "" {
				return nil, nil, nil, false
			}
			passed, other, runner, noted, seen := false, false, false, shown, false
			for c, s := range cellSpans(r.lines[n]) {
				name, cell := headLine[head[c][0]:head[c][1]], r.lines[n][s[0]:s[1]]
				role, bare := roleOf(name), strings.TrimSpace(cell)
				if t.aside[c] || role == expectColumn || columnWord(name) == "output" && digestRe.MatchString(bare) ||
					columnWord(name) == "base" && baseStateRe.MatchString(bare) {
					continue
				}
				state := outcomeOf(cell, role == exitColumn)
				if role == otherColumn && state != noOutcome {
					state = otherCell
				}
				switch state {
				case passCell:
					passed, seen = true, true
					runner = runner || role == resultColumn && passCellRe.MatchString(bare)
				case otherCell:
					other = true
					if role == otherColumn || !passNote(cell) {
						noted = false
					} else {
						seen = true
					}
				}
			}
			if shown && passed && !other {
				clean[key] = true
				byRunner[key] = byRunner[key] || runner
			} else {
				bad[key] = true
				unbacked[key] = unbacked[key] || !noted || !seen
			}
		}
	}
	for k := range bad {
		if byRunner[k] && !unbacked[k] {
			backed[k] = true
		}
	}
	return clean, bad, backed, true
}

func (r *record) cleanRun(lines []evidenceLine, tables []evidenceTable, last int) bool {
	clean, bad, backed, ok := r.ran(lines, tables, last)
	if !ok || len(clean)+len(backed) == 0 {
		return false
	}
	for k := range bad {
		if !backed[k] {
			return false
		}
		clean[k] = true
	}
	for k := range clean {
		if holdKeyRe.MatchString(k) || holdWordRe.MatchString(k) {
			return false
		}
	}
	return true
}

func keyOf(id string) string { return rowKey("#", briefdoc.NormalizeRowID(id)) }
