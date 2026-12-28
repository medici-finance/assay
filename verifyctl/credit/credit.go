// Package credit decides what a set of verify records proves about a check.
// It is pure: no clock, no I/O and no dependency on record order. Callers must
// pass only records whose signature and digest they have already verified
// (record.Load does both). "Later" always means a later commit on main, never a
// later clock time.
//
// It covers the offline lane only.
package credit

import (
	"slices"
	"strconv"
	"strings"
)

// Purpose says why a run was made. It decides which side of a pair a record can be on.
type Purpose string

const (
	Author        Purpose = "author"
	PremergeHead  Purpose = "premerge-head"
	PremergeBase  Purpose = "premerge-base"
	Impact        Purpose = "impact"
	Postmerge     Purpose = "postmerge"
	PostmergeBase Purpose = "postmerge-base"
	Drift         Purpose = "drift"
	BackfillBase  Purpose = "backfill-base"
	BackfillMain  Purpose = "backfill-main"
)

// Purposes lists every purpose.
var Purposes = []Purpose{Author, PremergeHead, PremergeBase, Impact, Postmerge, PostmergeBase, Drift, BackfillBase, BackfillMain}

// AtBase reports whether a run with this purpose checks out the delivery base.
func (p Purpose) AtBase() bool {
	return p == PremergeBase || p == PostmergeBase || p == BackfillBase
}

// OnMain reports whether a run with this purpose checks out a commit of main. Any of
// them can show that a check stopped passing; which of them give credit is Derive's rule.
func (p Purpose) OnMain() bool { return p == Postmerge || p == Drift || p == BackfillMain }

// Rank orders purposes by urgency, lowest first: before a merge, after it, drift, backfill.
func (p Purpose) Rank() int {
	switch p {
	case Postmerge, PostmergeBase:
		return 1
	case Drift:
		return 2
	case BackfillBase, BackfillMain:
		return 3
	}
	return 0
}

// Outcome is how a run ended.
type Outcome string

const (
	Pass              Outcome = "PASS"
	Fail              Outcome = "FAIL"
	NonDiscriminating Outcome = "NONDISCRIMINATING"
	Infra             Outcome = "INFRA"
	Input             Outcome = "INPUT"
	Unstable          Outcome = "UNSTABLE"
	Spec              Outcome = "SPEC"
	Dispute           Outcome = "DISPUTE"
)

// Outcomes lists every outcome.
var Outcomes = []Outcome{Pass, Fail, NonDiscriminating, Infra, Input, Unstable, Spec, Dispute}

// Completed reports whether the check's command ran and gave an answer. INFRA,
// INPUT and SPEC say nothing about the check and count the same as no record.
func (o Outcome) Completed() bool { return o != Infra && o != Input && o != Spec }

// StableRuns is how many runs at identical inputs must agree before a check that may be
// unreliable is believed.
const StableRuns = 5

// Record is the part of a verified record that credit depends on.
type Record struct {
	CheckID      string
	SpecDigest   string
	DeliveryBase string
	DeliveryHead string
	Purpose      Purpose
	Outcome      Outcome
	Commit       string // the subject commit the run checked out
	Attempt      int32
}

// History places commits on main. It must have been read after the records it is used
// with, or a commit it has not seen yet looks unknown.
type History struct {
	pos     map[string]int
	dropped map[string]bool
}

// NewHistory takes main's commits with every commit after its parents, and the commits
// known to have been on main and removed from it.
func NewHistory(commits, dropped []string) *History {
	h := &History{map[string]int{}, map[string]bool{}}
	for i, c := range commits {
		h.pos[c] = i
	}
	for _, c := range dropped {
		h.dropped[c] = true
	}
	return h
}

// Position is a commit's place on main; a later commit has a higher one.
func (h *History) Position(commit string) (int, bool) {
	if h == nil {
		return 0, false
	}
	p, ok := h.pos[commit]
	return p, ok
}

