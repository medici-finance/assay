package gate

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Anybody can commit under the verifier's address. What counts is the account that the forge names.
func TestTheForgeConfirmsTheRunner(t *testing.T) {
	flow := fact.Actor{Login: "web-flow", UID: webFlow, Kind: "human"}
	sign := func(author, committer fact.Actor, verified bool) tree.Signed {
		return tree.Signed{Verified: verified, Author: author, Committer: committer}
	}
	by := func(opener fact.Actor, merge string) tree.List[tree.Change] {
		return tree.Read(tree.Change{Number: 9, Merge: merge, Opener: opener})
	}
	own := sign(verifier, flow, true)
	squash := func(opener fact.Actor, parts ...tree.Signed) func(*world, *tree.Signed) {
		return func(w *world, s *tree.Signed) {
			s.Author, s.Changes, s.Parts = opener, by(opener, s.SHA), tree.Read(parts...)
		}
	}
	for name, c := range map[string]struct {
		code string
		do   func(w *world, s *tree.Signed) // s is what the forge says about the commit with the record
	}{
		"made by the forge for the verifier": {"", func(*world, *tree.Signed) {}},
		"in the verifier's pull request":     {"", func(_ *world, s *tree.Signed) { s.Changes = by(verifier, "merge") }},
		"with the verifier's own key":        {"", func(_ *world, s *tree.Signed) { s.Committer = verifier }},
		"the address typed": {"runner-unconfirmed", func(_ *world, s *tree.Signed) {
			*s = sign(verifier, verifier, false)
			s.Changes = tree.Read[tree.Change]()
		}},
		"typed, in the worker's pull request": {"runner-unconfirmed", func(_ *world, s *tree.Signed) {
			*s = sign(verifier, verifier, false)
			s.Changes = by(builder, "merge")
		}},
		"pushed by the worker to the verifier's": {"runner-unconfirmed", func(_ *world, s *tree.Signed) {
			*s = sign(verifier, verifier, false)
			s.Changes = by(verifier, "merge")
		}},
		"signed with the worker's key, author typed": {"runner-unconfirmed", func(_ *world, s *tree.Signed) { s.Committer = builder }},
		"a revoked or unknown key":                   {"runner-unconfirmed", func(_ *world, s *tree.Signed) { s.Committer, s.Verified = verifier, false }},
		"web-flow by name only":                      {"runner-unconfirmed", func(_ *world, s *tree.Signed) { s.Committer = fact.Actor{Login: "web-flow", UID: 5} }},
		"nobody is linked to the address":            {"runner-unconfirmed", func(_ *world, s *tree.Signed) { s.Author, s.Committer = fact.Actor{}, fact.Actor{} }},
		"by an account without an id":                {"runner-unconfirmed", func(_ *world, s *tree.Signed) { s.Author.UID, s.Committer.UID = 0, 0 }},
		"opened by an account without an id":         {"runner-unconfirmed", func(_ *world, s *tree.Signed) { s.Changes = by(fact.Actor{Login: verifier.Login}, "merge") }},
		"made by the forge for the worker":           {"actor-forged", func(_ *world, s *tree.Signed) { s.Author = builder }},
		"signed, in the worker's pull request":       {"runner-unconfirmed", func(_ *world, s *tree.Signed) { s.Changes = by(builder, "merge") }},
		"in the desk's pull request":                 {"runner-unconfirmed", func(_ *world, s *tree.Signed) { s.Changes = by(writer, "merge") }},
		"pushed by the board writer":                 {"actor-forged", func(_ *world, s *tree.Signed) { s.Author = writer }},
		"squashed, all by the verifier":              {"", squash(verifier, own, own)},
		"squashed, one part by the worker":           {"runner-unconfirmed", squash(verifier, own, sign(builder, builder, false))},
		"squashed, one part made for the worker":     {"runner-unconfirmed", squash(verifier, own, sign(builder, flow, true))},
		"squashed, one part typed":                   {"runner-unconfirmed", squash(verifier, sign(verifier, verifier, false), own)},
		"squashed, nothing in it":                    {"runner-unconfirmed", squash(verifier)},
		"squashed, its parts not read": {"runner-unread", func(_ *world, s *tree.Signed) {
			s.Changes = by(verifier, s.SHA)
		}},
		"not read":         {"runner-unread", func(w *world, s *tree.Signed) { delete(w.Forge.Commits, s.SHA) }},
		"nothing was read": {"actor-unknown", func(w *world, _ *tree.Signed) { w.Forge.Commits = nil }},
		"without a forge":  {"forge-unread", func(w *world, _ *tree.Signed) { w.Forge = nil }},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			b := w.brief("1", nil)
			w.deliver(b, builder)
			w.pass(b)
			c.do(w, w.Forge.Commits[w.Git.Head])
			if c.code == "" {
				allowed(t, w, b.ID, fact.Verified)
			} else {
				refused(t, w, b.ID, fact.Verified, c.code)
			}
		})
	}

	// Where the forge knows no maker, a comment has an author that nobody types either.
	for name, c := range map[string]struct {
		say  fact.Actor
		line string // what follows the brief; "" is the right one
		ok   bool
	}{
		"the runner's own account":        {verifier, "", true},
		"a mapped person":                 {ada, "", true},
		"the worker":                      {builder, "", false},
		"another app":                     {reviewer, "", false},
		"a person nobody mapped":          {mallory, "", false},
		"about another record":            {verifier, "run 0000000000000000000000000000000000000000", false},
		"about none":                      {ada, "run", false},
		"an approval of the whole brief":  {ada, "delivery", false},
		"with a condition attached to it": {ada, "run if", false},
	} {
		t.Run("said by "+name, func(t *testing.T) {
			w := newWorld()
			b := w.brief("1", nil)
			w.deliver(b, builder)
			w.pass(b)
			delete(w.Forge.Commits, w.Git.Head)
			line := c.line
			if line == "" {
				line = "run " + recordDigest(&b.Events[len(b.Events)-1])
			}
			w.say(b, c.say, "approve x/1 "+line)
			if c.ok {
				allowed(t, w, b.ID, fact.Verified)
			} else {
				refused(t, w, b.ID, fact.Verified, "runner-unread")
			}
		})
	}
	w := newWorld()
	b := w.brief("1", nil)
	w.deliver(b, builder)
	w.add(b, w.result(b, fact.Pass, w.Git.Head), verifier)
	delete(w.Forge.Commits, w.Git.Head)
	w.say(b, builder, "approve x/1 run "+recordDigest(&b.Events[len(b.Events)-1]))
	refused(t, w, b.ID, fact.Verified, "runner-unread")

	// The comment is about the whole record; one that says anything else needs another.
	w = newWorld()
	b = w.brief("1", nil)
	w.deliver(b, builder)
	w.pass(b)
	delete(w.Forge.Commits, w.Git.Head)
	run := &b.Events[len(b.Events)-1]
	w.say(b, verifier, "approve x/1 run "+recordDigest(run)+"\nreject x/1 run "+recordDigest(run))
	refused(t, w, b.ID, fact.Verified, "runner-unread")
	w.say(b, ada, "approve x/1 run "+recordDigest(run))
	allowed(t, w, b.ID, fact.Verified)
	run.Run.Checks[0].Output = "sha256:1"
	refused(t, w, b.ID, fact.Verified, "runner-unread")

	// Two agents behind one app are one account.
	w = newWorld()
	b = w.brief("1", nil)
	w.deliver(b, verifier)
	w.pass(b)
	refused(t, w, b.ID, fact.Verified, "own-work")

	// A record that a later commit rewrites is another record, by whoever wrote that one.
	w = newWorld()
	b = w.brief("1", nil)
	w.deliver(b, builder)
	w.pass(b)
	e := &b.Events[len(b.Events)-1]
	w.push(verifier, "docs/streams/x/records/1/99-run.json")
	*w.Forge.Commits[w.Git.Head] = sign(verifier, verifier, false)
	w.Forge.Commits[w.Git.Head].Changes = by(verifier, "merge")
	e.Src = "docs/streams/x/records/1/99-run.json"
	e.Blob = written(e.Src).Blob
	refused(t, w, b.ID, fact.Verified, "runner-unconfirmed")
}

