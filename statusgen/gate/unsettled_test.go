package gate

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

var (
	weak = fact.Check{ID: "1", Class: "ci", Run: "true"}
	desk = fact.Actor{Login: "desk[bot]", UID: 14, Kind: "app"}
	// editor changes checks after a delivery.
	editor = fact.Actor{Login: "editor[bot]", UID: 15, Kind: "app"}
)

// told is a delivered brief whose checks were these: before the delivery, after it, and now.
func told(by fact.Actor, before, after, now []fact.Check, f func(*tree.Brief)) (*world, *tree.Brief, *tree.Commit) {
	w := newWorld()
	w.Config.Bots["desk"], w.Config.Bots["editor"] = desk, editor
	b := w.brief("1", f)
	b.DecisionIssue, b.Checks = 7, now
	w.say(b, ada, "approve x/1 design")
	c := w.deliver(b, by)
	since := (*tree.Commit)(nil)
	if ChecksDigest(after) != ChecksDigest(now) {
		since = w.push(editor, b.Path)
	}
	w.AroundBy(func(_ *tree.Brief, at *tree.Commit) ([]fact.Check, []fact.Check, error) {
		switch at {
		case c:
			return before, after, nil
		case since:
			return after, now, nil
		}
		return after, after, nil
	})
	w.pass(b)
	return w, b, c
}

func checksRead(b *tree.Brief) string { return "approve x/1 check-change " + ChecksDigest(b.Checks) }

func TestAnAuthorsOwnCheckProvesNothing(t *testing.T) {
	one, two := testCheck("1"), testCheck("2")
	is := func(cs ...fact.Check) []fact.Check { return cs }
	for name, c := range map[string]struct {
		by                 fact.Actor
		before, after, now []fact.Check
		code, agent, human string // what holds it: with no word, with another agent's, with a person's
		guarded            bool
	}{
		"as it was":                          {by: builder, before: is(one), after: is(one), now: is(one)},
		"added with the work":                {by: builder, before: nil, after: is(one), now: is(one), code: "author-added", agent: "author-added"},
		"changed with the work":              {by: builder, before: is(weak), after: is(one), now: is(one), code: "author-added", agent: "author-added"},
		"one of two added with it":           {by: builder, before: is(one), after: is(one, two), now: is(one, two), code: "author-added", agent: "author-added"},
		"added by the desk":                  {by: desk, before: nil, after: is(one), now: is(one), code: "author-added"},
		"weakened with it, and mended after": {by: builder, before: is(one), after: is(weak), now: is(one), code: "changed-since", agent: "changed-since"},
		"changed after it":                   {by: builder, before: is(weak), after: is(weak), now: is(one), code: "changed-since"},
		"and a person signs it off":          {by: builder, before: is(one), after: is(weak), now: is(one), code: "changed-since", agent: "changed-since", guarded: true},
		"the desk's, and changed after it":   {by: desk, before: nil, after: is(weak), now: is(one), code: "changed-since"},
		"added after it":                     {by: builder, before: is(one), after: is(one), now: is(one, two), code: "changed-since"},
		"added with it, and one after it":    {by: builder, before: nil, after: is(one), now: is(one, two), code: "author-added", agent: "author-added"},
		"the added one got a new number":     {by: builder, before: nil, after: is(one), now: is(two), code: "changed-since", agent: "changed-since"},
		"changed with it, and again after":   {by: builder, before: is(one), after: is(weak, two), now: is(one, two), code: "changed-since", agent: "changed-since"},
		"one dropped with the work":          {by: builder, before: is(one, two), after: is(one), now: is(one), code: "author-added", agent: "author-added"},
		"one dropped after it":               {by: builder, before: is(one, two), after: is(one, two), now: is(one), code: "changed-since"},
		"one dropped by the desk":            {by: desk, before: is(one, two), after: is(one), now: is(one), code: "author-added"},
		"dropped with it, and back after":    {by: builder, before: is(one, two), after: is(one), now: is(one, two), code: "changed-since", agent: "changed-since"},
	} {
		for says, by := range map[string]fact.Actor{"": {}, "agent": reviewer, "human": ada, "the author": c.by, "the editor": editor} {
			w, b, _ := told(c.by, c.before, c.after, c.now, func(b *tree.Brief) {
				if c.guarded {
					b.Gate = "human"
				}
			})
			want := map[string]string{"": c.code, "agent": c.agent, "human": c.human, "the author": c.code, "the editor": c.code}[says]
			if says != "" {
				w.say(b, by, checksRead(b))
			}
			g := New(w.Tree)
			v := g.Decide(b.ID, fact.Verified)
			if says == "the editor" && c.agent == "" && c.code != "changed-since" {
				continue // who changed nothing is another agent
			}
			own := (says == "the author" || says == "the editor") && want != "" && has(v.Reasons, "own-approval")
			if (v.Result == fact.Pass) != (want == "") || want != "" && !own && !has(v.Reasons, want) {
				t.Errorf("%s, word of %q: %s %s, want %q", name, says, v.Result, codes(v.Reasons), want)
			}
		}
	}
}

