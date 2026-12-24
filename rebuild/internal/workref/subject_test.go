package workref

import (
	"errors"
	"strings"
	"testing"
)

func TestBindRulingSubject(t *testing.T) {
	registry, err := NewRegistry([]Root{{Cell: "c", Repo: "r"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	here := &Context{"c", "r"}
	judged, err := BriefSubject("c:r:s:b-01", 2, here, registry)
	if err != nil {
		t.Fatal(err)
	}
	unversioned := judged
	unversioned.Revision = 0
	const ref, after = "Ruling-Subject: c:r:s:b-01@2 card=", "2026-12-02T00:00:00Z"
	shown := Card{Present: true, Block: "card", Brief: "c:r:s:b-01", Version: 2}
	with := ref + CardDigest("card")
	older, other := shown, shown
	older.Version, other.Block = 1, "changed"
	for _, c := range []struct {
		comment, at string
		card        Card
		judged      Subject
		state       BindingState
		reason      string
	}{
		{ref + "none", after, Card{}, judged, Bound, ""},
		{with, after, shown, judged, Bound, ""},
		{"yes", "2026-11-30T23:59:59Z", Card{}, judged, Bound, ""},
		{"yes", after, Card{}, judged, Refused, ReasonCutover},
		{"yes", "", Card{}, judged, CouldNotCheck, ReasonCutover},
		{ref + "maybe", after, Card{}, judged, Refused, ReasonSubjectLine},
		{ref + "none\n" + ref + "none", after, Card{}, judged, Refused, ReasonSubjectLine},
		{"Ruling-Subject: c:r:s:b-01 card=none", after, Card{}, judged, Refused, ReasonSubjectLine},
		{"Ruling-Subject: x:y:s:b-01@2 card=none", after, Card{}, judged, Refused, ReasonSubject},
		{"Ruling-Subject: c:r:s:b-01@1 card=none", after, Card{}, judged, Refused, ReasonSubject},
		{ref + "none", after, Card{}, unversioned, Refused, ReasonBriefVersion},
		{ref + "none", after, shown, judged, CouldNotCheck, ReasonCard},
		{with, after, Card{}, judged, CouldNotCheck, ReasonCard},
		{with, after, other, judged, CouldNotCheck, ReasonCard},
		{with, after, older, judged, CouldNotCheck, ReasonCard},
		{with, after, Card{Err: errors.New("x")}, judged, CouldNotCheck, ReasonCard},
	} {
		b := BindRulingSubject(RulingEvidence{c.comment, c.at, c.card}, c.judged, here, registry)
		if b.State != c.state || b.Reason != c.reason {
			t.Errorf("%q at %s: %+v, want %s %s", c.comment, c.at, b, c.state, c.reason)
		}
	}
	if _, err := BriefSubject("c:r:s:b-01@2", 2, here, registry); err == nil {
		t.Error("a declared identity with a revision")
	}
	if _, err := Parse("c:r:s:b-01", "chapter"); err == nil || !strings.Contains(err.Error(), "unknown work-reference profile") {
		t.Error(err)
	}
}