// Check is one accepted offline check and the delivery it must be proven for.
type Check struct {
	ID           string
	SpecDigest   string // the accepted spec
	DeliveryBase string // empty when a converted check has no recorded base
	DeliveryHead string
	Converted    bool   // carries converted-from
	GuardReason  string // set for a guard check; empty means it discriminates against the base
	// Main is needed as soon as runs at two commits of main disagree. Without it such a
	// check is not credited. With it, only a PASS at a commit that is on main counts.
	Main *History
	// RowDigest is the digest of the Verify row the check was written for.
	RowDigest string
	// Amended is set when the check says that it is not what the brief's row says, and
	// Differs says in what a converted check is not, although it does not say so. Such a
	// check may run, but it proves nothing. The approval that counts is of a change to the
	// brief's row; the check is then imported again and no longer differs.
	Amended bool
	Differs string
	// Blocked says why a run the check needs cannot be made, such as a missing input. It
	// changes no state; it is part of the brief's reason.
	Blocked string
}

// Row is one row of a brief's Verify table.
type Row struct {
	ID     string
	Digest string // of what the row says, so that a changed row is not taken for the old one
}

// Brief is everything that has to hold for a brief to be verified. Rows must come from the
// brief itself: no list kept beside it can take a row away.
type Brief struct {
	Rows        []Row
	Checks      []Check  // the id of the check for row 3 ends in #3
	Unconverted []Row    // rows listed as having no check, each with the digest it had then
	Problems    []string // what could not be read; any problem blocks
}

// State is the derived state of a check or brief.
type State string

const (
	Verified    State = "verified"
	NotVerified State = "not-verified"
	BaseMissing State = "base-missing" // needs a human sign-off; never credited automatically
	// Stale was verified, and a later commit of main holds a FAIL.
	Stale State = "stale-verified"
	// Quarantined was verified, and a later run on main ended UNSTABLE.
	Quarantined State = "verified-with-quarantine"
)

// commitRuns is what the completed runs at one commit of main say together.
type commitRuns struct {
	commit                 string
	pos                    int
	passes                 map[string]bool // distinct runs that ended PASS for this delivery
	credits, bad, unsteady bool
}

// onMain replays main's commits in order. It returns Verified, Stale or Quarantined for
// a check that has earned its main-side credit, and NotVerified with a reason otherwise.
func onMain(c Check, records []Record) (State, string) {
	at := map[string]*commitRuns{}
	for _, r := range records {
		if r.CheckID != c.ID || r.SpecDigest != c.SpecDigest || !r.Purpose.OnMain() || !r.Outcome.Completed() {
			continue
		}
		pos, known := c.Main.Position(r.Commit)
		if c.Main != nil && !known {
			if r.Outcome != Pass && !c.Main.dropped[r.Commit] {
				return NotVerified, "a run ended " + string(r.Outcome) + " at " + r.Commit + ", and main's history does not say where that commit is"
			}
			continue
		}
		x := at[r.Commit]
		if x == nil {
			x = &commitRuns{commit: r.Commit, pos: pos, passes: map[string]bool{}}
			at[r.Commit] = x
		}
		switch {
		case r.Outcome == Unstable:
			x.unsteady = true
		case r.Outcome != Pass:
			x.bad = true
		case r.DeliveryBase == c.DeliveryBase && r.DeliveryHead == c.DeliveryHead:
			x.passes[string(r.Purpose)+"/"+strconv.Itoa(int(r.Attempt))] = true
			x.credits = x.credits || c.Converted == (r.Purpose == BackfillMain)
		}
	}
	var order []*commitRuns
	trouble := false
	for _, x := range at {
		order = append(order, x)
		trouble = trouble || x.bad || x.unsteady
	}
	if c.Main == nil && len(order) > 1 && trouble {
		return NotVerified, "runs at several commits of main disagree, and main's history was not given to order them"
	}
	slices.SortFunc(order, func(a, b *commitRuns) int { return a.pos - b.pos })

	var credited, stale, quarantined bool
	where := ""
	for _, x := range order {
		switch {
		case x.unsteady:
			quarantined, stale, where = true, false, x.commit
		case x.bad: // also when another run at the same commit passed
			stale, where = true, x.commit
		case len(x.passes) == 0:
		case quarantined && len(x.passes) < StableRuns:
			// One PASS says nothing about a check known to give both answers.
			stale = false
		default:
			stale, quarantined = false, false
			credited = credited || x.credits
		}
	}
	switch {
	case !credited && quarantined:
		return NotVerified, "the check is unstable on main (" + where + ")"
	case !credited:
		return NotVerified, "no PASS on main at the accepted spec for this delivery"
	case stale:
		return Stale, "FAIL on main at the later commit " + where
	case quarantined:
		return Quarantined, "UNSTABLE on main at the later commit " + where
	}
	return Verified, ""
}

