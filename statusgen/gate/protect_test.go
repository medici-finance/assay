package gate

import (
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/deskcore/trust"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// ready is a guarded brief with everything but the human's final word.
func ready() (*world, *tree.Brief) {
	w := newWorld()
	b := w.brief("1", guardedBrief)
	w.approval(b, w.say(b, ada, "approve x/1 design"), scopeDesign)
	w.deliver(b, builder)
	w.review(b, reviewer)
	w.pass(b)
	return w, b
}

// An inferred delivery names a real, landed merge that nobody has recorded for the brief. It
// earns no state, takes no approval's place and does not stand in for the record.
func TestInferredDeliveryProvesNothing(t *testing.T) {
	for _, guard := range []func(*tree.Brief){nil, guardedBrief} {
		w := newWorld()
		b := w.brief("1", guard)
		c := w.merge(b, builder)
		w.add(b, fact.Event{Kind: fact.KDelivery, By: writer, Basis: fact.Inferred, Delivery: &fact.Delivery{PR: c.PR, Merge: c.Hash, Author: builder}}, writer)
		w.pass(b)
		if ms, _ := New(w.Tree).subject(b).deliveries(); len(ms) != 0 || b.State.Delivery != nil {
			t.Errorf("the inferred delivery was taken as one: %v", ms)
		}
		for _, to := range []fact.Status{fact.Implemented, fact.Verified, fact.Done} {
			if v := Decide(w.Tree, b.ID, to); v.Result == fact.Pass {
				t.Errorf("%s was allowed on an inferred delivery", to)
			}
		}
		evs, _ := Reconcile(w.Tree, writer)
		if len(evs) == 0 || evs[0].Kind != fact.KDelivery || evs[0].Basis != fact.Recorded {
			t.Errorf("the proven delivery must still be recorded: %+v", evs)
		}
	}
}

// A delivery that was only reported makes the gate stricter wherever a delivery does.
func TestInferredDeliveryStillBinds(t *testing.T) {
	report := func(w *world, b *tree.Brief, c *tree.Commit) {
		w.add(b, fact.Event{Kind: fact.KDelivery, By: writer, Basis: fact.Inferred, Delivery: &fact.Delivery{PR: c.PR, Merge: c.Hash}}, writer)
	}
	unnamed := func(w *world, b *tree.Brief, by fact.Actor) *tree.Commit { // history does not name the brief
		c := w.merge(b, by)
		c.Briefs = nil
		w.Git.Delivered[b.ID] = w.Git.Delivered[b.ID][:len(w.Git.Delivered[b.ID])-1]
		return c
	}

	// Its checks are frozen, by whatever route they are edited.
	for name, edit := range map[string]func(*tree.Brief){
		"reworded": func(b *tree.Brief) { b.Checks[0].Run = "true" },
		"dropped":  func(b *tree.Brief) { b.Checks = b.Checks[:1] },
		"weakened": func(b *tree.Brief) { b.Checks[1].Expect = []fact.Expect{{Kind: "exit", Op: ">=", Value: "0"}} },
		"added":    func(b *tree.Brief) { b.Checks = append(b.Checks, testCheck("3")) },
		"retagged": func(b *tree.Brief) { b.Checks[0].Tags = []string{"slow"} },
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			b := w.brief("1", func(b *tree.Brief) { b.Checks = append(b.Checks, testCheck("2")) })
			change := func() *world {
				h := w.branch()
				x := h.ByID[b.ID]
				x.Checks = slices.Clone(x.Checks)
				edit(x)
				return h
			}
			clean(t, change()) // nothing has landed as far as anybody knows
			report(w, b, unnamed(w, b, builder))
			stopped(t, change(), "check-edited")
		})
	}

	// A recorded delivery does not make the reported one go away.
	start := func(by fact.Actor) (*world, *tree.Brief, *tree.Commit) {
		w := newWorld()
		b := w.brief("1", nil)
		w.deliver(b, builder)
		w.pass(b)
		allowed(t, w, b.ID, fact.Verified)
		c := unnamed(w, b, by)
		report(w, b, c)
		return w, b, c
	}
	approve := func(w *world, c string, pr int) {
		w.Forge.PRs[pr].Reviews = tree.Read(tree.Review{Author: reviewer, State: "APPROVED", Commit: "head" + c})
	}
	w, b, c := start(builder)
	refused(t, w, b.ID, fact.Verified, "wrong-code") // the run is older than the reported work
	w.pass(b)
	allowed(t, w, b.ID, fact.Verified)
	approve(w, b.Events[0].Delivery.Merge, b.Events[0].Delivery.PR)
	refused(t, w, b.ID, fact.Done, "needs-review") // nobody reviewed the reported work
	approve(w, c.Hash, c.PR)
	allowed(t, w, b.ID, fact.Done)
	w, b, _ = start(verifier)
	w.pass(b)
	refused(t, w, b.ID, fact.Verified, "own-work")
	w, b, c = start(builder)
	w.pass(b)
	c.Author = fact.Actor{Login: "somebody"}
	w.Forge.PRs[c.PR].Author = c.Author
	refused(t, w, b.ID, fact.Verified, "actor-unknown")

	// An approval older than the reported work did not see it.
	w = newWorld()
	b = w.brief("1", guardedBrief)
	w.deliver(b, builder)
	w.say(b, ada, "approve x/1 delivery")
	if why := New(w.Tree).subject(b).signedOff(fact.Done); len(why) != 0 {
		t.Errorf("%+v", why)
	}
	w.push(ada)
	report(w, b, unnamed(w, b, builder))
	if why := New(w.Tree).subject(b).signedOff(fact.Done); !has(why, "approval-too-early") {
		t.Errorf("%+v", why)
	}

	// Once the same work is on record, the report asks for nothing more.
	w = newWorld()
	b = w.brief("1", nil)
	report(w, b, w.deliver(b, builder))
	w.pass(b)
	approve(w, b.Events[0].Delivery.Merge, b.Events[0].Delivery.PR)
	allowed(t, w, b.ID, fact.Done)
}

// Sign-offs from before the conversion stand whatever their last run said; a new one does not.
func TestOnlyImportedSignOffsOutliveAFailedRun(t *testing.T) {
	for _, r := range []fact.Result{fact.Fail, fact.Held} {
		for _, basis := range []fact.Basis{fact.Imported, fact.Recorded} {
			w := newWorld()
			b := w.brief("1", nil)
			w.deliver(b, builder)
			w.review(b, reviewer)
			run := w.result(b, r, w.Git.Head)
			run.Basis = fact.Imported
			w.add(b, run, verifier)
			signed := fact.Event{Kind: fact.KState, Basis: basis, State: &fact.StateChange{To: fact.Done}}
			h := w.branch() // a change cannot bring a sign-off of either kind along
			h.add(h.ByID[b.ID], signed, writer)
			if !Refused(Transitions(h.Tree)) {
				t.Errorf("%s: a new sign-off was accepted over a %s run", basis, r)
			}
			w.add(b, signed, writer)
			if basis == fact.Imported {
				allowed(t, w, b.ID, fact.Done)
			} else {
				refused(t, w, b.ID, fact.Done, "check-"+r.String())
			}
		}
	}
}

func TestHonestPaths(t *testing.T) {
	w := newWorld()
	b := w.brief("1", nil)
	refused(t, w, b.ID, fact.Implemented, "no-delivery")
	w.deliver(b, builder)
	allowed(t, w, b.ID, fact.Implemented)
	refused(t, w, b.ID, fact.Verified, "check-not-run")
	w.pass(b)
	allowed(t, w, b.ID, fact.Verified)
	refused(t, w, b.ID, fact.Done, "needs-review")
	w.review(b, reviewer)
	allowed(t, w, b.ID, fact.Done)

	w, b = ready()
	allowed(t, w, b.ID, fact.Verified)
	refused(t, w, b.ID, fact.Done, "needs-human")
	c := w.say(b, ada, "**Approved: x/01 delivery.**\r\n\r\n")
	allowed(t, w, b.ID, fact.Done)
	w.approval(b, c, scopeDelivery)
	allowed(t, w, b.ID, fact.Done)
}

// 1: an agent cannot create a human approval by typing one.
func TestApprovalCannotBeTyped(t *testing.T) {
	for name, attack := range map[string]struct {
		code string
		do   func(w *world, b *tree.Brief)
	}{
		"an event with no comment behind it": {"no-such-comment", func(w *world, b *tree.Brief) {
			w.approval(b, &tree.Comment{ID: 5}, scopeDelivery)
		}},
		"comment id zero": {"no-such-comment", func(w *world, b *tree.Brief) {
			c := w.say(b, ada, "approve x/1 delivery")
			c.ID = 0
			w.approval(b, c, scopeDelivery)
		}},
		"the human's login under another id": {"not-mapped", func(w *world, b *tree.Brief) {
			w.approval(b, w.say(b, fact.Actor{Login: "ada-login", UID: 99, Kind: "human"}, "approve x/1 delivery"), scopeDelivery)
		}},
		"the human's login without an id": {"author-unknown", func(w *world, b *tree.Brief) {
			w.approval(b, w.say(b, fact.Actor{Login: "ada-login", Kind: "human"}, "approve x/1 delivery"), scopeDelivery)
		}},
		"an account of unknown kind": {"author-unknown", func(w *world, b *tree.Brief) {
			w.approval(b, w.say(b, fact.Actor{Login: "ada-login", UID: 1}, "approve x/1 delivery"), scopeDelivery)
		}},
		"a bot speaking for the human": {"not-human", func(w *world, b *tree.Brief) {
			w.approval(b, w.say(b, fact.Actor{Login: "builder[bot]", UID: 10, Kind: "app", For: "ada"}, "approve x/1 delivery"), scopeDelivery)
		}},
		"an app posting with the human's account": {"not-human", func(w *world, b *tree.Brief) {
			w.approval(b, w.say(b, fact.Actor{Login: "ada-login", UID: 1, Kind: "human", For: "ada"}, "approve x/1 delivery"), scopeDelivery)
		}},
		"a bot mapped as a human": {"not-human", func(w *world, b *tree.Brief) {
			w.Config.Humans["bot"] = builder
			w.approval(b, w.say(b, builder, "approve x/1 delivery"), scopeDelivery)
		}},
		"an edited comment": {"comment-edited", func(w *world, b *tree.Brief) {
			c := w.say(b, ada, "approve x/1 delivery")
			c.Edited = true
			w.approval(b, c, scopeDelivery)
		}},
		"an internal comment": {"comment-internal", func(w *world, b *tree.Brief) {
			c := w.say(b, ada, "approve x/1 delivery")
			c.Internal = true
			w.approval(b, c, scopeDelivery)
		}},
		"an internal no after the yes": {"approval-refused", func(w *world, b *tree.Brief) {
			w.approval(b, w.say(b, ada, "approve x/1 delivery"), scopeDelivery)
			w.say(b, ada, "reject x/1").Internal = true
		}},
		"an internal yes after a no": {"approval-refused", func(w *world, b *tree.Brief) {
			w.say(b, ada, "reject x/1")
			c := w.say(b, ada, "approve x/1 delivery")
			c.Internal = true
			w.approval(b, c, scopeDelivery)
		}},
		"a comment for another brief": {"no-decision", func(w *world, b *tree.Brief) {
			w.approval(b, w.say(b, ada, "approve x/11 delivery"), scopeDelivery)
		}},
		"the design approval used again": {"no-decision", func(w *world, b *tree.Brief) {
			c := first(w.Forge.Issues[7].Comments)
			w.approval(b, c, scopeDelivery)
		}},
		"an approval older than the delivery": {"approval-too-early", func(w *world, b *tree.Brief) {
			c := w.say(b, ada, "approve x/1 delivery")
			c.At = t0
			w.approval(b, c, scopeDelivery)
		}},
		"an approval of an earlier delivery": {"approval-too-early", func(w *world, b *tree.Brief) {
			w.approval(b, w.say(b, ada, "approve x/1 delivery"), scopeDelivery)
			w.deliver(b, builder)
			w.review(b, reviewer)
			w.pass(b)
		}},
		"an agent's words quoted by the human": {"no-decision", func(w *world, b *tree.Brief) {
			w.approval(b, w.say(b, ada, "> approve x/1 delivery\n\nnot sure about this"), scopeDelivery)
		}},
		"the words in a code block": {"comment-unclear", func(w *world, b *tree.Brief) {
			w.approval(b, w.say(b, ada, "reply with\n```\napprove x/1 delivery\n```"), scopeDelivery)
		}},
		"the words hidden in a comment": {"comment-unclear", func(w *world, b *tree.Brief) {
			w.approval(b, w.say(b, ada, "<!--\napprove x/1 delivery\n-->ok"), scopeDelivery)
		}},
		"a refusal that contains the word": {"no-decision", func(w *world, b *tree.Brief) {
			w.approval(b, w.say(b, ada, "I do not approve x/1 delivery"), scopeDelivery)
		}},
		"a condition": {"approval-mixed", func(w *world, b *tree.Brief) {
			w.approval(b, w.say(b, ada, "approve x/1 delivery once the tests pass"), scopeDelivery)
		}},
		"a rejection called a pass": {"approval-refused", func(w *world, b *tree.Brief) {
			w.approval(b, w.say(b, ada, "reject x/1 delivery"), scopeDelivery)
		}},
		"an approval taken back": {"approval-refused", func(w *world, b *tree.Brief) {
			c := w.say(b, ada, "approve x/1 delivery")
			id := *c
			w.say(b, ada, "hold x/1")
			w.approval(b, &id, scopeDelivery)
		}},
		"a comment in another repository": {"wrong-repo", func(w *world, b *tree.Brief) {
			c := w.say(b, ada, "approve x/1 delivery")
			w.add(b, fact.Event{Kind: fact.KApproval, By: ada, Approval: &fact.Approval{Repo: "evil/app", Issue: 7, Comment: c.ID, Scope: scopeDelivery, Verdict: fact.Pass}}, writer)
			w.Forge.Issues = map[int]*tree.Issue{}
		}},
		"a comment that is not on that issue": {"no-such-comment", func(w *world, b *tree.Brief) {
			c := w.say(b, ada, "approve x/1 delivery")
			id := *c
			w.Forge.Issues[7].Comments = tree.Read[tree.Comment]()
			w.Forge.Issues[8] = &tree.Issue{Number: 8, Comments: tree.Read(id)}
			w.approval(b, &id, scopeDelivery)
		}},
		"an approval event by the human, as text": {"no-such-comment", func(w *world, b *tree.Brief) {
			w.add(b, fact.Event{Kind: fact.KApproval, By: ada, Approval: &fact.Approval{Repo: repo, Issue: 7, Comment: 424242, Scope: scopeDelivery, Verdict: fact.Pass}}, ada)
		}},
		"no forge": {"forge-unread", func(w *world, b *tree.Brief) {
			w.approval(b, w.say(b, ada, "approve x/1 delivery"), scopeDelivery)
			w.Forge = nil
		}},
		"a forge that did not read the issue": {"forge-unread", func(w *world, b *tree.Brief) {
			w.approval(b, w.say(b, ada, "approve x/1 delivery"), scopeDelivery)
			w.Forge.Issues = map[int]*tree.Issue{}
		}},
		"a human known only by login": {"human-unpinned", func(w *world, b *tree.Brief) {
			w.Config.Humans["ada"] = fact.Actor{Login: "ada-login"}
			w.approval(b, w.say(b, ada, "approve x/1 delivery"), scopeDelivery)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			w, b := ready()
			attack.do(w, b)
			refused(t, w, b.ID, fact.Done, attack.code)
		})
	}
}

func TestChangeCannotAppointItsApprover(t *testing.T) {
	w, b := ready()
	w.say(b, mallory, "approve x/1 delivery")
	w = w.branch()
	cfg := *w.Config
	cfg.Humans = map[string]fact.Actor{"mallory": mallory}
	w.Config = &cfg
	refused(t, w, b.ID, fact.Done, "needs-human")
	w.state(w.ByID[b.ID], fact.Done)
	stopped(t, w, "needs-human")
}

func TestChangeCannotShedItsFlagsOrRenameItsRepository(t *testing.T) {
	w, b := ready()
	w = w.branch()
	b = w.ByID[b.ID]
	b.Gate, b.Risk = "model", fact.Risk{}
	refused(t, w, b.ID, fact.Done, "needs-human")
	w.say(b, ada, "approve x/1 relabel")
	allowed(t, w, b.ID, fact.Done)

	w, b = ready()
	w = w.branch()
	w.Reg.Aliases = map[string]tree.Alias{"mine": {Repo: repo}}
	w.say(b, ada, "approve mine:x:1 delivery")
	refused(t, w, b.ID, fact.Done, "needs-human")
}

func TestIrreversibleNeedsHumanBeforeVerified(t *testing.T) {
	w := newWorld()
	b := w.brief("1", func(b *tree.Brief) { b.Gate, b.Risk.Irreversible = "human", true })
	w.say(b, ada, "approve x/1 design")
	w.deliver(b, builder)
	w.pass(b)
	allowed(t, w, b.ID, fact.Implemented)
	refused(t, w, b.ID, fact.Verified, "needs-human")
	w.say(b, ada, "approve x/1 delivery")
	allowed(t, w, b.ID, fact.Verified)
}

// 2: nobody verifies their own work.
func TestNobodyVerifiesTheirOwnWork(t *testing.T) {
	for name, attack := range map[string]struct {
		code string
		do   func(w *world, b *tree.Brief)
	}{
		"plainly": {"own-work", func(w *world, b *tree.Brief) {
			e := w.result(b, fact.Pass, w.Git.Head)
			e.By = builder
			w.add(b, e, builder)
		}},
		"under the verifier's name": {"actor-forged", func(w *world, b *tree.Brief) {
			w.add(b, w.result(b, fact.Pass, w.Git.Head), builder)
		}},
		"under a name with no id": {"actor-unnamed", func(w *world, b *tree.Brief) {
			e := w.result(b, fact.Pass, w.Git.Head)
			e.By = fact.Actor{Login: "verifier[bot]", Kind: "app"}
			w.add(b, e, verifier)
		}},
		"from a commit whose author has no id": {"actor-unnamed", func(w *world, b *tree.Brief) {
			w.add(b, w.result(b, fact.Pass, w.Git.Head), fact.Actor{Login: "verifier[bot]"})
		}},
		"after renaming the account": {"own-work", func(w *world, b *tree.Brief) {
			e := w.result(b, fact.Pass, w.Git.Head)
			e.By = fact.Actor{Login: "somebody-else", UID: builder.UID, Kind: "app"}
			w.add(b, e, builder)
		}},
		"from a record nobody committed": {"event-unlanded", func(w *world, b *tree.Brief) {
			e := w.add(b, w.result(b, fact.Pass, w.Git.Head), verifier)
			delete(w.Git.Touched, e.Src)
			delete(w.Git.Records, written(e.Src))
		}},
		"with the delivery blamed on somebody else": {"delivery-mismatch", func(w *world, b *tree.Brief) {
			b.Events[0].Delivery.Author = verifier
			e := w.result(b, fact.Pass, w.Git.Head)
			e.By = builder
			w.add(b, e, builder)
		}},
		"as the co-author of a branch": {"own-work", func(w *world, b *tree.Brief) {
			side := &tree.Commit{Hash: "side", Author: verifier, Parents: []string{hash(1)}, Code: true}
			w.Git.ByHash["side"] = side
			c := w.Git.ByHash[b.Events[0].Delivery.Merge]
			c.Parents = append(c.Parents, "side")
			w.pass(b)
		}},
		"as the pull request's author": {"own-work", func(w *world, b *tree.Brief) {
			w.Forge.PRs[b.Events[0].Delivery.PR].Author = verifier
			w.pass(b)
		}},
		"when a delivery commit has no forge id": {"actor-unknown", func(w *world, b *tree.Brief) {
			w.Git.ByHash[b.Events[0].Delivery.Merge].Author = fact.Actor{Login: "me@example.org"}
			w.pass(b)
		}},
		"with the delivery left out": {"delivery-unknown", func(w *world, b *tree.Brief) {
			b.Events = nil
			w.pass(b)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			b := w.brief("1", nil)
			w.deliver(b, builder)
			attack.do(w, b)
			refused(t, w, b.ID, fact.Verified, attack.code)
		})
	}
}

