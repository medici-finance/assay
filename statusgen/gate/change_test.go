package gate

import (
	"errors"
	"io/fs"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

func TestHistoryIsAppendOnly(t *testing.T) {
	for name, attack := range map[string]func(b *tree.Brief){
		"remove the failure": func(b *tree.Brief) { b.Events = b.Events[:len(b.Events)-1] },
		"turn it into a pass": func(b *tree.Brief) {
			r := *b.Events[len(b.Events)-1].Run
			r.Checks = slices.Clone(r.Checks)
			r.Checks[0].Result, r.Verdict = fact.Pass, fact.Pass
			b.Events[len(b.Events)-1].Run = &r
		},
		"date it earlier":  func(b *tree.Brief) { b.Events[len(b.Events)-1].At = t0 },
		"sign it afresh":   func(b *tree.Brief) { b.Events[len(b.Events)-1].By = builder },
		"rename its basis": func(b *tree.Brief) { b.Events[len(b.Events)-1].Basis = fact.Imported },
		"remove one of two": func(b *tree.Brief) {
			b.Events = slices.Delete(b.Events, 1, 2)
		},
		"remove everything": func(b *tree.Brief) { b.Events = nil },
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			b := w.brief("1", nil)
			w.deliver(b, builder)
			e := w.result(b, fact.Fail, w.Git.Head)
			w.add(b, e, verifier)
			w.add(b, e, verifier) // the same words twice are two events
			w = w.branch()
			attack(w.ByID["x/1"])
			stopped(t, w, "history-rewritten")
		})
	}
	w := newWorld()
	b := w.brief("1", nil)
	w.deliver(b, builder)
	w = w.branch()
	w.Streams[0].Briefs, w.ByID = nil, nil
	stopped(t, w, "history-rewritten")
}

func TestAddedEventsMustMatchWhatHappened(t *testing.T) {
	for name, attack := range map[string]struct {
		code string
		do   func(w *world, b *tree.Brief)
	}{
		"an imported state": {"basis-not-on-base", func(w *world, b *tree.Brief) {
			w.add(b, fact.Event{Kind: fact.KState, Basis: fact.Imported, State: &fact.StateChange{To: fact.Done}}, writer)
		}},
		"an inferred delivery": {"basis-not-on-base", func(w *world, b *tree.Brief) {
			w.add(b, fact.Event{Kind: fact.KDelivery, Basis: fact.Inferred, Delivery: &fact.Delivery{Merge: hash(1)}}, writer)
		}},
		"a state with nothing behind it": {"no-delivery", func(w *world, b *tree.Brief) { w.state(b, fact.Implemented) }},
		"a later state hiding a false one": {"check-not-run", func(w *world, b *tree.Brief) {
			w.deliver(b, builder)
			w.state(b, fact.Verified)
			w.state(b, fact.Implemented)
		}},
		"a state that does not exist": {"bad-status", func(w *world, b *tree.Brief) { w.state(b, "finished") }},
		"a merge nothing ties to the brief": {"delivery-unproven", func(w *world, b *tree.Brief) {
			w.add(b, fact.Event{Kind: fact.KDelivery, By: writer, Delivery: &fact.Delivery{Merge: hash(1), PR: 3}}, writer)
		}},
		"a delivery under the wrong pull request": {"delivery-mismatch", func(w *world, b *tree.Brief) {
			w.deliver(b, builder)
			b.Events[0].Delivery.PR = 3
		}},
		"a delivery that has not landed": {"not-landed", func(w *world, b *tree.Brief) {
			w.Git.ByHash["loose"] = &tree.Commit{Hash: "loose", Briefs: []fact.ID{b.ID}}
			w.add(b, fact.Event{Kind: fact.KDelivery, By: writer, Delivery: &fact.Delivery{Merge: "loose"}}, writer)
		}},
		"a delivery nobody can find": {"delivery-unplaced", func(w *world, b *tree.Brief) {
			w.add(b, fact.Event{Kind: fact.KDelivery, By: writer, Delivery: &fact.Delivery{Merge: "gone"}}, writer)
		}},
		"a pull request body edited after its merge": {"delivery-unproven", func(w *world, b *tree.Brief) {
			c := w.deliver(b, builder)
			c.Briefs = nil
			w.Forge.PRs[c.PR].BodyEdited = c.At.Add(time.Hour)
		}},
		"a pull request that names several briefs": {"delivery-unproven", func(w *world, b *tree.Brief) {
			c := w.deliver(b, builder)
			c.Briefs = nil
			w.Forge.PRs[c.PR].Briefs = []fact.ID{b.ID, "x/2"}
		}},
		"a brief of the same number elsewhere": {"delivery-mismatch", func(w *world, b *tree.Brief) {
			c := w.deliver(b, builder)
			c.Briefs = nil
			w.Forge.PRs[c.PR].Briefs = []fact.ID{"other:x:1"}
		}},
		"a run on a branch": {"not-landed", func(w *world, b *tree.Brief) {
			w.Git.ByHash["loose"] = &tree.Commit{Hash: "loose"}
			w.add(b, w.result(b, fact.Pass, "loose"), verifier)
		}},
		"a run somebody else committed": {"actor-forged", func(w *world, b *tree.Brief) {
			w.add(b, w.result(b, fact.Pass, hash(1)), builder)
		}},
		"an event from the future": {"future-event", func(w *world, b *tree.Brief) {
			w.add(b, fact.Event{Kind: fact.KNote, By: writer, Note: "x", At: w.Now.Add(time.Hour)}, writer)
		}},
		"an event for another brief": {"bad-event", func(w *world, b *tree.Brief) {
			w.add(b, fact.Event{Kind: fact.KNote, By: writer}, writer).Brief = "x/2"
		}},
		"two payloads in one event": {"bad-event", func(w *world, b *tree.Brief) {
			w.add(b, fact.Event{Kind: fact.KState, By: writer, State: &fact.StateChange{To: fact.Todo}, Run: &fact.Run{}}, writer)
		}},
		"a payload its kind does not name": {"bad-event", func(w *world, b *tree.Brief) {
			w.add(b, fact.Event{Kind: fact.KNote, By: writer, State: &fact.StateChange{To: fact.Done}}, writer)
		}},
		"an approval nobody gave": {"no-such-comment", func(w *world, b *tree.Brief) {
			w.say(b, ada, "hello")
			w.approval(b, &tree.Comment{ID: 5}, scopeDesign)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			w.brief("1", nil)
			w = w.branch()
			// Merges made below count as already landed, unless they are loose.
			attack.do(w, w.ByID["x/1"])
			w.Base.Rev = w.Git.Head
			stopped(t, w, attack.code)
		})
	}
}

// The base is the merge base: what others landed on main since is not this change's doing.
func TestOthersWorkIsNotBlamedOnTheChange(t *testing.T) {
	w := newWorld()
	b := w.brief("1", nil)
	w.brief("2", nil)
	w.deliver(b, builder)
	mine := w.branch()
	mine.push(builder, "docs/a.md")
	// Main moves on: another change edits x/1's checks and finishes x/2.
	b.Checks[0].Run = "something else"
	clean(t, mine)
	if mine.ByID["x/1"].Checks[0].Run == "something else" {
		t.Fatal("the fixture shares checks between trees")
	}
}

