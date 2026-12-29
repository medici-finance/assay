package legacy

import (
	"cmp"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
)

// Hidden is the class of problem that may keep checks from being seen at all.
const Hidden = "verify-hidden"

// Facts reads the checks and events of one brief, oldest event first. prob lists what could
// not be read, each as "class: detail". Nothing unread is ever a pass.
func Facts(in Input) (checks []fact.Check, events []fact.Event, prob []string) {
	d := read(in)
	return d.checks, d.events, d.prob
}

// doc is one brief as read, with the places its facts stand in.
type doc struct {
	checks         []fact.Check
	events         []fact.Event
	prob           []string
	said           map[*fact.Run]said
	lines          []string
	verify, runs   []table // line numbers relative to their section
	verifyAt, evAt int     // first line of each section
}

// AskedIn is all of a page's body that Checks looks at.
func AskedIn(body string) string {
	lines := strings.Split(body, "\n")
	from, to, _ := section(lines, isVerify)
	return strings.Join(lines[max(from-1, 0):to], "\n")
}

// Checks reads what one brief asks and nothing of what was answered.
func Checks(body string) []fact.Check {
	d := doc{lines: strings.Split(body, "\n")}
	d.asks()
	return d.checks
}

// asks reads the Verify section.
func (d *doc) asks() (rows []verifyRow) {
	if from, to, ok := section(d.lines, isVerify); ok {
		var p []string
		text, open := masked(d.lines[from:to])
		rows, d.verify, p = readChecks(text)
		if d.verifyAt, d.prob = from, append(d.prob, p...); open != "" {
			d.problem(Hidden, "%s in the Verify section is never closed, so checks below it may be missing; close it", open)
		}
		for _, u := range unplaced(text, d.verify) {
			d.problem(Hidden, "%s in the Verify section is read as no check; put it into a table with the columns Command and Expect", u)
		}
	}
	for _, r := range rows {
		d.checks = append(d.checks, r.Check)
	}
	return rows
}

func read(in Input) (d doc) {
	d.said = map[*fact.Run]said{}
	d.lines = strings.Split(in.Body, "\n")
	rows := d.asks()
	outcomes, p := readOutcomes(in.Outcomes)
	d.prob = append(d.prob, p...)
	if from, to, ok := section(d.lines, isEvidence); ok {
		ev := readEvidence(mask(d.lines[from:to]), rows)
		ev.asAsked(in.Earlier, verifyText(in.Body), slices.ContainsFunc(ev.entries, func(r *entry) bool { return crowds(r, outcomes) }))
		d.evAt, d.runs, d.prob = from, ev.tables, append(d.prob, ev.prob...)
		d.runEvents(in, ev.entries, outcomes, asking(in, rows))
		d.amendments(in, mask(d.lines[from:to]))
	} else {
		d.runEvents(in, nil, outcomes, asking(in, rows))
	}
	d.cellEvents(in)
	d.approvals(in)
	slices.SortStableFunc(d.events, func(a, b fact.Event) int { return a.At.Compare(b.At) })
	d.unread()
	d.stateEvents(in)
	return d
}

// said is where the rows of a run came from, which the run itself does not keep.
type said struct{ tool, unread []string } // ids: recorded by a tool; written by hand and not readable

// unread lets an answer that a tool recorded stand when a later table says of the same check only
// what nobody can read. A run that failed as a whole may mean that very check.
func (d *doc) unread() {
	answered := map[string]time.Time{}
	for i := range d.events {
		e := &d.events[i]
		if e.Kind != fact.KRun {
			continue
		}
		var over []string
		for j := range e.Run.Checks {
			c := &e.Run.Checks[j]
			key := c.ID + " " + c.Hash
			at, known := answered[key]
			switch {
			case c.Hash == "":
			case c.Result != fact.Unknown && slices.Contains(d.said[e.Run].tool, c.ID):
				answered[key] = e.At
			case known && e.Run.Verdict != fact.Fail && slices.Contains(d.said[e.Run].unread, c.ID):
				c.Hash = ""
				over = append(over, c.ID)
				d.problem("answer-kept", "the run of %s says of row %s what cannot be read; the recorded answer of %s stands", e.At.Format(time.DateOnly), c.ID, at.Format(time.DateOnly))
			default:
				delete(answered, key)
			}
		}
		if len(over) > 0 {
			e.Note = strings.TrimSpace(e.Note + " Not readable: what this run says of check " + strings.Join(over, ", ") + ". The answer recorded before it stands.")
		}
	}
}

func (d *doc) problem(class, format string, a ...any) {
	d.prob = append(d.prob, class+": "+fmt.Sprintf(format, a...))
}

