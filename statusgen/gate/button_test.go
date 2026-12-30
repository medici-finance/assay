package gate

import (
	"errors"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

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
				m := w.deliver(b, builder)
				w.Git.ByHash["work"] = &tree.Commit{Hash: "work", Parents: m.Parents[:1:1], Author: builder, At: m.At}
				w.Git.Commits = append(w.Git.Commits, w.Git.ByHash["work"])
				of := tree.Read(tree.Change{Number: m.PR, Merge: m.Hash, Opener: builder})
				w.Forge.Commits["work"] = &tree.Signed{SHA: "work", Author: builder, Changes: of}
				m.Parents, m.Net = append(m.Parents, "work"), []string{}
				m.Author = c.by(self[what])
				w.Forge.Commits[m.Hash] = &tree.Signed{SHA: m.Hash, Author: m.Author, Changes: of, Parts: tree.Read(*w.Forge.Commits["work"])}
				w.RemadeBy(func(sha string) (sides, own []string, err error) {
					if sha != m.Hash {
						return w.made(sha)
					} else if c.err != nil {
						return nil, []string{"app/x.go"}, c.err
					}
					return m.Parents, nil, nil
				})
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