func TestImportedStates(t *testing.T) {
	imported := func(to fact.Status, basis fact.Basis) (*world, *tree.Brief) {
		w := newWorld()
		b := w.brief("1", nil)
		w.add(b, fact.Event{Kind: fact.KState, Basis: basis, State: &fact.StateChange{To: to}}, writer)
		return w, b
	}
	w, b := imported(fact.Done, fact.Imported)
	allowed(t, w, b.ID, fact.Done)
	allowed(t, w, b.ID, fact.Verified)
	clean(t, w.branch())
	w, b = imported(fact.Verified, fact.Imported)
	refused(t, w, b.ID, fact.Done, "review-unproven")
	w, b = imported(fact.Done, fact.Inferred)
	allowed(t, w, b.ID, fact.Done)
	guardedBrief(b)
	refused(t, w, b.ID, fact.Done, "needs-human")

	w, b = imported(fact.Withdrawn, fact.Imported)
	guardedBrief(b)
	allowed(t, w, b.ID, fact.Withdrawn)

	w, b = imported(fact.Done, fact.Imported)
	refused(t, w, b.ID, fact.Blocked, "blocked-after-done")
	w, b = imported(fact.Implemented, fact.Imported)
	allowed(t, w, b.ID, fact.Blocked)

	// A note about a result already read as unknown hides nothing; any other gap might.
	for why, ok := range map[string]bool{"result-prose: row 1": true, "outcome-disagrees: row 1": true, "files-word: do": true, "files-word": false, "file-word: do": false, "run-undated: a run has no date": true, "run-undated": false, "result-prose": false, "a link": false} {
		w.Gaps = []tree.Gap{{Path: b.Path, Why: why}}
		if got := Decide(w.Tree, b.ID, fact.Todo).Result == fact.Pass; got != ok {
			t.Errorf("%s: %v", why, got)
		}
		w.Gaps[0].Blocks = true
		refused(t, w, b.ID, fact.Todo, "unreadable")
	}

	for _, why := range []string{"run-undated: a run has no date", "outcome-unplaced: x"} {
		for i, gaps := range [][]string{{why}, {why, "a link"}, {"a link", why}} {
			w.Gaps = nil
			for _, g := range gaps {
				w.Gaps = append(w.Gaps, tree.Gap{Path: b.Path, Why: g})
			}
			if got := Decide(w.Tree, b.ID, fact.Todo).Result == fact.Pass; got != (i == 0) {
				t.Errorf("%v: %v", gaps, got)
			}
			refused(t, w, b.ID, fact.Verified, "unreadable") // it may be the run that failed
		}
	}

	// An outcome that may repeat a run matters only while it can change the last answer.
	for name, c := range map[string]struct {
		r     fact.Result
		later time.Duration
		why   string
		ok    bool
	}{
		"agrees":                    {fact.Pass, 0, "outcome-unplaced: old.json may repeat a run", true},
		"fail, run again later":     {fact.Fail, 48 * time.Hour, "outcome-unplaced: old.json may repeat a run", true},
		"fail, and nothing since":   {fact.Fail, 0, "outcome-unplaced: old.json may repeat a run", false},
		"fail, within the same day": {fact.Fail, 20 * time.Hour, "outcome-unplaced: old.json may repeat a run", false},
		"held, and nothing since":   {fact.Held, 0, "outcome-unplaced: old.json may repeat a run", false},
		"no such record":            {fact.Pass, 48 * time.Hour, "outcome-unplaced: other.json may repeat a run", false},
		"no date":                   {fact.Pass, 48 * time.Hour, "run-undated: old.json", false},
	} {
		w := newWorld()
		b := w.brief("1", nil)
		w.deliver(b, builder)
		old := w.result(b, c.r, w.Git.Head)
		old.Basis = fact.Imported
		w.add(b, old, verifier).Src = "old.json"
		if c.later > 0 {
			again := w.result(b, fact.Pass, w.Git.Head)
			again.Basis, again.At = fact.Imported, b.Events[len(b.Events)-1].At.Add(c.later)
			w.add(b, again, verifier)
		}
		w.Gaps = []tree.Gap{{Path: b.Path, Why: c.why}}
		if got := !has(Decide(w.Tree, b.ID, fact.Verified).Reasons, "unreadable"); got != c.ok {
			t.Errorf("%s: %v", name, got)
		}
		w.Gaps = append(w.Gaps, tree.Gap{Path: b.Path, Why: "a link"})
		refused(t, w, b.ID, fact.Verified, "unreadable")
	}

	// Only a whole commit id names a commit: whoever wants can make another one that starts the same.
	w = newWorld()
	b = w.brief("1", nil)
	c := w.deliver(b, builder)
	c.Hash, w.Git.ByHash["feedbee1"+c.Hash] = "feedbee1"+c.Hash, c
	delete(w.Git.ByHash, c.Hash[8:])
	w.Git.Commits[0].Parents = []string{c.Hash}
	b.Events[0].Delivery.Merge, w.Forge.PRs[c.PR].Merge = c.Hash, c.Hash
	e := w.result(b, fact.Pass, "feedbee1")
	e.Basis = fact.Imported
	w.add(b, e, verifier)
	refused(t, w, b.ID, fact.Verified, "run-unplaced")

	// Reopening ends the old state; it cannot be returned to for free.
	w, b = imported(fact.Done, fact.Imported)
	w.state(b, fact.Todo)
	refused(t, w, b.ID, fact.Done, "no-delivery")

	// An import that arrives with the change is no past at all.
	w, _ = imported(fact.Implemented, fact.Imported)
	w = w.branch()
	b = w.ByID["x/1"]
	w.add(b, fact.Event{Kind: fact.KState, Basis: fact.Imported, State: &fact.StateChange{To: fact.Done}}, writer)
	refused(t, w, b.ID, fact.Done, "check-not-run")
}

func TestUnconvertedStreamMovesWithItsTable(t *testing.T) {
	w := newWorld()
	b := w.brief("1", nil)
	b.Stream.Native = false
	w.add(b, fact.Event{Kind: fact.KState, Basis: fact.Imported, State: &fact.StateChange{To: fact.Implemented}}, writer)
	w = w.branch()
	b = w.ByID["x/1"]
	clean(t, w)
	b.Events[0].State = &fact.StateChange{To: fact.Done}
	w.fold()
	stopped(t, w, "no-delivery")
}

// Converting a stream takes the old tables out of its files and keeps them as notes.
func TestANoteQuotesWhatWasConverted(t *testing.T) {
	const (
		head   = "| # | Brief | Wave | Effort | Status | Verified | Reviewed |\n"
		mine   = "| 1 | [a](brief-1.md) | 1 | M | done | yes, by phone | — |\n"
		theirs = "| 2 | [b](brief-2.md) | 1 | M | done | yes, by post | — |\n"
		verify = "| # | Command | Expect |\n|---|---|---|\n| 1 | `true` | exit 0 |\n"
		ran    = "| # | Command | Result | Date | Runner |\n|---|---|---|---|---|\n| 1 | `true` | not approved | 2026-01-02 | ada |\n"
	)
	files := map[string]string{
		"docs/streams/x/README.md":  "# x\n\n" + head + "|---|---|---|---|---|---|---|\n" + mine + theirs,
		"docs/streams/x/brief-1.md": "---\nbrief: x/1\n---\n# a\n\n## Verify\n\n" + verify + "\n## Evidence\n\nIt is not approved.\n\n" + ran,
	}
	note := func(text string, edit func(*fact.Event)) fact.Event {
		e := fact.Event{V: 1, Kind: fact.KNote, Brief: "x/1", Basis: fact.Imported, Note: text}
		if edit != nil {
			edit(&e)
		}
		return e
	}
	for name, c := range map[string]struct {
		e      fact.Event
		change func(*world)
		code   string // "" = it is kept
	}{
		"its checks":              {e: note(verify, nil)},
		"its runs":                {e: note(ran, nil)},
		"its row":                 {e: note(head+mine, nil)},
		"another brief's row":     {note(head+theirs, nil), nil, "basis-not-on-base"},
		"invented text":           {note(strings.Replace(ran, "not approved", "pass", 1), nil), nil, "basis-not-on-base"},
		"half a sentence":         {note("approved", nil), nil, "basis-not-on-base"},
		"half a cell":             {note(strings.Replace(ran, "not approved", "approved", 1), nil), nil, "basis-not-on-base"},
		"some lines of a table":   {note("| 1 | `true` | exit 0 |\n", nil), nil, "basis-not-on-base"},
		"text that is no table":   {note("It is not approved.\n", nil), nil, "basis-not-on-base"},
		"nothing":                 {note("", nil), nil, "basis-not-on-base"},
		"only spaces":             {note(" \n", nil), nil, "basis-not-on-base"},
		"for another brief":       {note(verify, func(e *fact.Event) { e.Brief = "x/2" }), nil, "basis-not-on-base"},
		"that says who":           {note(verify, func(e *fact.Event) { e.By = ada }), nil, "basis-not-on-base"},
		"that says when":          {note(verify, func(e *fact.Event) { e.At = t0 }), nil, "basis-not-on-base"},
		"that names a commit":     {note(verify, func(e *fact.Event) { e.Commit = hash(1) }), nil, "basis-not-on-base"},
		"with a state in it":      {note(verify, func(e *fact.Event) { e.State = &fact.StateChange{To: fact.Done} }), nil, "basis-not-on-base"},
		"a state that quotes":     {note(verify, func(e *fact.Event) { e.Kind, e.State = fact.KState, &fact.StateChange{To: fact.Done} }), nil, "basis-not-on-base"},
		"called inferred":         {note(verify, func(e *fact.Event) { e.Basis = fact.Inferred }), nil, "basis-not-on-base"},
		"converted long ago":      {note(verify, nil), func(w *world) { w.Base.Streams[0].Native = true }, "basis-not-on-base"},
		"a brief new here":        {note(verify, nil), func(w *world) { w.Base.ByID, w.Base.Streams[0].Briefs = nil, nil }, "basis-not-on-base"},
		"old files not to be had": {note(verify, nil), func(w *world) { w.Base.ReadBy(func(string) ([]byte, error) { return nil, fs.ErrPermission }) }, "base-unread"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			w.brief("1", nil)
			w.Streams[0].Native = false
			w = w.branch()
			w.Streams[0].Native = true
			w.Base.ReadBy(func(p string) ([]byte, error) {
				if s, ok := files[p]; ok {
					return []byte(s), nil
				}
				return nil, fs.ErrNotExist
			})
			if c.change != nil {
				c.change(w)
			}
			b := w.ByID["x/1"]
			b.Events = append(b.Events, c.e)
			w.fold()
			if c.code == "" {
				onlyConversion(t, w)
			} else {
				stopped(t, w, c.code)
			}
		})
	}
}

