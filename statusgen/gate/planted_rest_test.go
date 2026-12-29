package gate

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// As in planted_test.go, for all that has no file of its own.

func TestTextThatReadsAsItWasTyped(t *testing.T) {
	for body, want := range map[string]bool{
		"approve x/1": true, "a\n\n   b": true, "- a\n1. b\n2) c": true, "`a` and ~~b~~": true, "    \nyes": true, "yes\n\t\n": true, "1.5 > 1": true, "a) b": true,
		"    a": false, "\ta": false, "> a": false, "- > a": false, "+ > a": false, "* > a": false, "12. > a": false, "3) - > a": false, "->a": true,
		"```": false, "a ``` b ``` c": false, "~~~ a ~~~": false, "an `open mark": false, "an ~~open mark": false, "a <details>": false,
	} {
		if plainly(body) != want {
			t.Errorf("%q: not %v", body, want)
		}
	}
	w := newWorld()
	w.brief("1", nil)
	for body, want := range map[string]bool{
		"approve x/1": true, "approve x/1\n\napprove x/1 design": true, "approve x/1\nRuling-Subject: x/1@1 card=none": true,
		"    approve x/1": false, "approve x/1 delivery if it holds": false, "approve x/1\nthank you": false,
	} {
		if New(w.Tree).alone(&tree.Comment{Body: body}, nil) != want {
			t.Errorf("%q alone: not %v", body, want)
		}
	}
}

func TestWordsThatRefuse(t *testing.T) {
	for line, want := range map[string]bool{
		"no": true, "No, see 3": true, "x/1: no": true, "x/1 is no to me": true, "good, no worries": false, "x/1 has no fault": false,
		"we take it": false, "we take it back": true, "send x/1 back": true, "I sent it": false, "fine, but do not": true, "it can't be": true,
	} {
		if _, got := refusal(line, true, true, nil); got != want {
			t.Errorf("%q: not %v", line, want)
		}
	}
}

// The latest word of a person counts, and only if it is plain.
func TestTheLastWord(t *testing.T) {
	yes, no := "approve x/1 delivery", "reject x/1 delivery"
	for name, c := range map[string]struct {
		says []string
		do   func(w *world, last *tree.Comment)
		code string
	}{
		"a yes":                     {says: []string{yes}},
		"a no, then a yes":          {says: []string{no, yes}},
		"a yes, then a no":          {says: []string{yes, no}, code: "approval-refused"},
		"the yes was edited":        {says: []string{no, yes}, do: func(_ *world, c *tree.Comment) { c.Edited = true }, code: "approval-refused"},
		"only members can read it":  {says: []string{no, yes}, do: func(_ *world, c *tree.Comment) { c.Internal = true }, code: "approval-refused"},
		"the yes is quoted":         {says: []string{no, "> " + yes}, code: "approval-refused"},
		"a yes to something else":   {says: []string{no, "approve x/1 design"}, code: "approval-refused"},
		"a no to all, then a yes":   {says: []string{"reject x/1", "approve x/1 design"}},
		"a stranger's yes":          {says: []string{no, yes}, do: func(_ *world, c *tree.Comment) { c.Author = mallory }, code: "approval-refused"},
		"the cards were not read":   {says: []string{yes}, do: func(w *world, _ *tree.Comment) { w.Forge.Missing["cards"] = "refused" }, code: "card-unread"},
		"they were, and more is no": {says: []string{no, yes, no}, code: "approval-refused"},
	} {
		w := newWorld()
		b := w.brief("1", nil)
		w.deliver(b, builder)
		var last *tree.Comment
		for _, s := range c.says {
			last = w.say(b, ada, s)
		}
		if c.do != nil {
			c.do(w, last)
		}
		if got := codes(New(w.Tree).subject(b).overruled(0, scopeDelivery, "")); got != c.code {
			t.Errorf("%s: %q, want %q", name, got, c.code)
		}
	}
}

