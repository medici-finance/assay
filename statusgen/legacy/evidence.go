package legacy

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
)

// words is the closed vocabulary of a result cell's first word. Anything else is unknown.
var words = map[string]fact.Result{
	"pass": fact.Pass, "passed": fact.Pass, "checked-clean": fact.Pass,
	"fail": fact.Fail, "failed": fact.Fail, "checked-failed": fact.Fail,
	"could-not-run": fact.Held, "could-not-check": fact.Held, "held": fact.Held, "blocked": fact.Held,
	"deferred": fact.Held, "skip": fact.Held, "skipped": fact.Held, "unrun": fact.Held, "not-run": fact.Held,
	"author-added": fact.Held,
}

// binding words hold their row even when another row of the same run passed.
var binding = map[string]bool{"held": true, "could-not-check": true, "blocked": true}

// entry is one recorded run while it is being read: rows that share a runner, a
// commit and the verdict that closes them.
type entry struct {
	who      stamp
	at       time.Time
	dated    bool // a cell or heading gave a day
	inferred bool // the day came from a heading
	exact    bool // a bracket gave the time
	section  int  // line of the heading it stands under
	rows     []resultRow
	verdict  fact.Result
	ids      []string // run ids its attestation and bracket lines name
	tree     string
	from     []int    // lines beside its rows that say something of it
	born     *Version // the first one that holds a row of it; nil when nobody looked, or none does
}

type resultRow struct {
	fact.CheckResult
	line    int
	head    int  // the line that says what its cells mean
	witness bool // the runner's own shape: exit and digest in their own cells
	binding bool
	asked   *fact.Check // what it answered, when that is known
	exit    bool        // it passed only because its check asked for exit 0
	key     string      // what tells the row apart from others, in every version of the file
	other   string      // why the row may not speak for the check its number names
	shown   bool        // it records the exit code that its script only printed
	unread  bool        // nobody can read its result, and nothing in it speaks against the check
}

var verdictRe = regexp.MustCompile(`VERIFY:[ \t]*([A-Z][A-Za-z-]*)`)

// refusals are the verdict words that hold a run. A qualified word such as PASS-with-notes is
// neither a pass nor a refusal, so nobody can say what it decides.
var refusals = map[string]bool{"BLOCKED": true, "HELD": true, "PARTIAL": true, "COULD-NOT-CHECK": true, "COULD-NOT-RUN": true, "EVIDENCE-ONLY": true}

// evidence is the one reader of an Evidence section, whatever its table shape.
// Rows stay open until a verdict closes them. A verdict belongs to the rows above
// it, or, when its own heading has rows below it, to those.
type evidence struct {
	checks  map[string]verifyRow
	hashes  map[string]string // of checks, once each: hundreds of rows can bind to one
	who     map[string]stamp  // runner cells already read
	entries []*entry
	open    []*entry // rows no verdict has closed yet
	closed  []*entry // what the last verdict closed

	line           int // the one being read
	section, level int // line and level of the heading that starts this entry
	secDate        time.Time
	dated          bool

	said    []string     // the section's text so far
	words   []string     // every verdict as it is written
	waiting *fact.Result // a verdict read before its rows
	stood   int          // the line of that verdict
	below   bool         // rows of its own section have followed it
	torn    bool         // a row holds a broken comment: the open run cannot be counted

	tables []table // the tables that are runs, for the converter
	prob   []string
}

func (e *evidence) problem(class, format string, a ...any) {
	e.prob = append(e.prob, class+": "+fmt.Sprintf(format, a...))
}

func readEvidence(lines []string, rows []verifyRow) *evidence {
	e := &evidence{checks: map[string]verifyRow{}, hashes: map[string]string{}, who: map[string]stamp{}, section: -1}
	for _, r := range rows {
		e.checks[r.ID] = r
	}
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		if strings.TrimSpace(l) == "" {
			continue
		}
		e.line = i
		if t, ok := readTable(lines, i); ok {
			if e.waiting != nil && isRun(t) && e.nextSectionOwns(t, lines[t.to:]) {
				e.flush()
			}
			e.table(t)
			i = t.to - 1
			continue
		}
		if fact.IsRow(l) {
			t, ok := headless(lines, i)
			if ok {
				e.table(t)
			} else if len(t.rows) > 0 {
				e.problem("evidence-headless", "a table of %d rows has no header and does not have the shape a run is written in", len(t.rows))
			}
			i = t.to - 1
			continue
		}
		if n, text := heading(l); n > 0 {
			if e.level == 0 || n <= e.level {
				e.flush()
				e.section, e.level, e.closed, e.said = i, n, nil, nil
				e.secDate, e.dated = anyDate(text)
			}
		}
		e.said = append(e.said, l)
		e.receipt(l)
		e.verdictLine(l)
	}
	e.flush()
	return e
}

