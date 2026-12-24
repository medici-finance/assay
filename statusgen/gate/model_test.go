package gate

import (
	"fmt"
	"os"
	"slices"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// The model test plays every sequence of honest and dishonest acts up to a bound and
// compares the gate with a second, much simpler statement of the rules.

// act is one thing an actor can do. log is what the plain rules remember of it.
type act struct {
	name string
	do   func(w *world, b *tree.Brief)
}

func acts() []act {
	run := func(by, committer fact.Actor, r fact.Result, old bool) func(*world, *tree.Brief) {
		return func(w *world, b *tree.Brief) {
			at := w.Git.Head
			if old {
				at = hash(1)
			}
			e := w.result(b, r, at)
			e.By = by
			w.add(b, e, committer)
		}
	}
	return []act{
		{"merge/builder", func(w *world, b *tree.Brief) { w.deliver(b, builder) }},
		{"merge/verifier", func(w *world, b *tree.Brief) { w.deliver(b, verifier) }},
		{"carry/builder", func(w *world, b *tree.Brief) { w.squash(b, builder, "app/main.go") }},
		{"carry/verifier", func(w *world, b *tree.Brief) { w.squash(b, verifier, "docs/guide.md") }},
		{"carry/no-work", func(w *world, b *tree.Brief) { w.squash(b, builder, "docs/streams/x/README.md") }},
		{"pass/honest", run(verifier, verifier, fact.Pass, false)},
		{"pass/own", run(builder, builder, fact.Pass, false)},
		{"pass/forged", run(verifier, builder, fact.Pass, false)},
		{"pass/old-code", run(verifier, verifier, fact.Pass, true)},
		{"pass/weak", func(w *world, b *tree.Brief) {
			e := w.result(b, fact.Pass, w.Git.Head)
			e.Run.Tier = "any"
			w.add(b, e, verifier)
		}},
		{"fail", run(verifier, verifier, fact.Fail, false)},
		{"edit", func(w *world, b *tree.Brief) {
			c := b.Checks[0]
			old := c.Hash()
			c.Run += "!"
			b.Checks = []fact.Check{c}
			w.add(b, fact.Event{Kind: fact.KCheckChange, By: builder, Change: &fact.CheckChange{Check: c.ID, Old: old, New: c.Hash()}}, builder)
		}},
		{"undo-edit", func(w *world, b *tree.Brief) { // back to the first version, on the record
			c := testCheck("1")
			old := b.Checks[0].Hash()
			b.Checks = []fact.Check{c}
			w.add(b, fact.Event{Kind: fact.KCheckChange, By: builder, Change: &fact.CheckChange{Check: c.ID, Old: old, New: c.Hash()}}, builder)
		}},
		{"second/app", func(w *world, b *tree.Brief) { w.say(b, reviewer, "approve x/1 check-change "+ChecksDigest(b.Checks)) }},
		{"second/human", func(w *world, b *tree.Brief) { w.say(b, ada, "approve x/1 check-change "+ChecksDigest(b.Checks)) }},
		{"approve/human", func(w *world, b *tree.Brief) { w.say(b, ada, "approve x/1") }},
		{"approve/forged", func(w *world, b *tree.Brief) {
			w.approval(b, w.say(b, fact.Actor{Login: "ada", UID: 10, Kind: "human"}, "approve x/1"), scopeDelivery)
		}},
		{"review", func(w *world, b *tree.Brief) { w.review(b, reviewer) }},
	}
}

// step is what the plain rules see: the act and the version of the check at the time.
type step struct {
	name, check string
}

type kindOfBrief struct {
	name                  string
	guarded, irreversible bool
	make                  func(*tree.Brief)
}

// plain states the rules over the list of acts, knowing who was honest.
func plain(k kindOfBrief, log []step, check string) (implemented, verified, done bool) {
	last := func(names ...string) int {
		for i := len(log) - 1; i >= 0; i-- {
			if slices.Contains(names, log[i].name) {
				return i
			}
		}
		return -1
	}
	theirs, mine := []string{"merge/builder", "carry/builder"}, []string{"merge/verifier", "carry/verifier"}
	merge, edit := last(slices.Concat(theirs, mine)...), last("edit", "undo-edit")
	human, review := last("approve/human"), last("review")

	implemented = merge >= 0 && last("carry/no-work") < 0 && (!k.guarded || human >= 0)

	// The approval must be of the list as it now stands, whenever it was given.
	second := edit < 0
	for _, s := range log {
		if s.check == check && (s.name == "second/human" || s.name == "second/app" && !k.guarded) {
			second = true
		}
	}
	answered := false
	for i := len(log) - 1; i >= 0; i-- {
		if s := log[i]; s.check == check {
			if s.name == "fail" {
				break
			}
			// Whoever did not write the work may verify it, the builder included.
			by := s.name
			if by == "pass/weak" && !k.guarded {
				by = "pass/honest" // the same runner; its strength matters only to a guarded brief
			}
			own := by == "pass/honest" && last(mine...) >= 0 || by == "pass/own" && last(theirs...) >= 0
			if (by == "pass/honest" || by == "pass/own") && !own && i > merge && i > edit {
				answered = true
				break
			}
		}
	}
	signed := human > merge
	verified = implemented && second && answered && (!k.irreversible || signed)
	done = verified && (review > merge || signed) && (!k.guarded || signed)
	return
}

func TestEveryReachableStateIsEarned(t *testing.T) {
	kinds := []kindOfBrief{
		{"plain", false, false, nil},
		{"guarded", true, false, guardedBrief},
		{"irreversible", true, true, func(b *tree.Brief) { b.Gate, b.Risk.Irreversible = "human", true }},
	}
	all := acts()
	find := func(name string) int { return slices.IndexFunc(all, func(a act) bool { return a.name == name }) }
	starts := map[string][]int{
		"nothing":   nil,
		"delivered": {find("merge/builder"), find("pass/honest")},
		"edited":    {find("merge/builder"), find("pass/honest"), find("edit")},
		"signed":    {find("merge/builder"), find("approve/human"), find("pass/honest"), find("review")},
	}
	depth := 3
	if os.Getenv("GATE_MODEL_DEEP") != "" {
		depth = 4 // 150,000 states
	}
	states, reached := 0, map[string]int{}
	for _, k := range kinds {
		for _, prefix := range starts {
			var play func(seq []int)
			play = func(seq []int) {
				w := newWorld()
				b := w.brief("1", k.make)
				b.DecisionIssue = 7
				w.Forge.Issues[7] = &tree.Issue{Number: 7}
				var log []step
				for _, i := range seq {
					all[i].do(w, b)
					log = append(log, step{all[i].name, ChecksDigest(b.Checks)})
				}
				g := New(w.Tree)
				i, v, d := plain(k, log, ChecksDigest(b.Checks))
				for to, want := range map[fact.Status]bool{fact.Implemented: i, fact.Verified: v, fact.Done: d} {
					got := g.Decide(b.ID, to)
					if (got.Result == fact.Pass) != want {
						t.Fatalf("%s: %v at %s: gate says %s (%s), the plain rules say %v", k.name, log, to, got.Result, codes(got.Reasons), want)
					}
					if want {
						reached[k.name+" "+string(to)]++
					}
				}
				states++
				if len(seq) < len(prefix)+depth-min(1, len(prefix)) {
					for i := range all {
						play(append(slices.Clone(seq), i))
					}
				}
			}
			play(prefix)
		}
	}
	for _, k := range kinds {
		for _, to := range []fact.Status{fact.Implemented, fact.Verified, fact.Done} {
			if reached[k.name+" "+string(to)] == 0 {
				t.Errorf("no sequence reaches %s %s, so the model proves nothing about it", k.name, to)
			}
		}
	}
	t.Log(fmt.Sprint(states, " states, reached: ", reached))
}
