package gate

import (
	"slices"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Handed tells whether another brief may build on what this one delivered before it is verified: the
// whole work landed here, it is still on the default branch, and the brief asks for what it asked then.
func (g *Gate) Handed(b *tree.Brief) (got fact.Result, owner, detail string) {
	s := g.subject(b)
	ms, _ := s.deliveries()
	got = fact.Fail
	for _, m := range slices.Backward(ms) {
		whole := s.finishes(m)
		if whole == fact.Fail && s.lastPart(m) {
			whole = s.whole(m)
		}
		switch whole {
		case fact.Unknown:
			got = fact.Unknown
			continue
		case fact.Fail:
			continue
		}
		if m.commit == nil {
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
	if got == fact.Unknown {
		return got, "producer's author", "whether a delivery holds the whole work is not known"
	}
	return got, "producer's worker", "awaiting-delivery"
}

// lastPart: the pages of a brief about code finish it when it names them, and every merge that it calls a
// part landed before them and still stands, with code in at least one.
func (s *subject) lastPart(m merge) bool {
	files, read := s.changes(m)
	parts, _ := s.partials(s.b)
	if !read || m.commit == nil || !s.b.Declares(s.t.Repo, files) {
		return false
	}
	code := false
	for _, p := range s.work() {
		at := s.citeOf("", p.number)
		if p.commit == nil || !parts[at] {
			continue
		}
		since, err := s.t.SinceLanding(s.b, p.commit)
		if !p.at.Before(m.at) || err != nil || since.Undone != "" {
			return false
		}
		fits, _ := s.fits(p)
		code = code || fits
		delete(parts, at)
	}
	return code && len(parts) == 0
}
