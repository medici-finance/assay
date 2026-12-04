package deskkit

import "testing"

func TestForeignRetiredReviewSession(t *testing.T) {
	cases := []struct {
		name, session, cell string
		want                bool
	}{
		{"own retired session", "acme-pr-review", "acme", false},
		{"own retired codex session", "acme-pr-review-codex", "acme", false},
		{"own stamped house session", "acme-pr-review-desk-20260101T000000Z", "acme", false},
		{"own stamped house codex session", "acme-pr-review-desk-20260101T000000Z-codex", "acme", false},
		{"extending cell reads another cell's retired session", "acme-pr-review", "acme-pr", true},
		{"extending cell reads another cell's retired codex session", "acme-pr-review-codex", "acme-pr", true},
		{"extending cell reads another cell's stamped session", "acme-pr-review-desk-20260101T000000Z", "acme-pr", true},
		{"unrelated cell", "acme-pr-review", "other", true},
		{"no marker: every retired shape is foreign", "acme-pr-review", "", true},
		{"cell whose own name holds the mark", "x-pr-review-pr-review", "x-pr-review", false},
		{"renamed session is not a retired shape", "acme-review", "acme", false},
		{"renamed codex session is not a retired shape", "acme-review-codex", "acme-pr", false},
		{"another role is not a retired shape", "acme-worker", "acme", false},
		{"shorter cell does not own a name whose tail repeats the mark", "x-pr-review-pr-review", "x", true},
		{"shorter cell does not own a name with a non-session tail", "x-pr-review-other", "x", true},
		{"shorter cell does not own a malformed stamp", "x-pr-review-desk-notastamp", "x", true},
		{"mark inside a longer word is not a retired shape", "acme-pr-reviewer-worker", "acme-pr-reviewer", false},
		{"mark inside a longer word is not a retired shape for another cell", "acme-pr-reviewer-worker", "other", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ForeignRetiredReviewSession(c.session, c.cell); got != c.want {
				t.Fatalf("ForeignRetiredReviewSession(%q, %q) = %v, want %v", c.session, c.cell, got, c.want)
			}
		})
	}
}
