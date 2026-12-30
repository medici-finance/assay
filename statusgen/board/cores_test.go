package board

import (
	"encoding/json"
	"fmt"
	"runtime"
	"slices"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// The board puts every brief where it stands, on however many cores it is worked out.
func TestTheBoardIsTheSameOnEveryNumberOfCores(t *testing.T) {
	build := func(cores int) (*Board, string) {
		defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(cores))
		var bs []*tree.Brief
		for i := range 60 {
			with := []func(*tree.Brief){checks(fact.Check{ID: "1", Class: "ci", Run: fmt.Sprintf("a %d", i%7)})}
			if i%2 == 0 {
				with = append(with, func(b *tree.Brief) { b.Gate = "human" })
			}
			switch i % 5 {
			case 1:
				with = append(with, ran(1, fact.Pass, nil))
			case 2:
				with = append(with, ran(1, fact.Fail, nil))
			case 3:
				with = append(with, ran(1, fact.Held, &fact.Blocker{Kind: "human-action", Ref: fmt.Sprintf("#%d", i)}))
			}
			if i%11 == 0 {
				with = append(with, onHold)
			}
			at := []fact.Status{fact.Implemented, fact.Verified, fact.Todo}[i%3]
			bs = append(bs, brief(fmt.Sprintf("a/%02d", i+1), at, 1+i%4, with...))
		}
		x := world(stream("a", "P1", bs...))
		x.Git, x.Config = &tree.Git{}, &tree.Config{}
		b := Build(x, Options{})
		s, err := json.Marshal([]any{b.Queue, b.Decisions, b.Waiting, b.OnlyYou, b.Debt})
		if err != nil {
			t.Fatal(err)
		}
		return b, string(s)
	}
	b, want := build(1)
	kinds := map[string]bool{}
	for _, w := range b.Waiting {
		kinds[fmt.Sprint(w.Bucket, w.Owner)] = true
	}
	if len(kinds) < 3 || !slices.ContainsFunc(b.Decisions, func(d *Decision) bool { return d.Against != nil }) {
		t.Fatalf("the briefs are too much alike to show a mix-up: %v", kinds)
	}
	for range 5 {
		if _, got := build(8); got != want {
			t.Fatalf("on eight cores\n%s\nand on one\n%s", got, want)
		}
	}
}
