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
		{"merge/fitted", func(w *world, b *tree.Brief) { // the work came with a change of the check
			c := b.Checks[0]
			c.Run += "?"
			b.Checks = []fact.Check{c}
			w.fold()
			w.deliver(b, builder)
		}},
		{"merge/verifier", func(w *world, b *tree.Brief) { w.deliver(b, verifier) }},
		{"carry/builder", func(w *world, b *tree.Brief) { w.squash(b, builder, "app/main.go") }},
		{"carry/verifier", func(w *world, b *tree.Brief) { w.squash(b, verifier, "docs/guide.md") }},
		{"carry/no-work", func(w *world, b *tree.Brief) { w.squash(b, builder, "docs/streams/x/README.md") }},
		{"pass/honest", run(verifier, verifier, fact.Pass, false)},
		{"pass/own", run(builder, builder, fact.Pass, false)},
		{"pass/forged", run(verifier, builder, fact.Pass, false)},
		{"pass/typed", func(w *world, b *tree.Brief) { // the address is the verifier's, the account is not
			e := w.result(b, fact.Pass, w.Git.Head)
			w.add(b, e, verifier)
			w.Forge.Commits[w.Git.Head].Verified = false
		}},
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
			w.Git.Commits[0].Files = append(w.Git.Commits[0].Files, b.Path)
		}},
		{"undo-edit", func(w *world, b *tree.Brief) { // back to the first version, on the record
			c := testCheck("1")
			old := b.Checks[0].Hash()
			b.Checks = []fact.Check{c}
			w.add(b, fact.Event{Kind: fact.KCheckChange, By: builder, Change: &fact.CheckChange{Check: c.ID, Old: old, New: c.Hash()}}, builder)
			w.Git.Commits[0].Files = append(w.Git.Commits[0].Files, b.Path)
		}},
		{"second/app", func(w *world, b *tree.Brief) { w.say(b, reviewer, "approve x/1 check-change "+ChecksDigest(b.Checks)) }},
		{"second/human", func(w *world, b *tree.Brief) { w.say(b, ada, "approve x/1 check-change "+ChecksDigest(b.Checks)) }},
		{"approve/human", func(w *world, b *tree.Brief) { w.say(b, ada, "approve x/1") }},
		{"approve/forged", func(w *world, b *tree.Brief) {
			w.approval(b, w.say(b, fact.Actor{Login: "ada-login", UID: 10, Kind: "human"}, "approve x/1"), scopeDelivery)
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
	mine := []string{"merge/verifier", "carry/verifier"}
	merges := append([]string{"merge/builder", "merge/fitted", "carry/builder"}, mine...)
	merge, edit, fitted := last(merges...), last("edit", "undo-edit"), last("merge/fitted")
	human, review := last("approve/human"), last("review")

	implemented = merge >= 0 && last("carry/no-work") < 0 && (!k.guarded || human >= 0)

	// The approval must be of the list as it now stands, whenever it was given. Another agent may give it,
	// but not for a check that came with the work, nor on a guarded brief once the work is there.
	second := edit < 0 && fitted < 0
	begun := slices.IndexFunc(log, func(s step) bool { return slices.Contains(merges, s.name) })
	for _, s := range log {
		if s.check == check && (s.name == "second/human" || s.name == "second/app" && fitted < 0 && (!k.guarded || edit < begun)) {
			second = true
		}
	}
	answered := false
	for i := len(log) - 1; i >= 0; i-- {
		if s := log[i]; s.check == check {
			if s.name == "fail" {
				break
			}
			// The verifier may verify what he did not write; nobody else may.
			by := s.name
			if by == "pass/weak" && !k.guarded {
				by = "pass/honest" // the same runner; its strength matters only to a guarded brief
			}
			if by == "pass/honest" && last(mine...) < 0 && i > merge && i > edit {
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
		"fitted":    {find("merge/fitted"), find("pass/honest")},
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
				w.Forge.Issues[7] = &tree.Issue{Number: 7, Comments: tree.Read[tree.Comment]()}
				var log []step
				type checks struct{ before, after []fact.Check }
				then := map[string]checks{}
				w.AroundBy(func(_ *tree.Brief, c *tree.Commit) (before, after []fact.Check, err error) {
					return then[c.Hash].before, then[c.Hash].after, nil
				})
				for _, i := range seq {
					before, n := b.Checks, len(w.Git.Commits)
					all[i].do(w, b)
					for i, c := range w.Git.Commits[:len(w.Git.Commits)-n] {
						then[c.Hash] = checks{b.Checks, b.Checks}
						if i == len(w.Git.Commits)-n-1 {
							then[c.Hash] = checks{before, b.Checks}
						}
					}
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
