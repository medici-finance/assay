package legacy_test

import (
	"cmp"
	"context"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// loadCorpus reads the repository STATUSGEN_CORPUS names; without it these tests have nothing to measure.
func loadCorpus(t *testing.T) *tree.Tree {
	root := os.Getenv("STATUSGEN_CORPUS")
	if root == "" {
		t.Skip("STATUSGEN_CORPUS names no repository")
	}
	start := time.Now()
	tr, err := tree.Load(context.Background(), tree.Options{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("loaded in %v", time.Since(start))
	return tr
}

func TestCorpusCoverage(t *testing.T) {
	tr := loadCorpus(t)
	n := map[string]int{}
	class := map[string]int{}
	example := map[string]string{}
	left := map[string]int{}
	for _, b := range tr.ByID {
		n["briefs"]++
		for _, c := range b.Checks {
			n["checks"]++
			if len(c.Expect) > 0 {
				n["checks typed"]++
			} else {
				left[c.Class+" "+c.Text[:min(len(c.Text), 50)]]++
			}
			if c.Run == "" {
				n["checks not runnable, class "+c.Class]++
			}
			for _, e := range c.Expect {
				n["matcher "+e.Kind+" "+e.Op]++
			}
		}
		for _, e := range b.Events {
			n["event "+string(e.Kind)+" "+string(e.Basis)]++
			if e.Kind == fact.KRun {
				n["run verdict "+e.Run.Verdict.String()]++
				if e.By.Kind == "" {
					n["run by nobody"]++
				}
				for _, r := range e.Run.Checks {
					if !strings.HasSuffix(e.Src, ".md") {
						n["outcome rows"]++
						continue
					}
					n["rows"]++
					if r.Hash != "" {
						n["rows bound"]++
					}
					n["rows result "+r.Result.String()]++
				}
			}
		}
		if want := b.Legacy; want != nil && fact.Status(want.Status).Valid() && b.State.Status != fact.Status(want.Status) {
			t.Errorf("%s: state %s, board %s", b.ID, b.State.Status, want.Status)
		}
	}
	for _, g := range tr.Gaps {
		if c, _, ok := strings.Cut(g.Why, ": "); ok {
			class[c]++
			example[c] = g.Path + " " + g.Why
		}
	}
	for _, k := range slices.Sorted(maps.Keys(n)) {
		t.Logf("%6d %s", n[k], k)
	}
	for _, k := range slices.SortedFunc(maps.Keys(class), func(a, b string) int { return class[b] - class[a] }) {
		t.Logf("%6d %-28s %.200s", class[k], k, example[k])
	}
	top := slices.SortedFunc(maps.Keys(left), func(a, b string) int { return cmp.Or(left[b]-left[a], strings.Compare(a, b)) })
	for _, k := range top[:min(len(top), 45)] {
		t.Logf("%6d %s", left[k], k)
	}
}
