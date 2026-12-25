package gate

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

var (
	weak = fact.Check{ID: "1", Class: "ci", Run: "true"}
	desk = fact.Actor{Login: "desk[bot]", UID: 14, Kind: "app"}
)

// told is a delivered brief whose checks were these: before the delivery, after it, and now.
func told(by fact.Actor, before, after, now []fact.Check, f func(*tree.Brief)) (*world, *tree.Brief, *tree.Commit) {
	w := newWorld()
	w.Config.Bots["desk"] = desk
	b := w.brief("1", f)
	b.DecisionIssue, b.Checks = 7, now
	w.say(b, ada, "approve x/1 design")
	c := w.deliver(b, by)
	w.AroundBy(func(_ *tree.Brief, at *tree.Commit) ([]fact.Check, []fact.Check, error) {
		if at == c {
			return before, after, nil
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
		mend               bool
	}{
		"as it was":                         {by: builder, before: is(one), after: is(one), now: is(one)},
		"added with the work":               {by: builder, before: nil, after: is(one), now: is(one), code: "author-added", agent: "author-added"},
		"changed with the work":             {by: builder, before: is(weak), after: is(one), now: is(one), code: "author-added", agent: "author-added"},
		"one of two added with it":          {by: builder, before: is(one), after: is(one, two), now: is(one, two), code: "author-added", agent: "author-added"},
		"added by the desk":                 {by: desk, before: nil, after: is(one), now: is(one), code: "author-added"},
		"changed after it":                  {by: builder, before: is(one), after: is(weak), now: is(one), code: "changed-since", agent: "changed-since"},
		"the desk's, and changed after it":  {by: desk, before: nil, after: is(weak), now: is(one), code: "changed-since", agent: "changed-since"},
		"added after it":                    {by: desk, before: is(one), after: is(one), now: is(one, two), code: "changed-since", agent: "changed-since"},
		"changed after it, and agents may":  {by: builder, before: is(one), after: is(weak), now: is(one), code: "changed-since", mend: true},
		"added with the work, and they may": {by: builder, before: nil, after: is(one), now: is(one), code: "author-added", mend: true},
		"one less than was delivered":       {by: builder, before: is(one, two), after: is(one, two), now: is(one)},
	} {
		for says, by := range map[string]fact.Actor{"": {}, "agent": reviewer, "human": ada, "the author": c.by} {
			w, b, _ := told(c.by, c.before, c.after, c.now, nil)
			want := map[string]string{"": c.code, "agent": c.agent, "human": c.human, "the author": c.code}[says]
			if says != "" {
				w.say(b, by, checksRead(b))
			}
			g := New(w.Tree)
			g.agentsMend = c.mend
			v := g.Decide(b.ID, fact.Verified)
			own := says == "the author" && want != "" && has(v.Reasons, "own-approval")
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
