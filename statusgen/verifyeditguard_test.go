package main

import (
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
)

// verifyeditguard_test.go — the pull-request guard on delivered Verify
// tables (#7870).

// veFixture lays a one-brief brief-v2 stream whose row reads status, commits
// it, and returns the root and the base commit.
func veFixture(t *testing.T, status string) (root, base string) {
	t.Helper()
	o := vfDefaults()
	o.status = status
	o.schema = "brief-v2\nversion: 1"
	root, _ = vfFixture(t, o)
	return root, vfRev(t, root, "HEAD")
}

// veEdit rewrites the fixture brief through edit and commits it.
func veEdit(t *testing.T, root string, edit func(string) string) {
	t.Helper()
	raw, err := os.ReadFile(vfBrief(root))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(vfBrief(root), []byte(edit(string(raw))), 0o644); err != nil {
		t.Fatal(err)
	}
	vfCommit(t, root, vfMailWorker)
}

// veSweep is a sweep-shaped edit: a delivered row's command is rewritten.
func veSweep(s string) string {
	return strings.Replace(s, "| 1 | `true` | exit 0 |", "| 1 | `true --quiet` | exit 0 |", 1)
}

// veBump raises the brief-v2 version by one.
func veBump(s string) string { return strings.Replace(s, "version: 1", "version: 2", 1) }

// vePR points the guard at a pull request with base and body: the base branch
// is main, its remote-tracking ref in root is at base, and HEAD is the pull
// request's own head.
func vePR(t *testing.T, root, base, body string) {
	t.Helper()
	vfGit(t, root, vfMailWorker, "update-ref", "refs/remotes/origin/main", base)
	veEvent(t, base, vfRev(t, root, "HEAD"), body)
}

// veEvent points the guard at a pull_request event payload on disk, read the
// way the lint job reads it.
func veEvent(t *testing.T, base, head, body string) {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"pull_request": map[string]any{
		"body": body,
		"base": map[string]string{"ref": "main", "sha": base},
		"head": map[string]string{"sha": head},
	}})
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "event.json")
	if err := os.WriteFile(p, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GITHUB_EVENT_NAME", "pull_request")
	t.Setenv("GITHUB_EVENT_PATH", p)
}

const veMarker = "<!-- acceptance-transition: " + vfBriefRel + " -->"

// regression: #7870
func TestVerifyEditSweepRefused(t *testing.T) {
	root, base := veFixture(t, "verified")
	veEdit(t, root, veSweep)
	vePR(t, root, base, "Tidy the Verify commands.")
	got := verifyEditGuardProblems(root)
	if len(got) != 1 || !strings.Contains(got[0], "without an acceptance transition") ||
		!strings.Contains(got[0], "version:") || !strings.Contains(got[0], veMarker) {
		t.Fatalf("a sweep-shaped edit of a delivered Verify table must be refused naming both missing parts, got %q", got)
	}
}

// regression: #7870
func TestVerifyEditTransitionOK(t *testing.T) {
	root, base := veFixture(t, "done")
	veEdit(t, root, func(s string) string { return veBump(veSweep(s)) })
	vePR(t, root, base, "Amend the table.\n\n"+veMarker+"\n")
	if got := verifyEditGuardProblems(root); len(got) != 0 {
		t.Fatalf("a declared transition (version bump + marker) must pass, got %q", got)
	}
}

// regression: #7870
func TestVerifyEditMarkerNoBump(t *testing.T) {
	root, base := veFixture(t, "implemented")
	veEdit(t, root, veSweep)
	vePR(t, root, base, veMarker)
	got := verifyEditGuardProblems(root)
	if len(got) != 1 || !strings.Contains(got[0], "version:") || strings.Contains(got[0], "pull request body line") {
		t.Fatalf("a marker without a version bump must be refused for the bump alone, got %q", got)
	}
}

// regression: #7870
func TestVerifyEditBumpNoMarker(t *testing.T) {
	root, base := veFixture(t, "verified")
	veEdit(t, root, func(s string) string { return veBump(veSweep(s)) })
	vePR(t, root, base, "")
	got := verifyEditGuardProblems(root)
	if len(got) != 1 || !strings.Contains(got[0], veMarker) || strings.Contains(got[0], "(base 1, head 2)") {
		t.Fatalf("a bump without the marker must be refused for the marker alone, got %q", got)
	}
}

