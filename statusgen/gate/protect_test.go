package gate

import (
	"path"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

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
		w.Forge.PRs[pr].Reviews = []tree.Review{{Author: reviewer, State: "APPROVED", Commit: "head" + c}}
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
	c := w.say(b, ada, "Looked at it. <!-- a\nnote -->\n```\nhold x/1\n```\n\n**Approved: x/01 delivery.**\nabout x/1 delivery: fine")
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
			w.approval(b, w.say(b, fact.Actor{Login: "ada", UID: 99, Kind: "human"}, "approve x/1 delivery"), scopeDelivery)
		}},
		"the human's login without an id": {"author-unknown", func(w *world, b *tree.Brief) {
			w.approval(b, w.say(b, fact.Actor{Login: "ada", Kind: "human"}, "approve x/1 delivery"), scopeDelivery)
		}},
		"an account of unknown kind": {"author-unknown", func(w *world, b *tree.Brief) {
			w.approval(b, w.say(b, fact.Actor{Login: "ada", UID: 1}, "approve x/1 delivery"), scopeDelivery)
		}},
		"a bot speaking for the human": {"not-human", func(w *world, b *tree.Brief) {
			w.approval(b, w.say(b, fact.Actor{Login: "builder[bot]", UID: 10, Kind: "app", For: "ada"}, "approve x/1 delivery"), scopeDelivery)
		}},
		"an app posting with the human's account": {"not-human", func(w *world, b *tree.Brief) {
			w.approval(b, w.say(b, fact.Actor{Login: "ada", UID: 1, Kind: "human", For: "ada"}, "approve x/1 delivery"), scopeDelivery)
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
		"a comment for another brief": {"no-decision", func(w *world, b *tree.Brief) {
			w.approval(b, w.say(b, ada, "approve x/11 delivery"), scopeDelivery)
		}},
		"the design approval used again": {"no-decision", func(w *world, b *tree.Brief) {
			c := &w.Forge.Issues[7].Comments[0]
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
		"the words in a code block": {"no-decision", func(w *world, b *tree.Brief) {
			w.approval(b, w.say(b, ada, "reply with\n```\napprove x/1 delivery\n```"), scopeDelivery)
		}},
		"the words hidden in a comment": {"no-decision", func(w *world, b *tree.Brief) {
			w.approval(b, w.say(b, ada, "<!--\napprove x/1 delivery\n-->ok"), scopeDelivery)
		}},
		"a refusal that contains the word": {"no-decision", func(w *world, b *tree.Brief) {
			w.approval(b, w.say(b, ada, "I do not approve x/1 delivery"), scopeDelivery)
		}},
		"a condition": {"approval-refused", func(w *world, b *tree.Brief) {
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
			w.Forge.Issues[7].Comments = nil
			w.Forge.Issues[8] = &tree.Issue{Number: 8, Comments: []tree.Comment{id}}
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
			w.Config.Humans["ada"] = fact.Actor{Login: "ada"}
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
		"under a name with no id": {"actor-unknown", func(w *world, b *tree.Brief) {
			e := w.result(b, fact.Pass, w.Git.Head)
			e.By = fact.Actor{Login: "verifier[bot]", Kind: "app"}
			w.add(b, e, verifier)
		}},
		"from a commit whose author has no id": {"actor-unknown", func(w *world, b *tree.Brief) {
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
			delete(w.Git.Records, path.Base(e.Src))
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
		"then changes requested": {"changes-requested", func(w *world, b *tree.Brief, pr *tree.PR) {
			w.review(b, reviewer)
			pr.Reviews = append(pr.Reviews, tree.Review{Author: reviewer, State: "CHANGES_REQUESTED", Commit: pr.HeadSHA})
		}},
		"then dismissed": {"needs-review", func(w *world, b *tree.Brief, pr *tree.PR) {
			w.review(b, reviewer)
			pr.Reviews = append(pr.Reviews, tree.Review{Author: reviewer, State: "DISMISSED", Commit: pr.HeadSHA})
		}},
		"by its author": {"needs-review", func(w *world, b *tree.Brief, pr *tree.PR) { pr.Author = reviewer; w.review(b, reviewer) }},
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
		"a failure, then the author's own pass": {"check-fail", func(w *world, b *tree.Brief) {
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
			delete(w.Git.Touched, e.Src)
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
			w.Forge.Issues[8] = &tree.Issue{Number: 8, Comments: []tree.Comment{{ID: 9, Author: ada, Body: "approve x/2 design", At: t0}}}
			b.DecisionIssue = 8
			w.state(b, fact.Withdrawn)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			b := w.brief("1", guardedBrief)
			b.DecisionIssue = 7
			w.Forge.Issues[7] = &tree.Issue{Number: 7}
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
		w.say(b, ada, "approve x/1 "+scope)
		clean(t, w)
	}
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
	for name, attack := range map[string]struct {
		code string
		do   func(w *world, b *tree.Brief)
	}{
		"silently":            {"check-edited", func(w *world, b *tree.Brief) { b.Checks[0].Run = "true" }},
		"by the matcher":      {"check-edited", func(w *world, b *tree.Brief) { b.Checks[0].Expect[0].Value = "1" }},
		"by its class":        {"check-edited", func(w *world, b *tree.Brief) { b.Checks[0].Class = "human" }},
		"by its tags":         {"check-edited", func(w *world, b *tree.Brief) { b.Checks[0].Tags = []string{"flow"} }},
		"by removing it":      {"check-edited", func(w *world, b *tree.Brief) { b.Checks = nil }},
		"on record, unasked":  {"needs-second", func(w *world, b *tree.Brief) { weaken(w, b, builder) }},
		"approving it itself": {"own-approval", func(w *world, b *tree.Brief) { weaken(w, b, verifier); w.say(b, verifier, line(b)) }},
		"approved by whoever delivered": {"own-approval", func(w *world, b *tree.Brief) {
			weaken(w, b, verifier)
			w.say(b, builder, line(b))
		}},
		"under another name": {"actor-forged", func(w *world, b *tree.Brief) {
			weaken(w, b, builder)
			b.Events[len(b.Events)-1].By = verifier
			w.say(b, reviewer, line(b))
		}},
		"with an approval of another edit": {"approval-elsewhere", func(w *world, b *tree.Brief) {
			weaken(w, b, builder)
			w.say(b, reviewer, line(b))
			b.Checks[0].Expect[0].Value = "1"
		}},
		"with an approval that names no edit": {"approval-elsewhere", func(w *world, b *tree.Brief) {
			weaken(w, b, builder)
			w.say(b, reviewer, "approve x/1 check-change")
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
			w.Forge.Issues[7] = &tree.Issue{Number: 7}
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
	w.say(b, reviewer, line(b))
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
	w.say(b, reviewer, line(b))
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
		allowed(t, w, b.ID, fact.InProgress) // already landed
	}

	w.Reg.Decisions = nil
	w.say(b, ada, "approve DR-a")
	id := w.Forge.Issues[7].Comments[0].ID
	w = w.branch()
	w.Reg.Decisions = rec("human:ada", "")
	refused(t, w, b.ID, fact.InProgress, "needs-design")
	w.Reg.Decisions = rec("human:ada", "https://github.com/acme/app/issues/7#issuecomment-1")
	refused(t, w, b.ID, fact.InProgress, "no-such-comment")
	w.Reg.Decisions = rec("human:ada", "https://github.com/acme/app/issues/7#issuecomment-"+fmtInt(id))
	allowed(t, w, b.ID, fact.InProgress)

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
		"weak":                            {"weak-tier", func(e *fact.Event) { e.Run.Tier = "any" }},
		"local":                           {"weak-tier", func(e *fact.Event) { e.Run.Tier = "local" }},
		"no tier":                         {"tier-unknown", func(e *fact.Event) { e.Run.Tier = "" }},
		"a tier it does not know":         {"tier-unknown", func(e *fact.Event) { e.Run.Tier = "unknown" }},
		"another spelling":                {"weak-tier", func(e *fact.Event) { e.Run.Tier = "strong-ish" }},
		"a strong model and no tier":      {"tier-unknown", func(e *fact.Event) { e.Run.Tier, e.Run.Model = "", "strong" }},
		"a person's name on a weak run":   {"weak-tier", func(e *fact.Event) { e.Run.Tier, e.By.For = "any", "ada" }},
		"a mapped human":                  {"", func(e *fact.Event) { e.Run.Tier, e.By = "", ada }},
		"a human nobody mapped":           {"tier-unknown", func(e *fact.Event) { e.Run.Tier, e.By = "", mallory }},
		"software on the human's account": {"tier-unknown", func(e *fact.Event) { e.Run.Tier, e.By = "", ada; e.By.For = "ada" }},
		"converted, no tier":              {"", func(e *fact.Event) { e.Run.Tier, e.Basis = "", fact.Imported }},
		"converted, weak":                 {"weak-tier", func(e *fact.Event) { e.Run.Tier, e.Basis = "any", fact.Imported }},
	} {
		t.Run(name, func(t *testing.T) {
			for _, guard := range []bool{true, false} {
				w := newWorld()
				w.Config.Trusted = []fact.Actor{mallory}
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
	no, both := link(w.say(b, ada, "reject DR-a")), link(w.say(b, ada, "approve DR-a once the limit is known"))
	w.Reg.Decisions = nil
	w = w.branch()
	for _, c := range []struct{ name, link, code string }{
		{"ada", yes, ""}, {"<name>", yes, ""}, {"<name>", app, "not-human"}, {"<name>", vague, "needs-design"}, {"ada", names, ""}, {"ada", brief, ""},
		{"ada", no, "approval-refused"}, {"ada", both, "approval-refused"}, {"bob", yes, "needs-design"}, {"ada", vague, "needs-design"}, {"ada", app, "not-human"}, {"carol", yes, "needs-design"},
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

// Whoever presses the merge button wrote nothing; whoever wrote the branch did.
func TestMergeButtonIsNotAuthorship(t *testing.T) {
	for author, code := range map[fact.Actor]string{builder: "", verifier: "own-work"} {
		w := newWorld()
		b := w.brief("1", nil)
		w.Git.ByHash["side"] = &tree.Commit{Hash: "side", Author: author, Parents: []string{hash(1)}, Code: true}
		c := w.merge(b, builder)
		c.Author, c.Parents = verifier, append(c.Parents, "side")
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
			w.add(b, e, by).By = by
		}
	}
	blocked := run(fact.Held, verifier, true)
	for name, c := range map[string]struct {
		steps []step
		first string // "" = verified
		want  fact.Result
	}{
		"no later run":                 {[]step{blocked}, "blocked", fact.Held},
		"a pass after it":              {[]step{blocked, run(fact.Pass, verifier, false)}, "", fact.Pass},
		"a pass before it":             {[]step{run(fact.Pass, verifier, false), blocked}, "blocked", fact.Held},
		"the author's own pass":        {[]step{blocked, run(fact.Pass, builder, false)}, "blocked", fact.Held},
		"a pass that names a blocker":  {[]step{run(fact.Pass, verifier, true)}, "blocked", fact.Unknown},
		"a later failure":              {[]step{blocked, run(fact.Fail, verifier, false)}, "blocked", fact.Fail},
		"a failure after it was ended": {[]step{blocked, run(fact.Pass, verifier, false), run(fact.Fail, verifier, false)}, "check-fail", fact.Fail},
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
			w.Config.Humans["bob"] = fact.Actor{Login: "bob"} // a map entry without an id matches nobody
			r.Author = fact.Actor{Login: "bob"}
		}},
	} {
		w := newWorld()
		b := w.brief("1", nil)
		merge := w.deliver(b, builder)
		w.review(b, reviewer)
		pr := w.Forge.PRs[merge.PR]
		c.do(w, pr, &pr.Reviews[0])
		why := New(w.Tree).subject(b).reviewed(fact.Done)
		if c.code == "" && len(why) != 0 || c.code != "" && !has(why, c.code) {
			t.Errorf("%s: %+v, want %q", name, why, c.code)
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
	x.say(y, reviewer, "approve x/1 check-change "+ChecksDigest(y.Checks))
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
		allowed(t, w, b.ID, fact.Done)
	}
}

// Whatever ties a merge to a brief says only where to look: the merge must hold work, and nobody may
// have taken the brief back since. An empty change that calls the brief implemented stands on that alone.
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
		"the brief on main names it":  {func(w *world, b *tree.Brief) { meta(b, full) }, nil, nil, ""},
		"it names the brief":          {nil, nil, func(x *tree.Landing) { x.Briefs = []fact.ID{"x/1"} }, ""},
		"it names another brief":      {nil, nil, func(x *tree.Landing) { x.Briefs = []fact.ID{"x/2"} }, "no-delivery"},
		"only the change names it":    {nil, func(b *tree.Brief) { meta(b, full) }, nil, "no-delivery"},
		"it holds no work":            {func(w *world, b *tree.Brief) { meta(b, full) }, nil, func(x *tree.Landing) { x.Work = false }, "no-delivery"},
		"the brief calls it a part":   {func(w *world, b *tree.Brief) { meta(b, part) }, nil, func(x *tree.Landing) { x.Briefs = []fact.ID{"x/1"} }, "no-delivery"},
		"the change calls it a part":  {func(w *world, b *tree.Brief) { meta(b, full) }, func(b *tree.Brief) { meta(b, part) }, nil, "no-delivery"},
		"the change makes it a whole": {func(w *world, b *tree.Brief) { meta(b, part) }, func(b *tree.Brief) { meta(b, full) }, func(x *tree.Landing) { x.Briefs = []fact.ID{"x/1"} }, "no-delivery"},
		"it calls itself a part":      {func(w *world, b *tree.Brief) { meta(b, full) }, nil, func(x *tree.Landing) { x.Subject = "half (partial) (#12)" }, "no-delivery"},
		"taken back after it": {func(w *world, b *tree.Brief) {
			meta(b, full)
			w.push(ada)
			w.push(ada)
			w.state(b, fact.Implemented)
			w.state(b, fact.Todo)
		}, nil, nil, "no-delivery"},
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
			if len(evs) != 2 || evs[0].Delivery == nil || *evs[0].Delivery != *d {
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

// A brief on main that says a pull request here delivered all of it ties that merge, and a change
// that calls its own pull request a part does not finish the brief.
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
	w.Forge.PRs[50] = &tree.PR{Number: 50, State: "closed", Merge: c.Hash, Author: builder, MergedAt: c.At, BodyRead: true}
	x := w.branch()
	say(x.ByID[b.ID], 50, "full")
	x.state(x.ByID[b.ID], fact.Implemented)
	refused(t, x, b.ID, fact.Implemented, "no-delivery")
	say(b, 50, "full")
	if evs, _ := Reconcile(w.Tree, writer); len(evs) != 2 {
		t.Errorf("the merge the brief names was not recorded: %+v", evs)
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
