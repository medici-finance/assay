package runner

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
)

func TestACheckThatWaitsIsNotRun(t *testing.T) {
	r := newRepo(t)
	at := r.commit(map[string]string{"a": "1\n"})
	x := testRunner(t, r)
	waits, other := one("1", "host", "true"), one("2", "host", "true")
	waits.Waits = "a second file"
	req := func(only []string, cs ...fact.Check) (string, error) {
		e, err := x.Run(t.Context(), Request{Brief: "s/01", Checks: cs, Only: only, Commit: at, By: verifier})
		ids := ""
		if err == nil {
			for _, c := range e.Run.Checks {
				ids += c.ID
			}
			ids += " " + e.Run.Verdict.String()
		}
		return ids, err
	}
	for name, c := range map[string]struct {
		only     []string
		checks   []fact.Check
		ran, err string
	}{
		"beside another":   {nil, []fact.Check{waits, other}, "2 pass", ""},
		"by name":          {[]string{"1"}, []fact.Check{waits, other}, "", "check 1 waits for a builder, so it is not run: a second file"},
		"alone":            {nil, []fact.Check{waits}, "", "every check waits for a builder"},
		"without the word": {nil, []fact.Check{one("1", "host", "true"), other}, "12 pass", ""},
	} {
		if ran, err := req(c.only, c.checks...); ran != c.ran || (err == nil) != (c.err == "") || err != nil && !strings.Contains(err.Error(), c.err) {
			t.Errorf("%s: ran %q, %v", name, ran, err)
		}
	}
}
