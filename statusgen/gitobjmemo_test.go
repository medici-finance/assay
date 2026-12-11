package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The git object memo serves a repeat read named by a full object id from
// memory, and nothing else (#8639).
func TestGitObjMemo(t *testing.T) {
	resetReadMemo()
	t.Cleanup(resetReadMemo)
	dir := t.TempDir()
	id := strings.Repeat("a", 40)
	calls := 0
	read := func(body string, err error) func() ([]byte, error) {
		return func() ([]byte, error) { calls++; return []byte(body), err }
	}

	// A full object id: the second read is served without running git.
	for i := 0; i < 2; i++ {
		got, err := memoBlobAt(dir, id, "brief.md", read("v1", nil))
		if err != nil || string(got) != "v1" {
			t.Fatalf("read %d: %q %v", i, got, err)
		}
	}
	if calls != 1 {
		t.Fatalf("a repeat read by object id ran git %d times, want 1", calls)
	}
	if !memoBlobKnown(dir, id, "brief.md") {
		t.Fatal("a read that succeeded is not known")
	}

	// A caller that edits its copy does not change what the next caller gets.
	got, _ := memoBlobAt(dir, id, "brief.md", read("unused", nil))
	got[0] = 'X'
	if again, _ := memoBlobAt(dir, id, "brief.md", read("unused", nil)); string(again) != "v1" {
		t.Fatalf("the memo handed out shared bytes: %q", again)
	}

	// Another directory, path or revision is a different read.
	calls = 0
	for _, r := range []struct{ dir, rev, file string }{
		{t.TempDir(), id, "brief.md"},
		{dir, id, "other.md"},
		{dir, strings.Repeat("b", 40), "brief.md"},
	} {
		if _, err := memoBlobAt(r.dir, r.rev, r.file, read("v1", nil)); err != nil {
			t.Fatalf("%s %s: %v", r.rev, r.file, err)
		}
	}
	if calls != 3 {
		t.Fatalf("distinct reads ran git %d times, want 3", calls)
	}

	// A ref or short id can move: every read runs git.
	calls = 0
	for _, rev := range []string{"HEAD", "main", strings.Repeat("a", 12)} {
		for i := 0; i < 2; i++ {
			if _, err := memoBlobAt(dir, rev, "brief.md", read("v1", nil)); err != nil {
				t.Fatalf("%s read %d: %v", rev, i, err)
			}
		}
		if memoBlobKnown(dir, rev, "brief.md") {
			t.Fatalf("%s: a moving revision is known", rev)
		}
	}
	if calls != 6 {
		t.Fatalf("reads by ref ran git %d times, want 6", calls)
	}

	// A failure is not stored: the next read runs git and can succeed.
	calls = 0
	missing := strings.Repeat("c", 64)
	if _, err := memoBlobAt(dir, missing, "brief.md", read("", errors.New("absent"))); err == nil {
		t.Fatal("the failure was not returned")
	}
	if memoBlobKnown(dir, missing, "brief.md") {
		t.Fatal("a failed read is known")
	}
	if got, err := memoBlobAt(dir, missing, "brief.md", read("arrived", nil)); err != nil || string(got) != "arrived" || calls != 2 {
		t.Fatalf("after a failure: %q %v, %d git runs", got, err, calls)
	}

	// Merge bases: stored by object ids, empty included; failures are not.
	calls = 0
	a, b := strings.Repeat("1", 40), strings.Repeat("2", 40)
	bases := func(out []string, err error) func() ([]string, error) {
		return func() ([]string, error) { calls++; return out, err }
	}
	for i := 0; i < 2; i++ {
		if got, err := memoMergeBases(dir, a, b, bases([]string{id}, nil)); err != nil || len(got) != 1 || got[0] != id {
			t.Fatalf("merge base %d: %v %v", i, got, err)
		}
		if got, err := memoMergeBases(dir, b, a, bases(nil, nil)); err != nil || len(got) != 0 {
			t.Fatalf("unrelated %d: %v %v", i, got, err)
		}
	}
	if calls != 2 {
		t.Fatalf("repeat merge-base reads ran git %d times, want 2", calls)
	}
	calls = 0
	for i := 0; i < 2; i++ {
		if _, err := memoMergeBases(dir, a, a, bases(nil, errors.New("boom"))); err == nil {
			t.Fatalf("failed merge-base read %d: the failure was not returned", i)
		}
	}
	for i := 0; i < 2; i++ {
		if _, err := memoMergeBases(dir, "HEAD", a, bases(nil, nil)); err != nil {
			t.Fatalf("by-ref merge-base read %d: %v", i, err)
		}
	}
	if calls != 4 {
		t.Fatalf("failed or by-ref merge-base reads ran git %d times, want 4", calls)
	}

	// First-parent ranges: stored by object ids only; a blob read of the same
	// operands is a different read.
	calls = 0
	for i := 0; i < 2; i++ {
		if got, err := memoFirstParents(dir, a, b, read("x\n", nil)); err != nil || string(got) != "x\n" {
			t.Fatalf("range %d: %q %v", i, got, err)
		}
		if got, err := memoFirstParents(dir, "HEAD", b, read("y\n", nil)); err != nil || string(got) != "y\n" {
			t.Fatalf("by-ref range %d: %q %v", i, got, err)
		}
	}
	if got, _ := memoBlobAt(dir, a, b, read("blob", nil)); string(got) != "blob" {
		t.Fatalf("a blob read answered from the range memo: %q", got)
	}
	if calls != 4 {
		t.Fatalf("first-parent reads ran git %d times, want 4", calls)
	}

	// resetReadMemo empties it.
	resetReadMemo()
	if memoBlobKnown(dir, id, "brief.md") {
		t.Fatal("resetReadMemo left the git object memo")
	}
	if gitObjMemoBytes != 0 {
		t.Fatalf("resetReadMemo left %d bytes charged", gitObjMemoBytes)
	}

	// Every entry is charged against the cap, an empty one too, so the cap
	// bounds the entry count as well as the bytes.
	if _, err := memoMergeBases(dir, a, b, bases(nil, nil)); err != nil {
		t.Fatal(err)
	}
	if _, err := memoBlobAt(dir, id, "brief.md", read("", nil)); err != nil {
		t.Fatal(err)
	}
	if want := 2 * gitObjMemoEntryCost; want == 0 || gitObjMemoBytes != want {
		t.Fatalf("two empty entries charged %d bytes, want %d", gitObjMemoBytes, want)
	}
	resetReadMemo()
}

