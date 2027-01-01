package gate

import (
	"strconv"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// A merge from before the conversion may be tied to its brief by nothing but its title, or by the text
// of its pull request. The normal read asks who made its commits, so that a verifier who wrote none of
// them counts, and one who did, or may have, does not.
func TestWhoWroteAMergeThatOnlyItsTitleNames(t *testing.T) {
	for name, c := range map[string]struct {
		body   string // of the pull request, where the title says nothing
		author fact.Actor
		opener fact.Actor
		lost   bool
		code   string
	}{
		"somebody else's":           {author: builder},
		"named in the text":         {body: "Brief: x/01", author: builder},
		"the verifier's":            {author: verifier, code: "own-work"},
		"opened by the verifier":    {author: builder, opener: verifier, code: "own-work"},
		"by nobody the forge knows": {author: fact.Actor{Login: "who-login", Kind: "human"}, code: "actor-unknown"},
		"the forge does not answer": {author: builder, lost: true, code: "actor-unknown"},
	} {
		t.Run(name, func(t *testing.T) {
			w, r := newWorld(), newRecorded()
			b := w.brief("01", func(b *tree.Brief) { b.Files = []string{"app/"} })
			m := w.push(c.author, "app/main.go")
			if m.PR = 30; c.body == "" {
				m.Title = b.ID
			}
			listed := r.merged(m, c.body)
			r.lists["changes"] = `"incomplete":true,"changes":[` + listed + `]`
			w.Git.Converted = w.push(ada, "docs/streams/x/README.md")
			first := w.deliver(b, builder)
			r.merged(first, "Brief: x/01")
			w.pass(b)
			r.opener = c.opener
			if c.lost {
				r.down = "commit"
			}
			w.ask(r)
			s := New(w.Tree).subject(b)
			if len(s.work()) != 2 {
				t.Fatalf("%d merges", len(s.work()))
			}
			v := Decide(w.Tree, b.ID, fact.Verified)
			if (v.Result == fact.Pass) != (c.code == "") {
				t.Errorf("%s (%s), want %q", v.Result, codes(v.Reasons), c.code)
			}
			t.Log(codes(v.Reasons))
		})
	}
}

// The normal read asks who changed the checks after the work, so that another agent can approve that.
func TestWhoChangedTheChecksIsRead(t *testing.T) {
	for name, c := range map[string]struct {
		opener fact.Actor
		code   string
	}{"somebody else": {builder, ""}, "the one who approves": {reviewer, "own-approval"}} {
		w, r := newWorld(), newRecorded()
		b := w.brief("1", nil)
		b.DecisionIssue = 7
		first := w.deliver(b, builder)
		r.merged(first, "Brief: x/1")
		was := []fact.Check{testCheck("1")}
		b.Checks[0].Run = "go test ./more"
		since := w.push(builder, b.Path)
		since.PR = 31
		r.opener = c.opener
		r.lists["changes"] = `"incomplete":true,"changes":[` + r.merged(since, "a better check") + `]`
		w.AroundBy(func(_ *tree.Brief, at *tree.Commit) ([]fact.Check, []fact.Check, error) {
			if at == since {
				return was, b.Checks, nil
			}
			return was, was, nil
		})
		w.fold()
		w.pass(b)
		r.issue(7, "<!-- decision-gate: x/1 -->", comment(1, reviewer, w.at(w.n+1), checksRead(b)))
		w.ask(r)
		if v := Decide(w.Tree, b.ID, fact.Verified); (v.Result == fact.Pass) != (c.code == "") || c.code != "" && !has(v.Reasons, c.code) {
			t.Errorf("%s: %s (%s)", name, v.Result, codes(v.Reasons))
		}
	}
}

// Whoever wrote a part of a squash made the change, whoever opened it, and so did a co-author. Where a
// page is not found as it was at the delivery, only a person's word counts.
func TestWhoNoAgentMayBe(t *testing.T) {
	one, two := testCheck("1"), testCheck("2")
	for name, c := range map[string]struct {
		after, now []fact.Check
		do         func(w *world, edit *tree.Commit)
		agent      bool
	}{
		"nothing in the way": {[]fact.Check{one}, []fact.Check{one, two}, func(*world, *tree.Commit) {}, true},
		"it wrote a part": {[]fact.Check{one}, []fact.Check{one, two}, func(w *world, c *tree.Commit) {
			c.PR = 70
			w.squashed(c, desk, editor, reviewer)
		}, false},
		"it is a co-author": {[]fact.Check{one}, []fact.Check{one, two}, func(_ *world, c *tree.Commit) {
			c.Trailers = map[string][]string{"co-authored-by": {"A <a@example.org>", "R <" + strconv.FormatInt(reviewer.UID, 10) + "+reviewer[bot]@users.noreply.github.com>"}}
		}, false},
		"somebody else is": {[]fact.Check{one}, []fact.Check{one, two}, func(_ *world, c *tree.Commit) {
			c.Trailers = map[string][]string{"co-authored-by": {"A <a@example.org>"}}
		}, true},
		"the parts were not read": {[]fact.Check{one}, []fact.Check{one, two}, func(w *world, c *tree.Commit) {
			c.PR = 70
			w.squashed(c, desk)
			w.Forge.Commits[c.Hash].Parts = tree.List[tree.Signed]{}
		}, false},
		"the page is not found": {nil, []fact.Check{one}, func(*world, *tree.Commit) {}, false},
	} {
		for by, want := range map[fact.Actor]bool{reviewer: c.agent, ada: true} {
			w, b, _ := told(builder, []fact.Check{one}, c.after, c.now, nil)
			c.do(w, w.Git.Touched[b.Path])
			w.say(b, by, checksRead(b))
			if v := Decide(w.Tree, b.ID, fact.Verified); (v.Result == fact.Pass) != want {
				t.Errorf("%s, approved by %s: %s (%s)", name, by.Login, v.Result, codes(v.Reasons))
			}
		}
	}
}

// Checks that a delivery brought stay its own when another agent writes them down again: nobody who
// delivered the work approves them, and no agent does.
func TestChecksLaidDownAnew(t *testing.T) {
	bea := fact.Actor{Login: "bea-login", UID: 21, Kind: "human"}
	one, two := testCheck("1"), testCheck("1")
	two.Run += " -count=1"
	for _, guarded := range []bool{true, false} {
		for by, code := range map[fact.Actor]string{ada: "own-approval", reviewer: "changed-since", bea: ""} {
			w, b, _ := told(ada, nil, []fact.Check{one}, []fact.Check{two}, func(b *tree.Brief) {
				if guarded {
					b.Gate = "human"
				}
			})
			w.Config.Humans["bea"] = bea
			w.say(b, by, checksRead(b))
			if why := New(w.Tree).subject(b).fitted(b.Checks[0], ""); codes(why) != code {
				t.Errorf("guarded %v, approved by %s: %q, want %q", guarded, by.Login, codes(why), code)
			}
		}
	}
}
