package brief

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/board"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// What each word of statusgen's about brief s/08 makes of the job. s/01 is done, s/03 open, s/04 landed, s/05 withdrawn, s/06 open and
// in the archive, s/07 open and one of two files with its number, s/09 unreadable, s/10 not there.
func TestJobOfADecision(t *testing.T) {
	const commit = "c0"
	type given struct {
		b   *Board
		br  *tree.Brief
		d   *board.Decision
		own []string // what the fleet has landed
	}
	needs := func(ref string, change func(r *board.Reason)) func(g *given) {
		return func(g *given) {
			r := board.Reason{Code: board.Depends, State: fact.Fail, Ref: ref, Detail: "is open"}
			if change != nil {
				change(&r)
			}
			g.d.Reasons = append(g.d.Reasons, r)
		}
	}
	landed := func(g *given) { g.br.State.Status = fact.Implemented }
	for what, c := range map[string]struct {
		do   []func(g *given)
		want Job // Key, Title, BriefPath, Gate, Checks and Brief are those of an ordinary job unless they are named here
	}{
		"nothing":                                {},
		"it waits for an open one":               {[]func(*given){needs("s/03", nil)}, Job{Waits: true, Depends: []string{"s/03"}}},
		"twice for the same":                     {[]func(*given){needs("s/03", nil), needs("s/03", func(r *board.Reason) { r.Code = board.Gate })}, Job{Waits: true, Depends: []string{"s/03"}}},
		"and for one that landed":                {[]func(*given){needs("s/04", nil)}, Job{Waits: true, Depends: []string{"s/04"}}},
		"that is only advice":                    {[]func(*given){needs("s/03", func(r *board.Reason) { r.Advisory = true })}, Job{}},
		"advice that no job can meet":            {[]func(*given){needs("s/10", func(r *board.Reason) { r.Advisory = true })}, Job{}},
		"advice of another kind":                 {[]func(*given){needs("s/10", func(r *board.Reason) { r.Code, r.Advisory = board.Finding, true })}, Job{}},
		"a person has to do it":                  {[]func(*given){needs("s/03", func(r *board.Reason) { r.Owner = "human" })}, Job{Hold: "it depends on s/03: is open"}},
		"nobody knows":                           {[]func(*given){needs("s/03", func(r *board.Reason) { r.State = fact.Unknown })}, Job{Hold: "it depends on s/03: is open"}},
		"it is not there":                        {[]func(*given){needs("s/10", nil)}, Job{Hold: "it depends on s/10: is open"}},
		"it is withdrawn":                        {[]func(*given){needs("s/05", nil)}, Job{Hold: "it depends on s/05: is open"}},
		"it is in the archive":                   {[]func(*given){needs("s/06", nil)}, Job{Hold: "it depends on s/06: is open"}},
		"it is done, and that is not enough":     {[]func(*given){needs("s/01", nil)}, Job{Hold: "it depends on s/01: is open"}},
		"its file cannot be read":                {[]func(*given){needs("s/09", nil)}, Job{Hold: "it depends on s/09: docs/9.md cannot be read"}},
		"the fleet landed it":                    {[]func(*given){needs("s/03", nil), func(g *given) { g.own = []string{"s/03"} }}, Job{}},
		"landed work waits for nothing":          {[]func(*given){needs("s/10", nil), landed}, Job{Built: true}},
		"nor for the other edges":                {[]func(*given){needs("s/10", func(r *board.Reason) { r.Code = board.Gate }), needs("s/10", func(r *board.Reason) { r.Code = board.Handoff }), needs("s/10", func(r *board.Reason) { r.Code = board.Milestone }), needs("s/10", func(r *board.Reason) { r.Code = board.QueueBreached }), landed}, Job{Built: true}},
		"but other trouble stays":                {[]func(*given){needs("s/10", func(r *board.Reason) { r.Code = board.Finding }), landed}, Job{Built: true, Hold: "open finding s/10"}},
		"nor is it held for one that is unclear": {[]func(*given){func(g *given) { g.br.Depends = []string{"s/07"} }, landed}, Job{Built: true}},
		"but open work is":                       {[]func(*given){func(g *given) { g.br.Depends = []string{"s/07"} }}, Job{Hold: "waits for s/07, of which it is not clear what it says"}},
		"what its lists name is kept if it is a job": {[]func(*given){func(g *given) {
			g.br.Depends, g.br.Gates = []string{"s/10", "s/03", "s/01"}, []fact.Edge{{Ref: "s/01"}}
		}}, Job{Depends: []string{"s/01"}}},
		"a file that cannot be read":                     {[]func(*given){func(g *given) { g.br.Path = "none" }}, Job{BriefPath: "none", Brief: "T", Hold: "its file cannot be read: gone"}},
		"no file":                                        {[]func(*given){func(g *given) { g.br.Path = "" }}, Job{BriefPath: "-", Brief: "T", Unread: true, Hold: "the board lists it but there is no brief file"}},
		"its text gives another number":                  {[]func(*given){func(g *given) { g.br.Name = "s/8" }}, Job{Hold: "its file says number 08 and its text 8, so what depends on 8 does not find it"}},
		"or one of another brief, which the board tells": {[]func(*given){func(g *given) { g.br.Name = "s/18" }}, Job{}},
		"or no name of a brief":                          {[]func(*given){func(g *given) { g.br.Name = "8" }}, Job{}},
		"blocked":                                        {[]func(*given){func(g *given) { g.br.BlockedBy = strings.Repeat("x", 300) }}, Job{Hold: "blocked by " + first(strings.Repeat("x", 300), 200)}},
		"a person must rule":                             {[]func(*given){func(g *given) { g.d.Holds = []tree.Hold{{Why: "two ways"}} }}, Job{Hold: "a person must rule on this first: two ways"}},
		"bad fields":                                     {[]func(*given){func(g *given) { g.br.Bad = []string{"wave", "gate"} }}, Job{Hold: "these fields cannot be read: wave, gate"}},
		"in progress comes first, and the rest is in order": {[]func(*given){needs("s/10", nil), needs("s/05", nil), needs("s/10", nil), func(g *given) { g.br.State.Status = fact.InProgress }}, Job{Hold: "in progress under the old tools; it depends on s/05: is open; it depends on s/10: is open"}},
		"a word that is not known":                          {[]func(*given){func(g *given) { g.br.State.Status = "odd"; g.br.Bad = []string{"a"} }}, Job{Hold: "the board says it is odd; these fields cannot be read: a"}},
		"no reason to wait if it is landed":                 {[]func(*given){needs("s/03", nil), landed}, Job{Built: true, Depends: []string{"s/03"}}},
		"done elsewhere":                                    {[]func(*given){func(g *given) { g.br.State.Status, g.br.Bad = fact.Done, []string{"a"} }}, Job{Done: commit}},
		"it is known by which commit": {[]func(*given){func(g *given) {
			g.br.State.Status, g.br.State.Delivery = fact.Verified, &fact.Event{Commit: strings.Repeat("a", 40)}
		}}, Job{Done: strings.Repeat("a", 40)}},
		"it is not known in full": {[]func(*given){func(g *given) { g.br.State.Status, g.br.State.Delivery = fact.Verified, &fact.Event{Commit: "aaaaaaa"} }}, Job{Done: commit}},
		"the fleet did it": {[]func(*given){func(g *given) {
			g.own, g.br.State.Delivery = []string{"s/08"}, &fact.Event{Commit: strings.Repeat("a", 40)}
		}}, Job{Done: commit}},
		"another brief waits for a person": {[]func(*given){landed, func(g *given) {
			g.b.board.Waiting = []board.Wait{{ID: "s/04", Bucket: board.OnlyYou}}
		}}, Job{Built: true}},
	} {
		t.Run(what, func(t *testing.T) {
			ids := map[fact.ID]*tree.Brief{}
			for id, status := range map[fact.ID]fact.Status{"s/01": fact.Done, "s/03": fact.Todo, "s/04": fact.Implemented, "s/05": fact.Withdrawn, "s/06": fact.Todo, "s/07": fact.Todo, "s/08": fact.Todo} {
				ids[id] = &tree.Brief{ID: id, Name: string(id), Title: "T", Path: "docs/" + id.Num() + ".md", Gate: "model", RiskSet: true, Archived: id == "s/06", State: fact.State{Status: status}, Meta: map[string]any{"checks": 1},
					Checks: []fact.Check{{ID: "1", Class: "ci", Run: "look", Expect: []fact.Expect{{Kind: "exit", Op: "==", Value: "0"}}}}}
			}
			tr := &tree.Tree{ByID: ids}
			tr.ReadBy(func(p string) ([]byte, error) {
				if p == "none" {
					return nil, errors.New("gone")
				}
				return []byte("text"), nil
			})
			g := given{b: &Board{Commit: commit, tree: tr, board: &board.Board{}, lost: map[fact.ID]string{"s/09": "docs/9.md"}, unclear: map[string]bool{"docs/07.md": true}}, br: ids["s/08"], d: &board.Decision{ID: "s/08"}}
			for _, do := range c.do {
				do(&g)
			}
			got, want := g.b.job(g.d, g.br, g.own), c.want
			want.Key, want.Title, want.Gate, want.Checks = "s/08", "T", "model", got.Checks
			if want.BriefPath == "" {
				want.BriefPath = "docs/08.md"
			}
			want.BriefPath = strings.Trim(want.BriefPath, "-")
			if want.Brief == "" {
				want.Brief = "text"
			}
			if want.Depends == nil {
				want.Depends = []string{}
			}
			if !reflect.DeepEqual(got, want) || len(got.Checks) != 1 {
				t.Errorf("got  %+v\nwant %+v", got, want)
			}
		})
	}
}