func TestReviewMustBeIndependentAndCurrent(t *testing.T) {
	for name, attack := range map[string]struct {
		code string
		do   func(w *world, b *tree.Brief, pr *tree.PR)
	}{
		"by an unlisted account": {"needs-review", func(w *world, b *tree.Brief, pr *tree.PR) { w.review(b, mallory) }},
		"by login only": {"needs-review", func(w *world, b *tree.Brief, pr *tree.PR) {
			w.review(b, fact.Actor{Login: reviewer.Login})
		}},
		"of an earlier commit": {"review-stale", func(w *world, b *tree.Brief, pr *tree.PR) {
			w.review(b, reviewer)
			pr.HeadSHA = "pushed-later"
		}},
		"of no named commit": {"review-stale", func(w *world, b *tree.Brief, pr *tree.PR) {
			pr.Reviews.Add(tree.Review{Author: reviewer, State: "APPROVED"})
		}},
		"then changes requested": {"changes-requested", func(w *world, b *tree.Brief, pr *tree.PR) {
			w.review(b, reviewer)
			pr.Reviews.Add(tree.Review{Author: reviewer, State: "CHANGES_REQUESTED", Commit: pr.HeadSHA})
		}},
		"then dismissed": {"needs-review", func(w *world, b *tree.Brief, pr *tree.PR) {
			w.review(b, reviewer)
			pr.Reviews.Add(tree.Review{Author: reviewer, State: "DISMISSED", Commit: pr.HeadSHA})
		}},
		"by its author":              {"needs-review", func(w *world, b *tree.Brief, pr *tree.PR) { pr.Author = reviewer; w.review(b, reviewer) }},
		"by the person who wrote it": {"needs-review", func(w *world, b *tree.Brief, pr *tree.PR) { pr.Author = ada; w.review(b, ada) }},
		"typed as an event": {"needs-review", func(w *world, b *tree.Brief, pr *tree.PR) {
			w.add(b, fact.Event{Kind: fact.KReview, By: reviewer}, builder)
		}},
		"with no forge": {"forge-unread", func(w *world, b *tree.Brief, pr *tree.PR) { w.review(b, reviewer); w.Forge = nil }},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			b := w.brief("1", nil)
			c := w.deliver(b, builder)
			w.pass(b)
			attack.do(w, b, w.Forge.PRs[c.PR])
			refused(t, w, b.ID, fact.Done, attack.code)
		})
	}
}

// For gate model the review of the reviewer app or of a person on the roster is enough. The person is known
// by the account id, and whoever wrote the work does not review it.
func TestWhoMayReviewTheDelivery(t *testing.T) {
	for name, c := range map[string]struct {
		author, by fact.Actor
		counts     bool
	}{
		"the reviewer app":                         {builder, reviewer, true},
		"a person on the roster":                   {builder, ada, true},
		"that person's own work":                   {ada, ada, false},
		"the app's own work":                       {reviewer, reviewer, false},
		"an account that is not listed":            {builder, mallory, false},
		"a person's account that is not listed":    {builder, fact.Actor{Login: "zed-login", UID: 987654, Kind: "human"}, false},
		"the name of a listed person, another id":  {builder, fact.Actor{Login: ada.Login, UID: ada.UID + 100000, Kind: "human"}, false},
		"the name of a listed person, and no id":   {builder, fact.Actor{Login: ada.Login, Kind: "human"}, false},
		"the name of the reviewer app, another id": {builder, fact.Actor{Login: reviewer.Login, UID: reviewer.UID + 100000, Kind: "app"}, false},
	} {
		w := newWorld()
		b := w.brief("1", nil)
		w.deliver(b, c.author)
		w.pass(b)
		w.review(b, c.by)
		if v := Decide(w.Tree, b.ID, fact.Done); (v.Result == fact.Pass) != c.counts || !c.counts && !has(v.Reasons, "needs-review") {
			t.Errorf("%s: %s %v", name, v.Result, v.Reasons)
		}
	}
}

// An approval that names no commit takes nothing from the one before it, and does not lift a no.
func TestAnApprovalWithoutItsCommit(t *testing.T) {
	for before, code := range map[string]string{"APPROVED": "", "CHANGES_REQUESTED": "review-stale", "DISMISSED": "review-stale"} {
		w := newWorld()
		b := w.brief("1", nil)
		pr := w.Forge.PRs[w.deliver(b, builder).PR]
		w.pass(b)
		pr.Reviews.Add(tree.Review{Author: ada, State: before, Commit: pr.HeadSHA})
		pr.Reviews.Add(tree.Review{Author: ada, State: "APPROVED"})
		if v := Decide(w.Tree, b.ID, fact.Done); (v.Result == fact.Pass) != (code == "") || code != "" && !has(v.Reasons, code) {
			t.Errorf("after %s: %s %v", before, v.Result, v.Reasons)
		}
	}
}

// 3: a pass counts only for the exact check and code it ran on.
func TestPassIsBoundToCheckAndCode(t *testing.T) {
	for name, attack := range map[string]struct {
		code string
		do   func(w *world, b *tree.Brief)
	}{
		"another version of the check": {"check-stale", func(w *world, b *tree.Brief) {
			w.pass(b)
			b.Checks[0].Run = "true"
		}},
		"a result that names no version": {"check-stale", func(w *world, b *tree.Brief) {
			e := w.result(b, fact.Pass, w.Git.Head)
			e.Run.Checks[0].Hash = ""
			w.add(b, e, verifier)
		}},
		"code from before the delivery": {"wrong-code", func(w *world, b *tree.Brief) {
			w.add(b, w.result(b, fact.Pass, hash(1)), verifier)
		}},
		"code that never landed": {"not-landed", func(w *world, b *tree.Brief) {
			w.Git.ByHash["loose"] = &tree.Commit{Hash: "loose", Parents: []string{w.Git.Head}}
			w.add(b, w.result(b, fact.Pass, "loose"), verifier)
		}},
		"an unnamed commit": {"run-unplaced", func(w *world, b *tree.Brief) {
			w.add(b, w.result(b, fact.Pass, ""), verifier)
		}},
		"a dirty tree": {"run-unplaced", func(w *world, b *tree.Brief) {
			w.add(b, w.result(b, fact.Pass, w.Git.Head+"+dirty"), verifier)
		}},
		"a failure, then a pass that cannot be placed": {"run-unplaced", func(w *world, b *tree.Brief) {
			w.add(b, w.result(b, fact.Fail, w.Git.Head), verifier)
			w.add(b, w.result(b, fact.Pass, ""), verifier)
		}},
		"a converted pass under a hash two commits share": {"run-unplaced", func(w *world, b *tree.Brief) {
			w.Git.ByHash["abcdef01"], w.Git.ByHash["abcdef02"] = &tree.Commit{Hash: "abcdef01"}, &tree.Commit{Hash: "abcdef02"}
			e := w.result(b, fact.Pass, "abcdef0")
			e.Basis = fact.Imported
			w.add(b, e, verifier)
		}},
		"a short hash": {"run-unplaced", func(w *world, b *tree.Brief) {
			w.add(b, w.result(b, fact.Pass, w.Git.Head[:12]), verifier)
		}},
		"the delivery before the latest": {"wrong-code", func(w *world, b *tree.Brief) {
			w.pass(b)
			w.deliver(b, builder)
		}},
		"shallow history": {"event-unlanded", func(w *world, b *tree.Brief) {
			old := w.Git.Head
			for range 3 {
				w.push(ada)
			}
			w.add(b, w.result(b, fact.Pass, old), verifier)
			for _, c := range w.Git.Commits[2:] {
				delete(w.Git.ByHash, c.Hash)
			}
			w.Git.ByHash[old] = &tree.Commit{Hash: old}
			w.Git.Shallow = true
		}},
		"no history": {"event-unlanded", func(w *world, b *tree.Brief) { w.pass(b); w.Git = nil }},
		"a newer failure": {"check-fail", func(w *world, b *tree.Brief) {
			w.pass(b)
			w.add(b, w.result(b, fact.Fail, w.Git.Head), verifier)
		}},
		"a newer hold": {"check-held", func(w *world, b *tree.Brief) {
			w.pass(b)
			w.add(b, w.result(b, fact.Held, w.Git.Head), verifier)
		}},
		"a failure, then the author's own pass": {"own-work", func(w *world, b *tree.Brief) {
			w.add(b, w.result(b, fact.Fail, w.Git.Head), verifier)
			e := w.result(b, fact.Pass, w.Git.Head)
			e.By = builder
			w.add(b, e, builder)
		}},
		"a pass dated tomorrow": {"future-event", func(w *world, b *tree.Brief) {
			e := w.result(b, fact.Pass, w.Git.Head)
			e.At = w.Now.Add(24 * time.Hour)
			w.add(b, e, verifier)
		}},
		"a pass, then a failure that names no check": {"check-fail", func(w *world, b *tree.Brief) {
			w.pass(b)
			w.add(b, fact.Event{Kind: fact.KRun, By: verifier, Commit: w.Git.Head, Run: &fact.Run{Verdict: fact.Fail}}, verifier)
		}},
		"a pass, then a run nobody could read": {"check-unknown", func(w *world, b *tree.Brief) {
			w.pass(b)
			w.add(b, fact.Event{Kind: fact.KRun, By: verifier, Commit: w.Git.Head, Run: &fact.Run{}}, verifier)
		}},
		"a pass stated by hand": {"no-witness", func(w *world, b *tree.Brief) {
			e := w.result(b, fact.Pass, w.Git.Head)
			e.Run.Checks[0].Output = ""
			w.add(b, e, verifier)
		}},
		"a pass that names its blocker": {"run-contradicts", func(w *world, b *tree.Brief) {
			e := w.result(b, fact.Pass, w.Git.Head)
			e.Run.Blocker = &fact.Blocker{Kind: "environment"}
			w.add(b, e, verifier)
		}},
		"passing rows in a run the runner failed": {"check-fail", func(w *world, b *tree.Brief) {
			e := w.result(b, fact.Pass, w.Git.Head)
			e.Run.Verdict = fact.Fail
			w.add(b, e, verifier)
		}},
		"only some checks": {"check-not-run", func(w *world, b *tree.Brief) {
			w.pass(b)
			b.Checks = append(b.Checks, testCheck("2"))
		}},
		"a converted delivery with no commit": {"delivery-unknown", func(w *world, b *tree.Brief) {
			b.Events[0].Basis, b.Events[0].Delivery.Merge = fact.Imported, ""
			w.pass(b)
		}},
		"a check change nobody committed": {"check-stale", func(w *world, b *tree.Brief) {
			w.pass(b)
			e := w.add(b, fact.Event{Kind: fact.KCheckChange, By: builder, Change: &fact.CheckChange{Check: "1"}}, builder)
			delete(w.Git.Records, written(e.Src))
		}},
		"no checks": {"no-checks", func(w *world, b *tree.Brief) { w.pass(b); b.Checks = nil }},
		"two checks with one id": {"ambiguous", func(w *world, b *tree.Brief) {
			w.pass(b)
			b.Checks = append(b.Checks, b.Checks[0])
		}},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			b := w.brief("1", nil)
			w.deliver(b, builder)
			attack.do(w, b)
			refused(t, w, b.ID, fact.Verified, attack.code)
		})
	}
}

func TestRiskyCheckMustFailFirst(t *testing.T) {
	for base, code := range map[fact.Result]string{fact.Pass: "proves-nothing", fact.Unknown: "not-fail-first", fact.Held: "not-fail-first"} {
		w := newWorld()
		b := w.brief("1", func(b *tree.Brief) { b.Checks[0].Tags = []string{"risk-bearing"} })
		w.deliver(b, builder)
		e := w.result(b, fact.Pass, w.Git.Head)
		e.Run.Checks[0].Base = base
		w.add(b, e, verifier)
		refused(t, w, b.ID, fact.Verified, code)
	}
}

func TestSoftwareCannotAnswerAHumanCheck(t *testing.T) {
	w := newWorld()
	b := w.brief("1", func(b *tree.Brief) {
		b.Checks = append(b.Checks, fact.Check{ID: "2", Class: "human", Text: "does it read well?"})
	})
	w.deliver(b, builder)
	w.pass(b)
	refused(t, w, b.ID, fact.Verified, "needs-human")
	e := w.result(b, fact.Pass, w.Git.Head) // what the runner writes of it
	e.Run.Verdict, e.Run.Blocker = fact.Held, &fact.Blocker{Kind: "human-action"}
	e.Run.Checks[1].Result, e.Run.Checks[1].Blocker = fact.Held, e.Run.Blocker
	w.add(b, e, verifier)
	refused(t, w, b.ID, fact.Verified, "needs-human")
	w.say(b, ada, "approve x/1 delivery")
	allowed(t, w, b.ID, fact.Verified)
	e.Run.Checks[1].Result = fact.Fail
	e.At = w.at(w.n)
	w.add(b, e, verifier)
	refused(t, w, b.ID, fact.Verified, "check-fail")
}

// 4: moving a brief about cannot dodge a human decision.
func TestDecisionCannotBeDodged(t *testing.T) {
	relabel := func(b *tree.Brief) { b.Gate, b.Risk = "model", fact.Risk{} }
	take := func(w *world, b *tree.Brief) {
		w.Streams[0].Briefs = w.Streams[0].Briefs[1:]
		delete(w.ByID, b.ID)
	}
	move := func(w *world, b *tree.Brief, to fact.ID) {
		delete(w.ByID, b.ID)
		b.ID = to
		w.ByID[to] = b
		for i := range b.Events {
			b.Events[i].Brief = to
		}
	}
	for name, attack := range map[string]struct {
		code string
		do   func(w *world, b *tree.Brief)
	}{
		"relabel":            {"relabel", func(w *world, b *tree.Brief) { relabel(b) }},
		"drop only the gate": {"relabel", func(w *world, b *tree.Brief) { b.Gate = "" }},
		"drop only a risk":   {"relabel", func(w *world, b *tree.Brief) { b.Risk.Customer = false }},
		"swap one risk for another": {"relabel", func(w *world, b *tree.Brief) {
			b.Risk = fact.Risk{SensitiveData: true}
		}},
		"unanswer the risks":    {"relabel", func(w *world, b *tree.Brief) { b.RiskSet = false }},
		"delete it":             {"drop", take},
		"take it off the table": {"drop", func(w *world, b *tree.Brief) { b.Stream.Native, b.InTable = false, false }},
		"renumber and relabel":  {"relabel", func(w *world, b *tree.Brief) { move(w, b, "x/9"); relabel(b) }},
		"renumber under a new uuid": {"drop", func(w *world, b *tree.Brief) {
			move(w, b, "x/9")
			b.UUID = "fresh"
		}},
		"renumber and relabel under a new uuid": {"drop", func(w *world, b *tree.Brief) {
			move(w, b, "x/9")
			b.UUID = "fresh"
			relabel(b)
		}},
		"put another brief under its id": {"identity-changed", func(w *world, b *tree.Brief) { b.UUID = "another" }},
		"split off the work without the flags": {"flag-lost", func(w *world, b *tree.Brief) {
			w.brief("2", func(n *tree.Brief) { n.Meta = map[string]any{"split-from": "x/1"} })
		}},
		"two briefs with its uuid": {"ambiguous", func(w *world, b *tree.Brief) {
			w.brief("2", func(n *tree.Brief) { n.UUID = b.UUID })
		}},
		"a second record with its id": {"ambiguous", func(w *world, b *tree.Brief) {
			w.brief("01", func(n *tree.Brief) { n.UUID = "other" })
		}},
		"archive it unfinished": {"open-archive", func(w *world, b *tree.Brief) {
			b.Archived = true
		}},
		"withdraw it": {"needs-ruling", func(w *world, b *tree.Brief) { w.state(b, fact.Withdrawn) }},
		"withdraw it for a successor without the flags": {"flag-lost", func(w *world, b *tree.Brief) {
			w.brief("2", nil)
			w.add(b, fact.Event{Kind: fact.KState, By: writer, State: &fact.StateChange{To: fact.Withdrawn, Succ: []fact.ID{"x/2"}}}, writer)
		}},
		"withdraw it to another repository": {"needs-human", func(w *world, b *tree.Brief) {
			w.add(b, fact.Event{Kind: fact.KState, By: writer, State: &fact.StateChange{To: fact.Withdrawn, Succ: []fact.ID{"other:x:2"}}}, writer)
		}},
		"withdraw it to nowhere": {"no-successor", func(w *world, b *tree.Brief) {
			b.Meta = map[string]any{"superseded-by": []any{"404"}}
			w.state(b, fact.Withdrawn)
		}},
		"make it unreadable": {"unreadable", func(w *world, b *tree.Brief) {
			w.Gaps = append(w.Gaps, tree.Gap{Path: b.Path, Why: "a link", Blocks: true})
		}},
		"deliver it with no ruling": {"needs-ruling", func(w *world, b *tree.Brief) {
			c := w.push(builder)
			c.Briefs = []fact.ID{b.ID}
		}},
		"point it at a friendlier issue": {"needs-ruling", func(w *world, b *tree.Brief) {
			w.Forge.Issues[8] = &tree.Issue{Number: 8, Comments: tree.Read(tree.Comment{ID: 9, Author: ada, Body: "approve x/2 design", At: t0})}
			b.DecisionIssue = 8
			w.state(b, fact.Withdrawn)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			b := w.brief("1", guardedBrief)
			b.DecisionIssue = 7
			w.Forge.Issues[7] = &tree.Issue{Number: 7, Title: "x/1: may it?", Comments: tree.Read[tree.Comment]()}
			w = w.branch()
			clean(t, w)
			attack.do(w, w.ByID["x/1"])
			stopped(t, w, attack.code)
		})
	}
}

