package gate

import (
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// inChange is a branch that touches the given files as builder and records, in the same change,
// that it delivers brief x/1.
func inChange(files ...string) (*world, *tree.Brief) {
	w := newWorld()
	w.brief("1", nil)
	w = w.branch()
	b := w.ByID["x/1"]
	w.push(builder, files...)
	w.carry(b, builder)
	return w, b
}

// carry writes the delivery and the move the way the tool does: naming no merge.
func (w *world) carry(b *tree.Brief, by fact.Actor) *fact.Event {
	w.add(b, fact.Event{Kind: fact.KState, By: by, State: &fact.StateChange{To: fact.Implemented}}, by)
	return w.add(b, fact.Event{Kind: fact.KDelivery, By: by, Delivery: &fact.Delivery{}}, by)
}

// squash lands work and the record of its delivery as one commit on main.
func (w *world) squash(b *tree.Brief, by fact.Actor, file string) {
	n := 100 + w.n + 1
	w.add(b, fact.Event{Kind: fact.KDelivery, By: by, Delivery: &fact.Delivery{Repo: repo, PR: n}}, by)
	c := w.Git.ByHash[w.Git.Head]
	c.PR, c.Files = n, append(c.Files, file)
	w.Forge.PRs[n] = &tree.PR{Number: n, Comments: tree.Read[tree.Comment](), State: "closed", Merge: c.Hash, HeadSHA: "head" + c.Hash, Author: by, MergedAt: c.At, BodyRead: true}
	w.squashed(c, by)
}

// land merges the branch by somebody else's button, and starts the next change from there.
func (w *world) land() *world {
	first, tip := w.Base.Rev, w.Git.Head
	c := w.push(ada)
	c.Parents, c.PR, c.Net = []string{first, tip}, 40, []string{}
	w.Git.Landing = map[*tree.Commit]*tree.Commit{}
	for x := w.Git.ByHash[tip]; x != nil && x.Hash != first && len(x.Parents) > 0; x = w.Git.ByHash[x.Parents[0]] {
		w.Git.Landing[x] = c
		c.Net = append(c.Net, x.Files...)
	}
	w.Forge.PRs[40] = &tree.PR{Number: 40, Comments: tree.Read[tree.Comment](), State: "closed", Merge: c.Hash, Author: builder, MergedAt: c.At, BodyRead: true, HeadSHA: tip}
	w.Base = nil
	return w.branch()
}

func (w *world) approved(by fact.Actor) {
	pr := w.Forge.PRs[40]
	pr.Reviews.Add(tree.Review{Author: by, State: "APPROVED", Commit: pr.HeadSHA})
}

func TestChangeIsItsOwnDelivery(t *testing.T) {
	for _, file := range []string{"app/main.go", "docs/guide.md", "docs/streams/x/spec.md", "README.md", ".github/workflows/ci.yml"} {
		w, b := inChange(file)
		allowed(t, w, b.ID, fact.Implemented)
		clean(t, w)

		// It still is one after it landed, and a stranger to it may verify it.
		w = w.land()
		b = w.ByID[b.ID]
		allowed(t, w, b.ID, fact.Implemented)
		w.pass(b)
		w.approved(reviewer)
		allowed(t, w, b.ID, fact.Verified)
		clean(t, w)
	}
}

func TestMoveWithoutWorkIsNoDelivery(t *testing.T) {
	for _, file := range []string{
		"docs/streams/x/README.md", "docs/streams/x/brief-1-title.md", "docs/streams/x/records/1/other.json", "docs/streams/x/done/brief-1-title.md",
		"docs/streams/findings/F-1.md", "docs/streams/decisions/DR-a.md", "docs/streams/README.md", "docs/streams/verify-outcomes/x-1.json",
		"docs/archive/x/README.md", "STATUS.md", "changelog/entry.md",
	} {
		w, b := inChange(file)
		refused(t, w, b.ID, fact.Implemented, "no-work")
		stopped(t, w, "no-work")
		refused(t, w.land(), b.ID, fact.Implemented, "no-work")
	}
}

func TestDeliveryInAChangeIsBoundToIt(t *testing.T) {
	for name, c := range map[string]struct {
		code string
		f    func(w *world, b *tree.Brief)
	}{
		"another author": {"delivery-mismatch", func(w *world, b *tree.Brief) { b.Events[1].Delivery.Author = verifier }},
		"no commit":      {"event-unlanded", func(w *world, b *tree.Brief) { w.Git.ByHash[w.Git.Head].Wrote = nil }},
		"named itself":   {"not-landed", func(w *world, b *tree.Brief) { b.Events[1].Delivery.Merge = w.Git.Head }},
		"only the row":   {"no-delivery", func(w *world, b *tree.Brief) { b.Events = b.Events[:1] }},
		"converted":      {"basis-not-on-base", func(w *world, b *tree.Brief) { b.Events[1].Basis = fact.Imported }},
		"reported":       {"basis-not-on-base", func(w *world, b *tree.Brief) { b.Events[1].Basis = fact.Inferred }},
	} {
		w, b := inChange("app/main.go")
		c.f(w, b)
		w.fold()
		t.Run(name, func(t *testing.T) { stopped(t, w, c.code) })
	}
	// Another pull request's number, once the change has landed and has one of its own.
	w, b := inChange("app/main.go")
	b.Events[1].Delivery.PR = 41
	refused(t, w.land(), b.ID, fact.Implemented, "delivery-mismatch")

	// Work merged in from main is not this change's work.
	w = newWorld()
	w.brief("1", nil)
	w = w.branch()
	w.push(ada, "app/main.go")
	w.Base.Rev = w.Git.Head
	b = w.ByID["x/1"]
	w.carry(b, builder)
	stopped(t, w, "no-work")

	// Nor is what an earlier change did to the same record file.
	w = newWorld()
	w.brief("1", nil)
	w = w.branch()
	b = w.ByID["x/1"]
	w.carry(b, builder)
	w = w.land()
	w.push(builder, "app/main.go")
	refused(t, w, "x/1", fact.Implemented, "no-work")
}

func TestAuthorOfACarriedDeliveryCannotJudgeIt(t *testing.T) {
	// In a later change, under the button of someone else.
	w, b := inChange("app/main.go")
	w = w.land()
	b = w.ByID[b.ID]
	w.add(b, w.result(b, fact.Pass, w.Git.Head), builder).By = builder
	w.approved(reviewer)
	refused(t, w, b.ID, fact.Verified, "own-work")

	// In the same change; the code it ran on has not landed either.
	w, b = inChange("app/main.go")
	w.add(b, w.result(b, fact.Pass, w.Git.Head), builder).By = builder
	refused(t, w, b.ID, fact.Verified, "not-landed")
	stopped(t, w, "not-landed")

	// Everyone who committed to the branch wrote it, whoever recorded the delivery.
	w = newWorld()
	w.brief("1", nil)
	w = w.branch()
	b = w.ByID["x/1"]
	w.push(verifier, "app/main.go")
	w.carry(b, builder)
	w = w.land()
	b = w.ByID["x/1"]
	w.pass(b)
	w.approved(reviewer)
	refused(t, w, b.ID, fact.Verified, "own-work")

	// Nor does the author's own approving review count.
	w, b = inChange("app/main.go")
	w = w.land()
	b = w.ByID[b.ID]
	w.pass(b)
	w.approved(builder)
	refused(t, w, b.ID, fact.Done, "needs-review")
}

// An unconverted table has no place for a delivery: the change that moves the row with its work is one.
func TestUnconvertedRowMovesWithItsWork(t *testing.T) {
	start := func(from fact.Status) (*world, *tree.Brief) {
		w := newWorld()
		b := w.brief("1", nil)
		b.Stream.Native = false
		w.add(b, fact.Event{Kind: fact.KState, Basis: fact.Imported, State: &fact.StateChange{To: from}}, writer)
		w = w.branch()
		return w, w.ByID["x/1"]
	}
	to := func(w *world, b *tree.Brief, s fact.Status) {
		b.Events[0].State = &fact.StateChange{To: s}
		b.Events[0].Src = b.Path
		w.push(builder, b.Path)
		w.fold()
	}
	w, b := start(fact.Todo)
	w.push(builder, "app/main.go")
	to(w, b, fact.Implemented)
	clean(t, w)

	w, b = start(fact.Todo)
	to(w, b, fact.Implemented)
	stopped(t, w, "no-delivery")
	w.Forge = nil // whether some merge did the work is then not known
	if fs := Transitions(w.Tree); !Refused(fs) {
		t.Errorf("a move without work passed: %v", fs)
	}

	// The same person moves the row on and writes the run down.
	run := func(w *world, b *tree.Brief, by fact.Actor) {
		e := w.result(b, fact.Pass, hash(1))
		e.Basis = fact.Imported
		w.add(b, e, by)
	}
	w, b = start(fact.Todo)
	w.push(builder, "app/main.go")
	run(w, b, builder)
	to(w, b, fact.Verified)
	stopped(t, w, "own-work")

	// An earlier merge that names the brief has an author too, whatever this change adds to it.
	w = newWorld()
	b = w.brief("1", nil)
	b.Stream.Native = false
	w.merge(b, verifier)
	w = w.branch()
	b = w.ByID["x/1"]
	w.push(builder, "app/main.go")
	run(w, b, verifier)
	w.fold()
	w.add(b, fact.Event{Kind: fact.KState, Basis: fact.Imported, State: &fact.StateChange{To: fact.Verified}}, builder)
	stopped(t, w, "own-work")
}

// The evidence of a table lands first and its outcome record in a later change, which rewrites the run.
func TestOutcomeRecordAfterItsEvidence(t *testing.T) {
	const record, log = "docs/streams/verify-outcomes/x/1.json", "docs/streams/verify-outcomes.jsonl"
	for name, c := range map[string]struct {
		mate string
		by   []fact.Actor // who commits which file
		file []string
		code string
	}{
		"by the verifier":              {record, []fact.Actor{verifier}, []string{record}, ""},
		"in the shared log":            {log + ":7", []fact.Actor{verifier}, []string{log}, ""},
		"by the author":                {record, []fact.Actor{builder}, []string{record}, "own-work"},
		"in the shared log, by them":   {log + ":7", []fact.Actor{builder}, []string{log}, "own-work"},
		"after the author's own rows":  {record, []fact.Actor{builder, verifier}, []string{"page", record}, "own-work"},
		"before the author's own rows": {record, []fact.Actor{verifier, builder}, []string{record, "page"}, "own-work"},
		"by nobody":                    {record, []fact.Actor{verifier}, []string{"docs/streams/verify-outcomes/x/2.json"}, "event-unlanded"},
		"by an unknown account":        {record, []fact.Actor{{}}, []string{record}, "actor-unknown"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			b := w.brief("1", nil)
			b.Stream.Native = false
			w.merge(b, builder)
			w.pass(b)
			run := len(b.Events) - 1
			b.Events[run].Basis, b.Events[run].Src = fact.Imported, b.Path
			w.fold()
			w = w.branch()
			b = w.ByID["x/1"]
			b.Events[run].Mate, b.Events[run].At = c.mate, b.Events[run].At.Add(time.Minute)
			for i, f := range c.file {
				if f == "page" {
					f = b.Path
				}
				w.push(c.by[i], f)
			}
			if w.fold(); c.code == "" {
				allowed(t, w, b.ID, fact.Verified)
			} else {
				refused(t, w, b.ID, fact.Verified, c.code)
			}
		})
	}
}

