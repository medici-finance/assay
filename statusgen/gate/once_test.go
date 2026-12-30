package gate

import (
	"strconv"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// No test here may get to an answer that is still being worked out: what it gives then depends on who asked first.
func init() { early = func() { panic("something was read before it was worked out") } }

func TestWhatWasReadTooEarlyIsNotKept(t *testing.T) {
	stop, heard := early, 0
	defer func() { early = stop }()
	early = func() { heard++ }
	g, times := &Gate{}, map[string]int{}
	var list, total, apart, whole mark
	var items []int
	sum, half := 0, 0
	var read, add func()
	read = func() {
		g.once(&list, func() {
			times["list"]++
			items = append(items[:0], 1)
			add()
			half = sum
			items = append(items, 2)
		})
	}
	add = func() {
		g.once(&total, func() {
			times["total"]++
			read()
			g.once(&apart, func() { times["apart"]++ })
			sum = len(items)
		})
	}
	g.once(&whole, func() { read() })
	if half != 1 || !list.known || !apart.known || !whole.known || total.known {
		t.Fatalf("half %d, list %v, apart %v, whole %v, total %v", half, list, apart, whole, total)
	}
	for range 2 {
		if add(); sum != 2 || !total.known {
			t.Errorf("the sum is %d, kept %v", sum, total.known)
		}
	}
	if times["list"] != 1 || times["apart"] != 1 || times["total"] != 2 || heard != 1 || g.turn != (turn{}) {
		t.Errorf("worked out %v, %+v, heard of %d", times, g.turn, heard)
	}

	// c waits in b, and b in a. As one of them reads a before it is ready, b has nothing to keep.
	for _, does := range [][2]func(a, b *mark){
		{func(_, _ *mark) {}, func(a, b *mark) { g.once(a, nil); g.once(b, nil) }},
		{func(a, _ *mark) { g.once(a, nil) }, func(_, b *mark) { g.once(b, nil) }},
		{func(_, _ *mark) {}, func(a, b *mark) { g.once(b, nil); g.once(a, nil) }},
	} {
		var a, b, c mark
		g.once(&a, func() {
			g.once(&b, func() {
				does[0](&a, &b)
				g.once(&c, func() { does[1](&a, &b) })
			})
		})
		if !a.known || b.known || c.known || g.turn != (turn{}) {
			t.Errorf("a %v, b %v, c %v, %+v", a, b, c, g.turn)
		}
	}
}

// Two deliveries, the first from before the records, and the second brings a check. The answer is the same with a
// linked ruling and without.
func TestALinkedRulingAndTheDeliveries(t *testing.T) {
	for _, linked := range []bool{false, true} {
		for by, want := range map[fact.Actor][3]string{
			reviewer: {"author-added", "author-added", ""},
			verifier: {"own-work,own-work", "own-work,own-work", "own-work,own-work"},
		} {
			for i, says := range []*fact.Actor{nil, &desk, &ada} {
				w := newWorld()
				w.Config.Bots["desk"] = desk
				b := w.brief("1", func(b *tree.Brief) { b.DecisionIssue, b.Files = 7, []string{"app/"} })
				c := w.say(b, ada, "approve x/1 design")
				if linked {
					b.Ruling = "https://github.com/" + repo + "/issues/7#issuecomment-" + strconv.FormatInt(c.ID, 10)
				}
				w.deliver(b, builder)
				b.Events[len(b.Events)-1].Basis = fact.Imported
				second := w.deliver(b, by)
				second.Files = []string{"app/x.go", b.Path}
				w.say(b, ada, "approve x/1 delivered-by "+second.Hash)
				was := []fact.Check{testCheck("1")}
				b.Checks = []fact.Check{testCheck("1"), testCheck("2")}
				w.AroundBy(func(_ *tree.Brief, at *tree.Commit) ([]fact.Check, []fact.Check, error) {
					if at == second {
						return was, b.Checks, nil
					}
					return was, was, nil
				})
				w.pass(b)
				if says != nil {
					w.say(b, *says, ApproveChecks(b))
				}
				if v := Decide(w.Tree, b.ID, fact.Verified); codes(v.Reasons) != want[i] || (v.Result == fact.Pass) != (want[i] == "") {
					t.Errorf("linked %v, %s, %v: %v %v", linked, by.Login, says, v.Result, v.Reasons)
				}
			}
		}
	}
}