// runEvents joins Evidence runs with the outcome records that describe them, each once.
func (d *doc) runEvents(in Input, entries []*entry, outcomes []outcome, ask *asker) {
	mate, used := pair(entries, outcomes)
	guessed := d.sameDay(entries, outcomes, mate, used, in.Earlier)
	var prev fact.Event
	for i, r := range entries {
		e := fact.Event{V: 1, Kind: fact.KRun, Brief: in.ID, At: r.at, By: r.who.by, Commit: r.who.commit, Basis: fact.Imported, DateOnly: !r.exact, Src: in.Path}
		if r.inferred || !r.dated {
			e.Basis = fact.Inferred
		}
		e.Run = &fact.Run{Tree: cmp.Or(r.who.dirty, r.tree), Checks: r.settle(), Verdict: r.verdict, Model: r.who.model, Tier: r.who.tier}
		from := said{}
		says := slices.Clone(r.from)
		for _, x := range r.rows {
			says = append(says, x.head, x.line)
			if x.witness {
				from.tool = append(from.tool, x.ID)
			} else if x.unread {
				from.unread = append(from.unread, x.ID)
			}
		}
		slices.Sort(says)
		for _, n := range slices.Compact(says) {
			e.Lines = append(e.Lines, d.lines[d.evAt+n])
		}
		if o := mate[i]; o != nil {
			only, prob := o.merge(&e)
			d.prob = append(d.prob, prob...)
			for _, x := range r.rows {
				if i := slices.Index(only, x.ID); i >= 0 && x.other != "" {
					only = slices.Delete(only, i, i+1)
					ask.why[e.Src+" "+x.ID] = x.other
				}
			}
			ask.link(&e, only)
			for _, x := range o.Rows {
				from.tool = append(from.tool, fmt.Sprint(x.Row))
			}
			if guessed[i] {
				e.Basis, e.Commit = fact.Inferred, cmp.Or(e.Commit, o.source())
			}
		}
		ask.unshown(&e, r.rows)
		if !r.dated && e.At.IsZero() {
			d.problem("run-undated", "a run has no date")
			e.At = prev.At
		}
		if e.DateOnly && r.born != nil && mate[i] == nil && crowds(r, outcomes) { // among runs with a time it counts from when it was written down
			if at := r.born.At.UTC(); !at.Before(e.At) {
				e.At = e.At.Add(min(at.Sub(e.At), 24*time.Hour-time.Second))
			}
		}
		if e.DateOnly && e.At.Before(prev.At) && sameDate(e.At, prev.At) && (e.At.Equal(prev.At.Truncate(24*time.Hour)) || r.born == entries[i-1].born) {
			e.At = prev.At // same day, written later: keep the written order
		}
		prev = e
		d.said[e.Run] = from
		d.events = append(d.events, e)
	}
	for i, o := range outcomes {
		if _, ok := outcomeWords[o.Outcome]; !ok {
			d.problem("outcome-word", "%s has the outcome %q", o.src, o.Outcome)
		}
		if !used[i] {
			e := o.event(in.ID)
			var all []string
			for _, c := range e.Run.Checks {
				all = append(all, c.ID)
			}
			ask.link(&e, all)
			d.said[e.Run] = said{tool: all}
			d.events = append(d.events, e)
		}
	}
	d.prob = append(d.prob, ask.unlinked(d.events)...)
}

// crowds reports a run with only a date on a day that has an outcome record.
func crowds(r *entry, outcomes []outcome) bool {
	return r.dated && slices.ContainsFunc(outcomes, func(o outcome) bool { return sameDate(r.at, o.at()) })
}

// Crowded reports a brief whose runs of one day only its history can put in order.
func Crowded(events []fact.Event) bool {
	days := map[time.Time]int{}
	for _, e := range events {
		if e.Kind == fact.KRun {
			bit := 1
			if e.DateOnly {
				bit = 2
			}
			days[e.At.Truncate(24*time.Hour)] |= bit
		}
	}
	return slices.Contains(slices.Collect(maps.Values(days)), 3)
}

// pair gives each run the outcome record that fits it best, and each record one run.
func pair(entries []*entry, outcomes []outcome) (mate []*outcome, used []bool) {
	type fit struct{ run, rec, score int }
	var fits []fit
	for i, r := range entries {
		for j := range outcomes {
			if n, ok := outcomes[j].fits(r); ok {
				fits = append(fits, fit{i, j, n})
			}
		}
	}
	slices.SortStableFunc(fits, func(a, b fit) int { return b.score - a.score })
	mate, used = make([]*outcome, len(entries)), make([]bool, len(outcomes))
	for _, f := range fits {
		if mate[f.run] == nil && !used[f.rec] {
			mate[f.run], used[f.rec] = &outcomes[f.rec], true
		}
	}
	return mate, used
}