const notShown = "the script exits 0 whatever happens and the row does not show the code it printed"

// witnessHead is the header the runner writes, with the optional base column last.
var witnessHead = []string{"#", "command", "result", "output", "date", "runner", "base"}

// headless reads table lines that have lost their header or separator. They are a run only when
// every row has the runner's own shape: a row id, a command, a result word, a digest, a day and
// a runner at a commit, each in its own cell.
func headless(lines []string, from int) (t table, ok bool) {
	t.from, t.to = from, from
	for ; t.to < len(lines) && fact.IsRow(lines[t.to]); t.to++ {
		if isSeparator(lines[t.to]) {
			continue
		}
		if t.to+1 < len(lines) && isSeparator(lines[t.to+1]) && len(t.rows) > 0 {
			break
		}
		line := lines[t.to]
		at := fact.CellsAt(line)
		if len(at) > 6 {
			at = rejoin(line, at, 6+strings.Count(line, "| base="))
		}
		t.rows = append(t.rows, row{t.to, fact.CellTexts(line, at)})
	}
	if n := len(t.rows); n > 0 && slices.EqualFunc(t.rows[0].cells, witnessHead[:min(len(t.rows[0].cells), 7)], strings.EqualFold) {
		t.rows = t.rows[1:]
	}
	for _, r := range t.rows {
		if !witnessed(r.cells) || len(r.cells) != len(t.rows[0].cells) {
			return t, false
		}
	}
	if len(t.rows) == 0 {
		return t, false
	}
	t.head = witnessHead[:len(t.rows[0].cells)]
	return t, true
}

func witnessed(c []string) bool {
	if len(c) != 6 && (len(c) != 7 || !strings.HasPrefix(c[6], "base=")) || !rowIDRe.MatchString(c[0]) || c[1] == "" {
		return false
	}
	word, quoted := leadWord(c[2])
	digest, isDigest := strings.CutPrefix(c[3], "sha256:")
	_, err := time.Parse(time.DateOnly, c[4])
	who := parseStamp(c[5])
	return words[word] != fact.Unknown && !quoted && isDigest && isHex(digest, 12, 64) && err == nil && who.name != "" && who.commit+who.dirty != ""
}

var rowIDRe = regexp.MustCompile(`^[0-9]{1,3}[a-z]?$`)

// receipt reads the machine-written lines that name the run they stand beside.
func (e *evidence) receipt(l string) {
	kind, rest, ok := strings.Cut(l, ":")
	if !ok || kind != "Verification-Attestation" && kind != "Admission-Bracket" {
		return
	}
	src, id := field(rest, "source"), field(rest, "run")
	var hit *entry
	for _, r := range e.open {
		if agree(r.who.commit, src) && src != "" {
			hit = r
		}
	}
	if hit == nil {
		return // an attestation with no rows of its commit adds nothing a row could use
	}
	hit.from = append(hit.from, e.line)
	hit.who.commit, hit.ids = strings.ToLower(src), append(hit.ids, id)
	if kind == "Admission-Bracket" {
		hit.tree = field(rest, "tree")
		if at, err := time.Parse(time.RFC3339, field(rest, "closed")); err == nil {
			hit.at, hit.dated, hit.exact, hit.inferred = at, true, true, false
		}
		return
	}
	hit.who.model, hit.who.tier = cmp.Or(field(rest, "model"), hit.who.model), cmp.Or(field(rest, "tier"), hit.who.tier)
}

