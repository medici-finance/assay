package board

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

// passRun is the latest strict PASS of an Evidence section: its rows, and the Verified cell they earn.
type passRun struct {
	runner, sha string
	cell        string // the runner cell its rows agree on
	stamp       string // "" with stampErr when no cell may be derived
	stampErr    error
	text        string
	start       int    // the span's first line in the Evidence without comments
	rows        []int  // the dated rows in text
	marks       []int  // its dated rows and verdict line there
	landing     string // the commit that brought a version 2 run's records to main
}

const readSet = `\(reads (?:sha256:[0-9a-f]{64}|could-not-check: (?:no read-set recorder in this build|` +
	`recorder is Linux-only \([a-z0-9]+\)|the brief is outside the checkout being verified))\)`

var (
	verdictWordRe     = regexp.MustCompile(`VERIFY:[ \t]*([A-Z][A-Z-]*)`)
	runnerCellRe      = regexp.MustCompile(`^(\S+) @ ([0-9a-fA-F]{7,40})\b(.*)$`)
	qualifierRe       = regexp.MustCompile(`^\s*\(([^()]*)\)`)
	readSetRe         = regexp.MustCompile("^" + readSet)
	readSetAnyRe      = regexp.MustCompile(" " + readSet)
	treeRe            = regexp.MustCompile(`^[^()\s]*`)
	describesRunnerRe = regexp.MustCompile(`^(?:model verifier|model verifier [a-z0-9][a-z0-9.-]*|[a-z0-9][a-z0-9.-]* verifier|[a-z0-9][a-z0-9.-]*, (?:any|strong) tier)$`)
)

// runRefusal is a verdict on what was read; any other error means that it could not be read.
type runRefusal struct{ text string }

func (r *runRefusal) Error() string { return r.text }

func refusing(format string, a ...any) error {
	return &runRefusal{fmt.Sprintf("refusing: "+format, a...)}
}

func isRefusal(err error) bool { return errors.As(err, new(*runRefusal)) }

// runnerDispute is a refusal because the rows of a run do not name one runner.
type runnerDispute struct{ error }

func (d runnerDispute) Unwrap() error { return d.error }

// verdictWord is one VERIFY word of the record; struck ones never decide.
type verdictWord struct {
	line           int
	word           string
	strict, struck bool
}

func verdictWords(lines []string) (words []verdictWord) {
	fenced := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			fenced = !fenced
			continue
		}
		if fenced || strings.HasPrefix(trimmed, ">") {
			continue
		}
		for _, span := range briefdoc.StrikethroughRe.FindAllString(line, -1) {
			for _, m := range verdictWordRe.FindAllStringSubmatch(inlineCodeRe.ReplaceAllString(span, ""), -1) {
				words = append(words, verdictWord{line: i, word: m[1], struck: true})
			}
		}
		line = inlineCodeRe.ReplaceAllString(briefdoc.StrikethroughRe.ReplaceAllString(line, ""), "")
		strict := map[int]bool{}
		for _, m := range boldVerdictRe.FindAllStringSubmatchIndex(line, -1) {
			strict[m[0]+2] = line[m[2]:m[3]] == "PASS"
		}
		for _, m := range verdictWordRe.FindAllStringSubmatchIndex(line, -1) {
			words = append(words, verdictWord{line: i, word: line[m[2]:m[3]], strict: strict[m[0]]})
		}
	}
	return words
}

// runSpan bounds the latest run: from the line after the verdict before it to its own verdict line.
func runSpan(evidence string, passOnly bool) (lines []string, start, end int, err error) {
	stripped, open := stripComments(evidence)
	if open >= 0 {
		return nil, 0, 0, refusing("%s", "Evidence carries an unterminated <!-- — the record cannot be read as written")
	}
	lines = strings.Split(stripped, "\n")
	words := verdictWords(lines)
	at := len(words) - 1
	for at >= 0 && words[at].struck {
		at--
	}
	if at < 0 {
		return nil, 0, 0, refusing("verdict mismatch: Evidence records no VERIFY verdict")
	}
	last := words[at]
	if passOnly && last.word != "PASS" {
		return nil, 0, 0, refusing("verdict mismatch: the latest recorded verdict is VERIFY: %s, not PASS", last.word)
	}
	if passOnly && !last.strict {
		return nil, 0, 0, refusing("%s", "non-strict PASS: the latest verdict is not the strict **VERIFY: PASS** marker — record the canonical bold marker; the gate is not loosened")
	}
	for _, w := range slices.Backward(words[:at]) {
		if w.line < last.line {
			start = w.line + 1
			break
		}
	}
	if after, _ := datedRows(lines[last.line+1:]); len(after) > 0 {
		return nil, 0, 0, refusing("runner mismatch: %d Date/Runner row(s) follow the latest PASS — record each run's rows after the previous verdict and before its own", len(after))
	}
	if len(markedLines(stripped, verificationTable)) > 0 {
		for _, line := range strings.Split(withoutCode(stripped), "\n")[last.line+1:] {
			line = strings.TrimSpace(briefdoc.StrikethroughRe.ReplaceAllString(line, ""))
			if line != "" && !strings.HasPrefix(line, ">") {
				return nil, 0, 0, refusing("%s", "protected table: live content follows the latest PASS; complete the current run before closing")
			}
		}
	}
	return lines, start, last.line, nil
}

