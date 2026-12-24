package board

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// No flag names a pattern binding or a manifest, so nothing recorded reaches these claims.
func TestOwed(t *testing.T) {
	join := &patternFaults{loose: loose{"join": "end"}, byID: map[string]*patternNode{"end": {loose: loose{"evidence": []any{
		map[string]any{"kind": "observe", "claim": "a", "mandatory": true},
		map[string]any{"kind": "observe", "claim": "b", "mandatory": true, "source": "s"},
		map[string]any{"kind": "review", "claim": "c", "mandatory": true},
		map[string]any{"kind": "review", "claim": "d"},
	}}}}}
	want := []string{"observe evidence declares no", `observe source "s" not corroborated`, `review-kind pattern evidence "c"`, "join node requires"}
	got := binding{join, "end"}.owed([]VerifyRow{{ID: "1"}}, "x")
	if len(got) != len(want) || slices.ContainsFunc(got, func(c claim) bool { return c.Released || c.Result == resultPass }) {
		t.Fatalf("got %+v", got)
	}
	for i, w := range want {
		if !strings.Contains(got[i].Reason, w) {
			t.Errorf("claim %d: %q does not say %q", i, got[i].Reason, w)
		}
	}
	if n := len(binding{join, "end"}.owed([]VerifyRow{{Obligations: []string{"flow"}}}, "x")); n != 3 {
		t.Errorf("a row that runs the flow leaves %d claims, not 3", n)
	}
}

func TestOwnTablesAreChecked(t *testing.T) {
	for want, rules := range map[string][]enforced{
		"":                  enforcement,
		"empty tag":         {{"", fatal, "x"}},
		"which is not one":  {{"a", "maybe", "x"}},
		"is declared twice": {{"a", fatal, "x"}, {"a", fatal, "y"}},
	} {
		if err := checkEnforcement(rules); (want == "") != (err == nil) || err != nil && !strings.Contains(err.Error(), want) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
	if u := uncovered(); u != nil {
		t.Errorf("a published judgment has fields without a rule: %v", u)
	}
	type inner struct {
		At   *time.Time `json:"at"`
		Rows []string   `json:"rows"`
	}
	type record struct {
		inner
		Free string
		Deep inner `json:"deep"`
		Skip int   `json:"-"`
	}
	known := map[string]string{"at": "time", "rows": "[]int", "deep.at": "time"}
	if got, want := uncoveredIn(reflect.TypeFor[record](), "", known), []string{"rows (shape []string, listed as []int)", "Free", "deep.rows"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