// verdictLine reads VERIFY: tokens outside code spans and struck text. PASS counts
// only where it is the statement itself: bold, leading its line, or in a heading.
func (e *evidence) verdictLine(l string) {
	t := strings.TrimSpace(l)
	if !strings.Contains(t, "VERIFY:") || t[0] == '>' {
		return
	}
	t = unstruck(unquoted(t))
	level, _ := heading(t)
	var last fact.Result
	found := false
	for _, m := range verdictRe.FindAllStringSubmatchIndex(t, -1) {
		word := strings.TrimRight(t[m[2]:m[3]], "-")
		switch {
		case word == "PASS":
			lead := strings.Trim(t[:m[0]], "#*_- ")
			if level == 0 && lead != "" && !strings.HasSuffix(t[:m[0]], "**") {
				continue
			}
			last = fact.Pass
		case word == "FAIL" || strings.HasPrefix(word, "FAIL-"):
			last = fact.Fail
		case refusals[word]:
			last = fact.Held
		default:
			last = fact.Unknown
			e.problem("verdict-word", "%s is not a verdict", word)
		}
		found = true
		e.words = append(e.words, word)
	}
	if !found {
		return
	}
	switch {
	case level == 0 && (slices.ContainsFunc(e.open, func(r *entry) bool { return r.section == e.section }) || e.above()):
		e.close(last, e.line)
		e.waiting = nil
	case level == 0 && len(e.open) == 0 && len(e.closed) > 0 && e.waiting == nil:
		// A second verdict over the same rows: a refusal stands, a pass needs a run of its own, and
		// neither takes a failure back.
		for _, r := range e.closed {
			if r.verdict != last && last == fact.Pass {
				last = fact.Unknown
			}
			if r.verdict != fact.Fail {
				r.verdict = last
			}
			r.from = append(r.from, e.line)
		}
	default:
		e.waiting, e.stood, e.below = &last, e.line, false
	}
}

// above reports that the rows still open stand over this section's heading and are the run it
// describes: the section names their commit. Otherwise a verdict waits for rows of its own.
func (e *evidence) above() bool {
	if len(e.open) == 0 {
		return false
	}
	c := e.open[len(e.open)-1].who.commit
	return len(c) >= 7 && strings.Contains(strings.Join(e.said, "\n"), c[:7])
}

// nextSectionOwns reports a table written over the heading that describes it: this section does
// not name the commit its rows ran on, and the one below does.
func (e *evidence) nextSectionOwns(t table, below []string) bool {
	who := max(t.col("runner"), t.col("date / runner", "date · runner", "date/runner", "date, runner"))
	if who < 0 || len(t.rows) == 0 {
		return false
	}
	c := parseStamp(t.rows[0].at(who)).commit
	if len(c) < 7 || strings.Contains(strings.Join(e.said, "\n"), c[:7]) {
		return false
	}
	started := false
	for _, l := range below {
		if n, _ := heading(l); n > 0 && n <= max(e.level, 1) || n > 0 && e.level == 0 {
			if started {
				return false
			}
			started = true
		}
		if started && strings.Contains(l, c[:7]) {
			return true
		}
	}
	return false
}

// flush settles a verdict that was waiting for rows when its section ends.
func (e *evidence) flush() {
	if e.waiting == nil {
		if n := len(e.open); n > 0 && e.open[n-1].section == e.section {
			e.fold(slices.Clone(e.open))
			e.open = slices.DeleteFunc(e.open, func(r *entry) bool { return !slices.Contains(e.entries, r) })
		}
		return
	}
	switch {
	case len(e.open) > 0:
		e.close(*e.waiting, e.stood)
	case e.dated:
		e.entries = append(e.entries, &entry{at: e.secDate, dated: true, inferred: true, verdict: *e.waiting, from: []int{e.stood, e.section}})
	default:
		e.problem("verdict-without-rows", "a verdict of %s has no rows and no date", *e.waiting)
	}
	e.waiting = nil
}

func unstruck(s string) string {
	for {
		i := strings.Index(s, "~~")
		if i < 0 {
			return s
		}
		j := strings.Index(s[i+2:], "~~")
		if j < 0 {
			return s
		}
		s = s[:i] + strings.Repeat(" ", j+4) + s[i+j+4:]
	}
}

// close gives a verdict to the open rows of the latest section that has any; rows left
// open before that never had one. A refusal holds every run it stands over. A pass needs
// one run to stand over, and passes none of several.
func (e *evidence) close(v fact.Result, line int) {
	var own []*entry
	for _, r := range e.open {
		if r.section == e.open[len(e.open)-1].section {
			own = append(own, r)
		}
	}
	own = e.fold(own)
	e.closed, e.open = own, nil
	if e.torn && v == fact.Pass {
		v = fact.Unknown
	}
	e.torn = false
	if v == fact.Pass && len(own) > 1 {
		e.problem("verdict-over-several-runs", "one PASS stands over %d runs", len(own))
		return
	}
	for _, r := range own {
		r.verdict, r.from = v, append(r.from, line)
	}
}