func (c Check) differs() string {
	switch {
	case c.Amended:
		return "differs from the brief: change row " + rowOf(c) + " of the brief (needs a human's approval), then import again"
	case c.Differs != "":
		return "differs from the brief (" + c.Differs + ") and does not say so: import it again, which is also needed when a newer importer converts the row in another way"
	}
	return ""
}

// Derive returns the state of one check and the reason for it.
func Derive(c Check, records []Record) (State, string) {
	s, why := derive(c, records)
	if d := c.differs(); d != "" {
		return NotVerified, "the check " + d + "; its records alone would give " + string(s) + ": " + why
	}
	return s, why
}

func derive(c Check, records []Record) (State, string) {
	if c.ID == "" || c.SpecDigest == "" || c.DeliveryHead == "" {
		return NotVerified, "the check has no id, accepted spec digest or delivery head"
	}
	base := func(p Purpose) bool { return p == PremergeBase || p == PostmergeBase }
	if c.Converted {
		base = func(p Purpose) bool { return p == BackfillBase }
	}
	main, why := onMain(c, records)
	if main == NotVerified {
		return NotVerified, why
	}

	var failAtBase, blocked, specAtBase, noAnswer, staleBase bool
	for _, r := range records {
		if r.CheckID != c.ID || !base(r.Purpose) {
			continue
		}
		sameBase := r.DeliveryBase == c.DeliveryBase
		switch {
		case r.SpecDigest != c.SpecDigest || !sameBase:
			staleBase = true
		case r.Outcome.Completed() && r.Outcome != Fail:
			// Whichever head it was made for: the base source and the spec are the same.
			blocked = true
		case r.Outcome == Fail && r.DeliveryHead == c.DeliveryHead:
			failAtBase = true
		case r.Outcome == Fail:
			staleBase = true
		case r.Outcome == Spec:
			specAtBase = true
		default: // INFRA or INPUT
			noAnswer = true
		}
	}

	// proven is the answer once the base side is settled: what main says today.
	proven := func(pair string) (State, string) {
		if main != Verified {
			return main, pair + "; then " + why
		}
		return Verified, pair
	}
	missing := func(reason string) (State, string) {
		if main != Verified { // a sign-off on the base alone would not settle it
			return NotVerified, reason + "; and " + why
		}
		return BaseMissing, reason
	}
	switch {
	case c.GuardReason != "":
		return proven("PASS on main; guard: " + c.GuardReason)
	case c.Converted && c.DeliveryBase == "":
		return missing("no delivery base is recorded")
	case blocked:
		return NotVerified, "a completed base run did not end FAIL"
	case failAtBase:
		return proven("PASS on main and FAIL at the delivery base")
	case !c.Converted:
		return NotVerified, "no FAIL at the delivery base"
	case specAtBase:
		return NotVerified, "the base run refused the spec; correct the spec"
	case staleBase && !noAnswer:
		return NotVerified, "the only base runs are for another spec or commit; run the base again"
	}
	return missing("no base run gave an answer at the recorded delivery base")
}

