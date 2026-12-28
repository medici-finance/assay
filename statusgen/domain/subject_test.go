package domain

import (
	"errors"
	"testing"

	"github.com/medici-finance/assay/statusgen/workref"
)

func refusalOf(t *testing.T, err error) Refusal {
	t.Helper()
	var r *Refusal
	if !errors.As(err, &r) {
		t.Fatalf("not a refusal: %v", err)
	}
	return *r
}

// A normalized legacy identity alone never erases the revision the evidence was asked for.
func TestCheckSubject(t *testing.T) {
	key := "00000000-0000-4000-8000-000000000009"
	subject := func(revision uint64) workref.Subject {
		return workref.SubjectOf(workref.Result{Identity: workref.Identity{Kind: workref.Brief}, LogicalKey: key, Revision: revision})
	}
	other := subject(3)
	other.LogicalKey = "00000000-0000-4000-8000-000000000010"
	for name, c := range map[string]struct {
		approved, presented workref.Subject
		want                string // the state of the refusal
	}{
		"the same":                     {subject(3), subject(3), ""},
		"an older revision":            {subject(3), subject(2), "checked-failed"},
		"no revision presented":        {subject(3), subject(0), "could-not-check"},
		"another brief":                {subject(3), other, "checked-failed"},
		"an old brief has no revision": {subject(0), subject(0), ""},
	} {
		err := CheckSubject(c.approved, c.presented)
		if c.want == "" && err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if c.want != "" {
			if r := refusalOf(t, err); r.Code != "work-subject" || r.State != c.want {
				t.Errorf("%s: %+v, want %s", name, r, c.want)
			}
		}
	}
	for _, c := range []struct {
		schema        string
		version, want uint64
	}{{"brief-v2", 3, 3}, {"brief-v2", 0, 1}, {"brief-v1", 0, 0}, {"", 0, 0}} {
		if got := EvidenceRevision(c.schema, c.version); got != c.want {
			t.Errorf("%s version %d is revision %d, want %d", c.schema, c.version, got, c.want)
		}
	}
}

func requireCode(t *testing.T, err error, code string) {
	t.Helper()
	if r := refusalOf(t, err); r.Code != code {
		t.Fatalf("got %+v, want refusal %s", r, code)
	}
}