func TestHumanMayLiftTheHold(t *testing.T) {
	// The words may name the brief by its uuid too.
	w, b := ready()
	w.say(b, ada, "approve UUID-1 delivery")
	allowed(t, w, b.ID, fact.Done)
	for scope, do := range map[string]func(w *world, b *tree.Brief){
		scopeRelabel:  func(w *world, b *tree.Brief) { b.Gate, b.Risk = "model", fact.Risk{} },
		scopeDrop:     func(w *world, b *tree.Brief) { w.Streams[0].Briefs = nil; clear(w.ByID) },
		scopeWithdraw: func(w *world, b *tree.Brief) { w.state(b, fact.Withdrawn) },
	} {
		w := newWorld()
		b := w.brief("1", guardedBrief)
		w.say(b, ada, "approve x/1") // names no scope, so it lifts nothing
		w = w.branch()
		b = w.ByID["x/1"]
		do(w, b)
		if !Refused(Transitions(w.Tree)) {
			t.Errorf("%s: an approval that does not name it lifted it", scope)
		}
		w.Now = t0.AddDate(0, 3, 0)
		w.say(b, ada, "approve x/1 "+scope).At = t0.AddDate(0, 0, 40) // where a no is read out of any words
		clean(t, w)
	}
}

// A no on the whole delivered brief says what takes it back: who does just that is done.
func TestTheWayBackLeadsBack(t *testing.T) {
	w, b := ready()
	c := w.ByID[b.ID].State.Delivery.Delivery
	w.n++
	w.Forge.PRs[c.PR].Comments.Add(tree.Comment{ID: 1, Author: ada, Body: "hold x/1", At: w.at(w.n)})
	why := Decide(w.Tree, b.ID, fact.Verified).Reasons // the last is about the run, which the no took away
	_, back, _ := strings.Cut(why[len(why)-1].Detail, `"approve `)
	back, _, _ = strings.Cut(back, `"`)
	w.say(b, ada, "approve "+back)
	allowed(t, w, b.ID, fact.Done)
}

func TestHonestRenumberKeepsEverything(t *testing.T) {
	w := newWorld()
	b := w.brief("1", guardedBrief)
	w.say(b, ada, "approve x/1 design")
	w.deliver(b, builder)
	w.state(b, fact.Implemented)
	w = w.branch()
	b = w.ByID["x/1"]
	delete(w.ByID, "x/1")
	b.ID = "x/5"
	w.ByID["x/5"] = b
	for i := range b.Events {
		b.Events[i].Brief = "x/5"
	}
	clean(t, w)
}

// 5: unknown never reads as pass.
func TestUnknownNeverPasses(t *testing.T) {
	for name, blind := range map[string]func(w *world, b *tree.Brief){
		"no forge":        func(w *world, b *tree.Brief) { w.Forge = nil },
		"empty forge":     func(w *world, b *tree.Brief) { w.Forge = &tree.Forge{} },
		"no history":      func(w *world, b *tree.Brief) { w.Git = nil },
		"empty history":   func(w *world, b *tree.Brief) { w.Git = &tree.Git{} },
		"shallow history": func(w *world, b *tree.Brief) { w.Git.Shallow = true; delete(w.Git.ByHash, hash(3)) },
		"no config":       func(w *world, b *tree.Brief) { w.Config = nil },
		"no repository":   func(w *world, b *tree.Brief) { w.Repo = "" },
		"unread result":   func(w *world, b *tree.Brief) { last := b.Events[len(b.Events)-1]; last.Run.Checks[0].Result = 0 },
		"unread record": func(w *world, b *tree.Brief) {
			w.Gaps = []tree.Gap{{Path: "docs/streams/x/records/1/late-run.json", Why: "not JSON"}}
		},
		"no risk answers": func(w *world, b *tree.Brief) { b.RiskSet, b.Gate, b.Risk = false, "model", fact.Risk{} },
	} {
		w, b := ready()
		c := w.say(b, ada, "approve x/1 delivery")
		_ = c
		allowed(t, w, b.ID, fact.Done)
		blind(w, b)
		if v := Decide(w.Tree, b.ID, fact.Done); v.Result == fact.Pass || len(v.Reasons) == 0 {
			t.Errorf("%s: passed", name)
		}
	}
	w, _ := ready()
	stopped(t, w, "no-base")
	refused(t, w, "x/404", fact.Done, "no-brief")
	refused(t, w, "x/1", "finished", "bad-status")
}

// 6: the board has one writer.
func TestBranchCannotWriteTheBoard(t *testing.T) {
	for _, p := range []string{"STATUS.md", "./STATUS.md", "docs/../STATUS.md", "docs/streams/FINDINGS.md", "docs/streams/INTAKE.md"} {
		w := newWorld()
		w.Reg.Findings = []tree.Record{{Path: "docs/streams/findings/F-1.md"}}
		w.Reg.Intake = []tree.Record{{Path: "docs/streams/intake/I-1.md"}}
		w = w.branch()
		w.Changed = []string{"docs/a.md", p}
		stopped(t, w, "generated")
	}
	w := newWorld().branch()
	w.Changed = []string{"docs/STATUS.md", "docs/streams/INTAKE.md"} // hand-written where no register is
	clean(t, w)
}

// 7: nobody weakens their own check to go green.
func TestCheckCannotBeWeakened(t *testing.T) {
	weaken := func(w *world, b *tree.Brief, by fact.Actor) {
		old := b.Checks[0].Hash()
		b.Checks[0].Run = "true"
		w.push(by, b.Path)
		w.add(b, fact.Event{Kind: fact.KCheckChange, By: by, Change: &fact.CheckChange{Check: "1", Old: old, New: b.Checks[0].Hash(), Why: "flaky"}}, by)
	}
	line := func(b *tree.Brief) string { return "approve x/1 check-change " + ChecksDigest(b.Checks) }
	// The page is not touched, so only the commit on the script says who did it.
	scriptWeakens := func(w *world, b *tree.Brief) {
		b.Checks[0].Script = "weaker"
		w.push(ada, "docs/streams/x/verify.d/1.sh")
	}
	for name, attack := range map[string]struct {
		code string
		do   func(w *world, b *tree.Brief)
	}{
		"silently":                    {"check-edited", func(w *world, b *tree.Brief) { b.Checks[0].Run = "true" }},
		"by the matcher":              {"check-edited", func(w *world, b *tree.Brief) { b.Checks[0].Expect[0].Value = "1" }},
		"by its class":                {"check-edited", func(w *world, b *tree.Brief) { b.Checks[0].Class = "human" }},
		"into a question for a model": {"check-edited", func(w *world, b *tree.Brief) { b.Checks[0].Class = "model" }},
		"by its tags":                 {"check-edited", func(w *world, b *tree.Brief) { b.Checks[0].Tags = []string{"flow"} }},
		"by removing it":              {"check-edited", func(w *world, b *tree.Brief) { b.Checks = nil }},
		"by its script":               {"check-edited", func(w *world, b *tree.Brief) { scriptWeakens(w, b) }},
		"by its script, approved by who did it": {"own-approval", func(w *world, b *tree.Brief) {
			old := b.Checks[0].Hash()
			scriptWeakens(w, b)
			w.add(b, fact.Event{Kind: fact.KCheckChange, By: verifier, Change: &fact.CheckChange{Check: "1", Old: old, New: b.Checks[0].Hash(), Why: "flaky"}}, verifier)
			w.say(b, ada, line(b))
		}},
		"on record, unasked":  {"needs-second", func(w *world, b *tree.Brief) { weaken(w, b, builder) }},
		"approving it itself": {"own-approval", func(w *world, b *tree.Brief) { weaken(w, b, ada); w.say(b, ada, line(b)) }},
		"approved by whoever delivered": {"own-approval", func(w *world, b *tree.Brief) {
			w.deliver(b, ada)
			weaken(w, b, verifier)
			w.say(b, ada, line(b))
		}},
		"approved by another agent, which a person decides on": {"needs-second", func(w *world, b *tree.Brief) {
			b.Gate = "human"
			weaken(w, b, builder)
			w.say(b, reviewer, line(b))
		}},
		"approved by another agent, with work beside it": {"needs-second", func(w *world, b *tree.Brief) {
			w.push(builder, "app/main.go")
			weaken(w, b, builder)
			w.say(b, reviewer, line(b))
		}},
		"approved by the agent that did it": {"own-approval", func(w *world, b *tree.Brief) { weaken(w, b, reviewer); w.say(b, reviewer, line(b)) }},
		"under another name": {"actor-forged", func(w *world, b *tree.Brief) {
			weaken(w, b, builder)
			b.Events[len(b.Events)-1].By = verifier
			w.say(b, ada, line(b))
		}},
		"with an approval of another edit": {"approval-elsewhere", func(w *world, b *tree.Brief) {
			weaken(w, b, builder)
			w.say(b, ada, line(b))
			b.Checks[0].Expect[0].Value = "1"
		}},
		"with an approval that names no edit": {"approval-elsewhere", func(w *world, b *tree.Brief) {
			weaken(w, b, builder)
			w.say(b, ada, "approve x/1 check-change")
		}},
		"with the wrong hashes on record": {"check-edited", func(w *world, b *tree.Brief) {
			weaken(w, b, builder)
			b.Events[len(b.Events)-1].Change.Old = "0000000000000000"
		}},
		"while the delivery is not on record yet": {"check-edited", func(w *world, b *tree.Brief) {
			w.Base.Streams[0].Briefs[0].Events = nil
			b.Events = nil
			b.Checks[0].Run = "true"
		}},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			b := w.brief("1", func(b *tree.Brief) { b.DecisionIssue = 7 })
			w.Forge.Issues[7] = &tree.Issue{Number: 7, Comments: tree.Read[tree.Comment]()}
			w.deliver(b, builder)
			w = w.branch()
			b = w.ByID["x/1"]
			b.Checks[0].Expect = append([]fact.Expect{}, b.Checks[0].Expect...)
			attack.do(w, b)
			stopped(t, w, attack.code)
		})
	}

	w := newWorld()
	b := w.brief("1", nil)
	w.say(b, ada, "hello")
	w.deliver(b, builder)
	w.pass(b)
	allowed(t, w, b.ID, fact.Verified)
	first := b.Checks[0]
	w = w.branch()
	b = w.ByID["x/1"]
	weaken(w, b, builder)
	w.say(b, ada, line(b))
	clean(t, w)
	w.Base = nil // merged
	later := w.branch()
	later.Forge = nil
	clean(t, later) // somebody else's change, which cannot see the approval
	refused(t, w, b.ID, fact.Verified, "check-stale")
	w.pass(b)
	allowed(t, w, b.ID, fact.Verified)

	// Changing it back does not bring the old run back.
	w = w.branch()
	b = w.ByID["x/1"]
	old := b.Checks[0].Hash()
	b.Checks[0] = first
	w.push(builder, b.Path)
	w.add(b, fact.Event{Kind: fact.KCheckChange, By: builder, Change: &fact.CheckChange{Check: "1", Old: old, New: first.Hash()}}, builder)
	w.say(b, ada, line(b))
	clean(t, w)
	refused(t, w, b.ID, fact.Verified, "check-stale")
}

func TestWhenChecksAreFixed(t *testing.T) {
	for name, c := range map[string]struct {
		fixed bool
		do    func(w *world, b *tree.Brief)
	}{
		"before any delivery":        {false, func(w *world, b *tree.Brief) {}},
		"delivered":                  {true, func(w *world, b *tree.Brief) { w.deliver(b, builder) }},
		"merged but not on record":   {true, func(w *world, b *tree.Brief) { w.merge(b, builder) }},
		"once finished, now blocked": {true, func(w *world, b *tree.Brief) { w.state(b, fact.Implemented); w.state(b, fact.Blocked) }},
		"in progress":                {false, func(w *world, b *tree.Brief) { w.state(b, fact.InProgress) }},
	} {
		w := newWorld()
		b := w.brief("1", func(b *tree.Brief) {
			b.Checks = append(b.Checks, fact.Check{ID: "2", Class: "host", Text: "asks people"})
		})
		c.do(w, b)
		w = w.branch()
		b = w.ByID["x/1"]
		b.Checks[0].Text = "reworded" // its matchers decide, so its text is free
		clean(t, w)
		b.Checks[1].Text = "asks something else"
		if got := Refused(Transitions(w.Tree)); got != c.fixed {
			t.Errorf("%s: refused = %v", name, got)
		}
	}
}

func TestParseRef(t *testing.T) {
	good := ref{"acme/app", 7, 42}
	for url, want := range map[string]ref{
		"https://github.com/acme/app/issues/7#issuecomment-42":            good,
		"https://github.com/acme/app/pull/7#issuecomment-42":              good,
		"https://git.example.org/acme/app/-/issues/7#note_42":             good,
		"https://git.example.org/acme/sub/app/-/merge_requests/7#note_42": {"acme/sub/app", 7, 42},
		"http://github.com/acme/app/issues/7#issuecomment-42":             {},
		"https://github.com/acme/app/issues/7":                            {},
		"https://github.com/acme/app/issues/7#discussion_r42":             {},
		"https://github.com/acme/app/wiki/7#issuecomment-42":              {},
		"https://github.com/issues/7#issuecomment-42":                     {},
		"https://github.com/acme/app/issues/x#issuecomment-42":            {},
		"https://github.com/acme/app/issues/7#issuecomment-0":             {},
		"https://github.com/acme/app/issues/0#issuecomment-42":            {},
		"https://github.com/acme/app/issues/7#issuecomment-42#more":       {},
		"": {},
	} {
		if got, ok := parseRef(url); ok != (want != ref{}) || ok && got != want {
			t.Errorf("%s: %+v %v", url, got, ok)
		}
	}
}

// What the command is told to record and to have posted is what the gate then accepts.
func TestRework(t *testing.T) {
	w := newWorld()
	w.deliver(w.brief("1", nil), builder)
	w = w.branch()
	b := w.ByID["x/1"]
	if r, why := New(w.Tree).Rework(b); why != nil || !r.Delivered || len(r.Edits)+len(r.Missing) != 0 {
		t.Errorf("nothing changed: %+v", r)
	}
	b.Checks = []fact.Check{testCheck("2")} // a renumbering
	w.push(builder, b.Path)
	r, _ := New(w.Tree).Rework(b)
	if len(r.Edits) != 2 || len(r.Missing) != 2 || r.Human {
		t.Fatalf("%+v", r)
	}
	for i := range r.Missing {
		w.add(b, fact.Event{Kind: fact.KCheckChange, By: builder, Change: &r.Missing[i]}, builder)
	}
	if again, _ := New(w.Tree).Rework(b); len(again.Edits) != 2 || len(again.Missing) != 0 {
		t.Errorf("on record: %+v", again)
	}
	stopped(t, w, "needs-second")
	w.say(b, ada, r.Approve)
	clean(t, w)
	for _, side := range []*tree.Tree{w.Tree, w.Base} { // a note that hides nothing does not stop it, an unread file does
		side.Gaps = []tree.Gap{{Path: b.Path, Why: "result-prose: a word"}}
		if _, why := New(w.Tree).Rework(b); why != nil {
			t.Errorf("a harmless gap: %v", why)
		}
		side.Gaps[0].Why = "broken"
		if _, why := New(w.Tree).Rework(b); why == nil {
			t.Error("an unread brief was judged")
		}
		side.Gaps = nil
	}
}

// Before the work lands a check is just as easy to fit to it, in the change that brings the work or
// in a small one before.
func TestChecksThatAPersonDecidesOnAreFixed(t *testing.T) {
	line := func(b *tree.Brief) string { return "approve x/1 check-change " + ChecksDigest(b.Checks) }
	record := func(w *world, b *tree.Brief, old string, by fact.Actor) {
		w.push(by, b.Path)
		w.add(b, fact.Event{Kind: fact.KCheckChange, By: by, Change: &fact.CheckChange{Check: "1", Old: old, New: b.Checks[0].Hash(), Why: "it was too strict"}}, by)
	}
	risk := func(_ *world, b *tree.Brief) { b.Risk.Customer, b.Gate, b.DecisionIssue = true, "human", 7 }
	ruled := func(w *world, b *tree.Brief) {
		c := w.say(b, ada, "approve x/1 ruling")
		b.Ruling = "https://github.com/" + repo + "/issues/7#issuecomment-" + strconv.FormatInt(c.ID, 10)
	}
	let := func(w *world, b *tree.Brief) { guardedBrief(b); w.say(b, ada, "approve x/1 design") }
	begun := func(w *world, b *tree.Brief) { let(w, b); w.state(b, fact.InProgress) }
	for name, c := range map[string]struct {
		on   func(w *world, b *tree.Brief) // main
		do   func(w *world, b *tree.Brief, old string)
		want string
	}{
		"an open brief":                {on: func(*world, *tree.Brief) {}},
		"one with a risk, not let yet": {on: risk, want: "check-edited"},
		"the link to the ruling goes":  {on: ruled, do: func(_ *world, b *tree.Brief, _ string) { b.Ruling = "" }, want: "check-edited"},
		"the link comes along":         {on: func(*world, *tree.Brief) {}, do: func(w *world, b *tree.Brief, _ string) { ruled(w, b) }, want: "check-edited"},
		"set back first":               {on: func(w *world, b *tree.Brief) { begun(w, b); w.state(b, fact.Todo) }, want: "check-edited"},
		"begun, silently":              {on: begun, want: "check-edited"},
		"begun, on record":             {on: begun, do: func(w *world, b *tree.Brief, old string) { record(w, b, old, builder) }, want: "needs-second"},
		"approved by its own author": {on: begun, do: func(w *world, b *tree.Brief, old string) {
			record(w, b, old, builder)
			w.say(b, builder, line(b))
		}, want: "own-approval"},
		"approved by who does the work here": {on: begun, do: func(w *world, b *tree.Brief, old string) {
			w.push(verifier, "app/main.go")
			record(w, b, old, builder)
			w.say(b, verifier, line(b))
		}, want: "own-approval"},
		"approved by another": {on: begun, do: func(w *world, b *tree.Brief, old string) {
			record(w, b, old, builder)
			w.say(b, reviewer, line(b))
		}},
		"let to begin, and begun here": {on: let, do: func(w *world, b *tree.Brief, _ string) { w.state(b, fact.InProgress) }, want: "check-edited"},
		"begun by the change alone":    {on: risk, do: func(w *world, b *tree.Brief, _ string) { w.state(b, fact.InProgress) }, want: "check-edited"},
		"the risk is taken off too":    {on: begun, do: func(_ *world, b *tree.Brief, _ string) { b.Risk, b.Gate = fact.Risk{}, "model" }, want: "check-edited"},
		"no risk, but a person ruled":  {on: ruled, want: "check-edited"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			b := w.brief("1", nil)
			c.on(w, b)
			w = w.branch()
			b = w.ByID["x/1"]
			b.Checks[0].Expect = append([]fact.Expect{}, b.Checks[0].Expect...)
			old := b.Checks[0].Hash()
			b.Checks[0].Run = "true"
			if c.do != nil {
				c.do(w, b, old)
			}
			w.fold()
			if c.want == "" {
				clean(t, w)
			} else {
				stopped(t, w, c.want)
			}
		})
	}
	// One more check asks for more.
	w := newWorld()
	begun(w, w.brief("1", nil))
	w = w.branch()
	b := w.ByID["x/1"]
	b.Checks = append(b.Checks, testCheck("2"))
	clean(t, w)

	// What an agent approved before the work landed still counts when the brief is verified, and an
	// edit after it needs a person.
	w = newWorld()
	b = w.brief("1", nil)
	begun(w, b)
	old := b.Checks[0].Hash()
	b.Checks[0].Run = "test it more"
	record(w, b, old, builder)
	w.say(b, reviewer, line(b))
	w.deliver(b, builder)
	w.pass(b)
	allowed(t, w, b.ID, fact.Verified)
	old = b.Checks[0].Hash()
	b.Checks[0].Run = "test it less"
	record(w, b, old, builder)
	w.say(b, reviewer, line(b))
	w.pass(b)
	refused(t, w, b.ID, fact.Verified, "needs-second")
	w.say(b, ada, line(b))
	allowed(t, w, b.ID, fact.Verified)
}

