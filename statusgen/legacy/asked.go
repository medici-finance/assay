package legacy

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
)

// Unlinked is the class of a passing row that speaks for no check.
const Unlinked = "evidence-unlinked"

// Asked reports whether an older version asks something other than the file does now; if none
// does, Facts gives the same answer without them.
func Asked(body string, earlier []Version) bool {
	now := verifyText(body)
	return slices.ContainsFunc(earlier, func(v Version) bool { return verifyText(v.Body) != now })
}

// verifyText is the Verify section as written. It looks at headings only: most of a file is Evidence.
func verifyText(body string) string {
	from := -1
	for i := 0; ; {
		n := strings.Index(body[i:], "##")
		if n < 0 {
			break
		}
		start := strings.LastIndexByte(body[:i+n], '\n') + 1
		line, _, _ := strings.Cut(body[start:], "\n")
		if level, title := heading(line); level == 2 && strings.HasPrefix(strings.TrimLeft(line, " \t"), "##") {
			if from >= 0 {
				return body[from:start]
			}
			if isVerify(title) {
				from = min(start+len(line)+1, len(body))
			}
		}
		i = min(start+len(line)+1, len(body))
	}
	if from < 0 {
		return ""
	}
	return body[from:]
}

// asAsked gives each row the hash its check had in the version where the row first appears: a
// check that was reworded afterwards has not been run. A row no version holds is new, and was
// read against the file as it is. With all, every version is read, to learn when each run was
// written down.
func (e *evidence) asAsked(earlier []Version, now string, all bool) {
	if len(earlier) == 0 {
		return
	}
	last := len(earlier)
	for last > 0 && verifyText(earlier[last-1].Body) == now { // from here on the question is today's
		last--
	}
	loose := all
	e.each(func(_ string, _ *entry, x *resultRow) { loose = loose || e.loose(x) })
	if loose {
		last = len(earlier)
	}
	then, first, text := map[string]resultRow{}, map[string]int{}, ""
	asked := make([]map[string]verifyRow, last)
	var rows []verifyRow
	for i, v := range earlier[:last] {
		if t := verifyText(v.Body); i == 0 || t != text {
			text = t
			rows, _, _ = readChecks(mask(strings.Split(t, "\n")))
		}
		lines := strings.Split(v.Body, "\n")
		from, to, ok := section(lines, isEvidence)
		if !ok {
			lines, from, to = nil, 0, 0
		}
		old := readEvidence(mask(lines[from:to]), rows)
		asked[i] = old.checks
		old.each(func(key string, _ *entry, x *resultRow) {
			if _, seen := then[key]; !seen {
				then[key], first[key] = *x, i
			}
		})
	}
	final := map[string]string{} // by check: why its last row speaks for nothing
	e.each(func(key string, r *entry, x *resultRow) {
		if i, ok := first[key]; ok && (r.born == nil || earlier[i].At.Before(r.born.At)) {
			r.born = &earlier[i]
		}
		if old, ok := then[key]; ok && old.asked != nil || !e.loose(x) {
			if ok {
				x.asAsked(old)
			}
		} else {
			if x.other == "" {
				i, seen := first[key]
				x.other = e.unedited(r, x, earlier, asked, i, seen)
			}
			if x.other == "" {
				x.Hash, x.ByNumber = e.checks[x.ID].Hash(), true
			}
		}
		if x.Result == fact.Unknown {
			return
		}
		if delete(final, x.ID); x.Hash == "" && x.Result == fact.Pass && x.other != "" {
			final[x.ID] = x.other
		}
	})
	for _, id := range slices.Sorted(maps.Keys(final)) {
		e.problem(Unlinked, "%s, row %s", final[id], id)
	}
}

func (x *resultRow) asAsked(old resultRow) {
	switch {
	case old.asked == nil && x.asked == nil:
		return
	case old.asked == nil:
		x.Hash = ""
	case x.asked != nil && sameQuestion(*old.asked, *x.asked):
		return
	case old.Hash == x.Hash:
		x.Hash = fact.Digest(*old.asked) // only words differ, and Hash leaves those out
	default:
		x.Hash = old.Hash
	}
	if x.exit { // what it passed was another question
		x.Result, x.exit = old.Result, old.exit
	}
}

// loose reports a row with a result that no command ties to a check of today.
func (e *evidence) loose(x *resultRow) bool {
	return x.Hash == "" && x.Result != fact.Unknown && e.checks[x.ID].ID != ""
}

