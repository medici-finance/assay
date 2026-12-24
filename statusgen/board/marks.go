package board

import (
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// passed: every check has a passing current answer, and the runs that gave them were called a pass.
// A run can pass each check and still be held, by whoever ran it, for a reason no check covers.
func passed(b *tree.Brief) bool {
	r, _ := b.State.Covered(b.Checks)
	last, _, _ := verdict(b)
	return r == fact.Pass && last == fact.Pass
}

// Marks says what a closed brief's status rests on. Both are empty for an open one.
type Marks struct {
	Unbacked []string `json:"unbacked,omitempty"` // why nobody can tell that it was checked
	Unrun    []string `json:"unrun,omitempty"`    // risk-bearing checks with no answer
}

func (m Marks) String() string {
	s := ""
	if len(m.Unbacked) > 0 {
		s = "*"
	}
	if len(m.Unrun) > 0 {
		s += "‡"
	}
	return s
}

// MarksOf reads the record behind a verified or done brief.
func MarksOf(b *tree.Brief) (m Marks) {
	if !closed(b.State.Status) {
		return m
	}
	if !slices.ContainsFunc(b.Events, func(e fact.Event) bool { return independentRun(b, e) }) {
		m.Unbacked = append(m.Unbacked, "no run by somebody other than the author")
	}
	if b.State.Status == fact.Done && b.State.Review == nil {
		m.Unbacked = append(m.Unbacked, "no review")
	}
	for _, c := range b.Checks {
		if (b.Risk.Any() || slices.Contains(c.Tags, "risk-bearing")) && b.State.Result[c.ID].Result == fact.Unknown {
			m.Unrun = append(m.Unrun, c.ID)
		}
	}
	return m
}

func independentRun(b *tree.Brief, e fact.Event) bool {
	if e.Kind != fact.KRun || e.By == (fact.Actor{}) {
		return false
	}
	d := b.State.Delivery
	return d == nil || e.By.Same(d.Delivery.Author) != fact.Pass
}

// Intake is the front door: ideas nobody has judged.
type Intake struct {
	Why       string `json:"why,omitempty"` // why it could not be counted
	Untriaged int    `json:"untriaged"`
	Late      int    `json:"late"` // of those, older than lateDays
	Oldest    string `json:"oldest,omitempty"`
	OldestAge int    `json:"oldest_days,omitempty"`
}

const lateDays = 3

func readIntake(t *tree.Tree) (in Intake) {
	for _, g := range t.Gaps {
		if g.Path == "docs/streams/intake" || strings.HasPrefix(g.Path, "docs/streams/intake/") {
			in.Why = g.Path + ": " + g.Why
			return in
		}
	}
	for _, r := range t.Reg.Intake {
		if r.Status != "" && r.Status != "new" {
			continue
		}
		in.Untriaged++
		if r.Date.IsZero() {
			continue
		}
		n := daysBetween(r.Date, t.Now)
		if n > lateDays {
			in.Late++
		}
		if in.Oldest == "" || n > in.OldestAge {
			in.Oldest, in.OldestAge = r.ID, n
		}
	}
	return in
}