func TestTheFileOfTheBase(t *testing.T) {
	text := map[string]string{}
	read := func(m map[string]string) func(string) ([]byte, error) {
		return func(p string) ([]byte, error) {
			if s, ok := m[p]; ok {
				return []byte(s), nil
			}
			return nil, errors.New("gone")
		}
	}
	w := newWorld()
	b := w.brief("1", nil)
	if New(w.Tree).subject(b).sameFile() {
		t.Error("there is no base")
	}
	w = w.branch()
	b = w.ByID[b.ID]
	base := map[string]string{}
	w.ReadBy(read(text))
	w.Base.ReadBy(read(base))
	same := func() bool { return New(w.Tree).subject(b).sameFile() }
	if same() {
		t.Error("neither can be read")
	}
	if base[b.Path] = "a"; same() {
		t.Error("the page is gone")
	}
	if text[b.Path] = "a"; !same() {
		t.Error("it is the same")
	}
	if text[b.Path] = "b"; same() {
		t.Error("it says something else")
	}
	if text[b.Path] = ""; same() {
		t.Error("it is empty")
	}
	if delete(base, b.Path); same() {
		t.Error("the base cannot be read")
	}
}

func TestWhatIsOld(t *testing.T) {
	w := newWorld()
	b := w.brief("1", nil)
	w.deliver(b, builder)
	w.pass(b)
	run := func() *fact.Event { return &b.Events[len(b.Events)-1] }
	if New(w.Tree).subject(b).old(run()) {
		t.Error("a record is judged by the rule")
	}
	run().Basis = fact.Imported
	if !New(w.Tree).subject(b).old(run()) {
		t.Error("it was there before")
	}
	w = w.branch()
	b = w.ByID[b.ID]
	e := w.result(b, fact.Pass, w.Git.Head)
	e.Basis = fact.Imported
	w.add(b, e, verifier)
	if New(w.Tree).subject(b).old(run()) {
		t.Error("the change brings it along")
	}
}

// A pass that somebody wrote into a table themselves is named as the reason.
func TestWhyAnOldPassDoesNotCount(t *testing.T) {
	for id, code := range map[string]string{"1": "own-work", "2": "check-not-run"} {
		w := newWorld()
		w.Streams[0].Native = false
		b := w.brief("1", nil)
		w.deliver(b, builder)
		e := w.result(b, fact.Pass, w.Git.Head)
		e.By, e.Basis, e.Run.Checks[0].ID = builder, fact.Imported, id
		w.add(b, e, builder)
		if got := codes(New(w.Tree).subject(b).unproven()); got != code {
			t.Errorf("check %s: %q, want %q", id, got, code)
		}
	}
}

func TestAMergeThatIsNoDelivery(t *testing.T) {
	part := func(w *world, c *tree.Commit) { w.Forge.PRs[c.PR].Title = "x (partial)" }
	for name, c := range map[string]struct {
		do     func(w *world, c *tree.Commit)
		change bool
		want   fact.Result
	}{
		"all of it":               {want: fact.Pass},
		"a part, says its title":  {do: part, want: fact.Fail},
		"a part, says its commit": {do: func(_ *world, c *tree.Commit) { c.Subject = "x (partial)" }, want: fact.Fail},
		"its files are not all read": {do: func(_ *world, c *tree.Commit) {
			c.Files, c.Code, c.Parents = nil, false, append(c.Parents, "gone")
		}, want: fact.Unknown},
		"a part, and a change brings more": {do: part, change: true, want: fact.Fail},
		"nobody can read what is a part": {do: func(w *world, _ *tree.Commit) {
			w.ByID["x/1"].Meta = map[string]any{"delivery": []any{map[string]any{"in": "a#b"}}}
		}, want: fact.Unknown},
	} {
		w := newWorld()
		b := w.brief("1", nil)
		m := w.deliver(b, builder)
		if c.do != nil {
			c.do(w, m)
		}
		if c.change {
			w = w.branch()
			b = w.ByID[b.ID]
			w.push(builder, "app/more.go")
			w.carry(b, builder)
		}
		s := New(w.Tree).subject(b)
		if got := s.finishes(s.mergeAt(m)); got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
	}
}