// sameDay pairs what is left, for a record's commit is often the one that landed it, not the
// one the checks ran on. A run and a record are one when each is the only one that day that
// could be the other; where several could be, all of them stay and the clash is reported. A
// record whose commit first wrote down a run is about that run and no other.
func (d *doc) sameDay(entries []*entry, outcomes []outcome, mate []*outcome, used []bool, earlier []Version) map[int]bool {
	wrote := func(i, j int) bool {
		return outcomes[j].SHA != "" && entries[i].born != nil && agree(entries[i].born.Commit, outcomes[j].SHA)
	}
	landed, tested := make([]bool, len(outcomes)), make([]bool, len(outcomes))
	for j, o := range outcomes {
		for i := range entries {
			landed[j] = landed[j] || wrote(i, j)
		}
		tested[j] = !landed[j] && o.SHA != "" && slices.ContainsFunc(earlier, func(v Version) bool { return agree(v.Commit, o.SHA) })
	}
	could := func(i, j int) bool {
		return mate[i] == nil && !used[j] && outcomes[j].couldBe(entries[i]) && (!landed[j] || wrote(i, j)) &&
			(!tested[j] || entries[i].who.commit == "" || agree(entries[i].who.commit, outcomes[j].SHA))
	}
	guessed := map[int]bool{}
	var pairs [][2]int
	for j, o := range outcomes {
		var runs []int
		for i := range entries {
			if could(i, j) {
				runs = append(runs, i)
			}
		}
		if len(runs) == 0 {
			continue
		}
		rivals := 0
		for k := range outcomes {
			if could(runs[0], k) {
				rivals++
			}
		}
		if len(runs) == 1 && rivals == 1 {
			pairs = append(pairs, [2]int{runs[0], j})
		} else {
			d.problem("outcome-unplaced", "%s may record a run the Evidence also holds", o.src)
		}
	}
	for _, p := range pairs {
		mate[p[0]], used[p[1]], guessed[p[0]] = &outcomes[p[1]], true, !wrote(p[0], p[1])
	}
	return guessed
}

var approvedRe = regexp.MustCompile(`^\(approved PR #(\d+) @ ([0-9a-f]{7,64})\)$`)

// cellEvents reads the board's Verified and Reviewed stamps. A stamp for a run that is
// already recorded adds nothing.
func (d *doc) cellEvents(in Input) {
	if in.Verified != "" {
		at, rest, ok := leadDate(in.Verified)
		s := parseStamp(rest)
		var nameless []*fact.Event
		recorded := false
		for i := range d.events {
			e := &d.events[i]
			hit := e.Kind == fact.KRun && e.At.Truncate(24*time.Hour).Equal(at) && e.Run.Verdict == fact.Pass &&
				(s.commit == "" || agree(s.commit, e.Commit)) && (s.by.Login == "" || e.By.Login == "" || s.by.Login == e.By.Login) &&
				(s.commit != "" || s.by.Login != "" || e.Run.Model == "" || e.Run.Model == s.model)
			if recorded = recorded || hit; hit && e.By == (fact.Actor{}) && e.Run.Model == "" {
				nameless = append(nameless, e)
			}
		}
		if len(nameless) == 1 && s.name != "" { // the stamp says who that run was
			e := nameless[0]
			e.By, e.Commit, e.Run.Model, e.Run.Tier = s.by, cmp.Or(e.Commit, s.commit), s.model, s.tier
		}
		switch {
		case !ok || s.name == "":
			d.problem("verified-cell", "the Verified cell is not a date and a name: %.60q", in.Verified)
		case !recorded:
			d.events = append(d.events, fact.Event{V: 1, Kind: fact.KRun, Brief: in.ID, At: at, By: s.by, Commit: s.commit, Basis: fact.Imported,
				DateOnly: true, Note: s.rest, Src: in.Path, Run: &fact.Run{Tree: s.dirty, Verdict: fact.Pass, Model: s.model, Tier: s.tier}})
		}
	}
	if in.Reviewed != "" {
		at, rest, ok := leadDate(in.Reviewed)
		s := parseStamp(rest)
		if !ok || s.by.Kind != "human" && s.by.Kind != "app" {
			d.problem("reviewed-cell", "the Reviewed cell is not a date and an identity: %.60q", in.Reviewed)
			return
		}
		e := fact.Event{V: 1, Kind: fact.KReview, Brief: in.ID, At: at, By: s.by, Commit: s.commit, Basis: fact.Imported, DateOnly: true, Note: s.rest, Src: in.Path}
		if m := approvedRe.FindStringSubmatch(s.rest); m != nil {
			pr, _ := strconv.Atoi(m[1])
			e.Commit, e.Note = m[2], ""
			e.Approval = &fact.Approval{Issue: pr, Scope: "review", Verdict: fact.Pass}
		}
		d.events = append(d.events, e)
	}
}

