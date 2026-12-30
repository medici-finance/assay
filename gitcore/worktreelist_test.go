package gitcore

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/medici-finance/assay/gitcore/gittest"
)

// TestLinkedWorktreesMatchesGit: every kind of record reads as `git worktree list` prints it,
// from the main checkout and from a linked one, with a folder that is gone among them.
func TestLinkedWorktreesMatchesGit(t *testing.T) {
	main := gittest.NewFixture(t)
	if got, err := LinkedWorktrees(main.Dir); err != nil || len(got) != 0 {
		t.Fatalf("no linked worktree: %v, %v", got, err)
	}
	head, err := main.Git("rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	head = strings.TrimSpace(head)
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	at := func(name string) string { return filepath.Join(base, name) }
	for _, args := range [][]string{
		{"worktree", "add", "-q", "--detach", at("detached")},
		{"worktree", "add", "-q", "-b", "side", at("on branch")},
		{"worktree", "add", "-q", "--detach", at("reason")},
		{"worktree", "lock", "--reason", " held for  a test ", at("reason")},
		{"worktree", "add", "-q", "--detach", at("silent")},
		{"worktree", "lock", at("silent")},
	} {
		mustFixtureGit(t, main, args...)
	}
	if err := os.RemoveAll(at("reason")); err != nil {
		t.Fatal(err)
	}
	want := map[string]LinkedWorktree{
		at("detached"):  {Path: at("detached"), Head: head},
		at("on branch"): {Path: at("on branch"), Branch: "refs/heads/side"},
		at("reason"):    {Path: at("reason"), Head: head, Locked: true, LockReason: "held for  a test"},
		at("silent"):    {Path: at("silent"), Head: head, Locked: true},
	}
	for _, from := range []string{main.Dir, at("silent")} {
		list, err := LinkedWorktrees(from)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]LinkedWorktree{}
		for _, w := range list {
			got[w.Path] = w
		}
		if len(list) != len(want) || !reflect.DeepEqual(got, want) {
			t.Errorf("from %s:\n got %+v\nwant %+v", from, got, want)
		}
	}

	printed, err := main.Git("worktree", "list", "--porcelain")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"worktree " + filepath.ToSlash(at("reason")), "locked held for  a test", "branch refs/heads/side"} {
		if !strings.Contains(filepath.ToSlash(printed), line+"\n") {
			t.Errorf("git does not print %q:\n%s", line, printed)
		}
	}
}

// TestLinkedWorktreesBrokenRecords: a record without a path is left out as git does, a HEAD
// that is no commit id is not passed on, and what cannot be read is an error.
func TestLinkedWorktreesBrokenRecords(t *testing.T) {
	for _, tc := range []struct {
		name  string
		spoil func(t *testing.T, admin string) error
		want  int // records; -1 is an error
		head  bool
	}{
		{"whole", func(*testing.T, string) error { return nil }, 1, true},
		{"no gitdir", func(_ *testing.T, a string) error { return os.Remove(filepath.Join(a, "gitdir")) }, 0, false},
		{"empty gitdir", func(_ *testing.T, a string) error { return os.WriteFile(filepath.Join(a, "gitdir"), nil, 0o600) }, 0, false},
		{"unreadable gitdir", func(_ *testing.T, a string) error { return asDir(filepath.Join(a, "gitdir")) }, -1, false},
		{"no HEAD", func(_ *testing.T, a string) error { return os.Remove(filepath.Join(a, "HEAD")) }, 1, false},
		{"HEAD is no id", func(_ *testing.T, a string) error {
			return os.WriteFile(filepath.Join(a, "HEAD"), []byte("main\n"), 0o600)
		}, 1, false},
		{"unreadable HEAD", func(_ *testing.T, a string) error { return asDir(filepath.Join(a, "HEAD")) }, -1, false},
		{"unreadable lock", func(_ *testing.T, a string) error { return asDir(filepath.Join(a, "locked")) }, -1, false},
		{"a file among the records", func(_ *testing.T, a string) error {
			return os.WriteFile(filepath.Join(filepath.Dir(a), "stray"), nil, 0o600)
		}, 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			main := gittest.NewFixture(t)
			mustFixtureGit(t, main, "worktree", "add", "-q", "--detach", filepath.Join(t.TempDir(), "linked"))
			if err := tc.spoil(t, filepath.Join(main.Dir, ".git", "worktrees", "linked")); err != nil {
				t.Fatal(err)
			}
			got, err := LinkedWorktrees(main.Dir)
			if (err != nil) != (tc.want < 0) || err == nil && len(got) != tc.want {
				t.Fatalf("%+v, %v; want %d records", got, err, tc.want)
			}
			if len(got) == 1 && (got[0].Head != "") != tc.head {
				t.Errorf("Head %q, want one: %v", got[0].Head, tc.head)
			}
		})
	}
	if _, err := LinkedWorktrees(t.TempDir()); err == nil {
		t.Error("a folder that is no repository reads as one without worktrees")
	}
	main := gittest.NewFixture(t)
	if err := os.WriteFile(filepath.Join(main.Dir, ".git", "worktrees"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LinkedWorktrees(main.Dir); err == nil {
		t.Error("a list that cannot be read reads as empty")
	}
}

// asDir puts a folder where a file was, which no account can read as one.
func asDir(path string) error {
	if err := os.RemoveAll(path); err != nil {
		return err
	}
	return os.Mkdir(path, 0o700)
}

// TestWorktreePath: both forms of the gitdir file, absolute and relative to the record.
func TestWorktreePath(t *testing.T) {
	base := t.TempDir()
	admin := filepath.Join(base, "repo", ".git", "worktrees", "w")
	want := filepath.Join(base, "w")
	for _, in := range []string{filepath.ToSlash(want) + "/.git", "../../../../w/.git"} {
		if got := worktreePath(admin, in); got != want {
			t.Errorf("%s: %s, want %s", in, got, want)
		}
	}
}
