package rules

import (
	"fmt"
	"slices"
	"testing"

	"github.com/medici-finance/assay/statusgen/tree"
)

func says(tr *tree.Tree, rule, key string) bool {
	return slices.ContainsFunc(tree.Run(tr, Table), func(f tree.Finding) bool { return f.Rule == rule && f.Key == key })
}

// A finding that somebody parked is not one of those that are open at once. It is again from the day
// on which its park ends, and a park that is not whole never took it out.
func TestAParkedFindingIsNotCounted(t *testing.T) {
	for name, c := range map[string]struct {
		do    func(*tree.Tree)
		flood bool
	}{
		"not parked":            {func(*tree.Tree) {}, true},
		"parked":                {park(-30), false},
		"parked until today":    {park(0), true},
		"parked until it ended": {park(1), true},
		"parked by nobody":      {both(park(-30), finding("parked-by", "")), true},
		"parked without an end": {both(park(-30), finding("parked-until", "")), true},
	} {
		tr := clean() // it has one open finding, and seven more are one too many
		for i := range 7 {
			tr.Reg.Findings = append(tr.Reg.Findings, entry("findings", fmt.Sprintf("F-one-of-many-%d", i), 1, m{"affects": []any{}, "resolved": false}))
		}
		c.do(tr)
		if got := says(tr, "finding-standing", "flood"); got != c.flood {
			t.Errorf("%s: too many %v, want %v", name, got, c.flood)
		}
	}
}

// The end of a park is counted from the day of the check, whether it is new or goes on, and only the
// name of who parks it counts for it.
func TestAParkGoesOnOnlySoFar(t *testing.T) {
	for name, c := range map[string]struct {
		was, now func(*tree.Tree)
		key      string // "" is silent
	}{
		"new":                       {func(*tree.Tree) {}, park(-90), ""},
		"new, a day too long":       {func(*tree.Tree) {}, park(-91), "parked-until"},
		"longer":                    {park(-60), park(-90), ""},
		"longer by a day too much":  {park(-60), park(-91), "parked-until"},
		"longer again and again":    {park(-90), park(-180), "parked-until"},
		"allowed by another word":   {func(*tree.Tree) {}, both(park(-30), finding("parked-by", ""), finding("authorized-by", "human:ann")), "parks it"},
		"longer, by a tool":         {park(-30), both(park(-60), finding("parked-by", "the desk")), "parks it"},
		"longer, by nobody we know": {park(-30), both(park(-60), finding("parked-by", "human:zed")), "parks it"},
		"shorter":                   {park(-60), park(-30), ""},
	} {
		tr := clean()
		tr.Base = clean()
		c.was(tr.Base)
		c.now(tr)
		var got []string
		for _, f := range tree.Run(tr, Table) {
			if f.Rule == "register-loosened" {
				got = append(got, f.Key)
			}
		}
		if c.key == "" && len(got) > 0 || c.key != "" && !slices.Equal(got, []string{c.key}) {
			t.Errorf("%s: %q, want %q", name, got, c.key)
		}
	}
}

// Each act on a finding needs the name in its own field. Who parked it settles nothing, and who may
// settle it parks nothing.
// regression: #2013
func TestEachActHasItsOwnField(t *testing.T) {
	for name, act := range map[string]struct {
		do         func(*tree.Tree)
		field, key string
	}{
		"resolved": {settled, "authorized-by", "resolves it"},
		"emptied":  {finding("affects", []any{}), "authorized-by", "narrows what it affects"},
		"narrowed": {finding("affects", []any{"alpha/02"}), "authorized-by", "narrows what it affects"},
		"no ack":   {finding("ack", ""), "authorized-by", "drops its ack"},
		"parked":   {both(park(-30), finding("parked-by", "")), "parked-by", "parks it"},
	} {
		for _, field := range []string{"", "authorized-by", "parked-by"} {
			tr := clean()
			tr.Base = clean()
			finding("affects", []any{"alpha/01", "alpha/02"})(tr.Base)
			finding("affects", []any{"alpha/01", "alpha/02"})(tr)
			if act.do(tr); field != "" {
				finding(field, "human:ann")(tr)
			}
			if got, want := says(tr, "register-loosened", act.key), field != act.field; got != want {
				t.Errorf("%s, ann named in %q: refused %v, want %v", name, field, got, want)
			}
		}
	}
}

// A park keeps the notice about an open finding quiet until it ends, and then another one comes.
// regression: #2013
func TestAnEndedParkIsSaidLouder(t *testing.T) {
	for name, c := range map[string]struct {
		do  func(*tree.Tree)
		key string // "" is silent
	}{
		"not parked":     {func(*tree.Tree) {}, "open"},
		"parked":         {park(-30), ""},
		"parked by role": {both(park(-30), finding("parked-by", "desk")), "open"},
		"ended":          {park(1), "parked"},
	} {
		tr := clean()
		tr.Reg.Findings[1].Date = ago(9)
		c.do(tr)
		for _, key := range []string{"open", "parked"} {
			if got := says(tr, "finding-standing", key); got != (key == c.key) {
				t.Errorf("%s: notice %q %v", name, key, got)
			}
		}
	}
}