// DeriveBrief is verified only when every row of the brief's Verify table has a check
// written for that row, and every check is verified. The reason counts the rows and names
// each one that is missing. base-missing is reported only when it is all that is left to
// resolve. stale-verified and verified-with-quarantine need the whole brief to have been
// verified at some commit of main; checks that never passed together were never a verified
// brief.
func DeriveBrief(b Brief, records []Record) (State, string) {
	says, open := b.uncovered()
	n := map[State]int{}
	var states []string
	for _, c := range b.Checks {
		s, _ := Derive(c, records)
		n[s]++
		if s != Verified && !open[rowOf(c)] {
			states = append(states, rowOf(c)+" "+string(s))
		}
		if s == Verified && open[rowOf(c)] {
			n[s]-- // a check whose row is open proves no row
		}
		if c.Blocked != "" {
			says = append(says, "row "+rowOf(c)+": "+c.Blocked)
		}
	}
	reason := strconv.Itoa(n[Verified]) + " of " + strconv.Itoa(len(b.Rows)) + " rows proven"
	if len(states) > 0 {
		reason += "; not proven: " + strings.Join(states, ", ")
	}
	for _, x := range says {
		reason += "; " + x
	}
	switch {
	case len(b.Rows) == 0 || len(b.Problems) > 0 || len(open) > 0 || n[NotVerified] > 0:
		return NotVerified, reason
	case n[Stale]+n[Quarantined] == 0 && n[BaseMissing] > 0:
		return BaseMissing, reason
	case n[Stale]+n[Quarantined] == 0:
		return Verified, reason
	case !wasVerified(b.Checks, records):
		return NotVerified, reason + "; its checks never all passed at one commit of main"
	case n[Stale] > 0:
		return Stale, reason
	}
	return Quarantined, reason
}

func rowOf(c Check) string {
	_, row, _ := strings.Cut(c.ID, "#")
	return row
}

// uncovered compares the table with the checks and with the list of rows that have none.
// open holds every row, of the brief or claimed for it, that blocks.
func (b Brief) uncovered() (says []string, open map[string]bool) {
	open = map[string]bool{}
	block := func(row, why string) {
		open[row] = true
		says = append(says, "row "+row+" "+why)
	}
	if len(b.Rows) == 0 { // then no row can be compared, and DeriveBrief refuses the brief
		return append(says, b.Problems...), open
	}
	table, checks, listed := map[string]string{}, map[string]Check{}, map[string]string{}
	for _, r := range b.Rows {
		if _, twice := table[r.ID]; twice || r.ID == "" || r.Digest == "" {
			block(r.ID, "of the brief has no digest or no id of its own")
		}
		table[r.ID] = r.Digest
	}
	for _, c := range b.Checks {
		row := rowOf(c)
		if _, twice := checks[row]; twice {
			block(row, "has two checks")
		}
		checks[row] = c
		if _, ok := table[row]; !ok {
			block(row, "has a check, but the brief has no such row")
		}
	}
	var person []string
	for _, r := range b.Unconverted {
		listed[r.ID] = r.Digest
		open[r.ID] = true
		digest, ok := table[r.ID]
		switch {
		case !ok:
			block(r.ID, "is listed as having no check, but the brief has no such row")
		case r.Digest == "":
			block(r.ID, "is listed as having no check, without the digest of the row")
		case r.Digest != digest:
			block(r.ID, "changed since it was listed as having no check")
		default:
			person = append(person, r.ID)
		}
	}
	for _, r := range b.Rows {
		c, checked := checks[r.ID]
		_, isListed := listed[r.ID]
		switch {
		case checked && isListed:
			block(r.ID, "has a check and is also listed as having none")
		case !checked && !isListed:
			block(r.ID, "has neither a check nor a reason for having none")
		case checked && c.RowDigest == "":
			block(r.ID, "has a check that does not say which row it was written for")
		case checked && c.RowDigest != r.Digest:
			block(r.ID, "changed since the check was written")
		case checked && c.differs() != "":
			block(r.ID, "has a check that "+c.differs())
		}
	}
	if len(person) > 0 {
		need := " need a person: "
		if len(person) == 1 {
			need = " needs a person: "
		}
		says = append([]string{strconv.Itoa(len(person)) + need + strings.Join(person, ", ")}, says...)
	}
	return append(says, b.Problems...), open
}

// wasVerified replays the brief at every commit of main that has a run.
func wasVerified(checks []Check, records []Record) bool {
	return slices.ContainsFunc(records, func(upTo Record) bool {
		if !upTo.Purpose.OnMain() {
			return false
		}
		return !slices.ContainsFunc(checks, func(c Check) bool {
			end, ok := c.Main.Position(upTo.Commit)
			if !ok && c.Main != nil {
				return true
			}
			then := slices.DeleteFunc(slices.Clone(records), func(r Record) bool {
				pos, _ := c.Main.Position(r.Commit)
				return r.Purpose.OnMain() && pos > end
			})
			s, _ := Derive(c, then)
			return s != Verified
		})
	})
}