func TestWhatApprovesAnAuthorsCheck(t *testing.T) {
	for name, c := range map[string]struct {
		do   func(w *world, b *tree.Brief, delivery *tree.Commit)
		code string
	}{
		"a person's line":                  {func(w *world, b *tree.Brief, _ *tree.Commit) { w.say(b, ada, checksRead(b)) }, ""},
		"one on the pull request":          {func(w *world, b *tree.Brief, c *tree.Commit) { w.on(c.PR, ada, checksRead(b)) }, ""},
		"one that names no list of checks": {func(w *world, b *tree.Brief, _ *tree.Commit) { w.say(b, ada, "approve x/1 check-change") }, "approval-elsewhere"},
		"one for the checks as they were": {func(w *world, b *tree.Brief, _ *tree.Commit) {
			w.say(b, ada, "approve x/1 check-change "+ChecksDigest([]fact.Check{weak}))
		}, "approval-elsewhere"},
		"approval of the work itself": {func(w *world, b *tree.Brief, _ *tree.Commit) { w.say(b, ada, "approve x/1") }, "author-added"},
		"a stranger's":                {func(w *world, b *tree.Brief, _ *tree.Commit) { w.say(b, mallory, checksRead(b)) }, "author-added"},
		"taken back": {func(w *world, b *tree.Brief, _ *tree.Commit) {
			w.say(b, ada, checksRead(b))
			w.say(b, ada, "reject x/1 check-change")
		}, "approval-refused"},
		"no forge": {func(w *world, b *tree.Brief, _ *tree.Commit) { w.Forge = nil }, "forge-unread"},
		"the checks were not read": {func(w *world, b *tree.Brief, _ *tree.Commit) {
			w.AroundBy(func(*tree.Brief, *tree.Commit) ([]fact.Check, []fact.Check, error) {
				return nil, nil, errors.New("gone")
			})
		}, "history-unread"},
		"not read, but approved": {func(w *world, b *tree.Brief, _ *tree.Commit) {
			w.AroundBy(func(*tree.Brief, *tree.Commit) ([]fact.Check, []fact.Check, error) {
				return nil, nil, errors.New("gone")
			})
			w.say(b, ada, checksRead(b))
		}, ""},
	} {
		w, b, m := told(builder, nil, []fact.Check{testCheck("1")}, []fact.Check{testCheck("1")}, nil)
		c.do(w, b, m)
		if v := Decide(w.Tree, b.ID, fact.Verified); (v.Result == fact.Pass) != (c.code == "") || c.code != "" && !has(v.Reasons, c.code) {
			t.Errorf("%s: %s %s, want %q", name, v.Result, codes(v.Reasons), c.code)
		}
	}
}

// The delivery itself may land: the control is at the word verified.
func TestAnAuthorsCheckStopsNoMerge(t *testing.T) {
	w, b, _ := told(builder, nil, []fact.Check{testCheck("1")}, []fact.Check{testCheck("1")}, nil)
	allowed(t, w, b.ID, fact.Implemented)
	refused(t, w, b.ID, fact.Verified, "author-added")
}

func TestUnsettled(t *testing.T) {
	one, two := testCheck("1"), testCheck("2")
	w, b, first := told(builder, []fact.Check{one}, []fact.Check{one, two}, []fact.Check{one, two}, nil)
	between := w.push(builder, b.Path)
	second := w.deliver(b, builder)
	at := map[*tree.Commit][2][]fact.Check{first: {{one}, {one, two}}, between: {{one, two}, {weak, two}}, second: {{weak, two}, {one, two}}}
	w.AroundBy(func(_ *tree.Brief, c *tree.Commit) ([]fact.Check, []fact.Check, error) {
		return at[c][0], at[c][1], nil
	})
	us, why := New(w.Tree).Unsettled(b)
	var got []string
	for _, u := range us {
		got = append(got, fmt.Sprintln(u.Check, u.Hash == map[string]string{"1": one.Hash(), "2": two.Hash()}[u.Check], u.Brought, u.Since))
	}
	// Check 1 was weakened between the two and brought back with the second.
	if want := []string{"1 true true true\n", "2 true true false\n"}; !slices.Equal(got, want) || why != nil {
		t.Errorf("got %q %v, want %q", got, why, want)
	}
	if us, why := New(w.Tree).Unsettled(w.brief("2", nil)); us != nil || !has(why, "delivery-unknown") {
		t.Errorf("no delivery: %v %v", us, why)
	}
}

// settling lets the conversion of rewritten say that merging it approves the checks.
func settling(w *world, b *tree.Brief) *fact.Event {
	e := rewriting(b)
	*e = fact.Event{V: 1, Brief: b.ID, Kind: fact.KApproval, Basis: fact.Imported, At: e.At, Src: e.Src, Note: ChecksDigest(b.Checks),
		Approval: &fact.Approval{Scope: scopeCheckChange, Verdict: fact.Pass}}
	w.fold()
	return e
}