// fold gives hand tables without a commit to the one witnessed run they stand beside: they
// describe the same rows again. With no such run, or several, every table stays its own.
func (e *evidence) fold(own []*entry) []*entry {
	var lead *entry
	for _, r := range own {
		if r.who.commit != "" || r.who.dirty != "" || slices.ContainsFunc(r.rows, func(x resultRow) bool { return x.witness }) {
			if lead != nil {
				return own
			}
			lead = r
		}
	}
	if lead == nil {
		return own
	}
	return slices.DeleteFunc(own, func(r *entry) bool {
		other := r.who.by.Kind == "human" || r.who.by.Login != "" && r.who.by.Login != lead.who.by.Login
		if r == lead || other || r.dated && !near(lead.at, r.at, true) {
			return false
		}
		lead.rows, lead.from = append(lead.rows, r.rows...), append(lead.from, r.from...)
		e.entries = slices.DeleteFunc(e.entries, func(x *entry) bool { return x == r })
		return true
	})
}

// baseResult reads `base=<commit> <state> …`: what the check said on the tree before the change.
// Only red and green are answers.
func baseResult(cell string) fact.Result {
	f := strings.Fields(cell)
	if len(f) < 2 {
		return fact.Unknown
	}
	if c, ok := strings.CutPrefix(f[0], "base="); !ok || !isHex(c, 7, 40) {
		return fact.Unknown
	}
	switch f[1] {
	case "red":
		return fact.Fail
	case "green":
		return fact.Pass
	}
	return fact.Unknown
}

func isRun(t table) bool {
	return (t.col(keyNames...) >= 0 || t.col("command") >= 0) && (resultCol(t) >= 0 || t.col("exit", "rc", "exit code") >= 0)
}

func resultCol(t table) int {
	if i := t.col("result", "verdict", "status", "observed", "observed output", "exit / observed", "outcome"); i >= 0 {
		return i
	}
	for i, h := range t.head {
		if strings.HasPrefix(h, "result") || strings.HasPrefix(h, "observed") {
			return i
		}
	}
	return -1
}

func (e *evidence) table(t table) {
	if !isRun(t) {
		return
	}
	e.tables = append(e.tables, t)
	if len(t.rows) == 0 {
		return
	}
	if e.waiting != nil && !e.below {
		e.close(fact.Unknown, e.line) // rows of an earlier section keep no verdict
		e.below = true
	}
	c := columns{key: t.col(keyNames...), cmd: t.col("command"), res: resultCol(t), exit: t.col("exit", "rc", "exit code"),
		out: t.col("output", "key output"), base: t.col("base"), date: t.col("date"), runner: t.col("runner"), width: len(t.head), head: t.from}
	if i := t.col("date / runner", "date · runner", "date/runner", "date, runner"); i >= 0 {
		c.runner = i
	}
	for n, r := range t.rows {
		e.row(c, r, n+1)
	}
}

var keyNames = []string{"#", "row", "item", "row#", "id"}

type columns struct{ key, cmd, res, exit, out, base, date, runner, width, head int }