// unedited lets a row speak for the check its number names when every version of the file, from
// the day of the run to the one that brought the row, asks what the check asks now. It says
// what is in the way otherwise.
func (e *evidence) unedited(r *entry, x *resultRow, earlier []Version, asked []map[string]verifyRow, first int, seen bool) string {
	n := 0
	for _, o := range r.rows {
		if o.ID == x.ID {
			n++
		}
	}
	switch {
	case n > 1:
		return "two rows of one run have its number"
	case !seen:
		return "no commit holds it yet"
	case first == 0:
		return "it came with the first version of the brief"
	}
	from := first - 1
	for r.dated && from > 0 && !earlier[from].At.Before(r.at.Truncate(24*time.Hour)) {
		from--
	}
	for _, then := range asked[from : first+1] {
		switch old, ok := then[x.ID]; {
		case !ok:
			return "the check did not exist on the day of the run"
		case !sameQuestion(old.Check, e.checks[x.ID].Check):
			return "the check was changed after the run"
		}
	}
	return ""
}

// asker knows what each check asked at any time of the brief's history.
type asker struct {
	now     map[string]verifyRow
	earlier []Version
	then    []map[string]verifyRow // by version, once somebody asked
	why     map[string]string      // by check: why its last recorded row speaks for nothing
}

func asking(in Input, rows []verifyRow) *asker {
	return &asker{byID(rows), in.Earlier, make([]map[string]verifyRow, len(in.Earlier)), map[string]string{}}
}

func byID(rows []verifyRow) map[string]verifyRow {
	m := map[string]verifyRow{}
	for _, v := range rows {
		m[v.ID] = v
	}
	return m
}

func (a *asker) at(i int) map[string]verifyRow {
	if a.then[i] == nil {
		t := verifyText(a.earlier[i].Body)
		if i > 0 && a.then[i-1] != nil && t == verifyText(a.earlier[i-1].Body) {
			a.then[i] = a.then[i-1]
		} else {
			rows, _, _ := readChecks(mask(strings.Split(t, "\n")))
			a.then[i] = byID(rows)
		}
	}
	return a.then[i]
}

// unshown unlinks each pass of a script that always exits 0 when nothing in its run shows the
// code the script printed.
func (a *asker) unshown(e *fact.Event, rows []resultRow) {
	for i := range e.Run.Checks {
		if c := &e.Run.Checks[i]; c.Result == fact.Pass && c.Hash != "" && a.now[c.ID].echo != nil &&
			!slices.ContainsFunc(rows, func(x resultRow) bool { return x.ID == c.ID && x.shown }) {
			c.Hash, c.ByNumber, a.why[e.Src+" "+c.ID] = "", false, notShown
		}
	}
}

// link lets the rows of an outcome record, which name their check by number only, speak for it
// when every version of the file that was in force on the day of the run, up to the run, asks
// what the check asks now.
func (a *asker) link(e *fact.Event, ids []string) {
	last := len(a.earlier) - 1
	for last >= 0 && a.earlier[last].At.After(e.At) {
		last--
	}
	from := last
	for from > 0 && !a.earlier[from].At.Before(e.At.Truncate(24*time.Hour)) {
		from--
	}
	for i := range e.Run.Checks {
		c := &e.Run.Checks[i]
		if c.Hash != "" || c.Result == fact.Unknown || !slices.Contains(ids, c.ID) || len(a.earlier) == 0 {
			continue
		}
		now, why := a.now[c.ID], ""
		switch {
		case now.cell == "":
			continue
		case slices.ContainsFunc(e.Run.Checks[:i], func(o fact.CheckResult) bool { return o.ID == c.ID }) || slices.ContainsFunc(e.Run.Checks[i+1:], func(o fact.CheckResult) bool { return o.ID == c.ID }):
			why = "two rows of one run have its number"
		case now.echo != nil && c.Result == fact.Pass:
			why = notShown
		case last < 0:
			why = "the check did not exist on the day of the run"
		}
		for v := from; why == "" && v <= last; v++ {
			if old, ok := a.at(v)[c.ID]; !ok {
				why = "the check did not exist on the day of the run"
			} else if !sameQuestion(old.Check, now.Check) {
				why = "the check was changed after the run"
			}
		}
		if why == "" {
			c.Hash, c.ByNumber = now.Hash(), true
		} else {
			a.why[e.Src+" "+c.ID] = why
		}
	}
}

// unlinked reports the checks whose last answer is a recorded pass that speaks for nothing.
func (a *asker) unlinked(events []fact.Event) (prob []string) {
	last := map[string]string{}
	for _, e := range slices.SortedStableFunc(slices.Values(events), func(x, y fact.Event) int { return x.At.Compare(y.At) }) {
		for _, c := range e.Run.Checks {
			if c.Result == fact.Unknown {
				continue
			}
			if delete(last, c.ID); c.Result == fact.Pass && c.Hash == "" {
				last[c.ID] = a.why[e.Src+" "+c.ID]
			}
		}
	}
	for _, id := range slices.Sorted(maps.Keys(last)) {
		if last[id] != "" {
			prob = append(prob, fmt.Sprintf("%s: %s, row %s", Unlinked, last[id], id))
		}
	}
	return prob
}

