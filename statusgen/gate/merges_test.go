package gate

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// A merge inside a delivery that names no account counts as nobody's work only when git makes the same of
// its two sides and both are accounted for. The yes to a changed check, the verifier's run, the review and
// the security review all follow from that one reading, so each is asked in every case.
func TestAMergeThatWroteNothing(t *testing.T) {
	nobody := fact.Actor{Login: "a@b", Kind: "unknown"}
	// The delivery m has a commit "work" by the builder and "merge", which brought in side.
	type made struct {
		w     *world
		m     *tree.Commit
		merge string
		sides []string // that git finds, when it makes the same merge again
		err   error
	}
	part := func(x *made, sha string, by fact.Actor, inside ...tree.Signed) tree.Signed {
		p := tree.Signed{SHA: sha, Author: by, Changes: tree.Read(tree.Change{Number: x.m.PR, Merge: x.m.Hash, Opener: builder}), Parts: tree.Read(inside...)}
		x.w.Forge.Commits[sha] = &p
		return p
	}
	local := func(x *made, sha string, by fact.Actor, parents ...string) *tree.Commit {
		c := &tree.Commit{Hash: sha, Parents: parents, Author: by, At: x.m.At}
		x.w.Git.ByHash[sha] = c
		x.w.Git.Commits = append(x.w.Git.Commits, c)
		part(x, sha, by)
		return c
	}
	shapes := map[string]func(x *made){
		"a squash": func(x *made) {
			x.w.Forge.Commits[x.m.Hash].Parts = tree.Read(part(x, "work", builder), part(x, "merge", nobody))
		},
		"a merge": func(x *made) {
			base := x.m.Parents[0]
			local(x, "work", builder, base)
			local(x, "merge", nobody, "work", base)
			x.m.Parents = append(x.m.Parents, "merge")
		},
	}
	for name, c := range map[string]struct {
		do   func(x *made)
		want bool
	}{
		"git makes the same":             {func(*made) {}, true},
		"git makes something else":       {func(x *made) { x.err = errors.New("the merge holds something of its own") }, false},
		"git cannot tell":                {func(x *made) { x.err = errors.New("an object is missing") }, false},
		"the repository cannot be asked": {func(x *made) { x.w.RemadeBy(nil) }, false},
		"it has one side":                {func(x *made) { x.sides = x.sides[:1] }, false},
		"it has three":                   {func(x *made) { x.sides = append(x.sides, x.m.Parents[0]) }, false},
		"what came in is nowhere else":   {func(x *made) { x.sides[1] = "a stranger's" }, false},
		"the branch itself is unknown":   {func(x *made) { x.sides[0] = "a stranger's" }, false},
		"what came in landed only later": {func(x *made) { x.sides[1] = x.w.push(ada).Hash }, false},
		"what came in is judged with it": {func(x *made) { x.sides[1] = "work" }, true},
		"the author is known, whatever it holds": {func(x *made) {
			x.err = errors.New("the merge holds something of its own")
			relabel(x.w, x.merge, builder)
		}, true},
	} {
		for shape, build := range shapes {
			for what, asks := range readers() {
				t.Run(name+"/"+shape+"/"+what, func(t *testing.T) {
					w := newWorld()
					before := w.push(ada)
					b := w.brief("1", asks.brief)
					x := &made{w: w, m: w.deliver(b, builder), merge: "merge"}
					x.sides = []string{"work", before.Hash}
					build(x)
					w.RemadeBy(func(sha string) (sides, own []string, err error) {
						if sha != x.merge {
							return w.made(sha)
						}
						return x.sides, nil, x.err
					})
					c.do(x)
					if got, says := asks.proven(w, b); got != c.want {
						t.Errorf("proven %t: %s", got, says)
					}
				})
			}
		}
	}

	// Beside work that names nobody a merge settles nothing, and git need not make it again.
	for shape, build := range shapes {
		var asked []string
		w := newWorld()
		b := w.brief("1", nil)
		x := &made{w: w, m: w.deliver(b, builder), merge: "merge"}
		build(x)
		relabel(w, "work", nobody)
		w.RemadeBy(func(sha string) (sides, own []string, err error) {
			asked = append(asked, sha)
			if sha == "work" {
				return nil, nil, errors.New("it is no merge")
			}
			return []string{"work", x.m.Parents[0]}, nil, nil
		})
		if m := New(w.Tree).mergeAt(x.m); m.sure {
			t.Errorf("%s: whose work it is stays open: %+v", shape, m)
		}
		// The history here says that "work" is no merge; what the forge lists does not.
		if want := map[string][]string{"a merge": {"merge", x.m.Hash}, "a squash": {"work"}}[shape]; slices.ContainsFunc(asked, func(sha string) bool { return !slices.Contains(want, sha) }) {
			t.Errorf("%s: git was asked about %v", shape, asked)
		}
	}

	// What the forge lists inside a real merge is not looked at there, so it settles no side.
	{
		w := newWorld()
		b := w.brief("1", nil)
		x := &made{w: w, m: w.deliver(b, builder), merge: "merge"}
		shapes["a merge"](x)
		sides := []string{"work", "listed"}
		w.RemadeBy(func(string) ([]string, []string, error) { return sides, nil, nil })
		w.Forge.Commits[x.m.Hash].Parts = tree.Read(part(x, "listed", mallory))
		if m := New(w.Tree).mergeAt(x.m); m.sure {
			t.Errorf("nobody counted who wrote one side: %+v", m)
		}
		sides[1] = x.m.Parents[0]
		if m := New(w.Tree).mergeAt(x.m); !m.sure {
			t.Errorf("both sides are known: %+v", m)
		}
	}

	// A history that is cut off does not say whether a side is in it.
	{
		w := newWorld()
		b := w.brief("1", nil)
		x := &made{w: w, m: w.deliver(b, builder), merge: "merge"}
		shapes["a squash"](x)
		for side, want := range map[string]bool{x.m.Parents[0]: true, "older": false} {
			w.Git.Shallow = true
			w.RemadeBy(func(string) ([]string, []string, error) { return []string{"work", side}, nil, nil })
			if m := New(w.Tree).mergeAt(x.m); m.sure != want {
				t.Errorf("%s: %+v", side, m)
			}
		}
	}

	// A part may be the squash of a pull request into the branch: what was merged there is judged too.
	w := newWorld()
	b := w.brief("1", nil)
	x := &made{w: w, m: w.deliver(b, builder)}
	inner := part(x, "inner", builder)
	squash := part(x, "squash", builder, inner)
	w.Forge.Commits["squash"].Changes = tree.Read(tree.Change{Number: 77, Merge: "squash", Opener: builder})
	w.Forge.Commits[x.m.Hash].Parts = tree.Read(squash, part(x, "merge", nobody))
	w.RemadeBy(func(string) ([]string, []string, error) { return []string{"squash", "inner"}, nil, nil })
	for _, unread := range []func(){
		func() { w.Forge.Commits["squash"].Parts = tree.List[tree.Signed]{} },
		func() { w.Forge.Commits["squash"].Changes = tree.List[tree.Change]{} },
		func() { // inner is no part of the delivery then
			w.Forge.Commits["squash"].Changes = tree.Read(tree.Change{Number: x.m.PR, Merge: x.m.Hash, Opener: builder})
		},
		func() { delete(w.Forge.Commits, "squash") },
	} {
		w.Forge.Commits["squash"] = &tree.Signed{SHA: "squash", Author: builder, Parts: tree.Read(inner), Changes: tree.Read(tree.Change{Number: 77, Merge: "squash", Opener: builder})}
		if m := New(w.Tree).mergeAt(x.m); !m.sure {
			t.Errorf("both sides are judged with it: %+v", m)
		}
		unread()
		if m := New(w.Tree).mergeAt(x.m); m.sure {
			t.Errorf("nobody read what the inner squash was made from: %+v", m)
		}
	}
}