func TestTheConversionMaySettleTheChecks(t *testing.T) {
	fitted := func(w *world) {
		now := w.ByID["x/1"].Checks
		w.AroundBy(func(_ *tree.Brief, c *tree.Commit) ([]fact.Check, []fact.Check, error) {
			if c == w.Git.Converted {
				return now, now, nil
			}
			return nil, now, nil // the delivery brought it
		})
	}
	for name, c := range map[string]struct {
		do   func(w *world, b *tree.Brief, e *fact.Event, merge *tree.Commit)
		code string
	}{
		"as it does":                {func(*world, *tree.Brief, *fact.Event, *tree.Commit) {}, ""},
		"software merged it":        {func(_ *world, _ *tree.Brief, _ *fact.Event, m *tree.Commit) { m.Author = writer }, "author-added"},
		"it was squashed":           {func(_ *world, _ *tree.Brief, _ *fact.Event, m *tree.Commit) { m.Parents = m.Parents[:1] }, "author-added"},
		"it was done in parts":      {func(w *world, _ *tree.Brief, _ *fact.Event, _ *tree.Commit) { w.Git.Converted = nil }, "author-added"},
		"it says other checks":      {func(_ *world, _ *tree.Brief, e *fact.Event, _ *tree.Commit) { e.Note = ChecksDigest(nil) }, "author-added"},
		"the tool did not write it": {func(_ *world, _ *tree.Brief, e *fact.Event, _ *tree.Commit) { e.Basis = fact.Recorded }, "wrong-repo"},
		"it is about the delivery":  {func(_ *world, _ *tree.Brief, e *fact.Event, _ *tree.Commit) { e.Approval.Scope = scopeDelivery }, "author-added"},
		"a person signs it off":     {func(_ *world, b *tree.Brief, _ *fact.Event, _ *tree.Commit) { b.Gate = "human" }, "author-added"},
		"it has a risk":             {func(_ *world, b *tree.Brief, _ *fact.Event, _ *tree.Commit) { b.Risk.Customer = true }, "author-added"},
		"it is a no":                {func(_ *world, _ *tree.Brief, e *fact.Event, _ *tree.Commit) { e.Approval.Verdict = fact.Fail }, "author-added"},
		"another change brought it": {func(w *world, b *tree.Brief, _ *fact.Event, _ *tree.Commit) {
			c := w.push(ada, "docs/streams/x/records/1/import.jsonl")
			w.Git.Landing[c] = c
			w.pass(b)
		}, "author-added"},
		"a check was changed since": {func(w *world, b *tree.Brief, _ *fact.Event, _ *tree.Commit) {
			b.Checks = []fact.Check{weak}
			w.fold()
			w.pass(b)
		}, "changed-since"},
	} {
		t.Run(name, func(t *testing.T) {
			w, b, merge := rewritten()
			fitted(w)
			b.DecisionIssue = 7
			w.Forge.Issues[7] = &tree.Issue{Number: 7, Body: "<!-- decision-gate: x/1 -->", Comments: tree.Read[tree.Comment]()}
			c.do(w, b, settling(w, b), merge)
			if c.code == "" {
				allowed(t, w, b.ID, fact.Verified)
			} else {
				refused(t, w, b.ID, fact.Verified, c.code)
			}
		})
	}

	// Without that word the owner's merge says yes to what it rewrote, and to nothing else.
	w, b, _ := rewritten()
	fitted(w)
	refused(t, w, b.ID, fact.Verified, "author-added")
	now := b.Checks
	w.AroundBy(func(_ *tree.Brief, c *tree.Commit) ([]fact.Check, []fact.Check, error) {
		if c == w.Git.Converted {
			return []fact.Check{testCheck("1")}, now, nil
		}
		return []fact.Check{testCheck("1")}, []fact.Check{testCheck("1")}, nil
	})
	allowed(t, w, b.ID, fact.Verified)
	rewriting(b).Change.New = "another"
	refused(t, w, b.ID, fact.Verified, "changed-since")
}

