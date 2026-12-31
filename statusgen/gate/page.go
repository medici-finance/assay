package gate

import (
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// pageHeld: what a brief says in its fields is what its delivery is judged by: the files, the risk, what
// it depends on, which merge is a part. Whoever changes that once the work has landed needs somebody
// else's eyes on it, as the work did. A person who signs afterwards has seen the page as it is.
func (s *subject) pageHeld(fact.Status) (out []Reason) {
	var first *merge
	ms := s.work()
	for i := range ms {
		if ms[i].commit != nil && (first == nil || ms[i].at.Before(first.at)) {
			first = &ms[i]
		}
	}
	if first == nil {
		return nil // reviewed says what is missing
	}
	const about = "the page of the brief was changed after the delivery"
	if s.was != nil && s.t.Base != nil {
		if fields := tree.FieldsChanged(s.was.Meta, s.b.Meta); len(fields) > 0 && !s.converting() {
			out = append(out, held("page-changed", "reviewer", about+", in this change ("+strings.Join(fields, ", ")+"); land that first, with a review")...)
		}
	}
	edits, err := s.t.PageEdits(s.b, first.commit)
	if err != nil {
		return append(out, unknown("page-changed", "operator", "whether the page of the brief was changed after the delivery is not known: "+err.Error())...)
	}
	edits = slices.DeleteFunc(edits, func(e tree.PageEdit) bool {
		return slices.ContainsFunc(ms, func(m merge) bool { return m.commit == e.Landing }) // reviewed with the work
	})
	if len(edits) == 0 {
		return out
	}
	yes, _ := s.accepted(s.afterDelivery)
	for _, e := range edits {
		m := s.mergeAt(e.Landing)
		if s.yes || yes != nil && yes.at.After(m.at) {
			continue
		}
		what := about + ", by " + e.Landing.Hash[:min(9, len(e.Landing.Hash))]
		if m.number > 0 {
			what = about + ", in #" + strconv.Itoa(m.number)
		}
		if what += " (" + strings.Join(e.Fields, ", ") + ")"; len(e.Fields) == 0 {
			what = strings.TrimSuffix(what, " ()") + " (it came in then)"
		}
		if s.t.Forge == nil {
			return append(out, unknown("forge-unread", "operator", what+", and the forge was not read, so no review of that can be proven")...)
		}
		_, r, why := s.reviewOf(m)
		if r != nil {
			switch m.by(r.Author, false) {
			case fact.Pass:
				why = held("", "reviewer", "nobody but its author reviewed that")
			case fact.Unknown:
				why = unknown("", "operator", "it is approved, and whether "+s.reviewerOf(*r)+" wrote part of it is not known: "+unsureOf(m)+"; a mapped human can comment \"approve "+string(s.b.ID)+" delivery\"")
			}
		}
		for _, w := range why {
			out = append(out, Reason{"page-changed", what + ": " + w.Detail, w.Owner, w.Result})
		}
	}
	return out
}