type datedRow struct{ date, runner string }

// datedRows are the rows of tables that have Date and Runner columns and are keyed by row.
func datedRows(lines []string) (rows []datedRow, at []int) {
	inTable, trail := false, 0
	for i := 0; i < len(lines); i++ {
		if !isTableRow(lines[i]) {
			inTable = false
			continue
		}
		if isRuleLine(lines[i]) {
			continue
		}
		cells := splitRow(strings.TrimSpace(lines[i]))
		if i+1 < len(lines) && isRuleLine(lines[i+1]) {
			for j := range cells {
				cells[j] = lower(cells[j])
			}
			runner := lastIndex(cells, "runner")
			trail = len(cells) - 1 - max(runner, 0)
			inTable = runner >= 0 && slices.Contains(cells, "date") && lastIndex(cells, "#", "item", "row") >= 0
			i++
			continue
		}
		if n := len(cells); inTable && n >= 2+trail {
			rows = append(rows, datedRow{strings.TrimSpace(cells[n-2-trail]), withoutReadSet(strings.TrimSpace(cells[n-1-trail]))})
			at = append(at, i)
		}
	}
	return rows, at
}

func withoutReadSet(cell string) string {
	first := strings.IndexByte(cell, '(')
	if first < 1 || cell[first-1] != ' ' {
		return cell
	}
	if m := readSetRe.FindString(cell[first:]); m != "" {
		return cell[:first-1] + cell[first+len(m):]
	}
	return cell
}

// readRun reads the rows between two lines as one run, which must agree on day, runner and commit.
func (v *View) readRun(lines []string) (p passRun, err error) {
	rows, at := datedRows(lines)
	if len(rows) == 0 {
		return p, refusing("runner mismatch: no Date/Runner rows are recorded for the latest PASS")
	}
	for i, l := range lines {
		if !slices.Contains(at, i) && isTableRow(l) && (EvidenceRow{Text: l}).witness() != nil {
			return p, runnerDispute{refusing("run boundary: an execution witness row of the latest PASS span sits outside a Date/Runner table keyed by row: %q", strings.TrimSpace(l))}
		}
	}
	date := rows[0].date
	if !dayRe.MatchString(date) {
		return p, refusing("bad date: the latest PASS is dated %q, not YYYY-MM-DD", date)
	}
	if _, ok := isoDate(date); !ok {
		return p, refusing("bad date: the latest PASS is dated %q, not a calendar date", date)
	}
	if today := v.now.UTC().Format(time.DateOnly); date > today {
		return p, refusing("bad date: the latest PASS is dated %s, after today (%s UTC)", date, today)
	}
	cells := make([]runnerCell, len(rows))
	for i, r := range rows {
		m := runnerCellRe.FindStringSubmatch(r.runner)
		switch {
		case unmark(r.date) == "" || r.runner == "":
			return p, refusing("runner mismatch: a row of the latest PASS has no Date or Runner")
		case m == nil:
			return p, refusing("sha mismatch: runner %q does not read <login> @ <sha>", r.runner)
		case r.date != date:
			return p, refusing("date mismatch: rows of the latest PASS carry %q and %q", date, r.date)
		}
		cells[i] = readRunnerCell(m)
	}
	tail := ""
	if p.sha, tail, err = agreeRunner(cells); err != nil {
		return p, runnerDispute{err}
	}
	p.cell = cells[0].login + " @ " + p.sha + tail
	p.runner, p.text, p.rows = cells[0].login, strings.Join(lines, "\n"), at
	p.stamp, p.stampErr = derivedStamp(date, p.runner, p.sha, tail)
	return p, nil
}