// Who weakens a check under a borrowed address cannot approve that with his own account.
func TestABorrowedAddressApprovesNothing(t *testing.T) {
	for name, c := range map[string]struct {
		opener fact.Actor
		say    fact.Actor
		code   string
	}{
		"its opener approves":  {builder, builder, "own-approval"},
		"nobody is behind it":  {fact.Actor{}, reviewer, "actor-unknown"},
		"somebody else agrees": {builder, reviewer, ""},
	} {
		for what, do := range map[string]func(w *world, b *tree.Brief) string{
			"check": func(w *world, b *tree.Brief) string {
				old := b.Checks[0].Hash()
				b.Checks = []fact.Check{b.Checks[0]}
				b.Checks[0].Run = "true"
				w.push(verifier, b.Path)
				w.add(b, fact.Event{Kind: fact.KCheckChange, By: verifier, Change: &fact.CheckChange{Check: "1", Old: old, New: b.Checks[0].Hash()}}, verifier)
				return "approve x/1 check-change " + ChecksDigest(b.Checks)
			},
			"link": func(w *world, b *tree.Brief) string {
				b.Design = ""
				w.push(verifier, b.Path)
				return "approve x/1 relink " + fact.Digest([3]string{"", "", "7"})
			},
		} {
			t.Run(what+", "+name, func(t *testing.T) {
				w := newWorld()
				b := w.brief("1", func(b *tree.Brief) { b.Design, b.DecisionIssue = "DR-1", 7 })
				w.say(b, ada, "hello")
				w = w.branch()
				b = w.ByID["x/1"]
				line := do(w, b)
				for _, x := range w.Git.Commits {
					if s := w.Forge.Commits[x.Hash]; x.Author.UID == verifier.UID {
						s.Verified, s.Committer = false, verifier
						s.Changes = tree.Read(tree.Change{Number: 9, Opener: c.opener})
					}
				}
				w.say(b, c.say, line)
				w.fold()
				if c.code == "" {
					clean(t, w)
				} else {
					stopped(t, w, c.code)
				}
			})
		}
	}
}