// The order on main says whether work landed after the brief was taken back, and not a date.
func TestADateDoesNotMoveADelivery(t *testing.T) {
	w := newWorld()
	b := w.brief("1", nil)
	m := w.deliver(b, builder)
	w.state(b, fact.Implemented)
	w.state(b, fact.InProgress)
	m.At = w.at(500)
	s := New(w.Tree).subject(b)
	if got := s.finishes(s.mergeAt(m)); got != fact.Fail {
		t.Errorf("a delivery from before it was taken back: %s", got)
	}
}

// Work on a branch that nobody merged is not on record as missing.
func TestOnlyWhatLandedIsUndelivered(t *testing.T) {
	w := newWorld()
	b := w.brief("1", nil)
	m := w.merge(b, builder)
	if ms, _ := New(w.Tree).subject(b).undelivered(false); len(ms) != 1 || ms[0].commit != m {
		t.Errorf("%+v", ms)
	}
	side := &tree.Commit{Hash: hash(900), At: m.At, Author: builder, Code: true, PR: 77, Briefs: []fact.ID{b.ID}, Parents: []string{m.Hash}}
	w.Git.ByHash[side.Hash] = side
	w.Git.Delivered[b.ID] = append(w.Git.Delivered[b.ID], side)
	if ms, _ := New(w.Tree).subject(b).undelivered(false); len(ms) != 1 || ms[0].commit != m {
		t.Errorf("and one beside main: %+v", ms)
	}
}

func TestWhatNobodyKnowsAboutWhoWroteIt(t *testing.T) {
	w := newWorld()
	b := w.brief("1", nil)
	if got := New(w.Tree).subject(b).wrote(ada, false); got != fact.Unknown {
		t.Errorf("nothing was delivered: %s", got)
	}
	m := w.deliver(b, builder)
	delete(w.Forge.Commits, m.Hash)
	for converted, want := range map[bool]fact.Result{false: fact.Unknown, true: fact.Fail} {
		if got := New(w.Tree).subject(b).wrote(ada, converted); got != want {
			t.Errorf("the forge does not know the commit, converted %v: %s, want %s", converted, got, want)
		}
	}

	// Whoever an old report names wrote it too.
	w = newWorld()
	b = w.brief("1", nil)
	w.deliver(b, builder)
	w.add(b, fact.Event{Kind: fact.KDelivery, Basis: fact.Inferred, Delivery: &fact.Delivery{Repo: repo, PR: 5, Author: mallory}}, writer)
	if got := New(w.Tree).subject(b).wrote(mallory, true); got != fact.Pass {
		t.Errorf("the author of a report: %s", got)
	}
}

// With a history that was cut off, more may have come with the first merge that is there.
func TestTheOldestMergeOfAShortHistory(t *testing.T) {
	for _, short := range []bool{false, true} {
		w := newWorld()
		b := w.brief("1", nil)
		w.Git = &tree.Git{ByHash: map[string]*tree.Commit{}, Delivered: map[fact.ID][]*tree.Commit{}, Touched: map[string]*tree.Commit{}, Records: map[tree.Written]*tree.Commit{}, Shallow: short}
		m := w.merge(b, builder)
		if got := New(w.Tree).mergeAt(m); got.sure == short {
			t.Errorf("cut off %v: sure %v", short, got.sure)
		}
	}
}

func TestAListOfBriefsAndOneAlone(t *testing.T) {
	w := newWorld()
	b := w.brief("1", nil)
	both, alone := []fact.ID{"x/1", "x/2"}, []fact.ID{"x/1"}
	for _, c := range []struct {
		first, second []fact.ID
		want          bool
	}{{both, both, true}, {both, alone, false}, {alone, both, false}, {alone, alone, false}} {
		tip := w.Git.Head
		one, two := w.push(builder), w.push(builder)
		one.Briefs, two.Briefs = c.first, c.second
		m := w.push(ada)
		m.Parents = []string{tip, two.Hash}
		if got := New(w.Tree).subject(b).shared(merge{commit: m}); got != c.want {
			t.Errorf("%v and %v: %v", c.first, c.second, got)
		}
	}
}