// The board's own jobs take a carried delivery for what it is: nothing to add, and enough to finish on.
func TestJobsReadACarriedDelivery(t *testing.T) {
	w, b := inChange("app/main.go")
	w.Git.ByHash[w.Git.Head].Briefs = []fact.ID{b.ID}
	w = w.land()
	b = w.ByID[b.ID]
	w.Git.Delivered[b.ID] = append(w.Git.Delivered[b.ID], w.Git.ByHash[w.Git.Head])
	w.Forge.PRs[40].Briefs = []fact.ID{b.ID}
	w.Base = nil
	if evs, skips := Reconcile(w.Tree, writer); len(evs)+len(skips) != 0 {
		t.Errorf("reconcile wrote %v and skipped %+v", evs, skips)
	}
	w.pass(b)
	w.state(b, fact.Verified)
	w.approved(reviewer)
	evs, skips := Flip(w.Tree, writer)
	if len(evs) == 0 || evs[len(evs)-1].State == nil || evs[len(evs)-1].State.To != fact.Done {
		t.Errorf("flip wrote %v and skipped %+v", evs, skips)
	}
}

// Checks are fixed once work landed. A merge that only wrote the brief names it too, and is not work.
func TestOnlyWorkFixesTheChecks(t *testing.T) {
	for name, held := range map[string]bool{"work": true, "text": false, "unread": true} {
		w := newWorld()
		b := w.brief("1", nil)
		c := w.merge(b, builder)
		c.Code = name == "work"
		if name == "unread" { // what the merge brought is not in the history that was read
			c.Parents = append(c.Parents, "gone")
		}
		w = w.branch()
		b = w.ByID[b.ID]
		b.Checks = []fact.Check{testCheck("9")}
		w.push(builder, b.Path)
		if held {
			stopped(t, w, "check-edited")
		} else {
			clean(t, w)
		}
	}
}

