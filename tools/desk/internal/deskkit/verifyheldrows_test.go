package deskkit

import (
	"strings"
	"testing"
)

// regression: #5827
func TestParseJoinInputRefusesNonPassRowsWithNoHeldSet(t *testing.T) {
	results := `"rows_total":4,"rows_passed":1,"row_results":[` +
		`{"row":1,"result":"pass"},{"row":"6a","result":"fail"},` +
		`{"row":"R","result":"could-not-run"},{"row":4,"result":"deferred"}]`
	// Every fail/hold spelling the readers recognise, in both an omitted and an explicit-empty
	// held set: the one choke point must close the whole class, not the reported spelling.
	for _, word := range []string{"blocked", "verify-fail", "fail", "needs-context", "needs_context", " Blocked "} {
		for name, held := range map[string]string{"omitted": ``, "empty": `"rows":[],`} {
			raw := `{"outcome":"` + word + `",` + held + results + `}`
			_, err := ParseJoinInput([]byte(raw))
			if err == nil {
				t.Errorf("%s/%s: accepted non-pass rows with no held set", word, name)
				continue
			}
			for _, want := range []string{"rows", "6a", "R", "4"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("%s/%s: refusal %q does not name %q", word, name, err, want)
				}
			}
		}
	}
}

// regression: #5827
func TestParseJoinInputKeepsLegitimateEmptyHeldSets(t *testing.T) {
	for name, raw := range map[string]string{
		// a held set copied from the non-pass rows lands
		"held set present": `{"outcome":"blocked","rows":[2],"rows_total":2,"rows_passed":1,"row_results":[{"row":1,"result":"pass"},{"row":2,"result":"could-not-run"}]}`,
		// all rows pass and the blocker is the closure, not a row
		"closure blocker": `{"outcome":"blocked","rows_total":2,"rows_passed":2,"row_results":[{"row":1,"result":"pass"},{"row":2,"result":"pass"}]}`,
		// no per-row evidence: nothing names a non-pass identity
		"count only": `{"outcome":"verify-fail","rows_total":2,"rows_passed":1}`,
		// no overall outcome: the rows reduce on their own
		"no outcome": `{"rows_total":2,"rows_passed":1,"row_results":[{"row":1,"result":"pass"},{"row":2,"result":"fail"}]}`,
	} {
		if _, err := ParseJoinInput([]byte(raw)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}
