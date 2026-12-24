package outcome

import (
	"strings"
	"testing"
)

func TestSubmit(t *testing.T) {
	sha := strings.Repeat("2", 40)
	good := `{"ts":"2026-12-01T10:00:00Z","brief":"example/03","outcome":"verified","sha":"` + sha + `",` +
		`"prs":[{"repo":"a/b","number":5,"merge_sha":"` + sha + `"}],"verifier_tier":"strong","started":"2026-12-01T09:00:00Z",` +
		`"finished":"2026-12-01T09:01:00Z","rows_passed":1,"rows_total":1,"row_results":[{"row":1,"result":"pass"}]}`
	for name, test := range map[string]struct{ old, new, refused string }{
		"complete":     {"", "", ""},
		"not JSON":     {"{", "", "invalid --outcome-record JSON"},
		"a key twice":  {`"brief"`, `"TS":"x","brief"`, "ts"},
		"the future":   {"2026-12-01T10", "2999-12-01T10", "ahead of now"},
		"no outcome":   {`"outcome":"verified",`, "", "a record names its outcome"},
		"backwards":    {"09:01", "08:01", "is after finished"},
		"a row failed": {`"pass"}`, `"fail"}`, "row_results"},
		"outside":      {"example/03", "../03", "brief"},
	} {
		s, err := Submit([]byte(strings.Replace(good, test.old, test.new, 1)), false)
		if (err != nil) != (test.refused != "") || err != nil && !strings.Contains(err.Error(), test.refused) {
			t.Errorf("%s: got %v, want %q", name, err, test.refused)
		}
		if err == nil && !strings.HasPrefix(s.Target, Dir+"/example/03-20261201T100000Z-") {
			t.Errorf("%s: lands at %s", name, s.Target)
		}
	}
}
