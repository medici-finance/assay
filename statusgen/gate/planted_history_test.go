package gate

import (
	"slices"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// As in planted_test.go, for what history says.

// A shallow clone ends in a commit that seems to have no parent, so nothing is known to be missing.
func TestAHistoryThatIsCutOff(t *testing.T) {
	for _, cut := range []bool{false, true} {
		w := newWorld()
		w.push(ada)
		w.Git.Shallow = cut
		g := New(w.Tree)
		want := fact.Fail
		if cut {
			want = fact.Unknown
		}
		if got := g.isLanded("elsewhere"); got != want {
			t.Errorf("cut off %t: %s", cut, got)
		}
		if l := g.lane(); l.partial[0] != cut || l.partial[1] {
			t.Errorf("cut off %t: %v", cut, l.partial)
		}
		if got := g.contains(w.Git.Head, hash(1)); got != fact.Pass {
			t.Errorf("cut off %t: %s", cut, got)
		}
	}
}

// Who wrote a merge, when, and whether that is all of them.
func TestWhoWroteAMerge(t *testing.T) {
	type is struct{ sure, unasked bool }
	for name, c := range map[string]struct {
		do   func(w *world, m *tree.Commit)
		want is
	}{
		"all is read":             {func(*world, *tree.Commit) {}, is{sure: true}},
		"the forge was not asked": {func(w *world, _ *tree.Commit) { w.Forge = nil }, is{unasked: true}},
		"it does not know it":     {func(w *world, m *tree.Commit) { delete(w.Forge.Commits, m.Hash) }, is{}},
		"an address of any kind":  {func(_ *world, m *tree.Commit) { m.Author = fact.Actor{Login: "a@b"} }, is{}},
		"the same, and no forge":  {func(w *world, m *tree.Commit) { m.Author, w.Forge = fact.Actor{Login: "a@b"}, nil }, is{}},
	} {
		for _, here := range []bool{false, true} {
			w := newWorld()
			b := w.brief("1", nil)
			if here {
				w = w.branch()
			}
			c0 := w.merge(b, builder)
			c.do(w, c0)
			g := New(w.Tree)
			m := g.mergeAt(c0)
			if here {
				m = *g.thisChange()
			}
			if (is{m.sure, m.unasked}) != c.want {
				t.Errorf("%s, in this change %t: sure %t, unasked %t", name, here, m.sure, m.unasked)
			}
		}
	}

	w := newWorld()
	b := w.brief("1", nil)
	c := w.merge(b, builder)
	pr := w.Forge.PRs[c.PR]
	pr.Author, pr.MergedAt = reviewer, c.At.Add(time.Hour)
	m := New(w.Tree).mergeAt(c)
	if m.pr != pr || !m.at.Equal(pr.MergedAt) || !slices.Contains(m.authors, reviewer) {
		t.Errorf("%+v", m)
	}
	pr.MergedAt = c.At.Add(-time.Hour)
	if m := New(w.Tree).mergeAt(c); !m.at.Equal(c.At) {
		t.Errorf("at %v", m.at)
	}

	// Who presses the button of a merge wrote none of it, where the pull request says whose it is.
	c.Author, c.Parents = ada, append(c.Parents, "side")
	w.Forge.Commits[c.Hash] = signedBy(ada)
	w.Git.ByHash["side"] = &tree.Commit{Hash: "side", Author: builder, Code: true}
	w.Forge.Commits["side"] = signedBy(builder)
	w.Forge.Commits["side"].Changes = tree.Read(tree.Change{Number: c.PR, Merge: c.Hash, Opener: builder})
	if m := New(w.Tree).mergeAt(c); slices.Contains(m.authors, ada) || !slices.Contains(m.authors, builder) || !m.sure {
		t.Errorf("%+v", m)
	}
	w.Forge.PRs = nil
	if m := New(w.Tree).mergeAt(c); m.sure {
		t.Errorf("nobody says whose pull request it was: %+v", m)
	}
}

func TestAReportSaysHowToClearIt(t *testing.T) {
	b := &tree.Brief{ID: "x/1"}
	if (merge{}).doubt(b) != "" || (merge{report: "r"}).doubt(b) == "" {
		t.Error("only a report is in doubt")
	}
}

func TestAMergeOfSeveralBriefs(t *testing.T) {
	for name, c := range map[string]struct {
		names []fact.ID
		want  bool
	}{
		"this one":          {[]fact.ID{"x/1"}, false},
		"two of them":       {[]fact.ID{"x/1", "x/2"}, true},
		"two others":        {[]fact.ID{"x/2", "x/3"}, false},
		"none":              {nil, false},
		"this one, spelled": {[]fact.ID{"x/01"}, false},
	} {
		w := newWorld()
		b := w.brief("1", nil)
		m := w.merge(b, builder)
		m.Briefs = c.names
		g := New(w.Tree)
		if got := g.subject(b).shared(g.mergeAt(m)); got != c.want {
			t.Errorf("%s: %t", name, got)
		}
	}
}

// Each delivery is counted once, and a report beside it only when it is about another.
func TestEachDeliveryIsCountedOnce(t *testing.T) {
	for name, c := range map[string]struct {
		report func(w *world, m *tree.Commit) fact.Delivery
		want   int
	}{
		"the same merge":           {func(_ *world, m *tree.Commit) fact.Delivery { return fact.Delivery{Repo: repo, Merge: m.Hash} }, 1},
		"the same pull request":    {func(_ *world, m *tree.Commit) fact.Delivery { return fact.Delivery{Repo: repo, PR: m.PR} }, 1},
		"the same number, next to": {func(_ *world, m *tree.Commit) fact.Delivery { return fact.Delivery{Repo: "acme/other", PR: m.PR} }, 2},
		"another pull request":     {func(*world, *tree.Commit) fact.Delivery { return fact.Delivery{Repo: repo, PR: 900} }, 2},
		"it says nothing":          {func(*world, *tree.Commit) fact.Delivery { return fact.Delivery{Repo: repo} }, 2},
		"another merge": {func(w *world, _ *tree.Commit) fact.Delivery {
			return fact.Delivery{Repo: repo, Merge: w.push(ada).Hash}
		}, 2},
		"one that never landed": {func(w *world, _ *tree.Commit) fact.Delivery {
			w.Git.ByHash["loose"] = &tree.Commit{Hash: "loose"}
			return fact.Delivery{Repo: repo, Merge: "loose"}
		}, 2},
	} {
		w := newWorld()
		b := w.brief("1", nil)
		m := w.deliver(b, builder)
		d := c.report(w, m)
		w.add(b, fact.Event{Kind: fact.KDelivery, By: writer, Basis: fact.Inferred, Delivery: &d}, writer)
		got := New(w.Tree).subject(b).work()
		if len(got) != c.want {
			t.Errorf("%s: %d", name, len(got))
		}
		for _, m := range got {
			if slices.Contains(m.authors, fact.Actor{}) {
				t.Errorf("%s: nobody is an author", name)
			}
			if name == "one that never landed" && m.report != "" && m.commit != nil {
				t.Errorf("%s: %v", name, m.commit)
			}
		}
	}
	// A converted delivery names an author, or none.
	for _, by := range []fact.Actor{{}, reviewer} {
		w := newWorld()
		b := w.brief("1", nil)
		m := w.merge(b, builder)
		w.add(b, fact.Event{Kind: fact.KDelivery, By: writer, Basis: fact.Imported, Delivery: &fact.Delivery{Repo: repo, Merge: m.Hash, Author: by}}, writer)
		got := New(w.Tree).subject(b).work()
		if len(got) != 1 || slices.Contains(got[0].authors, fact.Actor{}) || slices.Contains(got[0].authors, reviewer) != (by == reviewer) {
			t.Errorf("%v: %+v", by, got)
		}
	}
}

// A record need not name the pull request, and one that does names the right one.
func TestADeliveryAndItsNumber(t *testing.T) {
	for pr, code := range map[int]string{0: "", 1: "delivery-mismatch"} {
		w := newWorld()
		b := w.brief("1", nil)
		m := w.merge(b, builder)
		w.add(b, fact.Event{Kind: fact.KDelivery, By: writer, Delivery: &fact.Delivery{Repo: repo, PR: pr, Merge: m.Hash}}, writer)
		if _, why := New(w.Tree).subject(b).deliveries(); codes(why) != code {
			t.Errorf("%d: %+v, want %q", pr, why, code)
		}
	}
}

// The pull request of another repository is not the one here that has its number.
func TestANumberIsOfOneRepository(t *testing.T) {
	for in, code := range map[string]string{"acme/other": "delivery-elsewhere", repo: "only-noted"} {
		w := newWorld()
		b := w.brief("1", nil)
		other := w.brief("2", nil)
		m := w.merge(other, builder)
		b.Delivers = []tree.Delivers{{In: in + "#" + fmtInt(int64(m.PR)), Covers: "full"}}
		w.push(ada)
		if v := Decide(w.Tree, b.ID, fact.Implemented); !has(v.Reasons, code) {
			t.Errorf("%s: %s, want %s", in, codes(v.Reasons), code)
		}
	}
}

func TestABranchOfTheBrief(t *testing.T) {
	const merge0 = "Merge pull request #4 from acme/"
	for name, c := range map[string]struct {
		head, subject string
		want          bool
	}{
		"the forge says it":          {"feat/app--x--1", "", true},
		"by owner and name":          {"feat/acme-app--x--01", "", true},
		"another repository's":       {"feat/other--x--1", "", false},
		"another brief's":            {"feat/app--x--2", "", false},
		"a fix":                      {"fix/app--x--1", "", false},
		"with more behind it":        {"feat/app--x--1--again", "", false},
		"the title of the merge":     {"", merge0 + "feat/app--x--1", true},
		"it says of another":         {"", merge0 + "feat/app--x--2", false},
		"the forge knows it better":  {"feat/app--x--2", merge0 + "feat/app--x--1", false},
		"only looks like a merge":    {"", "from acme/feat/app--x--1", false},
		"the title names no branch":  {"", "Merge pull request #4", false},
		"nobody says anything of it": {"", "", false},
	} {
		w := newWorld()
		b := w.brief("1", nil)
		m := merge{commit: &tree.Commit{Subject: c.subject}, pr: &tree.PR{Head: c.head}}
		if got := New(w.Tree).subject(b).branched(m); got != c.want {
			t.Errorf("%s: %t", name, got)
		}
		if m.pr = nil; c.head == "" && New(w.Tree).subject(b).branched(m) != c.want {
			t.Errorf("%s, and the forge was not read", name)
		}
	}
}

// The files a brief plans are those of main; what the change writes there itself is no plan.
func TestWhatABriefPlanned(t *testing.T) {
	for file, want := range map[string]bool{"app/a.go": true, "lib/x/y.go": true, "lib": false, "app/a.go2": false, "new/b.go": false} {
		w := newWorld()
		b := w.brief("1", func(b *tree.Brief) { b.Files = []string{"app/a.go", "lib/"} })
		w = w.branch()
		b = w.ByID[b.ID]
		b.Files = append(slices.Clone(b.Files), "new/")
		if got := New(w.Tree).subject(b).planned((&tree.Commit{Files: []string{file}}).AsWork()); got != want {
			t.Errorf("%s: %t", file, got)
		}
		if g := New(w.Tree); want {
			w.push(builder, file)
			if !g.subject(b).adds() {
				t.Errorf("%s: the change adds to the work", file)
			}
		}
	}
	// A change that only writes about the brief has no work, whatever it names.
	w := newWorld()
	b := w.brief("1", nil)
	w = w.branch()
	c := w.push(builder, b.Path)
	c.Briefs = []fact.ID{b.ID}
	if New(w.Tree).subject(w.ByID[b.ID]).adds() {
		t.Error("the page of a brief is no work")
	}
	c.Code = true
	if !New(w.Tree).subject(w.ByID[b.ID]).adds() {
		t.Error("code that names the brief is")
	}
}

// On a table the change that moves the row with its work is the delivery, by whoever wrote it.
func TestARowThatMovesWithItsWork(t *testing.T) {
	w := newWorld()
	b := w.brief("1", nil)
	w.Streams[0].Native = false
	w = w.branch()
	b = w.ByID[b.ID]
	w.push(builder, "app/main.go")
	w.add(b, fact.Event{Kind: fact.KState, By: writer, Basis: fact.Imported, State: &fact.StateChange{To: fact.Implemented}}, writer)
	ms, why := New(w.Tree).subject(b).deliveries()
	if len(ms) != 1 || !ms[0].sure || why != nil || !slices.Contains(ms[0].authors, builder) {
		t.Errorf("%+v %+v", ms, why)
	}
	w.Base = nil
	if s := New(w.Tree).subject(b); s.moved() {
		t.Error("nothing moves without a change")
	}
}

// Whose hands a commit went through.
func TestHandsBehindACommit(t *testing.T) {
	w := newWorld()
	b := w.brief("1", nil)
	c := w.merge(b, builder)
	see := func() ([]fact.Actor, bool) { return New(w.Tree).hands(c.Hash, map[string]bool{}, everyAuthor) }
	if who, whole := see(); !whole || !slices.Contains(who, builder) {
		t.Errorf("%v %t", who, whole)
	}
	w.Forge.Commits[c.Hash].Parts = tree.List[tree.Signed]{}
	if _, whole := see(); whole {
		t.Error("nobody read what the squash was made from")
	}
	c.Parents = append(c.Parents, "side")
	if who, whole := see(); !whole || !slices.Contains(who, builder) {
		t.Errorf("the parts of a merge are commits of their own: %v %t", who, whole)
	}
	w.Forge.Commits[c.Hash].Changes = tree.List[tree.Change]{}
	if _, whole := see(); whole {
		t.Error("nobody read its pull requests")
	}
}