// An issue that stands in for a brief is no job, and neither is what is withdrawn.
func TestOnlyBriefsAreJobs(t *testing.T) {
	tr := &tree.Tree{ByID: map[fact.ID]*tree.Brief{"s/01": {ID: "s/01", Placeholder: true}, "s/02": {ID: "s/02", State: fact.State{Status: fact.Withdrawn}}, "s/03": {ID: "s/03", State: fact.State{Status: fact.Todo}}}}
	b := &Board{tree: tr, board: &board.Board{Decisions: []*board.Decision{{ID: "s/01"}, {ID: "s/02"}, {ID: "s/03"}}}}
	if l := b.Jobs(); len(l) != 1 || l[0].Key != "s/03" {
		t.Errorf("%+v", l)
	}
}

// Two checks with one name stay two, and the job is held, because the evidence of one could stand for the other. In the older form the
// words that no matcher covers go with the check.
func TestChecksOfAJob(t *testing.T) {
	c := fact.Check{ID: "1", Class: "ci", Run: "look", Text: "says so", Expect: []fact.Expect{{Kind: "exit", Op: "==", Value: "0"}}}
	none, asks, bare := c, c, c
	none.ID, asks.ID, asks.Run, bare.ID, bare.Text = "", "2", "", "3", ""
	tr := &tree.Tree{}
	tr.ReadBy(func(string) ([]byte, error) { return []byte("text"), nil })
	b := &Board{tree: tr, board: &board.Board{}}
	for _, old := range []bool{true, false} {
		br := &tree.Brief{ID: "s/08", Path: "p", State: fact.State{Status: fact.Todo}, Checks: []fact.Check{c, c, none, asks, bare}}
		if !old {
			br.Meta = map[string]any{"checks": 1}
		}
		j := b.job(&board.Decision{ID: "s/08"}, br, nil)
		var ids []string
		left := map[string]int{}
		for _, c := range j.Checks {
			ids = append(ids, c.ID)
			left[c.ID] = len(c.Unmatched)
		}
		want := 0
		if old {
			want = 1
		}
		if !slices.Equal(ids, []string{"1", "1 (check 2)", " (check 3)", "2", "3"}) || left["1"] != want || left["2"] != 0 || left["3"] != 0 || !strings.Contains(j.Hold, `two checks have the id "1"`) {
			t.Errorf("%q %v %q", ids, left, j.Hold)
		}
	}
}