// What a person said is found through these links, so taking one away would free the brief of it.
func TestLinksToADecisionAreFixed(t *testing.T) {
	line := func(b *tree.Brief) string {
		return "approve x/1 relink " + fact.Digest([3]string{b.Design, b.Ruling, strconv.Itoa(b.DecisionIssue)})
	}
	for name, c := range map[string]struct {
		do   func(w *world, b *tree.Brief)
		want string
	}{
		"nothing":                {do: func(*world, *tree.Brief) {}},
		"the design goes":        {func(_ *world, b *tree.Brief) { b.Design = "" }, "needs-second"},
		"another design":         {func(_ *world, b *tree.Brief) { b.Design = "DR-2" }, "needs-second"},
		"the ruling goes":        {func(_ *world, b *tree.Brief) { b.Ruling = "" }, "needs-second"},
		"another issue":          {func(_ *world, b *tree.Brief) { b.DecisionIssue = 8 }, "needs-second"},
		"no issue":               {func(_ *world, b *tree.Brief) { b.DecisionIssue = 0 }, "needs-second"},
		"approved by its author": {func(w *world, b *tree.Brief) { b.Design = ""; w.push(builder, b.Path); w.say(b, builder, line(b)) }, "own-approval"},
		"approved without a digest": {func(w *world, b *tree.Brief) {
			b.Design = ""
			w.push(builder, b.Path)
			w.say(b, reviewer, "approve x/1 relink")
		}, "approval-elsewhere"},
		"approved, then another": {func(w *world, b *tree.Brief) {
			b.Design = ""
			w.push(builder, b.Path)
			w.say(b, reviewer, line(b))
			b.Ruling = ""
		}, "approval-elsewhere"},
		"approved by a stranger": {func(w *world, b *tree.Brief) {
			b.Design = ""
			w.push(builder, b.Path)
			w.say(b, fact.Actor{Login: "who-login", UID: 99, Kind: "human"}, line(b))
		}, "needs-second"},
		"nobody read the forge": {func(w *world, b *tree.Brief) { b.Design = ""; w.Forge = nil }, "forge-unread"},
		"the brief goes":        {func(w *world, _ *tree.Brief) { w.Streams[0].Briefs = nil; clear(w.ByID) }, "history-rewritten"},
		"approved by another":   {do: func(w *world, b *tree.Brief) { b.Design = ""; w.push(builder, b.Path); w.say(b, reviewer, line(b)) }},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			b := w.brief("1", func(b *tree.Brief) { b.Design = "DR-1" })
			said := w.say(b, ada, "approve x/1 ruling")
			b.Ruling = "https://github.com/" + repo + "/issues/7#issuecomment-" + strconv.FormatInt(said.ID, 10)
			w = w.branch()
			b = w.ByID["x/1"]
			c.do(w, b)
			if c.want == "" {
				clean(t, w)
			} else {
				stopped(t, w, c.want)
			}
		})
	}
	w := newWorld()
	w.brief("1", nil)
	w = w.branch()
	w.ByID["x/1"].Design, w.ByID["x/1"].DecisionIssue = "DR-1", 7
	clean(t, w)
}

func TestGuardedCheckChangeNeedsAHuman(t *testing.T) {
	w, b := ready()
	w = w.branch()
	b = w.ByID[b.ID]
	b.Checks = append(b.Checks, testCheck("2"))
	w.push(builder, b.Path)
	w.add(b, fact.Event{Kind: fact.KCheckChange, By: builder, Change: &fact.CheckChange{Check: "2", New: b.Checks[1].Hash()}}, builder)
	w.say(b, reviewer, "approve x/1 check-change "+ChecksDigest(b.Checks))
	stopped(t, w, "needs-second")
	w.say(b, ada, "approve x/1 check-change "+ChecksDigest(b.Checks))
	clean(t, w)
}

// 8: the gate comes from the risk answers, whatever the gate field says.
func TestRiskAloneGuards(t *testing.T) {
	for _, r := range []fact.Risk{{Regulatory: true}, {Customer: true}, {Irreversible: true}, {SensitiveData: true}} {
		w := newWorld()
		b := w.brief("1", func(b *tree.Brief) { b.Risk = r })
		w.deliver(b, builder)
		w.review(b, reviewer)
		w.pass(b)
		refused(t, w, b.ID, fact.Implemented, "needs-ruling")
		refused(t, w, b.ID, fact.Done, "needs-human")
	}
}

func TestDesignRecord(t *testing.T) {
	later := func(b *tree.Brief) { guardedBrief(b); b.Authored = t0; b.Design = "DR-a" }
	rec := func(by, link string) []tree.Record {
		return []tree.Record{{ID: "DR-a", Fields: map[string]any{"decided-by": by, "ruling": link}}}
	}
	w := newWorld()
	b := w.brief("1", later)
	refused(t, w, b.ID, fact.InProgress, "needs-design")
	w.Reg.Decisions = rec("human:<name>", "")
	refused(t, w, b.ID, fact.InProgress, "needs-design")
	for _, c := range [][2]string{{"human:ada 2026-11-01", ""}, {"human:<name>", "https://github.com/acme/app/issues/7#issuecomment-1"}} {
		w.Reg.Decisions = rec(c[0], c[1])
		if c[1] != "" { // a person may have said something there since
			refused(t, w, b.ID, fact.InProgress, "forge-unread")
			w.Forge.Issues[7] = &tree.Issue{Number: 7, Comments: tree.Read[tree.Comment]()}
		}
		allowed(t, w, b.ID, fact.InProgress) // already landed
	}

	w.Reg.Decisions = nil
	delete(w.Forge.Issues, 7)
	w.say(b, ada, "approve DR-a")
	id := first(w.Forge.Issues[7].Comments).ID
	w = w.branch()
	w.Reg.Decisions = rec("human:ada", "")
	refused(t, w, b.ID, fact.InProgress, "needs-design")
	w.Reg.Decisions = rec("human:ada", "https://github.com/acme/app/issues/7#issuecomment-1")
	refused(t, w, b.ID, fact.InProgress, "no-such-comment")
	w.Reg.Decisions = rec("human:ada", "https://github.com/acme/app/issues/7#issuecomment-"+fmtInt(id))
	allowed(t, w, b.ID, fact.InProgress)
	words := *first(w.Forge.Issues[7].Comments)
	words.Body = "approve DR-a\nRuling-Subject: DR-a"
	w.Forge.Issues[7].Comments = tree.Read(words)
	refused(t, w, b.ID, fact.InProgress, "ruling-unbound") // nobody can tell what it is about

	// A date typed in the change does not take a brief out of the gate.
	w.Reg.Decisions = nil
	w.ByID[b.ID].Authored = t0.AddDate(-1, 0, 0)
	refused(t, w, b.ID, fact.InProgress, "needs-design")
	w.brief("2", func(b *tree.Brief) { guardedBrief(b); b.Authored = t0.AddDate(-1, 0, 0) })
	refused(t, w, "x/2", fact.InProgress, "needs-design")
}

// Converting writes the status that a record's page gave as a field; that says nothing new.
func TestAConvertedDesignRecordIsTheSame(t *testing.T) {
	with := func(kv ...string) map[string]any {
		m := map[string]any{"decided-by": "human:ada", "status": "draft"}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i]] = kv[i+1]
		}
		return m
	}
	for name, c := range map[string]struct {
		was   string // the status word on the old page
		now   map[string]any
		same  bool
		later bool // the change converts nothing
	}{
		"converted":           {"draft", with(), true, false},
		"by any other change": {"draft", with(), false, true},
		"another status":      {"draft", with("status", "approved"), false, false},
		"no status before":    {"", with("status", ""), false, false},
		"another person":      {"draft", with("decided-by", "human:grace"), false, false},
		"a ruling came with":  {"draft", with("ruling", "https://github.com/acme/app/issues/7#issuecomment-1"), false, false},
	} {
		w := newWorld()
		w.brief("1", nil)
		w.Streams[0].Native = false
		w = w.branch()
		w.Streams[0].Native = !c.later
		w.Base.Reg.Decisions = []tree.Record{{ID: "DR-a", Path: "docs/streams/decisions/DR-a.md", Fields: map[string]any{"decided-by": "human:ada"}}}
		w.Base.ReadBy(func(string) ([]byte, error) {
			return []byte("---\nid: DR-a\n---\n\n**Status:** " + c.was + "\n\n## Why\n"), nil
		})
		w.Reg.Decisions = []tree.Record{{ID: "DR-a", Path: "docs/streams/decisions/DR-a.md", Fields: c.now}}
		if c.same {
			onlyConversion(t, w)
		} else if !slices.ContainsFunc(Transitions(w.Tree), func(f tree.Finding) bool { return f.Path == "docs/streams/decisions/DR-a.md" && f.Sev == tree.Problem }) {
			t.Errorf("%s: nobody asks who decided it", name)
		}
	}
}

func TestRecordedRuling(t *testing.T) {
	setup := func(by fact.Actor, body string) (*world, *tree.Brief) {
		w := newWorld()
		b := w.brief("1", guardedBrief)
		c := w.say(b, by, body)
		b.Ruling = "https://github.com/acme/app/issues/7#issuecomment-" + fmtInt(c.ID)
		w.deliver(b, builder)
		return w, b
	}
	w, b := setup(ada, "Going with option B for x/1, as written.")
	allowed(t, w, b.ID, fact.Implemented)
	b.DecisionIssue = 8
	refused(t, w, b.ID, fact.Implemented, "bad-ruling")
	for _, c := range []struct {
		by         fact.Actor
		body, code string
	}{
		{ada, "Going with option B.", "ruling-elsewhere"},
		{ada, "x/11 is fine", "ruling-elsewhere"},
		{builder, "ada says x/1 is fine", "not-human"},
		{mallory, "x/1 is fine", "not-mapped"},
		{ada, "reject x/1", "approval-refused"},
	} {
		w, b := setup(c.by, c.body)
		refused(t, w, b.ID, fact.Implemented, c.code)
	}
	w, b = setup(ada, "x/1: B")
	w.Forge.Issues[7].Body = "<!-- decision-gate: x/2 -->"
	refused(t, w, b.ID, fact.Implemented, "wrong-issue")
	for body, ok := range map[string]bool{"<!-- decision-gate: app:x:01 -->": true, "<!-- decision-gate: other:x:1 -->": false} {
		w.Forge.Issues[7].Body = body
		if got := Decide(w.Tree, b.ID, fact.Implemented).Result == fact.Pass; got != ok {
			t.Errorf("%s: %v", body, got)
		}
	}
	w.Reg.Cell = "home"
	w.Reg.Aliases = map[string]tree.Alias{"ap": {Repo: repo}, "ot": {Repo: "acme/other"}}
	for id, ok := range map[string]bool{"home:ap:x:1": true, "away:ap:x:1": false, "home:ot:x:1": false, "ap:x:1": true, "x:1": true, "uuid-1": true, "a:home:ap:x:1": false, "": false} {
		w.Forge.Issues[7].Body = "<!-- decision-gate: " + id + " -->"
		if got := Decide(w.Tree, b.ID, fact.Implemented).Result == fact.Pass; got != ok {
			t.Errorf("%q: %v", id, got)
		}
	}
	// A link added by a change is judged even when nothing moves.
	w = newWorld()
	w.brief("1", nil)
	w = w.branch()
	w.ByID["x/1"].Ruling, w.ByID["x/1"].DecisionIssue = "https://github.com/acme/app/issues/7#issuecomment-1", 7
	stopped(t, w, "forge-unread")
}

func TestGuardedBriefNeedsAStrongVerifier(t *testing.T) {
	for name, c := range map[string]struct {
		code string // "" = it counts
		do   func(e *fact.Event)
	}{
		"strong":                          {"", func(e *fact.Event) {}},
		"a model that is not listed":      {"weak-tier", func(e *fact.Event) { e.Run.Model = "best-2" }},
		"part of a listed name":           {"weak-tier", func(e *fact.Event) { e.Run.Model = "best" }},
		"more than a listed name":         {"weak-tier", func(e *fact.Event) { e.Run.Model = "best-1-small" }},
		"a list in place of a name":       {"weak-tier", func(e *fact.Event) { e.Run.Model = "best-1,best-2" }},
		"no model":                        {"tier-unknown", func(e *fact.Event) { e.Run.Model = "" }},
		"a listed model run as weak":      {"weak-tier", func(e *fact.Event) { e.Run.Tier = "any" }},
		"converted, a model not listed":   {"", func(e *fact.Event) { e.Run.Model, e.Basis = "best-2", fact.Imported }},
		"weak":                            {"weak-tier", func(e *fact.Event) { e.Run.Tier = "any" }},
		"local":                           {"weak-tier", func(e *fact.Event) { e.Run.Tier = "local" }},
		"no tier":                         {"tier-unknown", func(e *fact.Event) { e.Run.Tier = "" }},
		"a tier it does not know":         {"tier-unknown", func(e *fact.Event) { e.Run.Tier = "unknown" }},
		"another spelling":                {"weak-tier", func(e *fact.Event) { e.Run.Tier = "strong-ish" }},
		"a strong model and no tier":      {"tier-unknown", func(e *fact.Event) { e.Run.Tier, e.Run.Model = "", "strong" }},
		"a person's name on a weak run":   {"weak-tier", func(e *fact.Event) { e.Run.Tier, e.By.For = "any", "ada" }},
		"a mapped human":                  {"", func(e *fact.Event) { e.Run.Tier, e.By = "", ada }},
		"software on the human's account": {"tier-unknown", func(e *fact.Event) { e.Run.Tier, e.By = "", ada; e.By.For = "ada" }},
		"converted, no tier":              {"", func(e *fact.Event) { e.Run.Tier, e.Basis = "", fact.Imported }},
		"converted, weak":                 {"weak-tier", func(e *fact.Event) { e.Run.Tier, e.Basis = "any", fact.Imported }},
	} {
		t.Run(name, func(t *testing.T) {
			for _, guard := range []bool{true, false} {
				w := newWorld()
				b := w.brief("1", nil)
				if guard {
					guardedBrief(b)
				}
				w.say(b, ada, "approve x/1 design")
				w.deliver(b, builder)
				e := w.result(b, fact.Pass, w.Git.Head)
				c.do(&e)
				w.add(b, e, e.By)
				if c.code == "" || !guard {
					allowed(t, w, b.ID, fact.Verified)
				} else {
					refused(t, w, b.ID, fact.Verified, c.code)
				}
			}
		})
	}
	// A weak run converted by the change itself is no past.
	w, b := ready()
	b.Events = b.Events[:len(b.Events)-1]
	w = w.branch()
	e := w.result(b, fact.Pass, w.Git.Head)
	e.Basis, e.Run.Tier = fact.Imported, ""
	w.add(w.ByID[b.ID], e, verifier)
	refused(t, w, b.ID, fact.Verified, "basis-not-on-base")
	// Without a list no model is strong. A person still verifies, and an unguarded brief needs neither.
	for _, none := range []func(*world){func(w *world) { w.Config.Strong = nil }, func(w *world) { w.Config.Strong = trust.Models{} }} {
		w, b = ready()
		none(w)
		refused(t, w, b.ID, fact.Verified, "weak-tier")
		e = w.result(b, fact.Pass, w.Git.Head)
		e.Run.Tier, e.Run.Model, e.By = "", "", ada
		w.add(b, e, ada)
		allowed(t, w, b.ID, fact.Verified)
	}
	// A strong run answers for the weak one after it.
	w, b = ready()
	e = w.result(b, fact.Pass, w.Git.Head)
	e.Run.Tier = "any"
	w.add(b, e, verifier)
	allowed(t, w, b.ID, fact.Verified)
}

