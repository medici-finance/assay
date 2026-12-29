package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// A batch of runs is one change with one verdict: a finding on one entry holds all of them, the
// commit that drops the entry has no review yet, and a review of that new head flips the rest.
func TestFlipRefusesBatchHoldingFlaggedEntry(t *testing.T) {
	before := strings.Repeat("b", 40) // the head that still held the flagged entry
	record := func(num string) string { return "docs/streams/example-stream/records/" + num + "/x.json" }
	review := func(state, head, body, at string) reviewInfo {
		r := reviewInfo{State: state, CommitID: head, Body: body, SubmittedAt: at}
		r.User.Login = reviewerBot(t)
		return r
	}
	flagged := "example-stream/15: the record passes a check that printed nothing. Drop this entry."
	for name, c := range map[string]struct {
		reviews []reviewInfo
		entries []string
		flips   bool
	}{
		"an entry is flagged": {reviews: []reviewInfo{review("CHANGES_REQUESTED", headSHA, flagged, "2026-01-01T00:00:00Z")}, entries: []string{"14", "15", "16"}},
		"it is dropped":       {reviews: []reviewInfo{review("CHANGES_REQUESTED", before, flagged, "2026-01-01T00:00:00Z")}, entries: []string{"14", "16"}},
		"approved before the drop": {reviews: []reviewInfo{review("CHANGES_REQUESTED", before, flagged, "2026-01-01T00:00:00Z"),
			review("APPROVED", before, "the others hold", "2026-01-01T00:01:00Z")}, entries: []string{"14", "16"}},
		"reviewed again": {reviews: []reviewInfo{review("CHANGES_REQUESTED", before, flagged, "2026-01-01T00:00:00Z"),
			review("APPROVED", headSHA, "only that entry left; the others are unchanged", "2026-01-01T00:02:00Z")}, entries: []string{"14", "16"}, flips: true},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStub()
			s.pr.Body = "The records of the runs below.\n\nVerify-Batch: 20260907T0200Z"
			for _, num := range c.entries {
				s.files = append(s.files, record(num))
			}
			s.pr.ChangedFiles = len(s.files)
			s.reviews = slices.Clone(c.reviews)
			s.install(t)
			rc := run([]string{"7", "--repo", privateCIRepo})
			if c.flips != (rc == deskkit.ExitOK) || c.flips != s.flipped() || !c.flips && len(s.mutated()) != 0 {
				t.Fatalf("rc %d, flipped %v, requests %v; want flipped %v", rc, s.flipped(), s.mutated(), c.flips)
			}
		})
	}
}
