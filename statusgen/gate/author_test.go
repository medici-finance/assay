package gate

import (
	"fmt"
	"strings"
	"testing"
	"time"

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

// adasAddress is what a commit says that carries no account.
var adasAddress = fact.Actor{Login: "ada@home.example", Kind: "unknown"}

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
		"the author alone":      {ada, func(w *world, b *tree.Brief) { w.ran(b, ada, "1", "2") }, "own-brief"},
		"an app that wrote it":  {verifier, func(w *world, b *tree.Brief) { w.ran(b, verifier, "1", "2") }, "own-brief"},
		"in two runs":           {ada, func(w *world, b *tree.Brief) { w.ran(b, ada, "1"); w.ran(b, ada, "2") }, "own-brief"},
		"somebody else":         {ada, func(w *world, b *tree.Brief) { w.ran(b, verifier, "1", "2") }, ""},
		"somebody else ran one": {ada, func(w *world, b *tree.Brief) { w.ran(b, ada, "1"); w.ran(b, verifier, "2") }, ""},
		"somebody else first":   {ada, func(w *world, b *tree.Brief) { w.ran(b, verifier, "1", "2"); w.ran(b, ada, "1", "2") }, ""},
		"first, and it failed after": {ada, func(w *world, b *tree.Brief) {
			w.ran(b, verifier, "1", "2")
			e := w.result(b, fact.Fail, w.Git.Head)
			e.By = ada
			w.add(b, e, ada)
			w.ran(b, ada, "1", "2")
		}, "own-brief"},
		"first, and it read differently": {ada, func(w *world, b *tree.Brief) {
			now := b.Checks
			b.Checks = []fact.Check{testCheck("1"), testCheck("2")}
			b.Checks[0].Run, b.Checks[1].Run = "test old 1", "test old 2"
			w.ran(b, verifier, "1", "2")
			b.Checks = now
			w.ran(b, ada, "1", "2")
		}, "own-brief"},
		"nobody wrote it":           {fact.Actor{}, func(w *world, b *tree.Brief) { w.ran(b, ada, "1", "2") }, ""},
		"an address without number": {adasAddress, func(w *world, b *tree.Brief) { w.ran(b, ada, "1", "2") }, ""},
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

// An edit is no run. Once somebody else verified a brief, its author may correct the title or add a remark
// without becoming its verifier. The same edit makes nobody else the verifier of what the author alone ran.
//
// regression: #1116
func TestAnAuthorsEditIsNoRun(t *testing.T) {
	title := func(w *world, b *tree.Brief) {
		b.Title = "The same work, in better words"
		w.push(ada, b.Path)
	}
	remark := func(w *world, b *tree.Brief) {
		w.add(b, fact.Event{Kind: fact.KNote, By: ada, Note: "One thing that the run did not look at."}, ada)
	}
	for name, edit := range map[string]func(*world, *tree.Brief){
		"nothing":          func(*world, *tree.Brief) {},
		"the title":        title,
		"a remark":         remark,
		"both":             func(w *world, b *tree.Brief) { title(w, b); remark(w, b) },
		"in another order": func(w *world, b *tree.Brief) { remark(w, b); title(w, b) },
	} {
		for _, by := range []fact.Actor{verifier, ada} {
			t.Run(name+" after a run by "+by.Login, func(t *testing.T) {
				w, b := writtenBy(ada)
				w.ran(b, by, "1", "2")
				edit(w, b)
				if allowed(t, w, "x/02", fact.Verified); by == ada { // a brief that others verified stays as it is
					refused(t, w, b.ID, fact.Verified, "own-brief")
					return
				}
				allowed(t, w, b.ID, fact.Verified)
				w.state(b, fact.Verified)
				edit(w, b)
				allowed(t, w, b.ID, fact.Verified)
				if fs := append(ByAuthorAlone(w.Tree), Unplaced(w.Tree)...); len(fs) != 0 {
					t.Errorf("somebody else verified it: %v", fs)
				}
			})
		}
	}
}

func TestAPersonAcceptsTheAuthorsOwnRuns(t *testing.T) {
	const why = "no other verifier has the device; it is one step, and I watched it."
	line := func(w *world, b *tree.Brief) string {
		for _, r := range Decide(w.Tree, b.ID, fact.Verified).Reasons {
			if _, rest, ok := strings.Cut(r.Detail, "comment \""); ok && r.Code == "own-brief" {
				rest, _, _ = strings.Cut(rest, "\"")
				return strings.Replace(rest, "<why>", why, 1)
			}
		}
		t.Fatal("the refusal prints no line")
		return ""
	}
	bare := func(line string) string { line, _, _ = strings.Cut(line, " because "); return line }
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
		"no reason":              {func(w *world, b *tree.Brief, line string) { w.say(b, mallory, bare(line)) }, false},
		"no words in the reason": {func(w *world, b *tree.Brief, line string) { w.say(b, mallory, bare(line)+" because 1.") }, false},
		"nothing after because":  {func(w *world, b *tree.Brief, line string) { w.say(b, mallory, bare(line)+" because") }, false},
		"the line as printed":    {func(w *world, b *tree.Brief, line string) { w.say(b, mallory, bare(line)+" because <why>") }, false},
		"a reason beside it":     {func(w *world, b *tree.Brief, line string) { w.say(b, mallory, bare(line)+"\n"+why) }, false},
		"a condition in it":      {func(w *world, b *tree.Brief, line string) { w.say(b, mallory, line+" But repeat it.") }, false},
		"a no in it":             {func(w *world, b *tree.Brief, line string) { w.say(b, mallory, line+" Do not close it yet.") }, false},
		"a question in it":       {func(w *world, b *tree.Brief, line string) { w.say(b, mallory, bare(line)+" because it is small?") }, false},
		"a reason after none": {func(w *world, b *tree.Brief, line string) {
			w.say(b, mallory, bare(line))
			w.say(b, mallory, line)
		}, true},
		"no digest":              {func(w *world, b *tree.Brief, _ string) { w.say(b, mallory, "approve x/01 own-brief") }, false},
		"the delivery alone":     {func(w *world, b *tree.Brief, _ string) { w.say(b, mallory, "approve x/01 delivery") }, false},
		"a condition":            {func(w *world, b *tree.Brief, line string) { w.say(b, mallory, bare(line)+" if it is fine") }, false},
		"another run after it":   {func(w *world, b *tree.Brief, line string) { w.say(b, mallory, line); w.ran(b, ada, "1") }, false},
		"another revision":       {func(w *world, b *tree.Brief, line string) { w.say(b, mallory, line); b.Revision = 2 }, false},
		"taken back by the same": {func(w *world, b *tree.Brief, line string) { w.say(b, mallory, line); w.say(b, mallory, "reject x/01") }, false},
		"a yes with a no in it, later": {func(w *world, b *tree.Brief, line string) {
			w.say(b, mallory, line)
			w.Now = t0.AddDate(0, 3, 0)
			w.say(b, mallory, "Approve x/01, never on a Monday").At = t0.AddDate(0, 0, 40)
		}, false},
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
	// A yes with a no in it that names no scope is about this too, so whoever wrote it hears why it does not count.
	w, b := writtenBy(ada)
	w.ran(b, ada, "1", "2")
	w.Now = t0.AddDate(0, 3, 0)
	w.say(b, mallory, "Approve x/01, never on a Monday").At = t0.AddDate(0, 0, 40)
	refused(t, w, b.ID, fact.Verified, "approval-mixed")

	// An address does not say who the author is, so it may be whoever accepts the runs.
	w, b = writtenBy(adasAddress)
	w.ran(b, ada, "1", "2")
	accept := func() (*proven, string, []Reason) {
		s := New(w.Tree).subject(b)
		return s.acceptedOwn(adasAddress, s.proofs())
	}
	_, start, _ := accept()
	w.say(b, mallory, start+" because "+why)
	if p, _, no := accept(); p != nil || !strings.Contains(fmt.Sprint(no), "it cannot be shown that whoever says so did not write the brief") {
		t.Errorf("the author is an address: %+v %v", p, no)
	}
	w, b = writtenBy(ada)
	w.ran(b, ada, "1", "2")
	w.Forge = nil
	if v := Decide(w.Tree, b.ID, fact.Verified); has(v.Reasons, "own-brief") || !has(v.Reasons, "forge-unread") {
		t.Errorf("without the forge nobody knows whether a person accepted it: %v", v.Reasons)
	}
}

// Nothing but this rule asks who made a run that another one replaced, so it has to be known here.
func TestAnEarlierRunByNobodyKnowsWhom(t *testing.T) {
	for name, c := range map[string]struct {
		do   func(w *world, commit string)
		code string
	}{
		"read":                    {func(*world, string) {}, ""},
		"by the author, in truth": {func(w *world, h string) { w.Forge.Commits[h] = signedBy(ada); w.Forge.Commits[h].SHA = h }, "own-brief"},
		"not read":                {func(w *world, h string) { delete(w.Forge.Commits, h) }, "own-brief"},
	} {
		w, b := writtenBy(ada)
		w.ran(b, verifier, "1", "2")
		c.do(w, w.Git.Head)
		w.ran(b, ada, "1", "2")
		if v := Decide(w.Tree, b.ID, fact.Verified); (v.Result == fact.Pass) != (c.code == "") || c.code != "" && !has(v.Reasons, c.code) {
			t.Errorf("%s: %s %v", name, v.Result, v.Reasons)
		} else if said := strings.Contains(fmt.Sprint(v.Reasons), "does not count because the forge did not say it: "); said != (name == "not read") {
			t.Errorf("%s: what the forge did not say: %v", name, v.Reasons)
		}
	}
	w, b := writtenBy(ada)
	e := w.result(b, fact.Pass, w.Git.Head)
	e.By = fact.Actor{Login: "somebody"}
	w.add(b, e, adasAddress)
	w.ran(b, ada, "1", "2")
	if v := Decide(w.Tree, b.ID, fact.Verified); !has(v.Reasons, "own-brief") {
		t.Errorf("a run that does not count, by no account: %s %v", v.Result, v.Reasons)
	}
}

// Once the author has run the checks again, only runs with a record of their own say that somebody else did.
func TestAnEarlierRunWithoutARecord(t *testing.T) {
	for _, native := range []bool{true, false} {
		for _, basis := range []fact.Basis{fact.Imported, fact.Inferred} {
			for name, by := range map[string]fact.Actor{"a name": {Login: "somebody"}, "the verifier's name": {Login: verifier.Login}, "nobody": {}} {
				w, b := writtenBy(ada)
				b.Stream.Native = native
				e := w.result(b, fact.Pass, w.Git.Head)
				e.By, e.Basis = by, basis
				w.add(b, e, verifier)
				w.ran(b, ada, "1", "2")
				if v := Decide(w.Tree, b.ID, fact.Verified); !has(v.Reasons, "own-brief") {
					t.Errorf("%s, %s, records %v: %s %v", name, basis, native, v.Result, v.Reasons)
				}
			}
		}
	}
}

// Where the page came in with an address alone, nobody knows whether an earlier run was the author's.
func TestAnEarlierRunWhereTheAuthorIsAnAddress(t *testing.T) {
	w, b := writtenBy(adasAddress)
	w.ran(b, verifier, "1", "2")
	e := w.result(b, fact.Pass, w.Git.Head)
	e.By, e.Basis = adasAddress, fact.Imported
	w.add(b, e, verifier)
	if v := Decide(w.Tree, b.ID, fact.Verified); !has(v.Reasons, "own-brief") {
		t.Errorf("%s %v", v.Result, v.Reasons)
	}
}

// A run of a check that waits for a person shows nothing, whoever recorded it.
func TestAnotherRanOnlyWhatWaitsForAPerson(t *testing.T) {
	w, b := writtenBy(ada)
	h := testCheck("H")
	h.Class = "human"
	b.Checks = append(b.Checks, h)
	w.ran(b, verifier, "H")
	w.ran(b, ada, "1", "2")
	if v := Decide(w.Tree, b.ID, fact.Verified); !has(v.Reasons, "own-brief") {
		t.Errorf("%s %v", v.Result, v.Reasons)
	}
}

// Somebody else's pass ends with the next run that fails or is held on its check, whoever made that.
func TestAnEarlierRunEndsWithTheNextStop(t *testing.T) {
	stop := func(by fact.Actor, res fact.Result, do func(*fact.Event)) func(*world, *tree.Brief) {
		return func(w *world, b *tree.Brief) {
			e := w.result(b, res, w.Git.Head)
			e.By = by
			if do != nil {
				do(&e)
			}
			w.add(b, e, by)
		}
	}
	for name, c := range map[string]struct {
		do   func(*world, *tree.Brief)
		code string
	}{
		"nothing between":          {func(*world, *tree.Brief) {}, ""},
		"it failed for the author": {stop(ada, fact.Fail, nil), "own-brief"},
		"it failed for the other":  {stop(verifier, fact.Fail, nil), "own-brief"},
		"it failed on that day":    {stop(ada, fact.Fail, func(e *fact.Event) { e.At, e.DateOnly = t0.Truncate(24*time.Hour), true }), "own-brief"},
		"it was held":              {stop(verifier, fact.Held, nil), "own-brief"},
		"held, and not said where": {stop(ada, fact.Held, func(e *fact.Event) { e.Run.Checks = nil }), "own-brief"},
		"it failed twice, the other ran between": {func(w *world, b *tree.Brief) {
			stop(ada, fact.Fail, nil)(w, b)
			w.ran(b, verifier, "1", "2")
			stop(ada, fact.Fail, nil)(w, b)
		}, "own-brief"},
		"one of the two":           {stop(ada, fact.Held, func(e *fact.Event) { e.Run.Checks = e.Run.Checks[:1] }), ""},
		"it failed in other words": {stop(ada, fact.Fail, func(e *fact.Event) { e.Run.Checks[0].Hash, e.Run.Checks[1].Hash = weak.Hash(), weak.Hash() }), "own-brief"},
	} {
		w, b := writtenBy(ada)
		w.ran(b, verifier, "1", "2")
		c.do(w, b)
		w.ran(b, ada, "1", "2")
		if v := Decide(w.Tree, b.ID, fact.Verified); (v.Result == fact.Pass) != (c.code == "") || c.code != "" && !has(v.Reasons, c.code) {
			t.Errorf("%s: %s %v", name, v.Result, v.Reasons)
		}
	}
	day := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	if got := lastMoment(&fact.Event{At: day, DateOnly: true}); !got.After(day.Add(23*time.Hour)) || !got.Before(day.Add(24*time.Hour)) || lastMoment(&fact.Event{At: day}) != day {
		t.Errorf("a day ends at %s", got)
	}
}

func TestAConditionIsNoReason(t *testing.T) {
	for _, why := range []string{"it is fine if/when the build is green", "it is fine as long as the build is green", "it is fine, pending a second look", "it is fine subject to a rerun",
		"it is fine, on condition that eve looks", "it is fine in case eve agrees", "it is fine only-if green", "it is fine after a rerun", "it is fine, please run check 2 again", "I looked, however check 2 is odd", "it is fine and should be run again",
		"it is fine depending on the build", "it is fine, waiting for the device", "it is fine in the event that eve agrees", "it is fine, run check 2 first", "it is fine, a second look is needed",
		"it is fine, rerun check 2", "it is fine for now", "it is fine, with one proviso", "it is fine on the understanding that eve looks", "it is fine, but for a doubt", "it is fine, with doubts"} {
		if !conditional(why) {
			t.Errorf("taken for a reason: %s", why)
		}
	}
	for _, why := range []string{"no other verifier has the device", "nobody else was awake, and I watched it", "only ada can reach the lab"} {
		if conditional(why) {
			t.Errorf("not taken for a reason: %s", why)
		}
	}
}

// Only the scope that has to give a reason takes one: to any other yes it is something more.
func TestAReasonIsTakenWhereOneIsAsked(t *testing.T) {
	w := newWorld()
	digest := fact.Digest([]string{"x"})
	for scope, want := range map[string]fact.Result{scopeOwnBrief + " " + digest: fact.Pass, scopeOwnBrief: fact.Held, scopeDelivery: fact.Held, scopeDelivery + " " + digest: fact.Held,
		scopeCheckChange + " " + digest: fact.Held, scopeUnshown + " " + digest: fact.Held, scopeDesign: fact.Held} {
		ds := New(w.Tree).approval("approve x/1 " + scope + " because it is small")
		if len(ds) == 0 || ds[0].verdict != want || (ds[0].reason != "") != (want == fact.Pass) {
			t.Errorf("%s: %+v, want %s", scope, ds, want)
		}
	}
}

// What cannot be told is said, once for all of them.
func TestVerifiedByWhomIsSaid(t *testing.T) {
	for _, author := range []fact.Actor{{}, adasAddress} {
		w, b := writtenBy(author)
		w.ran(b, ada, "1", "2")
		if fs := Unplaced(w.Tree); len(fs) != 0 {
			t.Errorf("%v, before it is verified: %v", author, fs)
		}
		w.state(b, fact.Verified)
		fs := Unplaced(w.Tree)
		if len(fs) != 1 || fs[0].Sev != tree.Notice || !strings.Contains(fs[0].Msg, "x/01") || strings.Contains(fs[0].Msg, "x/02") {
			t.Errorf("%v: got %v", author, fs)
		}
	}
}

// On a table anybody can type who made a run, so it is by whoever wrote the line.
func TestATypedRunnerIsNobody(t *testing.T) {
	w := newWorld()
	b := w.brief("1", nil)
	e := w.result(b, fact.Pass, w.Git.Head)
	e.By = verifier
	w.add(b, e, ada)
	for native, want := range map[bool]fact.Actor{true: verifier, false: ada} {
		b.Stream.Native = native
		if who := New(w.Tree).subject(b).madeBy(&b.Events[0]); len(who) != 1 || who[0].Same(want) != fact.Pass {
			t.Errorf("records %v: made by %v, want %v", native, who, want)
		}
	}
}

// An address that wrote a finished brief may be somebody else's, so the history shows more than one account.
func TestAnAddressMayBeAnotherAccount(t *testing.T) {
	w := newWorld()
	other := w.brief("02", nil)
	w.push(adasAddress, other.Path)
	w.state(other, fact.Verified)
	b := w.brief("01", nil)
	w.push(ada, b.Path)
	w.deliver(b, builder)
	w.state(b, fact.Implemented)
	w.ran(b, ada, "1")
	if v := Decide(w.Tree, b.ID, fact.Verified); !has(v.Reasons, "own-brief") {
		t.Errorf("the history shows one account and one address: %s %v", v.Result, v.Reasons)
	}
}

// Who took it that the author alone verified a brief, and why, is shown for as long as that is so.
func TestTheAcceptedRunsAreShown(t *testing.T) {
	const why = "no other verifier has the device"
	w, b := writtenBy(ada)
	w.say(b, reviewer, "an issue to talk on")
	w.ran(b, ada, "1", "2")
	_, line, _ := New(w.Tree).subject(b).acceptedOwn(ada, New(w.Tree).subject(b).proofs())
	said := w.say(b, mallory, line+" because "+why)
	events, _ := Flip(w.Tree, verifier)
	var e fact.Event
	for _, x := range events {
		if x.State != nil && x.State.To == fact.Verified {
			e = x
		}
	}
	if e.State == nil || !strings.Contains(e.State.Why, "mallory accepted that because "+why) {
		t.Fatalf("the change to verified does not say it: %+v", e.State)
	}
	if fs := ByAuthorAlone(w.Tree); len(fs) != 0 {
		t.Errorf("it is not verified yet: %v", fs)
	}
	w.add(b, e, verifier)
	shows := func(when, want string) {
		t.Helper()
		fs := ByAuthorAlone(w.Tree)
		if len(fs) != 1 || fs[0].Brief != b.ID || fs[0].Sev != tree.Notice || !strings.Contains(fs[0].Msg, "nobody but a person, who wrote it,") || strings.Contains(fs[0].Msg, ada.Login) || strings.Contains(fs[0].Msg, "mallory") || !strings.Contains(fs[0].Msg, want) {
			t.Errorf("%s: %v", when, fs)
		}
	}
	shows("read from the comment", "verified this brief; a person accepted that because "+why)
	if v, despite := New(w.Tree).Closure(b); v.Result != fact.Pass || len(despite) != 1 || !strings.Contains(despite[0].Detail, why) {
		t.Errorf("the proof: %v, in spite of %v", v, despite)
	}
	forge := w.Forge
	w.Forge = nil
	shows("without the forge", "a person accepted that because "+why+" (as recorded then; the comment was not read now)")
	last := &b.Events[len(b.Events)-1]
	w.state(b, fact.Done)
	shows("without the forge, and done since", "a person accepted that because "+why+" (as recorded then")
	w.Forge = forge
	body := said.Body
	said.Body = "thank you"
	shows("with the comment gone, and its word on record", "no comment of a person accepts")
	w.Forge, said.Body = nil, body
	last.State.Why = "every requirement holds"
	shows("without the forge, and no word of it on record", "was not read")
	w.Forge = forge
	said.Body = "thank you"
	shows("with the comment gone", "no comment of a person accepts")
	w.ran(b, verifier, "1")
	if fs := ByAuthorAlone(w.Tree); len(fs) != 0 {
		t.Errorf("somebody else has run one since: %v", fs)
	}
}