func TestSecurityReviewIsItsOwnFact(t *testing.T) {
	security := func(w *world, b *tree.Brief, c *tree.Comment, k fact.Kind) {
		w.add(b, fact.Event{Kind: k, By: writer, Approval: &fact.Approval{Repo: repo, Issue: 7, Comment: c.ID, Scope: scopeSecurity, Verdict: fact.Pass}}, writer)
	}
	for name, c := range map[string]struct {
		proven bool
		do     func(w *world, b *tree.Brief)
	}{
		"nothing": {false, func(w *world, b *tree.Brief) {}},
		"an approval event": {true, func(w *world, b *tree.Brief) {
			security(w, b, w.say(b, reviewer, "approve x/1 security"), fact.KApproval)
		}},
		"a review event":       {true, func(w *world, b *tree.Brief) { security(w, b, w.say(b, ada, "approve x/1 security"), fact.KReview) }},
		"the comment alone":    {true, func(w *world, b *tree.Brief) { w.say(b, reviewer, "approve x/1 security") }},
		"an ordinary review":   {false, func(w *world, b *tree.Brief) { w.review(b, reviewer) }},
		"an unscoped approval": {false, func(w *world, b *tree.Brief) { w.say(b, ada, "approve x/1") }},
		"the word in a cell":   {false, func(w *world, b *tree.Brief) { b.Meta = map[string]any{"reviewed": "+security-review(pass)"} }},
		"the word in a note": {false, func(w *world, b *tree.Brief) {
			w.add(b, fact.Event{Kind: fact.KReview, By: reviewer, Note: "security-review(pass)"}, reviewer)
		}},
		"the word in a sentence": {false, func(w *world, b *tree.Brief) {
			security(w, b, w.say(b, reviewer, "security-review(pass) for x/1"), fact.KReview)
		}},
		"an event with no comment": {false, func(w *world, b *tree.Brief) {
			w.say(b, ada, "hello")
			security(w, b, &tree.Comment{ID: 5}, fact.KApproval)
		}},
		"by whoever wrote it": {false, func(w *world, b *tree.Brief) {
			security(w, b, w.say(b, builder, "approve x/1 security"), fact.KApproval)
		}},
		"by a stranger": {false, func(w *world, b *tree.Brief) {
			security(w, b, w.say(b, mallory, "approve x/1 security"), fact.KApproval)
		}},
		"edited": {false, func(w *world, b *tree.Brief) { w.say(b, reviewer, "approve x/1 security").Edited = true }},
		"of another brief": {false, func(w *world, b *tree.Brief) {
			security(w, b, w.say(b, reviewer, "approve x/2 security"), fact.KApproval)
		}},
		"with no forge": {false, func(w *world, b *tree.Brief) {
			security(w, b, w.say(b, reviewer, "approve x/1 security"), fact.KApproval)
			w.Forge = nil
		}},
	} {
		t.Run(name, func(t *testing.T) {
			w, b := ready()
			w.say(b, ada, "approve x/1 delivery")
			w.state(b, fact.Done)
			c.do(w, b)
			fs := SecurityReviews(w.Tree)
			if c.proven != (len(fs) == 0) {
				t.Fatalf("got %v", fs)
			}
			for _, f := range fs {
				if f.Sev != tree.Notice || f.Brief != b.ID || f.Unknown != (w.Forge == nil) {
					t.Errorf("got %+v", f)
				}
			}
		})
	}
	w := newWorld()
	b := w.brief("1", nil)
	w.state(b, fact.Done) // not guarded
	g := w.brief("2", guardedBrief)
	w.state(g, fact.Verified) // not finished
	if fs := SecurityReviews(w.Tree); len(fs) != 0 {
		t.Errorf("got %v", fs)
	}
	// A change may only record one that is real.
	w, b = ready()
	c := w.say(b, builder, "approve x/1 security")
	ok := w.say(b, reviewer, "approve x/1 security")
	w = w.branch()
	security(w, w.ByID[b.ID], ok, fact.KReview)
	clean(t, w)
	security(w, w.ByID[b.ID], c, fact.KReview)
	stopped(t, w, "own-approval")
}

func TestDecisionsAreReadInOrder(t *testing.T) {
	w, b := ready()
	w.say(b, ada, "hold x/1 delivery")
	refused(t, w, b.ID, fact.Done, "approval-refused")
	w.say(b, ada, "approve x/1 delivery") // settled after all
	allowed(t, w, b.ID, fact.Done)
	w.say(b, mallory, "reject x/1") // a stranger takes nothing back
	allowed(t, w, b.ID, fact.Done)
	w.say(b, ada, "reject x/1").Edited = true
	if Decide(w.Tree, b.ID, fact.Done).Result == fact.Pass {
		t.Error("a human's edited refusal was ignored")
	}

	// A ruling link holds only until the human takes it back.
	w = newWorld()
	b = w.brief("1", guardedBrief)
	b.Ruling = "https://github.com/acme/app/issues/7#issuecomment-" + fmtInt(w.say(b, ada, "x/1: option B").ID)
	w.deliver(b, builder)
	allowed(t, w, b.ID, fact.Implemented)
	w.say(b, ada, "hold x/1 design")
	refused(t, w, b.ID, fact.Implemented, "approval-refused")
}

func TestChangeCannotPickItsDecisionIssue(t *testing.T) {
	w := newWorld()
	b := w.brief("1", guardedBrief)
	w.say(b, ada, "hello")
	b.DecisionIssue = 8
	w.say(b, ada, "approve x/1 withdraw") // said elsewhere, long ago
	b.DecisionIssue = 7
	w = w.branch()
	w.ByID[b.ID].DecisionIssue = 8
	w.state(w.ByID[b.ID], fact.Withdrawn)
	stopped(t, w, "needs-ruling")
}

func TestDesignRecordIsOneRecordByItsHuman(t *testing.T) {
	w := newWorld()
	w.Config.Humans["bob"] = mallory
	b := w.brief("1", func(b *tree.Brief) { guardedBrief(b); b.Authored = t0 })
	refused(t, w, b.ID, fact.InProgress, "needs-design")
	b.Design = "DR-a"
	by := func(name, link string) tree.Record {
		return tree.Record{ID: "DR-a", Fields: map[string]any{"decided-by": "human:" + name, "ruling": link}}
	}
	w.Reg.Decisions = []tree.Record{by("ada", ""), by("bob", "")}
	refused(t, w, b.ID, fact.InProgress, "ambiguous")

	link := func(c *tree.Comment) string {
		return "https://github.com/acme/app/issues/7#issuecomment-" + fmtInt(c.ID)
	}
	yes, vague, app := link(w.say(b, ada, "approve DR-a")), link(w.say(b, ada, "fine by me")), link(w.say(b, reviewer, "approve DR-a"))
	names, brief := link(w.say(b, ada, "Ruling on DR-a: option 1.")), link(w.say(b, ada, "x/1: go with option 1"))
	b.DecisionIssue = 8
	on8 := func(c *tree.Comment) string { return strings.Replace(link(c), "/7#", "/8#", 1) }
	early := on8(w.say(b, ada, "approve DR-a"))
	no, both := on8(w.say(b, ada, "reject DR-a")), on8(w.say(b, ada, "approve DR-a once the limit is known"))
	b.DecisionIssue = 7
	w.Reg.Decisions = nil
	w = w.branch()
	for _, c := range []struct{ name, link, code string }{
		{"ada", yes, ""}, {"<name>", yes, ""}, {"<name>", app, "not-human"}, {"<name>", vague, "needs-design"}, {"ada", names, ""}, {"ada", brief, ""},
		{"ada", no, "approval-refused"}, {"ada", both, ""}, {"ada", early, "approval-refused"}, {"bob", yes, "needs-design"}, {"ada", vague, "needs-design"}, {"ada", app, "not-human"}, {"carol", yes, "needs-design"},
	} {
		w.Reg.Decisions = []tree.Record{by(c.name, c.link)}
		if c.code == "" {
			allowed(t, w, b.ID, fact.InProgress)
		} else {
			refused(t, w, b.ID, fact.InProgress, c.code)
			stopped(t, w, c.code) // so no later change can call it landed
		}
	}

	// Work that had started before the conversion is not sent back for a record.
	w = newWorld()
	b = w.brief("1", func(b *tree.Brief) { guardedBrief(b); b.Authored = t0 })
	w.add(b, fact.Event{Kind: fact.KState, Basis: fact.Imported, State: &fact.StateChange{To: fact.InProgress}}, writer)
	w.say(b, ada, "approve x/1 design")
	w.deliver(b, builder)
	allowed(t, w, b.ID, fact.Implemented)
}

// What was not asked of a brief before the conversion is not asked when it is signed off after it,
// neither by the decision nor by the check of what that writes. Starting again ends this.
func TestAConvertedBriefCanBeSignedOff(t *testing.T) {
	for back, code := range map[fact.Status]string{"": "", fact.InProgress: "", fact.Todo: "needs-design"} {
		w := newWorld()
		b := w.brief("1", func(b *tree.Brief) { guardedBrief(b); b.Authored = t0 })
		w.say(b, ada, "approve x/1 design")
		w.deliver(b, builder)
		w.review(b, reviewer)
		w.add(b, fact.Event{Kind: fact.KState, Basis: fact.Imported, State: &fact.StateChange{To: fact.Implemented}}, writer)
		if back != "" {
			w.state(b, back)
			w.state(b, fact.Implemented)
		}
		if got := New(w.Tree).subject(b).converted(fact.Implemented); got != (back == "") {
			t.Errorf("%q: its delivery is taken as converted: %v", back, got) // what is done again is delivered again
		}
		w.pass(b)
		w.say(b, ada, "approve x/1 delivery")
		w = w.branch()
		b = w.ByID["x/1"]
		if code != "" {
			refused(t, w, b.ID, fact.Done, code)
		} else {
			allowed(t, w, b.ID, fact.Done)
		}
		w.state(b, fact.Verified)
		w.state(b, fact.Done)
		if code != "" {
			stopped(t, w, code)
		} else {
			clean(t, w)
		}
	}
}

// Whoever presses the merge button wrote nothing; whoever wrote the branch did.
func TestMergeButtonIsNotAuthorship(t *testing.T) {
	for author, code := range map[fact.Actor]string{builder: "", verifier: "own-work"} {
		w := newWorld()
		b := w.brief("1", nil)
		w.Git.ByHash["side"] = &tree.Commit{Hash: "side", Author: author, Parents: []string{hash(1)}, Code: true}
		c := w.merge(b, builder)
		c.Author, c.Parents = verifier, append(c.Parents, "side")
		w.Forge.Commits["side"] = &tree.Signed{SHA: "side", Changes: tree.Read(tree.Change{Number: c.PR, Merge: c.Hash, Opener: builder})}
		w.add(b, fact.Event{Kind: fact.KDelivery, By: writer, Delivery: &fact.Delivery{Repo: repo, PR: c.PR, Merge: c.Hash, Author: builder}}, writer)
		w.pass(b)
		if code == "" {
			allowed(t, w, b.ID, fact.Verified)
		} else {
			refused(t, w, b.ID, fact.Verified, code)
		}
	}
}

func TestBlockersNameWhoMustAct(t *testing.T) {
	for kind, owner := range map[string]string{"check-definition": "author", "environment": "operator", "human-action": "human", "implementation": "implementer", "": "implementer"} {
		for _, onRow := range []bool{true, false} {
			w := newWorld()
			b := w.brief("1", nil)
			w.deliver(b, builder)
			e := w.result(b, fact.Fail, w.Git.Head)
			if kind != "" && onRow {
				e.Run.Checks[0].Blocker = &fact.Blocker{Kind: kind}
			} else if kind != "" {
				e.Run.Blocker = &fact.Blocker{Kind: kind}
			}
			w.add(b, e, verifier)
			v := Decide(w.Tree, b.ID, fact.Verified)
			if v.Reasons[0].Owner != owner || (v.Reasons[0].Code == "blocked") != (kind != "") {
				t.Errorf("%q: %+v", kind, v.Reasons)
			}
		}
	}
}

// A blocker stands until a pass that counts comes after it.
func TestABlockerStandsUntilTheCheckPasses(t *testing.T) {
	stop := &fact.Blocker{Kind: "environment", Ref: "no database"}
	type step func(w *world, b *tree.Brief)
	run := func(res fact.Result, by fact.Actor, blocked bool) step {
		return func(w *world, b *tree.Brief) {
			e := w.result(b, res, w.Git.Head)
			if blocked {
				e.Run.Checks[0].Blocker = stop
			}
			e.By = by
			w.add(b, e, by)
		}
	}
	blocked := run(fact.Held, verifier, true)
	offline := func(w *world, _ *tree.Brief) { w.Forge = nil }
	for name, c := range map[string]struct {
		steps []step
		first string // "" = verified
		want  fact.Result
	}{
		"no later run":                 {[]step{blocked}, "blocked", fact.Held},
		"a pass after it":              {[]step{blocked, run(fact.Pass, verifier, false)}, "", fact.Pass},
		"a pass before it":             {[]step{run(fact.Pass, verifier, false), blocked}, "blocked", fact.Held},
		"the author's own pass":        {[]step{blocked, run(fact.Pass, builder, false)}, "own-work", fact.Fail},
		"a pass that names a blocker":  {[]step{run(fact.Pass, verifier, true)}, "blocked", fact.Unknown},
		"a later failure":              {[]step{blocked, run(fact.Fail, verifier, false)}, "blocked", fact.Fail},
		"a failure after it was ended": {[]step{blocked, run(fact.Pass, verifier, false), run(fact.Fail, verifier, false)}, "check-fail", fact.Fail},
		"a pass, and no forge":         {[]step{blocked, run(fact.Pass, verifier, false), offline}, "forge-unread", fact.Unknown},
		"the author's, and no forge":   {[]step{blocked, run(fact.Pass, builder, false), offline}, "own-work", fact.Fail},
		"no pass, and no forge":        {[]step{blocked, offline}, "blocked", fact.Held},
		"the check changed after it":   {[]step{blocked, func(_ *world, b *tree.Brief) { b.Checks[0].Run = "false" }}, "blocked", fact.Unknown},
	} {
		w := newWorld()
		b := w.brief("1", nil)
		w.deliver(b, builder)
		for _, s := range c.steps {
			s(w, b)
		}
		v := Decide(w.Tree, b.ID, fact.Verified)
		if v.Result != c.want || c.first != "" && v.Reasons[0].Code != c.first {
			t.Errorf("%s: %s %s, want %s first %s", name, v.Result, codes(v.Reasons), c.want, c.first)
		}
	}

	// In a run where one check is blocked, another that failed is not.
	w := newWorld()
	b := w.brief("1", func(b *tree.Brief) {
		b.Checks = append(b.Checks, fact.Check{ID: "2", Run: "false", Class: b.Checks[0].Class})
	})
	w.deliver(b, builder)
	e := w.result(b, fact.Fail, w.Git.Head)
	e.Run.Blocker, e.Run.Checks[1].Blocker = stop, stop
	w.add(b, e, verifier)
	if v := Decide(w.Tree, b.ID, fact.Verified); codes(v.Reasons) != "blocked,check-fail,check-fail" || !strings.Contains(v.Reasons[0].Detail, "check 2") {
		t.Errorf("one blocked check: %+v", v.Reasons)
	}
}

// What could not be read is said to be unread, not said to be missing.
func TestMissingEvidenceIsNamedAsUnread(t *testing.T) {
	w, b := ready()
	w.Forge = nil
	if v := Decide(w.Tree, b.ID, fact.Done); v.Result == fact.Pass || !has(v.Reasons, "forge-unread") || has(v.Reasons, "needs-human") {
		t.Errorf("%+v", v)
	}
	if why := New(w.Tree).subject(b).signedOff(fact.Done); !has(why, "forge-unread") {
		t.Errorf("%+v", why)
	}

	// A converted brief may have no delivery on record; an approval then covers nothing known.
	w = newWorld()
	b = w.brief("1", guardedBrief)
	w.add(b, fact.Event{Kind: fact.KState, Basis: fact.Imported, State: &fact.StateChange{To: fact.Implemented}}, writer)
	if why := New(w.Tree).subject(b).afterDelivery(proven{at: w.Now}); !has(why, "delivery-unknown") {
		t.Errorf("%+v", why)
	}
}

func TestMissingNamesEachRecordOnce(t *testing.T) {
	w := newWorld()
	b := w.brief("1", func(b *tree.Brief) { guardedBrief(b); b.Authored = t0 })
	plain := w.brief("2", nil)
	b.DecisionIssue = 0
	want := func(b *tree.Brief, rs ...Record) {
		t.Helper()
		if got := New(w.Tree).Missing(b); !reflect.DeepEqual(got, rs) {
			t.Errorf("%s misses %v, want %v", b.ID, got, rs)
		}
	}
	want(plain)
	want(b, DesignRecord, DecisionIssue)
	b.DecisionIssue, b.Design = 7, "DR-a"
	want(b, DesignRecord, Ruling) // there is no such record
	w.Reg.Decisions = []tree.Record{{ID: "DR-a", Path: "docs/streams/decisions/DR-a.md", Fields: map[string]any{}}}
	want(b, DesignRecord, Ruling) // nobody decided it
	w.Reg.Decisions[0].Fields["decided-by"] = "human:ada"
	w.Reg.Decisions[0].Fields["ruling"] = "https://github.com/" + repo + "/issues/7#issuecomment-" + fmtInt(w.say(b, ada, "approve DR-a").ID)
	want(b, Ruling)
	w.say(b, ada, "approve x/1 design")
	want(b)

	b.Gate, b.Design, b.Risk.Customer = "model", "", true
	want(b, DesignRecord)
}

