package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for rel, body := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// realEntries picks entries from the real allowlist by pattern, so the test
// exercises the shipped entries rather than look-alikes.
func realEntries(t *testing.T, patterns ...string) []retiredNameAllow {
	t.Helper()
	var out []retiredNameAllow
	for _, p := range patterns {
		found := false
		for _, a := range retiredNameAllowlist {
			if a.Pattern == p {
				out = append(out, a)
				found = true
			}
		}
		if !found {
			t.Fatalf("pattern %q is not in retiredNameAllowlist", p)
		}
	}
	return out
}

func TestRetiredReviewNameGate(t *testing.T) {
	allow := realEntries(t,
		"tools/desk/internal/deskkit/loopnames.go", // exact path
		"docs/streams/",           // directory prefix
		"tools/desk/**/*_test.go", // recursive glob
		"changelog/*.md",          // single-level glob
	)

	t.Run("allowlisted sites pass", func(t *testing.T) {
		root := writeTree(t, map[string]string{
			"tools/desk/internal/deskkit/loopnames.go":  `"review-desk": {"pr-review-desk"},`,
			"docs/streams/x/brief-01.md":                "ran pr-review-desk",
			"tools/desk/cmd/deskwt/alias_test.go":       `loop := "pr-review-desk"`,
			"changelog/rename.md":                       "renamed from pr-review-desk",
			"plugins/assay/skills/worker-desk/SKILL.md": "hand off to review-desk",
		})
		checked, issues, err := RetiredNameIssues(root, allow)
		if err != nil {
			t.Fatal(err)
		}
		if len(issues) != 0 {
			t.Fatalf("want no issues, got %v", issues)
		}
		if checked != 5 {
			t.Fatalf("checked = %d, want 5", checked)
		}
	})

	t.Run("a missed rename fails with file:line", func(t *testing.T) {
		root := writeTree(t, map[string]string{
			"tools/desk/internal/deskkit/loopnames.go":  `"review-desk": {"pr-review-desk"},`,
			"docs/streams/x/brief-01.md":                "ran pr-review-desk",
			"tools/desk/cmd/deskwt/alias_test.go":       `loop := "pr-review-desk"`,
			"changelog/rename.md":                       "renamed from pr-review-desk",
			"plugins/assay/skills/worker-desk/SKILL.md": "line one\nhand off to pr-review-desk\n",
			"docs/cellctl.md":                           "set DESK_MODEL_pr_review_desk\n",
			"tools/desk/cmd/deskwt/main.go":             "// not a test file: pr-review-desk\n",
			"changelog/sub/nested.md":                   "single-level glob must not reach pr-review-desk\n",
		})
		_, issues, err := RetiredNameIssues(root, allow)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]bool{}
		for _, is := range issues {
			got[is.Path] = true
		}
		for _, want := range []string{
			"plugins/assay/skills/worker-desk/SKILL.md:2",
			"docs/cellctl.md:1",
			"tools/desk/cmd/deskwt/main.go:1",
			"changelog/sub/nested.md:1",
		} {
			if !got[want] {
				t.Errorf("missing issue %s; got %v", want, issues)
			}
		}
		if len(issues) != 4 {
			t.Fatalf("want 4 issues, got %d: %v", len(issues), issues)
		}
	})

	t.Run("a stale allowlist entry fails", func(t *testing.T) {
		root := writeTree(t, map[string]string{
			"tools/desk/internal/deskkit/loopnames.go": `"review-desk": {}`, // alias dropped
			"docs/streams/x/brief-01.md":               "ran pr-review-desk",
			"tools/desk/cmd/deskwt/alias_test.go":      `loop := "pr-review-desk"`,
			"changelog/rename.md":                      "renamed from pr-review-desk",
		})
		_, issues, err := RetiredNameIssues(root, allow)
		if err != nil {
			t.Fatal(err)
		}
		if len(issues) != 1 || !strings.Contains(issues[0].Msg, `stale allowlist entry "tools/desk/internal/deskkit/loopnames.go"`) {
			t.Fatalf("want one stale-entry issue for loopnames.go, got %v", issues)
		}
	})

	t.Run("a missing root is could-not-check, never a pass", func(t *testing.T) {
		_, _, err := RetiredNameIssues(filepath.Join(t.TempDir(), "absent"), allow)
		if err == nil {
			t.Fatal("want an error for a missing root")
		}
	})

	t.Run("an empty root is could-not-check, never a pass", func(t *testing.T) {
		_, _, err := RetiredNameIssues(t.TempDir(), allow)
		if err == nil {
			t.Fatal("want an error for an empty root")
		}
	})

	t.Run("every real entry has a one-line reason", func(t *testing.T) {
		for _, a := range retiredNameAllowlist {
			if strings.TrimSpace(a.Reason) == "" || strings.Contains(a.Reason, "\n") {
				t.Errorf("entry %q needs a one-line reason", a.Pattern)
			}
		}
	})
}

