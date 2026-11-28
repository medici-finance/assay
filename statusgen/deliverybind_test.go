package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestProspectiveDeliveryBinding(t *testing.T) {
	s, root := mustCoverageStream(t, "af")
	const work = "src/delivery.go"
	const unlanded = "src/unlanded.go"
	const pr = 101
	const verify = "| # | Command | Expect |\n|---|---|---|\n| 1 | `go test ./src/...` | exit 0 |"
	writeCoverageBriefWithFiles(t, s.Dir, "01", "af", "`src/`", verify, "")
	rel := "docs/streams/af/brief-01.md"
	briefPath := filepath.Join(root, filepath.FromSlash(rel))
	raw, err := os.ReadFile(briefPath)
	if err != nil {
		t.Fatal(err)
	}
	brief := strings.Replace(string(raw), "schema: brief-v1", "schema: brief-v2\nversion: 2", 1)
	mustWriteFile(t, root, rel, brief)
	mustWriteFile(t, root, "docs/streams/graph-repos.yaml", "schema: graph-repos-v1\ncell: example\nself: app\nrepos:\n  app:\n    cell: example\n    repo: example-org/example-app\n")
	mustGitInit(t, root)
	parent := mustGitOut(t, root, "rev-parse", "HEAD")
	mustWriteFile(t, root, work, "package src\n")
	mustGitCommitAll(t, root, "squash: misleading\n\nBrief: af/99")
	delivery := mustGitOut(t, root, "rev-parse", "HEAD")
	runGit(t, root, "remote", "add", "origin", "https://github.com/example-org/example-app.git")
	runGit(t, root, "update-ref", "refs/remotes/origin/main", delivery)
	// The working tree has a different definition. The plan must read the
	// delivered Verify table and version from immutable Git objects.
	dirty := strings.Replace(brief, "version: 2", "version: 9", 1)
	mustWriteFile(t, root, rel, strings.Replace(dirty, "exit 0", "exit 1", 1))
	input, err := readProspectiveDelivery(root, "af/01", delivery, pr)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(input.file.Verify, "exit 0") {
		t.Fatalf("did not read the committed Verify table: %s", input.file.Verify)
	}
	head := strings.Repeat("1", 40) // squash need not leave the branch head in the clone
	mergeTime := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	shape := prShape{
		Files: []string{work, unlanded}, BriefTrailers: 1, Briefs: []string{"af/01"},
		BaseRef: "main", DefaultBranch: "main", MergeCommit: delivery, HeadCommit: head,
	}
	state := approvedAt(head)
	state.MergedAt = mergeTime
	source := func() *fakeFlipSource {
		return &fakeFlipSource{states: map[int]prReviewState{pr: state}, shapes: map[int]prShape{pr: shape}}
	}
	plan, err := planDeliveryBinding(input, source(), ghReviewer(afReviewer))
	if err != nil || !plan.Preview || plan.Delivery != delivery || plan.Parent != parent || plan.PR != pr ||
		plan.ReviewHead != head || plan.Version != 2 || len(plan.VerifyDigest) != 64 || !slices.Equal(plan.Files, []string{work}) {
		t.Fatalf("wrong binding plan: %+v, error %v", plan, err)
	}
	tests := []struct {
		name, reason string
		change       func(*fakeFlipSource)
	}{
		{"wrong brief", "do not attribute", func(f *fakeFlipSource) {
			s := shape
			s.Briefs = []string{"af/99"}
			f.shapes[pr] = s
		}},
		{"wrong merge", "do not match", func(f *fakeFlipSource) {
			s := shape
			s.MergeCommit = parent
			f.shapes[pr] = s
		}},
		{"approval on another head", "reviewer approval", func(f *fakeFlipSource) {
			s := approvedAt(parent)
			s.HeadSHA, s.MergedAt = head, mergeTime
			f.states[pr] = s
		}},
		{"mutable body", "after it merged", func(f *fakeFlipSource) {
			f.bodyEdits = map[int]time.Time{pr: mergeTime.Add(time.Second)}
		}},
		{"forge unavailable", "reviewer approval", func(f *fakeFlipSource) {
			f.errs = map[int]error{pr: errors.New("unavailable")}
		}},
		{"unlanded overlap", "do not share a declared", func(f *fakeFlipSource) {
			s := shape
			s.Files = []string{unlanded}
			f.shapes[pr] = s
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := source()
			tc.change(f)
			got, err := planDeliveryBinding(input, f, ghReviewer(afReviewer))
			if err == nil || !strings.Contains(err.Error(), tc.reason) || got.Preview {
				t.Fatalf("expected refusal %q, got %+v, %v", tc.reason, got, err)
			}
		})
	}
	t.Run("partial delivery", func(t *testing.T) {
		partial := input
		file := *partial.file
		file.Delivery = []DeliveryClaim{{In: "app#101", Covers: "partial"}}
		partial.file = &file
		f := source()
		got, err := planDeliveryBinding(partial, f, ghReviewer(afReviewer))
		if err == nil || !strings.Contains(err.Error(), "explicit full claim") || got.Preview || len(f.shapesSeen) != 0 {
			t.Fatalf("partial delivery did not hold before forge reads: %+v, %v", got, err)
		}
	})
	if _, err := readProspectiveDelivery(root, "af/01", parent, pr); err == nil || !strings.Contains(err.Error(), "origin/main tip") {
		t.Fatalf("expected the historic candidate to be refused, got %v", err)
	}
	var out, diagnostic bytes.Buffer
	if code := runDeliveryBind(nil, &out, &diagnostic); code != 2 || out.Len() != 0 || !strings.Contains(diagnostic.String(), "requires --dry-run") {
		t.Fatalf("without dry-run: exit=%d stdout=%q stderr=%q", code, &out, &diagnostic)
	}
	if tags := mustGitOut(t, root, "tag", "--list"); tags != "" {
		t.Fatalf("preview wrote tags: %s", tags)
	}
}