// What a change writes into the brief's list of deliveries is not on main yet.
func TestADeclarationIsOfMain(t *testing.T) {
	w := newWorld()
	b := w.brief("1", nil)
	at := tree.Cite{Repo: repo, PR: 9}
	w = w.branch()
	b = w.ByID[b.ID]
	b.Delivers = []tree.Delivers{{In: repo + "#9", Covers: "full"}}
	if New(w.Tree).subject(b).declared(at) {
		t.Error("the change says it of itself")
	}
	w.Base = nil
	if !New(w.Tree).subject(b).declared(at) {
		t.Error("on main it counts")
	}
}

func TestAReviewOnRecord(t *testing.T) {
	for name, c := range map[string]struct {
		by   fact.Actor
		do   func(pr *tree.PR, e *fact.Event)
		code string
	}{
		"as the forge has it":       {by: reviewer},
		"by nobody of the roster":   {by: mallory, code: "review-unproven"},
		"by who wrote the work":     {by: builder, code: "review-unproven"},
		"at another time":           {by: reviewer, do: func(_ *tree.PR, e *fact.Event) { e.At = e.At.Add(time.Hour) }, code: "review-unproven"},
		"of another commit":         {by: reviewer, do: func(_ *tree.PR, e *fact.Event) { e.Commit = hash(1) }, code: "review-unproven"},
		"the reviews were not read": {by: reviewer, do: func(pr *tree.PR, _ *fact.Event) { pr.Reviews = tree.List[tree.Review]{} }, code: "review-unproven"},
	} {
		w := newWorld()
		b := w.brief("1", nil)
		m := w.deliver(b, builder)
		w.review(b, c.by)
		pr := w.Forge.PRs[m.PR]
		r := last(pr.Reviews)
		e := fact.Event{Kind: fact.KReview, By: c.by, At: r.At, Commit: r.Commit, Approval: &fact.Approval{Repo: repo, Issue: m.PR, Scope: scopeReview, Verdict: fact.Pass}}
		if c.do != nil {
			c.do(pr, &e)
		}
		why := New(w.Tree).subject(b).forged(&e)
		if got := codes(why); got != c.code {
			t.Errorf("%s: %q, want %q", name, got, c.code)
		}
		if unread := name == "the reviews were not read"; len(why) > 0 && (why[0].Result == fact.Unknown) != unread {
			t.Errorf("%s: %+v", name, why)
		}
	}
}

// What a state says of its run must be a run that answers a check.
func TestAStateThatNamesNoRun(t *testing.T) {
	for name, says := range map[string]func(run string) string{
		"no run":      func(string) string { return "" },
		"the run":     func(run string) string { return run },
		"another one": func(string) string { return "9-run.json" },
	} {
		w := newWorld()
		b := w.brief("1", nil)
		w.deliver(b, builder)
		w.review(b, reviewer)
		w.state(b, fact.Implemented)
		w.pass(b)
		run := b.Events[len(b.Events)-1].FileName()
		w = w.branch()
		b = w.ByID[b.ID]
		w.add(b, fact.Event{Kind: fact.KState, By: writer, State: &fact.StateChange{To: fact.Verified, Run: says(run)}}, writer)
		if name == "another one" {
			stopped(t, w, "bad-event")
		} else {
			clean(t, w)
		}
	}
}

func TestARecordThatNobodyDecided(t *testing.T) {
	w := newWorld()
	w.brief("1", nil)
	w = w.branch()
	w.Reg.Decisions = []tree.Record{{ID: "DR-a", Path: "docs/streams/decisions/DR-a.md", Fields: map[string]any{"decided-by": "", "status": "draft"}}}
	clean(t, w)
	w.Reg.Decisions[0].Fields["decided-by"] = "human:ada"
	stopped(t, w, "needs-design")
}