// relabel gives a commit of the delivery another author, wherever it is named.
func relabel(w *world, sha string, by fact.Actor) {
	if c := w.Git.ByHash[sha]; c != nil {
		c.Author = by
	}
	for _, s := range w.Forge.Commits {
		parts, _ := s.Parts.All()
		out := tree.Read[tree.Signed]()
		for _, p := range parts {
			if p.SHA == sha {
				p.Author = by
			}
			out.Add(p)
		}
		s.Parts = out
	}
}

// readers are those who ask whether somebody did not write the work.
func readers() map[string]struct {
	brief  func(*tree.Brief)
	proven func(*world, *tree.Brief) (bool, string)
} {
	type reader = struct {
		brief  func(*tree.Brief)
		proven func(*world, *tree.Brief) (bool, string)
	}
	without := func(w *world, b *tree.Brief, to fact.Status, words string) (bool, string) {
		rs := Decide(w.Tree, b.ID, to).Reasons
		var says []string
		for _, r := range rs {
			says = append(says, r.Code+": "+r.Detail)
		}
		all := strings.Join(says, "\n")
		return !strings.Contains(all, words), all
	}
	return map[string]reader{
		"the yes to a changed check": {nil, func(w *world, b *tree.Brief) (bool, string) {
			w.add(b, reworded("1"), builder)
			approveNow(w, b, ada)
			got, says := without(w, b, fact.Verified, "approver did not write the delivery")
			return got && !strings.Contains(says, "needs-second"), says
		}},
		"the verifier's run": {nil, func(w *world, b *tree.Brief) (bool, string) {
			w.pass(b)
			return without(w, b, fact.Verified, "runner did not write the delivery")
		}},
		"the review": {nil, func(w *world, b *tree.Brief) (bool, string) {
			w.review(b, reviewer)
			return without(w, b, fact.Done, "review-unproven")
		}},
		"the security review": {guardedBrief, func(w *world, b *tree.Brief) (bool, string) {
			w.say(b, reviewer, "approve x/1 security")
			w.state(b, fact.Done)
			fs := SecurityReviews(w.Tree)
			if len(fs) == 0 {
				return true, ""
			}
			return false, fs[0].Msg
		}},
	}
}