func TestVerifyEditUndelivered(t *testing.T) {
	root, base := veFixture(t, "in-progress")
	veEdit(t, root, veSweep)
	vePR(t, root, base, "")
	if got := verifyEditGuardProblems(root); len(got) != 0 {
		t.Fatalf("an undelivered brief's table is not yet accepted, got %q", got)
	}
}

func TestVerifyEditOtherSections(t *testing.T) {
	root, base := veFixture(t, "verified")
	veEdit(t, root, func(s string) string { return strings.Replace(s, "Gate: model.", "Gate: model. Note.", 1) })
	vePR(t, root, base, "")
	if got := verifyEditGuardProblems(root); len(got) != 0 {
		t.Fatalf("an edit outside the Verify section must pass, got %q", got)
	}
}

func TestVerifyEditRoundTrip(t *testing.T) {
	root, _ := veFixture(t, "verified")
	veEdit(t, root, veSweep) // an earlier unapproved edit already on main
	base := vfRev(t, root, "HEAD")
	veEdit(t, root, func(s string) string {
		return strings.Replace(s, "| 1 | `true --quiet` | exit 0 |", "| 1 | `true` | exit 0 |", 1)
	})
	vePR(t, root, base, "")
	if got := verifyEditGuardProblems(root); len(got) != 0 {
		t.Fatalf("a byte-identical return to the delivered table must pass, got %q", got)
	}
}

// regression: #7870
func TestVerifyEditFailsClosed(t *testing.T) {
	old := verifyEditPRFn
	verifyEditPRFn = func() (verifyEditPR, bool, string) { return verifyEditPR{}, true, "GITHUB_EVENT_PATH is unset" }
	t.Cleanup(func() { verifyEditPRFn = old })
	got := verifyEditGuardProblems(t.TempDir())
	if len(got) != 1 || !strings.Contains(got[0], "failing closed") {
		t.Fatalf("an unreadable pull request event must fail closed, got %q", got)
	}
	root, _ := veFixture(t, "verified")
	vfGit(t, root, vfMailWorker, "update-ref", "refs/remotes/origin/main", "HEAD")
	verifyEditPRFn = verifyEditPRFromEvent
	veEvent(t, "0000000000000000000000000000000000000001", vfRev(t, root, "HEAD"), "")
	if got := verifyEditGuardProblems(root); len(got) != 1 || !strings.Contains(got[0], "failing closed") {
		t.Fatalf("an unreadable base commit must fail closed, got %q", got)
	}
}

func TestVerifyEditOffPullRequest(t *testing.T) {
	t.Setenv("GITHUB_EVENT_NAME", "push")
	if _, on, why := verifyEditPRFromEvent(); on || why != "" {
		t.Fatalf("outside a pull request the guard is inert, got on=%v why=%q", on, why)
	}
}

