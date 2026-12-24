package board

import (
	"strings"
	"testing"
)

func TestManifestBodyAndApproval(t *testing.T) {
	m := acceptanceManifest{Source: acceptanceSource{Repository: "o/r", BriefPath: "docs/streams/s/brief-01-x.md", Revision: strings.Repeat("a", 40)}}
	for _, tail := range []string{"", "\n", "\n\nOn-behalf-of: human:ann mode:unattended\n"} {
		if unsigned(m.body()+tail) != m.body() {
			t.Errorf("the body does not survive the tail %q", tail)
		}
	}
	if unsigned(m.body()+" x") == m.body() {
		t.Error("an added text went unseen")
	}
	before := m.approval(41)
	m.Runs = []acceptanceRun{{Run: "x"}}
	if m.approval(41) == before {
		t.Error("an approval of one manifest approves another")
	}
}

func TestDispositionsMustCoverEverySignal(t *testing.T) {
	src := acceptanceSource{Refusals: []acceptanceRefusal{{Line: 3, Digest: "d", Reason: "r"}}}
	is := func(kind string, line int) acceptanceManifest {
		return acceptanceManifest{Source: src, Dispositions: []acceptanceDisposition{{Line: line, Digest: "d", Kind: kind, Explanation: "e"}}}
	}
	for _, c := range []struct {
		m     acceptanceManifest
		final bool
		want  string
	}{
		{is("diagnostic-only", 3), true, ""},
		{is("unresolved", 3), false, ""},
		{is("unresolved", 3), true, "refusal 1 is unresolved"},
		{is("diagnostic-only", 4), true, "does not bind refusal 1"},
		{is("resolved", 3), true, "needs immutable evidence and an owner"},
		{acceptanceManifest{Source: src}, true, "cover every refusal"},
	} {
		if err := c.m.accounted(src, c.final); (err == nil) != (c.want == "") || err != nil && !strings.Contains(err.Error(), c.want) {
			t.Errorf("got %v, want %q", err, c.want)
		}
	}
}