// A row that leaves its table takes a person where the brief is guarded.
func TestARowThatLeavesItsTable(t *testing.T) {
	for _, c := range []struct{ guarded, out, want bool }{{true, true, true}, {true, false, false}, {false, true, false}} {
		w := newWorld()
		w.Streams[0].Native = false
		b := w.brief("1", func(b *tree.Brief) {
			if b.InTable = true; c.guarded {
				guardedBrief(b)
			}
		})
		w = w.branch()
		b = w.ByID[b.ID]
		b.InTable = !c.out
		got := slices.ContainsFunc(Transitions(w.Tree), func(f tree.Finding) bool { return f.Rule == "gate-drop" })
		if got != c.want {
			t.Errorf("%+v: %+v", c, Transitions(w.Tree))
		}
	}
}

func TestARetirementOnRecordIsJudged(t *testing.T) {
	for basis, open := range map[fact.Basis]bool{fact.Recorded: true, fact.Imported: false} {
		w := newWorld()
		b := w.brief("1", guardedBrief)
		w.add(b, fact.Event{Kind: fact.KState, By: writer, Basis: basis, State: &fact.StateChange{To: fact.Withdrawn}}, writer)
		if why := New(w.Tree).subject(b).reasons(fact.Withdrawn); (len(why) > 0) != open {
			t.Errorf("%s: %+v", basis, why)
		}
	}
}

func TestAFinishedBriefIsLeftAlone(t *testing.T) {
	w := newWorld()
	b := w.brief("1", nil)
	w.add(b, fact.Event{Kind: fact.KState, Basis: fact.Imported, State: &fact.StateChange{To: fact.Done}}, writer)
	w.merge(b, builder)
	if evs, skips := Reconcile(w.Tree, writer); len(evs)+len(skips) != 0 {
		t.Errorf("%+v %+v", evs, skips)
	}
}

func TestARunPassedWhenAllOfItDid(t *testing.T) {
	ok := fact.CheckResult{ID: "1", Result: fact.Pass}
	for _, c := range []struct {
		run  fact.Run
		want bool
	}{
		{fact.Run{Verdict: fact.Pass, Checks: []fact.CheckResult{ok}}, true},
		{fact.Run{Verdict: fact.Fail, Checks: []fact.CheckResult{ok}}, false},
		{fact.Run{Verdict: fact.Pass, Blocker: &fact.Blocker{}, Checks: []fact.CheckResult{ok}}, false},
		{fact.Run{Verdict: fact.Pass, Checks: []fact.CheckResult{ok, {ID: "2", Result: fact.Held}}}, false},
	} {
		if allPassed(&c.run) != c.want {
			t.Errorf("%+v: not %v", c.run, c.want)
		}
	}
}