// A recorded delivery needs a sign on its merge that it was for this brief: a trailer, or the branch.
func TestBranchNamesTheBrief(t *testing.T) {
	for name, c := range map[string]struct {
		subject, head string
		pr, read      bool
		briefs        []fact.ID
		want          fact.Result
	}{
		"branch in git":        {subject: "Merge pull request #7 from acme/feat/app--x--1", want: fact.Pass},
		"another brief":        {subject: "Merge pull request #7 from acme/feat/app--x--11", want: fact.Unknown},
		"another stream":       {subject: "Merge pull request #7 from acme/feat/app--y--1", want: fact.Unknown},
		"not a work branch":    {subject: "Merge pull request #7 from acme/docs/app--x--1", want: fact.Unknown},
		"more in the name":     {subject: "Merge pull request #7 from acme/feat/app--x--1--again", want: fact.Unknown},
		"only a sentence":      {subject: "work for x/1, from acme/feat/app--x--1", want: fact.Unknown},
		"branch on the forge":  {subject: "work", pr: true, read: true, head: "feat/app--x--1", want: fact.Pass},
		"the forge knows best": {subject: "Merge pull request #7 from acme/feat/app--x--1", pr: true, read: true, head: "feat/app--x--2", want: fact.Fail},
		"body names another":   {subject: "work", pr: true, read: true, briefs: []fact.ID{"x/2"}, want: fact.Fail},
		"body not read":        {subject: "work", pr: true, briefs: []fact.ID{"x/2"}, want: fact.Unknown},
		"body names it":        {subject: "work", pr: true, read: true, briefs: []fact.ID{"x/1"}, want: fact.Pass},
	} {
		w := newWorld()
		b := w.brief("1", nil)
		m := w.push(builder, "app/main.go")
		m.Subject, m.PR = c.subject, 7
		if c.pr {
			w.Forge.PRs[7] = &tree.PR{Number: 7, Comments: tree.Read[tree.Comment](), Merge: m.Hash, Author: builder, MergedAt: m.At, Head: c.head, BodyRead: c.read, Briefs: c.briefs}
		}
		w.add(b, fact.Event{Kind: fact.KDelivery, By: writer, Delivery: &fact.Delivery{Repo: repo, PR: 7, Merge: m.Hash}}, writer)
		if got := Decide(w.Tree, b.ID, fact.Implemented); got.Result != c.want {
			t.Errorf("%s: %s (%s), want %s", name, got.Result, codes(got.Reasons), c.want)
		}
	}
}