// In a change that has not landed a merge counts by the same rule. One that wrote something is work of
// whoever made it, on the files that are its own.
func TestAMergeInAChange(t *testing.T) {
	nobody := fact.Actor{Login: "a@b", Kind: "unknown"}
	wrote := errors.New("the merge holds something of its own")
	type merged struct {
		by    fact.Actor
		own   []string
		err   error
		sides func(w *world, m *tree.Commit) []string // nil: its parents
	}
	// change is a branch in which the builder worked and by made a merge.
	change := func(c merged) (*world, *tree.Brief, *tree.Commit) {
		w := newWorld()
		b := w.brief("1", nil)
		before := w.push(ada)
		w = w.branch()
		b = w.ByID[b.ID]
		w.push(builder, "app/main.go")
		m := w.push(c.by)
		m.Parents = append(m.Parents, before.Hash)
		w.RemadeBy(func(sha string) (sides, own []string, err error) {
			sides = m.Parents
			if c.sides != nil {
				sides = c.sides(w, m)
			}
			return sides, c.own, c.err
		})
		return w, b, m
	}
	for name, c := range map[string]struct {
		merged
		counts, sure bool
	}{
		"it wrote nothing":                {merged{by: reviewer}, false, true},
		"and names nobody":                {merged{by: nobody}, false, true},
		"it wrote something":              {merged{by: reviewer, own: []string{"app/x.go"}, err: wrote}, true, true},
		"and nobody knows who":            {merged{by: nobody, own: []string{"app/x.go"}, err: wrote}, true, false},
		"nobody could tell":               {merged{by: reviewer, err: wrote}, true, true},
		"nor who made it":                 {merged{by: nobody, err: wrote}, true, false},
		"one side is not in the history":  {merged{by: reviewer, sides: func(_ *world, m *tree.Commit) []string { return []string{m.Parents[0], "other"} }}, true, true},
		"nor the other":                   {merged{by: reviewer, sides: func(_ *world, m *tree.Commit) []string { return []string{"other", m.Parents[1]} }}, true, true},
		"git gives one side":              {merged{by: reviewer, sides: func(_ *world, m *tree.Commit) []string { return m.Parents[:1] }}, true, true},
		"it changed no file and wrote it": {merged{by: reviewer, own: []string{}, err: wrote}, true, true},
	} {
		w, _, m := change(c.merged)
		here := New(w.Tree).thisChange()
		if got := slices.Contains(here.authors, c.by); got != c.counts || here.sure != c.sure || here.commit != m {
			t.Errorf("%s: counts %t, sure %t: %+v", name, got, here.sure, here)
		}
	}

	// Its own files are work, and only those.
	for name, c := range map[string]struct {
		own        []string
		err        error
		work, page bool
	}{
		"nothing":             {nil, nil, false, false},
		"a file of the work":  {[]string{"app/x.go"}, wrote, true, false},
		"a page":              {[]string{"docs/streams/x/brief-1.md"}, wrote, false, true},
		"no file":             {[]string{}, wrote, false, false},
		"that cannot be read": {nil, wrote, true, true},
	} {
		w := newWorld()
		b := w.brief("1", nil)
		before := w.push(ada)
		w = w.branch()
		m := w.push(reviewer)
		m.Parents, m.Briefs = append(m.Parents, before.Hash), []fact.ID{b.ID}
		w.RemadeBy(func(string) (sides, own []string, err error) { return m.Parents, c.own, c.err })
		s := New(w.Tree).subject(w.ByID[b.ID])
		if got := s.adds(); got != c.work {
			t.Errorf("%s: it is work: %t", name, got)
		}
		if files := s.commitsHere(); slices.ContainsFunc(files, func(x tree.Work) bool { return x.Touches(s.isPage) }) != c.page {
			t.Errorf("%s: %v", name, files)
		}
		if m.Files != nil || m.Code {
			t.Errorf("%s: the history itself was changed: %+v", name, m)
		}
	}
}

