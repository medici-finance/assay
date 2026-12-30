package gate

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// pageAway is a brief whose work landed before its page did, with a conversion that says what its checks were.
func pageAway(by fact.Actor, now ...fact.Check) (*world, *tree.Brief, *fact.Event, *tree.PR) {
	w := newWorld()
	b := w.brief("1", nil)
	b.Gate, b.Path, b.Checks = "human", "docs/streams/x/brief-1.md", now
	work := w.deliver(b, by)
	page := w.push(builder, b.Path)
	wrote, merge := w.push(writer, "docs/streams/x/records/1/import.jsonl"), w.push(ada)
	merge.Parents, merge.PR = []string{wrote.Parents[0], wrote.Hash}, 60
	w.Git.Converted, w.Git.Landing = merge, map[*tree.Commit]*tree.Commit{wrote: merge}
	for c, who := range map[*tree.Commit]fact.Actor{page: builder, wrote: writer} {
		w.Forge.Commits[c.Hash] = signedBy(who)
		w.Forge.Commits[c.Hash].SHA = c.Hash
		w.Forge.Commits[c.Hash].Changes.Add(tree.Change{Number: 60, Opener: who})
	}
	pr := &tree.PR{Number: 60, Comments: tree.Read[tree.Comment](), State: "closed", Merge: merge.Hash, HeadSHA: wrote.Hash, Author: writer, MergedAt: merge.At, BodyRead: true,
		Reviews: tree.Read(tree.Review{Author: reviewer, State: "APPROVED", Commit: wrote.Hash, At: merge.At.Add(-time.Second)})}
	w.Forge.PRs[60] = pr
	b.Events = append(b.Events, fact.Event{V: 1, Brief: b.ID, Kind: fact.KApproval, Basis: fact.Imported, At: w.at(w.n), Src: "docs/streams/x/records/1/import.jsonl:2",
		Approval: &fact.Approval{Scope: scopeCheckChange, Verdict: fact.Pass, Earlier: &fact.Earlier{List: "pages.json sha256:1", Reader: "agent two", Before: true, Checks: Asked(now)}}})
	w.AroundBy(func(_ *tree.Brief, c *tree.Commit) ([]fact.Check, []fact.Check, error) {
		switch c {
		case work:
			return nil, nil, nil
		case page:
			return nil, now, nil
		}
		return now, now, nil
	})
	w.WasHereBy(func(*tree.Brief, string) (string, error) { return "", nil })
	return w, b, &b.Events[len(b.Events)-1], pr
}

const branched = "00000000000000000000000000000000000000ab"