func TestVerifyEditEventPayload(t *testing.T) {
	p := filepath.Join(t.TempDir(), "event.json")
	if err := os.WriteFile(p, []byte(`{"pull_request":{"body":"b","base":{"ref":"main","sha":"abc123"},"head":{"sha":"def456"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GITHUB_EVENT_NAME", "pull_request")
	t.Setenv("GITHUB_EVENT_PATH", p)
	pr, on, why := verifyEditPRFromEvent()
	if !on || why != "" || pr.BaseRef != "main" || pr.BaseSHA != "abc123" || pr.HeadSHA != "def456" || pr.Body != "b" {
		t.Fatalf("payload read: pr=%+v on=%v why=%q", pr, on, why)
	}
	for _, raw := range []string{
		`{"pull_request":{"body":"b"}}`,
		`{"pull_request":{"base":{"ref":"main"},"head":{"sha":"def456"}}}`,
		`{"pull_request":{"base":{"sha":"abc123"},"head":{"sha":"def456"}}}`,
		`{"pull_request":{"base":{"ref":"main","sha":"abc123"}}}`,
	} {
		if err := os.WriteFile(p, []byte(raw), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, on, why := verifyEditPRFromEvent(); !on || why == "" {
			t.Fatalf("payload %s lacks a base commit, base branch or head commit and must fail closed, got on=%v why=%q", raw, on, why)
		}
	}
}

// veWrite writes body at the repo-relative slash path rel under root.
func veWrite(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// veRead returns the fixture brief's bytes.
func veRead(t *testing.T, root string) string {
	t.Helper()
	raw, err := os.ReadFile(vfBrief(root))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// veMove renames the fixture brief to name and relinks the board row.
func veMove(t *testing.T, root, name string) {
	t.Helper()
	vfGit(t, root, vfMailWorker, "mv", vfBriefRel, "docs/streams/vf/"+name)
	readme := filepath.Join(root, "docs", "streams", "vf", "README.md")
	raw, err := os.ReadFile(readme)
	if err != nil {
		t.Fatal(err)
	}
	s := strings.Replace(string(raw), "./brief-01-flip.md", "./"+name, 1)
	if err := os.WriteFile(readme, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

// veHasPathChange reports one problem that names a delivered row's file change.
func veHasPathChange(got []string) bool {
	return len(got) == 1 && strings.Contains(got[0], "adds, removes or moves") && strings.Contains(got[0], "vf/01")
}

// regression: F2
func TestVerifyEditMoveRefused(t *testing.T) {
	for _, c := range []struct {
		name string
		edit func(string) string
		body string
	}{
		{"move-sweep", veSweep, ""},
		{"move-only", func(s string) string { return s }, ""},
		{"move-declared", func(s string) string { return veBump(veSweep(s)) }, veMarker},
	} {
		t.Run(c.name, func(t *testing.T) {
			root, base := veFixture(t, "verified")
			raw := c.edit(veRead(t, root))
			veMove(t, root, "brief-01-moved.md")
			veWrite(t, root, "docs/streams/vf/brief-01-moved.md", raw)
			vfCommit(t, root, vfMailWorker)
			vePR(t, root, base, c.body)
			if got := verifyEditGuardProblems(root); !veHasPathChange(got) {
				t.Fatalf("moving a delivered row's brief file must be refused, got %q", got)
			}
		})
	}
}

// regression: F2
func TestVerifyEditDeleteAddRefused(t *testing.T) {
	t.Run("delete", func(t *testing.T) {
		root, base := veFixture(t, "done")
		vfGit(t, root, vfMailWorker, "rm", "-q", vfBriefRel)
		vfCommit(t, root, vfMailWorker)
		vePR(t, root, base, "")
		if got := verifyEditGuardProblems(root); !veHasPathChange(got) {
			t.Fatalf("removing a delivered row's brief file must be refused, got %q", got)
		}
	})
	t.Run("add-second", func(t *testing.T) {
		root, base := veFixture(t, "implemented")
		veWrite(t, root, "docs/streams/vf/brief-01-other.md", veSweep(veRead(t, root)))
		vfCommit(t, root, vfMailWorker)
		vePR(t, root, base, "")
		if got := verifyEditGuardProblems(root); !veHasPathChange(got) {
			t.Fatalf("adding a second file for a delivered row must be refused, got %q", got)
		}
	})
	t.Run("delete-readd", func(t *testing.T) {
		root, base := veFixture(t, "verified")
		raw := veRead(t, root)
		vfGit(t, root, vfMailWorker, "rm", "-q", vfBriefRel)
		vfCommit(t, root, vfMailWorker)
		veWrite(t, root, vfBriefRel, veSweep(raw))
		vfCommit(t, root, vfMailWorker)
		vePR(t, root, base, "")
		got := verifyEditGuardProblems(root)
		if len(got) != 1 || !strings.Contains(got[0], "without an acceptance transition") {
			t.Fatalf("a delete then re-add carrying a sweep must be refused, got %q", got)
		}
	})
}

// regression: F2
func TestVerifyEditOddNameRefused(t *testing.T) {
	root, _ := veFixture(t, "verified")
	odd := "brief-01-quality: a \"b\" é.md"
	veMove(t, root, odd)
	vfCommit(t, root, vfMailWorker)
	base := vfRev(t, root, "HEAD")
	rel := "docs/streams/vf/" + odd
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	veWrite(t, root, rel, veSweep(string(raw)))
	vfCommit(t, root, vfMailWorker)
	vePR(t, root, base, "")
	got := verifyEditGuardProblems(root)
	if len(got) != 1 || !strings.Contains(got[0], "without an acceptance transition") || !strings.Contains(got[0], odd) {
		t.Fatalf("a sweep of a delivered brief with a quoted or spaced name must be refused, got %q", got)
	}
}

// veT2 is a second link's table: row 1 rewritten again.
func veT2(s string) string {
	return strings.Replace(s, "| 1 | `true --quiet` | exit 0 |", "| 1 | `true --verbose` | exit 0 |", 1)
}

// regression: F1
func TestVerifyEditRevertDeclinedOK(t *testing.T) {
	root, _ := veFixture(t, "verified")
	veEdit(t, root, func(s string) string { return veBump(veSweep(s)) }) // link 1: (T1, v2)
	t1 := veRead(t, root)
	veEdit(t, root, func(s string) string { return strings.Replace(veT2(s), "version: 2", "version: 3", 1) }) // link 2, declined
	base := vfRev(t, root, "HEAD")
	veEdit(t, root, func(string) string { return t1 })
	vePR(t, root, base, "")
	if got := verifyEditGuardProblems(root); len(got) != 0 {
		t.Fatalf("reverting a declined link to the accepted (T1, v2) must pass, got %q", got)
	}
}

// regression: F1
func TestVerifyEditSupersededRefused(t *testing.T) {
	root, _ := veFixture(t, "verified")
	t0 := veRead(t, root)
	veEdit(t, root, func(s string) string { return veBump(veSweep(s)) }) // link 1: (T1, v2)
	t1 := veRead(t, root)
	veEdit(t, root, veT2) // a stray unlinked edit at v2
	base := vfRev(t, root, "HEAD")
	veEdit(t, root, func(string) string { return veBump(t0) }) // T0 at v2
	vePR(t, root, base, "")
	got := verifyEditGuardProblems(root)
	if len(got) != 1 || !strings.Contains(got[0], "without an acceptance transition") {
		t.Fatalf("returning to the superseded T0 at v2 must be refused, got %q", got)
	}
	veEdit(t, root, func(string) string { return t1 })
	if got := verifyEditGuardProblems(root); len(got) != 0 {
		t.Fatalf("returning to the accepted link (T1, v2) must pass, got %q", got)
	}
}

// regression: F3
func TestVerifyEditSubdirRoot(t *testing.T) {
	root, _ := veFixture(t, "verified")
	if err := os.RemoveAll(filepath.Join(root, ".git")); err != nil {
		t.Fatal(err)
	}
	outer := t.TempDir()
	sub := filepath.Join(outer, "sub")
	if err := os.Rename(root, sub); err != nil {
		t.Fatal(err)
	}
	vfGit(t, outer, vfMailVerifier, "init", "-q")
	vfCommit(t, outer, vfMailVerifier)
	base := vfRev(t, outer, "HEAD")
	veEdit(t, sub, veSweep)
	vePR(t, sub, base, "")
	got := verifyEditGuardProblems(sub)
	if len(got) != 1 || !strings.Contains(got[0], "without an acceptance transition") {
		t.Fatalf("a --root below the repository top must still be guarded, got %q", got)
	}
}

// veStatus rewrites the fixture row's status from one value to another.
func veStatus(t *testing.T, root, from, to string) {
	t.Helper()
	readme := filepath.Join(root, "docs", "streams", "vf", "README.md")
	raw, err := os.ReadFile(readme)
	if err != nil {
		t.Fatal(err)
	}
	s := strings.Replace(string(raw), "| S | "+from+" |", "| S | "+to+" |", 1)
	if s == string(raw) {
		t.Fatalf("no row reads %q", from)
	}
	if err := os.WriteFile(readme, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	vfCommit(t, root, vfMailWorker)
}

// regression: F1b
func TestVerifyEditLatestDelivery(t *testing.T) {
	for _, c := range []struct {
		name string
		edit func(string) string
	}{
		{"redeliver-same-version", veSweep},
		{"redeliver-bumped", func(s string) string { return veBump(veSweep(s)) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			root, _ := veFixture(t, "verified")
			t0 := veRead(t, root)
			veStatus(t, root, "verified", "in-progress")
			veEdit(t, root, c.edit) // T5 while undelivered
			veStatus(t, root, "in-progress", "verified")
			base := vfRev(t, root, "HEAD")
			veEdit(t, root, func(string) string { return t0 })
			vePR(t, root, base, "")
			got := verifyEditGuardProblems(root)
			if len(got) != 1 || !strings.Contains(got[0], "without an acceptance transition") {
				t.Fatalf("a return to the table of an earlier delivery must be refused, got %q", got)
			}
		})
	}
}

// veArchive moves the fixture brief to the repo-relative path dst unchanged,
// or through edit, and relinks the board row.
func veArchive(t *testing.T, root, dst string, edit func(string) string) {
	t.Helper()
	raw := veRead(t, root)
	if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(path.Dir(dst))), 0o755); err != nil {
		t.Fatal(err)
	}
	vfGit(t, root, vfMailWorker, "mv", vfBriefRel, dst)
	if edit != nil {
		veWrite(t, root, dst, edit(raw))
	}
	readme := filepath.Join(root, "docs", "streams", "vf", "README.md")
	if b, err := os.ReadFile(readme); err == nil {
		s := strings.Replace(string(b), "./brief-01-flip.md", "./done/brief-01-flip.md", 1)
		if err := os.WriteFile(readme, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	vfCommit(t, root, vfMailWorker)
}

// veArchiveStream moves the whole fixture stream to docs/archive/vf.
func veArchiveStream(t *testing.T, root string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, "docs", "archive"), 0o755); err != nil {
		t.Fatal(err)
	}
	vfGit(t, root, vfMailWorker, "mv", "docs/streams/vf", "docs/archive/vf")
	vfCommit(t, root, vfMailWorker)
}

// regression: F4
func TestVerifyEditArchiveMoveOK(t *testing.T) {
	t.Run("done-dir", func(t *testing.T) {
		root, base := veFixture(t, "done")
		veArchive(t, root, "docs/streams/vf/done/brief-01-flip.md", nil)
		vePR(t, root, base, "")
		if got := verifyEditGuardProblems(root); len(got) != 0 {
			t.Fatalf("an unchanged done brief moved to <stream>/done/ must pass, got %q", got)
		}
	})
	t.Run("archive-stream", func(t *testing.T) {
		root, base := veFixture(t, "done")
		veArchiveStream(t, root)
		vePR(t, root, base, "")
		if got := verifyEditGuardProblems(root); len(got) != 0 {
			t.Fatalf("an unchanged all-done stream moved to docs/archive/ must pass, got %q", got)
		}
	})
}

// regression: F4
func TestVerifyEditArchiveEditRefused(t *testing.T) {
	for _, c := range []struct {
		name, dst string
		edit      func(string) string
		body      string
	}{
		{"done-sweep", "docs/streams/vf/done/brief-01-flip.md", veSweep, ""},
		{"done-declared", "docs/streams/vf/done/brief-01-flip.md", func(s string) string { return veBump(veSweep(s)) }, veMarker},
		{"archive-sweep", "docs/archive/vf/brief-01-flip.md", veSweep, ""},
		{"other-stream", "docs/archive/zz/brief-01-flip.md", nil, ""},
		{"other-name", "docs/streams/vf/done/brief-01-moved.md", nil, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			root, base := veFixture(t, "done")
			veArchive(t, root, c.dst, c.edit)
			vePR(t, root, base, c.body)
			if got := verifyEditGuardProblems(root); !veHasPathChange(got) {
				t.Fatalf("an archive move that is not byte-identical to an approved place must be refused, got %q", got)
			}
		})
	}
}

// regression: F4
func TestVerifyEditArchivedSweepRefused(t *testing.T) {
	t.Run("done-dir", func(t *testing.T) {
		root, _ := veFixture(t, "done")
		veArchive(t, root, "docs/streams/vf/done/brief-01-flip.md", nil)
		base := vfRev(t, root, "HEAD")
		veWrite(t, root, "docs/streams/vf/done/brief-01-flip.md", veSweep(string(veReadAt(t, root, "docs/streams/vf/done/brief-01-flip.md"))))
		vfCommit(t, root, vfMailWorker)
		vePR(t, root, base, "")
		got := verifyEditGuardProblems(root)
		if len(got) != 1 || !strings.Contains(got[0], "without an acceptance transition") {
			t.Fatalf("a sweep of an archived delivered brief must be refused, got %q", got)
		}
	})
	t.Run("archive-stream", func(t *testing.T) {
		root, _ := veFixture(t, "done")
		veArchiveStream(t, root)
		base := vfRev(t, root, "HEAD")
		veWrite(t, root, "docs/archive/vf/brief-01-flip.md", veSweep(string(veReadAt(t, root, "docs/archive/vf/brief-01-flip.md"))))
		vfCommit(t, root, vfMailWorker)
		vePR(t, root, base, "")
		got := verifyEditGuardProblems(root)
		if len(got) != 1 || !strings.Contains(got[0], "without an acceptance transition") {
			t.Fatalf("a sweep of a brief in an archived stream must be refused, got %q", got)
		}
	})
}

// veReadAt returns the bytes at the repo-relative path rel.
func veReadAt(t *testing.T, root, rel string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// veLink replaces the fixture brief with a symbolic link to target.
func veLink(t *testing.T, root, target string) {
	t.Helper()
	if err := os.Remove(vfBrief(root)); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, vfBrief(root)); err != nil {
		t.Fatal(err)
	}
	vfCommit(t, root, vfMailWorker)
}

// regression: non-regular brief
func TestVerifyEditNonRegularRefused(t *testing.T) {
	isMode := func(got []string) bool {
		return len(got) == 1 && strings.Contains(got[0], "not a regular file")
	}
	t.Run("retarget", func(t *testing.T) {
		root, _ := veFixture(t, "verified")
		raw := veRead(t, root)
		veWrite(t, root, "docs/streams/vf/tables/a.md", raw)
		veWrite(t, root, "docs/streams/vf/tables/b.md", veSweep(raw))
		veLink(t, root, "tables/a.md")
		base := vfRev(t, root, "HEAD")
		veLink(t, root, "tables/b.md")
		vePR(t, root, base, "")
		if got := verifyEditGuardProblems(root); !isMode(got) {
			t.Fatalf("a delivered brief that is a symbolic link must fail closed, got %q", got)
		}
	})
	t.Run("introduced", func(t *testing.T) {
		root, base := veFixture(t, "verified")
		veWrite(t, root, "docs/streams/vf/tables/b.md", veSweep(veRead(t, root)))
		veLink(t, root, "tables/b.md")
		vePR(t, root, base, veMarker)
		if got := verifyEditGuardProblems(root); !isMode(got) {
			t.Fatalf("a pull request that makes a delivered brief a symbolic link must fail closed, got %q", got)
		}
	})
}

// veEditAt rewrites the brief at rel through edit and commits it.
func veEditAt(t *testing.T, root, rel string, edit func(string) string) {
	t.Helper()
	veWrite(t, root, rel, edit(string(veReadAt(t, root, rel))))
	vfCommit(t, root, vfMailWorker)
}

// regression: F5
func TestVerifyEditArchivedRevertOK(t *testing.T) {
	for _, c := range []struct{ name, dst string }{
		{"done-dir", "docs/streams/vf/done/brief-01-flip.md"},
		{"archive-alone", "docs/archive/vf/brief-01-flip.md"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root, _ := veFixture(t, "done")
			veArchive(t, root, c.dst, nil)
			veEditAt(t, root, c.dst, func(s string) string { return veBump(veSweep(s)) }) // link 1: (T1, v2)
			t1 := string(veReadAt(t, root, c.dst))
			veEditAt(t, root, c.dst, func(s string) string { return strings.Replace(veT2(s), "version: 2", "version: 3", 1) }) // link 2, declined
			base := vfRev(t, root, "HEAD")
			veEditAt(t, root, c.dst, func(string) string { return t1 })
			vePR(t, root, base, "")
			if got := verifyEditGuardProblems(root); len(got) != 0 {
				t.Fatalf("reverting a declined link on an archived brief must pass, got %q", got)
			}
		})
	}
}

// regression: F6
func TestVerifyEditArchivedNameReuse(t *testing.T) {
	root, _ := veFixture(t, "done")
	veArchiveStream(t, root)
	live := strings.Replace(string(veReadAt(t, root, "docs/archive/vf/README.md")), "| S | done |", "| S | in-progress |", 1)
	veWrite(t, root, "docs/streams/vf/README.md", live)
	vfCommit(t, root, vfMailWorker)
	base := vfRev(t, root, "HEAD")
	veEditAt(t, root, "docs/archive/vf/brief-01-flip.md", veSweep)
	vePR(t, root, base, "")
	got := verifyEditGuardProblems(root)
	if len(got) != 1 || !strings.Contains(got[0], "without an acceptance transition") {
		t.Fatalf("an archived delivered brief must stay guarded when a live stream reuses its name, got %q", got)
	}
}

// veOldBase lays a delivered brief (vf/01), then lets main take a Verify edit
// of it after the pull request's base: the shape of #9756. It returns the
// root, on branch pr at the old base, and that base; main's tip is the
// remote-tracking main.
func veOldBase(t *testing.T) (root, base string) {
	t.Helper()
	root, base = veFixture(t, "verified")
	vfGit(t, root, vfMailWorker, "branch", "pr")
	veEdit(t, root, veSweep)
	vfGit(t, root, vfMailWorker, "update-ref", "refs/remotes/origin/main", "HEAD")
	vfGit(t, root, vfMailWorker, "checkout", "-q", "pr")
	return root, base
}

// veMergeRef checks out the forge's merge of the current commit: first parent
// the remote-tracking main, second parent the pull request's head. It returns
// that head.
func veMergeRef(t *testing.T, root string) (head string) {
	t.Helper()
	head = vfRev(t, root, "HEAD")
	vfGit(t, root, vfMailWorker, "checkout", "-q", "--detach", "refs/remotes/origin/main")
	vfGit(t, root, vfMailWorker, "merge", "-q", "--no-ff", "-m", "merge ref", head)
	return head
}

// veNote edits the Verify section away from the row veSweep rewrites, so both
// edits merge.
func veNote(s string) string {
	return strings.Replace(s, "\n## Evidence", "\nThe table was edited.\n\n## Evidence", 1)
}

// veRefused reports one problem naming the delivered brief's undeclared edit.
func veRefused(got []string) bool {
	return len(got) == 1 && strings.Contains(got[0], vfBriefRel) && strings.Contains(got[0], "without an acceptance transition")
}

// regression: #9756
func TestVerifyEditMainsEditOK(t *testing.T) {
	for _, merged := range []bool{false, true} {
		name := "merge-ref"
		if merged {
			name = "merged-main-head"
		}
		t.Run(name, func(t *testing.T) {
			root, base := veOldBase(t)
			veWrite(t, root, "docs/note.md", "note\n")
			vfCommit(t, root, vfMailWorker)
			var head string
			if merged {
				vfGit(t, root, vfMailWorker, "merge", "-q", "--no-ff", "-m", "merge main", "refs/remotes/origin/main")
				head = vfRev(t, root, "HEAD")
			} else {
				head = veMergeRef(t, root)
			}
			veEvent(t, base, head, "")
			if got := verifyEditGuardProblems(root); len(got) != 0 {
				t.Fatalf("main's own Verify edit must not be charged to a pull request with an older base, got %q", got)
			}
		})
	}
}

func TestVerifyEditOldBaseRefused(t *testing.T) {
	for _, c := range []struct {
		name            string
		merged, atMerge bool // the branch merged main; the checkout is the merge ref
	}{
		{"merge-ref", false, true},
		{"merge-ref-after-main", true, true},
		{"head", false, false},
		{"head-after-main", true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			root, base := veOldBase(t)
			veEdit(t, root, veNote)
			if c.merged {
				vfGit(t, root, vfMailWorker, "merge", "-q", "--no-ff", "-m", "merge main", "refs/remotes/origin/main")
			}
			head := vfRev(t, root, "HEAD")
			if c.atMerge {
				veMergeRef(t, root)
			}
			veEvent(t, base, head, "")
			if got := verifyEditGuardProblems(root); !veRefused(got) {
				t.Fatalf("the pull request's own undeclared Verify edit must be refused, got %q", got)
			}
		})
	}
}

func TestVerifyEditMergeRefClosed(t *testing.T) {
	closed := func(t *testing.T, root, want string) {
		t.Helper()
		got := verifyEditGuardProblems(root)
		if len(got) != 1 || !strings.Contains(got[0], "failing closed") || !strings.Contains(got[0], want) {
			t.Fatalf("want one fail-closed problem naming %q, got %q", want, got)
		}
	}
	t.Run("parents-cut", func(t *testing.T) {
		// A depth-1 checkout: HEAD's parents are not in the clone.
		root, base := veOldBase(t)
		veEdit(t, root, veNote)
		head := veMergeRef(t, root)
		vfGit(t, root, vfMailWorker, "branch", "merge-ref")
		clone := filepath.Join(t.TempDir(), "clone")
		vfGit(t, root, vfMailWorker, "clone", "-q", "--depth=1", "--branch=merge-ref", "file://"+filepath.ToSlash(root), clone)
		vfGit(t, clone, vfMailWorker, "fetch", "-q", "--depth=1", "origin", "+refs/remotes/origin/main:refs/remotes/origin/main")
		veEvent(t, base, head, "")
		closed(t, clone, "is not readable")
	})
	t.Run("parents-unreadable", func(t *testing.T) {
		root, _ := veOldBase(t)
		v := verifyEditRepo{r: coverageRepo{root: root}}
		tree := vfRev(t, root, "HEAD^{tree}")
		for _, id := range []string{tree, "0000000000000000000000000000000000000001"} {
			if got, ok := v.parents(id); ok {
				t.Fatalf("%s is not a readable commit, so its parents must not read as known, got %q", id, got)
			}
		}
	})
	t.Run("no-base-branch", func(t *testing.T) {
		root, base := veOldBase(t)
		head := veMergeRef(t, root)
		vfGit(t, root, vfMailWorker, "update-ref", "-d", "refs/remotes/origin/main")
		veEvent(t, base, head, "")
		closed(t, root, "refs/remotes/origin/main")
	})
	t.Run("parent-off-base", func(t *testing.T) {
		// A merge whose first parent already carries the edit, off the base
		// branch: measured from that parent the edit would not show.
		root, base := veOldBase(t)
		head := vfRev(t, root, "refs/remotes/origin/main")
		vfGit(t, root, vfMailWorker, "update-ref", "refs/remotes/origin/main", base)
		veEdit(t, root, veNote)
		vfGit(t, root, vfMailWorker, "merge", "-q", "--no-ff", "-m", "crafted", head)
		veEvent(t, base, head, "")
		closed(t, root, "first parent")
	})
	t.Run("parent-behind-event", func(t *testing.T) {
		// The first parent is on the base branch but older than the event's
		// base commit.
		root, _ := veOldBase(t)
		tip := vfRev(t, root, "refs/remotes/origin/main")
		vfGit(t, root, vfMailWorker, "update-ref", "refs/remotes/origin/main", "HEAD")
		veWrite(t, root, "docs/note.md", "note\n")
		vfCommit(t, root, vfMailWorker)
		head := veMergeRef(t, root)
		vfGit(t, root, vfMailWorker, "update-ref", "refs/remotes/origin/main", tip)
		veEvent(t, tip, head, "")
		closed(t, root, "event's base commit")
	})
}