// A record keeps its writer and its change when a later one moves the file along with the brief.
func TestMovedRecordStaysWhereItLanded(t *testing.T) {
	w, b := inChange("app/main.go")
	w = w.land()
	b = w.ByID[b.ID]
	for i := range b.Events {
		old := written(b.Events[i].Src)
		b.Events[i].Src = "docs/streams/renamed/records/1/" + path.Base(old.Path)
		w.push(mallory, b.Events[i].Src, "app/other.go").Gone = []tree.Written{old}
	}
	allowed(t, w, b.ID, fact.Implemented)
	w.add(b, w.result(b, fact.Pass, w.Base.Rev), builder).By = builder
	refused(t, w, b.ID, fact.Verified, "own-work")

	// Nor does taking the files away and putting them back, by whoever and in a change of its own.
	w, b = inChange("app/main.go")
	w = w.land()
	b = w.ByID[b.ID]
	for range 2 {
		for _, e := range b.Events {
			w.push(mallory, e.Src)
		}
		w.push(mallory, "app/other.go")
		w = w.land()
		b = w.ByID[b.ID]
	}
	w.add(b, w.result(b, fact.Pass, w.Base.Rev), builder).By = builder
	refused(t, w, b.ID, fact.Verified, "own-work")

	// The name of an old file lends a new record nothing: its own commit says who wrote it.
	w, b = inChange("app/main.go")
	w = w.land()
	b = w.ByID[b.ID]
	w.push(verifier, "docs/streams/x/records/2/late.json") // another brief's run
	w = w.branch()
	b = w.ByID[b.ID]
	e := w.add(b, w.result(b, fact.Pass, w.Base.Rev), builder)
	e.By, e.Src = verifier, "docs/streams/x/records/1/late.json"
	e.Blob = written(e.Src).Blob
	w.push(builder, e.Src)
	refused(t, w, b.ID, fact.Verified, "actor-forged")
	stopped(t, w, "actor-forged")
}

// A delivery without a merge speaks for the change it came in with, and cannot be carried to another.
func TestCopiedDeliveryIsAnotherClaim(t *testing.T) {
	w, b := inChange("app/main.go")
	copied := b.Events[1]
	w = w.land()

	// Under another brief it is no record at all.
	other := w.brief("2", nil)
	other.Events = append(other.Events, copied)
	w.push(mallory, "app/other.go", "docs/streams/x/records/2/copy.json")
	other.Events[0].Src = "docs/streams/x/records/2/copy.json"
	w.fold()
	stopped(t, w, "bad-event")

	// Under its own brief, in a change without work, it delivers nothing.
	w, b = inChange("app/main.go")
	w = w.land()
	b = w.ByID[b.ID]
	again := b.Events[1]
	again.At = w.at(w.n)
	w.add(b, again, mallory)
	stopped(t, w, "no-work")

	// With work it adds an author, and takes none away.
	w.push(mallory, "app/other.go")
	w = w.land()
	b = w.ByID[b.ID]
	for _, by := range []fact.Actor{builder, mallory} {
		b.Events = b.Events[:3]
		w.add(b, w.result(b, fact.Pass, w.Base.Rev), by).By = by
		refused(t, w, b.ID, fact.Verified, "own-work")
	}
}