// TestWhatTheForgeSigns holds what GitHub answered on 2026-12-25 for commits made through its API
// with a person's token; an app's was not measured. It shows the account of a typed address like any other; what it did not
// make by itself it leaves unsigned.
func TestWhatTheForgeSigns(t *testing.T) {
	const caller, typed = int64(1), int64(2)
	for _, c := range []struct {
		way, typed        string
		verified          bool
		author, committer int64
		maker             int64
	}{
		{"graphql", "none", true, caller, webFlow, caller},
		{"contents", "none", false, caller, caller, 0},
		{"contents", "author", false, typed, caller, 0},
		{"contents", "committer", false, typed, typed, 0},
		{"contents", "both", false, typed, typed, 0},
		{"git", "none", false, caller, caller, 0},
		{"git", "author", false, typed, typed, 0},
		{"git", "committer", false, caller, typed, 0},
		{"git", "both", false, typed, typed, 0},
	} {
		s := &tree.Signed{Verified: c.verified, Author: fact.Actor{UID: c.author}, Committer: fact.Actor{UID: c.committer}}
		if who, ok := maker(s); ok != (c.maker != 0) || ok && who.UID != c.maker {
			t.Errorf("%s, typed %s: made by %d (%v), want %d", c.way, c.typed, who.UID, ok, c.maker)
		}
	}
}