// latestPass reads the latest PASS. When the whole span is not one run, the last entry in it may still be.
func (v *View) latestPass(evidence string) (passRun, error) {
	p, _, err := v.passAs(evidence, v.readRun)
	return p, err
}

// creditedPass is latestPass, also reading a run of version 2 witnesses by the records coverage released.
func (v *View) creditedPass(evidence string, cover briefCoverage) (passRun, error) {
	p, _, err := v.passAs(evidence, func(lines []string) (passRun, error) {
		if rows, at := datedRows(lines); len(rows) > 0 && readRecordCell(rows[0].runner).recorded {
			return v.recordRun(lines, rows, at, cover)
		}
		return v.readRun(lines)
	})
	return p, err
}

func (v *View) recordRun(lines []string, rows []datedRow, at []int, cover briefCoverage) (p passRun, err error) {
	if !cover.Released {
		return p, refusing("coverage is not released for the v2 PASS")
	}
	byRecord, ids := map[string]claim{}, map[string]bool{}
	for _, c := range cover.Claims {
		cell := recordCell{}
		if c.latest != nil {
			cell = readRecordCell(c.latest.cells[5])
		}
		if _, twice := byRecord[cell.record]; twice || ids[c.row] || !objectIDRe.MatchString(c.landing) || !hexDigestRe.MatchString(cell.record) {
			return p, refusing("v2 PASS has no unambiguous released record provenance")
		}
		ids[c.row], byRecord[cell.record] = true, c
	}
	date := rows[0].date
	switch _, real := isoDate(date); {
	case len(rows) != len(byRecord):
		return p, refusing("v2 PASS rows differ from its released record set")
	case !dayRe.MatchString(date):
		return p, refusing("bad date: the latest PASS is dated %q, not YYYY-MM-DD", date)
	case !real:
		return p, refusing("bad date: the latest PASS has no calendar date")
	case date > v.now.UTC().Format(time.DateOnly):
		return p, refusing("bad date: the latest PASS is after today")
	}
	first := recordCell{}
	for i, r := range rows {
		cell := readRecordCell(r.runner)
		c, known := byRecord[cell.record]
		if !known || !r.dated() || r.date != date || !cell.recorded || cell.malformed || strings.TrimSpace(c.latest.cells[4]) != date ||
			readRecordCell(c.latest.cells[5]) != cell {
			return p, refusing("v2 PASS rows do not match one released run")
		}
		if i == 0 {
			first, p.landing = cell, c.landing
		}
		if c.landing != p.landing || cell.who != first.who || cell.cr != first.cr {
			return p, refusing("v2 PASS mixes record landings, runners or change requests")
		}
		delete(byRecord, cell.record)
	}
	p.runner, p.text, p.rows = first.who, strings.Join(lines, "\n"), at
	p.stampErr = refusing("v2 coverage provenance supplies no Verified-cell write stamp")
	return p, nil
}

// passAs reads the latest PASS with read, from the start of its span or from the last entry heading in it.
func (v *View) passAs(evidence string, read func(lines []string) (passRun, error)) (p passRun, from int, err error) {
	lines, start, end, err := runSpan(evidence, true)
	if err != nil {
		return p, 0, err
	}
	from = start
	if p, err = read(lines[start:end]); err != nil {
		at, ok := runFrom(lines, start, end)
		if !ok || at == start {
			return passRun{}, 0, err
		}
		later, laterErr := read(lines[at:end])
		if laterErr != nil {
			return passRun{}, 0, err
		}
		p, from, err = later, at, nil
	}
	p.start = start
	for _, at := range p.rows {
		p.marks = append(p.marks, from+at)
	}
	p.marks = append(p.marks, end)
	return p, from, nil
}