func TestOldDeliveriesAndReopenedWork(t *testing.T) {
	for _, c := range []struct {
		basis fact.Basis
		from  fact.Status
		moves bool
	}{{fact.Imported, "", true}, {fact.Imported, fact.InProgress, true}, {fact.Imported, fact.Done, false}, {fact.Recorded, "", false}} {
		w := newWorld()
		b := w.brief("1", nil)
		w.merge(b, builder)
		w.add(b, fact.Event{Kind: fact.KState, Basis: c.basis, By: writer, State: &fact.StateChange{To: fact.Todo, From: c.from}}, writer)
		evs, _ := Reconcile(w.Tree, writer)
		if len(evs) == 0 || (evs[len(evs)-1].Kind == fact.KState) != c.moves {
			t.Errorf("%+v: wrote %v", c, evs)
		}
	}
}

// A message listing several briefs backs a delivery someone recorded, and never makes one.
func TestSharedMergeIsNotReconciled(t *testing.T) {
	w := newWorld()
	b := w.brief("1", nil)
	w.merge(b, builder).Briefs = []fact.ID{"x/2", b.ID}
	evs, skips := Reconcile(w.Tree, writer)
	if len(evs) != 0 || len(skips) != 1 || !has(skips[0].Verdict.Reasons, "delivery-unproven") {
		t.Errorf("wrote %v, skipped %+v", evs, skips)
	}
	w = newWorld()
	b = w.brief("1", nil)
	w.deliver(b, builder).Briefs = []fact.ID{"x/2", b.ID}
	allowed(t, w, b.ID, fact.Implemented)
}

// A write is planned on the working tree, so what landed before it has landed for it too.
func TestAPlannedWriteSeesWhatLanded(t *testing.T) {
	w := newWorld()
	b := w.brief("2", guardedBrief)
	w.merge(b, builder)
	next := *w.Tree
	next.Base = w.Tree
	if got, want := New(&next).main(), w.Git.Head; got != want || want == "" {
		t.Fatalf("the plan is judged at %q, want %q", got, want)
	}
	for _, f := range Transitions(&next) {
		t.Errorf("nothing changed, yet %s: %s", f.Rule, f.Msg)
	}
}

func TestReconcileAndFlip(t *testing.T) {
	w := newWorld()
	b := w.brief("1", nil)
	g := w.brief("2", guardedBrief)
	part := w.brief("3", func(b *tree.Brief) {
		b.Meta = map[string]any{"delivery": []any{map[string]any{"in": "app#999", "covers": "partial"}}}
	})
	c := w.merge(b, builder)
	w.merge(g, builder)
	w.merge(part, builder)
	pc := w.Git.Delivered[part.ID][0]
	delete(w.Forge.PRs, pc.PR)
	pc.PR = 999
	docs := w.merge(b, verifier) // an evidence change names the brief but brings no code
	docs.Code = false

	evs, skips := Reconcile(w.Tree, writer)
	kinds := map[fact.ID][]fact.Kind{}
	for _, e := range evs {
		kinds[e.Brief] = append(kinds[e.Brief], e.Kind)
	}
	want := map[fact.ID][]fact.Kind{"x/1": {fact.KDelivery, fact.KState}, "x/2": {fact.KDelivery}}
	if !reflect.DeepEqual(kinds, want) {
		t.Fatalf("reconcile wrote %v, want %v", kinds, want)
	}
	if evs[0].Delivery.Merge != c.Hash || evs[0].Delivery.Author != builder {
		t.Errorf("delivery %+v", evs[0].Delivery)
	}
	if len(skips) != 1 || skips[0].Brief != "x/2" || !has(skips[0].Verdict.Reasons, "needs-ruling") {
		t.Errorf("skips %+v", skips)
	}
	land := func(evs []fact.Event) {
		w2 := w.branch()
		for _, e := range evs {
			w2.add(w2.ByID[e.Brief], e, writer)
		}
		clean(t, w2)
		for _, e := range evs {
			w.add(w.ByID[e.Brief], e, writer)
		}
	}
	land(evs)
	if again, _ := Reconcile(w.Tree, writer); len(again) != 0 { // x/2 still waits for its ruling
		t.Errorf("a second reconcile wrote %v", again)
	}

	if evs, _ := Flip(w.Tree, writer); len(evs) != 0 {
		t.Errorf("flipped with no run: %v", evs)
	}
	w.pass(b)
	evs, skips = Flip(w.Tree, writer)
	if len(evs) != 1 || evs[0].State.To != fact.Verified || len(skips) != 1 || skips[0].To != fact.Done {
		t.Fatalf("flip wrote %v, skipped %v", evs, skips)
	}
	land(evs)
	w.review(b, reviewer)
	evs, _ = Flip(w.Tree, writer)
	pr := w.Forge.PRs[c.PR]
	want2 := fact.Approval{Repo: repo, Issue: c.PR, Scope: scopeReview, Verdict: fact.Pass}
	if len(evs) != 2 || evs[0].Kind != fact.KReview || evs[0].By != reviewer || evs[0].Commit != pr.HeadSHA || *evs[0].Approval != want2 || evs[1].State.To != fact.Done {
		t.Fatalf("flip wrote %+v", evs)
	}
	for name, forge := range map[string]func(*fact.Event){
		"by another reviewer": func(e *fact.Event) { e.By = ada },
		"by the author":       func(e *fact.Event) { e.By = builder },
		"of another commit":   func(e *fact.Event) { e.Commit = "head" },
		"of another pull request": func(e *fact.Event) {
			e.Approval = &fact.Approval{Repo: repo, Issue: 3, Scope: scopeReview, Verdict: fact.Pass}
		},
		"in another repository": func(e *fact.Event) {
			e.Approval = &fact.Approval{Repo: "acme/other", Issue: c.PR, Scope: scopeReview, Verdict: fact.Pass}
		},
		"at another time": func(e *fact.Event) { e.At = e.At.Add(time.Second) },
	} {
		w2, e := w.branch(), evs[0]
		forge(&e)
		w2.add(w2.ByID[b.ID], e, writer)
		if !Refused(Transitions(w2.Tree)) {
			t.Errorf("a review %s was accepted", name)
		}
	}
	land(evs)

	// A guarded brief moves only on the human's comment, which the planner puts on record.
	w.say(g, ada, "approve x/2")
	evs, _ = Reconcile(w.Tree, writer)
	if len(evs) != 1 || evs[0].Brief != "x/2" || evs[0].State.To != fact.Implemented {
		t.Fatalf("reconcile wrote %v once the ruling came", evs)
	}
	land(evs)
	w.pass(g)
	w.review(g, reviewer)
	evs, skips = Flip(w.Tree, writer)
	var got []fact.Kind
	for _, e := range evs {
		got = append(got, e.Kind)
	}
	if !slices.Equal(got, []fact.Kind{fact.KState, fact.KApproval, fact.KState}) {
		t.Fatalf("flip wrote %v, skipped %+v", got, skips)
	}
	land(evs)

	// Reopened work is not finished again by its old delivery.
	w.state(b, fact.Todo)
	if evs, _ := Reconcile(w.Tree, writer); len(evs) != 0 {
		t.Errorf("a reopened brief was moved by its old delivery: %v", evs)
	}
}

