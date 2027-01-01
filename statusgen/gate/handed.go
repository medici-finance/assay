package gate

import (
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Handed tells whether another brief may build on what this one delivered before it is verified: the
// whole work landed here, it is still on the default branch, and the brief asks for what it asked then.
func (g *Gate) Handed(b *tree.Brief) (got fact.Result, owner, detail string) {
	s := g.subject(b)
	ms, _ := s.deliveries()
	var whole []merge
	got = fact.Fail
	for _, m := range ms {
		switch s.finishes(m) {
		case fact.Unknown:
			got = fact.Unknown
		case fact.Pass:
			whole = append(whole, m)
		}
	}
	m := s.newest(whole) // the one that reconcile goes by
	switch {
	case m == nil && got == fact.Unknown:
		return got, "producer's author", "whether a delivery holds the whole work is not known"
	case m == nil:
		return got, "producer's worker", "awaiting-delivery"
	}
	if _, _, away := s.together(*m); away || m.commit == nil {
		return fact.Unknown, "operator", "it was delivered in another repository, and what became of it there was not read"
	}
	since, err := g.t.SinceLanding(b, m.commit)
	switch {
	case err != nil:
		return fact.Unknown, "operator", "whether the delivery still stands is not known: " + err.Error()
	case since.Undone != "":
		return fact.Fail, "producer", "receipt-stale"
	case since.Revision == 0:
		return fact.Unknown, "producer's author", "the brief was not there when the work landed, so nobody knows whether it asked for the same"
	case since.Revision != max(b.Revision, 1):
		return fact.Fail, "producer", "receipt-stale"
	}
	return fact.Pass, "", ""
}
