package gate

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// writers of pages are asked one by one of the same history, so it is read once.
type pages struct {
	first map[string]*tree.Commit // the commit that brought each file in
	known []fact.Actor            // who wrote a finished brief or ran its checks
}

// origin is the commit that brought a page in. A move from another place is not one. It is nil where that is
// not known, also of several merges.
func (g *Gate) origin(p *pages, page string) *tree.Commit {
	c := p.first[page]
	for c != nil {
		files := slices.Concat(c.Files, c.Net)
		i := slices.IndexFunc(files, func(f string) bool { return f != page && p.first[f] != c && tree.SamePage(f, page) })
		if i < 0 {
			break
		}
		page = files[i]
		c = p.first[page]
	}
	if c == nil || len(c.Parents) < 2 {
		return c
	}
	commits, _ := g.introduced(c)
	by := slices.DeleteFunc(g.t.Works(commits), func(w tree.Work) bool { return !w.Touches(func(f string) bool { return f == page }) })
	if len(by) != 1 {
		return nil
	}
	return by[0].Commit
}

func (g *Gate) readPages() *pages {
	p := &pages{first: map[string]*tree.Commit{}}
	if g.t.Git == nil || g.t.Git.Shallow {
		return p
	}
	for _, c := range slices.Backward(g.t.Git.Commits) {
		for _, f := range c.Files {
			if p.first[f] == nil {
				p.first[f] = c
			}
		}
	}
	line := g.lane()
	for i := range line.brought { // oldest first; what no commit brought in by then, a merge of that landing did
		in := line.brought[i][0]
		for _, f := range in.Net {
			c := p.first[f]
			if c == nil {
				p.first[f] = in
			} else if at, landed := line.at[c.Hash]; !landed || at > i {
				p.first[f] = in
			}
		}
	}
	see := func(a fact.Actor) {
		if a != (fact.Actor{}) && !slices.ContainsFunc(p.known, func(k fact.Actor) bool { return k.Same(a) == fact.Pass }) {
			p.known = append(p.known, a)
		}
	}
	for _, b := range g.head.all {
		if b.State.Status.Rank() < fact.Verified.Rank() {
			continue
		}
		if c := g.origin(p, b.Path); c != nil {
			see(c.Author)
		}
		for i := range b.Events {
			if e := &b.Events[i]; e.Kind == fact.KRun {
				see(e.By)
			}
		}
	}
	return p
}

// madeBy is who a run is by: the runner on record, and on a table, where anybody can type a name,
// whoever wrote the lines down.
func (s *subject) madeBy(e *fact.Event) (who []fact.Actor) {
	if !s.native() {
		if cs, err := s.writers(e); err == nil {
			for _, c := range cs {
				who = append(who, c.Author)
			}
		}
	}
	if len(who) == 0 {
		who = []fact.Actor{e.By}
	}
	return who
}

// anotherRan: a run by another has a pass of the check as it reads now, which counts, and no run by
// anybody ended the check in anything but a pass since. A new pass takes nothing away from those before it.
// Only a run with a record of its own is one, and only where it is known that the author did not make it.
// unread is what the forge did not say of a run that may be another's. It does not count, and nothing else
// asks that of a run that does not answer the check now.
func (s *subject) anotherRan(c fact.Check, byAuthor func(*fact.Event) fact.Result) (yes bool, unread []Reason) {
	if c.Class == "human" || c.Waits != "" {
		return false, nil
	}
	runs := s.runs()
	var stopped time.Time
	for _, e := range runs {
		stops := unexplained(e.Run) || slices.ContainsFunc(e.Run.Checks, func(r fact.CheckResult) bool { return r.ID == c.ID && r.Result != fact.Pass })
		if at := lastMoment(e); stops && at.After(stopped) {
			stopped = at
		}
	}
	for _, e := range runs {
		if e.Basis != fact.Recorded || byAuthor(e) != fact.Fail {
			continue
		}
		for _, r := range e.Run.Checks {
			if r.ID != c.ID || r.Hash != c.Hash() || !e.At.After(stopped) {
				continue
			}
			why := s.credit(e, c, r)
			if len(why) == 0 {
				return true, nil
			} else if !slices.ContainsFunc(why, func(w Reason) bool { return !NeedsForge(w.Code) }) {
				unread = append(unread, why...)
			}
		}
	}
	return false, unread
}