// The production reads go through the memo: after the first read of a brief
// at a commit, transitionBriefBytes, flipEvidenceAt, the protected-table read
// and flipMergeBases run no git for that read again. A git wrapper on PATH
// counts the runs.
func TestGitObjMemoCallSites(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the counting git wrapper is a shell script")
	}
	real, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git unavailable")
	}
	resetReadMemo()
	t.Cleanup(resetReadMemo)
	dir := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		// A fixed fixture identity: a runner with no git identity refuses the
		// commit otherwise ("Author identity unknown").
		out, err := vfGitCommandEnv(dir, fixtureGitIdentity, args...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	mustWrite(t, filepath.Join(dir, "brief.md"), "# B\n\n## Evidence\n\n| # | Result |\n|---|--------|\n| 1 | PASS |\n")
	git("add", "-A")
	git("-c", "commit.gpgsign=false", "commit", "-qm", "one")
	first := git("rev-parse", "HEAD")
	git("-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "two")
	second := git("rev-parse", "HEAD")

	shim := t.TempDir()
	log := filepath.Join(shim, "runs")
	mustWrite(t, filepath.Join(shim, "git"), "#!/bin/sh\necho \"$*\" >> '"+log+"'\nexec '"+real+"' \"$@\"\n")
	if err := os.Chmod(filepath.Join(shim, "git"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", shim+string(os.PathListSeparator)+os.Getenv("PATH"))
	runs := func() int {
		b, _ := os.ReadFile(log)
		return strings.Count(string(b), "\n")
	}

	want, err := transitionBriefBytes(dir, "brief.md", first)
	if err != nil {
		t.Fatal(err)
	}
	if runs() != 1 {
		t.Fatalf("the first read ran git %d times, want 1 (is the wrapper on PATH?)", runs())
	}
	bases, err := flipMergeBases(dir, first, second)
	if err != nil || len(bases) != 1 || bases[0] != first {
		t.Fatalf("merge base: %v %v", bases, err)
	}
	before := runs()
	again, err := transitionBriefBytes(dir, "brief.md", first)
	if err != nil || string(again) != string(want) {
		t.Fatalf("memoized read: %q %v, want %q", again, err, want)
	}
	ev, err := flipEvidenceAt(dir, first, "brief.md")
	if err != nil || ev != extractEvidence(string(want)) || !strings.Contains(ev, "PASS") {
		t.Fatalf("flipEvidenceAt: %q %v", ev, err)
	}
	if b2, err := flipMergeBases(dir, first, second); err != nil || len(b2) != 1 || b2[0] != first {
		t.Fatalf("memoized merge base: %v %v", b2, err)
	}
	if n := runs() - before; n != 0 {
		t.Fatalf("repeat reads ran git %d times, want 0", n)
	}

	// A ref is not memoized: HEAD reads still run git.
	before = runs()
	if _, err := transitionBriefBytes(dir, "brief.md", "HEAD"); err != nil {
		t.Fatal(err)
	}
	if _, err := transitionBriefBytes(dir, "brief.md", "HEAD"); err != nil {
		t.Fatal(err)
	}
	if n := runs() - before; n != 2 {
		t.Fatalf("reads by HEAD ran git %d times, want 2", n)
	}

	// An absent path is not stored: flipEvidenceAt still asks git each time.
	before = runs()
	for i := 0; i < 2; i++ {
		if ev, err := flipEvidenceAt(dir, first, "gone.md"); err != nil || ev != flipAbsent {
			t.Fatalf("absent path: %q %v", ev, err)
		}
	}
	if n := runs() - before; n < 2 {
		t.Fatalf("reads of an absent path ran git %d times, want at least 2", n)
	}
}
