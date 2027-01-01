package gitcore

import (
	"fmt"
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

	// Writing a copy back would lose what was changed in its raw sections, so it is refused.
	if err := two.repo.Storer.SetConfig(cfg); err == nil {
		t.Error("a config was written through a memo")
	}
	if again, err := openMemo(t, worktrees[1], nil).repo.Config(); err != nil || !reflect.DeepEqual(again, plain) {
		t.Errorf("the refused write changed the file (%v)", err)
	}
}

// Whatever .git/config is, the memo says what go-git says of it, also after it has read a good one.
func TestConfigMemoLeavesOddFilesToGoGit(t *testing.T) {
	f, worktrees := memoFixture(t)
	path := filepath.Join(f.Dir, ".git", "config")
	good, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	away := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(away, good, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.Dir, ".git", "beside"), good, 0o644); err != nil {
		t.Fatal(err)
	}
	link := func(to string) func() error { return func() error { return os.Symlink(to, path) } }
	for name, c := range map[string]struct {
		put     func() error
		refused bool
	}{
		"a link out of .git":  {link(away), true},
		"a relative link out": {link("../../config"), true},
		"a link that loops":   {link("config"), true},
		"a link inside .git":  {link("beside"), false},
		"a folder":            {func() error { return os.Mkdir(path, 0o755) }, true},
		"nothing":             {func() error { return nil }, false},
		"an empty file":       {func() error { return os.WriteFile(path, nil, 0o644) }, false},
	} {
		t.Run(name, func(t *testing.T) {
			if err := os.RemoveAll(path); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, good, 0o644); err != nil {
				t.Fatal(err)
			}
			var memo ConfigMemo
			openMemo(t, worktrees[0], &memo)
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			if err := c.put(); err != nil {
				t.Skipf("cannot make it here: %v", err)
			}
			said := func(memo *ConfigMemo) string {
				r, err := OpenWithConfig(worktrees[0], NewObjectCache(), memo)
				if err != nil {
					return "refused: " + err.Error()
				}
				upstream, err := r.UpstreamRef()
				return fmt.Sprint(upstream, err)
			}
			want := said(nil)
			if got := said(&memo); got != want {
				t.Errorf("with a memo: %s\nwithout:     %s", got, want)
			}
			if strings.HasPrefix(want, "refused: ") != c.refused {
				t.Errorf("go-git says %q, refused should be %v", want, c.refused)
			}
		})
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
