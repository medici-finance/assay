package gate

import (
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
		"a delivery nobody can find": {"delivery-unproven", func(w *world, b *tree.Brief) {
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

	// A converted run may name its commit by a short hash.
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
	allowed(t, w, b.ID, fact.Verified)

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
		c := &w.Forge.Issues[7].Comments[0]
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
		"of another row":    {"approval-elsewhere", func(w *world, b *tree.Brief, c *tree.Comment) { c.Body = form(b, b.Events[1].Commit, "2,11") }},
		"of another commit": {"approval-elsewhere", func(w *world, b *tree.Brief, c *tree.Comment) { c.Body = form(b, hash(1), "1") }},
		"with a line twice": {"approval-elsewhere", func(w *world, b *tree.Brief, c *tree.Comment) { c.Body += "\nrows=1" }},
		"of no commit": {"approval-elsewhere", func(w *world, b *tree.Brief, c *tree.Comment) {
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