// Two accounts can be one person. Only the verifier of the roster and a mapped person may run the checks.
func TestOnlyAVerifierOrAPersonMayRun(t *testing.T) {
	second := fact.Actor{Login: "builder-2", UID: 77, Kind: "human"}
	for name, c := range map[string]struct {
		by     fact.Actor
		roster func(*tree.Config)
		code   string
	}{
		"a second account":         {second, func(*tree.Config) {}, "actor-unlisted"},
		"no account":               {fact.Actor{Kind: "unknown"}, func(*tree.Config) {}, "actor-unnamed"},
		"with the verifier's name": {fact.Actor{Login: verifier.Login, UID: 77, Kind: "app"}, func(*tree.Config) {}, "actor-unlisted"},
		"named as trusted":         {second, func(p *tree.Config) { p.Trusted = []fact.Actor{second} }, "actor-unlisted"},
		"someone who has left":     {second, func(p *tree.Config) { p.Former = map[string]fact.Actor{"old": second} }, "actor-unlisted"},
		"another role":             {reviewer, func(*tree.Config) {}, "actor-unlisted"},
		"no roster":                {second, func(p *tree.Config) { *p = tree.Config{} }, "actor-unlisted"},
		"mapped by login only":     {second, func(p *tree.Config) { p.Humans = map[string]fact.Actor{"two": {Login: "builder-2"}} }, "actor-unlisted"},
		"a mapped person":          {ada, func(*tree.Config) {}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			b := w.brief("1", nil)
			w.deliver(b, builder)
			w.add(b, w.result(b, fact.Pass, w.Git.Head), c.by).By = c.by
			c.roster(w.Config)
			if c.code == "" {
				allowed(t, w, b.ID, fact.Verified)
			} else {
				refused(t, w, b.ID, fact.Verified, c.code)
			}
		})
	}

	// A change cannot put its own second account on the roster.
	w := newWorld()
	b := w.brief("1", nil)
	w.deliver(b, builder)
	w = w.branch()
	b = w.ByID[b.ID]
	p := *w.Config
	p.Humans = map[string]fact.Actor{"ada": ada, "two": second}
	w.Config = &p
	w.add(b, w.result(b, fact.Pass, w.Base.Rev), second).By = second
	refused(t, w, b.ID, fact.Verified, "actor-unlisted")
}

// A landed design record passes as it stands. The ruling was on what it said, so an edit needs a new one.
func TestEditedDesignRecordNeedsANewRuling(t *testing.T) {
	link := func(c *tree.Comment) string {
		return "https://github.com/acme/app/issues/7#issuecomment-" + fmtInt(c.ID)
	}
	for name, c := range map[string]struct {
		code string
		edit func(w *world, b *tree.Brief, f map[string]any)
	}{
		"nothing":          {"", func(*world, *tree.Brief, map[string]any) {}},
		"what it accepts":  {"design-edited", func(_ *world, _ *tree.Brief, f map[string]any) { f["accepted"] = "anything" }},
		"what it is about": {"design-edited", func(_ *world, _ *tree.Brief, f map[string]any) { f["title"] = "Two readers" }},
		"its human":        {"design-edited", func(_ *world, _ *tree.Brief, f map[string]any) { f["decided-by"] = "human:bob" }},
		"no ruling left":   {"needs-design", func(_ *world, _ *tree.Brief, f map[string]any) { delete(f, "ruling") }},
		"nobody left":      {"needs-design", func(_ *world, _ *tree.Brief, f map[string]any) { delete(f, "decided-by") }},
		"a made-up ruling": {"no-such-comment", func(_ *world, _ *tree.Brief, f map[string]any) {
			f["title"], f["ruling"] = "Two readers", "https://github.com/acme/app/issues/7#issuecomment-1"
		}},
		"its author's own ruling": {"not-human", func(w *world, b *tree.Brief, f map[string]any) {
			f["title"], f["ruling"] = "Two readers", link(w.say(b, builder, "approve DR-a"))
		}},
		"with a new ruling": {"", func(w *world, b *tree.Brief, f map[string]any) {
			f["title"], f["ruling"] = "Two readers", link(w.say(b, ada, "approve DR-a"))
		}},
	} {
		w := newWorld()
		b := w.brief("1", func(b *tree.Brief) { guardedBrief(b); b.Authored = t0; b.Design = "DR-a" })
		w.Reg.Decisions = []tree.Record{{ID: "DR-a", Path: "docs/streams/decisions/DR-a.md",
			Fields: map[string]any{"title": "One reader", "decided-by": "human:ada", "ruling": link(w.say(b, ada, "approve DR-a"))}}}
		w = w.branch()
		b = w.ByID[b.ID]
		r := w.Reg.Decisions[0]
		r.Fields = copyMap(r.Fields)
		c.edit(w, b, r.Fields)
		w.Reg.Decisions = []tree.Record{r}
		if c.code == "" {
			allowed(t, w, b.ID, fact.InProgress)
			clean(t, w)
			w.Changed = []string{r.Path}
			if fs := Transitions(w.Tree); Refused(fs) || name == "nothing" && !slices.ContainsFunc(fs, func(f tree.Finding) bool { return f.Rule == "gate-design-text" }) {
				t.Errorf("%s: an edit of the text alone gives %v", name, fs)
			}
			continue
		}
		t.Run(name, func(t *testing.T) { refused(t, w, b.ID, fact.InProgress, c.code) })
		if name != "nobody left" { // that record claims nothing; whoever rests on it is refused
			t.Run(name, func(t *testing.T) { stopped(t, w, c.code) })
		}
	}
}