// lastMoment is the latest time that the event may be from: some have only a day.
func lastMoment(e *fact.Event) time.Time {
	if e.DateOnly {
		return e.At.Add(24*time.Hour - 1)
	}
	return e.At
}

// same tells whether two accounts are one person's. An address of any name proves no difference: whoever
// commits types it.
func same(a, b fact.Actor) fact.Result {
	is := a.Same(b)
	if is == fact.Fail && (a.UID == 0 || b.UID == 0) {
		return fact.Unknown
	}
	return is
}

// ownPage tells whether whoever wrote the brief is the only one who verified it. Unknown is where the
// history cannot say it: it does not show who wrote the brief, or in all the finished briefs it shows
// one account alone. runs are those that answer the checks now. unread is why an older run that may
// be somebody else's does not count.
func (s *subject) ownPage() (is fact.Result, author fact.Actor, runs []*fact.Event, unread []Reason) {
	if runs = s.proofs(); len(runs) == 0 {
		return fact.Fail, author, nil, nil
	}
	p := s.pages()
	c := s.origin(p, s.b.Path)
	if c == nil {
		return fact.Unknown, author, runs, nil
	}
	author, is = c.Author, fact.Pass
	byAuthor := func(e *fact.Event) fact.Result {
		by := fact.Pass
		for _, a := range s.madeBy(e) {
			switch same(a, author) {
			case fact.Fail:
				return fact.Fail
			case fact.Unknown:
				by = fact.Unknown
			}
		}
		return by
	}
	for _, e := range runs {
		switch byAuthor(e) {
		case fact.Fail:
			return fact.Fail, author, runs, nil
		case fact.Unknown:
			is = fact.Unknown
		}
	}
	for _, c := range s.b.Checks {
		yes, why := s.anotherRan(c, byAuthor)
		if yes {
			return fact.Fail, author, runs, nil
		}
		unread = append(unread, why...)
	}
	if is == fact.Pass && !slices.ContainsFunc(p.known, func(a fact.Actor) bool { return a.Same(author) == fact.Fail }) {
		is = fact.Unknown
	}
	return is, author, runs, unread
}

// anotherVerifier: who wrote a brief chose its checks too, so somebody else has to have run one of them.
// A person who did not write it can accept these runs of this revision, and says why.
func (s *subject) anotherVerifier(fact.Status) []Reason {
	is, author, runs, unread := s.ownPage()
	if is != fact.Pass {
		return nil // who cannot be told apart is no proof of anything; see Unplaced
	}
	p, line, why := s.acceptedOwn(author, runs)
	if p != nil {
		return nil
	} else if s.t.Forge == nil {
		return unknown("forge-unread", "operator", "the forge was not read, so whether a person accepted that only the author of the brief verified it is not known")
	}
	nobody := author.Called() + " wrote this brief, and nobody else ran a check of it that counts"
	if len(unread) > 0 {
		nobody += " (an earlier run may be somebody else's, and does not count because the forge did not say it: " + unread[0].Detail + ")"
	}
	return append(fail("own-brief", "verifier", nobody+"; let another verifier run them, or let another mapped person comment \""+
		line+" because <why>\", with the reason in place of <why> and no condition, question or no in it, on the pull request that delivered the work, or on "+s.theIssue()), why...)
}