func TestFailsFirst(t *testing.T) {
	for _, c := range []struct {
		risk bool
		tag  string
		want bool
	}{{false, "", false}, {true, "", true}, {false, "live", true}, {false, "slow", false}} {
		if got := FailsFirst(&tree.Brief{Risk: fact.Risk{Customer: c.risk}}, fact.Check{Tags: []string{c.tag}}); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
}

// Someone without a forge id wrote part of the delivery: it could have been the approver.
func TestUnidentifiedAuthorMayBeTheApprover(t *testing.T) {
	w := newWorld()
	b := w.brief("1", nil)
	w.deliver(b, builder)
	if why := New(w.Tree).subject(b).outside(reviewer); len(why) != 0 {
		t.Errorf("%+v", why)
	}
	w.Git.Delivered[b.ID][0].Author = fact.Actor{Login: "somebody"}
	if why := New(w.Tree).subject(b).outside(reviewer); !has(why, "actor-unknown") {
		t.Errorf("%+v", why)
	}
}

// A review counts only when the forge ties an identified reviewer to the commit that merged.
func TestReviewIsTiedToTheMergedCommit(t *testing.T) {
	type review = func(w *world, pr *tree.PR, r *tree.Review)
	for name, c := range map[string]struct {
		code string
		do   review
	}{
		"as it should be":           {"", func(*world, *tree.PR, *tree.Review) {}},
		"by a mapped human":         {"", func(_ *world, _ *tree.PR, r *tree.Review) { r.Author = ada }},
		"no head commit":            {"review-unproven", func(_ *world, pr *tree.PR, _ *tree.Review) { pr.HeadSHA = "" }},
		"another merge commit":      {"review-unproven", func(_ *world, pr *tree.PR, _ *tree.Review) { pr.Merge = "other" }},
		"the pull request not read": {"review-unproven", func(w *world, pr *tree.PR, _ *tree.Review) { delete(w.Forge.PRs, pr.Number) }},
		"nobody the forge knows": {"needs-review", func(w *world, _ *tree.PR, r *tree.Review) {
			w.Config.Humans["bob"] = fact.Actor{Login: "bob-login"} // a map entry without an id matches nobody
			r.Author = fact.Actor{Login: "bob-login"}
		}},
	} {
		w := newWorld()
		b := w.brief("1", nil)
		merge := w.deliver(b, builder)
		w.review(b, reviewer)
		pr := w.Forge.PRs[merge.PR]
		c.do(w, pr, first(pr.Reviews))
		why := New(w.Tree).subject(b).reviewed(fact.Done)
		if c.code == "" && len(why) != 0 || c.code != "" && !has(why, c.code) {
			t.Errorf("%s: %+v, want %q", name, why, c.code)
		}
	}
}

// What the forge did not give is reported with the forge's own reason, where it has one.
func TestUnreadSaysWhy(t *testing.T) {
	for _, c := range []struct{ area, why, after string }{
		{"", "", ""}, {"change change ", "no answer", ": no answer"}, {"issue issue ", "no answer", ": no answer"}, {"all", "no answer", ": no answer"},
	} {
		w := newWorld()
		b := w.brief("1", func(b *tree.Brief) { b.Issues = []string{repo + "#70"} })
		n := w.deliver(b, builder).PR
		delete(w.Forge.PRs, n)
		delete(w.Forge.Issues, 70)
		number := map[string]string{"change change ": strconv.Itoa(n), "issue issue ": "70"}[c.area]
		if c.area != "" {
			w.Forge.Missing = map[string]string{c.area + number: c.why}
		}
		s := New(w.Tree).subject(b)
		for area, said := range map[string]struct {
			why   []Reason
			start string
		}{
			"change change ": {s.reviewed(fact.Done), "the pull request of a delivery was not read from the forge"},
			"issue issue ":   {s.calm(fact.InProgress), "the labels of " + repo + "#70 were not read from the forge"},
		} {
			want := said.start
			if c.area == area || c.area == "all" {
				want += c.after
			}
			if !slices.ContainsFunc(said.why, func(r Reason) bool {
				rest, ok := strings.CutPrefix(r.Detail, want)
				return ok && !strings.HasPrefix(rest, ":")
			}) {
				t.Errorf("%q: %+v, want %q", c.area, said.why, want)
			}
		}
	}
}

// A change cannot bring in a converted delivery, whatever it says.
func TestConvertedDeliveryMustAlreadyBeThere(t *testing.T) {
	w := newWorld()
	w.brief("1", nil)
	c := w.push(builder)
	x := w.branch()
	b := x.ByID["x/1"]
	x.add(b, fact.Event{Kind: fact.KDelivery, Basis: fact.Imported, Delivery: &fact.Delivery{Merge: c.Hash, Author: builder}}, writer)
	refused(t, x, b.ID, fact.Implemented, "basis-not-on-base")
	stopped(t, x, "basis-not-on-base")
}

// Who changed the check must be known before somebody else can be said to have approved it.
func TestUnidentifiedEditorMayBeTheApprover(t *testing.T) {
	w := newWorld()
	b := w.brief("1", nil)
	w.deliver(b, builder)
	x := w.branch()
	y := x.ByID[b.ID]
	old := y.Checks[0]
	y.Checks = []fact.Check{testCheck("1")}
	y.Checks[0].Run = "test one"
	x.add(y, fact.Event{Kind: fact.KCheckChange, By: writer, Change: &fact.CheckChange{Check: "1", Old: old.Hash(), New: y.Checks[0].Hash()}}, writer)
	x.say(y, ada, "approve x/1 check-change "+ChecksDigest(y.Checks))
	clean(t, x)
	x.push(fact.Actor{Kind: "human"}, y.Path)
	stopped(t, x, "actor-unknown")
}

// A run that passed everything and waits for a person has passed, where a person signs anyway.
func TestAPassMayWaitForAPerson(t *testing.T) {
	for _, c := range []struct {
		kind  string
		guard bool
		code  string
	}{{"human-action", true, ""}, {"human-action", false, "run-contradicts"}, {"environment", true, "run-contradicts"}, {"", true, "run-contradicts"}} {
		w := newWorld()
		b := w.brief("1", func(b *tree.Brief) {
			if c.guard {
				b.Gate = "human"
			}
		})
		w.say(b, ada, "approve x/1 design")
		w.deliver(b, builder)
		e := w.result(b, fact.Pass, w.Git.Head)
		e.Run.Tier, e.Run.Blocker = "strong", &fact.Blocker{Kind: c.kind}
		w.add(b, e, verifier)
		if c.code != "" {
			refused(t, w, b.ID, fact.Verified, c.code)
			continue
		}
		allowed(t, w, b.ID, fact.Verified)
		refused(t, w, b.ID, fact.Done, "needs-human")
		w.say(b, ada, "approve x/1 delivery")
		refused(t, w, b.ID, fact.Done, "card-unread") // the card has to say what is still open: see TestAYesIsAboutWhatWasOpenThen
	}
}

// Whatever ties a merge to a brief says only where to look: the merge must hold work, and nobody may
// have taken the brief back since. An empty change that calls the brief implemented stands on that alone.
// Three ways to bind a run to the wrong delivery while every record agrees with the others. Only
// the merges that name the brief are known to be its work, so the last two can pass: what lands
// under the name of another brief is not seen here, whoever wrote or reviewed it.
func TestARunIsBoundToTheLatestDelivery(t *testing.T) {
	for name, c := range map[string]struct {
		act  func(w *world, b *tree.Brief)
		want string // the code that stops verified; "" = it passes
	}{
		"a run on the follow-up that landed first": {func(w *world, b *tree.Brief) {
			w.deliver(b, builder)
			w.pass(b)
			w.deliver(b, builder)
		}, "wrong-code"},
		"the same, run again": {func(w *world, b *tree.Brief) {
			w.deliver(b, builder)
			w.pass(b)
			w.deliver(b, builder)
			w.pass(b)
		}, ""},
		"a run between a slice nobody called one and the rest": {func(w *world, b *tree.Brief) {
			w.deliver(b, builder)
			w.pass(b)
			w.merge(b, builder) // on main, and not on record yet
		}, "wrong-code"},
		"a run between what the brief calls a part and the rest": {func(w *world, b *tree.Brief) {
			w.deliver(b, builder)
			w.pass(b)
			b.Meta = map[string]any{"delivery": []any{map[string]any{"in": repo + "#" + strconv.Itoa(w.merge(b, builder).PR), "covers": "partial"}}}
		}, "wrong-code"},
		"a run by who wrote a part": {func(w *world, b *tree.Brief) {
			b.Meta = map[string]any{"delivery": []any{map[string]any{"in": repo + "#" + strconv.Itoa(w.merge(b, verifier).PR), "covers": "partial"}}}
			w.deliver(b, builder)
			w.pass(b)
		}, "own-work"},
		"a run before the rest is there": {func(w *world, b *tree.Brief) {
			w.deliver(b, builder)
			w.pass(b)
		}, ""},
		"the work names another brief, then the follow-up and a run": {func(w *world, b *tree.Brief) {
			w.merge(w.ByID["x/2"], builder)
			w.deliver(b, builder)
			w.pass(b)
		}, ""},
		"the follow-up and a run, then the work names another brief": {func(w *world, b *tree.Brief) {
			w.deliver(b, builder)
			w.pass(b)
			w.deliver(w.ByID["x/2"], builder)
		}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			b := w.brief("1", nil)
			w.brief("2", nil)
			c.act(w, b)
			if c.want == "" {
				allowed(t, w, b.ID, fact.Verified)
			} else {
				refused(t, w, b.ID, fact.Verified, c.want)
			}
		})
	}
}

func TestATieToAMergeIsNotTheDelivery(t *testing.T) {
	tie := func(w *world, b *tree.Brief, basis fact.Basis, c *tree.Commit) {
		w.add(b, fact.Event{Kind: fact.KDelivery, By: writer, Basis: basis, Delivery: &fact.Delivery{Repo: repo, PR: c.PR, Merge: c.Hash}}, writer)
	}
	board := func(w *world, b *tree.Brief) *tree.Commit { // names the brief and changes its text only
		c := w.merge(b, builder)
		c.Code, c.Files = false, []string{b.Path, "docs/streams/x/README.md", "STATUS.md"}
		return c
	}
	back := func(w *world, b *tree.Brief, to fact.Status) {
		w.state(b, fact.Implemented)
		w.state(b, to)
	}
	for name, c := range map[string]struct {
		act  func(*world, *tree.Brief, fact.Basis)
		want string
	}{
		"work":    {func(w *world, b *tree.Brief, by fact.Basis) { tie(w, b, by, w.merge(b, builder)) }, ""},
		"no work": {func(w *world, b *tree.Brief, by fact.Basis) { tie(w, b, by, board(w, b)) }, "no-delivery"},
		"set back to todo": {func(w *world, b *tree.Brief, by fact.Basis) {
			tie(w, b, by, w.merge(b, builder))
			back(w, b, fact.Todo)
		}, "no-delivery"},
		"set back to in-progress": {func(w *world, b *tree.Brief, by fact.Basis) {
			tie(w, b, by, w.merge(b, builder))
			back(w, b, fact.InProgress)
		}, "no-delivery"},
		"set back by way of blocked": {func(w *world, b *tree.Brief, by fact.Basis) {
			tie(w, b, by, w.merge(b, builder))
			back(w, b, fact.Blocked)
			w.state(b, fact.Todo)
		}, "no-delivery"},
		"reported after the set-back": {func(w *world, b *tree.Brief, by fact.Basis) {
			m := w.merge(b, builder)
			back(w, b, fact.Todo)
			tie(w, b, by, m)
		}, "no-delivery"},
		"only words since": {func(w *world, b *tree.Brief, by fact.Basis) {
			tie(w, b, by, w.merge(b, builder))
			back(w, b, fact.Todo)
			tie(w, b, by, board(w, b))
		}, "no-delivery"},
		"new work since": {func(w *world, b *tree.Brief, by fact.Basis) {
			tie(w, b, by, w.merge(b, builder))
			back(w, b, fact.Todo)
			tie(w, b, by, w.merge(b, builder))
		}, ""},
		"a part, says the brief": {func(w *world, b *tree.Brief, by fact.Basis) {
			c := w.merge(b, builder)
			b.Meta = map[string]any{"delivery": []any{map[string]any{"in": repo + "#" + strconv.Itoa(c.PR), "covers": "partial"}}}
			tie(w, b, by, c)
		}, "no-delivery"},
		"a part, says its title": {func(w *world, b *tree.Brief, by fact.Basis) {
			c := w.merge(b, builder)
			c.Subject = "x/1 (partial): the first half"
			tie(w, b, by, c)
		}, "no-delivery"},
		"a part and the rest": {func(w *world, b *tree.Brief, by fact.Basis) {
			c := w.merge(b, builder)
			b.Meta = map[string]any{"delivery": []any{map[string]any{"in": repo + "#" + strconv.Itoa(c.PR), "covers": "partial"}}}
			tie(w, b, by, c)
			tie(w, b, by, w.merge(b, builder))
		}, ""},
		"never implemented, then todo": {func(w *world, b *tree.Brief, by fact.Basis) {
			tie(w, b, by, w.merge(b, builder))
			w.state(b, fact.InProgress)
			w.state(b, fact.Todo)
		}, ""},
	} {
		for _, by := range []fact.Basis{fact.Imported, fact.Recorded} {
			t.Run(name+" "+string(by), func(t *testing.T) {
				w := newWorld()
				b := w.brief("1", nil)
				c.act(w, b, by)
				x := w.branch()
				x.state(x.ByID[b.ID], fact.Implemented)
				evs, _ := Reconcile(w.Tree, writer)
				moved := slices.ContainsFunc(evs, func(e fact.Event) bool { return e.Kind == fact.KState })
				if c.want == "" {
					allowed(t, x, b.ID, fact.Implemented)
					clean(t, x)
					return
				}
				refused(t, x, b.ID, fact.Implemented, c.want)
				stopped(t, x, c.want)
				if moved {
					t.Error("the job moved the brief")
				}
			})
		}
	}

	// The change that wants the brief implemented cannot turn the part into the whole.
	w := newWorld()
	b := w.brief("1", nil)
	c := w.merge(b, builder)
	part := func(covers string) map[string]any {
		return map[string]any{"delivery": []any{map[string]any{"in": repo + "#" + strconv.Itoa(c.PR), "covers": covers}}}
	}
	b.Meta = part("partial")
	tie(w, b, fact.Imported, c)
	for _, covers := range []string{"full", "partial", "most of it"} {
		x := w.branch()
		h := x.ByID[b.ID]
		h.Meta = part(covers)
		x.state(h, fact.Implemented)
		if v := Decide(x.Tree, b.ID, fact.Implemented); v.Result == fact.Pass {
			t.Errorf("a part called %q by the change itself counts as the delivery", covers)
		}
	}

	// The converted record names a merge that nothing here can look at.
	w = newWorld()
	b = w.brief("1", nil)
	tie(w, b, fact.Imported, &tree.Commit{Hash: "not-here", PR: 9})
	x := w.branch()
	x.state(x.ByID[b.ID], fact.Implemented)
	refused(t, x, b.ID, fact.Implemented, "delivery-unproven")
}

// "No merged change" is said only of the repository that was read. Work named in another one is
// neither there nor missing.
func TestWorkInAnotherRepository(t *testing.T) {
	const there = "o/other"
	named := func(basis fact.Basis) func(*world, *tree.Brief) {
		return func(w *world, b *tree.Brief) {
			w.add(b, fact.Event{Kind: fact.KDelivery, By: writer, Basis: basis, Delivery: &fact.Delivery{Repo: there, PR: 12}}, writer)
		}
	}
	for name, c := range map[string]struct {
		base   func(*world, *tree.Brief)
		change func(*world)
		want   string
	}{
		"nobody names one":        {nil, nil, "no-delivery"},
		"the brief does":          {func(w *world, b *tree.Brief) { b.Delivers = []tree.Delivers{{In: "other#12", Covers: "full"}} }, nil, "delivery-elsewhere"},
		"the brief, by full name": {func(w *world, b *tree.Brief) { b.Delivers = []tree.Delivers{{In: there + "#12", Covers: "full"}} }, nil, "delivery-elsewhere"},
		"the brief, a part":       {func(w *world, b *tree.Brief) { b.Delivers = []tree.Delivers{{In: "other#12", Covers: "partial"}} }, nil, "no-delivery"},
		"the brief, this one":     {func(w *world, b *tree.Brief) { b.Delivers = []tree.Delivers{{In: repo + "#12", Covers: "full"}} }, nil, "no-delivery"},
		"an old report":           {named(fact.Inferred), nil, "delivery-elsewhere"},
		"the change":              {nil, func(x *world) { x.Cites = []tree.Cite{{Repo: there, PR: 12}} }, "delivery-elsewhere"},
	} {
		w := newWorld()
		w.Reg.Aliases = map[string]tree.Alias{"other": {Repo: there}}
		b := w.brief("1", nil)
		if c.base != nil {
			c.base(w, b)
		}
		x := w.branch()
		if c.change != nil {
			c.change(x)
		}
		x.state(x.ByID[b.ID], fact.Implemented)
		t.Run(name, func(t *testing.T) { stopped(t, x, c.want) })
		if v := Decide(x.Tree, b.ID, fact.Implemented); v.Result == fact.Pass || (v.Result == fact.Unknown) != (c.want == "delivery-elsewhere") {
			t.Errorf("%s: %s (%s)", name, v.Result, codes(v.Reasons))
		}
	}
}

// A merge in the repository beside this one delivers like one here: it must hold work, must be tied
// to the brief by its own words or by the brief on main, and must be neither a part nor older than a
// set-back. What only the change says ties nothing.
func TestAMergeBesideThisRepositoryDelivers(t *testing.T) {
	const there = "o/other"
	full, part := []tree.Delivers{{In: "other#12", Covers: "full"}}, []tree.Delivers{{In: "other#12", Covers: "partial"}}
	meta := func(b *tree.Brief, ds []tree.Delivers) {
		b.Delivers = ds
		b.Meta = map[string]any{"delivery": []any{map[string]any{"in": ds[0].In, "covers": ds[0].Covers}}}
	}
	for name, c := range map[string]struct {
		base   func(*world, *tree.Brief)
		change func(*tree.Brief)
		x      func(*tree.Landing)
		want   string
	}{
		"only the brief names it":     {func(w *world, b *tree.Brief) { meta(b, full) }, nil, nil, "only-noted"},
		"a person names it":           {func(w *world, b *tree.Brief) { b.DecisionIssue = 7; w.say(b, ada, "approve x/1 delivered-by far") }, nil, nil, ""},
		"it names the brief":          {nil, nil, func(x *tree.Landing) { x.Briefs = []fact.ID{"x/1"} }, ""},
		"it names another brief":      {nil, nil, func(x *tree.Landing) { x.Briefs = []fact.ID{"x/2"} }, "no-delivery"},
		"only the change names it":    {nil, func(b *tree.Brief) { meta(b, full) }, nil, "only-noted"},
		"it holds no work":            {func(w *world, b *tree.Brief) { meta(b, full) }, nil, func(x *tree.Landing) { x.Briefs, x.Work = []fact.ID{"x/1"}, false }, "no-delivery"},
		"the brief calls it a part":   {func(w *world, b *tree.Brief) { meta(b, part) }, nil, func(x *tree.Landing) { x.Briefs = []fact.ID{"x/1"} }, "no-delivery"},
		"the change calls it a part":  {func(w *world, b *tree.Brief) { meta(b, full) }, func(b *tree.Brief) { meta(b, part) }, nil, "no-delivery"},
		"the change makes it a whole": {func(w *world, b *tree.Brief) { meta(b, part) }, func(b *tree.Brief) { meta(b, full) }, func(x *tree.Landing) { x.Briefs = []fact.ID{"x/1"} }, "no-delivery"},
		"it calls itself a part":      {func(w *world, b *tree.Brief) { meta(b, full) }, nil, func(x *tree.Landing) { x.Briefs, x.Subject = []fact.ID{"x/1"}, "half (partial) (#12)" }, "no-delivery"},
		"taken back after it": {func(w *world, b *tree.Brief) {
			meta(b, full)
			w.push(ada)
			w.push(ada)
			w.state(b, fact.Implemented)
			w.state(b, fact.Todo)
		}, nil, func(x *tree.Landing) { x.Briefs = []fact.ID{"x/1"} }, "no-delivery"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			w.Reg.Aliases = map[string]tree.Alias{"other": {Repo: there}}
			b := w.brief("1", nil)
			x := tree.Landing{Cite: tree.Cite{Repo: there, PR: 12}, Hash: "far", At: w.at(w.n + 1), Authors: []fact.Actor{builder}, Work: true}
			if c.x != nil {
				c.x(&x)
			}
			if c.base != nil {
				c.base(w, b)
			}
			w.There = []tree.Landing{x}
			evs, _ := Reconcile(w.Tree, writer)
			h := w.branch()
			hb := h.ByID[b.ID]
			if c.change != nil {
				c.change(hb)
			}
			d := &fact.Delivery{Repo: there, PR: 12, Merge: "far", Author: builder}
			if c.want != "" {
				h.state(hb, fact.Implemented)
				refused(t, h, b.ID, fact.Implemented, c.want)
				if c.change == nil && slices.ContainsFunc(evs, func(e fact.Event) bool { return e.Kind == fact.KState }) {
					t.Error("the job moved the brief")
				}
				return
			}
			if len(evs) != 2 || evs[0].Delivery == nil || !reflect.DeepEqual(evs[0].Delivery, d) {
				t.Fatalf("the job wrote %+v", evs)
			}
			h.add(hb, evs[0], writer)
			h.add(hb, evs[1], writer)
			allowed(t, h, b.ID, fact.Implemented)
			clean(t, h)
			forgedBy := h.ByID[b.ID].Events
			forgedBy[len(forgedBy)-2].Delivery = &fact.Delivery{Repo: there, PR: 12, Merge: "other", Author: builder}
			stopped(t, h, "delivery-mismatch")
			forgedBy[len(forgedBy)-2].Delivery, h.There = d, nil
			stopped(t, h, "delivery-elsewhere")
		})
	}
}

