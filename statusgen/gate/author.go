package gate

import (
	"fmt"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// writers of pages are asked one by one of the same history, so it is read once.
type pages struct {
	first map[string]*tree.Commit // the commit that brought each file in
	known []fact.Actor            // who wrote a finished brief or ran its checks
}

// origin is the commit that brought a page in. A move from another place is not one.
func (p *pages) origin(page string) *tree.Commit {
	c := p.first[page]
	for c != nil {
		i := slices.IndexFunc(c.Files, func(f string) bool { return f != page && p.first[f] != c && tree.SamePage(f, page) })
		if i < 0 {
			break
		}
		page = c.Files[i]
		c = p.first[page]
	}
	return c
}

func (g *Gate) readPages() *pages {
	if g.pages != nil {
		return g.pages
	}
	g.pages = &pages{first: map[string]*tree.Commit{}}
	if g.t.Git == nil || g.t.Git.Shallow {
		return g.pages
	}
	for _, c := range slices.Backward(g.t.Git.Commits) {
		for _, f := range c.Files {
			if g.pages.first[f] == nil {
				g.pages.first[f] = c
			}
		}
	}
	see := func(a fact.Actor) {
		if a != (fact.Actor{}) && !slices.ContainsFunc(g.pages.known, func(k fact.Actor) bool { return k.Same(a) == fact.Pass }) {
			g.pages.known = append(g.pages.known, a)
		}
	}
	for _, b := range g.head.all {
		if b.State.Status.Rank() < fact.Verified.Rank() {
			continue
		}
		if c := g.pages.origin(b.Path); c != nil {
			see(c.Author)
		}
		for i := range b.Events {
			if e := &b.Events[i]; e.Kind == fact.KRun {
				see(e.By)
			}
		}
	}
	return g.pages
}

// verifiers are those whose runs answer the checks: the runner on record, and on a table, where anybody
// can type a name, whoever wrote the lines down.
func (s *subject) verifiers() (who []fact.Actor, runs []*fact.Event) {
	runs = s.proofs()
	for _, e := range runs {
		by := []fact.Actor{e.By}
		if !s.native() {
			if cs, err := s.writers(e); err == nil && len(cs) > 0 {
				by = nil
				for _, c := range cs {
					by = append(by, c.Author)
				}
			}
		}
		who = append(who, by...)
	}
	return who, runs
}

// ownPage tells whether whoever wrote the brief is the only one who verified it. Unknown is where the
// history cannot say it: it does not show who wrote the brief, or in all the finished briefs it shows
// one account alone.
func (s *subject) ownPage() (is fact.Result, author fact.Actor, runs []*fact.Event) {
	who, runs := s.verifiers()
	if len(runs) == 0 {
		return fact.Fail, author, nil
	}
	p := s.readPages()
	c := p.origin(s.b.Path)
	if c == nil {
		return fact.Unknown, author, runs
	}
	author, is = c.Author, fact.Pass
	for _, a := range who {
		switch a.Same(author) {
		case fact.Fail:
			return fact.Fail, author, runs
		case fact.Unknown:
			is = fact.Unknown
		}
	}
	if is == fact.Pass && !slices.ContainsFunc(p.known, func(a fact.Actor) bool { return a.Same(author) == fact.Fail }) {
		is = fact.Unknown
	}
	return is, author, runs
}

// anotherVerifier: who wrote a brief chose its checks too, so somebody else has to have run one of them.
// A person who did not write it can accept these runs of this revision.
func (s *subject) anotherVerifier(fact.Status) []Reason {
	is, author, runs := s.ownPage()
	if is != fact.Pass {
		return nil // who cannot be told apart is no proof of anything; see Unplaced
	}
	of := []string{fmt.Sprint(max(s.b.Revision, 1))}
	for _, e := range runs {
		of = append(of, recordDigest(e))
	}
	slices.Sort(of[1:])
	this := fact.Digest(of)
	p, why := s.approve(scopeOwnBrief, false, func(p proven) []Reason {
		if p.bound != this {
			return fail("approval-elsewhere", "human", "the comment is about other runs, or about another revision of the brief")
		} else if p.by.Same(author) != fact.Fail {
			return fail("own-brief", "human", p.by.Login+" wrote the brief and cannot accept it for somebody else")
		}
		return nil
	})
	if p != nil {
		return nil
	} else if s.t.Forge == nil {
		return unknown("forge-unread", "operator", "the forge was not read, so whether a person accepted that only the author of the brief verified it is not known")
	}
	return append(fail("own-brief", "verifier", author.Login+" wrote this brief, and nobody else ran a check of it that counts; let another verifier run them, or let another mapped person comment \"approve "+
		string(s.b.ID)+" "+scopeOwnBrief+" "+this+"\" on the pull request that delivered the work, or on "+s.theIssue()), why...)
}

// Unplaced notes the briefs that were verified under records and whose history does not tell their
// author from their verifier.
func Unplaced(t *tree.Tree) []tree.Finding {
	g := New(t)
	var ids []string
	for _, b := range g.head.all {
		if e := b.State.Since; b.Archived || b.State.Status.Rank() < fact.Verified.Rank() || e == nil || e.Basis != fact.Recorded {
			continue
		}
		if is, _, _ := g.subject(b).ownPage(); is == fact.Unknown {
			ids = append(ids, string(b.ID))
		}
	}
	if len(ids) == 0 {
		return nil
	}
	slices.Sort(ids)
	more := ""
	if n := len(ids) - 8; n > 0 {
		ids, more = ids[:8], fmt.Sprintf(" and %d more", n)
	}
	return []tree.Finding{{Rule: "gate-own-brief-unread", Sev: tree.Notice, Unknown: true,
		Msg: "the history does not show whether somebody else than their author verified " + strings.Join(ids, ", ") + more}}
}