// regression: #8411
// TestRetiredNameTransientUnused — after a release aggregation removes the
// fragments, only changelog/README.md is left and it does not name the retired
// loop, so the fragment entry covers nothing. That is expected and must not be
// reported as stale.
func TestRetiredNameTransientUnused(t *testing.T) {
	allow := realEntries(t,
		"tools/desk/internal/deskkit/loopnames.go",
		"docs/streams/",
		"changelog/*.md",
	)
	root := writeTree(t, map[string]string{
		"tools/desk/internal/deskkit/loopnames.go": `"review-desk": {"pr-review-desk"},`,
		"docs/streams/x/brief-01.md":               "ran pr-review-desk",
		"changelog/README.md":                      "one fragment per change\n",
	})
	_, issues, err := RetiredNameIssues(root, allow)
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 0 {
		t.Fatalf("want no issues once the fragments are removed, got %v", issues)
	}
}

// TestRetiredNameOnTheBoard — the generated board may name the retired loop, and
// is as good when it no longer does. A board elsewhere is no generated one.
func TestRetiredNameOnTheBoard(t *testing.T) {
	allow := realEntries(t, "docs/streams/", "STATUS.md")
	for _, board := range []string{"| pr-review-desk |", "| review-desk |"} {
		for at, want := range map[string]int{"STATUS.md": 0, "docs/STATUS.md": strings.Count(board, "pr-review-desk")} {
			root := writeTree(t, map[string]string{"docs/streams/x/brief-01.md": "ran pr-review-desk", at: board})
			_, issues, err := RetiredNameIssues(root, allow)
			if err != nil {
				t.Fatal(err)
			}
			if len(issues) != want {
				t.Errorf("%s with %q: want %d issues, got %v", at, board, want, issues)
			}
		}
	}
}

// regression: #8411
// TestRetiredNameOtherStale — the exemption reaches only the fragment glob and
// the generated board. Run
// the whole real allowlist over a tree that names the retired loop nowhere:
// every other entry is still stale, and so is each planted entry, including
// changelog/ paths a release never removes.
func TestRetiredNameOtherStale(t *testing.T) {
	allow := append([]retiredNameAllow{}, retiredNameAllowlist...)
	planted := []retiredNameAllow{
		{"changelog.md", "planted: a sibling of the directory, not under it"},
		{"docs/changelog/", "planted: a changelog directory elsewhere"},
		{"tools/changelog/*.md", "planted: the same glob under another root"},
		{"changelog/README.md", "planted: the README survives every release"},
		{"changelog/sub/", "planted: a subdirectory the release never reads"},
		{"changelog/notes.txt", "planted: a non-.md file the release never removes"},
		{"changelog/*", "planted: a wider glob that also covers the README"},
	}
	allow = append(allow, planted...)
	root := writeTree(t, map[string]string{
		"README.md":           "hand off to review-desk\n",
		"changelog/README.md": "one fragment per change\n",
		"changelog/notes.txt": "no retired name here\n",
	})
	_, issues, err := RetiredNameIssues(root, allow)
	if err != nil {
		t.Fatal(err)
	}
	stale := map[string]bool{}
	for _, is := range issues {
		if !strings.HasPrefix(is.Msg, "stale allowlist entry ") {
			t.Errorf("unexpected issue %v", is)
			continue
		}
		stale[is.Msg] = true
	}
	exempt := 0
	for _, a := range allow {
		want := `stale allowlist entry "` + a.Pattern + `"`
		found := false
		for m := range stale {
			if strings.HasPrefix(m, want+" ") {
				found = true
			}
		}
		if a.Pattern == "changelog/*.md" || a.Pattern == "STATUS.md" {
			exempt++
			if found {
				t.Errorf("%s reported stale", a.Pattern)
			}
			continue
		}
		if !found {
			t.Errorf("entry %q not reported stale", a.Pattern)
		}
	}
	if exempt != 2 || len(issues) != len(allow)-2 {
		t.Fatalf("want %d stale issues and two exempt entries, got %d and %d",
			len(allow)-2, len(issues), exempt)
	}
}
