package gate

import (
	"maps"
	"slices"
	"strconv"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// webFlow is the account that commits what the forge makes itself, for whoever asked it to. Such a
// commit is signed by the forge only when nobody typed an author.
const webFlow = 19864447

// maker is the account that made a commit by the forge's own word. A signature with a key of one's
// own speaks for the committer, and the author beside it is typed like any other. That the forge
// signs nothing with a typed author (measured for a person's token, documented for an app's) is relied
// on here and nowhere else: were it wrong, web-flow would prove nothing, and what stays is the comment
// that ranBy takes too.
func maker(c *tree.Signed) (fact.Actor, bool) {
	ok := c.Verified && c.Author.UID != 0 && c.Author.UID != webFlow && (c.Committer.UID == webFlow || c.Committer.UID == c.Author.UID)
	return c.Author, ok
}

// signer is who made a commit of the history, as far as the forge vouches for it.
func (g *Gate) signer(c *tree.Commit) (fact.Actor, []Reason) {
	s, why := g.signed(c)
	if s == nil {
		return fact.Actor{}, why
	}
	who, ok := maker(s)
	changes, read := s.Changes.All()
	if !read {
		return who, unknown("runner-unread", "operator", "which pull request holds commit "+short(c.Hash)+" was not read")
	}
	// The forge names the pull request of a squash into a side branch as well: so it did for all 13
	// merges into side branches that were looked at. That it always does is not promised, so a commit
	// that no pull request holds counts only on main itself, and only if no merge that was read made it.
	if len(changes) == 0 {
		// A list that stops before the oldest merge is the normal case: there the forge's word on the commit stands alone.
		prs, unread := g.t.Forge.ListPRs("prs")
		if unread != "" {
			return who, unknown("runner-unread", "operator", "the merged pull requests were not read, and one may have made commit "+short(c.Hash)+": "+unread)
		}
		if i, landed := g.lane().at[c.Hash]; !landed || g.lane().brought[i][0] != c || len(c.Parents) > 1 || slices.ContainsFunc(prs, func(p *tree.PR) bool { return p.Merge == c.Hash }) {
			return who, unknown("runner-unconfirmed", "verifier", "the forge names no pull request that holds commit "+short(c.Hash)+", and it was not made on main itself, so it may be a squash of somebody else's commits; land the record with a pull request of its own")
		}
	}
	for _, ch := range changes {
		if ch.Merge != s.SHA || len(c.Parents) > 1 {
			continue
		}
		// The forge signs a squash merge in the name of the opener, whoever wrote what went into it.
		parts, read := s.Parts.All()
		if !read {
			return who, unknown("runner-unread", "operator", "#"+strconv.Itoa(ch.Number)+" was merged as one commit, and who made its commits was not read: "+g.t.Forge.Missing["change-commits change "+strconv.Itoa(ch.Number)])
		}
		ok = ok && len(parts) > 0
		for i := range parts {
			by, sure := maker(&parts[i])
			ok = ok && sure && by.UID == who.UID
		}
	}
	if !ok && s.Mute {
		return who, unknown("runner-unconfirmed", "verifier", "what is read from this forge does not say who made commit "+short(c.Hash))
	} else if !ok {
		return who, unknown("runner-unconfirmed", "verifier", "the forge does not confirm who made commit "+short(c.Hash)+"; land the record with deskevidence --run-record, and not with a commit made by hand")
	}
	return who, nil
}

func (g *Gate) signed(c *tree.Commit) (*tree.Signed, []Reason) {
	if g.t.Forge == nil {
		return nil, unknown("forge-unread", "operator", "the forge was not read, so who made commit "+short(c.Hash)+" is not known")
	}
	if s := g.t.Forge.Commits[c.Hash]; s != nil {
		return s, nil
	}
	why := g.t.Forge.Unread("commit " + c.Hash)
	if why == "" {
		why = "nobody asked"
	}
	return nil, unknown("runner-unread", "operator", "who made commit "+short(c.Hash)+" was not read from the forge: "+why)
}

// ranBy: who ran the checks is a word of the forge, which nobody can type. It knows the maker of the
// commit that holds the record, and the author of a comment about it.
func (s *subject) ranBy(e *fact.Event, about string) []Reason {
	c := s.landedBy(e)
	if c == nil {
		return unknown("event-unlanded", "operator", about+"no commit in the history that was read carries the record "+e.Src)
	}
	this := recordDigest(e)
	if no := s.overruled(0, scopeRun, this); no != nil && s.t.Forge != nil {
		return no
	}
	if e.Run.Signed != "" {
		return s.stated(e)
	}
	who, why := s.signer(c)
	if why == nil && who.UID != e.By.UID {
		return fail("actor-forged", "verifier", about+"the record says "+e.By.Called()+" ran it, and the forge says "+another(e.By, who)+" wrote that")
	}
	if why == nil {
		// The opener is a second word of the forge for the same thing.
		changes, _ := s.t.Forge.Commits[c.Hash].Changes.All() // signer would have said so
		if len(changes) == 0 || slices.ContainsFunc(changes, func(ch tree.Change) bool { return ch.Opener.UID == who.UID }) {
			return nil
		}
		why = unknown("runner-unconfirmed", "verifier", "the record came with #"+strconv.Itoa(changes[0].Number)+", which "+changes[0].Opener.Called()+" opened and not the runner")
	}
	mine := func(p proven) []Reason {
		if p.bound != this || p.by.UID != e.By.UID && p.name == "" {
			return fail("approval-elsewhere", "reviewer", "the comment is about another record, or by neither its runner nor a mapped person")
		}
		return s.outside(p.by)
	}
	if p, _ := s.approve(scopeRun, true, mine); p != nil {
		return nil
	}
	return unknown(why[0].Code, why[0].Owner, about+why[0].Detail+"; or let whoever ran it, or a mapped person, comment \"approve "+string(s.b.ID)+" "+scopeRun+" "+this+"\" on the pull request that delivered the work")
}

// another is how a sentence speaks of b, where it has named a and they are not the same.
func another(a, b fact.Actor) string {
	if a.Called() == b.Called() {
		return "somebody else"
	}
	return b.Called()
}

// mayRun: the account is the verifier of the roster or a mapped person.
func (s *subject) mayRun(who fact.Actor, about string) []Reason {
	if who.UID != s.people.Bots["verifier"].UID && !slices.ContainsFunc(slices.Collect(maps.Values(s.people.Humans)), func(a fact.Actor) bool { return a.UID == who.UID }) {
		return unknown("actor-unlisted", "operator", about+"whoever ran it, "+who.Called()+", is neither the verifier of the roster nor a mapped person, so its run does not count")
	}
	return nil
}

// openers are the accounts behind a commit whose address anybody could have typed: whoever opened
// the pull request that holds it, or whoever made it when there is none.
func (g *Gate) openers(c *tree.Commit) ([]fact.Actor, []Reason) {
	s, why := g.signed(c)
	if s == nil {
		return nil, why
	}
	changes, _ := s.Changes.All() // signer says so
	if len(changes) == 0 {
		who, why := g.signer(c)
		if why != nil {
			return nil, unknown("actor-unknown", "author", "commit "+short(c.Hash)+" is on no pull request, and the forge does not confirm who made it; open one")
		}
		return []fact.Actor{who}, nil
	}
	var out []fact.Actor
	for _, ch := range changes {
		out = append(out, ch.Opener)
	}
	return out, nil
}

// hands are the accounts behind a commit as the forge knows them: who opened each pull request that
// holds it, and if it is one's squash, who is behind its parts, of whom writers tells which count. It is
// false when that is not all.
func (g *Gate) hands(sha string, seen map[string]bool, writers func(string, fact.Actor) []fact.Actor) (out []fact.Actor, whole bool) {
	if g.t.Forge == nil || g.t.Forge.Commits[sha] == nil {
		return nil, false
	}
	seen[sha] = true
	s, c := g.t.Forge.Commits[sha], g.commit(sha)
	changes, read := s.Changes.All()
	if !read {
		return nil, false
	}
	if len(changes) == 0 {
		if c == nil {
			return nil, false
		}
		by, why := g.openers(c)
		return by, why == nil
	}
	whole = true
	for _, ch := range changes {
		out = append(out, ch.Opener)
		if ch.Merge != sha || c != nil && len(c.Parents) > 1 {
			continue // the parts of a merge are commits of their own
		}
		parts, read := s.Parts.All()
		whole = whole && read && len(parts) > 0
		for _, p := range parts {
			out = append(out, writers(p.SHA, p.Author)...)
			if !seen[p.SHA] {
				by, ok := g.hands(p.SHA, seen, writers)
				out, whole = append(out, by...), whole && ok
			}
		}
	}
	return out, whole
}

// everyAuthor counts whoever a commit names, for hands.
func everyAuthor(_ string, author fact.Actor) []fact.Actor { return []fact.Actor{author} }

// parts are the commits that hands looks at behind a squash. Without them it says itself that some are missing.
func (g *Gate) parts(sha string) []tree.Signed {
	if g.t.Forge == nil || g.t.Forge.Commits[sha] == nil {
		return nil
	}
	s, c := g.t.Forge.Commits[sha], g.commit(sha)
	changes, read := s.Changes.All()
	if !read || c != nil && len(c.Parents) > 1 || !slices.ContainsFunc(changes, func(ch tree.Change) bool { return ch.Merge == sha }) {
		return nil
	}
	if parts, read := s.Parts.All(); read {
		return parts
	}
	return nil
}
