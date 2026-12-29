package domain

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/workref"
)

// The revision somebody writes in a reference is the one its evidence is asked for, and no other one
// passes. That the subject matches does not make up for another candidate.
func TestAWrittenRevisionIsTheOneAskedFor(t *testing.T) {
	const legacy, key = "example:widgets:build:09", "00000000-0000-4000-8000-000000000009"
	here := &workref.Context{Cell: "example", Repo: "widgets"}
	reg, err := workref.NewRegistry([]workref.Root{{Cell: "example", Repo: "widgets"}},
		[]workref.Binding{{Identity: workref.Identity{Kind: workref.Brief, Cell: "example", Repo: "widgets", Stream: "build", Number: "09"}, Key: key}})
	if err != nil {
		t.Fatal(err)
	}
	read := func(ref string) workref.Subject {
		r, err := workref.Resolve(ref, here, reg, workref.TypedBrief)
		if err != nil {
			t.Fatalf("%s: %v", ref, err)
		}
		return workref.SubjectOf(r)
	}
	approved := func(schema string, version uint64) workref.Subject {
		s, err := workref.BriefSubject(legacy, EvidenceRevision(schema, version), here, reg)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	if s := read("build:b-09@3"); s.LogicalKey != key || s.Revision != 3 {
		t.Fatalf("read as %+v", s)
	}
	if _, err := workref.Resolve("build:m-01@1", here, reg, workref.TypedBrief); err == nil {
		t.Error("a milestone is read as a brief")
	}
	for _, c := range []struct {
		schema  string
		version uint64
		ref     string
		want    string // the state of the refusal
	}{
		{"brief-v2", 3, "build:b-09@3", ""},
		{"brief-v2", 3, "build:b-09@2", "checked-failed"},
		{"brief-v2", 3, "build:b-10@3", "checked-failed"},
		{"brief-v2", 3, legacy, "could-not-check"},
		{"brief-v2", 0, "build:b-09@1", ""}, // no version is the first
		{"brief-v2", 0, legacy, "could-not-check"},
		{"brief-v1", 0, legacy, ""},
	} {
		err := CheckSubject(approved(c.schema, c.version), read(c.ref))
		if c.want == "" && err != nil {
			t.Errorf("%s for %s %d: %v", c.ref, c.schema, c.version, err)
		} else if c.want != "" {
			if r := refusalOf(t, err); r.Code != "work-subject" || r.State != c.want {
				t.Errorf("%s for %s %d: %+v, want %s", c.ref, c.schema, c.version, r, c.want)
			}
		}
	}

	id := func(c string) string { return strings.Repeat(c, 40) }
	judged := Candidate{Repository: "example/widgets", BaseCommit: id("a"), BaseTree: id("b"), Commit: id("c"), Tree: id("d"), ManifestDigest: "sha256:" + strings.Repeat("e", 64)}
	bound := AcceptanceBinding{Version: 1, Digest: "sha256:" + strings.Repeat("f", 64), Candidate: judged}
	both := func(c Candidate, ref string) error {
		if err := CheckSubject(approved("brief-v2", 3), read(ref)); err != nil {
			return err
		}
		return bound.Validate(c)
	}
	if err := both(judged, "build:b-09@3"); err != nil {
		t.Errorf("the same subject and candidate: %v", err)
	}
	stale := judged
	stale.Commit = id("9")
	requireCode(t, both(stale, "build:b-09@3"), "candidate-mismatch")
	requireCode(t, both(judged, "build:b-09@2"), "work-subject")
}
