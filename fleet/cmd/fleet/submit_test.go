package main

import (
	"bytes"
	"encoding/json"
	"slices"
	"testing"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/brief"
	"github.com/medici-finance/assay/fleet/internal/control"
)

// What "briefs import --json" writes can be submitted as it is. What cannot become a job is named, and does not keep back the rest.
func TestSubmission(t *testing.T) {
	const ready = `{"key":"a/01","brief":"b","checks":[{"id":"1","waits":true}],"depends":[]`
	for _, c := range []struct {
		file, body string
		left       []string
		bad        bool
	}{
		{file: `[` + ready + `}]`, body: `[` + ready + `}]`},
		{file: `[` + ready + `,"waits":true}]`, body: `[` + ready + `}]`},
		{file: `[{"waits":true,"key":"a/01","brief":"b"}]`, body: `[{"key":"a/01","brief":"b"}]`},
		{file: `[{"key":"a/02","brief":"b","hold":"docs/x.md is empty","unread":true},` + ready + `}]`, body: `[` + ready + `}]`, left: []string{"a/02: docs/x.md is empty"}},
		{file: `[{"key":"a/02","brief":""},{"key":"a/03","brief":"","done":"abc"}]`, body: `[{"key":"a/03","brief":"","done":"abc"}]`, left: []string{"a/02: it has no text"}},
		{file: `[{"key":"a/01","brief":"b","unread":false,"typo":1,"gate":"human","gate":"model"}]`, body: `[{"key":"a/01","brief":"b","typo":1,"gate":"human","gate":"model"}]`}, // for the controller to refuse
		{file: `[{"key":"a/02","unread":true}]`, left: []string{"a/02: it has no text"}, bad: true},
		{file: `[{"title":"x"},null]`, body: `[{"title":"x"},null]`}, // the same
		{file: `[]`, body: `[]`},
		{file: `{"key":"a/01"}`, bad: true},
		{file: `[1]`, bad: true},
		{file: ``, bad: true},
	} {
		body, left, err := submission([]byte(c.file))
		if (err != nil) != c.bad || string(body) != c.body || !slices.Equal(left, c.left) {
			t.Errorf("%s\n%s, want %s\nleft out %q, want %q: %v", c.file, body, c.body, left, c.left, err)
		}
	}
}

// Every field that an import writes is known to the controller, or is taken out on the way.
func TestImportedJobsAreKnownToTheController(t *testing.T) {
	j := brief.Job{Key: "a/01", Title: "T", BriefPath: "p", Brief: "b", Checks: []api.Check{{ID: "1"}}, Gate: "human", Depends: []string{"a/02"}, Done: "d", Built: true, Hold: "h", Waits: true}
	file, err := json.Marshal([]brief.Job{j})
	if err != nil {
		t.Fatal(err)
	}
	body, _, err := submission(file)
	if err != nil {
		t.Fatal(err)
	}
	d := json.NewDecoder(bytes.NewReader(body))
	d.DisallowUnknownFields()
	var got []control.NewJob
	if err := d.Decode(&got); err != nil || len(got) != 1 || got[0].Hold != "h" || !got[0].Built || got[0].Depends[0] != "a/02" {
		t.Errorf("%+v %v", got, err)
	}
}
