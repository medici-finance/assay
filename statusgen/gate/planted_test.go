package gate

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Each test here holds a condition that could be dropped from the gate without any other test
// noticing.

func reworded(id string) fact.Event {
	return fact.Event{Kind: fact.KCheckChange, By: builder, Change: &fact.CheckChange{Check: id, Why: "clearer"}}
}

// approveNow is a yes to the checks as they stand.
func approveNow(w *world, b *tree.Brief, by fact.Actor) { w.say(b, by, ApproveChecks(b)) }

func TestARunIsAsOldAsTheChecksItAnswered(t *testing.T) {
	for id, code := range map[string]string{"1": "check-stale", "": "check-stale", "2": ""} {
		w := newWorld()
		b := w.brief("1", nil)
		w.deliver(b, builder)
		w.pass(b)
		w.add(b, reworded(id), builder)
		approveNow(w, b, ada)
		if code == "" {
			allowed(t, w, b.ID, fact.Verified)
		} else {
			refused(t, w, b.ID, fact.Verified, code)
		}
	}
}

// What the sign-off card is told about each check.
func TestAnswersSayWhenAndWhetherItFailed(t *testing.T) {
	for name, c := range map[string]struct {
		do     func(e *fact.Event)
		code   string
		failed bool
	}{
		"passed":            {func(*fact.Event) {}, "", false},
		"failed":            {func(e *fact.Event) { e.Run.Checks[0].Result, e.Run.Verdict = fact.Fail, fact.Fail }, "check-fail", true},
		"by the builder":    {func(e *fact.Event) { e.By = builder }, "own-work", false},
		"blocked, a hold":   {func(e *fact.Event) { stop(e, fact.Held) }, "blocked", false},
		"blocked, and fell": {func(e *fact.Event) { stop(e, fact.Fail) }, "blocked", true},
	} {
		w := newWorld()
		b := w.brief("1", nil)
		w.deliver(b, builder)
		e := w.result(b, fact.Pass, w.Git.Head)
		c.do(&e)
		w.add(b, e, e.By)
		got := New(w.Tree).Answers(b)[0]
		if c.code != "" && got.Code != c.code || got.Failed != c.failed || !got.At.Equal(b.Events[len(b.Events)-1].At) || got.Commit != e.Commit {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func stop(e *fact.Event, r fact.Result) {
	e.Run.Checks[0].Result, e.Run.Verdict, e.Run.Checks[0].Blocker = r, r, &fact.Blocker{Kind: "environment"}
}

func TestWhatStopsACheck(t *testing.T) {
	whole := func(r fact.Result, b *fact.Blocker) func(*world, *tree.Brief) {
		return func(w *world, bf *tree.Brief) {
			w.add(bf, fact.Event{Kind: fact.KRun, By: verifier, Commit: w.Git.Head, Run: &fact.Run{Verdict: r, Blocker: b}}, verifier)
		}
	}
	blocked := func(w *world, b *tree.Brief) {
		e := w.result(b, fact.Held, w.Git.Head)
		stop(&e, fact.Held)
		w.add(b, e, verifier)
	}
	passed := func(w *world, b *tree.Brief) { w.pass(b) }
	rewrite := func(_ *world, b *tree.Brief) { b.Checks[0].Run = "test it better" }
	for name, c := range map[string]struct {
		steps []func(*world, *tree.Brief)
		code  string
		owner string
	}{
		"the whole run was stopped":             {[]func(*world, *tree.Brief){whole(fact.Held, &fact.Blocker{Kind: "environment"})}, "blocked", "operator"},
		"stopped, then a run fell as a whole":   {[]func(*world, *tree.Brief){blocked, whole(fact.Fail, nil)}, "blocked", "operator"},
		"held as a whole, and nobody says why":  {[]func(*world, *tree.Brief){whole(fact.Held, nil)}, "check-held", "verifier"},
		"it passed since, as it read then":      {[]func(*world, *tree.Brief){blocked, passed, rewrite}, "blocked", "operator"},
		"it passed as it read then, no blocker": {[]func(*world, *tree.Brief){passed, rewrite}, "check-stale", "verifier"},
	} {
		w := newWorld()
		b := w.brief("1", nil)
		w.deliver(b, builder)
		for _, s := range c.steps {
			s(w, b)
		}
		why := Decide(w.Tree, b.ID, fact.Verified).Reasons
		if len(why) == 0 || why[0].Code != c.code || why[0].Owner != c.owner {
			t.Errorf("%s: %+v, want %s for the %s", name, why, c.code, c.owner)
		}
	}

	// A run that was stopped at one check says nothing of another that it calls passed.
	w := newWorld()
	b := w.brief("1", func(b *tree.Brief) { b.Checks = append(b.Checks, testCheck("2")) })
	w.deliver(b, builder)
	e := w.result(b, fact.Pass, w.Git.Head)
	e.By, e.Run.Verdict, e.Run.Blocker, e.Run.Checks[1].Result = builder, fact.Held, &fact.Blocker{Kind: "environment"}, fact.Held
	w.add(b, e, builder)
	got := New(w.Tree).Answers(b)
	if got[0].Code != "own-work" || got[1].Code != "blocked" {
		t.Errorf("%+v", got)
	}
}

// Who has to act when no model is strong is the owner of the list, and not the verifier.
func TestAnEmptyListIsTheOwnersMatter(t *testing.T) {
	for _, listed := range []bool{true, false} {
		w, b := ready()
		e := &b.Events[len(b.Events)-1]
		for i := range b.Events {
			if b.Events[i].Kind == fact.KRun {
				e = &b.Events[i]
			}
		}
		e.Run.Model = "best-2"
		if !listed {
			w.Config.Strong = nil
		}
		why := New(w.Tree).subject(b).strongEnough(e, "")
		if want := map[bool]string{true: "verifier", false: "owner"}[listed]; len(why) != 1 || why[0].Code != "weak-tier" || why[0].Owner != want {
			t.Errorf("listed %t: %+v", listed, why)
		}
		e.Run.Tier, e.By = "", mallory
		if why := New(w.Tree).subject(b).strongEnough(e, ""); !has(why, "tier-unknown") {
			t.Errorf("anybody's own account counts as a person of the roster: %+v", why)
		}
	}
}

func TestTheLatestDeliveryInAnyOrder(t *testing.T) {
	w := newWorld()
	b := w.brief("1", nil)
	w.deliver(b, builder)
	c := w.deliver(b, builder)
	for range 2 {
		if got := DeliveredBy(w.Tree, b.ID); got != c {
			t.Errorf("the latest delivery is %v", got)
		}
		slices.Reverse(b.Events)
	}
}

func TestWhatCountsAsMended(t *testing.T) {
	const why = "checks: check id 1 is used twice"
	for name, c := range map[string]struct {
		gap  func(*tree.Gap)
		meta any
		now  *tree.Gap
		want string
	}{
		"the checks were unreadable":  {want: why},
		"with what stood there":       {meta: []any{"a", "a"}, want: why + `; there stood ["a","a"]`},
		"another brief's were":        {gap: func(g *tree.Gap) { g.Path = "docs/streams/x/brief-2.md" }},
		"it was only a remark":        {gap: func(g *tree.Gap) { g.Blocks = false }},
		"something else was":          {gap: func(g *tree.Gap) { g.Why = "holds: hold A1 is there twice" }},
		"nobody says what":            {gap: func(g *tree.Gap) { g.Why = "checks" }},
		"and something still is":      {now: &tree.Gap{Path: "docs/streams/x/brief-1.md", Why: "a link", Blocks: true}},
		"another brief is unreadable": {now: &tree.Gap{Path: "docs/streams/x/brief-2.md", Why: "a link", Blocks: true}, want: why},
		"a remark is left":            {now: &tree.Gap{Path: "docs/streams/x/brief-1.md", Why: "a link"}, want: why},
	} {
		w := newWorld()
		b := w.brief("1", nil)
		w = w.branch()
		b = w.ByID[b.ID]
		gap := tree.Gap{Path: b.Path, Why: why, Blocks: true}
		if c.gap != nil {
			c.gap(&gap)
		}
		w.Base.Gaps = []tree.Gap{gap}
		if c.meta != nil {
			w.Base.ByID[b.ID].Meta = map[string]any{"checks": c.meta}
		}
		if c.now != nil {
			w.Gaps = []tree.Gap{*c.now}
		}
		if got := New(w.Tree).subject(b).mended(); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// Whoever had a hand in the new wording cannot approve it, however long ago in the change.
func TestEveryEditorOfTheChecks(t *testing.T) {
	edit := func(w *world, b *tree.Brief) {
		old := b.Checks[0].Hash()
		b.Checks[0].Run = "test it better"
		w.add(b, fact.Event{Kind: fact.KCheckChange, By: builder, Change: &fact.CheckChange{Check: "1", Old: old, New: b.Checks[0].Hash(), Why: "clearer"}}, builder)
	}
	for name, c := range map[string]struct {
		delivered bool
		by        fact.Actor
		touch     string
		code      string
	}{
		"an earlier commit touched the brief":        {true, ada, "docs/streams/x/brief-1.md", "own-approval"},
		"an earlier commit touched something else":   {true, ada, "docs/other.md", ""},
		"nothing is delivered, and it is their work": {false, reviewer, "docs/streams/x/brief-2.md", "own-approval"},
		"the same change brings the work":            {false, ada, "app/main.go", "own-approval"},
		"and another agent approves it":              {false, reviewer, "app/main.go", "needs-second"},
	} {
		w := newWorld()
		b := w.brief("1", func(b *tree.Brief) { b.Design = "DR-a" })
		if c.delivered {
			w.deliver(b, builder)
		}
		w = w.branch()
		b = w.ByID[b.ID]
		w.push(c.by, c.touch)
		w.push(builder, b.Path)
		edit(w, b)
		approveNow(w, b, c.by)
		why := New(w.Tree).subject(b).editsHeld()
		if codes(why) != c.code {
			t.Errorf("%s: %+v, want %q", name, why, c.code)
		}
	}
}

func TestWhereTheChecksAreFixed(t *testing.T) {
	for name, c := range map[string]struct {
		base, now func(*tree.Brief)
		table     bool
		want      bool
	}{
		"nobody decides on it":          {},
		"a person does":                 {base: guardedBrief, now: guardedBrief, want: true},
		"a person does, in a table":     {base: guardedBrief, now: guardedBrief, table: true},
		"the change says so":            {now: guardedBrief, want: true},
		"the change takes that away":    {base: guardedBrief, now: func(b *tree.Brief) { b.Gate, b.Risk = "model", fact.Risk{} }, want: true},
		"it had a design":               {base: func(b *tree.Brief) { b.Design = "DR-a" }, now: func(b *tree.Brief) { b.Design = "" }, want: true},
		"it gets a design":              {now: func(b *tree.Brief) { b.Design = "DR-a" }, want: true},
		"it had a ruling":               {base: func(b *tree.Brief) { b.Ruling = "r" }, now: func(b *tree.Brief) { b.Ruling = "" }, want: true},
		"it gets a ruling":              {now: func(b *tree.Brief) { b.Ruling = "r" }, want: true},
		"it was reported as delivered":  {base: func(b *tree.Brief) { b.State.Status = fact.Implemented }, want: true},
		"the same, in a table":          {base: func(b *tree.Brief) { b.State.Status = fact.Implemented }, table: true, want: true},
		"it only waits for somebody":    {base: func(b *tree.Brief) { b.State.Status = fact.Blocked }},
		"the change calls it delivered": {now: func(b *tree.Brief) { b.State.Status = fact.Implemented }},
	} {
		w := newWorld()
		b := w.brief("1", nil)
		w.Streams[0].Native = !c.table
		w = w.branch()
		b = w.ByID[b.ID]
		if c.base != nil {
			c.base(w.Base.ByID[b.ID])
		}
		if c.now != nil {
			c.now(b)
		}
		if got := New(w.Tree).subject(b).fixed(); got != c.want {
			t.Errorf("%s: %t", name, got)
		}
	}
}

// An edit from before all of the work is an agent's to approve. The first merge counts, whichever is
// recorded first.
func TestAnEditBetweenTwoDeliveries(t *testing.T) {
	for _, early := range []bool{true, false} {
		w := newWorld()
		b := w.brief("1", guardedBrief)
		if early {
			w.add(b, reworded("1"), builder)
		}
		w.deliver(b, builder)
		if !early {
			w.add(b, reworded("1"), builder)
		}
		w.deliver(b, builder)
		for range 2 {
			if got := New(w.Tree).subject(b).agentsMay(nil); got != early {
				t.Errorf("before the work %t: an agent may approve it: %t", early, got)
			}
			slices.Reverse(b.Events)
		}
	}
}

func TestReworkOfADeliveredBrief(t *testing.T) {
	for _, delivered := range []bool{true, false} {
		w := newWorld()
		b := w.brief("1", nil)
		if delivered {
			w.deliver(b, builder)
		}
		w = w.branch()
		b = w.ByID[b.ID]
		old := b.Checks[0].Hash()
		b.Checks[0].Run = "test it better"
		got, why := New(w.Tree).Rework(b)
		if len(why) > 0 || got.Delivered != delivered || got.Fixed != delivered || len(got.Edits) != btoi(delivered) || len(got.Missing) != btoi(delivered) {
			t.Errorf("delivered %t: %+v %v", delivered, got, why)
		}
		if !delivered {
			continue
		}
		// The record of an edit to another check is not this one's.
		w.add(b, fact.Event{Kind: fact.KCheckChange, By: builder, Change: &fact.CheckChange{Check: "2", Old: old, New: b.Checks[0].Hash()}}, builder)
		if got, _ = New(w.Tree).Rework(b); len(got.Missing) != 1 {
			t.Errorf("%+v", got)
		}
		w.add(b, fact.Event{Kind: fact.KCheckChange, By: builder, Change: &fact.CheckChange{Check: "1", Old: old, New: b.Checks[0].Hash()}}, builder)
		if got, _ = New(w.Tree).Rework(b); len(got.Missing) != 0 {
			t.Errorf("%+v", got)
		}
	}
	// A brief that this change brings has nothing to rework.
	w := newWorld()
	w = w.branch()
	b := w.brief("1", nil)
	if got, why := New(w.Tree).Rework(b); len(why) > 0 || got.Delivered || got.Fixed || got.Edits != nil {
		t.Errorf("%+v %v", got, why)
	}
}

// Only an approval, a request for changes and a dismissal are a reviewer's word.
func TestAReviewThatSaysNothing(t *testing.T) {
	for name, c := range map[string]struct {
		states []string
		by     fact.Actor
		code   string
	}{
		"approved":                          {[]string{"APPROVED"}, reviewer, ""},
		"approved, then a remark":           {[]string{"APPROVED", "COMMENTED"}, reviewer, ""},
		"changes asked for, then a remark":  {[]string{"CHANGES_REQUESTED", "COMMENTED"}, reviewer, "changes-requested"},
		"changes asked for, then approved":  {[]string{"CHANGES_REQUESTED", "APPROVED"}, reviewer, ""},
		"changes asked for, then taken off": {[]string{"CHANGES_REQUESTED", "DISMISSED"}, reviewer, "needs-review"},
		"only a remark":                     {[]string{"COMMENTED"}, reviewer, "needs-review"},
		"a stranger wants changes":          {[]string{"CHANGES_REQUESTED"}, mallory, "needs-review"},
	} {
		w := newWorld()
		b := w.brief("1", nil)
		m := w.deliver(b, builder)
		pr := w.Forge.PRs[m.PR]
		for i, s := range c.states {
			pr.Reviews.Add(tree.Review{Author: c.by, State: s, Commit: pr.HeadSHA, At: pr.MergedAt.Add(time.Duration(i-9) * time.Minute)})
		}
		g := New(w.Tree)
		got, r, why := g.subject(b).reviewOf(g.mergeAt(m))
		if codes(why) != c.code || got != pr || (r == nil) != (c.code != "") {
			t.Errorf("%s: %v %+v", name, r, why)
		}
	}
}

func TestAReviewThatWasNotRead(t *testing.T) {
	for name, do := range map[string]func(w *world, m *merge){
		"the pull request":      func(w *world, m *merge) { m.pr = nil; delete(w.Forge.PRs, m.number) },
		"its merge is another":  func(w *world, m *merge) { m.pr = nil; w.Forge.PRs[m.number].Merge = hash(1) },
		"no commit is known":    func(_ *world, m *merge) { m.pr, m.commit = nil, nil },
		"its last commit":       func(_ *world, m *merge) { m.pr.HeadSHA = "" },
		"its reviews":           func(_ *world, m *merge) { m.pr.Reviews = tree.List[tree.Review]{} },
		"the forge was refused": func(w *world, m *merge) { w.Forge.Missing["reviews change "+fmtInt(int64(m.number))] = "refused" },
		"its text":              func(_ *world, m *merge) { m.pr.BodyRead = false },
		"in another repository": func(_ *world, m *merge) { m.there = &tree.Landing{Repo: "acme/other"} },
		"nobody may review":     func(w *world, _ *merge) { delete(w.Config.Bots, "reviewer"); w.Config.Humans = nil },
		"nobody has an id": func(w *world, _ *merge) {
			delete(w.Config.Bots, "reviewer")
			w.Config.Humans = map[string]fact.Actor{"ada": {Login: "ada-login", Kind: "human"}}
		},
	} {
		w := newWorld()
		b := w.brief("1", nil)
		c := w.deliver(b, builder)
		w.review(b, reviewer)
		m := New(w.Tree).mergeAt(c)
		s := New(w.Tree).subject(b)
		if _, r, why := s.reviewOf(m); r == nil || why != nil {
			t.Fatalf("%v %v", r, why)
		}
		do(w, &m)
		if _, r, why := New(w.Tree).subject(b).reviewOf(m); r != nil || codes(why) != "review-unproven" {
			t.Errorf("%s: %v %+v", name, r, why)
		}
	}
	// A person of the roster is enough where it names no reviewer.
	w := newWorld()
	b := w.brief("1", nil)
	c := w.deliver(b, builder)
	w.review(b, ada)
	delete(w.Config.Bots, "reviewer")
	if _, r, why := New(w.Tree).subject(b).reviewOf(New(w.Tree).mergeAt(c)); r == nil || why != nil {
		t.Errorf("%v %+v", r, why)
	}
}

// Of two approvals the card names the later one.
func TestTheLaterOfTwoReviews(t *testing.T) {
	w := newWorld()
	b := w.brief("1", nil)
	c := w.deliver(b, builder)
	w.review(b, reviewer)
	w.review(b, ada)
	for i, want := range []fact.Actor{ada, reviewer, ada} { // at the same time the smaller id, whatever the order
		if i > 0 {
			last(w.Forge.PRs[c.PR].Reviews).At = first(w.Forge.PRs[c.PR].Reviews).At.Add(time.Duration(2*i-3) * time.Second)
		}
		for range 5 {
			if _, r, _ := New(w.Tree).subject(b).reviewOf(New(w.Tree).mergeAt(c)); r == nil || r.Author != want {
				t.Fatalf("%d: %+v", i, r)
			}
		}
	}
}

func TestWhichDeliveryIsUnsure(t *testing.T) {
	w := newWorld()
	b := w.brief("1", nil)
	s := New(w.Tree).subject(b)
	s.workRead = true
	for want, ms := range map[string][]merge{
		"the forge gives no id":        {{sure: true, number: 4}},
		"pull request #5 was":          {{sure: true, number: 4}, {number: 5}},
		"commit " + short(hash(3)):     {{commit: &tree.Commit{Hash: hash(3)}}},
		"pull request #5, commit 0000": {{number: 5}, {commit: &tree.Commit{Hash: hash(3)}}},
	} {
		if s.all = ms; !strings.HasPrefix(s.unsureOf(), want) {
			t.Errorf("%q, want %q", s.unsureOf(), want)
		}
	}
}