func TestConvertedCheckChange(t *testing.T) {
	form := func(b *tree.Brief, commit, rows string) string {
		return "Approve acceptance-transition v2\nrepo=" + repo + "\nbrief=" + b.Path + "\nlink=1\namendment=" + commit + "\nrows=" + rows
	}
	start := func(by fact.Actor, rows string) (*world, *tree.Brief, *tree.Comment) {
		w := newWorld()
		b := w.brief("1", nil)
		w.deliver(b, builder)
		amend := w.push(builder)
		w.say(b, by, form(b, amend.Hash, rows))
		b.DecisionIssue = 0
		w.Forge.Issues[7].Body = "<!-- acceptance-transition: " + b.Path + " -->"
		c := first(w.Forge.Issues[7].Comments)
		w.add(b, fact.Event{Kind: fact.KCheckChange, Basis: fact.Imported, Commit: amend.Hash, Change: &fact.CheckChange{Check: "1"}}, writer)
		w.add(b, fact.Event{Kind: fact.KApproval, Basis: fact.Imported, Commit: amend.Hash,
			Approval: &fact.Approval{Repo: repo, Issue: 7, Comment: c.ID, Scope: scopeCheckChange}}, writer)
		w.pass(b)
		return w, b, c
	}
	w, b, _ := start(ada, "1:Command,2")
	allowed(t, w, b.ID, fact.Verified)
	w.add(b, w.result(b, fact.Pass, hash(2)), verifier) // the delivery, before the check changed
	b.Events = append(b.Events[:3:3], b.Events[4:]...)
	refused(t, w, b.ID, fact.Verified, "check-stale")

	// A change that leaves the brief alone is not blamed for it.
	w, _, _ = start(ada, "2")
	clean(t, w.branch())

	// A converted state does not excuse it either.
	w, b, _ = start(ada, "2")
	w.add(b, fact.Event{Kind: fact.KState, Basis: fact.Imported, State: &fact.StateChange{To: fact.Done}}, writer)
	refused(t, w, b.ID, fact.Done, "approval-elsewhere")
	refused(t, w, b.ID, fact.Verified, "approval-elsewhere")
	allowed(t, w, b.ID, fact.Implemented)

	for name, c := range map[string]struct {
		code string
		do   func(w *world, b *tree.Brief, c *tree.Comment)
	}{
		"no forge":          {"forge-unread", func(w *world, b *tree.Brief, c *tree.Comment) { w.Forge = nil }},
		"by an app":         {"not-human", func(w *world, b *tree.Brief, c *tree.Comment) { c.Author = reviewer }},
		"by a stranger":     {"not-mapped", func(w *world, b *tree.Brief, c *tree.Comment) { c.Author = mallory }},
		"edited":            {"comment-edited", func(w *world, b *tree.Brief, c *tree.Comment) { c.Edited = true }},
		"for members only":  {"comment-internal", func(w *world, b *tree.Brief, c *tree.Comment) { c.Internal = true }},
		"of another row":    {"approval-elsewhere", func(w *world, b *tree.Brief, c *tree.Comment) { c.Body = form(b, b.Events[1].Commit, "2,11") }},
		"of another commit": {"approval-elsewhere", func(w *world, b *tree.Brief, c *tree.Comment) { c.Body = form(b, hash(1), "1") }},
		"with a line twice": {"approval-elsewhere", func(w *world, b *tree.Brief, c *tree.Comment) { c.Body += "\nrows=1" }},
		"of no commit": {"change-unproven", func(w *world, b *tree.Brief, c *tree.Comment) {
			b.Events[1].Commit, b.Events[2].Commit = "", ""
			c.Body = form(b, "", "1")
		}},
		"declined": {"approval-elsewhere", func(w *world, b *tree.Brief, c *tree.Comment) {
			c.Body = "Decline" + strings.TrimPrefix(c.Body, "Approve")
		}},
		"in free words":        {"approval-elsewhere", func(w *world, b *tree.Brief, c *tree.Comment) { c.Body = "approve x/1" }},
		"on an unmarked issue": {"approval-elsewhere", func(w *world, b *tree.Brief, c *tree.Comment) { w.Forge.Issues[7].Body = "" }},
		"taken back":           {"approval-refused", func(w *world, b *tree.Brief, c *tree.Comment) { w.say(b, ada, "reject x/1 check-change") }},
		"for another change":   {"change-unproven", func(w *world, b *tree.Brief, c *tree.Comment) { b.Events[2].Commit = hash(1) }},
		"with no approval":     {"change-unproven", func(w *world, b *tree.Brief, c *tree.Comment) { b.Events = append(b.Events[:2:2], b.Events[3:]...) }},
		"of an unknown row":    {"approval-elsewhere", func(w *world, b *tree.Brief, c *tree.Comment) { b.Events[1].Change.Check = "" }},
	} {
		t.Run(name, func(t *testing.T) {
			w, b, cm := start(ada, "1")
			allowed(t, w, b.ID, fact.Verified)
			c.do(w, b, cm)
			refused(t, w, b.ID, fact.Verified, c.code)
		})
	}
}

// onlyConversion: nothing is wrong with the change but that it converts, which its owner answers for.
func onlyConversion(t *testing.T, w *world) {
	t.Helper()
	fs := Transitions(w.Tree)
	if len(fs) != 1 || fs[0].Rule != "gate-conversion" || fs[0].Sev != tree.Problem || fs[0].Unknown {
		t.Errorf("want the conversion finding alone: %v", fs)
	}
}

// Once a repository keeps records, every stream in it does, and none goes back to a table.
func TestTheStoreOnlyMovesForward(t *testing.T) {
	start := func(native bool) *world {
		w := newWorld()
		w.brief("1", nil)
		w.Streams[0].Native = native
		return w.branch()
	}
	stream := func(name string, native bool) *tree.Stream {
		return &tree.Stream{Name: name, Path: "docs/streams/" + name, Native: native}
	}

	w := start(false)
	w.Streams = append(w.Streams, stream("y", false))
	clean(t, w) // nothing is converted yet

	w = start(true)
	w.Streams = append(w.Streams, stream("y", true))
	clean(t, w)
	w.Streams[1].Native = false
	stopped(t, w, "not-records")
	w.Streams, w.Archived = w.Streams[:1], w.Streams[1:]
	stopped(t, w, "not-records")

	w = start(true)
	w.Streams[0].Native = false
	stopped(t, w, "not-records") // and back is no way either

	w = start(true)
	old := stream("y", false)
	w.Base.Streams, w.Streams = append(w.Base.Streams, old), append(w.Streams, old)
	clean(t, w) // half converted: what is left may stay until its turn

	w = start(false)
	w.Streams[0].Native = true
	onlyConversion(t, w)
}

