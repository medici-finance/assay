package gate

import (
	"errors"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// landing delivers the brief with a commit of its author, which by brought in with the merge button. err says
// what git makes of that merge.
func (w *world) landing(b *tree.Brief, author, by fact.Actor, err error) *tree.Commit {
	m := w.deliver(b, author)
	work := &tree.Commit{Hash: "work", Parents: m.Parents[:1:1], Author: author, At: m.At}
	w.Git.ByHash["work"], w.Git.Commits = work, append(w.Git.Commits, work)
	of := tree.Read(tree.Change{Number: m.PR, Merge: m.Hash, Opener: author})
	w.Forge.Commits["work"] = &tree.Signed{SHA: "work", Author: author, Changes: of}
	m.Parents, m.Net, m.Author = append(m.Parents, "work"), []string{}, by
	w.Forge.Commits[m.Hash] = &tree.Signed{SHA: m.Hash, Author: by, Changes: of, Parts: tree.Read(*w.Forge.Commits["work"])}
	w.RemadeBy(func(sha string) (sides, own []string, _ error) {
		if sha != m.Hash {
			return w.made(sha)
		} else if err != nil {
			return nil, []string{"app/x.go"}, err
		}
		return m.Parents, nil, nil
	})
	return m
}

// Whoever pressed the merge button wrote none of the work, unless the merge commit holds something of its own.
// Each reader of whose work it was is asked in each case.
func TestTheButtonOfALanding(t *testing.T) {
	nobody := fact.Actor{Login: "a@b", Kind: "unknown"}
	self := map[string]fact.Actor{"the yes to a changed check": ada, "the verifier's run": verifier, "the review": reviewer, "the security review": reviewer}
	wrote := errors.New("the merge holds something of its own")
	for name, c := range map[string]struct {
		by   func(reader fact.Actor) fact.Actor
		err  error
		want bool
	}{
		"it wrote nothing":                  {func(a fact.Actor) fact.Actor { return a }, nil, true},
		"it wrote nothing and names nobody": {func(fact.Actor) fact.Actor { return nobody }, nil, true},
		"it wrote something":                {func(a fact.Actor) fact.Actor { return a }, wrote, false},
		"it cannot be made again":           {func(a fact.Actor) fact.Actor { return a }, errors.New("an object is missing"), false},
		"somebody else wrote something":     {func(fact.Actor) fact.Actor { return mallory }, wrote, true},
		"nobody knows who did":              {func(fact.Actor) fact.Actor { return nobody }, wrote, false},
	} {
		for what, asks := range readers() {
			t.Run(name+"/"+what, func(t *testing.T) {
				w := newWorld()
				w.push(ada)
				b := w.brief("1", asks.brief)
				w.landing(b, builder, c.by(self[what]), c.err)
				got, says := asks.proven(w, b)
				for _, refused := range []string{"own-approval", "own-work", "needs-review"} {
					got = got && !strings.Contains(says, refused)
				}
				if got != c.want {
					t.Errorf("proven %t: %s", got, says)
				}
			})
		}
	}
}

// Where only a merge brought the page in, the brief is of whoever wrote that merge, and not of a later editor.
func TestThePageThatOnlyAMergeBroughtIn(t *testing.T) {
	for name, c := range map[string]struct {
		own  []string // files of the merge itself; nil: nobody can read them
		ran  fact.Actor
		want bool // the author alone ran the checks
	}{
		"its author ran them":     {[]string{"docs/streams/x/brief-01.md"}, ada, true},
		"a later editor ran them": {[]string{"docs/streams/x/brief-01.md"}, mallory, false},
		"another ran them":        {[]string{"docs/streams/x/brief-01.md"}, verifier, false},
		"nobody can read it":      {nil, ada, true},
		"it wrote another file":   {[]string{"docs/x.md"}, ada, false},
	} {
		w := newWorld()
		w.Config.Humans["mallory"] = mallory
		other := w.brief("02", nil)
		w.push(writer, other.Path)
		w.deliver(other, builder)
		w.pass(other)
		w.state(other, fact.Implemented)
		w.state(other, fact.Verified)
		b := w.brief("01", func(b *tree.Brief) { b.Checks = append(b.Checks, testCheck("2")) })
		if name == "its author ran them" && b.Path != c.own[0] {
			t.Fatal(b.Path)
		}
		side := w.push(builder, "docs/y.md")
		m := w.push(ada)
		m.Parents, m.Net = []string{side.Parents[0], side.Hash}, []string{"docs/y.md", b.Path}
		w.RemadeBy(func(sha string) (sides, own []string, err error) {
			if sha == m.Hash {
				return nil, c.own, errors.New("the merge holds something of its own")
			}
			return w.made(sha)
		})
		w.push(mallory, b.Path)
		w.deliver(b, builder)
		w.state(b, fact.Implemented)
		w.ran(b, c.ran, "1", "2")
		if v := Decide(w.Tree, b.ID, fact.Verified); has(v.Reasons, "own-brief") != c.want {
			t.Errorf("%s: %v", name, v.Reasons)
		}
	}
}

// Whoever wrote something in the merge that landed the work is one of its authors wherever these are named.
func TestTheMergeOfALandingHasAnAuthor(t *testing.T) {
	wrote := errors.New("the merge holds something of its own")
	eve := fact.Actor{Login: "eve", UID: 77, Kind: "human"}
	for _, err := range []error{nil, wrote} {
		own := err != nil

		w := newWorld()
		b := w.brief("1", nil)
		m := New(w.Tree).mergeAt(w.landing(b, builder, eve, err))
		s := New(w.Tree).subject(b)
		if got := len(s.byAuthor(m, &fact.Delivery{Author: eve})) == 0; got != own {
			t.Errorf("%v: the record may name them: %t", err, got)
		}
		if m.by(mallory, false) != fact.Fail || !m.sure || !m.withButton().sure {
			t.Errorf("%v: everybody who wrote it is known", err)
		}
		m.sure = false // for another reason
		if got, want := m.by(eve, false), map[bool]fact.Result{false: fact.Unknown, true: fact.Pass}[own]; got != want {
			t.Errorf("%v: where somebody else is unknown, did they write it: %v, want %v", err, got, want)
		}

		w = newWorld()
		b = w.brief("1", nil)
		m = New(w.Tree).mergeAt(w.landing(b, builder, adasAddress, err))
		if got := strings.Contains(unsureOf(m), "#"); got != own {
			t.Errorf("%v: it is named as open: %s", err, unsureOf(m))
		}

		w = newWorld()
		b = w.brief("1", nil)
		c := w.landing(b, builder, eve, err)
		w.Forge = nil
		m = New(w.Tree).mergeAt(c)
		if known := m.withButton(); known.sure || !known.unasked {
			t.Errorf("%v: nobody asked the forge: %+v", err, known)
		}
		m.sure, m.unasked = true, false
		if known := m.withButton(); known.sure == own || known.unasked != own {
			t.Errorf("%v: nobody asked the forge about the merge: %+v", err, known)
		}

		// What an agent or a verifier delivered, another one may read, and what others did not.
		w = newWorld()
		b = w.brief("1", nil)
		w.landing(b, verifier, eve, err)
		s = New(w.Tree).subject(b)
		s.unsettled = []Unsettled{{Check: "1", Brought: true}}
		if s.readByAnother(); s.agentsRead == own {
			t.Errorf("%v: another agent may read it: %t", err, s.agentsRead)
		}

		w, b, _ = rewritten()
		w.landing(b, builder, eve, err)
		if got := New(w.Tree).subject(b).another("eve"); got == own {
			t.Errorf("%v: they may be the other reader: %t", err, got)
		}
	}
}

// A page that a merge moved was brought in by whoever brought it in before.
func TestAPageThatAMergeMoved(t *testing.T) {
	const old, now = "docs/streams/x/brief-01.md", "docs/streams/x/done/brief-01-new.md"
	w := newWorld()
	first := w.push(ada, old)
	m := w.push(mallory)
	m.Parents, m.Net = append(m.Parents, "side"), []string{old, now}
	w.RemadeBy(func(string) (sides, own []string, err error) { return nil, m.Net, errors.New("own") })
	g := New(w.Tree)
	if got := g.origin(g.readPages(), now); got != first {
		t.Errorf("%+v", got)
	}

	// A page that a branch still holds came in with the merge that landed it, not with a commit that never did.
	w = newWorld()
	w.push(writer)
	open := &tree.Commit{Hash: "open", Author: mallory, Files: []string{old}, Parents: []string{w.Git.Head}}
	w.Git.ByHash["open"], w.Git.Commits = open, append(w.Git.Commits, open)
	m = w.push(ada)
	m.Parents, m.Net = append(m.Parents, "side"), []string{old}
	w.RemadeBy(func(string) (sides, own []string, err error) { return nil, m.Net, errors.New("own") })
	g = New(w.Tree)
	if got := g.origin(g.readPages(), old); got != m {
		t.Errorf("%+v", got)
	}

	// Of two merges of one landing that both wrote it, nobody can tell which brought it in.
	inner := &tree.Commit{Hash: "inner", Author: mallory, Parents: []string{m.Parents[0], "side"}}
	w.Git.ByHash["inner"], w.Git.Commits, m.Parents[1] = inner, append(w.Git.Commits, inner), "inner"
	g = New(w.Tree)
	if got := g.origin(g.readPages(), old); got != nil {
		t.Errorf("%+v", got)
	}
}

// Where the branch brought in nothing that anybody wrote, the delivery is of whoever made the landing. They are
// its author wherever one is asked for, and who is not known stays unknown for everybody.
func TestALandingWithoutAnotherAuthor(t *testing.T) {
	wrote := errors.New("the merge holds something of its own")
	nobody := fact.Actor{Login: "a@b", Kind: "unknown"}
	for name, c := range map[string]struct {
		by   fact.Actor
		own  error // of the landing
		want fact.Actor
		is   fact.Result // whether ada wrote it
	}{
		"a known account":           {ada, wrote, ada, fact.Pass},
		"another one":               {mallory, wrote, mallory, fact.Unknown},
		"nobody the forge names":    {nobody, wrote, nobody, fact.Unknown},
		"it cannot be made again":   {nobody, errors.New("an object is missing"), nobody, fact.Unknown},
		"nothing says who wrote it": {ada, nil, fact.Actor{}, fact.Unknown},
	} {
		w := newWorld()
		b := w.brief("1", nil)
		start := w.Git.Head
		main := w.push(writer, "docs/x.md")
		m := w.push(c.by)
		inner := &tree.Commit{Hash: "inner", Parents: []string{start, main.Hash}, Author: nobody}
		w.Git.ByHash["inner"], w.Git.Commits = inner, append(w.Git.Commits, inner)
		m.Parents, m.Net, m.Code, m.Briefs = append(m.Parents, "inner"), []string{"app/x.go"}, true, []fact.ID{b.ID}
		w.Git.Delivered[b.ID] = []*tree.Commit{m}
		w.RemadeBy(func(sha string) (sides, own []string, _ error) {
			if sha == m.Hash && c.own != nil {
				return nil, m.Net, c.own
			}
			return w.made(sha)
		})
		w.Forge = nil

		events, _ := Reconcile(w.Tree, writer)
		if len(events) == 0 || events[0].Delivery == nil || events[0].Delivery.Merge != m.Hash || events[0].Delivery.Author != c.want {
			t.Errorf("%s: %+v", name, events)
			continue
		}
		at := New(w.Tree).mergeAt(m)
		if got := at.by(ada, false); got != c.is {
			t.Errorf("%s: ada wrote it: %v, want %v", name, got, c.is)
		}
		if got := at.by(mallory, true); (got == fact.Fail) != (c.want == ada || c.want == nobody) {
			t.Errorf("%s: mallory wrote it, by those who are named: %v", name, got)
		}
	}
}

// Whether a merge on the branch wrote anything can look different to who reads the landing next. So the record
// names whoever made an ordinary commit, if there is one, and that name holds for every reader.
func TestTheRecordHoldsForEveryReader(t *testing.T) {
	nobody := fact.Actor{Login: "a@b", Kind: "unknown"}
	for _, by := range []fact.Actor{nobody, mallory} {
		w := newWorld()
		b := w.brief("1", nil)
		start := w.Git.Head
		main := w.push(writer, "docs/x.md")
		m := w.push(ada)
		work := &tree.Commit{Hash: "work", Parents: []string{start}, Author: builder, Files: []string{"app/x.go"}, Code: true, Briefs: []fact.ID{b.ID}}
		inner := &tree.Commit{Hash: "inner", Parents: []string{"work", main.Hash}, Author: by}
		w.Git.ByHash["work"], w.Git.ByHash["inner"], w.Git.Commits = work, inner, append(w.Git.Commits, inner, work)
		m.Parents, m.Net = append(m.Parents, "inner"), []string{"app/x.go"}
		w.Git.Delivered[b.ID] = []*tree.Commit{m}
		w.Forge = nil
		see := w.made
		w.RemadeBy(func(sha string) (sides, own []string, err error) { return nil, nil, errors.New("an object is missing") })
		events, _ := Reconcile(w.Tree, writer)
		if len(events) == 0 || events[0].Delivery == nil || events[0].Delivery.Author != builder {
			t.Errorf("%+v: %+v", by, events)
			continue
		}
		w.RemadeBy(see)
		s := New(w.Tree).subject(b)
		if why := s.byAuthor(s.mergeAt(m), events[0].Delivery); why != nil {
			t.Errorf("%+v: %+v", by, why)
		}
	}
}