// TestAnOrderIsForOneRun: a run in a pod is taken over once, and copies of it that land later count for nothing.
func TestAnOrderIsForOneRun(t *testing.T) {
	setup := func() (*world, *tree.Brief, *tree.Brief) {
		w := newWorld()
		a, b := w.brief("1", nil), w.brief("2", nil)
		w.deliver(a, builder)
		w.deliver(b, builder)
		return w, a, b
	}
	take := func(w *world, b *tree.Brief, order, at string) {
		e := w.result(b, fact.Pass, at)
		e.Run.Order = order
		w.add(b, e, verifier)
	}
	w, a, b := setup()
	at := w.Git.Head
	take(w, a, "one", at)
	take(w, b, "one", at)
	allowed(t, w, a.ID, fact.Verified)
	refused(t, w, b.ID, fact.Verified, "order-spent")
	take(w, b, "two", at)
	allowed(t, w, b.ID, fact.Verified)

	// A change brings the copy, and a change brings two.
	w, a, b = setup()
	at = w.Git.Head
	take(w, a, "one", at)
	w = w.branch()
	take(w, w.ByID[b.ID], "one", at)
	allowed(t, w, a.ID, fact.Verified)
	refused(t, w, b.ID, fact.Verified, "order-spent")
	w, a, b = setup()
	at = w.Git.Head
	w = w.branch()
	take(w, w.ByID[a.ID], "one", at)
	take(w, w.ByID[b.ID], "one", at)
	refused(t, w, a.ID, fact.Verified, "order-spent")
	refused(t, w, b.ID, fact.Verified, "order-spent")

	// Where the first record landed cannot be read.
	w, a, b = setup()
	at = w.Git.Head
	take(w, a, "one", at)
	take(w, b, "one", at)
	delete(w.Git.Records, written(a.Events[len(a.Events)-1].Src))
	refused(t, w, b.ID, fact.Verified, "order-unplaced")
}

// A no often comes with its reason, and only a whole digest behind it says that it is about one
// record alone.
func TestANoWithAReasonIsAboutAll(t *testing.T) {
	const other = "0123456789abcdef"
	for _, c := range []struct {
		no   string
		runs bool // that the run still counts
	}{
		{"reject x/1 run because it hides a failure", false},
		{"reject x/1 run: fake", false},
		{"reject x/1 run THIS and the ones before", false},
		{"reject x/1 run SHORT", false},
		{"hold x/1 run until monday", false},
		{"reject x/1 run OTHER", true},
		{"reject x/1 run OTHER because it is fake", true},
		{"reject x/1 check-change it hides the failure", false},
	} {
		w := newWorld()
		b := w.brief("1", nil)
		w.deliver(b, builder)
		w.add(b, w.result(b, fact.Pass, w.Git.Head), verifier)
		delete(w.Forge.Commits, w.Git.Head)
		this := recordDigest(&b.Events[len(b.Events)-1])
		w.say(b, ada, "approve x/1 run "+this)
		allowed(t, w, b.ID, fact.Verified)
		w.say(b, ada, strings.NewReplacer("THIS", this, "SHORT", this[:12], "OTHER", strings.Repeat(other, 4)[:len(this)]).Replace(c.no))
		if r := Decide(w.Tree, b.ID, fact.Verified).Result; (r == fact.Pass) != c.runs {
			t.Errorf("%q: the run counts: %v", c.no, r == fact.Pass)
		}
	}
	// And each no is about the edit, or the run in the cluster, that it names.
	for no, want := range map[string]string{
		"reject x/1 check-change it hides the failure":                                     "",
		"reject x/1 unshown because the script is weak":                                    "",
		"reject x/1 unshown " + strings.Repeat(other, 4)[:len(fact.Sum(nil))] + " because": strings.Repeat(other, 4)[:len(fact.Sum(nil))],
	} {
		if ds := New(newWorld().Tree).decisions(&tree.Comment{Body: no}, func(w string) bool { return w == "x/1" }, nil, false); len(ds) != 1 || ds[0].bound != want || ds[0].verdict != fact.Fail {
			t.Errorf("%q reads as %+v", no, ds)
		}
	}
}