// The deliveries a conversion reads out of history are counted in the one finding that asks for the
// comparison. Everything else it adds is still named, and so is a delivery in any other change.
func TestConvertedDeliveriesAreCountedOnce(t *testing.T) {
	d := &fact.Delivery{PR: 5, Merge: hash(1)}
	for name, c := range map[string]struct {
		e     fact.Event
		later bool
		code  string
	}{
		"a delivery":         {fact.Event{Kind: fact.KDelivery, Basis: fact.Imported, Delivery: d}, false, ""},
		"an inferred one":    {fact.Event{Kind: fact.KDelivery, Basis: fact.Inferred, Delivery: d}, false, ""},
		"after conversion":   {fact.Event{Kind: fact.KDelivery, Basis: fact.Imported, Delivery: d}, true, "basis-not-on-base"},
		"with a state in it": {fact.Event{Kind: fact.KDelivery, Basis: fact.Imported, Delivery: d, State: &fact.StateChange{To: fact.Done}}, false, "basis-not-on-base"},
		"of another brief":   {fact.Event{Brief: "x/2", Kind: fact.KDelivery, Basis: fact.Imported, Delivery: d}, false, "basis-not-on-base"},
		"a run":              {fact.Event{Kind: fact.KRun, Basis: fact.Imported, Run: &fact.Run{Verdict: fact.Pass}}, false, "basis-not-on-base"},
		"a state":            {fact.Event{Kind: fact.KState, Basis: fact.Imported, State: &fact.StateChange{To: fact.Done}}, false, "basis-not-on-base"},
		"a run that failed":  {fact.Event{Kind: fact.KRun, Basis: fact.Imported, Run: &fact.Run{Verdict: fact.Fail}}, false, ""},
		"one, later":         {fact.Event{Kind: fact.KRun, Basis: fact.Imported, Run: &fact.Run{Verdict: fact.Fail}}, true, "basis-not-on-base"},
		"one with a pass":    {fact.Event{Kind: fact.KRun, Basis: fact.Imported, Run: &fact.Run{Verdict: fact.Held, Checks: []fact.CheckResult{{ID: "1", Result: fact.Pass}}}}, false, "basis-not-on-base"},
		"written by hand":    {fact.Event{Kind: fact.KDelivery, Basis: fact.Recorded, Delivery: d}, false, "delivery-unproven"},
	} {
		w := newWorld()
		w.brief("1", nil)
		w.Streams[0].Native = c.later
		w = w.branch()
		w.Streams[0].Native = true
		b := w.ByID["x/1"]
		c.e.V, c.e.At, c.e.Src = 1, w.at(1), "docs/streams/x/records/1/import.jsonl"
		if c.e.Brief == "" {
			c.e.Brief = b.ID
		}
		b.Events = append(b.Events, c.e)
		w.fold()
		if c.code == "" {
			onlyConversion(t, w)
		} else {
			t.Run(name, func(t *testing.T) { stopped(t, w, c.code) })
		}
	}
}

// rewritten is a delivered brief whose check the conversion of the board replaced, as it stands
// after a person merged that.
func rewritten() (*world, *tree.Brief, *tree.Commit) {
	w := newWorld()
	b := w.brief("1", nil)
	w.deliver(b, builder)
	old := b.Checks[0].Hash()
	b.Checks[0].Run = "go test ./app/..."
	wrote := w.push(writer, "docs/streams/x/records/1/import.jsonl")
	merge := w.push(ada)
	merge.Parents, merge.PR = append(merge.Parents, wrote.Hash), 60
	w.Git.Converted, w.Git.Landing = merge, map[*tree.Commit]*tree.Commit{wrote: merge}
	w.Forge.PRs[60] = &tree.PR{Number: 60, Comments: tree.Read[tree.Comment](), State: "closed", Merge: merge.Hash, Author: writer}
	b.Events = append(b.Events, fact.Event{V: 1, Brief: b.ID, Kind: fact.KCheckChange, Basis: fact.Imported, At: w.at(w.n), Src: "docs/streams/x/records/1/import.jsonl:2",
		Change: &fact.CheckChange{Check: "1", Old: old, New: b.Checks[0].Hash(), Why: "it proved nothing"}})
	w.fold()
	w.pass(b)
	return w, b, merge
}

func TestTheConversionApprovesWhatItRewrote(t *testing.T) {
	for name, c := range map[string]struct {
		do   func(w *world, b *tree.Brief, merge *tree.Commit)
		code string
	}{
		"nothing else":             {func(*world, *tree.Brief, *tree.Commit) {}, ""},
		"software merged it":       {func(_ *world, _ *tree.Brief, m *tree.Commit) { m.Author = writer }, "change-unproven"},
		"a stranger merged it":     {func(_ *world, _ *tree.Brief, m *tree.Commit) { m.Author = mallory }, "change-unproven"},
		"it was squashed":          {func(_ *world, _ *tree.Brief, m *tree.Commit) { m.Parents = m.Parents[:1] }, "change-unproven"},
		"pushed without a request": {func(_ *world, _ *tree.Brief, m *tree.Commit) { m.PR = 0 }, "change-unproven"},
		"the forge merged another": {func(w *world, _ *tree.Brief, _ *tree.Commit) { w.Forge.PRs[60].Merge = hash(1) }, "change-unproven"},
		"the request was not read": {func(w *world, _ *tree.Brief, _ *tree.Commit) { delete(w.Forge.PRs, 60) }, "change-unproven"},
		"no forge":                 {func(w *world, _ *tree.Brief, _ *tree.Commit) { w.Forge = nil }, "forge-unread"},
		"the history was cut off":  {func(w *world, _ *tree.Brief, _ *tree.Commit) { w.Git.Shallow = true }, "change-unproven"},
		"it was done in parts":     {func(w *world, _ *tree.Brief, _ *tree.Commit) { w.Git.Converted = nil }, "change-unproven"},
		"a stream of tables is left": {func(w *world, _ *tree.Brief, _ *tree.Commit) {
			w.Streams = append(w.Streams, &tree.Stream{Name: "y", Path: "docs/streams/y", Briefs: []*tree.Brief{{ID: "y/1"}}})
		}, "change-unproven"},
		"a later conversion": {func(w *world, _ *tree.Brief, m *tree.Commit) {
			first := w.push(ada)
			first.Parents, first.PR = m.Parents, 61
			w.Git.Converted = first
		}, "change-unproven"},
		"a later change touched the file": {func(w *world, b *tree.Brief, _ *tree.Commit) {
			c := w.push(builder, "docs/streams/x/records/1/import.jsonl")
			w.Git.Landing[c] = c
			w.pass(b)
		}, "change-unproven"},
		"a later merge wrote the file itself": {func(w *world, b *tree.Brief, _ *tree.Commit) {
			c := w.push(ada)
			c.Parents, c.Net = append(c.Parents, hash(1)), []string{"docs/streams/x/records/1/import.jsonl"}
			w.pass(b)
		}, "change-unproven"},
		"a later merge wrote another one": {func(w *world, b *tree.Brief, _ *tree.Commit) {
			c := w.push(ada)
			c.Parents, c.Net = append(c.Parents, hash(1)), []string{"docs/x.md"}
			w.pass(b)
		}, ""},
		"the check was weakened since": {func(w *world, b *tree.Brief, _ *tree.Commit) {
			b.Checks[0].Run = "true"
			w.fold()
			w.pass(b)
		}, "change-unproven"},
		"no reason is given":  {func(_ *world, b *tree.Brief, _ *tree.Commit) { rewriting(b).Change.Why = "" }, "change-unproven"},
		"an old change of it": {func(w *world, b *tree.Brief, _ *tree.Commit) { rewriting(b).Commit = w.Git.Head }, "change-unproven"},
		"a run from before it": {func(w *world, b *tree.Brief, m *tree.Commit) {
			b.Events = b.Events[:len(b.Events)-1]
			w.add(b, w.result(b, fact.Pass, w.Git.ByHash[m.Parents[0]].Parents[0]), verifier)
		}, "check-stale"},
	} {
		t.Run(name, func(t *testing.T) {
			w, b, merge := rewritten()
			c.do(w, b, merge)
			if c.code == "" {
				allowed(t, w, b.ID, fact.Verified)
			} else {
				refused(t, w, b.ID, fact.Verified, c.code)
			}
		})
	}

	// What it does not approve, a person still can.
	for by, ok := range map[fact.Actor]bool{ada: true, reviewer: true, writer: false} {
		w, b, _ := rewritten()
		w.Git.Converted = nil
		b.DecisionIssue = 7
		w.say(b, by, "approve x/1 check-change "+ChecksDigest(b.Checks))
		if v := Decide(w.Tree, b.ID, fact.Verified); (v.Result == fact.Pass) != ok {
			t.Errorf("approved by %s: %s %s", by.Login, v.Result, codes(v.Reasons))
		}
	}
}

func rewriting(b *tree.Brief) *fact.Event {
	return &b.Events[slices.IndexFunc(b.Events, func(e fact.Event) bool { return e.Kind == fact.KCheckChange })]
}

