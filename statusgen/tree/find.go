package tree

import (
	"cmp"
	"iter"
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
}

// Rule is one row of a rule table.
type Rule struct {
	ID    string
	Doc   string // one sentence: what it protects
	Sev   Sev
	Check func(t *Tree, report func(Finding))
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
		return cmp.Or(cmp.Compare(b.Sev, a.Sev), cmp.Compare(a.Rule, b.Rule), cmp.Compare(a.Brief, b.Brief), cmp.Compare(a.Path, b.Path), cmp.Compare(a.Key, b.Key))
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