// The owner's merge of the conversion approves the single checks that it names, in a brief that asks for
// a person too, and nothing else.
func TestTheConversionApprovesComparedChecks(t *testing.T) {
	two, three := testCheck("2"), testCheck("3")
	type doing = func(w *world, b *tree.Brief, e *fact.Event, merge *tree.Commit)
	for name, c := range map[string]struct {
		do         doing
		one, other string // what still holds the check on the list, and the one that is not
	}{
		"as it does": {func(*world, *tree.Brief, *fact.Event, *tree.Commit) {}, "", "author-added"},
		"a mark for each": {func(_ *world, _ *tree.Brief, e *fact.Event, _ *tree.Commit) {
			e.Approval.Compared.Checks["2"] = two.Asked()
		}, "", ""},
		"with another hash": {func(_ *world, _ *tree.Brief, e *fact.Event, _ *tree.Commit) {
			e.Approval.Compared.Checks["1"] = weak.Asked()
		}, "author-added", "author-added"},
		"the other's hash": {func(_ *world, _ *tree.Brief, e *fact.Event, _ *tree.Commit) {
			e.Approval.Compared.Checks["1"] = two.Asked()
		}, "author-added", "author-added"},
		"software merged it":  {func(_ *world, _ *tree.Brief, _ *fact.Event, m *tree.Commit) { m.Author = writer }, "author-added", "author-added"},
		"a stranger did":      {func(_ *world, _ *tree.Brief, _ *fact.Event, m *tree.Commit) { m.Author = mallory }, "author-added", "author-added"},
		"it was squashed":     {func(_ *world, _ *tree.Brief, _ *fact.Event, m *tree.Commit) { m.Parents = m.Parents[:1] }, "author-added", "author-added"},
		"done in parts":       {func(w *world, _ *tree.Brief, _ *fact.Event, _ *tree.Commit) { w.Git.Converted = nil }, "author-added", "author-added"},
		"the forge is silent": {func(w *world, _ *tree.Brief, _ *fact.Event, _ *tree.Commit) { delete(w.Forge.PRs, 60) }, "author-added", "author-added"},
		"an agent added it later": {func(w *world, _ *tree.Brief, _ *fact.Event, _ *tree.Commit) {
			c := w.push(builder, "docs/streams/x/records/1/import.jsonl")
			w.Git.Landing[c] = c
		}, "author-added", "author-added"},
		"in a file of its own": {func(w *world, _ *tree.Brief, e *fact.Event, m *tree.Commit) {
			e.Src = "docs/streams/x/records/1/20260101T000000Z-approval.json"
			w.Git.Touched[e.Src] = w.Git.Touched["docs/streams/x/records/1/import.jsonl"]
		}, "author-added", "author-added"},
		"an agent recorded it":   {func(_ *world, _ *tree.Brief, e *fact.Event, _ *tree.Commit) { e.Basis = fact.Recorded }, "wrong-repo", "wrong-repo"},
		"nothing says what list": {func(_ *world, _ *tree.Brief, e *fact.Event, _ *tree.Commit) { e.Approval.Compared.List = "" }, "author-added", "author-added"},
		"it is a no":             {func(_ *world, _ *tree.Brief, e *fact.Event, _ *tree.Commit) { e.Approval.Verdict = fact.Fail }, "author-added", "author-added"},
		"the text changed since": {func(_ *world, b *tree.Brief, _ *fact.Event, _ *tree.Commit) { b.Checks[0].Run += "!" }, "changed-since", "author-added"},
		"one is gone since": {func(_ *world, b *tree.Brief, _ *fact.Event, _ *tree.Commit) {
			b.Checks = []fact.Check{b.Checks[0], three}
		}, "changed-since", "changed-since"},
		"and that is approved": {func(_ *world, b *tree.Brief, e *fact.Event, _ *tree.Commit) {
			e.Approval.Compared.Checks["2"], b.Checks = "", []fact.Check{b.Checks[0], b.Checks[0]}
		}, "", ""},
		"approved, and it is back": {func(_ *world, b *tree.Brief, e *fact.Event, _ *tree.Commit) {
			e.Approval.Compared.Checks["2"], b.Checks = "", []fact.Check{b.Checks[0], two}
		}, "", "author-added"},
		"approved, and another came": {func(_ *world, b *tree.Brief, e *fact.Event, _ *tree.Commit) {
			e.Approval.Compared.Checks["2"], b.Checks = "", []fact.Check{b.Checks[0], three}
		}, "", "changed-since"},
		"the owner did the work": {func(w *world, _ *tree.Brief, _ *fact.Event, _ *tree.Commit) {
			w.Git.Commits[len(w.Git.Commits)-2].Author = ada
		}, "author-added", "author-added"},
	} {
		w, b, merge := rewritten()
		b.Gate = "human"
		b.Checks = append(b.Checks, two)
		now := slices.Clone(b.Checks)
		w.AroundBy(func(_ *tree.Brief, c *tree.Commit) ([]fact.Check, []fact.Check, error) {
			if c == w.Git.Converted {
				return now, now, nil
			}
			return nil, now, nil // the delivery brought both
		})
		e := rewriting(b)
		*e = fact.Event{V: 1, Brief: b.ID, Kind: fact.KApproval, Basis: fact.Imported, At: e.At, Src: e.Src, Approval: &fact.Approval{Scope: scopeCheckChange, Verdict: fact.Pass,
			Compared: &fact.Compared{List: "read.json sha256:1", Checks: map[string]string{"1": now[0].Asked()}}}}
		c.do(w, b, e, merge)
		w.fold()
		for i, want := range []string{c.one, c.other} {
			if got := codes(New(w.Tree).subject(b).fitted(b.Checks[i], "")); got != want {
				t.Errorf("%s, check %s: %q, want %q", name, b.Checks[i].ID, got, want)
			}
		}
	}
}

// A check that the conversion drops is gone with the owner's merge, when the conversion says so.
func TestTheConversionMayDropACheck(t *testing.T) {
	two := testCheck("2")
	for name, c := range map[string]struct {
		drops *fact.CheckChange
		bot   bool
		code  string
	}{
		"on record":             {&fact.CheckChange{Check: "2", Old: two.Hash(), Why: "it proved nothing"}, false, ""},
		"and software merged":   {&fact.CheckChange{Check: "2", Old: two.Hash(), Why: "it proved nothing"}, true, "change-unproven"},
		"not on record":         {nil, false, "changed-since"},
		"another one":           {&fact.CheckChange{Check: "2", Old: testCheck("3").Hash(), Why: "it proved nothing"}, false, "changed-since"},
		"it says it was edited": {&fact.CheckChange{Check: "2", Old: two.Hash(), New: weak.Hash(), Why: "it proved nothing"}, false, "changed-since"},
	} {
		w, b, merge := rewritten()
		was, now := []fact.Check{testCheck("1"), two}, b.Checks
		w.AroundBy(func(_ *tree.Brief, c *tree.Commit) ([]fact.Check, []fact.Check, error) {
			if c == w.Git.Converted {
				return was, now, nil
			}
			return was, was, nil
		})
		if c.drops != nil {
			e := *rewriting(b)
			e.Change = c.drops
			b.Events = append(b.Events, e)
			w.fold()
		}
		if c.bot {
			merge.Author = writer
		}
		if v := Decide(w.Tree, b.ID, fact.Verified); (v.Result == fact.Pass) != (c.code == "") || c.code != "" && !has(v.Reasons, c.code) {
			t.Errorf("%s: %s %s", name, v.Result, codes(v.Reasons))
		}
	}
}

