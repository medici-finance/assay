package gate

import (
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// isRewrite: the conversion put another check in the place of one, from the reviewed list.
func (s *subject) isRewrite(e *fact.Event) bool {
	return e.Kind == fact.KCheckChange && e.Change != nil && e.Basis == fact.Imported && e.Commit == "" && strings.TrimSpace(e.Change.Why) != ""
}

// rewrites: an event of the conversion under judgement says this about the check.
func (s *subject) rewrites(d fact.CheckChange) bool {
	return slices.ContainsFunc(s.b.Events, func(e fact.Event) bool {
		return s.isRewrite(&e) && e.Change.Check == d.Check && e.Change.Old == d.Old && e.Change.New == d.New
	})
}

// converting: the change turns the board into records, and none was kept before.
func (s *subject) converting() bool { return s.newlyNative() && !s.keepsRecords() }

// testDatabase is what a check declares that reads the login of the disposable test database.
const testDatabase = "service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN"

// given: the check with this hash asks what it asked on the base, and converting only wrote down
// what it needs around it, and where it runs. That is the hash it had there.
func (s *subject) given(hash string) string {
	i := slices.IndexFunc(s.b.Checks, func(c fact.Check) bool { return c.Hash() == hash })
	if i < 0 || s.was == nil {
		return ""
	}
	now := s.b.Checks[i]
	j := slices.IndexFunc(s.was.Checks, func(c fact.Check) bool { return c.ID == now.ID })
	if j < 0 {
		return ""
	}
	was := s.was.Checks[j]
	if !asks(was, now) {
		return ""
	}
	return was.Hash()
}

// asks: now asks what was asked, and only says more about what it needs around it and where it runs.
func asks(was, now fact.Check) bool {
	for _, x := range slices.Concat(was.Needs, was.Repos) {
		if !slices.Contains(now.Needs, x) && !slices.Contains(now.Repos, x) {
			return false
		}
	}
	if was.In == "" && slices.Contains(now.Repos, now.In) {
		was.In = now.In
	}
	if was.Env == "" && now.Env == testDatabase && strings.Contains(now.Run, "ASSAY_TEST_POSTGRES_DSN") {
		was.Env = now.Env
	}
	was.Needs, was.Repos, now.Needs, now.Repos = nil, nil, nil, nil
	return canon(question(was)) == canon(question(now)) && was.Script == now.Script
}

// keyOnBase is the key the event had on the base. A run names its checks by what they asked.
func (s *subject) keyOnBase(e *fact.Event) string {
	if e.Run == nil || !s.converting() {
		return eventKey(e)
	}
	c, run := *e, *e.Run
	run.Checks = slices.Clone(run.Checks)
	for i := range run.Checks {
		if old := s.given(run.Checks[i].Hash); old != "" {
			run.Checks[i].Hash = old
		}
	}
	c.Run = &run
	return eventKey(&c)
}

// isAnswer: a question that the old page asked, and what the reviewed list answers. It decides nothing.
func isAnswer(e *fact.Event) bool {
	return e.Kind == fact.KNote && e.Basis == fact.Imported && strings.HasPrefix(e.Note, "Question ") && strings.Contains(e.Note, "\nAnswer: ")
}

// keepsRecords: some stream of the base is converted already, so this is not the conversion.
func (g *Gate) keepsRecords() bool {
	return g.t.Base != nil && slices.ContainsFunc(slices.Concat(g.t.Base.Streams, g.t.Base.Archived), func(s *tree.Stream) bool { return s.Native })
}

// rewritten: what a check was turned into by the one conversion of the repository was approved by
// the person who merged that. Any other needs the approval that every change of a check needs.
func (s *subject) rewritten(ch *fact.Event) []Reason {
	why := s.byTheConversion(ch)
	if why == nil {
		return nil
	}
	var changers []fact.Actor
	var by []*tree.Commit
	if c := s.brought(ch); c != nil {
		changers, by = append(changers, c.Author), append(by, c)
	}
	if more := s.checksApproved(changers, by, s.agentsMend && !s.flags.guarded()); more != nil {
		return append(why, more...)
	}
	return nil
}

func (s *subject) byTheConversion(ch *fact.Event) []Reason {
	about := "check " + ch.Change.Check + " was rewritten after delivery, "
	person := func(why string) []Reason { return unknown("change-unproven", "human", about+why) }
	git := s.t.Landed()
	switch {
	case !s.isRewrite(ch):
		return person("and the record does not say why")
	case !s.stands(ch.Change):
		return person("and it does not read any more as it was approved")
	case git == nil || git.Shallow:
		return unknown("change-unproven", "operator", about+"and the history was not read to its start, so nobody can tell with which change")
	case git.Converted == nil || !s.wholeBoard():
		return person("and the board was not converted in one change")
	case s.broughtBy(ch) != git.Converted:
		return person("and not by the conversion of the board")
	}
	return s.ownersMerge(git.Converted, about)
}

// ownersMerge: a mapped human merged it, with the button that makes a merge commit in their name.
func (s *subject) ownersMerge(c *tree.Commit, about string) []Reason {
	switch {
	case c.PR == 0:
		return unknown("change-unproven", "human", about+"and the conversion landed without a pull request, so nobody is known to have merged it")
	case len(c.Parents) < 2:
		return unknown("change-unproven", "human", about+"and the conversion was merged with \"Squash and merge\", which does not show who merged it; only \"Create a merge commit\" does. The check now needs the usual approval of a changed check")
	}
	if _, why := s.author(&tree.Comment{Author: c.Author}, false); why != nil {
		return unknown("change-unproven", "human", about+"and no mapped human merged the conversion")
	}
	if s.t.Forge == nil {
		return unknown("forge-unread", "operator", about+"and the forge was not read, so nobody can tell whether the conversion was merged there")
	}
	switch pr := s.t.Forge.PRs[c.PR]; {
	case pr == nil:
		return unknown("change-unproven", "operator", about+"and the pull request of the conversion was not read")
	case pr.Merge != c.Hash:
		return unknown("change-unproven", "human", about+"and the forge names another commit as the merge of the conversion")
	}
	return nil
}

// stands: the check is what the event made of it, or a later change on record starts from there.
func (s *subject) stands(ch *fact.CheckChange) bool {
	now := ""
	if i := slices.IndexFunc(s.b.Checks, func(c fact.Check) bool { return c.ID == ch.Check }); i >= 0 {
		now = s.b.Checks[i].Hash()
	}
	return now == ch.New || slices.ContainsFunc(s.b.Events, func(e fact.Event) bool {
		return e.Kind == fact.KCheckChange && e.Basis == fact.Recorded && e.Change != nil && e.Change.Check == ch.Check && e.Change.Old == ch.New
	})
}

func (s *subject) wholeBoard() bool {
	t := s.t
	if t.Base != nil {
		t = t.Base
	}
	return !slices.ContainsFunc(t.Streams, func(s *tree.Stream) bool { return !s.Native && len(s.Briefs) > 0 })
}

// broughtBy is the landing of the newest change to the file of an imported event.
func (s *subject) broughtBy(e *fact.Event) *tree.Commit {
	c := s.brought(e)
	if c == nil {
		return nil
	}
	return s.t.Landed().Landing[c]
}

func (s *subject) brought(e *fact.Event) *tree.Commit {
	git, file := s.t.Landed(), e.Src
	if i := strings.LastIndexByte(file, ':'); i > 0 {
		file = file[:i]
	}
	if git == nil {
		return nil
	}
	return git.Touched[file]
}
