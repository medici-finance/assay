package outcome

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCheckAttempts(t *testing.T) {
	const first = `{"attempt":1,"disposition":"discarded","reason":"env-fault","cause_ref":"#4",` +
		`"started":"2026-01-01T00:00:00Z","finished":"2026-01-01T00:10:00Z","rows_run":1}`
	const last = `{"attempt":2,"disposition":"credited","started":"2026-01-01T00:10:00Z","finished":"2026-01-01T00:20:00Z","rows_run":3}`
	both := first + "," + last
	for _, c := range []struct{ entries, rule string }{
		{both, ""},
		{"", "count"},
		{first, "verified-ends-credited"},
		{last, "numbering"},
		{strings.Replace(both, `"cause_ref":"#4",`, "", 1), "cause-ref-required"},
		{strings.Replace(both, `"#4"`, `"four"`, 1), "cause-ref"},
		{strings.Replace(both, `"rows_run":3`, `"rows_run":4`, 1), "rows-run"},
		{strings.Replace(both, `"rows_run":3`, `"Rows_run":3`, 1), "key-case"},
		{strings.Replace(both, `"started":"2026-01-01T00:10:00Z"`, `"started":"2026-01-01T00:09:59Z"`, 1), "overlap"},
		{strings.Replace(both, "00:20:00Z", "02:20:00Z", 1), "record-window"},
	} {
		var record map[string]json.RawMessage
		text := `{"outcome":"verified","rows_total":3,"started":"2026-01-01T00:00:00Z","finished":"2026-01-01T01:00:00Z","attempts":[` + c.entries + `]}`
		if err := json.Unmarshal([]byte(text), &record); err != nil {
			t.Fatal(err)
		}
		_, err := CheckAttempts(record)
		if c.rule == "" && err != nil || c.rule != "" && (err == nil || !strings.Contains(err.Error(), "rule "+c.rule+":")) {
			t.Errorf("%s: want rule %q, got %v", c.entries, c.rule, err)
		}
	}
}

func TestRunsNamesWhatItCannotRead(t *testing.T) {
	record := func(name, raw string) Record { return Record{Source: name, Name: name, Raw: []byte(raw)} }
	runs, unreadable := Runs([]Record{record("a", `{`), record("b", `{}`), record("c", `{"attempts":[]}`), record("d", `{"attempts":3}`)})
	if len(runs) != 1 || runs[0].Source != "b" || runs[0].Disposition != Unrecorded || strings.Join(unreadable, "") != "acd" {
		t.Errorf("%+v, %v", runs, unreadable)
	}
}