// Work that landed in another repository brings no check here, but one can be changed here after it.
func TestChecksChangedAfterWorkElsewhere(t *testing.T) {
	const far = "acme/other"
	for _, later := range []bool{false, true} {
		w := newWorld()
		w.Forge.Commits = nil
		b := w.brief("1", nil)
		was := b.Checks
		w.push(ada, "docs/a.md")
		w.There = []tree.Landing{{Cite: tree.Cite{Repo: far, PR: 9}, Hash: "f3", At: w.at(w.n), Authors: []fact.Actor{builder}, Briefs: []fact.ID{b.ID}, Work: true}}
		w.push(ada, b.Path)
		if later {
			b.Checks = []fact.Check{weak}
		}
		edit := w.Git.ByHash[w.Git.Head]
		w.AroundBy(func(_ *tree.Brief, c *tree.Commit) ([]fact.Check, []fact.Check, error) {
			if c == edit {
				return was, b.Checks, nil
			}
			return was, was, nil
		})
		w.add(b, fact.Event{Kind: fact.KDelivery, By: writer, Delivery: &fact.Delivery{Repo: far, PR: 9, Merge: "f3", Author: builder}}, writer)
		us, why := New(w.Tree).Unsettled(b)
		if why != nil || (len(us) == 1 && us[0].Since && !us[0].Brought) != later {
			t.Errorf("changed later %v: %+v %v", later, us, why)
		}
	}
}

// A landing that work elsewhere is dated at is judged like any other when it is not the first.
func TestALaterDeliveryElsewhereHidesNoChange(t *testing.T) {
	const far = "acme/other"
	for _, too := range []bool{false, true} {
		w := newWorld()
		w.Forge.Commits = nil
		b := w.brief("1", nil)
		was := b.Checks
		b.Checks = []fact.Check{weak}
		w.deliver(b, builder)
		swap := w.push(ada, b.Path)
		if too {
			w.There = []tree.Landing{{Cite: tree.Cite{Repo: far, PR: 9}, Hash: "f3", At: swap.At, Authors: []fact.Actor{builder}, Briefs: []fact.ID{b.ID}, Work: true}}
			w.add(b, fact.Event{Kind: fact.KDelivery, By: writer, Delivery: &fact.Delivery{Repo: far, PR: 9, Merge: "f3", Author: builder}}, writer)
		}
		w.AroundBy(func(_ *tree.Brief, c *tree.Commit) ([]fact.Check, []fact.Check, error) {
			if order := w.Git.ByHash[c.Hash]; order == swap {
				return was, b.Checks, nil
			} else if order.At.After(swap.At) {
				return b.Checks, b.Checks, nil
			}
			return was, was, nil
		})
		if us, why := New(w.Tree).Unsettled(b); why != nil || len(us) != 1 || !us[0].Since {
			t.Errorf("delivered elsewhere too %v: %+v %v", too, us, why)
		}
	}
}

// One comment may settle the checks of several briefs: a line for each, and a record that points there.
func TestOneCommentForSeveralBriefs(t *testing.T) {
	for name, c := range map[string]struct {
		more string
		by   fact.Actor
		rev  int
		code string
	}{
		"a line for each":         {by: ada},
		"and a remark":            {by: ada, more: "\nthe rest later", code: "comment-unclear"},
		"by software":             {by: reviewer, code: "not-human"},
		"of a brief that changed": {by: ada, rev: 2},
	} {
		w, b, _ := told(builder, nil, []fact.Check{testCheck("1")}, []fact.Check{testCheck("1")}, nil)
		b.Revision = c.rev
		other := w.brief("2", nil)
		w.Forge.PRs[90] = &tree.PR{Number: 90, State: "closed", Comments: tree.Read(tree.Comment{ID: 5000, Author: c.by, At: w.at(w.n),
			Body: checksRead(b) + "\n\napprove x/2 check-change " + ChecksDigest(other.Checks) + c.more})}
		w.add(b, fact.Event{Kind: fact.KApproval, By: writer, Approval: &fact.Approval{Repo: repo, Issue: 90, Comment: 5000, Scope: scopeCheckChange, Verdict: fact.Pass}}, writer)
		if v := Decide(w.Tree, b.ID, fact.Verified); (v.Result == fact.Pass) != (c.code == "") {
			t.Errorf("%s: %s %s, want %q", name, v.Result, codes(v.Reasons), c.code)
		}
	}
}

// The conversion may say so itself only where no person is asked for.
func TestWhereTheConversionMaySettle(t *testing.T) {
	for name, c := range map[string]struct {
		brief func(b *tree.Brief)
		note  func(b *tree.Brief) string
		later bool
		code  string
	}{
		"nobody is asked for": {nil, func(b *tree.Brief) string { return ChecksDigest(b.Checks) }, false, ""},
		"a person is":         {guardedBrief, func(b *tree.Brief) string { return ChecksDigest(b.Checks) }, false, "basis-not-on-base"},
		"about other checks":  {nil, func(*tree.Brief) string { return ChecksDigest(nil) }, false, "basis-not-on-base"},
		"after conversion":    {nil, func(b *tree.Brief) string { return ChecksDigest(b.Checks) }, true, "basis-not-on-base"},
	} {
		w := newWorld()
		w.brief("1", c.brief)
		w.Streams[0].Native = c.later
		w = w.branch()
		w.Streams[0].Native = true
		b := w.ByID["x/1"]
		b.Events = append(b.Events, fact.Event{V: 1, Brief: b.ID, Kind: fact.KApproval, Basis: fact.Imported, Note: c.note(b), Src: "docs/streams/x/records/1/import.jsonl",
			Approval: &fact.Approval{Scope: scopeCheckChange, Verdict: fact.Pass}})
		w.fold()
		if c.code == "" {
			onlyConversion(t, w)
		} else {
			t.Run(name, func(t *testing.T) { stopped(t, w, c.code) })
		}
	}
}