// An approval of a changed check from before the conversion settles that check, and no other.
func TestAnOldApprovalSettlesItsCheck(t *testing.T) {
	was, now := testCheck("1"), testCheck("1")
	now.Run += " -v"
	for rows, want := range map[string]int{"1": 0, "2": 1, "": 1} {
		w := newWorld()
		b := w.brief("1", nil)
		b.Checks = []fact.Check{now, testCheck("2")}
		w.deliver(b, builder)
		amend := w.push(builder)
		w.AroundBy(func(_ *tree.Brief, at *tree.Commit) ([]fact.Check, []fact.Check, error) {
			if at == amend {
				return []fact.Check{was, testCheck("2")}, b.Checks, nil
			}
			return []fact.Check{was, testCheck("2")}, []fact.Check{was, testCheck("2")}, nil
		})
		w.Git.Landing = map[*tree.Commit]*tree.Commit{amend: amend}
		other := *w.stop(b, fact.Imported, "2")
		early := *w.stop(b, fact.Imported, "1")
		w.say(b, ada, "Approve acceptance-transition v2\nrepo="+repo+"\nbrief="+b.Path+"\nlink=1\namendment="+amend.Hash+"\nrows="+rows)
		w.Forge.Issues[7].Body = "<!-- acceptance-transition: " + b.Path + " -->"
		c := first(w.Forge.Issues[7].Comments)
		w.add(b, fact.Event{Kind: fact.KCheckChange, Basis: fact.Imported, Commit: amend.Hash, Change: &fact.CheckChange{Check: "1"}}, writer)
		w.add(b, fact.Event{Kind: fact.KApproval, Basis: fact.Imported, Commit: amend.Hash,
			Approval: &fact.Approval{Repo: repo, Issue: 7, Comment: c.ID, Scope: scopeCheckChange}}, writer)
		late := *w.stop(b, fact.Imported, "1")
		if g := New(w.Tree); g.ApprovedSince(b, &early) != (want == 0) || g.ApprovedSince(b, &late) {
			t.Errorf("rows %q: whether a run stopped before the approval is told wrongly", rows)
		}
		w.add(b, fact.Event{Kind: fact.KApproval, Basis: fact.Imported, Commit: w.Git.Head,
			Approval: &fact.Approval{Repo: repo, Issue: 7, Comment: c.ID, Scope: scopeCheckChange}}, writer)
		if New(w.Tree).ApprovedSince(b, &late) {
			t.Errorf("rows %q: a later approval of another change counts for this one", rows)
		}
		_ = w.stop(b, fact.Imported, "2") // now only the other check has no pass
		if New(w.Tree).ApprovedSince(b, &other) {
			t.Errorf("rows %q: what was approved is not what that run left", rows)
		}
		if early.At, early.DateOnly = early.At.Truncate(24*time.Hour), true; New(w.Tree).ApprovedSince(b, &early) {
			t.Errorf("rows %q: the run may be from after the approval, on the same day", rows)
		}
		if got, why := New(w.Tree).Unsettled(b); len(got) != want || len(why) != 0 {
			t.Errorf("rows %q: %+v %v", rows, got, why)
		}
	}
}

// The board's job reports what finishes a brief, and leaves alone what does not.
func TestWhatTheJobMovesOn(t *testing.T) {
	for name, c := range map[string]struct {
		recorded bool
		do       func(w *world, b *tree.Brief, m *tree.Commit)
		moved    bool
		skip     string
	}{
		"all of it":           {moved: true},
		"it is on record":     {recorded: true, moved: true},
		"a part on record":    {recorded: true, do: func(_ *world, _ *tree.Brief, m *tree.Commit) { m.Subject = "x (partial)" }},
		"claims of no number": {do: func(_ *world, b *tree.Brief, _ *tree.Commit) { b.Meta = map[string]any{"delivery": []any{"all"}} }, skip: "delivery-undecided"},
	} {
		w := newWorld()
		b := w.brief("1", nil)
		w.state(b, fact.InProgress)
		m := w.merge(b, builder)
		if c.recorded {
			w.add(b, fact.Event{Kind: fact.KDelivery, By: writer, Delivery: &fact.Delivery{Repo: repo, PR: m.PR, Merge: m.Hash, Author: builder}}, writer)
		}
		w.review(b, reviewer)
		if c.do != nil {
			c.do(w, b, m)
		}
		if !c.recorded {
			w.Forge.PRs[m.PR].Reviews.Add(tree.Review{Author: reviewer, State: "APPROVED", Commit: w.Forge.PRs[m.PR].HeadSHA})
		}
		evs, skips := Reconcile(w.Tree, writer)
		if got := slices.ContainsFunc(evs, func(e fact.Event) bool { return e.Kind == fact.KState }); got != c.moved {
			t.Errorf("%s: moved %v: %+v %+v", name, got, evs, skips)
		}
		if got := len(skips) > 0 && has(skips[0].Verdict.Reasons, c.skip); got != (c.skip != "") {
			t.Errorf("%s: %+v", name, skips)
		}
	}
}

