package gate

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// written is a world with one brief of ada's that the builder delivered, and a second brief that was
// verified by others, so that the history knows more than one account.
func writtenBy(author fact.Actor) (*world, *tree.Brief) {
	w := newWorld()
	w.Config.Humans["mallory"] = mallory
	other := w.brief("02", nil)
	w.push(writer, other.Path)
	w.deliver(other, builder)
	w.pass(other)
	w.state(other, fact.Implemented)
	w.state(other, fact.Verified)
	b := w.brief("01", func(b *tree.Brief) { b.Checks = append(b.Checks, testCheck("2")) })
	w.push(author, b.Path)
	w.deliver(b, builder)
	w.state(b, fact.Implemented)
	return w, b
}

// ran records a run of the given checks.
func (w *world) ran(b *tree.Brief, by fact.Actor, checks ...string) {
	e := w.result(b, fact.Pass, w.Git.Head)
	e.By = by
	all := e.Run.Checks
	e.Run.Checks = nil
	for _, r := range all {
		if strings.Contains(strings.Join(checks, " "), r.ID) {
			e.Run.Checks = append(e.Run.Checks, r)
		}
	}
	w.add(b, e, by)
}

func TestAnAuthorIsNotTheOnlyVerifier(t *testing.T) {
	for name, c := range map[string]struct {
		author fact.Actor
		do     func(*world, *tree.Brief)
		code   string // "" passes
	}{
		"the author alone":          {ada, func(w *world, b *tree.Brief) { w.ran(b, ada, "1", "2") }, "own-brief"},
		"an app that wrote it":      {verifier, func(w *world, b *tree.Brief) { w.ran(b, verifier, "1", "2") }, "own-brief"},
		"in two runs":               {ada, func(w *world, b *tree.Brief) { w.ran(b, ada, "1"); w.ran(b, ada, "2") }, "own-brief"},
		"somebody else":             {ada, func(w *world, b *tree.Brief) { w.ran(b, verifier, "1", "2") }, ""},
		"somebody else ran one":     {ada, func(w *world, b *tree.Brief) { w.ran(b, ada, "1"); w.ran(b, verifier, "2") }, ""},
		"an address without number": {fact.Actor{}, func(w *world, b *tree.Brief) { w.ran(b, ada, "1", "2") }, ""},
		"a later edit by another": {ada, func(w *world, b *tree.Brief) {
			w.push(mallory, b.Path)
			w.ran(b, ada, "1", "2")
		}, "own-brief"},
		"the author edits it later": {mallory, func(w *world, b *tree.Brief) {
			w.push(ada, b.Path)
			w.ran(b, ada, "1", "2")
		}, ""},
		"the page was moved by another": {ada, func(w *world, b *tree.Brief) {
			w.push(mallory, b.Path, "docs/streams/x/done/brief-01-new.md")
			b.Path = "docs/streams/x/done/brief-01-new.md"
			w.ran(b, ada, "1", "2")
		}, "own-brief"},
		"the verifier moved the page": {ada, func(w *world, b *tree.Brief) {
			w.push(verifier, b.Path, "docs/streams/x/done/brief-01-new.md")
			b.Path = "docs/streams/x/done/brief-01-new.md"
			w.ran(b, verifier, "1", "2")
		}, ""},
		"the only one so far": {ada, func(w *world, b *tree.Brief) {
			for _, o := range w.Streams[0].Briefs {
				if o != b {
					o.State.Status, o.Events = fact.Implemented, nil
				}
			}
			w.ran(b, ada, "1", "2")
			w.state(b, fact.Verified)
		}, ""},
		"a history that is cut off": {ada, func(w *world, b *tree.Brief) { w.ran(b, ada, "1", "2"); w.Git.Shallow = true }, ""},
	} {
		w, b := writtenBy(c.author)
		c.do(w, b)
		v := Decide(w.Tree, b.ID, fact.Verified)
		if got := has(v.Reasons, "own-brief"); got != (c.code != "") {
			t.Errorf("%s: %s %v", name, v.Result, v.Reasons)
		} else if c.code == "" && v.Result != fact.Pass && !w.Git.Shallow {
			t.Errorf("%s: %v", name, v.Reasons)
		}
	}
}