var commentRe = regexp.MustCompile(`^https?://[^/]+/([^/]+/[^/]+)/(?:issues|pull)/(\d+)#issuecomment-(\d+)$`)

// approvals keeps the link to a ruling comment. Who wrote it, when and what it decided are on
// the forge, so the event claims none of them.
func (d *doc) approvals(in Input) {
	link, _ := in.Meta["ruling"].(string)
	if link = strings.TrimSpace(link); link == "" {
		return
	}
	m := commentRe.FindStringSubmatch(link)
	if m == nil {
		d.problem("ruling-link", "ruling is not a link to a comment")
		return
	}
	issue, _ := strconv.Atoi(m[2])
	id, _ := strconv.ParseInt(m[3], 10, 64)
	d.events = append(d.events, fact.Event{V: 1, Kind: fact.KApproval, Brief: in.ID, Basis: fact.Imported, Src: in.Path,
		Approval: &fact.Approval{Repo: m[1], Issue: issue, Comment: id, Scope: "design"}})
}

// stateEvents turns the history into state changes and ends on what the board says today.
func (d *doc) stateEvents(in Input) {
	now := fact.Status(in.Status)
	if in.Status != "" && !now.Valid() {
		d.problem("status-word", "the board says %q, which is not a status", in.Status)
		return
	}
	base := fact.Event{V: 1, Kind: fact.KState, Brief: in.ID, Basis: fact.Imported, Src: in.Path}
	var out []fact.Event
	for _, h := range in.History {
		to := fact.Status(h.To)
		if !to.Valid() {
			d.problem("history-word", "a transition goes to %q", h.To)
			continue
		}
		e := base
		e.At, e.Commit, e.State = h.At.UTC(), h.Commit, &fact.StateChange{To: to, From: fact.Status(h.From)}
		if h.Source != "" {
			e.Basis = fact.Inferred
		}
		out = append(out, e)
	}
	w := withdrawal(in)
	if n := len(out); now != "" && (n == 0 && now != fact.Todo || n > 0 && out[n-1].State.To != now) {
		// The board moved without a recorded transition.
		e := base
		e.Basis, e.DateOnly, e.State = fact.Inferred, true, &fact.StateChange{To: now}
		if n > 0 {
			e.State.From = out[n-1].State.To
			d.problem("state-unrecorded", "the board says %s, the last recorded change says %s", now, out[n-1].State.To)
		}
		e.At = lastDay(d.events, out)
		if w != nil && now == fact.Withdrawn && w.At.After(e.At) {
			e.At, e.Basis = w.At, fact.Imported
		}
		out = append(out, e)
	}
	if n := len(out); w != nil && n > 0 && out[n-1].State.To == fact.Withdrawn {
		out[n-1].State.Why, out[n-1].State.Succ = w.State.Why, w.State.Succ
	} else if w != nil {
		d.problem("withdrawal-not-withdrawn", "the frontmatter has withdrawal fields and the board says %q", in.Status)
	}
	d.events = append(d.events, out...)
	slices.SortStableFunc(d.events, func(a, b fact.Event) int { return a.At.Compare(b.At) })
}

func lastDay(sets ...[]fact.Event) (at time.Time) {
	for _, s := range sets {
		for _, e := range s {
			if e.At.After(at) {
				at = e.At
			}
		}
	}
	return at
}

func withdrawal(in Input) *fact.Event {
	why, _ := in.Meta["withdrawn-reason"].(string)
	succ, _ := in.Meta["superseded-by"].([]any)
	var at time.Time
	switch v := in.Meta["withdrawn-date"].(type) {
	case time.Time:
		at = v.UTC()
	case string:
		at, _, _ = leadDate(v)
	}
	if at.IsZero() && why == "" && len(succ) == 0 {
		return nil
	}
	c := &fact.StateChange{To: fact.Withdrawn, Why: strings.TrimSpace(why)}
	own, _ := in.Meta["brief"].(string)
	home := strings.SplitAfterN(own, ":", 3)
	for _, s := range succ {
		id := strings.TrimSpace(fmt.Sprint(s))
		if len(home) == 3 {
			if rest, ok := strings.CutPrefix(id, home[0]+home[1]); ok {
				id = strings.Replace(rest, ":", "/", 1)
			}
		}
		c.Succ = append(c.Succ, fact.ID(id))
	}
	return &fact.Event{At: at, State: c}
}