func TestAPageThatWasSomewhereElse(t *testing.T) {
	one, two, other := testCheck("1"), testCheck("2"), weak
	type doing = func(w *world, b *tree.Brief, e *fact.Event, pr *tree.PR)
	on := func(read []fact.Check, at time.Duration, err error) doing { // on a branch here
		return func(w *world, _ *tree.Brief, e *fact.Event, _ *tree.PR) {
			e.Approval.Earlier.Commit, e.Approval.Earlier.Page = branched, "docs/streams/x/brief-1.md"
			w.EarlierBy(func(_ *tree.Brief, clone, commit, page string) ([]fact.Check, time.Time, error) {
				if clone != "" || commit != branched || page != "docs/streams/x/brief-1.md" {
					t.Errorf("asked for %q %q %q", clone, commit, page)
				}
				return read, w.Git.Delivered["x/1"][0].At.Add(at), err
			})
		}
	}
	both := []fact.Check{one, two}
	for name, c := range map[string]struct {
		by       fact.Actor
		do       doing
		one, two string // what holds each check
	}{
		"nothing changed":   {by: builder},
		"nobody says where": {builder, func(_ *world, b *tree.Brief, _ *fact.Event, _ *tree.PR) { b.Events = b.Events[:len(b.Events)-1] }, "history-unread", "history-unread"},
		"one changed": {builder, func(_ *world, _ *tree.Brief, e *fact.Event, _ *tree.PR) {
			e.Approval.Earlier.Checks["1"] = other.Asked()
		}, "changed-since", ""},
		"one was not there":   {builder, func(_ *world, _ *tree.Brief, e *fact.Event, _ *tree.PR) { delete(e.Approval.Earlier.Checks, "2") }, "", "changed-since"},
		"one is gone":         {builder, func(_ *world, _ *tree.Brief, e *fact.Event, _ *tree.PR) { e.Approval.Earlier.Checks["3"] = "x" }, "changed-since", "changed-since"},
		"told twice":          {builder, func(_ *world, b *tree.Brief, e *fact.Event, _ *tree.PR) { b.Events = append(b.Events, *e) }, "history-unread", "history-unread"},
		"by nobody":           {builder, func(_ *world, _ *tree.Brief, e *fact.Event, _ *tree.PR) { e.Approval.Earlier.Reader = " " }, "history-unread", "history-unread"},
		"by the owner":        {builder, func(_ *world, _ *tree.Brief, e *fact.Event, _ *tree.PR) { e.Approval.Earlier.Reader = "ADA" }, "history-unread", "history-unread"},
		"by who did the work": {builder, func(_ *world, _ *tree.Brief, e *fact.Event, _ *tree.PR) { e.Approval.Earlier.Reader = "agent builder" }, "history-unread", "history-unread"},
		"and says so": {builder, func(_ *world, _ *tree.Brief, e *fact.Event, _ *tree.PR) {
			e.Approval.Earlier.Reader = "@builder (agent)"
		}, "history-unread", "history-unread"},
		"by the owner, at that":  {builder, func(_ *world, _ *tree.Brief, e *fact.Event, _ *tree.PR) { e.Approval.Earlier.Reader = "ada (owner)" }, "history-unread", "history-unread"},
		"as if a person said it": {builder, func(_ *world, _ *tree.Brief, e *fact.Event, _ *tree.PR) { e.Approval.Comment = 5 }, "history-unread", "history-unread"},
		"a file of it was here": {builder, func(w *world, _ *tree.Brief, _ *fact.Event, _ *tree.PR) {
			w.WasHereBy(func(*tree.Brief, string) (string, error) { return "docs/streams/x/brief-1.md", nil })
		}, "history-unread", "history-unread"},
		"nobody can tell whether it was here": {builder, func(w *world, _ *tree.Brief, _ *fact.Event, _ *tree.PR) {
			w.WasHereBy(func(*tree.Brief, string) (string, error) { return "", errors.New("gone") })
		}, "history-unread", "history-unread"},
		"in the work itself": {builder, func(w *world, b *tree.Brief, e *fact.Event, pr *tree.PR) {
			on(both, 0, nil)(w, b, e, pr)
			part := &tree.Commit{Hash: branched}
			w.Git.ByHash[branched], w.Git.Landing[part] = part, w.Git.Delivered[b.ID][0]
		}, "history-unread", "history-unread"},
		"in a later change": {builder, func(w *world, _ *tree.Brief, _ *fact.Event, _ *tree.PR) {
			l := w.push(builder, "docs/streams/x/records/1/import.jsonl")
			w.Git.Landing[l] = l
		}, "history-unread", "history-unread"},
		"in a file of its own": {builder, func(w *world, _ *tree.Brief, e *fact.Event, _ *tree.PR) {
			e.Src = "docs/streams/x/records/1/20260101T000000Z-approval.json"
			w.Git.Touched[e.Src] = w.Git.Touched["docs/streams/x/records/1/import.jsonl"]
		}, "history-unread", "history-unread"},
		"software merged it": {builder, func(w *world, _ *tree.Brief, _ *fact.Event, _ *tree.PR) { w.Git.Converted.Author = writer }, "history-unread", "history-unread"},
		"a page was here after all": {builder, func(w *world, _ *tree.Brief, _ *fact.Event, _ *tree.PR) {
			w.AroundBy(func(_ *tree.Brief, c *tree.Commit) ([]fact.Check, []fact.Check, error) {
				if c.Code {
					return []fact.Check{other, two}, both, nil
				}
				return both, both, nil
			})
		}, "author-added", ""},
		"on a branch":                 {builder, on(both, -time.Minute, nil), "", ""},
		"of a later commit":           {builder, on(both, time.Second, nil), "history-unread", "history-unread"},
		"that nobody can read":        {builder, on(nil, 0, errors.New("no such object")), "history-unread", "history-unread"},
		"with other checks":           {builder, on([]fact.Check{other, two}, 0, nil), "history-unread", "history-unread"},
		"the owner's work":            {by: ada},
		"the owner's, and unreviewed": {ada, func(_ *world, _ *tree.Brief, _ *fact.Event, pr *tree.PR) { pr.Reviews = tree.Read[tree.Review]() }, "history-unread", "history-unread"},
		"the owner's, and changed": {ada, func(_ *world, _ *tree.Brief, e *fact.Event, _ *tree.PR) {
			e.Approval.Earlier.Checks["1"] = other.Asked()
		},
			"history-unread", "history-unread"},
	} {
		w, b, e, pr := pageAway(c.by, slices.Clone(both)...)
		if c.do != nil {
			c.do(w, b, e, pr)
		}
		w.fold()
		for i, want := range []string{c.one, c.two} {
			if got := codes(New(w.Tree).subject(b).fitted(b.Checks[i], "")); got != want {
				t.Errorf("%s, check %d: %q, want %q", name, i+1, got, want)
			}
		}
	}
}