// The converting change has one finding, however many checks it rewrites. No other change may
// bring such an event, not even one that converts a stream left behind.
func TestRewrittenChecksInAChange(t *testing.T) {
	for name, c := range map[string]struct {
		native, other bool // the stream, or another one, keeps records on the base
		do            func(b *tree.Brief)
		code          string
	}{
		"the conversion":                {false, false, nil, ""},
		"a normal change":               {true, true, nil, "basis-not-on-base"},
		"a stream converted later":      {false, true, nil, "basis-not-on-base"},
		"and an edit it does not name":  {false, false, func(b *tree.Brief) { b.Checks[0].Run = "true" }, "check-edited"},
		"and a check it does not name":  {false, false, func(b *tree.Brief) { b.Checks = b.Checks[:0] }, "check-edited"},
		"an event that gives no reason": {false, false, func(b *tree.Brief) { rewriting(b).Change.Why = "" }, "basis-not-on-base"},
		"an event with a commit in it":  {false, false, func(b *tree.Brief) { rewriting(b).Commit = hash(1) }, "basis-not-on-base"},
		"an event of another brief":     {false, false, func(b *tree.Brief) { rewriting(b).Brief = "x/2" }, "basis-not-on-base"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			b := w.brief("1", nil)
			w.deliver(b, builder)
			w.Streams[0].Native = c.native
			w = w.branch()
			w.Base.Streams = append(w.Base.Streams, &tree.Stream{Name: "y", Path: "docs/streams/y", Native: c.other})
			w.Streams = append(w.Streams, &tree.Stream{Name: "y", Path: "docs/streams/y", Native: true})
			w.Streams[0].Native = true
			b = w.ByID["x/1"]
			b.Checks[0].Run = "go test ./app/..."
			b.Events = append(b.Events, fact.Event{V: 1, Brief: b.ID, Kind: fact.KCheckChange, Basis: fact.Imported, At: w.at(1), Src: "docs/streams/x/records/1/import.jsonl:2",
				Change: &fact.CheckChange{Check: "1", Old: w.Base.ByID["x/1"].Checks[0].Hash(), New: b.Checks[0].Hash(), Why: "it proved nothing"}})
			if c.do != nil {
				c.do(b)
			}
			w.fold()
			if c.code == "" {
				onlyConversion(t, w)
			} else {
				stopped(t, w, c.code)
			}
		})
	}
}

// Converting writes down what a check needs around it. That is no other check, and its runs stay;
// nothing else about either may change on the way.
func TestConvertingOnlyAddsNeeds(t *testing.T) {
	note := func(text string) fact.Event {
		return fact.Event{V: 1, Brief: "x/1", Kind: fact.KNote, Basis: fact.Imported, At: t0, Src: "docs/streams/x/records/1/import.jsonl:9", Note: text}
	}
	const answer = "Question Q1: does it hold?\nAnswer: it does."
	for name, c := range map[string]struct {
		later bool // the board keeps records already
		db    bool // the check reads the test database
		do    func(b *tree.Brief, run *fact.CheckResult)
		code  string
	}{
		"a need":       {do: func(b *tree.Brief, _ *fact.CheckResult) { b.Checks[0].Needs = append(b.Checks[0].Needs, "cluster") }},
		"a repository": {do: func(b *tree.Brief, _ *fact.CheckResult) { b.Checks[0].Repos = []string{"o/other"} }},
		"where it runs": {do: func(b *tree.Brief, _ *fact.CheckResult) {
			b.Checks[0].Repos, b.Checks[0].In = []string{"other"}, "other"
		}},
		"a need, and its script": {do: func(b *tree.Brief, _ *fact.CheckResult) {
			b.Checks[0].Needs, b.Checks[0].Script = []string{"forge", "cluster"}, "other"
		}, code: "check-edited"},
		"where it runs, unsaid":       {do: func(b *tree.Brief, _ *fact.CheckResult) { b.Checks[0].In = "other" }, code: "check-edited"},
		"the test database":           {db: true, do: func(b *tree.Brief, _ *fact.CheckResult) { b.Checks[0].Env = testDatabase }},
		"a database it does not read": {do: func(b *tree.Brief, _ *fact.CheckResult) { b.Checks[0].Env = testDatabase }, code: "check-edited"},
		"another environment":         {db: true, do: func(b *tree.Brief, _ *fact.CheckResult) { b.Checks[0].Env = "host" }, code: "check-edited"},
		"an answer":                   {do: func(b *tree.Brief, _ *fact.CheckResult) { b.Events = append(b.Events, note(answer)) }},
		"a need is gone":              {do: func(b *tree.Brief, _ *fact.CheckResult) { b.Checks[0].Needs = nil }, code: "check-edited"},
		"a need and the command": {do: func(b *tree.Brief, _ *fact.CheckResult) {
			b.Checks[0].Needs, b.Checks[0].Run = []string{"forge", "cluster"}, "true"
		}, code: "check-edited"},
		"a need and the result": {do: func(b *tree.Brief, r *fact.CheckResult) {
			b.Checks[0].Needs, r.Result = []string{"forge", "cluster"}, fact.Pass
		}, code: "history-rewritten"},
		"another text":              {do: func(b *tree.Brief, _ *fact.CheckResult) { b.Events = append(b.Events, note("it is fine")) }, code: "basis-not-on-base"},
		"a need, later":             {later: true, do: func(b *tree.Brief, _ *fact.CheckResult) { b.Checks[0].Needs = []string{"forge", "cluster"} }, code: "check-edited"},
		"an answer, later":          {later: true, do: func(b *tree.Brief, _ *fact.CheckResult) { b.Events = append(b.Events, note(answer)) }, code: "basis-not-on-base"},
		"another stream was before": {do: func(b *tree.Brief, _ *fact.CheckResult) { b.Checks[0].Needs = []string{"forge", "cluster"} }, code: "check-edited"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			b := w.brief("1", func(b *tree.Brief) {
				if b.Checks[0].Needs = []string{"forge"}; c.db {
					b.Checks[0].Run = "psql $ASSAY_TEST_POSTGRES_DSN"
				}
			})
			w.deliver(b, builder)
			w.add(b, w.result(b, fact.Fail, w.Git.Head), verifier)
			for i := range b.Events {
				b.Events[i].Basis = fact.Imported
			}
			w.Streams[0].Native = c.later
			w = w.branch()
			w.Streams[0].Native = true
			w.Base.Archived = []*tree.Stream{{Name: "y", Path: "docs/streams/archive/y", Native: c.later || name == "another stream was before"}}
			b = w.ByID["x/1"]
			last := &b.Events[len(b.Events)-1]
			run := *last.Run
			run.Checks = slices.Clone(run.Checks)
			last.Run = &run
			c.do(b, &run.Checks[0])
			if len(b.Checks[0].Needs) > 0 { // converting names the check by its new hash
				b.Events[slices.IndexFunc(b.Events, func(e fact.Event) bool { return e.Kind == fact.KRun })].Run.Checks[0].Hash = b.Checks[0].Hash()
			}
			w.fold()
			if c.code == "" {
				onlyConversion(t, w)
			} else {
				stopped(t, w, c.code)
			}
		})
	}
}

// The text of a pull request ties its merge to a brief as a commit does, so the ruling is due before it.
func TestAPullRequestNamesWhatItDelivers(t *testing.T) {
	part := []any{map[string]any{"in": repo + "#7", "covers": "partial"}}
	for name, c := range map[string]struct {
		do   func(*tree.Brief)
		is   tree.Proposal
		code string
	}{
		"nobody decided":           {guardedBrief, tree.Proposal{PR: 7, Briefs: []fact.ID{"x/1"}}, "needs-ruling"},
		"as a padded number":       {guardedBrief, tree.Proposal{PR: 7, Briefs: []fact.ID{"x/01"}}, "needs-ruling"},
		"beside another":           {guardedBrief, tree.Proposal{PR: 7, Briefs: []fact.ID{"x/2", "x/1"}}, "needs-ruling"},
		"its text was not read":    {nil, tree.Proposal{PR: 7, Unread: "no answer"}, "change-unread"},
		"nobody has to decide":     {nil, tree.Proposal{PR: 7, Briefs: []fact.ID{"x/1"}}, ""},
		"it names nothing":         {guardedBrief, tree.Proposal{PR: 7}, ""},
		"it is a part of the work": {func(b *tree.Brief) { guardedBrief(b); b.Meta = map[string]any{"delivery": part} }, tree.Proposal{PR: 7, Briefs: []fact.ID{"x/1"}}, ""},
		"another one is a part":    {func(b *tree.Brief) { guardedBrief(b); b.Meta = map[string]any{"delivery": part} }, tree.Proposal{PR: 8, Briefs: []fact.ID{"x/1"}}, "needs-ruling"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			b := w.brief("1", c.do)
			w.brief("2", nil)
			w = w.branch()
			clean(t, w)
			w.Proposals = []tree.Proposal{c.is}
			if c.code == "" {
				clean(t, w)
				return
			}
			stopped(t, w, c.code)
			if len(c.is.Briefs) > 0 && !New(w.Tree).Hinges(w.ByID[b.ID]) {
				t.Error("the forge is not asked about it")
			}
		})
	}
}