// row reads one data row. A row wider than its header has an unescaped pipe somewhere: the
// cells after it are found from the right, and a result only when every candidate agrees.
func (e *evidence) row(c columns, r row, n int) {
	id := strings.Trim(r.at(c.key), "`*_ ")
	if id == "" {
		id = strconv.Itoa(n)
	}
	if short, _, ok := strings.Cut(id, " ("); ok && e.checks[short].ID != "" {
		id = short // "3 (as authored)"
	}
	x := resultRow{CheckResult: fact.CheckResult{ID: id}, line: r.line, head: c.head}
	line := strings.Join(r.cells, " ")
	if strings.Contains(line, "~~") {
		live := 0
		for _, cell := range r.cells[1:] {
			if strings.Count(cell, "~~")%2 == 1 {
				live = -len(r.cells) // struck across cells
			} else if !blank(unstruck(cell)) {
				live++
			}
		}
		if live <= 0 {
			if live < 0 || strings.Contains(line, "sha256:") {
				e.problem("result-struck", "row %s is struck out", id)
				e.hold(x)
			}
			return
		}
	}
	if q := unquoted(line); strings.Contains(q, "<!--") || strings.Contains(q, "-->") {
		e.problem("comment-broken", "row %s holds part of a comment", id)
		e.torn = true
		return
	}
	extra := len(r.cells) - c.width
	if extra != 0 {
		e.problem("evidence-width", "row %s has %d cells, its header has %d", id, len(r.cells), c.width)
	}
	if extra < 0 {
		e.hold(x)
		return
	}
	if v, ok := e.checks[id]; ok && c.key >= 0 && c.cmd >= 0 && v.command != "" && v.named(r.at(c.cmd)) {
		if e.hashes[id] == "" {
			e.hashes[id] = v.Hash()
		}
		x.Hash, x.asked = e.hashes[id], &v.Check
	} else if blank(r.at(c.key)) {
		x.other = "it has no number"
	} else if ok {
		x.other = v.otherwise(c, r)
	}
	e.result(&x, r, c, extra)
	if v := e.checks[id]; v.echo != nil {
		text := r.at(c.out)
		if !x.witness {
			text = "exit " + r.at(c.exit) + "\n" + r.at(c.res) + "\n" + text
		}
		x.shown = v.echo.shown(x.Output, text) || c.cmd >= 0 && plainShell(evidenceCommand(r.at(c.cmd))) == plainShell(v.Run)
	}
	if c.base >= 0 {
		x.Base = baseResult(r.at(c.base + extra))
	}
	day, who := "", ""
	if c.date >= 0 {
		day = r.at(c.date + extra)
	}
	if c.runner >= 0 {
		who = r.at(c.runner + extra)
	}
	at, _, ok := leadDate(day)
	if !ok { // the runner cell may lead with the date
		if t, rest, found := leadDate(who); found {
			at, who, ok = t, rest, true
		}
	}
	if blank(who) {
		who = ""
	}
	inferred := !ok && e.dated
	if inferred {
		at, ok = e.secDate, true
	}
	x.key = strings.Join([]string{id, at.Format(time.DateOnly), who, x.Output, code(x.Exit)}, "|")
	s, seen := e.who[who]
	if !seen {
		s = parseStamp(who)
		e.who[who] = s
	}
	e.add(x, s, at, ok, inferred)
}

func code(n *int) string {
	if n == nil {
		return ""
	}
	return strconv.Itoa(*n)
}

// hold puts a row nobody can place on the run being read, so it cannot pass around it.
func (e *evidence) hold(x resultRow) {
	x.binding = true
	if n := len(e.open); n > 0 && e.open[n-1].section == e.section {
		e.open[n-1].rows = append(e.open[n-1].rows, x)
		return
	}
	e.add(x, stamp{}, time.Time{}, false, false)
}

// named reports that an Evidence cell holds the command or the question of the check.
func (v verifyRow) named(cell string) bool {
	cmd := evidenceCommand(cell)
	return cmd == v.command || unescape(cell) == v.command || v.Run != "" && plainShell(cmd) == plainShell(v.Run)
}

func evidenceCommand(cell string) string {
	if ss := spans(cell); len(ss) == 1 {
		return unescape(strings.TrimSpace(strings.TrimPrefix(ss[0].text, "cmd:")))
	}
	if run, _ := command(cell, false); run != "" {
		return unescape(run)
	}
	return unescape(cell)
}