// Single checks that were compared may stand in any brief, but the event has to name them as they are.
func TestTheConversionNamesComparedChecks(t *testing.T) {
	for name, c := range map[string]struct {
		do   func(b *tree.Brief, e *fact.Event)
		code string
	}{
		"as it reads":                  {func(*tree.Brief, *fact.Event) {}, ""},
		"another text":                 {func(b *tree.Brief, _ *fact.Event) { b.Checks[0].Run = "true" }, "basis-not-on-base"},
		"a check that is not there":    {func(_ *tree.Brief, e *fact.Event) { e.Approval.Compared.Checks["9"] = "x" }, "basis-not-on-base"},
		"and one that is gone":         {func(_ *tree.Brief, e *fact.Event) { e.Approval.Compared.Checks["9"] = "" }, ""},
		"as if this one was gone":      {func(b *tree.Brief, e *fact.Event) { e.Approval.Compared.Checks[b.Checks[0].ID] = "" }, "basis-not-on-base"},
		"no check":                     {func(_ *tree.Brief, e *fact.Event) { e.Approval.Compared.Checks = nil }, "basis-not-on-base"},
		"nothing says who compared it": {func(_ *tree.Brief, e *fact.Event) { e.Approval.Compared.List = "" }, "basis-not-on-base"},
		"as if a person had said it":   {func(_ *tree.Brief, e *fact.Event) { e.Approval.Comment = 5 }, "basis-not-on-base"},
		"for the whole brief":          {func(b *tree.Brief, e *fact.Event) { e.Note = ChecksDigest(b.Checks) }, "basis-not-on-base"},
		"about the delivery":           {func(_ *tree.Brief, e *fact.Event) { e.Approval.Scope = scopeDelivery }, "basis-not-on-base"},
		"of another brief":             {func(_ *tree.Brief, e *fact.Event) { e.Brief = "x/2" }, "basis-not-on-base"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			w.brief("1", guardedBrief)
			w.Streams[0].Native = false
			w = w.branch()
			w.Streams[0].Native = true
			b := w.ByID["x/1"]
			e := fact.Event{V: 1, Brief: b.ID, Kind: fact.KApproval, Basis: fact.Imported, Src: "docs/streams/x/records/1/import.jsonl",
				Approval: &fact.Approval{Scope: scopeCheckChange, Verdict: fact.Pass, Compared: &fact.Compared{List: "a.json", Checks: map[string]string{b.Checks[0].ID: b.Checks[0].Asked()}}}}
			c.do(b, &e)
			b.Events = append(b.Events, e)
			w.fold()
			if c.code == "" {
				onlyConversion(t, w)
			} else {
				stopped(t, w, c.code)
			}
		})
	}
}

func TestFound(t *testing.T) {
	w, b, _ := told(builder, []fact.Check{weak}, []fact.Check{testCheck("1")}, []fact.Check{testCheck("1")}, nil)
	if found, err := New(w.Tree).Found(b); err != nil || len(found) != 1 || found["1"] != weak.Asked() {
		t.Errorf("%v %v", found, err)
	}
	if _, err := New(w.Tree).Found(w.brief("2", nil)); err == nil {
		t.Error("no delivery is on record")
	}
}