// Without the forge a closure still needs whatever the forge would not have told.
func TestWhatTheForgeCannotTellIsNoMatterOfTheForge(t *testing.T) {
	bare := func(e fact.Event) fact.Event { e.Run.Checks[0].Output = ""; return e }
	for code, do := range map[string]func(*world, *tree.Brief){
		"check-not-run": func(*world, *tree.Brief) {},
		"no-checks":     func(_ *world, b *tree.Brief) { b.Checks = nil },
		"no-witness":    func(w *world, b *tree.Brief) { w.add(b, bare(w.result(b, fact.Pass, w.Git.Head)), verifier) },
		"check-stale":   func(w *world, b *tree.Brief) { w.pass(b); b.Checks[0].Run = "test other" },
		"run-contradicts": func(w *world, b *tree.Brief) {
			e := w.result(b, fact.Pass, w.Git.Head)
			e.Run.Blocker = &fact.Blocker{Kind: "environment"}
			w.add(b, e, verifier)
		},
		"not-fail-first": func(w *world, b *tree.Brief) {
			b.Risk.Irreversible = true
			e := w.result(b, fact.Pass, w.Git.Head)
			e.Run.Checks[0].Base = fact.Unknown
			w.add(b, e, verifier)
		},
		"tier-unknown": func(w *world, b *tree.Brief) {
			b.Gate = "human"
			e := w.result(b, fact.Pass, w.Git.Head)
			e.Run.Tier = ""
			w.add(b, e, verifier)
		},
		"actor-unnamed": func(w *world, b *tree.Brief) {
			w.add(b, w.result(b, fact.Pass, w.Git.Head), fact.Actor{Login: "verifier[bot]"})
		},
		"actor-unlisted": func(w *world, b *tree.Brief) {
			who := fact.Actor{Login: "stranger", UID: 77, Kind: "app"}
			e := w.result(b, fact.Pass, w.Git.Head)
			e.By = who
			w.add(b, e, who)
		},
		"delivery-unplaced": func(w *world, b *tree.Brief) { b.Events[0].Delivery.Merge = "gone" },
	} {
		w := newWorld()
		b := w.brief("1", nil)
		w.deliver(b, builder)
		do(w, b)
		w.Forge = nil
		refused(t, w, b.ID, fact.Verified, code)
		if NeedsForge("gate-" + code) {
			t.Errorf("%s: the forge would not have told", code)
		}
	}
	if !NeedsForge("gate-forge-unread") {
		t.Error("an approval is read from the forge")
	}
}

// What a person signed stays signed when a check fails afterwards, and the answer names the check.
func TestASignOffOutlastsALaterFailure(t *testing.T) {
	for name, c := range map[string]struct {
		do      func(w *world, b *tree.Brief, card *tree.Issue)
		want    fact.Result
		despite bool
	}{
		"closed by a person": {func(w *world, _ *tree.Brief, card *tree.Issue) { w.close(card, ada) }, fact.Pass, true},
		"closed by software": {func(w *world, _ *tree.Brief, card *tree.Issue) { w.close(card, writer) }, fact.Fail, false},
		"called done only":   {func(*world, *tree.Brief, *tree.Issue) {}, fact.Fail, false},
		"no forge": {func(w *world, _ *tree.Brief, card *tree.Issue) {
			w.close(card, ada)
			w.Forge = nil
		}, fact.Unknown, false},
	} {
		w, b, card := closable()
		w.state(b, fact.Verified)
		c.do(w, b, card)
		w.state(b, fact.Done)
		w.add(b, w.result(b, fact.Fail, w.Git.Head), verifier)
		v, despite := New(w.Tree).Closure(b)
		if v.Result != c.want || (len(despite) > 0) != c.despite || c.despite && !has(despite, "check-fail") {
			t.Errorf("%s: %s (%s), in spite of %s; want %s", name, v.Result, codes(v.Reasons), codes(despite), c.want)
		}
	}
}

// A state from before the conversion stands. Whoever asks for its proof gets the answer of its runs
// that count, and for a brief that a person signed off, that they did.
func TestAnOldStateIsNoProof(t *testing.T) {
	type step func(w *world, b *tree.Brief)
	pass := func(by fact.Actor) step {
		return func(w *world, b *tree.Brief) { e := w.result(b, fact.Pass, w.Git.Head); e.By = by; w.add(b, e, by) }
	}
	says := func(by fact.Actor, line string) step { return func(w *world, b *tree.Brief) { w.say(b, by, line) } }
	offline := func(w *world, _ *tree.Brief) { w.Forge = nil }
	const yes = "approve x/1 delivery"
	for name, c := range map[string]struct {
		at      fact.Status
		result  fact.Result // of the last run before the conversion
		then    []step
		want    fact.Result
		despite bool
	}{
		"passed":                      {fact.Verified, fact.Pass, nil, fact.Pass, false},
		"passed and done":             {fact.Done, fact.Pass, nil, fact.Pass, false},
		"failed":                      {fact.Verified, fact.Fail, nil, fact.Fail, false},
		"held":                        {fact.Verified, fact.Held, nil, fact.Held, false},
		"without checks":              {fact.Verified, fact.Pass, []step{func(_ *world, b *tree.Brief) { b.Checks = nil }}, fact.Unknown, false},
		"passed before an edit":       {fact.Verified, fact.Pass, []step{func(_ *world, b *tree.Brief) { b.Checks[0].Run += " again" }}, fact.Held, false},
		"failed, the verifier passes": {fact.Verified, fact.Fail, []step{pass(verifier)}, fact.Pass, false},
		"failed, its author passes":   {fact.Verified, fact.Fail, []step{pass(builder)}, fact.Fail, false},
		"failed, and who did the work is not known": {fact.Verified, fact.Fail, []step{func(_ *world, b *tree.Brief) { b.Events = b.Events[1:] }, pass(verifier)}, fact.Unknown, false},
		"held, its author passes":                   {fact.Verified, fact.Held, []step{pass(builder)}, fact.Fail, false},
		"failed, nobody can tell whose pass it is":  {fact.Verified, fact.Fail, []step{pass(verifier), offline}, fact.Unknown, false},
		"failed, and a person approves":             {fact.Verified, fact.Fail, []step{says(ada, yes)}, fact.Fail, false},

		"done":                             {fact.Done, fact.Fail, nil, fact.Fail, false},
		"done, its author passes":          {fact.Done, fact.Fail, []step{pass(builder)}, fact.Fail, false},
		"done, a person signed":            {fact.Done, fact.Fail, []step{says(ada, yes)}, fact.Pass, true},
		"done, software signed":            {fact.Done, fact.Fail, []step{says(writer, yes)}, fact.Fail, false},
		"done, a stranger signed":          {fact.Done, fact.Fail, []step{says(mallory, yes)}, fact.Fail, false},
		"done, a person refused":           {fact.Done, fact.Fail, []step{says(ada, "reject x/1 delivery")}, fact.Fail, false},
		"done, signed for another brief":   {fact.Done, fact.Fail, []step{says(ada, "approve x/2 delivery")}, fact.Fail, false},
		"done, signed, and more work came": {fact.Done, fact.Fail, []step{says(ada, yes), func(w *world, b *tree.Brief) { w.merge(b, builder) }}, fact.Fail, false},
		"done, and no forge":               {fact.Done, fact.Fail, []step{says(ada, yes), offline}, fact.Unknown, false},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			b := w.brief("1", nil)
			w.deliver(b, builder)
			run := w.result(b, c.result, w.Git.Head)
			run.Basis = fact.Imported
			w.add(b, run, verifier)
			w.add(b, fact.Event{Kind: fact.KState, Basis: fact.Imported, State: &fact.StateChange{To: c.at}}, writer)
			w.fold()
			for _, do := range c.then {
				do(w, b)
			}
			w.fold()
			if seen := New(w.Tree).Counted(b); strings.Contains(name, "its author passes") {
				if got, _ := seen.Covered(); got != c.result || len(seen.Doubt) > 0 || seen.State.LastRun.Basis == fact.Recorded {
					t.Errorf("the author's pass is still there: %s %v", got, seen.Doubt)
				}
			}
			v, despite := New(w.Tree).Closure(b)
			if v.Result != c.want || (len(despite) > 0) != c.despite {
				t.Errorf("%s (%s), in spite of %s; want %s", v.Result, codes(v.Reasons), codes(despite), c.want)
			}
		})
	}
}

