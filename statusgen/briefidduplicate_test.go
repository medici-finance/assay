package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Tests for the duplicate brief-ID gate (issue #8622): two brief files in the
// tree that carry one brief ID are a --lint PROBLEM naming both paths. CI lints
// the pull request merged with main, so this is the merge-time backstop behind
// newbrief's authoring-time number check.

// briefIDTree copies the shared brief-schema fixture into a temp root, writes
// extra files (repo-relative path -> content) over it, and returns the
// duplicate-brief-ID problems checkBriefFiles reports.
func briefIDTree(t *testing.T, extra map[string]string) []string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("testdata/briefschema")); err != nil {
		t.Fatal(err)
	}
	for rel, body := range extra {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	streams, _, err := loadStreams(root)
	if err != nil {
		t.Fatal(err)
	}
	problems, _ := checkBriefFiles(streams, streams)
	var dups []string
	for _, p := range problems {
		if strings.Contains(p, "[brief-id-duplicate]") {
			dups = append(dups, p)
		}
	}
	return dups
}

// briefIDDoc is a valid brief-v1 file carrying id.
func briefIDDoc(id, title string) string {
	return "---\nbrief: " + id + "\ntitle: " + title + "\nwave: 0\ndepends: []\nunblocks: []\n" +
		"effort: S\ngate: model\nrisk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}\n" +
		"issues: []\nschema: brief-v1\nauthored: 2026-12-10 by fixture\nsources: [\"fixture: duplicate id\"]\n---\n\n# " +
		title + "\n\nBody.\n"
}

// regression: #8622
func TestBriefIDDuplicateProblem(t *testing.T) {
	// The graph-execution/44 shape: a second file under a different slug
	// carries the ID brief-01-valid.md already carries.
	dups := briefIDTree(t, map[string]string{
		"docs/streams/alpha/brief-01-second.md": briefIDDoc("alpha/01", "Second brief under 01"),
	})
	if len(dups) != 1 {
		t.Fatalf("want exactly one duplicate-ID problem; got %d:\n%s", len(dups), strings.Join(dups, "\n"))
	}
	if !strings.Contains(dups[0], "brief-01-second.md") || !strings.Contains(dups[0], "brief-01-valid.md") {
		t.Errorf("the problem must name both paths; got %s", dups[0])
	}
	// Here the file already in the tree (brief-01-valid.md) sorts second, so the
	// advice must not single out either path: walk order is not merge order.
	if !strings.Contains(dups[0], "Renumber the one this branch adds") || strings.Contains(dups[0], "later brief") {
		t.Errorf("the problem must tell the author to renumber the brief their branch adds, not the later one in walk order; got %s", dups[0])
	}
	// On main both briefs are already merged and no branch added either, so
	// the advice must also name the on-main case and how to tell which merged second;
	// only --first-parent on main gives merge order (a branch commit's date does not).
	if !strings.Contains(dups[0], "If main already carries both, renumber the one that merged second") ||
		!strings.Contains(dups[0], "git log --first-parent --diff-filter=A") {
		t.Errorf("the problem must say what to renumber when main already carries both briefs; got %s", dups[0])
	}

	// 1 and 01 are one brief number, as newbrief reads them.
	dups = briefIDTree(t, map[string]string{
		"docs/streams/alpha/brief-1-unpadded.md": briefIDDoc("alpha/1", "Unpadded one"),
	})
	if len(dups) != 1 || !strings.Contains(dups[0], "brief-1-unpadded.md") || !strings.Contains(dups[0], "brief-01-valid.md") {
		t.Errorf("want one problem naming brief-1-unpadded.md and brief-01-valid.md; got:\n%s", strings.Join(dups, "\n"))
	}
}

// regression: #8622
func TestBriefIDDistinctNoProblem(t *testing.T) {
	readme := "---\nstream: beta\nstatus: active\npriority: P2\ntrack: platform\n---\n\n# Beta\n\n" +
		"| # | Brief | Wave | Effort | Status | Verified | Reviewed |\n" +
		"|---|-------|------|--------|--------|----------|----------|\n" +
		"| 01 | [One](./brief-01-one.md) | 0 | S | todo | — | — |\n"
	dups := briefIDTree(t, map[string]string{
		// Distinct numbers in one stream.
		"docs/streams/alpha/brief-02-distinct.md": briefIDDoc("alpha/02", "Distinct two"),
		// The same number in another stream is another ID.
		"docs/streams/beta/README.md":       readme,
		"docs/streams/beta/brief-01-one.md": briefIDDoc("beta/01", "Beta one"),
		// A sidecar with no frontmatter carries no brief ID (numberspace.go).
		"docs/streams/alpha/brief-01-contract-sidecar.md": "# Contract for brief 01\n\nSidecar text.\n",
	})
	if len(dups) != 0 {
		t.Fatalf("distinct brief IDs must give no duplicate-ID problem; got:\n%s", strings.Join(dups, "\n"))
	}
}