// Where the owner did the work, their merge approves what another reader compared, and only when a
// reviewer who had no part in it approved the conversion before.
func TestTheOwnersOwnWorkNeedsAReaderAndAReviewer(t *testing.T) {
	type doing = func(w *world, e *fact.Event, pr *tree.PR)
	by := func(change func(r *tree.Review)) doing {
		return func(_ *world, _ *fact.Event, pr *tree.PR) {
			rs, _ := pr.Reviews.All()
			change(&rs[0])
			pr.Reviews = tree.Read(rs[0])
		}
	}
	by60 := func(w *world, c *tree.Commit, who fact.Actor) { // it came with the conversion's pull request
		c.Author = who
		w.Forge.Commits[c.Hash] = signedBy(who)
		w.Forge.Commits[c.Hash].SHA = c.Hash
		w.Forge.Commits[c.Hash].Changes.Add(tree.Change{Number: 60, Opener: writer})
	}
	edits := func(who fact.Actor) doing { // between the delivery and the conversion
		return func(w *world, _ *fact.Event, _ *tree.PR) {
			now, merge := w.ByID["x/1"].Checks, w.Git.Converted
			c := &tree.Commit{Hash: hash(900), At: merge.At, Files: []string{"docs/streams/x/brief-1.md"}, Parents: []string{merge.Parents[0]}}
			w.Git.ByHash[c.Hash], w.Git.Commits = c, slices.Insert(w.Git.Commits, 2, c)
			w.Git.ByHash[merge.Parents[1]].Parents[0], merge.Parents[0] = c.Hash, c.Hash
			by60(w, c, who)
			w.AroundBy(func(_ *tree.Brief, at *tree.Commit) ([]fact.Check, []fact.Check, error) {
				switch {
				case at.Code:
					return nil, []fact.Check{weak}, nil
				case at == c:
					return []fact.Check{weak}, now, nil
				}
				return now, now, nil
			})
		}
	}
	for name, c := range map[string]struct {
		do   doing
		want string
	}{
		"both":      {nil, ""},
		"no reader": {func(_ *world, e *fact.Event, _ *tree.PR) { e.Approval.Compared.Reader = " " }, "author-added"},
		"he is the reader by his name": {func(w *world, e *fact.Event, _ *tree.PR) {
			w.Config.Humans["Ada L"], e.Approval.Compared.Reader = ada, "Ada L"
		}, "author-added"},
		"he is the reader":                 {func(_ *world, e *fact.Event, _ *tree.PR) { e.Approval.Compared.Reader = "ADA" }, "author-added"},
		"the reviewer wrote the marks":     {func(w *world, _ *fact.Event, _ *tree.PR) { by60(w, w.Git.ByHash[w.Git.Converted.Parents[1]], reviewer) }, "author-added"},
		"the reviewer opened it":           {func(_ *world, _ *fact.Event, pr *tree.PR) { pr.Author = reviewer }, "author-added"},
		"nobody knows who wrote the marks": {func(w *world, _ *fact.Event, _ *tree.PR) { delete(w.Forge.Commits, w.Git.Converted.Parents[1]) }, "author-added"},
		"no reviewer":                      {func(_ *world, _ *fact.Event, pr *tree.PR) { pr.Reviews = tree.Read[tree.Review]() }, "author-added"},
		"he reviewed it":                   {by(func(r *tree.Review) { r.Author = ada }), "author-added"},
		"a stranger did":                   {by(func(r *tree.Review) { r.Author = mallory }), "author-added"},
		"after the merge":                  {by(func(r *tree.Review) { r.At = r.At.Add(time.Minute) }), "author-added"},
		"of an earlier head":               {func(_ *world, _ *fact.Event, pr *tree.PR) { pr.HeadSHA = "pushed-later" }, "author-added"},
		"another changed a check later":    {edits(builder), ""},
		"the reviewer changed the checks":  {edits(reviewer), "changed-since"},
		"who changed a check is not known": {func(w *world, e *fact.Event, pr *tree.PR) {
			edits(builder)(w, e, pr)
			delete(w.Forge.Commits, hash(900))
		}, "changed-since"},
		"somebody without an account did": {edits(fact.Actor{Login: "me@laptop"}), "changed-since"},
		"in a file of its own": {func(w *world, e *fact.Event, _ *tree.PR) {
			e.Src = "docs/streams/x/records/1/20260101T000000Z-approval.json"
			w.Git.Touched[e.Src] = w.Git.Touched["docs/streams/x/records/1/import.jsonl"]
		}, "author-added"},
		"it came later": {func(w *world, _ *fact.Event, _ *tree.PR) {
			l := w.push(builder, "docs/streams/x/records/1/import.jsonl")
			w.Git.Landing[l] = l
		}, "author-added"},
		"who did the work is not known": {func(w *world, _ *fact.Event, _ *tree.PR) {
			w.Git.Delivered["x/1"][0].Author = fact.Actor{Login: "me@laptop"}
		}, "author-added"},
	} {
		w := newWorld()
		b := w.brief("1", nil)
		b.Path = "docs/streams/x/brief-1.md"
		w.deliver(b, ada)
		wrote, merge := w.push(writer, "docs/streams/x/records/1/import.jsonl"), w.push(ada)
		merge.Parents, merge.PR = []string{wrote.Parents[0], wrote.Hash}, 60
		w.Git.Converted, w.Git.Landing = merge, map[*tree.Commit]*tree.Commit{wrote: merge}
		by60(w, wrote, writer)
		pr := &tree.PR{Number: 60, Comments: tree.Read[tree.Comment](), State: "closed", Merge: merge.Hash, HeadSHA: wrote.Hash, Author: writer, MergedAt: merge.At, BodyRead: true,
			Reviews: tree.Read(tree.Review{Author: reviewer, State: "APPROVED", Commit: wrote.Hash, At: merge.At.Add(-time.Second)})}
		w.Forge.PRs[60] = pr
		b.Events = append(b.Events, fact.Event{V: 1, Brief: b.ID, Kind: fact.KApproval, Basis: fact.Imported, At: w.at(w.n), Src: "docs/streams/x/records/1/import.jsonl:2",
			Approval: &fact.Approval{Scope: scopeCheckChange, Verdict: fact.Pass, Compared: &fact.Compared{List: "read.json sha256:1", Reader: "agent two", Checks: map[string]string{"1": b.Checks[0].Asked()}}}})
		now := slices.Clone(b.Checks)
		w.AroundBy(func(_ *tree.Brief, c *tree.Commit) ([]fact.Check, []fact.Check, error) {
			if c.Code {
				return []fact.Check{weak}, now, nil
			}
			return now, now, nil
		})
		if c.do != nil {
			c.do(w, &b.Events[len(b.Events)-1], pr)
		}
		w.fold()
		if got := codes(New(w.Tree).subject(b).fitted(b.Checks[0], "")); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// Who pushed a commit that names no account counts from the conversion that the owner merged, and
// only for the commits that it names.
func TestWhoPushedACommitThatNamesNobody(t *testing.T) {
	said := func(by fact.Actor) fact.Pushed { return fact.Pushed{By: by, Seen: "it is the work of the builder"} }
	type doing = func(w *world, e *fact.Event, work, merge *tree.Commit)
	for name, c := range map[string]struct {
		list []fact.Pushed
		do   doing
		want map[string]fact.Result // did they write it
	}{
		"as it is":                {[]fact.Pushed{said(builder)}, nil, map[string]fact.Result{"builder": fact.Pass, "verifier": fact.Fail}},
		"the verifier did":        {[]fact.Pushed{said(verifier)}, nil, map[string]fact.Result{"verifier": fact.Pass}},
		"nobody says":             {nil, nil, map[string]fact.Result{"verifier": fact.Unknown}},
		"nobody looked":           {[]fact.Pushed{{By: builder}}, nil, map[string]fact.Result{"verifier": fact.Unknown}},
		"it names a wrong number": {[]fact.Pushed{said(fact.Actor{Login: "builder[bot]", UID: -1})}, nil, map[string]fact.Result{"verifier": fact.Unknown}},
		"it names no number":      {[]fact.Pushed{said(fact.Actor{Login: "builder[bot]"})}, nil, map[string]fact.Result{"verifier": fact.Unknown}},
		"two are said":            {[]fact.Pushed{said(builder), said(mallory)}, nil, map[string]fact.Result{"verifier": fact.Unknown}},
		"another commit": {[]fact.Pushed{said(builder)}, func(_ *world, e *fact.Event, _, _ *tree.Commit) { e.Delivery.Pushed[0].Commit = hash(999) },
			map[string]fact.Result{"verifier": fact.Unknown}},
		"the commit names somebody": {[]fact.Pushed{said(builder)}, func(_ *world, _ *fact.Event, work, _ *tree.Commit) { work.Author = verifier },
			map[string]fact.Result{"verifier": fact.Pass}},
		"it is recorded": {[]fact.Pushed{said(builder)}, func(_ *world, e *fact.Event, _, _ *tree.Commit) { e.Basis = fact.Recorded },
			map[string]fact.Result{"verifier": fact.Unknown}},
		"software merged it": {[]fact.Pushed{said(builder)}, func(_ *world, _ *fact.Event, _, m *tree.Commit) { m.Author = writer },
			map[string]fact.Result{"verifier": fact.Unknown}},
		"in a file of its own": {[]fact.Pushed{said(builder)}, func(w *world, e *fact.Event, _, _ *tree.Commit) {
			e.Src = "docs/streams/x/records/1/20260101T000000Z-delivery.json"
			w.Git.Touched[e.Src] = w.Git.Touched["docs/streams/x/records/1/import.jsonl"]
		}, map[string]fact.Result{"verifier": fact.Unknown}},
		"one without a number": {[]fact.Pushed{said(builder), said(fact.Actor{Login: "x"})}, nil, map[string]fact.Result{"verifier": fact.Unknown}},
		"it came later": {[]fact.Pushed{said(builder)}, func(w *world, _ *fact.Event, _, _ *tree.Commit) {
			c := w.push(builder, "docs/streams/x/records/1/import.jsonl")
			w.Git.Landing[c] = c
		}, map[string]fact.Result{"verifier": fact.Unknown}},
	} {
		w, b, merge := rewritten()
		e := &b.Events[slices.IndexFunc(b.Events, func(e fact.Event) bool { return e.Kind == fact.KDelivery })]
		work := w.commitOf(e.Delivery.Merge)
		work.Author, e.Basis, e.Src = fact.Actor{Login: "me@laptop"}, fact.Imported, rewriting(b).Src
		d := *e.Delivery
		d.Author, d.Pushed = fact.Actor{}, slices.Clone(c.list)
		for i := range d.Pushed {
			d.Pushed[i].Commit = work.Hash
		}
		e.Delivery = &d
		if c.do != nil {
			c.do(w, e, work, merge)
		}
		w.fold()
		for who, want := range c.want {
			a := map[string]fact.Actor{"builder": builder, "verifier": verifier}[who]
			if got := New(w.Tree).subject(b).wrote(a, false); got != want {
				t.Errorf("%s: did %s write it: %v, want %v", name, who, got, want)
			}
		}
	}
}

// Of a squash the history has only one commit; the forge knows the parts.
func TestWhoPushedAPartOfASquash(t *testing.T) {
	for name, c := range map[string]struct {
		by   []fact.Actor
		part int
		want fact.Result // did the verifier write it
	}{
		"nobody says":           {nil, 1, fact.Unknown},
		"the builder did":       {[]fact.Actor{builder}, 1, fact.Fail},
		"the verifier did":      {[]fact.Actor{verifier}, 1, fact.Pass},
		"two are said":          {[]fact.Actor{builder, mallory}, 1, fact.Unknown},
		"another part":          {[]fact.Actor{builder}, 7, fact.Unknown},
		"the part has somebody": {[]fact.Actor{verifier}, 0, fact.Unknown},
	} {
		w, b, _ := rewritten()
		e := &b.Events[slices.IndexFunc(b.Events, func(e fact.Event) bool { return e.Kind == fact.KDelivery })]
		d := *e.Delivery
		w.squashed(w.commitOf(d.Merge), builder, builder, fact.Actor{Login: "me@laptop"})
		w.Forge.Commits[d.Merge+" part 1"].Author = fact.Actor{Login: "me@laptop"}
		for _, by := range c.by {
			d.Pushed = append(d.Pushed, fact.Pushed{Commit: d.Merge + " part " + fmt.Sprint(c.part), By: by, Seen: "it is the work of the builder"})
		}
		e.Basis, e.Src, e.Delivery = fact.Imported, rewriting(b).Src, &d
		w.fold()
		if got := New(w.Tree).subject(b).wrote(verifier, false); got != c.want {
			t.Errorf("%s: did the verifier write it: %v, want %v", name, got, c.want)
		}
	}
}

func (w *world) commitOf(hash string) *tree.Commit { return w.Git.ByHash[hash] }
