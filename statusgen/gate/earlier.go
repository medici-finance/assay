package gate

import (
	"errors"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// had are the checks as they once were. Of a page that was somewhere else only what each one asked is known.
type had struct {
	checks    []fact.Check
	elsewhere map[string]string
}

func (h had) edits(now []fact.Check) (out []fact.CheckChange) {
	if h.elsewhere == nil {
		return edits(h.checks, now)
	}
	left := maps.Clone(h.elsewhere)
	for _, c := range now {
		if left[c.ID] != c.Asked() {
			out = append(out, fact.CheckChange{Check: c.ID, New: c.Hash()})
		}
		delete(left, c.ID)
	}
	for _, id := range slices.Sorted(maps.Keys(left)) {
		out = append(out, fact.CheckChange{Check: id})
	}
	return out
}

var wholeHash = regexp.MustCompile(`^[0-9a-f]{40}$`)

// isEarlier: the conversion says what the checks were on an earlier page, and nothing else.
func isEarlier(e *fact.Event) bool {
	a := e.Approval
	if e.Kind != fact.KApproval || e.Basis != fact.Imported || e.Note != "" || a == nil || a.Earlier == nil ||
		*a != (fact.Approval{Scope: scopeCheckChange, Verdict: fact.Pass, Earlier: a.Earlier}) {
		return false
	}
	x := a.Earlier
	return len(x.Checks) > 0 && !slices.Contains(slices.Collect(maps.Values(x.Checks)), "") && fact.NamesList(x.List) && fact.NamesReader(x.Reader) && x.Before &&
		(x.Commit == "" && x.Page == "" || wholeHash.MatchString(x.Commit) && x.Page != "" && !strings.ContainsFunc(x.Page, unicode.IsControl))
}

// wasHere says why the work at a landing may have found the page of the brief here. Only where it is
// empty can another page be the one to compare with.
func (s *subject) wasHere(at *tree.Commit) string {
	page, err := s.t.WasHere(s.b, at)
	if err != nil {
		return err.Error()
	} else if page != "" {
		return "a file that may be its page was here when the work landed, or before (" + page + ")"
	}
	return ""
}

// earlier is what the checks were when the work landed, at first, where the brief had no page here. It
// counts from the conversion that the owner merged and from nowhere else: nobody can look up another
// repository from here. What was in this one is read again. Otherwise it says why there is none.
func (s *subject) earlier(first *tree.Commit) (x *fact.Earlier, why string) {
	x, on := s.Proposed[s.b.ID], s.eventsOfConversion(isEarlier)
	if x != nil || len(on) > 0 {
		if here := s.wasHere(first); here != "" {
			return nil, ", " + here
		}
	}
	switch {
	case x != nil:
		return x, ""
	case len(on) == 0:
		return nil, ""
	case len(on) > 1:
		return nil, ", the conversion names more than one earlier page"
	}
	x = on[0].Approval.Earlier
	if !s.another(x.Reader) || s.outside(s.t.Landed().Converted.Author) != nil && !s.reviewedConversion() {
		return nil, ", nobody besides the owner vouches for the earlier page"
	}
	if x.Commit == "" {
		return x, ""
	}
	was, at, err := s.t.EarlierChecks(s.b, "", x.Commit, x.Page)
	if err != nil {
		return nil, ", the earlier page cannot be read (" + err.Error() + "; if the commit is not in this clone, fetch it)"
	}
	if at.After(first.At) || s.t.LandedWith(x.Commit, first) {
		return nil, ", the earlier page is of a commit after the work or of the work itself"
	}
	if !maps.Equal(Asked(was), x.Checks) {
		return nil, ", the earlier page has other checks than the conversion says"
	}
	return x, ""
}

// Before is the landing of the first work of a brief that came here before its page did, or why there is none.
func (g *Gate) Before(b *tree.Brief) (at *tree.Commit, why string) {
	s := g.subject(b)
	points, no := s.points()
	if len(no) > 0 {
		return nil, no[0].Detail
	}
	return points[0].commit, s.wasHere(points[0].commit)
}

// Asked is what each check asks, by id.
func Asked(cs []fact.Check) map[string]string {
	out := map[string]string{}
	for _, c := range cs {
		out[c.ID] = c.Asked()
	}
	return out
}

// cameWith judges the checks that a page brought here after the work at first. Who changed them on the
// way is not known. It is nil where the page was here, or nothing says where it was.
func (s *subject) cameWith(first *tree.Commit) func([]fact.Check) error {
	x := s.Proposed[s.b.ID]
	if on := s.eventsOfConversion(isEarlier); len(on) == 1 {
		x = on[0].Approval.Earlier
	}
	if x == nil || s.wasHere(first) != "" {
		return nil
	}
	return func(now []fact.Check) error {
		if !maps.Equal(Asked(now), x.Checks) {
			return errors.New("the checks changed before the page came here, and who did that is not known")
		}
		return nil
	}
}