// The same holds where the briefs that cite the record link its rulings, and the record links none.
func TestEditedDesignRecordNeedsANewRulingOnABrief(t *testing.T) {
	const at = "https://github.com/acme/app/issues/7#issuecomment-"
	type change struct {
		*world
		rec  map[string]any
		a, b *tree.Brief // both cite the record
		c    *tree.Brief // does not
	}
	title := func(x change) { x.rec["title"] = "Two readers" }
	said := func(x change, body string) string { return at + fmtInt(x.say(x.a, ada, body).ID) }
	for name, c := range map[string]struct {
		code string
		edit func(x change)
	}{
		"nothing":                         {"", func(change) {}},
		"a brief alone":                   {"", func(x change) { x.a.Title = "Another" }},
		"the record alone":                {"design-edited", title},
		"the record and a brief":          {"design-edited", func(x change) { title(x); x.a.Title = "Another" }},
		"with a new ruling on one brief":  {"", func(x change) { title(x); x.b.Ruling = said(x, "approve DR-a") }},
		"with a new ruling on the record": {"", func(x change) { title(x); x.rec["ruling"] = said(x, "approve DR-a") }},
		"with a new link to no ruling":    {"needs-design", func(x change) { title(x); x.b.Ruling = said(x, "good") }},
		"with a new ruling that says no":  {"approval-refused", func(x change) { title(x); x.b.Ruling = said(x, "decline DR-a") }},
		"the briefs exchange their links": {"design-edited", func(x change) { title(x); x.a.Ruling, x.b.Ruling = x.b.Ruling, x.a.Ruling }},
		"the link moves to the record":    {"design-edited", func(x change) { title(x); x.rec["ruling"] = x.a.Ruling }},
		"the link is written another way": {"design-edited", func(x change) {
			title(x)
			x.a.Ruling = strings.Replace(x.a.Ruling, "acme/app/issues", "Acme/App/pull", 1)
		}},
		"another brief cites it now":       {"design-edited", func(x change) { title(x); x.c.Design = "DR-a" }},
		"no brief links a ruling any more": {"needs-design", func(x change) { title(x); x.a.Ruling, x.b.Ruling = "", "" }},
		"the link alone, to the record":    {"", func(x change) { x.rec["ruling"] = x.a.Ruling }},
	} {
		for _, by := range []string{"human:ada", "human:<name>"} {
			for _, archived := range []bool{false, true} {
				w := newWorld()
				for _, n := range []string{"1", "2", "3"} {
					b := w.brief(n, func(b *tree.Brief) { guardedBrief(b); b.Authored, b.Archived = t0, archived })
					if n != "3" {
						b.Design = "DR-a"
					}
					b.Ruling = at + fmtInt(w.say(b, ada, "approve x/"+n+" and DR-a").ID)
				}
				w.Reg.Decisions = []tree.Record{{ID: "DR-a", Path: "docs/streams/decisions/DR-a.md", Fields: map[string]any{"title": "One reader", "decided-by": by}}}
				w = w.branch()
				rec := w.Reg.Decisions[0]
				rec.Fields = copyMap(rec.Fields)
				w.Reg.Decisions = []tree.Record{rec}
				c.edit(change{w, rec.Fields, w.ByID["x/1"], w.ByID["x/2"], w.ByID["x/3"]})
				if archived {
					for _, side := range []*tree.Tree{w.Tree, w.Base} {
						side.Streams, side.Archived = nil, side.Streams
					}
				}
				if got := codes(New(w.Tree).edited(&rec)); got != c.code {
					t.Errorf("%s, decided by %s, archived %v: %q, want %q", name, by, archived, got, c.code)
				}
				if c.code != "" {
					stopped(t, w, c.code)
				} else if fs := Transitions(w.Tree); slices.ContainsFunc(fs, func(f tree.Finding) bool { return f.Path == rec.Path && f.Sev == tree.Problem }) {
					t.Errorf("%s, decided by %s, archived %v: %v", name, by, archived, fs)
				}
			}
		}
	}
}