// lesser are the words with which a row says that its check was not run, or not whole.
func lesser(w string) bool {
	switch w {
	case "vacuous", "vacuously", "partial", "partially", "skip", "skipped", "could-not-check", "could-not-run", "unrun", "not-run",
		"held", "blocked", "deferred", "instead", "inspection", "simulated", "substituted":
		return true
	}
	return false
}

// otherwise says what in a row speaks against its number: another command, a part of what the
// check asks, or a word for something left out.
func (v verifyRow) otherwise(c columns, r row) string {
	if v.cell == "" {
		return "the check's own row is damaged"
	}
	cell := unescape(r.at(c.cmd))
	asks, ran, whole := commands(v.cell), commands(cell), bare(v.cell)
	if strings.HasPrefix(v.cell, "`") && v.Class != "model" && v.Class != "human" && len(asks) > 1 && !slices.ContainsFunc(asks[1:], startsLower) {
		asks = asks[:1] // the cell opens with its command, and what it quotes after that names no program
	}
	for _, s := range ran {
		if !strings.Contains(whole, bare(s)) {
			return "it shows another command"
		}
	}
	if ss := spans(cell); len(ss) == 1 && strings.TrimSpace(cell[:ss[0].from]+cell[ss[0].to:]) == "" { // the command that ran, as the runner writes it
		if one := bare(ss[0].text); len(asks) > 1 || len(asks) == 1 && bare(asks[0]) != one || len(asks) == 0 && whole != one {
			return "it shows a part of what the check asks"
		}
	} else if run, _ := command(cell, false); run != "" && len(ran) == 0 && !strings.Contains(whole, bare(strings.Fields(run)[0])) {
		return "it shows another command"
	}
	for i, cell := range r.cells {
		if i == c.cmd || i == c.date || i == c.runner || i == c.base {
			continue
		}
		before := ""
		for w := range strings.FieldsFuncSeq(strings.ToLower(unquoted(cell)), func(r rune) bool { return notWord(r) && (r < '0' || r > '9') }) {
			if lesser(w) && !slices.Contains([]string{"not", "no", "non", "never", "nothing", "0"}, before) {
				return "it says the check was not run whole"
			}
			before = w
		}
	}
	return ""
}

// commands are the code spans of a cell that hold more than one word.
func commands(cell string) (out []string) {
	for _, s := range spans(cell) {
		if strings.ContainsAny(s.text, " \t") {
			out = append(out, s.text)
		}
	}
	return out
}

func startsLower(s string) bool { return s[0] >= 'a' && s[0] <= 'z' || plainCommand(s) }

// bare leaves the letters, digits and signs that tell two commands apart, however they are quoted.
func bare(s string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(" \t\\\"'`()^$", r) {
			return -1
		}
		return r
	}, s)
}

// sameQuestion ignores what does not change the question: the class and tags a check is filed
// under, and another way to write the same command.
func sameQuestion(a, b fact.Check) bool {
	words := func(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
	return plainShell(a.Run) == plainShell(b.Run) && words(a.Target) == words(b.Target) && words(a.Text) == words(b.Text) && slices.Equal(a.Expect, b.Expect)
}

// plainShell writes a command one way: one space between words, and double quotes where both
// kinds mean the same.
func plainShell(s string) string {
	var out strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '\\':
			out.WriteByte(c)
			if i++; i < len(s) {
				out.WriteByte(s[i])
			}
		case '\'', '"':
			end := i + 1
			for end < len(s) && s[end] != c {
				if c == '"' && s[end] == '\\' {
					end++
				}
				end++
			}
			if end >= len(s) {
				return out.String() + s[i:]
			}
			in := s[i+1 : end]
			if c == '\'' && !strings.ContainsAny(in, "\"$`\\!") {
				c = '"'
			}
			out.WriteByte(c)
			out.WriteString(in)
			out.WriteByte(c)
			i = end
		case ' ', '\t':
			if n := out.Len(); n > 0 && out.String()[n-1] != ' ' {
				out.WriteByte(' ')
			}
		default:
			out.WriteByte(c)
		}
	}
	return strings.TrimSpace(out.String())
}

// each visits every row with a key of its own: the same row written twice is two rows.
func (e *evidence) each(f func(key string, r *entry, x *resultRow)) {
	n := map[string]int{}
	for _, r := range e.entries {
		for i := range r.rows {
			if x := &r.rows[i]; x.key != "" {
				n[x.key]++
				f(x.key+"|"+strconv.Itoa(n[x.key]), r, x)
			}
		}
	}
}