// Every question about the files of a change goes to the files that a merge wrote itself. Where nobody could
// read those, the answer is that it touched the file, and that not all its files are known.
func TestWhoeverAsksForTheFilesOfAMerge(t *testing.T) {
	const page, script, record, work = "docs/streams/x/brief-1.md", "docs/streams/x/verify.d/1.sh", "docs/streams/x/log.md", "app/x.go"
	wrote := errors.New("the merge holds something of its own")
	type is struct{ editor, writer, agents, whole bool }
	for name, c := range map[string]struct {
		own  []string
		want is
	}{
		"another page":     {[]string{"docs/streams/x/README.md"}, is{agents: true, whole: true}},
		"the page":         {[]string{page}, is{editor: true, agents: true, whole: true}},
		"a script":         {[]string{script}, is{editor: true, agents: true, whole: true}},
		"where a run is":   {[]string{record}, is{writer: true, whole: true}},
		"work":             {[]string{work}, is{whole: true}},
		"nobody can tell":  {nil, is{editor: true, writer: true}},
		"it wrote no file": {[]string{}, is{agents: true, whole: true}},
	} {
		one := []fact.Check{testCheck("1")}
		w, b, _ := told(builder, one, one, one, nil)
		w = w.branch()
		w.push(builder, "docs/guide.md", work)
		m := w.push(reviewer)
		m.Parents = append(m.Parents, w.Base.Git.Head)
		w.RemadeBy(func(string) (sides, own []string, err error) { return nil, c.own, wrote })
		s := New(w.Tree).subject(w.ByID[b.ID])

		var got is
		who, _, err := s.checkEditors()
		if err != nil && c.own != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got.editor = err != nil || slices.Contains(who, reviewer) // then nobody's yes counts as another agent's
		by, err := s.writers(&fact.Event{Kind: fact.KRun, Src: record + ":3"})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got.writer = slices.Contains(by, m)
		files, whole := s.changes(*s.thisChange())
		got.whole = whole
		for _, f := range append([]string{work}, c.own...) {
			if !slices.Contains(files, f) {
				t.Errorf("%s: %s is not among the files", name, f)
			}
		}
		// The rest of the change must not answer for the merge here.
		w.commitOf(m.Parents[0]).Files, w.commitOf(m.Parents[0]).Code = nil, false
		got.agents = New(w.Tree).subject(w.ByID[b.ID]).agentsMay([]fact.CheckChange{{Check: "1"}})
		if got != c.want {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
}