// What a conversion writes into a record, and the decision that a draft gets, are no other words than those
// that a person ruled on.
func TestARulingOnABriefHoldsWhereTheRecordSaysTheSame(t *testing.T) {
	for name, was := range map[string]map[string]any{"a conversion": {"decided-by": "human:<name>"}, "a draft": {"decided-by": "", "status": "draft"}} {
		w := newWorld()
		b := w.brief("1", func(b *tree.Brief) { guardedBrief(b); b.Authored, b.Design = t0, "DR-a" })
		b.Ruling = "https://github.com/acme/app/issues/7#issuecomment-" + fmtInt(w.say(b, ada, "approve DR-a").ID)
		w.Streams[0].Native = false
		w = w.branch()
		w.Streams[0].Native = true
		w.Base.Reg.Decisions = []tree.Record{{ID: "DR-a", Path: "docs/streams/decisions/DR-a.md", Fields: was}}
		w.Base.ReadBy(func(string) ([]byte, error) { return []byte("---\nid: DR-a\n---\n\n**Status:** draft\n"), nil })
		now := tree.Record{ID: "DR-a", Path: "docs/streams/decisions/DR-a.md", Fields: map[string]any{"decided-by": "human:<name>", "status": "draft"}}
		w.Reg.Decisions = []tree.Record{now}
		if got := codes(New(w.Tree).edited(&now)); got != "" {
			t.Errorf("%s: %q", name, got)
		}
	}
}

// The runner asks for the commit instead of whoever starts it: a carried delivery names none.
func TestDeliveredBy(t *testing.T) {
	w, b := inChange("app/main.go")
	if c := DeliveredBy(w.Tree, b.ID); c != nil {
		t.Errorf("work that has not landed is delivered by %s", c.Hash)
	}
	w = w.land()
	first := w.Base.Rev
	if c := DeliveredBy(w.Tree, b.ID); c == nil || c.Hash != first {
		t.Errorf("delivered by %+v, want %s", c, first)
	}
	w.push(ada, "docs/other.md")
	w = w.branch()
	if c := DeliveredBy(w.Tree, b.ID); c == nil || c.Hash != first {
		t.Errorf("a later change that is no delivery: %+v", c)
	}
	last := w.deliver(w.ByID[b.ID], builder)
	w = w.branch()
	if c := DeliveredBy(w.Tree, b.ID); c == nil || c.Hash != last.Hash {
		t.Errorf("a second delivery: %+v, want %s", c, last.Hash)
	}
	if got := Deliveries(w.Tree); len(got[last.PR]) != 1 || got[last.PR][0] != b.ID || last.PR == 0 {
		t.Errorf("deliveries %v, want #%d", got, last.PR)
	}
	if c := DeliveredBy(w.Tree, "x/none"); c != nil {
		t.Errorf("no brief is delivered by %+v", c)
	}
}