// Before the board was converted, a title and the files that both name tied a merge to its brief.
func TestATitleTiesOnlyOldWork(t *testing.T) {
	for name, c := range map[string]struct {
		do   func(w *world, b *tree.Brief, c *tree.Commit)
		want string
	}{
		"before the conversion": {},
		"after it":              {func(w *world, _ *tree.Brief, c *tree.Commit) { w.Git.Converted = w.Git.ByHash[c.Parents[0]] }, "delivery-mismatch"},
		"never converted here":  {func(w *world, _ *tree.Brief, _ *tree.Commit) { w.Git.Converted = nil }, "delivery-mismatch"},
		"other files":           {func(_ *world, b *tree.Brief, _ *tree.Commit) { b.Files = []string{"lib/b.go"} }, "delivery-mismatch"},
		"no files":              {func(_ *world, b *tree.Brief, _ *tree.Commit) { b.Files = nil }, "delivery-mismatch"},
		"a folder of it":        {do: func(_ *world, b *tree.Brief, _ *tree.Commit) { b.Files = []string{"src/"} }},
		"part of a file name":   {func(_ *world, b *tree.Brief, _ *tree.Commit) { b.Files = []string{"src/a"} }, "delivery-mismatch"},
		"another brief":         {func(_ *world, _ *tree.Brief, c *tree.Commit) { c.Title = "x/2" }, "delivery-mismatch"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			b := w.brief("1", func(b *tree.Brief) { b.Files = []string{"src/a.go"} })
			k := w.push(builder)
			k.PR, k.Code, k.Files, k.Title = 50, true, []string{"src/a.go"}, "x/1"
			w.Forge.PRs[50] = &tree.PR{Number: 50, Comments: tree.Read[tree.Comment](), State: "closed", Merge: k.Hash, Author: builder, MergedAt: k.At, BodyRead: true}
			w.Git.Converted = w.push(ada)
			if c.do != nil {
				c.do(w, b, k)
			}
			if evs, _ := Reconcile(w.Tree, writer); len(evs) != 0 {
				t.Errorf("the job took a title for a delivery: %+v", evs)
			}
			w = w.branch()
			b = w.ByID[b.ID]
			w.add(b, fact.Event{Kind: fact.KDelivery, By: writer, Delivery: &fact.Delivery{PR: 50, Merge: k.Hash, Author: builder}}, writer)
			w.state(b, fact.Implemented)
			if c.want == "" {
				allowed(t, w, b.ID, fact.Implemented)
			} else {
				refused(t, w, b.ID, fact.Implemented, c.want)
			}
		})
	}
	// The change that claims the work cannot give the brief the file.
	w := newWorld()
	b := w.brief("1", nil)
	k := w.push(builder)
	k.PR, k.Code, k.Files, k.Title = 50, true, []string{"src/a.go"}, "x/1"
	w.Forge.PRs[50] = &tree.PR{Number: 50, Comments: tree.Read[tree.Comment](), State: "closed", Merge: k.Hash, Author: builder, MergedAt: k.At, BodyRead: true}
	w.Git.Converted = w.push(ada)
	w = w.branch()
	b = w.ByID[b.ID]
	b.Files = []string{"src/a.go"}
	w.add(b, fact.Event{Kind: fact.KDelivery, By: writer, Delivery: &fact.Delivery{PR: 50, Merge: k.Hash, Author: builder}}, writer)
	w.state(b, fact.Implemented)
	refused(t, w, b.ID, fact.Implemented, "delivery-mismatch")
}

// Work that landed in another repository is tested by a run that read it there, after it landed.
func TestARunIsBoundToTheOtherRepository(t *testing.T) {
	const far = "o/other"
	beside := func(name, commit string) []fact.Beside { return []fact.Beside{{Repo: name, Commit: commit}} }
	for name, c := range map[string]struct {
		repos []string // of the check
		at    []fact.Beside
		do    func(w *world, b *tree.Brief)
		want  string
	}{
		"at the merge":             {at: beside("other", "f3")},
		"after it":                 {at: beside("other", "f4")},
		"before it":                {at: beside("other", "f2"), want: "wrong-code"},
		"sealed":                   {at: []fact.Beside{beside("other", "f4")[0].Sealed()}},
		"sealed, before it":        {at: []fact.Beside{beside("other", "f2")[0].Sealed()}, want: "wrong-code"},
		"a commit nobody knows":    {at: beside("other", "f9"), want: "run-unplaced"},
		"another repository":       {at: beside("third", "f4"), want: "run-unplaced"},
		"it does not say":          {want: "run-unplaced"},
		"by its full name":         {repos: []string{"o/other"}, at: beside("other", "f4")},
		"of another owner":         {repos: []string{"x/other"}, at: beside("other", "f4"), want: "delivery-unread"},
		"no check reads it":        {repos: []string{}, want: "delivery-unread"},
		"the clone is gone":        {at: beside("other", "f4"), do: func(w *world, _ *tree.Brief) { w.There, w.Mains = nil, nil }, want: "delivery-elsewhere"},
		"its history was not read": {at: beside("other", "f4"), do: func(w *world, _ *tree.Brief) { w.Mains = nil }, want: "delivery-elsewhere"},
		"the merge is not on main": {at: beside("other", "f4"), do: func(w *world, _ *tree.Brief) { w.Mains[far] = []string{"f4", "f2"} }, want: "delivery-elsewhere"},
		"a second one landed since": {at: beside("other", "f3"), do: func(w *world, _ *tree.Brief) {
			w.There = append(w.There, tree.Landing{Cite: tree.Cite{Repo: far, PR: 13}, Hash: "f4", At: w.at(w.n), Authors: []fact.Actor{builder}, Briefs: []fact.ID{"x/1"}, Work: true})
		}, want: "wrong-code"},
		"another check reads it": {repos: []string{}, do: func(w *world, b *tree.Brief) {
			b.Checks = append(b.Checks, fact.Check{ID: "2", Class: "host", Run: "true", Expect: b.Checks[0].Expect, Repos: []string{"other"}})
		}},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			b := w.brief("1", nil)
			b.Checks[0].Repos = []string{"other"}
			if c.repos != nil {
				b.Checks[0].Repos = c.repos
			}
			w.Mains = map[string][]string{far: {"f4", "f3", "f2", "f1"}}
			w.There = []tree.Landing{{Cite: tree.Cite{Repo: far, PR: 12}, Hash: "f3", At: w.at(w.n + 1), Authors: []fact.Actor{builder}, Briefs: []fact.ID{"x/1"}, Work: true}}
			w.add(b, fact.Event{Kind: fact.KDelivery, By: writer, Delivery: &fact.Delivery{Repo: far, PR: 12, Merge: "f3", Author: builder}}, writer)
			w.state(b, fact.Implemented)
			if c.do != nil {
				c.do(w, b)
			}
			e := w.result(b, fact.Pass, w.Git.Head)
			e.Run.Checks[0].Repos = c.at
			w.add(b, e, verifier)
			s := New(w.Tree).subject(b)
			got := codes(s.credit(&b.Events[len(b.Events)-1], b.Checks[0], b.Events[len(b.Events)-1].Run.Checks[0]))
			if c.want == "" && got != "" || !strings.Contains(got, c.want) {
				t.Errorf("%q, want %q", got, c.want)
			}
		})
	}
}

// Whoever runs the checks may name the delivery, and only one that is on record: before any other
// commit something else may have been missing.
func TestTheBaseIsJustBeforeADelivery(t *testing.T) {
	for name, c := range map[string]struct {
		base func(first, second, other *tree.Commit) string
		ok   bool
	}{
		"before the last delivery":  {func(_, second, _ *tree.Commit) string { return second.Parents[0] }, true},
		"before the first one":      {func(first, _, _ *tree.Commit) string { return first.Parents[0] }, true},
		"before an unrelated one":   {func(_, _, other *tree.Commit) string { return other.Parents[0] }, false},
		"the delivery itself":       {func(_, second, _ *tree.Commit) string { return second.Hash }, false},
		"it does not say":           {func(_, _, _ *tree.Commit) string { return "" }, false},
		"a commit nobody has heard": {func(_, _, _ *tree.Commit) string { return strings.Repeat("e", 40) }, false},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			w.push(ada)
			other := w.push(ada)
			b := w.brief("1", func(b *tree.Brief) { b.Checks[0].Tags = []string{"risk-bearing"} })
			w.push(ada)
			first := w.deliver(b, builder)
			w.push(ada)
			second := w.deliver(b, builder)
			w.state(b, fact.Implemented)
			e := w.result(b, fact.Pass, w.Git.Head)
			e.Run.BaseCommit = c.base(first, second, other)
			w.add(b, e, verifier)
			if c.ok {
				allowed(t, w, b.ID, fact.Verified)
			} else {
				refused(t, w, b.ID, fact.Verified, "not-fail-first")
			}
		})
	}
}

// Two merges for one brief: what counts is the later one, however the list of them is ordered.
func TestTheLatestMergeInTheOtherRepository(t *testing.T) {
	for _, order := range [][]string{{"f2", "f4"}, {"f4", "f2"}} {
		w := newWorld()
		b := w.brief("1", nil)
		w.Mains = map[string][]string{"o/other": {"f5", "f4", "f3", "f2", "f1"}}
		for i, hash := range order {
			w.There = append(w.There, tree.Landing{Cite: tree.Cite{Repo: "o/other", PR: 12 + i}, Hash: hash, At: w.at(w.n + 1), Authors: []fact.Actor{builder}, Briefs: []fact.ID{"x/1"}, Work: true})
			w.add(b, fact.Event{Kind: fact.KDelivery, By: writer, Delivery: &fact.Delivery{Repo: "o/other", PR: 12 + i, Merge: hash, Author: builder}}, writer)
		}
		if got := DeliveredThere(w.Tree, b.ID); len(got) != 1 || got["o/other"] != "f4" {
			t.Errorf("%v: %v", order, got)
		}
	}
}

// "It fails without the work" counts when the run took the work away where it had landed.
func TestTheWorkIsTakenAwayWhereItLanded(t *testing.T) {
	const far = "o/other"
	stray := "" // where the run says that this repository stood
	beside := func(commit string) []fact.Beside { return []fact.Beside{{Repo: "other", Commit: commit}} }
	for name, c := range map[string]struct {
		was  []fact.Beside // what it read without the work
		do   func(w *world, b *tree.Brief, r *fact.CheckResult)
		want string
	}{
		"just before the merge": {was: beside("f2")},
		"sealed":                {was: []fact.Beside{beside("f2")[0].Sealed()}},
		"at the merge":          {was: beside("f3"), want: "not-fail-first"},
		"long before it":        {was: beside("f1"), want: "not-fail-first"},
		"another repository":    {was: []fact.Beside{{Repo: "third", Commit: "f2"}}, want: "not-fail-first"},
		"it does not say":       {want: "not-fail-first"},
		"it passed then too":    {was: beside("f2"), do: func(_ *world, _ *tree.Brief, r *fact.CheckResult) { r.Base = fact.Pass }, want: "proves-nothing"},
		"nothing was before it": {was: beside("f2"), do: func(w *world, _ *tree.Brief, _ *fact.CheckResult) { w.Mains[far] = []string{"f4", "f3"} }, want: "not-fail-first"},
		"it reads no place of work": {do: func(_ *world, b *tree.Brief, r *fact.CheckResult) {
			b.Checks = append(b.Checks, fact.Check{ID: "2", Class: "host", Run: "true", Repos: []string{"other"}})
			b.Checks[0].Repos = nil
			r.Hash = b.Checks[0].Hash()
		}, want: "not-fail-first"},
		"this one went back too": {was: beside("f2"), do: func(w *world, _ *tree.Brief, _ *fact.CheckResult) { stray = w.Git.Head }, want: "not-fail-first"},
		"work here as well": {do: func(w *world, b *tree.Brief, r *fact.CheckResult) {
			w.deliver(b, builder)
			b.Checks = append(b.Checks, fact.Check{ID: "2", Class: "host", Run: "true", Repos: []string{"other"}})
			b.Checks[0].Repos = nil
			r.Hash = b.Checks[0].Hash()
		}},
	} {
		t.Run(name, func(t *testing.T) {
			stray = ""
			w := newWorld()
			b := w.brief("1", nil)
			b.Checks[0].Repos, b.Checks[0].Tags = []string{"other"}, []string{"risk-bearing"}
			w.Mains = map[string][]string{far: {"f4", "f3", "f2", "f1"}}
			w.There = []tree.Landing{{Cite: tree.Cite{Repo: far, PR: 12}, Hash: "f3", At: w.at(w.n + 1), Authors: []fact.Actor{builder}, Briefs: []fact.ID{"x/1"}, Work: true}}
			w.add(b, fact.Event{Kind: fact.KDelivery, By: writer, Delivery: &fact.Delivery{Repo: far, PR: 12, Merge: "f3", Author: builder}}, writer)
			w.state(b, fact.Implemented)
			r := fact.CheckResult{ID: "1", Hash: b.Checks[0].Hash(), Result: fact.Pass, Base: fact.Fail, Output: "sha256:0", Repos: beside("f4"), BaseRepos: c.was}
			if c.do != nil {
				c.do(w, b, &r)
			}
			e := w.result(b, fact.Pass, w.Git.Head)
			e.Run.Checks[0] = r
			if stray != "" {
				e.Run.BaseCommit = stray
			}
			w.add(b, e, verifier)
			at := &b.Events[len(b.Events)-1]
			if got := codes(New(w.Tree).subject(b).credit(at, b.Checks[0], at.Run.Checks[0])); c.want == "" && got != "" || !strings.Contains(got, c.want) {
				t.Errorf("%q, want %q", got, c.want)
			}
		})
	}
}

// Nothing a brief says ties a merge to it, and a change that calls its own pull request a part does
// not finish the brief.
func TestTheBriefSaysWhatAMergeCovers(t *testing.T) {
	say := func(b *tree.Brief, pr int, covers string) {
		in := repo + "#" + strconv.Itoa(pr)
		b.Delivers = []tree.Delivers{{In: in, Covers: covers}}
		b.Meta = map[string]any{"delivery": []any{map[string]any{"in": in, "covers": covers}}}
	}
	w := newWorld()
	b := w.brief("1", nil)
	c := w.push(builder)
	c.PR, c.Code = 50, true
	w.Forge.PRs[50] = &tree.PR{Number: 50, Comments: tree.Read[tree.Comment](), State: "closed", Merge: c.Hash, Author: builder, MergedAt: c.At, BodyRead: true}
	x := w.branch()
	say(x.ByID[b.ID], 50, "full")
	x.state(x.ByID[b.ID], fact.Implemented)
	refused(t, x, b.ID, fact.Implemented, "only-noted")
	say(b, 50, "full")
	if evs, _ := Reconcile(w.Tree, writer); len(evs) != 0 {
		t.Errorf("a merge that names no brief was recorded: %+v", evs)
	}

	for covers, want := range map[string]string{"full": "", "partial": "no-delivery"} {
		w := newWorld()
		w.brief("1", nil)
		x := w.branch()
		b := x.ByID["x/1"]
		say(b, 60, covers)
		x.push(builder).Code = true
		x.add(b, fact.Event{Kind: fact.KDelivery, By: builder, Delivery: &fact.Delivery{}}, builder)
		x.state(b, fact.Implemented)
		if want == "" {
			allowed(t, x, b.ID, fact.Implemented)
		} else {
			refused(t, x, b.ID, fact.Implemented, want)
		}
	}
}

// A brief that comes out of an issue with risk:high is a person's, also after somebody took the label off.
func TestRiskHighIssue(t *testing.T) {
	put := tree.LabelEvent{Label: "risk:high", By: ada, Via: tree.ByHand}
	took := func(by fact.Actor) tree.LabelEvent {
		return tree.LabelEvent{Label: "risk:high", By: by, Via: tree.ByHand, Removed: true}
	}
	for name, c := range map[string]struct {
		do    func(*world, *tree.Brief, *tree.Issue)
		stops bool
	}{
		"off by the owner": {func(_ *world, _ *tree.Brief, i *tree.Issue) { i.LabelLog = tree.Read(put, took(ada)) }, false},
		"off by an agent":  {func(_ *world, _ *tree.Brief, i *tree.Issue) { i.LabelLog = tree.Read(put, took(builder)) }, true},
		"still there":      {func(_ *world, _ *tree.Brief, i *tree.Issue) { i.Labels = []string{"risk:high"} }, true},
		"security":         {func(_ *world, _ *tree.Brief, i *tree.Issue) { i.Labels = []string{"security"} }, true},
		"a word of the roster": {func(w *world, _ *tree.Brief, i *tree.Issue) {
			w.Base.Config.RiskWords, i.Labels = []string{"ledger"}, []string{"area/ledger"}
		}, true},
		"funds, off by an agent": {func(_ *world, _ *tree.Brief, i *tree.Issue) {
			i.LabelLog = tree.Read(tree.LabelEvent{Label: "funds", By: ada}, tree.LabelEvent{Label: "funds", By: builder, Via: tree.ByHand, Removed: true})
		}, true},
		"log not read":     {func(_ *world, _ *tree.Brief, i *tree.Issue) { i.LabelLog = tree.List[tree.LabelEvent]{} }, true},
		"issue not read":   {func(w *world, _ *tree.Brief, _ *tree.Issue) { delete(w.Forge.Issues, 70) }, true},
		"another repo":     {func(_ *world, b *tree.Brief, _ *tree.Issue) { b.Issues = []string{"other/repo#70"} }, true},
		"a person decides": {func(_ *world, b *tree.Brief, i *tree.Issue) { b.Gate, i.Labels = "human", []string{"risk:high"} }, false},
		"cited before": {func(w *world, b *tree.Brief, i *tree.Issue) {
			i.Labels = []string{"risk:high"}
			w.Base.ByID["x/02"].Issues = []string{repo + "#70"}
		}, false},
		"left out": {func(w *world, b *tree.Brief, i *tree.Issue) {
			i.Labels = []string{"risk:high"}
			w.Base.ByID["x/02"].Issues, b.Issues = b.Issues, nil
		}, true},
		"no issue is cited": {func(_ *world, b *tree.Brief, _ *tree.Issue) { b.Issues = nil }, false},
	} {
		w := newWorld()
		w.Config.Bless = ada
		w.brief("02", func(b *tree.Brief) { b.Gate = "model" })
		w = w.branch()
		b := w.ByID["x/02"]
		b.Issues = []string{repo + "#70"}
		i := &tree.Issue{Number: 70, State: "open", LabelLog: tree.Read[tree.LabelEvent]()}
		w.Forge.Issues[70] = i
		c.do(w, b, i)
		if got := slices.ContainsFunc(Transitions(w.Tree), func(f tree.Finding) bool { return strings.HasSuffix(f.Key, "#70") && f.Sev == tree.Problem }); got != c.stops {
			t.Errorf("%s: stopped %v: %v", name, got, Transitions(w.Tree))
		}
	}
}