// result reads one row's result and what the runner recorded beside it. A witness keeps
// its result in the third cell; when another column is headed Result, both must agree.
func (e *evidence) result(x *resultRow, r row, c columns, extra int) {
	x.witness = field(r.at(2), "exit") != "" && digest(r.at(3)) != ""
	cells := []string{r.at(c.res)}
	if x.witness && c.res != 2 {
		cells = []string{r.at(2)}
		if c.res >= 0 {
			cells = append(cells, r.at(c.res))
		}
	}
	for i := 1; i <= extra && c.res >= 0; i++ {
		cells = append(cells, r.at(c.res+i))
	}
	if c.res < 0 && !x.witness && c.out >= 0 && stated(r.at(c.out)) { // no column of its own, so the verdict leads the output
		cells[0] = r.at(c.out)
	}
	class, seen := "", false
	for i := range cells {
		cells[i] = strings.TrimPrefix(cells[i], "Verify row "+x.ID+": ")
		if n, rest, ok := strings.Cut(cells[i], ". "); ok && isNumber(n) && stated(rest) {
			cells[i] = rest // the exit code, then the verdict
		}
	}
	for _, cell := range cells {
		v, bind, why := readResult(cell)
		if why != "" {
			class = why
			v = fact.Unknown
		}
		if x.binding = x.binding || bind; !seen {
			x.Result, seen = v, true
		} else if v != x.Result {
			x.Result, x.binding = worse(x.Result, v), true
			if v == fact.Unknown && x.Result == fact.Pass {
				x.Result = fact.Unknown
			}
		}
	}
	if class == "" && x.Result == fact.Fail && laneCredit(r) {
		x.Result = fact.Pass
	}
	cell := cells[0]
	if class != "" {
		if c.res < 0 {
			class = "result-exit-only"
		}
		x.Result = fact.Unknown
		if class != "result-exit-only" {
			e.problem(class, "row %s: %.60q", x.ID, cell)
		} else if why := e.exitRow(x, r, c, cell); why != "" {
			e.problem(class, "%s, row %s: %.60q", why, x.ID, cell)
		}
	}
	code := field(cell, "exit")
	if code == "" && c.exit >= 0 {
		code = strings.Trim(r.at(c.exit), "`* ")
	}
	if code == "" {
		if f := strings.Fields(strings.Trim(cell, "`*_ ")); len(f) > 1 && strings.EqualFold(f[0], "exit") {
			code = strings.Trim(f[1], "`*_,;:. ")
		}
	}
	if n, err := strconv.Atoi(code); err == nil {
		x.Exit = &n
	}
	x.unread = class != "" && x.Result == fact.Unknown && !x.binding && (x.Exit == nil || *x.Exit == 0) &&
		!slices.ContainsFunc(append(cells, r.at(c.out)), refuses)
	x.Sandbox = field(cell, "sandbox")
	x.Output = cmp.Or(digest(r.at(max(c.out, 0))), digest(r.at(3)), digest(cell))
}

// exitRow settles a row that gives an exit code and no verdict: it passes when it says exit 0
// and nothing else, and that is all its check asks for. Otherwise it names what is in the way.
func (e *evidence) exitRow(x *resultRow, r row, c columns, cell string) (why string) {
	said := cell
	if c.res < 0 {
		said = "exit " + r.at(c.exit)
	}
	word, _ := leadWord(said)
	switch {
	case x.Hash == "":
		return "the row does not name the check's command"
	case !e.checks[x.ID].exit:
		return "the check asks for more"
	case word != "exit" && word != "exits" && word != "exited" && word != "rc" || !onlyExit(said):
		return "the row says more"
	case c.out >= 0 && !blank(r.at(c.out)) && !onlyDigest(r.at(c.out)):
		return "the output cell says more"
	}
	x.Result, x.exit = fact.Pass, true
	return ""
}

// refuses reports a cell with any word for a check that failed, or was not run whole.
func refuses(cell string) bool {
	cell = strings.ToLower(cell)
	return refusedRe.MatchString(cell) || slices.ContainsFunc(strings.FieldsFunc(cell, notWord), func(w string) bool {
		v, ok := words[w]
		return ok && v != fact.Pass || lesser(w)
	})
}

var refusedRe = regexp.MustCompile(`\bfail|\berror|could not|cannot|did not|not met|not run|refused|missing|exit(?:s|ed)?[ =]+[1-9]|rc=[1-9]`)

var statedRe = regexp.MustCompile(`^(?:PASS|FAIL)(?: ?[—–:.,;(]|$)|^FAIL `)

// stated reports a cell that opens with a verdict somebody wrote. Test tools print the same
// words, so a bare PASS must stand alone or end its clause.
func stated(cell string) bool {
	return statedRe.MatchString(strings.ReplaceAll(cell, "**", ""))
}

func onlyDigest(cell string) bool {
	h, ok := strings.CutPrefix(strings.Trim(cell, "`* "), "sha256:")
	return ok && isHex(h, 12, 64)
}