func TestWhoWroteALineOfATable(t *testing.T) {
	for name, c := range map[string]struct {
		do   func(w *world, m *tree.Commit)
		code string
	}{
		"a stranger to the work":           {func(*world, *tree.Commit) {}, ""},
		"nobody knows who wrote the work":  {func(w *world, m *tree.Commit) { delete(w.Forge.Commits, m.Hash) }, "actor-unknown"},
		"and nobody asked":                 {func(w *world, _ *tree.Commit) { w.Forge = nil }, "forge-unread"},
		"an address that says nobody's id": {func(w *world, _ *tree.Commit) { w.Git.ByHash[w.Git.Head].Author.UID = 0 }, "actor-unknown"},
	} {
		w := newWorld()
		w.Streams[0].Native = false
		b := w.brief("1", nil)
		m := w.deliver(b, builder)
		e := w.result(b, fact.Pass, w.Git.Head)
		e.Basis = fact.Imported
		run := w.add(b, e, verifier)
		c.do(w, m)
		if got := codes(New(w.Tree).subject(b).fromBefore(run, "")); got != c.code {
			t.Errorf("%s: %q, want %q", name, got, c.code)
		}
	}
}

func TestWhatIsNoConversion(t *testing.T) {
	w := newWorld()
	b := w.brief("1", nil)
	b.Meta = map[string]any{"checks": []any{"x"}}
	w = w.branch()
	s := New(w.Tree).subject(w.ByID[b.ID])
	if s.converting() {
		t.Error("the board was one of records before")
	}
	if got := s.mended(); got != "" {
		t.Errorf("nothing was wrong there: %q", got)
	}
	if got := s.given(testCheck("no such check").Hash()); got != "" {
		t.Errorf("no check has this hash: %q", got)
	}
	two := []string{hash(1), hash(2)}
	if why := s.ownersMerge(&tree.Commit{Author: ada, Parents: two}, ""); codes(why) != "change-unproven" {
		t.Errorf("without a pull request nobody is known to have merged it: %+v", why)
	}
	for class, want := range map[string]bool{"ci": true, "host": true, "cluster": true, "model": false, "human": false} {
		if isCommand(fact.Check{Class: class}) != want {
			t.Errorf("%s: not %v", class, want)
		}
	}
}