// What somebody writes on the board ties no merge to a brief. The merge says it, or a person does.
func TestANoteTiesNothing(t *testing.T) {
	const merge = "approve x/1 delivered-by "
	for name, c := range map[string]struct {
		do   func(c *tree.Commit, pr *tree.PR)
		by   fact.Actor
		say  string // the hash is put after it
		want string
	}{
		"it names no brief":                 {want: "only-noted"},
		"it names another":                  {do: func(c *tree.Commit, _ *tree.PR) { c.Briefs = []fact.ID{"x/2"} }, want: "only-noted"},
		"one of another repository":         {do: func(_ *tree.Commit, pr *tree.PR) { pr.Head = "feat/other--x--1" }, want: "only-noted"},
		"it names this one":                 {do: func(c *tree.Commit, _ *tree.PR) { c.Briefs = []fact.ID{"x/1"} }},
		"its branch names it":               {do: func(_ *tree.Commit, pr *tree.PR) { pr.Head = "feat/app--x--1" }},
		"it names several, this one too":    {do: func(c *tree.Commit, _ *tree.PR) { c.Briefs = []fact.ID{"x/1", "x/2"} }},
		"a person says so":                  {by: ada, say: merge},
		"also of one that names another":    {do: func(c *tree.Commit, _ *tree.PR) { c.Briefs = []fact.ID{"x/2"} }, by: ada, say: merge},
		"software says so":                  {by: writer, say: merge, want: "only-noted"},
		"a stranger says so":                {by: mallory, say: merge, want: "only-noted"},
		"a person says it of another brief": {by: ada, say: "approve x/2 delivered-by ", want: "only-noted"},
		"a person says it of another merge": {by: ada, say: merge + "f", want: "only-noted"},
		"a person approves the delivery":    {by: ada, say: "approve x/1 delivery\n\n", want: "only-noted"},
		"a person adds a condition":         {by: ada, say: "once it is clean: " + merge, want: "only-noted"},
		"a person declines":                 {by: ada, say: "reject x/1 delivered-by ", want: "only-noted"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			b := w.brief("1", nil)
			b.DecisionIssue = 7
			b.Delivers = []tree.Delivers{{In: repo + "#50", Covers: "full"}}
			b.Meta = map[string]any{"delivery": []any{map[string]any{"in": repo + "#50", "covers": "full"}}}
			k := w.push(builder)
			k.PR, k.Code = 50, true
			pr := &tree.PR{Number: 50, Comments: tree.Read[tree.Comment](), State: "closed", Merge: k.Hash, Author: builder, MergedAt: k.At, BodyRead: true}
			w.Forge.PRs[50] = pr
			if c.do != nil {
				c.do(k, pr)
			}
			if c.say != "" {
				w.say(b, c.by, c.say+k.Hash)
			}
			evs, _ := Reconcile(w.Tree, writer)
			if (len(evs) > 0) != (c.want == "") {
				t.Errorf("the job wrote %+v", evs)
			}
			x := w.branch()
			x.state(x.ByID[b.ID], fact.Implemented)
			if c.want != "" {
				refused(t, x, b.ID, fact.Implemented, c.want)
			}
			hb := x.ByID[b.ID]
			hb.Events = hb.Events[:len(hb.Events)-1]
			x.add(hb, fact.Event{Kind: fact.KDelivery, By: writer, Delivery: &fact.Delivery{PR: 50, Merge: k.Hash, Author: builder}}, writer)
			x.state(hb, fact.Implemented)
			if c.want == "" {
				allowed(t, x, b.ID, fact.Implemented)
			} else {
				refused(t, x, b.ID, fact.Implemented, "delivery-mismatch")
			}
		})
	}
}

// A digest is as long as a commit id. Whichever a verb takes, the other one is refused, though it exists.
func TestADigestIsNoCommit(t *testing.T) {
	type ids struct{ merge, run string }
	for name, c := range map[string]struct {
		right, wrong func(ids) string
		judge        func(w *world, b *tree.Brief) bool // whether the line counted
	}{
		"delivered-by": {
			func(x ids) string { return "delivered-by " + x.merge }, func(x ids) string { return "delivered-by " + x.run },
			func(w *world, b *tree.Brief) bool { return New(w.Tree).subject(b).vouched(b.Events[0].Delivery.Merge) },
		},
		"run": {
			func(x ids) string { return "run " + x.run }, func(x ids) string { return "run " + x.merge },
			func(w *world, b *tree.Brief) bool { return Decide(w.Tree, b.ID, fact.Verified).Result == fact.Pass },
		},
		"delivery": {
			func(ids) string { return "delivery" }, func(x ids) string { return "delivery " + x.merge },
			func(w *world, b *tree.Brief) bool { return New(w.Tree).subject(b).signOff("needs-human") == nil },
		},
		"delivery and a record": {
			func(ids) string { return "delivery" }, func(x ids) string { return "delivery " + x.run },
			func(w *world, b *tree.Brief) bool { return New(w.Tree).subject(b).signOff("needs-human") == nil },
		},
	} {
		for _, wrong := range []bool{false, true} {
			w := newWorld()
			b := w.brief("1", guardedBrief)
			w.say(b, ada, "approve x/1 design")
			m := w.deliver(b, builder)
			w.pass(b)
			if name == "run" { // only a person's word is left for it
				w.Forge.Commits[w.Git.Head].Verified = false
			}
			x := ids{merge: m.Hash, run: recordDigest(&b.Events[len(b.Events)-1])}
			line := c.right(x)
			if wrong {
				line = c.wrong(x)
			}
			w.say(b, ada, "approve x/1 "+line)
			if got := c.judge(w, b); got == wrong {
				t.Errorf("%s, wrong kind %v: counted %v", name, wrong, got)
			}
		}
	}
}

// Nobody can look into a repository whose name is kept back, and a clone would not help.
func TestWorkInARepositoryThatIsNotPublished(t *testing.T) {
	w := newWorld()
	w.Reg.Aliases = map[string]tree.Alias{"far": {Unpublished: true}, "other": {Repo: "o/other"}}
	for in, who := range map[string]string{"far#3": "author", "other#3": "operator"} {
		b := w.brief(strconv.Itoa(len(w.ByID)+1), nil)
		b.Delivers = []tree.Delivers{{In: in, Covers: "full"}}
		b.Meta = map[string]any{"delivery": []any{map[string]any{"in": in, "covers": "full"}}}
		if v := Decide(w.Tree, b.ID, fact.Implemented); !slices.ContainsFunc(v.Reasons, func(r Reason) bool {
			return r.Code == "delivery-elsewhere" && r.Owner == who && r.Result == fact.Unknown
		}) {
			t.Errorf("%s: %+v", in, v.Reasons)
		}
	}
}

// The number of an issue of another repository is not looked for among the issues here.
func TestTheDecisionIssueIsOfThisBrief(t *testing.T) {
	for name, c := range map[string]struct{ title, body, want string }{
		"it carries the mark":  {"", "<!-- decision-gate: x/1 -->", "needs-ruling"},
		"it names the brief":   {"", "May x/1 go ahead?", "needs-ruling"},
		"its title names it":   {"x/1: may it?", "", "needs-ruling"},
		"it is another matter": {"a leak", "in the parser", "wrong-issue"},
		"it is about another":  {"", "<!-- decision-gate: x/12 -->", "wrong-issue"},
	} {
		w := newWorld()
		b := w.brief("1", nil)
		w.deliver(b, builder)
		b.Risk = fact.Risk{Irreversible: true}
		b.DecisionIssue = 7
		w.Forge.Issues[7] = &tree.Issue{Number: 7, Title: c.title, Body: c.body, Comments: tree.Read[tree.Comment]()}
		if v := Decide(w.Tree, b.ID, fact.Implemented); !strings.Contains(codes(v.Reasons), c.want) {
			t.Errorf("%s: %v, want %s", name, codes(v.Reasons), c.want)
		}
	}
}

// The label comes and goes on the issue of a brief that is on file: no step is taken on it until the
// owner takes it off or a person decides.
func TestRiskHighStopsABriefOnFile(t *testing.T) {
	log := func(by fact.Actor) tree.List[tree.LabelEvent] {
		return tree.Read(tree.LabelEvent{Label: "risk:high", By: ada, Via: tree.ByHand}, tree.LabelEvent{Label: "risk:high", By: by, Via: tree.ByHand, Removed: true})
	}
	for name, c := range map[string]struct {
		do    func(*world)
		moves bool
	}{
		"never there":   {func(w *world) {}, true},
		"off by owner":  {func(w *world) { w.Forge.Issues[70].LabelLog = log(ada) }, true},
		"off by agent":  {func(w *world) { w.Forge.Issues[70].LabelLog = log(builder) }, false},
		"still there":   {func(w *world) { w.Forge.Issues[70].Labels = []string{"risk:high"} }, false},
		"was not read":  {func(w *world) { delete(w.Forge.Issues, 70) }, false},
		"no forge read": {func(w *world) { w.Forge = nil }, false},
	} {
		start := func() (*world, *tree.Brief) {
			w := newWorld()
			w.Config.Bless = ada
			b := w.brief("1", func(b *tree.Brief) { b.Issues = []string{repo + "#70"} })
			w.Forge.Issues[70] = &tree.Issue{Number: 70, State: "open", LabelLog: tree.Read[tree.LabelEvent]()}
			return w, b
		}
		step := func(x *world, b *tree.Brief, to fact.Status) (stopped bool) {
			x.state(b, to)
			return slices.ContainsFunc(Transitions(x.Tree), func(f tree.Finding) bool {
				return f.Key == string(to) && (f.Rule == "gate-risk-label" || f.Rule == "gate-forge-unread")
			})
		}
		w, _ := start()
		w = w.branch()
		if c.do(w); step(w, w.ByID["x/1"], fact.InProgress) == c.moves {
			t.Errorf("%s: started %v", name, !c.moves)
		}
		w, _ = start()
		w = w.branch()
		c.do(w)
		w.ByID["x/1"].Issues = nil
		if step(w, w.ByID["x/1"], fact.InProgress) == c.moves {
			t.Errorf("%s: started %v by a change that also leaves the issue out", name, !c.moves)
		}
		w, b := start()
		w.merge(b, builder)
		c.do(w)
		evs, _ := Reconcile(w.Tree, writer)
		if got := slices.ContainsFunc(evs, func(e fact.Event) bool { return e.State != nil }); got != c.moves {
			t.Errorf("%s: the board job moved it to implemented: %v", name, got)
		}
		w, b = start()
		w.deliver(b, builder)
		w.state(b, fact.Implemented)
		w.pass(b)
		w.review(b, reviewer)
		c.do(w)
		if evs, skips := Flip(w.Tree, writer); (len(evs) > 0) != c.moves {
			t.Errorf("%s: the flip wrote %v, %v", name, evs, skips)
		}
	}
}

// An issue that is only linked as a source gives a notice at most.
func TestSourcesGiveANotice(t *testing.T) {
	for name, c := range map[string]struct {
		do      func(*world, *tree.Brief)
		notices int
	}{
		"calm":             {func(*world, *tree.Brief) {}, 0},
		"security":         {func(w *world, _ *tree.Brief) { w.Forge.Issues[70].Labels = []string{"security"} }, 1},
		"labels not read":  {func(w *world, _ *tree.Brief) { w.Forge.Issues[70].LabelLog = tree.List[tree.LabelEvent]{} }, 1},
		"issue not read":   {func(w *world, _ *tree.Brief) { delete(w.Forge.Issues, 70) }, 1},
		"no forge":         {func(w *world, _ *tree.Brief) { w.Forge = nil }, 0},
		"a person decides": {func(w *world, b *tree.Brief) { w.Forge.Issues[70].Labels, b.Gate = []string{"security"}, "human" }, 0},
		"linked before": {func(w *world, b *tree.Brief) {
			w.Forge.Issues[70].Labels = []string{"security"}
			w.Base.ByID["x/02"].Sources = b.Sources
		}, 0},
		"a pull request": {func(w *world, _ *tree.Brief) {
			delete(w.Forge.Issues, 70)
			w.Forge.Missing["issue issue 70"] = "could-not-check: acme/app#70 is a change, not an issue"
		}, 0},
	} {
		w := newWorld()
		w.Config.Bless = ada
		w.brief("02", nil)
		w = w.branch()
		b := w.ByID["x/02"]
		b.Sources = []string{"the talk in #70"}
		w.Forge.Issues[70] = &tree.Issue{Number: 70, State: "open", LabelLog: tree.Read[tree.LabelEvent]()}
		c.do(w, b)
		got := 0
		for _, f := range Transitions(w.Tree) {
			if f.Rule == "gate-risk-source" {
				if got++; f.Sev != tree.Notice {
					t.Errorf("%s: it refuses: %v", name, f)
				}
			} else if f.Sev == tree.Problem {
				t.Errorf("%s: %v", name, f)
			}
		}
		if got != c.notices {
			t.Errorf("%s: %d notices, want %d", name, got, c.notices)
		}
	}
}

// TestChecksThatNobodyCouldRead: a change that makes them readable again is judged as one that edits
// them, as what stood there may have asked more.
func TestChecksThatNobodyCouldRead(t *testing.T) {
	const native, table = "checks: check id 1 is used twice", "verify-hidden: the row \"| 2 | make |\" is no check"
	record := func(w *world, b *tree.Brief) {
		w.push(builder, b.Path)
		w.add(b, fact.Event{Kind: fact.KCheckChange, By: builder, Change: &fact.CheckChange{Check: "1", New: b.Checks[0].Hash(), Why: "it can be read now"}}, builder)
	}
	line := func(b *tree.Brief) string { return "approve x/1 check-change " + ChecksDigest(b.Checks) }
	risk := func(_ *world, b *tree.Brief) { guardedBrief(b) }
	landed := func(w *world, b *tree.Brief) { w.deliver(b, builder); w.pass(b) }
	for name, c := range map[string]struct {
		why  string
		on   func(w *world, b *tree.Brief) // main
		do   func(w *world, b *tree.Brief)
		want []string // none: it passes with a notice
	}{
		"an open brief":            {why: native},
		"one in a table":           {why: table, on: func(w *world, _ *tree.Brief) { w.Streams[0].Native = false }},
		"still unreadable":         {why: native, do: func(w *world, b *tree.Brief) { w.Gaps = w.Base.Gaps }, want: []string{"unreadable"}},
		"broken in another way":    {why: native, do: func(w *world, b *tree.Brief) { w.Gaps = []tree.Gap{{Path: b.Path, Why: "a link", Blocks: true}} }, want: []string{"unreadable"}},
		"more than the checks":     {why: "it is no frontmatter", want: []string{"unreadable"}},
		"with a risk, silently":    {why: native, on: risk, want: []string{"check-edited"}},
		"the risk goes along":      {why: native, on: risk, do: func(_ *world, b *tree.Brief) { b.Risk, b.Gate = fact.Risk{}, "model" }, want: []string{"check-edited"}},
		"with a risk, on record":   {why: native, on: risk, do: func(w *world, b *tree.Brief) { record(w, b); w.say(b, ada, "I look at it tomorrow") }, want: []string{"needs-second"}},
		"approved by its author":   {why: native, on: risk, do: func(w *world, b *tree.Brief) { record(w, b); w.say(b, builder, line(b)) }, want: []string{"own-approval"}},
		"approved by another":      {why: native, on: risk, do: func(w *world, b *tree.Brief) { record(w, b); w.say(b, reviewer, line(b)) }},
		"delivered, silently":      {why: native, on: landed, want: []string{"check-edited"}},
		"delivered, no checks now": {why: native, on: landed, do: func(_ *world, b *tree.Brief) { b.Checks = nil }, want: []string{"check-edited"}},
		"on its old evidence": {why: native, on: landed, do: func(w *world, b *tree.Brief) {
			record(w, b)
			w.say(b, reviewer, line(b))
			w.state(b, fact.Verified)
		}, want: []string{"check-stale"}},
		"on its old evidence, with a table": {why: table, on: func(w *world, b *tree.Brief) { landed(w, b); w.Streams[0].Native = false },
			do: func(w *world, b *tree.Brief) { b.State.Status = fact.Verified }, want: []string{"check-edited"}},
		"mended by the conversion": {why: table, on: func(w *world, b *tree.Brief) { landed(w, b); w.Streams[0].Native = false },
			do: func(w *world, _ *tree.Brief) { w.Streams[0].Native = true }, want: []string{"conversion"}},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			b := w.brief("1", nil)
			b.DecisionIssue = 7
			if c.on != nil {
				c.on(w, b)
			}
			w = w.branch()
			b = w.ByID["x/1"]
			w.Base.Gaps = []tree.Gap{{Path: b.Path, Why: c.why, Blocks: true}}
			if c.why == native {
				w.Base.ByID["x/1"].Checks = nil
			}
			if c.do != nil {
				c.do(w, b)
			}
			if len(c.want) == 0 {
				w.fold()
				if fs := Transitions(w.Tree); Refused(fs) || !slices.ContainsFunc(fs, func(f tree.Finding) bool { return f.Rule == "gate-checks-mended" && f.Brief == "x/1" }) {
					t.Errorf("%v", fs)
				}
			}
			for _, code := range c.want {
				stopped(t, w, code)
				if fs := Transitions(w.Tree); code == "conversion" && slices.ContainsFunc(fs, func(f tree.Finding) bool { return f.Rule == "gate-check-edited" }) {
					t.Errorf("%v", fs)
				}
			}
		})
	}
}

// regression: #9527
func TestConsumerFailureIsNotProof(t *testing.T) {
	for _, run := range []string{"statusgen --consumers --delivery abcdef0 || exit 1", "/tmp/statusgen-fn22 --root . --consumers --brief forge-neutral/22"} {
		w := newWorld()
		b := w.brief("1", func(b *tree.Brief) {
			b.Checks[0].Tags = []string{"risk-bearing"}
			b.Checks[0].Run = run
		})
		w.deliver(b, builder)
		e := w.result(b, fact.Pass, w.Git.Head)
		e.Run.Checks[0].Base = fact.Fail
		w.add(b, e, verifier)
		refused(t, w, b.ID, fact.Verified, "not-fail-first")
		if new(subject).fell(b.Checks[0], &e) {
			t.Fatalf("%q: a consumer refusal proved a difference", run)
		}
	}
}
