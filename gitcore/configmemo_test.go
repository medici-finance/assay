package gitcore

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/go-git/go-git/v5/config"
	"github.com/medici-finance/assay/gitcore/gittest"
)

// memoFixture is a repository with an origin, one tracked branch and two linked worktrees.
func memoFixture(t *testing.T) (f *gittest.Fixture, worktrees []string) {
	t.Helper()
	f = gittest.NewFixture(t)
	f.CommitFile(t, "a.txt", "one\n", "first")
	memoGit(t, f, "config", "extensions.worktreeConfig", "true")
	memoGit(t, f, "config", "remote.origin.url", "https://example.com/owner/repo.git")
	memoGit(t, f, "config", "remote.origin.fetch", "+refs/heads/*:refs/remotes/origin/*")
	for _, name := range []string{"one", "two"} {
		dir := filepath.Join(t.TempDir(), name)
		memoGit(t, f, "worktree", "add", "-q", "-b", name, dir)
		memoGit(t, f, "config", "branch."+name+".remote", "origin")
		memoGit(t, f, "config", "branch."+name+".merge", "refs/heads/"+name)
		worktrees = append(worktrees, dir)
	}
	return f, worktrees
}

func openMemo(t *testing.T, dir string, memo *ConfigMemo) *Repo {
	t.Helper()
	r, err := OpenWithConfig(dir, NewObjectCache(), memo)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func memoGit(t *testing.T, f *gittest.Fixture, args ...string) {
	t.Helper()
	if _, err := f.Git(args...); err != nil {
		t.Fatal(err)
	}
}

// Many worktrees, one parse, and the answers a plain Open gives.
func TestConfigMemoParsesASharedConfigOnce(t *testing.T) {
	f, worktrees := memoFixture(t)
	var memo ConfigMemo
	for _, dir := range append(worktrees, f.Dir) {
		with, plain := openMemo(t, dir, &memo), openMemo(t, dir, nil)
		for range 3 {
			got, gerr := with.UpstreamRef()
			want, werr := plain.UpstreamRef()
			if got != want || (gerr == nil) != (werr == nil) {
				t.Errorf("%s: upstream %q (%v), want %q (%v)", dir, got, gerr, want, werr)
			}
			if got, err := with.DirtyPorcelain(); got != "" || err != nil {
				t.Errorf("%s: status %q (%v), want clean", dir, got, err)
			}
		}
		got, err := with.repo.Config()
		if err != nil {
			t.Fatal(err)
		}
		want, err := plain.repo.Config()
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: the config differs from a parse of its own", dir)
		}
		if n := memo.Parses(); n != 1 {
			t.Errorf("%s: the config all worktrees share was parsed %d times so far, want 1", dir, n)
		}
	}
}

// A change is seen by the next read of a repository that is already open, one that keeps the
// file's length and time included.
func TestConfigMemoSeesEveryChange(t *testing.T) {
	f, worktrees := memoFixture(t)
	var memo ConfigMemo
	r := openMemo(t, worktrees[0], &memo)
	path := filepath.Join(f.Dir, ".git", "config")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	changed := strings.Replace(string(text), "merge = refs/heads/one", "merge = refs/heads/eno", 1)
	if err := os.WriteFile(path, []byte(changed), info.Mode()); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	if got, err := r.UpstreamRef(); got != "refs/remotes/origin/eno" {
		t.Errorf("after the change the upstream is %q (%v)", got, err)
	}
	// What go-git refuses, it refuses here with the same words.
	if err := os.WriteFile(path, []byte(changed+"[broken\n"), info.Mode()); err != nil {
		t.Fatal(err)
	}
	_, got := r.repo.Config()
	_, want := config.ReadConfig(strings.NewReader(changed + "[broken\n"))
	if got == nil || want == nil || got.Error() != want.Error() {
		t.Errorf("a damaged config says %v, want %v", got, want)
	}
}

// Whoever is given a config may write into it. Nobody else sees that until the file says it.
func TestConfigMemoHandsOutCopies(t *testing.T) {
	_, worktrees := memoFixture(t)
	var memo ConfigMemo
	one, two := openMemo(t, worktrees[0], &memo), openMemo(t, worktrees[1], &memo)
	cfg, err := one.repo.Config()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Remotes["origin"].URLs[0] = "https://example.com/other/repo.git"
	cfg.Branches["two"].Merge = "refs/heads/other"
	delete(cfg.Branches, "one")
	remote := cfg.Raw.Section("remote").Subsection("origin")
	remote.Options[0].Value = "changed"
	remote.AddOption("url", "https://example.com/second/repo.git")
	cfg.Raw.Section("made").SetOption("up", "yes")

	fresh, err := two.repo.Config()
	if err != nil {
		t.Fatal(err)
	}
	plain, err := openMemo(t, worktrees[1], nil).repo.Config()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(fresh, plain) {
		t.Error("one holder's changes reached another")
	}

	// A change that is written is what everybody reads from then on.
	if err := two.repo.Storer.SetConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if got, err := one.UpstreamRef(); err == nil {
		t.Errorf("the branch whose section was dropped still has upstream %q", got)
	}
	after, err := two.repo.Config()
	if err != nil {
		t.Fatal(err)
	}
	if got := after.Raw.Section("made").Option("up"); got != "yes" || after.Branches["two"].Merge != "refs/heads/other" {
		t.Errorf("after the write: made.up %q, branch two merges %q", got, after.Branches["two"].Merge)
	}
}

// A memo that serves two repositories answers each from its own config.
func TestConfigMemoKeepsRepositoriesApart(t *testing.T) {
	_, a := memoFixture(t)
	g, _ := memoFixture(t)
	memoGit(t, g, "config", "remote.origin.fetch", "+refs/heads/*:refs/remotes/elsewhere/*")
	b := filepath.Join(t.TempDir(), "three")
	memoGit(t, g, "worktree", "add", "-q", "-b", "three", b)
	memoGit(t, g, "config", "branch.three.remote", "origin")
	memoGit(t, g, "config", "branch.three.merge", "refs/heads/three")
	var memo ConfigMemo
	first, second := openMemo(t, a[0], &memo), openMemo(t, b, &memo)
	for range 2 {
		if got, err := first.UpstreamRef(); got != "refs/remotes/origin/one" {
			t.Errorf("first repository: %q (%v)", got, err)
		}
		if got, err := second.UpstreamRef(); got != "refs/remotes/elsewhere/three" {
			t.Errorf("second repository: %q (%v)", got, err)
		}
	}
}