// For the desk's own work another agent may read the checks, and not where a person decides, nor
// where nobody can tell what changed or who wrote it.
func TestWhenAnAgentMayReadTheChecks(t *testing.T) {
	for name, c := range map[string]struct {
		by    fact.Actor
		f     func(*tree.Brief)
		do    func(w *world, m *tree.Commit, s *subject)
		agent bool
	}{
		"the desk's":            {by: desk, agent: true},
		"the implementer's":     {by: builder, do: func(_ *world, _ *tree.Commit, s *subject) { s.unsettled = []Unsettled{{Check: "1", Brought: true}} }},
		"a person decides":      {by: desk, f: guardedBrief},
		"it cannot be compared": {by: desk, do: func(_ *world, _ *tree.Commit, s *subject) { s.uncompared = unknown("history-unread", "operator", "x") }},
		"changed since":         {by: builder, do: func(_ *world, _ *tree.Commit, s *subject) { s.unsettled = []Unsettled{{Check: "1", Since: true}} }, agent: true},
		"nobody knows by whom": {by: builder, do: func(w *world, _ *tree.Commit, s *subject) {
			s.unsettled = []Unsettled{{Check: "1", Since: true}}
			s.b.Checks[0].Run = "true"
			w.say(s.b, reviewer, checksRead(s.b))
		}},
		"nobody knows whose work": {by: desk, do: func(w *world, m *tree.Commit, _ *subject) { delete(w.Forge.Commits, m.Hash) }},
	} {
		w, b, m := told(c.by, nil, []fact.Check{testCheck("1")}, []fact.Check{testCheck("1")}, c.f)
		w.say(b, reviewer, checksRead(b))
		s := New(w.Tree).subject(b)
		if c.do != nil {
			c.do(w, m, s)
		}
		if got := s.readByAnother(); (got == nil) != c.agent {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// What finished a brief is written down once.
func TestEvidenceIsWrittenOnce(t *testing.T) {
	for _, person := range []bool{false, true} {
		w := newWorld()
		b := w.brief("1", nil)
		w.deliver(b, builder)
		w.review(b, reviewer)
		w.review(b, ada)
		if person {
			w.say(b, ada, "approve x/1 delivery")
		}
		kind := map[bool]fact.Kind{false: fact.KReview, true: fact.KApproval}[person]
		got := New(w.Tree).evidence(b, writer)
		if len(got) != 1 || got[0].Kind != kind {
			t.Fatalf("a person %v: %+v", person, got)
		}
		other := got[0]
		a := *other.Approval
		a.Issue++
		other.Approval = &a
		w.add(b, other, writer)
		if again := New(w.Tree).evidence(b, writer); len(again) != 1 {
			t.Errorf("a person %v: one about something else took its place: %+v", person, again)
		}
		w.add(b, got[0], writer)
		if again := New(w.Tree).evidence(b, writer); len(again) != 0 {
			t.Errorf("a person %v: written twice: %+v", person, again)
		}
	}
}

func TestWhoseIssueItIs(t *testing.T) {
	w := newWorld()
	b := w.brief("1", func(b *tree.Brief) { b.Name = "x/one" })
	s := New(w.Tree).subject(b)
	for body, want := range map[string]bool{
		"<!-- decision-gate: x/1 -->": true, "<!-- decision-gate:x/01-->": true, "<!-- decision-gate: x/one -->": true,
		"<!-- decision-gate: x/2 --> <!-- decision-gate: x/1 -->": true,
		"<!-- decision-gate: x/2 -->":                             false, "<!-- decision-gate: x/1": false, "<!-- decision-gate:  -->": false, "x/1": false,
	} {
		if s.marked(body) != want {
			t.Errorf("%q: not %v", body, want)
		}
	}
	b.Name = ""
	if New(w.Tree).subject(b).marked("<!-- decision-gate:  -->") {
		t.Error("a brief of no name has every issue without one")
	}
}

// An old record of work in another repository gets its authors from the clone beside this one.
func TestAnOldDeliveryElsewhere(t *testing.T) {
	const far = "acme/far"
	for name, c := range map[string]struct {
		d     fact.Delivery
		wrote bool
	}{
		"by its number":     {fact.Delivery{Repo: far, PR: 9, Author: writer}, true},
		"by its merge":      {fact.Delivery{Repo: far, PR: 9, Merge: "f3", Author: writer}, true},
		"of another merge":  {fact.Delivery{Repo: far, PR: 9, Merge: "f4", Author: writer}, false},
		"of another number": {fact.Delivery{Repo: far, PR: 8, Author: writer}, false},
		"of this one":       {fact.Delivery{Repo: repo, PR: 9, Author: writer}, false},
	} {
		w := newWorld()
		b := w.brief("1", nil)
		w.There = []tree.Landing{{Cite: tree.Cite{Repo: far, PR: 9}, Hash: "f3", At: w.at(1), Authors: []fact.Actor{builder}, Briefs: []fact.ID{"x/1"}, Work: true}}
		w.add(b, fact.Event{Kind: fact.KDelivery, Basis: fact.Imported, Delivery: &c.d}, writer)
		m, why := New(w.Tree).subject(b).delivery(&b.Events[0])
		if m == nil || why != nil {
			t.Fatalf("%s: %+v", name, why)
		}
		if got := slices.Contains(m.authors, builder); got != c.wrote {
			t.Errorf("%s: whoever the clone names wrote it: %v", name, got)
		}
		if !slices.Contains(m.authors, writer) {
			t.Errorf("%s: and so did whoever the record names", name)
		}
	}
}
