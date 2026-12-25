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
