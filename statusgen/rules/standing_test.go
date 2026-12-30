package rules

import (
	"slices"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Everything a base can have wrong is no fault of a change that leaves it alone.
func TestWhatTheBaseHasIsNotTheChange(t *testing.T) {
	for _, p := range plants {
		tr := clean()
		if p.base || p.rule == "empty-root" {
			continue
		}
		p.do(tr)
		tr.Base = clean()
		p.do(tr.Base)
		fs := tree.Run(tr, Table)
		n := Standing(tr, Table, fs)
		for _, f := range fs {
			if f.Sev == tree.Problem {
				t.Errorf("%s/%s: %s %s still counts: %s", p.rule, p.name, f.Rule, subject(f), f.Msg)
			}
			if f.AtBase {
				n--
			}
		}
		if n != 0 {
			t.Errorf("%s/%s: the count is off by %d", p.rule, p.name, n)
		}
	}
}

func TestStanding(t *testing.T) {
	do := func(fs ...func(*tree.Tree)) func(*tree.Tree) {
		return func(t *tree.Tree) {
			for _, f := range fs {
				f(t)
			}
		}
	}
	lost := func(id fact.ID, ref string) func(*tree.Tree) {
		return func(t *tree.Tree) { t.ByID[id].Depends = append(t.ByID[id].Depends, ref) }
	}
	link := func(doc, line int, target string) func(*tree.Tree) {
		return func(t *tree.Tree) {
			t.Docs[doc].Links = append(t.Docs[doc].Links, tree.Link{Line: line, Target: target, OK: fact.Fail})
		}
	}
	unread := func(t *tree.Tree) {
		t.Gaps = append(t.Gaps, tree.Gap{Path: "docs/streams/alpha/brief-02-x.md", Why: "yaml: line 3", Blocks: true})
	}
	words := func(n int) func(*tree.Tree) { return func(t *tree.Tree) { t.Docs[2].Words = n } }
	twice := func(n int) func(*tree.Tree) { // that many checks c1
		return func(t *tree.Tree) {
			b := t.ByID["alpha/01"]
			for range n - 1 {
				b.Checks = append(b.Checks, b.Checks[0])
			}
		}
	}
	ack := func(st fact.Status) func(*tree.Tree) {
		return do(state("alpha/02", st), func(t *tree.Tree) { set(t.Reg.Findings, 1, "class", "once") })
	}
	hold := func(why ...string) func(*tree.Tree) {
		return func(t *tree.Tree) {
			b := t.ByID["alpha/01"]
			for _, w := range why {
				b.Holds = append(b.Holds, tree.Hold{Why: w, OnCard: true})
			}
		}
	}
	bound := func(where string) func(*tree.Tree) {
		return func(t *tree.Tree) {
			set(t.Reg.Deploys, 0, "brief", "alpha/02")
			set(t.Reg.Deploys, 0, "environment", where)
		}
	}
	bare := func(id fact.ID, st fact.Status) func(*tree.Tree) {
		return func(t *tree.Tree) { t.ByID[id].Checks, t.ByID[id].State.Status = nil, st }
	}
	empty := func(t *tree.Tree) { t.Streams = nil }
	old := lost("alpha/01", "alpha/77")
	for name, c := range map[string]struct {
		base, head    func(*tree.Tree)
		stands, fails int
	}{
		"left alone":                             {old, old, 1, 0},
		"new":                                    {do(), old, 0, 1},
		"an old and a new one":                   {old, do(old, lost("alpha/02", "alpha/78")), 1, 1},
		"moved to another brief":                 {old, lost("alpha/02", "alpha/77"), 0, 1},
		"another one in its place":               {old, lost("alpha/01", "alpha/78"), 0, 1},
		"mended":                                 {old, do(), 0, 0},
		"an old link further down":               {link(1, 4, "a.md"), link(1, 9, "a.md"), 1, 0},
		"the same link once more":                {link(1, 4, "a.md"), do(link(1, 4, "a.md"), link(1, 9, "a.md")), 1, 1},
		"the same link on another page":          {link(1, 4, "a.md"), link(0, 4, "a.md"), 0, 1},
		"a page that got longer":                 {words(9000), words(9001), 0, 1},
		"a page that got shorter":                {words(9000), words(8999), 1, 0},
		"a page that is too long now":            {words(10), words(9000), 0, 1},
		"a finding against work that runs on":    {ack(fact.InProgress), ack(fact.InProgress), 1, 0},
		"a finding against work that moves on":   {ack(fact.InProgress), ack(fact.Implemented), 0, 1},
		"no check, and it stands still":          {bare("alpha/01", fact.InProgress), bare("alpha/01", fact.InProgress), 1, 0},
		"no check, and it moves on":              {bare("alpha/01", fact.InProgress), bare("alpha/01", fact.Implemented), 0, 1},
		"no check, and it is given back":         {bare("alpha/01", fact.InProgress), bare("alpha/01", fact.Todo), 1, 0},
		"no check, and it is put on hold":        {bare("alpha/01", fact.InProgress), bare("alpha/01", fact.Blocked), 1, 0},
		"no check, and it goes on after that":    {bare("alpha/01", fact.Blocked), bare("alpha/01", fact.InProgress), 0, 1},
		"a lost reference, and it starts":        {old, do(old, state("alpha/01", fact.Verified)), 0, 1},
		"withdrawn, but nobody says when or why": {old, do(old, state("alpha/01", fact.Withdrawn)), 1, 2},
		"a second hold beside a bad one":         {hold("a"), hold("a", "b"), 1, 1},
		"a deployment to somewhere else":         {bound("staging"), bound("live"), 0, 1},
		"one check less with that id":            {twice(3), twice(2), 1, 0},
		"one check more with that id":            {twice(2), twice(3), 1, 1},
		"a file nobody can read":                 {unread, unread, 1, 0},
		"the same, which the change edits":       {unread, do(unread, func(t *tree.Tree) { t.Changed = []string{"docs/streams/alpha/brief-02-x.md"} }), 0, 1},
		"a base with nothing in it":              {empty, empty, 0, 1},
		"a record rewritten":                     {func(t *tree.Tree) { t.ByID["alpha/04"].Events[0].Note = "as it was" }, do(), 0, 1},
	} {
		tr := clean()
		c.head(tr)
		tr.Base = clean()
		c.base(tr.Base)
		only := slices.DeleteFunc(slices.Clone(Table), func(r tree.Rule) bool {
			return !slices.Contains([]string{"ref-resolves", "dead-link", "word-budget", "unreadable", "empty-root", "history-edited", "check-schema", "finding-blocks", "no-check", "brief-schema", "deploy-ready"}, r.ID)
		})
		fs := tree.Run(tr, only)
		stands, fails := Standing(tr, only, fs), 0
		for _, f := range fs {
			if f.Sev == tree.Problem {
				fails++
			}
		}
		if stands != c.stands || fails != c.fails {
			t.Errorf("%s: %d stand and %d fail, want %d and %d: %v", name, stands, fails, c.stands, c.fails, fs)
		}
	}
}
