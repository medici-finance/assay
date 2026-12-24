package workref

import (
	"errors"
	"testing"
)

func TestParseTrailers(t *testing.T) {
	for _, c := range []struct{ body, brief, link string }{
		{"text\nBrief: assay:assay-toolkit:kit:07\n", "kit/07", ""},
		{"Brief: kit/7", "kit/7", ""},
		{"```\nBrief: kit/07\n```\nCloses: o/r#12", "", "Fixes: o/r#12"},
		{"Issue: # 4", "", "Issue: #4"},
		{"Brief: x\n", "", ""},
	} {
		ts, err := ParseTrailers(c.body)
		if err != nil {
			t.Fatalf("%q: %v", c.body, err)
		}
		if got := DeliveredBrief(c.body); got != c.brief {
			t.Errorf("%q delivers %q, want %q", c.body, got, c.brief)
		}
		if c.link != "" && (len(ts) != 1 || ts[0].IssueLink() != c.link) {
			t.Errorf("%q: %+v, want %q", c.body, ts, c.link)
		}
	}
}

func TestParseTrailersRefuses(t *testing.T) {
	var twice *DuplicateError
	var both *BothError
	var mixed *MixedError
	for body, want := range map[string]any{
		"Brief: a/1\nBrief: b/2":    &twice,
		"Fixes: #1\nIssue: 2":       &twice,
		"Issue: 3\nBrief: a/1":      &both,
		"Authors: a/1\nBrief: b/2":  &mixed,
		"Issue: 3\nAuthors: a/1 b/": &mixed,
	} {
		if _, err := ParseTrailers(body); !errors.As(err, want) {
			t.Errorf("%q: %T %v", body, err, err)
		}
	}
	if _, err := SplitAuthors("a/01, A:01"); err == nil {
		t.Error("one brief named twice was accepted")
	}
}