// TestWithoutTheForgeAMoveNeedsALink: spec/lifecycle-v1.md §4.5, layer one. The files alone say that
// a brief waits for a person and links none.
func TestWithoutTheForgeAMoveNeedsALink(t *testing.T) {
	move := func(to fact.Status) func(*world, *tree.Brief) {
		return func(w *world, b *tree.Brief) { w.state(b, to) }
	}
	drop := func(w *world, b *tree.Brief) {
		w.Streams[0].Briefs = nil
		delete(w.ByID, b.ID)
	}
	link := func(b *tree.Brief) {
		b.DecisionIssue, b.Ruling = 7, "https://github.com/"+repo+"/issues/7#issuecomment-1"
	}
	for name, c := range map[string]struct {
		brief  func(*tree.Brief)
		change func(*world, *tree.Brief)
		waits  bool
	}{
		"implemented":              {guardedBrief, move(fact.Implemented), true},
		"verified":                 {guardedBrief, move(fact.Verified), true},
		"done":                     {guardedBrief, move(fact.Done), true},
		"withdrawn":                {guardedBrief, move(fact.Withdrawn), true},
		"relabelled":               {guardedBrief, func(_ *world, b *tree.Brief) { b.Gate = "model" }, true},
		"dropped":                  {guardedBrief, drop, true},
		"only started":             {guardedBrief, move(fact.InProgress), false},
		"another edit":             {guardedBrief, func(_ *world, b *tree.Brief) { b.Title = "other" }, false},
		"nobody has to decide":     {nil, move(fact.Implemented), false},
		"it links a ruling":        {func(b *tree.Brief) { guardedBrief(b); link(b) }, move(fact.Implemented), false},
		"it links another issue":   {func(b *tree.Brief) { guardedBrief(b); link(b); b.DecisionIssue = 8 }, drop, true},
		"the change links one":     {guardedBrief, func(w *world, b *tree.Brief) { link(b); w.state(b, fact.Implemented) }, false},
		"dropped, though it links": {func(b *tree.Brief) { guardedBrief(b); link(b) }, drop, false},
		"an approval on record": {guardedBrief, func(w *world, b *tree.Brief) {
			w.add(b, fact.Event{Kind: fact.KApproval, By: writer, Approval: &fact.Approval{Repo: repo, Issue: 7, Comment: 1, Scope: scopeDelivery, Verdict: fact.Pass}}, writer)
			w.state(b, fact.Done)
		}, false},
		"a no on record": {guardedBrief, func(w *world, b *tree.Brief) {
			w.add(b, fact.Event{Kind: fact.KApproval, By: writer, Approval: &fact.Approval{Repo: repo, Issue: 7, Comment: 1, Scope: scopeDelivery, Verdict: fact.Fail}}, writer)
			w.state(b, fact.Done)
		}, true},
	} {
		w := newWorld()
		w.brief("1", c.brief)
		w = w.branch()
		w.Forge = nil
		c.change(w, w.ByID["x/1"])
		w.fold()
		found := slices.ContainsFunc(Transitions(w.Tree), func(f tree.Finding) bool {
			return f.Rule == "gate-needs-ruling" && f.Sev == tree.Problem && !f.Unknown && strings.Contains(f.Msg, "links no ruling")
		})
		if found != c.waits {
			t.Errorf("%s: refused %t, want %t", name, found, c.waits)
		}
	}
}

// Whoever changed the file that tells of a rewritten check cannot approve that, with a commit or in a merge.
func TestWhoWroteARewrittenCheck(t *testing.T) {
	const file = "docs/streams/x/records/1/import.jsonl"
	own := errors.New("the merge holds something of its own")
	merged := func(net, wrote []string, err error) func(w *world, by fact.Actor) {
		return func(w *world, by fact.Actor) {
			m := w.push(by)
			m.Parents, m.Net = append(m.Parents, w.Git.Commits[0].Parents...), net
			w.Forge.Commits[m.Hash].Changes = tree.Read(tree.Change{Number: 61, Merge: m.Hash, Opener: writer})
			w.RemadeBy(func(sha string) (sides, _ []string, _ error) {
				if sha != m.Hash {
					return w.made(sha)
				} else if err != nil {
					return nil, wrote, err
				}
				return m.Parents, nil, nil
			})
		}
	}
	for name, c := range map[string]struct {
		later func(w *world, by fact.Actor)
		want  string
	}{
		"nothing came later":                  {func(*world, fact.Actor) {}, ""},
		"a commit":                            {func(w *world, by fact.Actor) { w.push(by, file) }, "own-approval"},
		"a commit, and another one after it":  {func(w *world, by fact.Actor) { w.push(by, file); w.push(writer, file) }, "own-approval"},
		"a commit on something else":          {func(w *world, by fact.Actor) { w.push(by, "docs/x.md") }, ""},
		"a merge that wrote it":               {merged([]string{file}, []string{file}, own), "own-approval"},
		"a merge that brought it in":          {merged([]string{file}, nil, nil), ""},
		"a merge that wrote something else":   {merged([]string{file, "docs/x.md"}, []string{"docs/x.md"}, own), ""},
		"a merge of which nobody can tell":    {merged([]string{file}, nil, errors.New("an object is missing")), "own-approval"},
		"nobody knows what the merge brought": {merged(nil, []string{file}, own), "own-approval"},
		"a commit of another on the approver's pull request": {func(w *world, by fact.Actor) {
			c := w.push(writer, file)
			w.Forge.Commits[c.Hash].Changes = tree.Read(tree.Change{Number: 61, Opener: by})
		}, "own-approval"},
		"a merge on the branch that landed": {func(w *world, by fact.Actor) {
			first := w.Git.Commits[len(w.Git.Commits)-1]
			inner := &tree.Commit{Hash: "inner", Parents: []string{w.Git.Head, first.Hash}, Author: by}
			m := w.push(writer)
			w.Git.ByHash["inner"], w.Git.Commits, w.Git.Landing[inner] = inner, append(w.Git.Commits, inner), m
			w.Forge.Commits["inner"] = signedBy(by)
			w.Forge.Commits["inner"].Changes = tree.Read(tree.Change{Number: 61, Merge: m.Hash, Opener: writer})
			m.Parents, m.Net = append(m.Parents, "inner"), []string{file}
			w.RemadeBy(func(sha string) (sides, _ []string, _ error) {
				if sha == "inner" {
					return nil, []string{file}, own
				}
				return m.Parents, nil, nil
			})
		}, "own-approval"},
		"nor that, and it wrote nothing": {merged(nil, nil, nil), ""},
	} {
		t.Run(name, func(t *testing.T) {
			w, b, _ := rewritten()
			c.later(w, reviewer)
			w.Git.Converted = nil
			b.DecisionIssue = 7
			w.say(b, reviewer, "approve x/1 check-change "+ChecksDigest(b.Checks))
			got := New(w.Tree).subject(b).rewritten(rewriting(b))
			if c.want == "" && got != nil || c.want != "" && !strings.Contains(codes(got), c.want) {
				t.Errorf("%v, want %q", got, c.want)
			}
		})
	}

	// It is the same while the change is still open.
	for _, wrote := range []string{file, "docs/x.md"} {
		w, _, _ := rewritten()
		w = w.branch()
		merged([]string{}, []string{wrote}, own)(w, reviewer)
		b := w.ByID["x/1"]
		w.Landed().Converted, b.DecisionIssue = nil, 7
		w.say(b, reviewer, "approve x/1 check-change "+ChecksDigest(b.Checks))
		if got := New(w.Tree).subject(b).rewritten(rewriting(b)); strings.Contains(codes(got), "own-approval") != (wrote == file) {
			t.Errorf("an open merge wrote %s: %v", wrote, got)
		}
	}

	// Without a history nobody is known to have written it.
	w, b, _ := rewritten()
	w.Git = nil
	if got := New(w.Tree).subject(b).rewritten(rewriting(b)); got == nil {
		t.Error("nobody can tell who changed it")
	}
}