// acceptedOwn is the comment of a person who accepts that nobody but the author made these runs. line is
// how it starts.
func (s *subject) acceptedOwn(author fact.Actor, runs []*fact.Event) (p *proven, line string, why []Reason) {
	of := []string{fmt.Sprint(max(s.b.Revision, 1))}
	for _, e := range runs {
		of = append(of, recordDigest(e))
	}
	slices.Sort(of[1:])
	this := fact.Digest(of)
	p, why = s.approve(scopeOwnBrief, false, func(p proven) []Reason {
		if p.bound != this {
			return fail("approval-elsewhere", "human", "the comment is about other runs, or about another revision of the brief")
		} else if is := same(p.by, author); is == fact.Pass {
			return fail("own-brief", "human", "whoever wrote the brief cannot accept it for somebody else")
		} else if is != fact.Fail {
			return unknown("own-brief", "human", "it cannot be shown that whoever says so did not write the brief")
		} else if p.reason == "" {
			return held("own-brief", "human", "the comment does not say why the runs of the author are enough; write the line again, and end it with \"because\" and the reason")
		}
		return nil
	})
	return p, "approve " + string(s.b.ID) + " " + scopeOwnBrief + " " + this, why
}

// Alone is a brief that nobody but its author verified.
type Alone struct {
	Author string `json:"author"`
	Word   string `json:"word"` // what a person said to that, or that nobody did; without a name
}

// byTheRecord starts what the change to verified keeps of the comment, for whoever cannot read the forge.
const byTheRecord = "nobody but its author verified it, and "

// Alone tells of a brief that was verified under records by its author alone. Nil: somebody else ran a
// check too, or it cannot be told; see Unplaced.
func (g *Gate) Alone(b *tree.Brief) *Alone {
	if !provenHere(b) {
		return nil
	}
	s := g.subject(b)
	is, author, runs, unread := s.ownPage()
	if is != fact.Pass {
		return nil
	}
	p, _, why := s.acceptedOwn(author, runs)
	if p != nil {
		return &Alone{author.Called(), aPerson(p.reason)}
	}
	known := s.t.Forge != nil && verdict(why).Result != fact.Unknown
	for _, e := range slices.Backward(b.Events) {
		if !known && e.Kind == fact.KState && e.State != nil && e.State.To == fact.Verified && e.Basis == fact.Recorded {
			if _, word, kept := strings.Cut(e.State.Why, byTheRecord); kept {
				_, reason, _ := strings.Cut(word, acceptedThat)
				return &Alone{author.Called(), aPerson(reason) + " (as recorded then; the comment was not read now)"}
			}
			break
		}
	}
	switch {
	case len(unread) > 0:
		return nil // an earlier run by somebody else may count once the forge says who made its record
	case known:
		return &Alone{author.Called(), "no comment of a person accepts the runs as they are now"}
	}
	return &Alone{author.Called(), "whether a person accepted that was not read"}
}

const acceptedThat = " accepted that because "

// accepted is for the record, which alone names the person.
func (p *proven) accepted() string { return p.name + acceptedThat + p.reason }

// aPerson says the same to everybody else.
func aPerson(because string) string { return "a person" + acceptedThat + because }

// Unnamed is what the change to verified keeps of the comment, for everybody but the record.
func Unnamed(why string) string {
	before, word, kept := strings.Cut(why, byTheRecord)
	_, reason, said := strings.Cut(word, acceptedThat)
	if !kept || !said {
		return why
	}
	return before + byTheRecord + aPerson(reason)
}

// provenHere: the brief became verified, or more, under records and not by the conversion.
func provenHere(b *tree.Brief) bool {
	e := b.State.Since
	return !b.Archived && b.State.Status.Rank() >= fact.Verified.Rank() && e != nil && e.Basis == fact.Recorded
}

// ByAuthorAlone names the briefs that nobody but their author verified, with who accepted that and why.
func ByAuthorAlone(t *tree.Tree) (out []tree.Finding) {
	g := New(t)
	for _, b := range g.head.all {
		if a := g.Alone(b); a != nil {
			out = append(out, tree.Finding{Rule: "gate-own-brief-alone", Sev: tree.Notice, Path: b.Path, Brief: b.ID,
				Msg: "nobody but " + a.Author + ", who wrote it, verified this brief; " + a.Word})
		}
	}
	return out
}

// Unplaced notes the briefs that were verified under records and whose history does not tell their
// author from their verifier.
func Unplaced(t *tree.Tree) []tree.Finding {
	g := New(t)
	var ids []string
	for _, b := range g.head.all {
		if !provenHere(b) {
			continue
		} else if is, _, _, _ := g.subject(b).ownPage(); is == fact.Unknown {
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