func TestAPersonAcceptsTheAuthorsOwnRuns(t *testing.T) {
	line := func(w *world, b *tree.Brief) string {
		for _, r := range Decide(w.Tree, b.ID, fact.Verified).Reasons {
			if _, rest, ok := strings.Cut(r.Detail, "comment \""); ok && r.Code == "own-brief" {
				rest, _, _ = strings.Cut(rest, "\"")
				return rest
			}
		}
		t.Fatal("the refusal prints no line")
		return ""
	}
	for name, c := range map[string]struct {
		do   func(w *world, b *tree.Brief, line string)
		pass bool
	}{
		"another person": {func(w *world, b *tree.Brief, line string) { w.say(b, mallory, line) }, true},
		"the author":     {func(w *world, b *tree.Brief, line string) { w.say(b, ada, line) }, false},
		"an app":         {func(w *world, b *tree.Brief, line string) { w.say(b, reviewer, line) }, false},
		"a stranger": {func(w *world, b *tree.Brief, line string) {
			w.say(b, fact.Actor{Login: "eve-login", UID: 99, Kind: "human"}, line)
		}, false},
		"no digest":              {func(w *world, b *tree.Brief, _ string) { w.say(b, mallory, "approve x/01 own-brief") }, false},
		"the delivery alone":     {func(w *world, b *tree.Brief, _ string) { w.say(b, mallory, "approve x/01 delivery") }, false},
		"a condition":            {func(w *world, b *tree.Brief, line string) { w.say(b, mallory, line+" if it is fine") }, false},
		"another run after it":   {func(w *world, b *tree.Brief, line string) { w.say(b, mallory, line); w.ran(b, ada, "1") }, false},
		"another revision":       {func(w *world, b *tree.Brief, line string) { w.say(b, mallory, line); b.Revision = 2 }, false},
		"taken back by the same": {func(w *world, b *tree.Brief, line string) { w.say(b, mallory, line); w.say(b, mallory, "reject x/01") }, false},
		"on the pull request with it": {func(w *world, b *tree.Brief, line string) {
			for _, pr := range w.Forge.PRs {
				if pr.Briefs[0] == b.ID {
					pr.Comments.Add(tree.Comment{ID: 5000, Author: mallory, Body: line, At: w.at(w.n)})
				}
			}
		}, true},
	} {
		w, b := writtenBy(ada)
		w.say(b, reviewer, "an issue to talk on")
		w.ran(b, ada, "1", "2")
		c.do(w, b, line(w, b))
		if v := Decide(w.Tree, b.ID, fact.Verified); (v.Result == fact.Pass) != c.pass {
			t.Errorf("%s: %s %v", name, v.Result, v.Reasons)
		}
	}
	w, b := writtenBy(ada)
	w.ran(b, ada, "1", "2")
	w.Forge = nil
	if v := Decide(w.Tree, b.ID, fact.Verified); has(v.Reasons, "own-brief") || !has(v.Reasons, "forge-unread") {
		t.Errorf("without the forge nobody knows whether a person accepted it: %v", v.Reasons)
	}
}

// What cannot be told is said, once for all of them.
func TestVerifiedByWhomIsSaid(t *testing.T) {
	w, b := writtenBy(fact.Actor{})
	w.ran(b, verifier, "1", "2")
	if fs := Unplaced(w.Tree); len(fs) != 0 {
		t.Errorf("before it is verified: %v", fs)
	}
	w.state(b, fact.Verified)
	fs := Unplaced(w.Tree)
	if len(fs) != 1 || fs[0].Sev != tree.Notice || !strings.Contains(fs[0].Msg, "x/01") || strings.Contains(fs[0].Msg, "x/02") {
		t.Errorf("got %v", fs)
	}
}
