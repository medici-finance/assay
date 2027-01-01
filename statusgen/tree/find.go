package tree

import (
	"cmp"
	"iter"
	"maps"
	"slices"

	"github.com/medici-finance/assay/statusgen/fact"
)

type Sev uint8

const (
	Notice Sev = iota
	Problem
)

func (s Sev) String() string { return [...]string{"NOTICE", "PROBLEM"}[s] }

// Finding is one thing a rule has to say. Unknown findings say what could not be decided.
type Finding struct {
	Rule    string  `json:"rule"`
	Sev     Sev     `json:"severity"`
	Brief   fact.ID `json:"brief,omitempty"`
	Path    string  `json:"path,omitempty"`
	Key     string  `json:"key,omitempty"` // what in the subject: a check id, a ref, a field
	Msg     string  `json:"message"`
	Unknown bool    `json:"unknown,omitempty"`
	Size    int     `json:"size,omitempty"`   // of what is too large, when the rule measures
	AtBase  bool    `json:"atBase,omitempty"` // a problem that the change did not bring
	Order   int     `json:"-"`                // place among the findings of its rule, for a rule that has one
	About   Subject `json:"-"`                // Brief, Path and Key are for the reader; this decides what a problem stops
}

// Subject is what a finding is about: briefs, files and directories, taken from where the rule
// found it and never from its words. The zero value names nothing and counts as everything.
type Subject struct {
	Briefs []fact.ID
	Paths  []string
}

// Everything reports a subject that names nothing.
func (s Subject) Everything() bool { return len(s.Briefs)+len(s.Paths) == 0 }

// Rule is one row of a rule table.
type Rule struct {
	ID    string
	Doc   string // one sentence: what it protects
	Sev   Sev
	Check func(t *Tree, report func(Finding))

	Change bool // it judges what a change does, so without a base it finds nothing
}

// Run applies rules in order and returns findings in a stable order.
func Run(t *Tree, rules []Rule) []Finding {
	var out []Finding
	for _, r := range rules {
		r.Check(t, func(f Finding) {
			f.Rule = r.ID
			if f.Sev = r.Sev; f.Unknown {
				f.Sev = Notice
			}
			out = append(out, f)
		})
	}
	slices.SortStableFunc(out, func(a, b Finding) int {
		return cmp.Or(cmp.Compare(b.Sev, a.Sev), cmp.Compare(a.Rule, b.Rule), cmp.Compare(a.Order, b.Order), cmp.Compare(a.Brief, b.Brief), cmp.Compare(a.Path, b.Path), cmp.Compare(a.Key, b.Key))
	})
	return out
}

// Rows is the board: every active brief a table lists and every issue placeholder, in board order.
// Files that no table lists are in Stream.Briefs and ByID only.
func (t *Tree) Rows() iter.Seq[*Brief] {
	return func(yield func(*Brief) bool) {
		for _, s := range t.Streams {
			for _, b := range s.Briefs {
				if (b.InTable || b.Placeholder) && !yield(b) {
					return
				}
			}
		}
	}
}

// All is every brief that was read, each once: the board, the archive, and finished placeholders, which
// neither of them lists. The gate judges all of these, so what it needs is looked for in all of them.
func (t *Tree) All() iter.Seq[*Brief] {
	return func(yield func(*Brief) bool) {
		seen := map[*Brief]bool{nil: true}
		next := func(b *Brief) bool {
			if seen[b] {
				return true
			}
			seen[b] = true
			return yield(b)
		}
		for _, s := range slices.Concat(t.Streams, t.Archived) {
			for _, b := range s.Briefs {
				if !next(b) {
					return
				}
			}
		}
		for _, id := range slices.Sorted(maps.Keys(t.ByID)) {
			if !next(t.ByID[id]) {
				return
			}
		}
	}
}

// Rulings are the links to where a person may have approved a design record: its own, or where it has none,
// those of the briefs that cite it. The gate judges by these alone, so these are what is read for it.
func (t *Tree) Rulings(r *Record) (links []string) {
	if own, _ := r.Fields["ruling"].(string); own != "" {
		return []string{own}
	}
	var on []*Brief
	for b := range t.All() {
		if b.Design == r.ID && b.Ruling != "" {
			on = append(on, b)
		}
	}
	slices.SortStableFunc(on, func(a, b *Brief) int { return cmp.Compare(a.ID, b.ID) })
	for _, b := range on {
		links = append(links, b.Ruling)
	}
	return links
}