// Work may land in parts. The last one finishes the brief, and nobody's word on the earlier ones
// covers it.
func TestWorkInParts(t *testing.T) {
	for _, native := range []bool{true, false} {
		basis := map[bool]fact.Basis{true: fact.Recorded, false: fact.Imported}[native]
		// start has the given parts on main, each noted as one, and nothing on the branch.
		start := func(parts int, more func(w *world, b *tree.Brief)) (*world, *tree.Brief) {
			w := newWorld()
			b := w.brief("1", func(b *tree.Brief) { b.Files = []string{"app/main.go"} })
			b.Stream.Native = native
			var notes []any
			for range parts {
				c := w.merge(b, ada)
				w.add(b, fact.Event{Kind: fact.KDelivery, By: writer, Basis: basis, Delivery: &fact.Delivery{Repo: repo, PR: c.PR, Merge: c.Hash, Author: ada}}, writer)
				notes = append(notes, map[string]any{"in": repo + "#" + strconv.Itoa(c.PR), "covers": "partial"})
			}
			b.Meta = map[string]any{"delivery": notes}
			if more != nil {
				more(w, b)
			}
			w = w.branch()
			return w, w.ByID["x/1"]
		}
		move := func(w *world, b *tree.Brief, to fact.Status) {
			w.add(b, fact.Event{Kind: fact.KState, By: builder, Basis: basis, State: &fact.StateChange{To: to}}, builder)
			if native && to == fact.Implemented {
				w.add(b, fact.Event{Kind: fact.KDelivery, By: builder, Delivery: &fact.Delivery{}}, builder)
			}
		}
		state := func(w *world, b *tree.Brief, to fact.Status) {
			w.add(b, fact.Event{Kind: fact.KState, By: writer, Basis: basis, State: &fact.StateChange{To: to}}, writer)
		}
		for parts := range 3 {
			w, b := start(parts, nil)
			w.push(builder, "app/main.go")
			move(w, b, fact.Implemented)
			allowed(t, w, b.ID, fact.Implemented)
			clean(t, w)
			w, b = start(parts, nil)
			move(w, b, fact.Implemented)
			if v := Decide(w.Tree, b.ID, fact.Implemented); v.Result == fact.Pass {
				t.Errorf("%d parts and no rest: %+v", parts, v)
			}
		}
		// It was finished and taken back between the parts.
		again := func(w *world, b *tree.Brief) { state(w, b, fact.Implemented); state(w, b, fact.Todo) }
		w, b := start(2, again)
		w.push(builder, "app/main.go")
		move(w, b, fact.Implemented)
		allowed(t, w, b.ID, fact.Implemented)
		// This one is called a part too.
		w, b = start(1, nil)
		w.push(builder, "app/main.go")
		b.Meta = map[string]any{"delivery": append(slices.Clone(b.Meta["delivery"].([]any)), map[string]any{"in": repo + "#999", "covers": "partial"})}
		move(w, b, fact.Implemented)
		refused(t, w, b.ID, fact.Implemented, "no-delivery")

		// A run from before the last part, and one by who wrote that part.
		old := func(w *world, b *tree.Brief) {
			e := w.result(b, fact.Pass, w.Git.Head)
			e.Basis = basis
			w.add(b, e, verifier)
		}
		w, b = start(1, old)
		w.push(builder, "app/main.go")
		move(w, b, fact.Implemented)
		refused(t, w, b.ID, fact.Verified, "wrong-code")
		if native {
			w = w.land()
			b = w.ByID[b.ID]
			refused(t, w, b.ID, fact.Verified, "wrong-code")
		}
		e := w.result(b, fact.Pass, w.Base.Rev)
		e.Basis, e.By = basis, builder
		w.add(b, e, builder)
		refused(t, w, b.ID, fact.Verified, "own-work")
		// The brief was delivered and passed; the change that calls it verified brings more.
		passed := func(w *world, b *tree.Brief) {
			w.deliver(b, ada)
			state(w, b, fact.Implemented)
			w.review(b, reviewer)
			e := w.result(b, fact.Pass, w.Git.Head)
			e.Basis = basis
			w.add(b, e, verifier)
		}
		for name, c := range map[string]struct {
			work func(w *world)
			want string
		}{
			"nothing":              {func(w *world) {}, ""},
			"another brief's work": {func(w *world) { w.push(builder, "lib/b.go") }, ""},
			"work on its files":    {func(w *world) { w.push(builder, "app/main.go") }, "wrong-code"},
			"work that names it":   {func(w *world) { w.push(builder, "lib/b.go").Briefs = []fact.ID{"x/1"} }, "wrong-code"},
		} {
			w, b := start(0, passed)
			c.work(w)
			move(w, b, fact.Verified)
			v := Decide(w.Tree, b.ID, fact.Verified)
			if got := codes(v.Reasons); !strings.Contains(got, c.want) || c.want == "" && got != "" {
				t.Errorf("native %v, %s: %q, want %q", native, name, got, c.want)
			}
		}
	}
}

// TestARowIsJudgedByWhoWroteIt: in a stream that is not converted the name in a row proves nothing,
// whether the row comes with the change that uses it or landed before that.
func TestARowIsJudgedByWhoWroteIt(t *testing.T) {
	plain := fact.Actor{Login: "verifier@example.org", Kind: "unknown"}
	for name, c := range map[string]struct {
		by   fact.Actor
		code string
	}{
		"the verifier": {verifier, ""},
		"the builder":  {builder, "own-work"},
		"an address":   {plain, "actor-unknown"},
	} {
		for _, guard := range []func(*tree.Brief){nil, guardedBrief} {
			for _, landed := range []bool{true, false} {
				w := newWorld()
				b := w.brief("1", guard)
				b.Stream.Native = false
				m := w.merge(b, builder)
				w.add(b, fact.Event{Kind: fact.KDelivery, By: writer, Basis: fact.Imported, Delivery: &fact.Delivery{Repo: repo, PR: m.PR, Merge: m.Hash, Author: builder}}, writer)
				w.add(b, fact.Event{Kind: fact.KState, By: writer, Basis: fact.Imported, State: &fact.StateChange{To: fact.Implemented}}, writer)
				if !landed {
					w = w.branch()
					b = w.ByID[b.ID]
				}
				e := w.result(b, fact.Pass, m.Hash)
				e.Basis = fact.Imported
				w.add(b, e, c.by)
				if landed {
					seen := New(w.Tree).Counted(b)
					if r, _ := seen.Covered(); (r == fact.Pass) != (c.code == "") {
						t.Errorf("%s: on main it counts as %v", name, r)
					}
					if guard != nil && seen.Unshown != (c.code != "") {
						t.Errorf("%s: unshown is %v", name, seen.Unshown)
					}
					w = w.branch()
					b = w.ByID[b.ID]
				}
				w.add(b, fact.Event{Kind: fact.KState, By: writer, Basis: fact.Imported, State: &fact.StateChange{To: fact.Verified}}, writer)
				if c.code != "" {
					refused(t, w, b.ID, fact.Verified, c.code)
					stopped(t, w, c.code)
				} else if guard == nil {
					allowed(t, w, b.ID, fact.Verified)
				}
			}
		}
	}
}