// A check that changed since then is one like any other: the comparison settles it.
func TestAChangeAfterAnEarlierPage(t *testing.T) {
	w, b, e, _ := pageAway(builder, testCheck("1"), testCheck("2"))
	e.Approval.Earlier.Checks["1"] = weak.Asked()
	x := *e
	x.Approval = &fact.Approval{Scope: scopeCheckChange, Verdict: fact.Pass, Compared: &fact.Compared{List: "a.json", Checks: map[string]string{"1": b.Checks[0].Asked()}}}
	b.Events = append(b.Events, x)
	w.fold()
	for _, c := range b.Checks {
		if got := New(w.Tree).subject(b).fitted(c, ""); got != nil {
			t.Errorf("check %s: %s", c.ID, codes(got))
		}
	}
	if found, err := New(w.Tree).Found(b); err != nil || found["1"] != weak.Asked() || len(found) != 2 {
		t.Errorf("%v %v", found, err)
	}
}

// Work elsewhere, dated when the page came, does not hide what the page came with.
func TestAPageThatCameWithAnotherCheck(t *testing.T) {
	const far = "acme/other"
	for _, too := range []bool{false, true} {
		w, b, e, _ := pageAway(builder, testCheck("1"))
		e.Approval.Earlier.Checks["1"] = weak.Asked()
		if too {
			page := w.Git.ByHash[w.Git.Converted.Parents[0]]
			w.There = []tree.Landing{{Cite: tree.Cite{Repo: far, PR: 9}, Hash: "f3", At: page.At, Authors: []fact.Actor{builder}, Briefs: []fact.ID{b.ID}, Work: true}}
			b.Events = append(b.Events, fact.Event{V: 1, Brief: b.ID, Kind: fact.KDelivery, Basis: fact.Imported, At: page.At, Src: e.Src, Delivery: &fact.Delivery{Repo: far, PR: 9, Merge: "f3", Author: builder}})
		}
		w.fold()
		if us, why := New(w.Tree).Unsettled(b); why != nil || len(us) != 1 || !us[0].Since {
			t.Errorf("delivered elsewhere too %v: %+v %v", too, us, why)
		}
	}
}

// Only the conversion may say it.
func TestWhoSaysWhereAPageWas(t *testing.T) {
	for name, c := range map[string]struct {
		later bool
		do    func(x *fact.Earlier)
		code  string
	}{
		"the conversion":           {false, func(*fact.Earlier) {}, ""},
		"a later change":           {true, func(*fact.Earlier) {}, "basis-not-on-base"},
		"on a branch":              {false, func(x *fact.Earlier) { x.Commit, x.Page = branched, "docs/streams/x/brief-1.md" }, ""},
		"a short hash":             {false, func(x *fact.Earlier) { x.Commit, x.Page = "abc1234", "docs/streams/x/brief-1.md" }, "basis-not-on-base"},
		"a commit without a page":  {false, func(x *fact.Earlier) { x.Commit = branched }, "basis-not-on-base"},
		"a page without a commit":  {false, func(x *fact.Earlier) { x.Page = "p" }, "basis-not-on-base"},
		"two lines of a page":      {false, func(x *fact.Earlier) { x.Commit, x.Page = branched, "docs/streams/x/brief-1.md\nHEAD:x" }, "basis-not-on-base"},
		"no reader":                {false, func(x *fact.Earlier) { x.Reader = "" }, "basis-not-on-base"},
		"not looked at the forge":  {false, func(x *fact.Earlier) { x.Before = false }, "basis-not-on-base"},
		"a reader and more":        {false, func(x *fact.Earlier) { x.Reader = "agent two, in o/far" }, "basis-not-on-base"},
		"a list and more":          {false, func(x *fact.Earlier) { x.List = "o/far/a.json" }, "basis-not-on-base"},
		"no list":                  {false, func(x *fact.Earlier) { x.List = "" }, "basis-not-on-base"},
		"no checks":                {false, func(x *fact.Earlier) { x.Checks = nil }, "basis-not-on-base"},
		"a check without its text": {false, func(x *fact.Earlier) { x.Checks["1"] = "" }, "basis-not-on-base"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			w.brief("1", guardedBrief)
			w.Streams[0].Native = c.later
			w = w.branch()
			w.Streams[0].Native = true
			b := w.ByID["x/1"]
			x := &fact.Earlier{List: "a.json", Reader: "agent two", Before: true, Checks: Asked(b.Checks)}
			c.do(x)
			b.Events = append(b.Events, fact.Event{V: 1, Brief: b.ID, Kind: fact.KApproval, Basis: fact.Imported, Src: "docs/streams/x/records/1/import.jsonl",
				Approval: &fact.Approval{Scope: scopeCheckChange, Verdict: fact.Pass, Earlier: x}})
			w.fold()
			if c.code == "" {
				onlyConversion(t, w)
			} else {
				stopped(t, w, c.code)
			}
		})
	}
}
