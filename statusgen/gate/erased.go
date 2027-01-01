package gate

import (
	"cmp"
	"slices"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// short is how a commit is shown.
func short(sha string) string { return sha[:min(9, len(sha))] }

func (s *subject) nothingErased(fact.Status) []Reason { return s.erased(nil) }

// erased: on a page without records anybody can take a result away, and an older pass would count
// again. Whoever wrote the result may do so, and a run written down later takes its place.
func (s *subject) erased(only func(tree.Erased) bool) (out []Reason) {
	if s.native() || s.t.Git == nil {
		return nil
	}
	gone, err := s.t.Erased(s.b)
	if err != nil {
		return unknown("history-unread", "operator", "whether a result was taken off the page is not known: "+err.Error())
	}
	newest := map[string]int{} // check → how far back its counting pass was written down
	place := func(c *tree.Commit) int { return slices.Index(s.t.Git.Commits, c) }
	seen := s.Counted(s.b)
	for _, c := range s.b.Checks {
		if e := seen.State.ByCheck[c.ID]; e != nil && seen.State.Result[c.ID].Result == fact.Pass && seen.Doubt[c.ID] == nil {
			newest[c.ID] = len(s.t.Git.Commits)
			if by, err := s.writers(e); err == nil && len(by) > 0 {
				newest[c.ID] = place(slices.MaxFunc(by, func(a, b *tree.Commit) int { return cmp.Compare(place(a), place(b)) }))
			}
		}
	}
	for _, x := range gone {
		if only != nil && !only(x) {
			continue
		}
		for _, c := range s.b.Checks {
			at, passed := newest[c.ID]
			if x.ID != "" && (x.ID != c.ID || x.Hash != c.Hash()) || only == nil && !passed || passed && len(x.Wrote) > 0 && at < place(x.Wrote[0]) {
				continue
			}
			about := "check " + c.ID + ": it once had the answer " + x.Result.String() + " at " + short(x.Run.Commit)
			took := "nobody can tell who took it away"
			by := fact.Unknown
			if len(x.Wrote) > 0 && len(x.Gone) > 0 {
				took, by = "who took it away in "+short(x.Gone[0].Hash)+" was not read from the forge", s.sameHand(x)
			}
			switch by {
			case fact.Pass:
				continue
			case fact.Unknown:
				out = append(out, unknown("result-erased", "verifier", about+", which is no longer on the page, and "+took+"; put it back, or run the check again")...)
			default:
				out = append(out, fail("result-erased", "verifier", about+", and somebody else took that off the page in "+short(x.Gone[0].Hash)+"; put it back, or run the check again")...)
			}
			break
		}
	}
	return out
}

// sameHand: whoever took the answer away is the only one who ever wrote it.
func (s *subject) sameHand(x tree.Erased) fact.Result {
	out := fact.Pass
	for _, c := range x.Gone {
		hands, whole := s.hands(c.Hash, map[string]bool{}, everyAuthor)
		for _, a := range append(hands, c.Author) {
			if slices.ContainsFunc(x.Wrote, func(w *tree.Commit) bool { return a.Same(w.Author) != fact.Pass }) {
				return fact.Fail
			}
		}
		if !whole {
			out = fact.Unknown
		}
	}
	return out
}