// verifier is who ran the latest PASS and when, even where the runner cells do not name a commit; empty when they disagree.
func (v *View) verifier(evidence string) (date, runner string) {
	_, _, err := v.passAs(evidence, func(lines []string) (passRun, error) {
		rows, _ := datedRows(lines)
		if p, err := v.readRun(lines); err == nil {
			date, runner = rows[0].date, p.cell
			return p, nil
		}
		no := refusing("runner mismatch")
		if len(rows) == 0 || !dayRe.MatchString(rows[0].date) || rows[0].date > v.now.UTC().Format(time.DateOnly) || runnerCellRe.MatchString(rows[0].runner) {
			return passRun{}, no
		}
		if _, ok := isoDate(rows[0].date); !ok || slices.ContainsFunc(rows, func(r datedRow) bool { return !r.dated() || r != rows[0] }) {
			return passRun{}, no
		}
		date, runner = rows[0].date, rows[0].runner
		return passRun{}, nil
	})
	if err != nil {
		return "", ""
	}
	return date, runner
}

// runnerCell is "login @ sha" and what follows: a tree mark and bracketed qualifiers.
type runnerCell struct {
	cell, login, sha, tail, tree string
	quals                        []string
	clean                        bool
}

func readRunnerCell(m []string) runnerCell {
	c := runnerCell{cell: m[0], login: m[1], sha: m[2], tail: m[3], tree: treeRe.FindString(m[3]), clean: true}
	for rest := c.tail[len(c.tree):]; rest != ""; {
		q := qualifierRe.FindStringSubmatch(rest)
		if q == nil {
			if strings.TrimSpace(rest) != "" {
				c.clean, c.quals = false, nil
			}
			break
		}
		c.quals = append(c.quals, q[1])
		rest = rest[len(q[0]):]
	}
	return c
}

func namesSource(q string) bool { return in(q, "forge-identity", "ci-env", "git-config") }

// identity is the qualifiers that say who ran it, not how it was described or found out.
func (c runnerCell) identity() string {
	return strings.Join(slices.DeleteFunc(slices.Clone(c.quals), func(q string) bool { return describesRunnerRe.MatchString(q) || namesSource(q) }), "\x00")
}

func sameCommit(a, b string) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	return a == b || len(a) >= 12 && strings.HasPrefix(b, a)
}

// agreeRunner is the commit and qualifiers all the rows share.
func agreeRunner(cells []runnerCell) (sha, tail string, err error) {
	for _, c := range cells {
		if len(c.sha) > len(sha) {
			sha = c.sha
		}
	}
	first, same := cells[0], true
	differ := func(c runnerCell) error {
		return refusing("runner mismatch: rows of the latest PASS read %q and %q", first.cell, c.cell)
	}
	for _, c := range cells {
		switch {
		case c.login != first.login:
			return "", "", refusing("runner mismatch: rows of the latest PASS name %q and %q", first.login, c.login)
		case !sameCommit(strings.ToLower(c.sha), strings.ToLower(sha)):
			return "", "", refusing("sha mismatch: rows of the latest PASS name %s and %s", sha, c.sha)
		case !sameCommit(c.sha, sha):
			return "", "", differ(c)
		case c.tail != first.tail && (!c.clean || !first.clean || c.tree != first.tree):
			return "", "", differ(c)
		}
		same = same && c.tail == first.tail
	}
	if same {
		return sha, first.tail, nil
	}
	source := ""
	for _, c := range cells {
		if c.identity() != first.identity() {
			return "", "", differ(c)
		}
		for _, q := range c.quals {
			if namesSource(q) {
				if source != "" && q != source {
					return "", "", refusing("runner mismatch: rows of the latest PASS record identity sources %q and %q", source, q)
				}
				source = q
			}
		}
	}
	tail = first.tree
	for _, q := range first.quals {
		if !slices.ContainsFunc(cells, func(c runnerCell) bool { return !slices.Contains(c.quals, q) }) {
			tail += " (" + q + ")"
		}
	}
	return sha, tail, nil
}

// derivedStamp is the Verified cell a run earns; a qualifier naming a human is dropped, as only the gate may write one.
func derivedStamp(date, login, sha, tail string) (string, error) {
	kept := ""
	for tail != "" {
		q := qualifierRe.FindStringSubmatch(tail)
		if q == nil {
			kept += tail
			break
		}
		if !strings.Contains(strings.ToLower(q[1]), "human:") {
			kept += " (" + q[1] + ")"
		}
		tail = tail[len(q[0]):]
	}
	stamp := strings.TrimSpace(date + " " + login + " @ " + sha + kept)
	if strings.Contains(strings.ToLower(stamp), "human:") {
		return "", refusing("human-stamp: the derived stamp %q carries a `human:` token — the sole human: writer is verify-gate-close.yml", stamp)
	}
	return stamp, nil
}
