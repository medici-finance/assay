package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// worktreeRound is a batch of n runs whose homes are worktrees of one repository. say answers each
// `statusgen --lint`, given its number, the home and the record in the commit it reads; "" is a
// commit without one.
func worktreeRound(t *testing.T, n int, say func(call int, root, record string) []string) (r *round, lints *[]string) {
	t.Helper()
	for _, k := range []string{"GIT_CONFIG_COUNT", "GIT_CONFIG_PARAMETERS", "GIT_CONFIG"} {
		t.Setenv(k, "") // and restored
		_ = os.Unsetenv(k)
	}
	var briefs []string
	for i := range n {
		briefs = append(briefs, fmt.Sprintf("%02d", 14+i))
	}
	r = newRound(t, briefs...)
	repo := t.TempDir()
	gitAt(t, repo, "", "init", "-q")
	gitAt(t, repo, "", "remote", "add", "origin", "https://github.com/example-org/tracker.git")
	for _, e := range r.entries {
		if err := os.CopyFS(repo, os.DirFS(e.Root)); err != nil {
			t.Fatal(err)
		}
		if err := os.RemoveAll(e.Root); err != nil {
			t.Fatal(err)
		}
	}
	gitAt(t, repo, "", "add", "-A")
	gitAt(t, repo, "", "commit", "-q", "-m", "the board")
	for _, e := range r.entries {
		gitAt(t, repo, "", "worktree", "add", "-q", "--detach", e.Root, "HEAD")
	}

	oldLint, oldErr := statusgenLintFn, lintDiffStderr
	t.Cleanup(func() { statusgenLintFn, lintDiffStderr = oldLint, oldErr })
	lints = &[]string{}
	lintDiffFn, lintDiffStderr = lintDiffAt, r.err
	statusgenLintFn = func(root string, o childOptions) ([]string, error) {
		record := ""
		if o.rev != gitAt(t, root, "", "rev-parse", "HEAD") {
			record = gitAt(t, root, "", "diff", "--name-only", "HEAD", o.rev)
		}
		*lints = append(*lints, record)
		if say == nil {
			return nil, nil
		}
		return say(len(*lints), root, record), nil
	}
	return r, lints
}

// TestBatchLintsACommitOnce: ten homes on one commit ask once what it says without a record, and
// each record is still linted in its own home, and all of them together.
func TestBatchLintsACommitOnce(t *testing.T) {
	r, lints := worktreeRound(t, 10, nil)
	r.land(deskkit.ExitOK)
	r.landed(r.targets...)
	want := []string{""}
	for _, target := range r.targets {
		want = append(want, target)
	}
	want = append(want, strings.Join(r.targets, "\n"))
	if !slices.Equal(*lints, want) {
		t.Errorf("linted %d times: %q\nwant %q", len(*lints), *lints, want)
	}
}

// TestBatchLintsEachStateItself: a home on another commit, one in another folder and one of
// another repository can each say something else, so each is asked.
func TestBatchLintsEachStateItself(t *testing.T) {
	r, lints := worktreeRound(t, 5, nil)
	// Dated, as the clock may or may not tick here and the home with the newest commit goes last.
	t.Setenv("GIT_COMMITTER_DATE", "2099-01-01T00:00:00Z")
	gitAt(t, r.entries[1].Root, "", "commit", "-q", "--allow-empty", "-m", "later")
	// Home 2 moves to a folder of its own: the repositories next door are looked for there.
	t.Run("moved", func(t *testing.T) {
		key := (&lintBefores{}).key
		o := childOptions{rev: "x"}
		moved := filepath.Join(t.TempDir(), "deeper", "home")
		if err := os.MkdirAll(filepath.Dir(moved), 0o755); err != nil {
			t.Fatal(err)
		}
		was := key(r.entries[2].Root, o)
		gitAt(t, r.entries[3].Root, "", "worktree", "move", r.entries[2].Root, moved)
		if now := key(moved, o); was == "" || now == "" || now == was {
			t.Errorf("the moved home has the key %q, before %q", now, was)
		}
		gitAt(t, r.entries[3].Root, "", "worktree", "move", moved, r.entries[2].Root)
		o.roots = "example-org/other=/elsewhere"
		if key(r.entries[2].Root, o) == was {
			t.Error("where the other repositories are looked for is not in the key")
		}
	})
	// Home 4 is a clone: the same commit in a repository with a history and settings of its own.
	clone := r.entries[4].Root + "-clone"
	gitAt(t, r.entries[3].Root, "", "clone", "-q", ".", clone)
	gitAt(t, clone, "", "remote", "set-url", "origin", "https://github.com/example-org/tracker.git")
	gitAt(t, r.entries[3].Root, "", "worktree", "remove", "--force", r.entries[4].Root)
	if err := os.Rename(clone, r.entries[4].Root); err != nil {
		t.Fatal(err)
	}
	r.land(deskkit.ExitOK)
	r.landed(r.targets[0], r.targets[2], r.targets[3], r.targets[4], r.targets[1])
	alone := 0
	for _, record := range *lints {
		if record == "" {
			alone++
		}
	}
	if alone != 3 {
		t.Errorf("asked %d times what a commit says without a record, want 3 for the three states", alone)
	}
}

// TestBatchRefusesOnNoLentAnswer: a problem that appeared since the lent answer was given is not
// this record's doing, so the pair is asked again; one that the record brings is still refused.
func TestBatchRefusesOnNoLentAnswer(t *testing.T) {
	const appeared, brought = "PROBLEM: a card is due since a moment ago", "PROBLEM: this record is not right"
	r, lints := worktreeRound(t, 3, nil)
	bad := r.targets[2]
	say := statusgenLintFn
	statusgenLintFn = func(root string, o childOptions) ([]string, error) {
		_, _ = say(root, o)
		var lines []string
		if len(*lints) > 2 {
			lines = append(lines, appeared)
		}
		if strings.Contains((*lints)[len(*lints)-1], bad) {
			lines = append(lines, brought)
		}
		return lines, nil
	}
	r.land(deskkit.ExitOK)
	r.landed(r.targets[:2]...)
	r.says("refused "+bad, "would introduce 1 new statusgen PROBLEM(s):\n"+brought)
	if strings.Contains(r.out.String(), appeared) {
		t.Errorf("a problem that no record brought was held against one:\n%s", r.out)
	}
}

// TestBatchLendsNoStandingProblem: a board that already has a problem is asked about for each
// home, as a lent list could excuse a problem that a record brings back.
func TestBatchLendsNoStandingProblem(t *testing.T) {
	r, lints := worktreeRound(t, 3, func(int, string, string) []string { return []string{"PROBLEM: it stands"} })
	r.land(deskkit.ExitOK)
	r.landed(r.targets...)
	all := strings.Join(r.targets, "\n")
	if want := []string{"", r.targets[0], "", r.targets[1], "", r.targets[2], "", all}; !slices.Equal(*lints, want) {
		t.Errorf("linted %q\nwant %q", *lints, want)
	}
}