// readResult takes the verdict word that leads a cell. Struck text is not the result, and a
// cell that keeps two words, or repeats the struck one, says nothing certain.
func readResult(cell string) (v fact.Result, bind bool, problem string) {
	if strings.Contains(cell, "~~") {
		live, struck := unstruck(cell), ""
		n := 0
		for _, w := range strings.FieldsFunc(strings.ToLower(live), notWord) {
			if _, ok := words[w]; ok {
				n, struck = n+1, w
			}
		}
		old := strings.FieldsFunc(strings.ToLower(cell), notWord)
		times := 0
		for _, w := range old {
			if w == struck {
				times++
			}
		}
		if n != 1 || times != 1 {
			return fact.Unknown, true, "result-struck"
		}
		cell = live
	}
	word, quoted := leadWord(cell)
	if v, ok := words[word]; ok && !quoted {
		return v, binding[word], ""
	}
	switch {
	case blank(cell):
		return fact.Unknown, false, "result-empty"
	case word == "exit" || word == "exits" || word == "rc" || isNumber(strings.Trim(cell, "`*_ ")):
		return fact.Unknown, false, "result-exit-only"
	}
	return fact.Unknown, false, "result-prose"
}

func notWord(r rune) bool { return (r < 'a' || r > 'z') && r != '-' }

func digest(cell string) string {
	i := strings.Index(cell, "sha256:")
	if i < 0 {
		return ""
	}
	h := cell[i+7:]
	n := 0
	for n < len(h) && isHex(h[n:n+1], 1, 1) {
		n++
	}
	if n < 6 {
		return ""
	}
	return cell[i : i+7+n]
}

var laneRe = regexp.MustCompile(`^fail exit=(\d+) (?:sandbox=\S+ )?rule51=pass forge-rc=0 forge-out=sha256:([0-9a-f]{12}) pin=(\S+) cred=(verifier-run-read) cred-digest=(sha256:[0-9a-f]{12}) stamp=sha256:([0-9a-f]{64})(?:\s|$)`)

// laneCredit reports a repository lint that fails offline and passed on the runner's forge
// lane. The stamp binds that pass to this very row, so a copied or edited one counts for nothing.
func laneCredit(r row) bool {
	m := laneRe.FindStringSubmatch(r.at(2))
	if m == nil || len(r.cells) < 6 {
		return false
	}
	s := parseStamp(r.at(5))
	sum := sha256.Sum256([]byte(strings.Join([]string{"rule51-v1", r.at(0), strings.Join(strings.Fields(spanText(r.at(1))), " "), "fail", m[1],
		strings.TrimPrefix(digest(r.at(3)), "sha256:"), s.commit, r.at(4), "pass", "0", m[2], m[3], m[4], m[5]}, "\n")))
	return hex.EncodeToString(sum[:]) == m[6]
}

func spanText(cell string) string {
	if ss := spans(cell); len(ss) > 0 {
		return ss[0].text
	}
	return cell
}

// add puts a row in the open entry of its runner, commit and section run.
func (e *evidence) add(row resultRow, who stamp, at time.Time, dated, inferred bool) {
	for _, r := range e.open {
		if r.who.same(who) && r.dated == dated && near(r.at, at, who.commit != "") {
			if len(who.commit) > len(r.who.commit) {
				r.who.commit = who.commit
			}
			r.rows, r.section = append(r.rows, row), e.section
			return
		}
	}
	n := &entry{who: who, at: at, dated: dated, inferred: inferred, section: e.section, rows: []resultRow{row}}
	if inferred && e.section >= 0 {
		n.from = append(n.from, e.section)
	}
	e.open, e.entries = append(e.open, n), append(e.entries, n)
}

// near reports one run: the same day, or the next when the commit is the same.
func near(a, b time.Time, commit bool) bool {
	d := b.Sub(a.Truncate(24 * time.Hour)).Abs()
	return d == 0 || commit && d <= 24*time.Hour
}

// settle keeps one answer per check: the last witness, or the last hand row when there
// is none. A row that holds the check wins over a pass beside it.
func (r *entry) settle() []fact.CheckResult {
	var out []fact.CheckResult
	at := map[string]int{}
	from := map[string]resultRow{}
	for _, x := range r.rows {
		i, seen := at[x.ID]
		if !seen {
			at[x.ID], from[x.ID] = len(out), x
			out = append(out, x.CheckResult)
			continue
		}
		if p := from[x.ID]; p.binding || p.witness && !x.witness && !x.binding {
			continue
		}
		out[i], from[x.ID] = x.CheckResult, x
	}
	return out
}
