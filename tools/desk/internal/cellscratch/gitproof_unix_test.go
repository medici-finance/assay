//go:build darwin || linux

package cellscratch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/cellstop"
)

const forgeURL = "https://forge.example/"

// proofForge is a server repository, reached under forgeURL only through a rewrite given
// on the command line, so the clones keep the address a real one has.
type proofForge struct {
	t       *testing.T
	path    string
	commits int
}

func newProofForge(t *testing.T) *proofForge {
	t.Helper()
	f := &proofForge{t: t, path: t.TempDir()}
	seed := filepath.Join(t.TempDir(), "seed")
	f.git("", "init", "-q", "-b", "main", seed)
	f.commit(seed, "one")
	f.git(seed, "checkout", "-q", "-b", "side")
	f.commit(seed, "side")
	f.git(seed, "tag", "release-side") // on no branch of the server
	f.git(seed, "checkout", "-q", "main")
	f.git(seed, "branch", "-q", "-D", "side")
	f.git(seed, "tag", "-a", "-m", "the server's own", "tip")
	f.git("", "clone", "-q", "--bare", seed, filepath.Join(f.path, "repo.git"))
	return f
}

func (f *proofForge) git(dir string, args ...string) string {
	f.t.Helper()
	// file:// and not a path: a clone of a path links every object there, named or not.
	all := []string{"-c", "url.file://" + f.path + "/.insteadOf=" + forgeURL, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}
	cmd := exec.Command("git", append(all, args...)...)
	cmd.Dir = dir
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "GIT_") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	cmd.Env = append(cmd.Env, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull)
	out, err := cmd.CombinedOutput()
	if err != nil {
		f.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	// Git records the address the rewrite led to; a real clone records the server's.
	if dir != "" {
		if p, err := exec.Command("git", "-C", dir, "rev-parse", "--absolute-git-dir").Output(); err == nil {
			p := filepath.Join(strings.TrimSpace(string(p)), "FETCH_HEAD")
			if b, err := os.ReadFile(p); err == nil {
				must(f.t, os.WriteFile(p, []byte(strings.ReplaceAll(string(b), " of file://"+f.path+"/", " of "+forgeURL)), 0600))
			}
		}
	}
	return strings.TrimSpace(string(out))
}

func (f *proofForge) commit(dir, name string) {
	f.t.Helper()
	must(f.t, os.WriteFile(filepath.Join(dir, name), []byte(name), 0600))
	f.git(dir, "add", name)
	// Commits of the same second, tree and parent would be one commit, and one case's
	// push would prove another's.
	f.commits++
	f.git(dir, "commit", "-q", "-m", fmt.Sprint(name, " ", f.commits))
}

// pullHead gives the server a commit that only a pull request ref names.
func (f *proofForge) pullHead(n int) string {
	f.t.Helper()
	seed := filepath.Join(f.t.TempDir(), "pull")
	f.clone(seed)
	f.commit(seed, fmt.Sprint("pull", n))
	f.git(seed, "push", "-q", "origin", fmt.Sprintf("HEAD:refs/pull/%d/head", n))
	return f.git(seed, "rev-parse", "HEAD")
}

// shallow clones one commit deep, which needs an address Git does not take for local.
func (f *proofForge) shallow(dir string) {
	f.t.Helper()
	cmd := exec.Command("git", "-c", "url.file://"+f.path+"/.insteadOf="+forgeURL, "clone", "-q", "--depth=1", forgeURL+"repo.git", dir)
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "GIT_") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		f.t.Fatalf("shallow clone: %v\n%s", err, out)
	}
}

func (f *proofForge) clone(dir string) {
	f.t.Helper()
	must(f.t, os.MkdirAll(filepath.Dir(dir), 0700))
	f.git("", "clone", "-q", forgeURL+"repo.git", dir)
}

// settle dates the repository's configuration back, as if the clone were older than what
// the test did next. Reflog times are whole seconds.
func settle(t *testing.T, dir string) {
	t.Helper()
	at := time.Now().Add(-10 * time.Second)
	must(t, os.Chtimes(filepath.Join(dir, ".git", "config"), at, at))
}

// expiredDesk is a dead desk that is recognised and past its grace.
func expiredDesk(t *testing.T, s *Store) *Run {
	t.Helper()
	r := deadDesk(t, s)
	if ids, err := s.RecogniseEnded(); err != nil || len(ids) != 1 {
		t.Fatal(ids, err)
	}
	passGrace(t, s, r, HandoffGrace+time.Hour)
	return r
}

// Per entry, only a repository whose every commit is on a server and which is clean goes
// with a dead desk. "" wants it gone; anything else is part of the reported reason.
//
// regression: #5353
func TestScratchDeadDeskGit(t *testing.T) {
	forge := newProofForge(t)
	role := filepath.Join(t.TempDir(), "role") // a checkout outside the scratch root
	forge.clone(role)
	// imported checks out a commit only another repository on this machine had.
	imported := func(address func(src string) string) func(d string) {
		return func(d string) {
			src := filepath.Join(t.TempDir(), "src")
			forge.clone(src)
			forge.commit(src, "mine")
			forge.clone(d)
			settle(t, d)
			forge.git(d, "-c", "protocol.ext.allow=always", "fetch", "-q", address(src), "main")
			forge.git(d, "checkout", "-q", "--detach", "FETCH_HEAD")
			must(t, os.RemoveAll(src))
		}
	}
	for _, c := range []struct {
		name string
		make func(dir string)
		want string
	}{
		{"clean clone, with a tag on no branch", forge.clone, ""},
		{"clean clone with ignored output", func(d string) {
			forge.clone(d)
			must(t, os.WriteFile(filepath.Join(d, ".git/info/exclude"), []byte("out\n"), 0600))
			must(t, os.WriteFile(filepath.Join(d, "out"), []byte("built"), 0600))
		}, ""},
		{"ordinary file named HEAD", func(d string) { plantFiles(t, d, "HEAD") }, ""},
		{"pushed commit", func(d string) {
			forge.clone(d)
			forge.git(d, "checkout", "-q", "-b", "done")
			forge.commit(d, "done")
			settle(t, d)
			forge.git(d, "push", "-q", "origin", "HEAD:refs/heads/"+filepath.Base(d))
		}, ""},
		{"commit pushed before the remote's address last changed", func(d string) {
			forge.clone(d)
			forge.commit(d, "mine")
			forge.git(d, "push", "-q", "origin", "HEAD:refs/heads/"+filepath.Base(d))
			forge.git(d, "remote", "set-url", "origin", "https://other.example/repo.git")
			at := time.Now().Add(10 * time.Second)
			must(t, os.Chtimes(filepath.Join(d, ".git/config"), at, at))
		}, "not known to have come from a server"},
		{"pushed with -u, then a tracking branch and an unrelated setting", func(d string) {
			forge.clone(d)
			forge.git(d, "checkout", "-q", "-b", "done")
			forge.commit(d, "done")
			forge.git(d, "push", "-q", "-u", "origin", "HEAD:refs/heads/"+filepath.Base(d))
			forge.git(d, "checkout", "-q", "-b", "next", "--track", "origin/main")
			forge.git(d, "config", "user.name", "me")
		}, ""},
		{"the same with an address of its own for pushes", func(d string) {
			forge.clone(d)
			forge.git(d, "checkout", "-q", "-b", "done")
			forge.commit(d, "done")
			forge.git(d, "push", "-q", "-u", "origin", "HEAD:refs/heads/"+filepath.Base(d))
			forge.git(d, "config", "remote.origin.pushurl", "https://other.example/repo.git")
		}, "not known to have come from a server"},
		{"fetched under the server's name from a repository here", func(d string) {
			src := filepath.Join(t.TempDir(), "src")
			forge.clone(src)
			forge.commit(src, "mine")
			forge.clone(d)
			forge.git(d, "-c", "url."+src+".insteadOf="+forgeURL+"repo.git", "fetch", "-q", "origin")
			must(t, os.RemoveAll(src))
		}, "not known to have come from a server"},
		{"second remote fetched from here, then given the clone's own address", func(d string) {
			src := filepath.Join(t.TempDir(), "src")
			forge.clone(src)
			forge.commit(src, "mine")
			forge.clone(d)
			forge.git(d, "remote", "add", "second", src)
			forge.git(d, "fetch", "-q", "second")
			forge.git(d, "remote", "set-url", "second", forgeURL+"repo.git")
			forge.git(d, "fetch", "-q", "origin") // overwrites FETCH_HEAD
			must(t, os.RemoveAll(src))
		}, "commit "},
		{"local origin fetched, then its address changed, with an old configuration file", func(d string) {
			src := filepath.Join(t.TempDir(), "src")
			forge.clone(src)
			forge.git("", "clone", "-q", "--no-tags", "file://"+src, d) // no tag to hide behind, in no ref and no object
			forge.commit(src, "mine")
			forge.git(d, "fetch", "-q", "origin")
			forge.git(d, "remote", "set-url", "origin", forgeURL+"repo.git")
			settle(t, d)
			must(t, os.RemoveAll(src))
			must(t, os.Remove(filepath.Join(d, ".git/FETCH_HEAD")))
		}, "not known to have come from a server"},
		{"tag made and packed at once, reflog rewritten after it", func(d string) {
			forge.clone(d)
			forge.git(d, "tag", "-a", "-m", "my notes", "snap")
			forge.git(d, "gc", "-q")
		}, "refs/tags/snap is not known"},
		{"branch made and packed at once, reflog rewritten after it", func(d string) {
			forge.clone(d)
			forge.git(d, "update-ref", "refs/heads/keep", forge.git(d, "commit-tree", "HEAD^{tree}", "-p", "HEAD", "-m", fmt.Sprint("wip ", time.Now().UnixNano())))
			forge.git(d, "pack-refs", "--all")
			forge.git(d, "reflog", "expire", "--all")
		}, "not known to have come from a server"},
		{"shallow clone whose tip has a tag", func(d string) {
			forge.shallow(d)
			forge.git(d, "rev-parse", "refs/tags/tip^{tag}")
		}, ""},
		{"clone of a local checkout, with the server's annotated tag", func(d string) {
			forge.git("", "clone", "-q", role, d)
			forge.git(d, "rev-parse", "refs/tags/tip^{tag}")
		}, ""},
		{"annotated tag made in a local checkout, then cloned", func(d string) {
			src := filepath.Join(t.TempDir(), "src")
			forge.clone(src)
			forge.git(src, "tag", "-a", "-m", "my notes", "note")
			forge.git("", "clone", "-q", src, d)
		}, "refs/tags/note is not known"},
		{"unpushed commit", func(d string) { forge.clone(d); forge.commit(d, "mine") }, "not known to have come from a server"},
		{"unpushed commit on another branch", func(d string) {
			forge.clone(d)
			forge.git(d, "checkout", "-q", "-b", "mine")
			forge.commit(d, "mine")
			forge.git(d, "checkout", "-q", "main")
		}, "not known to have come from a server"},
		{"commit left on a detached head", func(d string) {
			forge.clone(d)
			forge.git(d, "checkout", "-q", "--detach")
			forge.commit(d, "mine")
			forge.git(d, "checkout", "-q", "main")
		}, "not known to have come from a server"},
		{"unpushed commit only a tag names", func(d string) {
			forge.clone(d)
			forge.git(d, "checkout", "-q", "--detach")
			forge.commit(d, "mine")
			forge.git(d, "tag", "mine")
			forge.git(d, "checkout", "-q", "main")
			must(t, os.RemoveAll(filepath.Join(d, ".git/logs")))
		}, "not known to have come from a server"},
		{"changed file", func(d string) {
			forge.clone(d)
			must(t, os.WriteFile(filepath.Join(d, "one"), []byte("two"), 0600))
		}, "uncommitted or untracked"},
		{"staged file", func(d string) {
			forge.clone(d)
			must(t, os.WriteFile(filepath.Join(d, "one"), []byte("two"), 0600))
			forge.git(d, "add", "one")
		}, "uncommitted or untracked"},
		{"untracked file", func(d string) {
			forge.clone(d)
			must(t, os.WriteFile(filepath.Join(d, "new"), []byte("new"), 0600))
		}, "uncommitted or untracked"},
		{"change hidden by an index mark", func(d string) {
			forge.clone(d)
			forge.git(d, "update-index", "--assume-unchanged", "one")
			must(t, os.WriteFile(filepath.Join(d, "one"), []byte("two"), 0600))
		}, "hides changes"},
		{"stash", func(d string) {
			forge.clone(d)
			must(t, os.WriteFile(filepath.Join(d, "one"), []byte("two"), 0600))
			forge.git(d, "stash", "-q")
		}, "it has a stash"},
		{"interrupted operation", func(d string) {
			forge.clone(d)
			must(t, os.WriteFile(filepath.Join(d, ".git/MERGE_HEAD"), []byte(forge.git(d, "rev-parse", "HEAD")), 0600))
		}, "in progress (MERGE_HEAD)"},
		{"submodule", func(d string) {
			forge.clone(d)
			forge.git(d, "update-index", "--add", "--cacheinfo", "160000,"+forge.git(d, "rev-parse", "HEAD")+",sub")
		}, "submodules"},
		{"bare repository", func(d string) { forge.git("", "clone", "-q", "--bare", forgeURL+"repo.git", d) }, "not known to have come from a server"},
		{"no remote", func(d string) { forge.git("", "init", "-q", d); forge.commit(d, "mine") }, "not known to have come from a server"},
		{"damaged repository", func(d string) { plantFiles(t, d, ".git/HEAD", "main.go") }, "could-not-check its Git data"},
		{"content filter", func(d string) {
			forge.clone(d)
			forge.git(d, "config", "filter.x.clean", "touch "+filepath.Join(d, "ran"))
		}, "content filter"},
		{"nested unpushed repository", func(d string) {
			forge.clone(filepath.Join(d, "a"))
			forge.clone(filepath.Join(d, "b", "c"))
			forge.commit(filepath.Join(d, "b", "c"), "mine")
		}, "not known to have come from a server"},
		{"review head known from FETCH_HEAD alone", func(d string) {
			forge.clone(d)
			forge.git(d, "fetch", "-q", "origin", "refs/tags/release-side")
			forge.git(d, "checkout", "-q", "FETCH_HEAD")
			head := forge.git(d, "rev-parse", "HEAD")
			must(t, os.WriteFile(filepath.Join(d, ".git/FETCH_HEAD"), []byte(head+"\t\t'refs/pull/7/head' of "+forgeURL+"repo\n"), 0600))
		}, ""},
		{"head fetched from a local path", imported(func(src string) string { return src }), "not known to have come from a server"},
		{"head fetched from a file address", imported(func(src string) string { return "file://" + src }), "not known to have come from a server"},
		{"head fetched through a program", imported(func(src string) string { return "ext::git-upload-pack " + src }), "not known to have come from a server"},
		{"commit a since-removed worktree made, checked out once", func(d string) {
			forge.clone(d)
			wt := filepath.Join(t.TempDir(), "wt")
			forge.git(d, "worktree", "add", "-q", "--detach", wt)
			forge.commit(wt, "mine")
			sha := forge.git(wt, "rev-parse", "HEAD")
			forge.git(d, "worktree", "remove", wt)
			forge.git(d, "checkout", "-q", sha)
			forge.git(d, "checkout", "-q", "main")
		}, "not known to have come from a server"},
		{"tag on a commit a since-removed worktree made", func(d string) {
			forge.clone(d)
			wt := filepath.Join(t.TempDir(), "wt")
			forge.git(d, "worktree", "add", "-q", "--detach", wt)
			forge.commit(wt, "mine")
			forge.git(wt, "tag", "keep-me")
			forge.git(d, "worktree", "remove", wt)
		}, "not known to have come from a server"},
		{"annotated tag made here on a server's commit", func(d string) {
			forge.clone(d)
			forge.git(d, "tag", "-a", "-m", "my notes", "note")
		}, "refs/tags/note is not known"},
		{"annotated tag on a commit no branch had", func(d string) {
			forge.clone(d)
			forge.git(d, "tag", "-a", "-m", "my notes", "snap", forge.git(d, "commit-tree", "HEAD^{tree}", "-p", "HEAD", "-m", fmt.Sprint("snapshot ", time.Now().UnixNano())))
		}, "refs/tags/snap is not known"},
		{"tag packed after the clone", func(d string) {
			forge.clone(d)
			forge.git(d, "tag", "mine", forge.git(d, "commit-tree", "HEAD^{tree}", "-p", "HEAD", "-m", fmt.Sprint("snapshot ", time.Now().UnixNano())))
			forge.git(d, "pack-refs", "--all")
		}, "not known to have come from a server"},
		{"the same, copied so that all its files are of one age", func(d string) {
			forge.clone(d)
			forge.git(d, "tag", "mine", forge.git(d, "commit-tree", "HEAD^{tree}", "-p", "HEAD", "-m", fmt.Sprint("snapshot ", time.Now().UnixNano())))
			forge.git(d, "pack-refs", "--all")
			at := time.Now().Add(time.Minute)
			must(t, filepath.WalkDir(d, func(p string, _ os.DirEntry, err error) error {
				if err != nil {
					return err
				}
				return os.Chtimes(p, at, at)
			}))
		}, "not known to have come from a server"},
		{"note", func(d string) { forge.clone(d); forge.git(d, "notes", "add", "-m", "evidence") }, "not known to have come from a server"},
		{"commit under a ref of another kind", func(d string) {
			forge.clone(d)
			forge.git(d, "update-ref", "refs/wip/x", forge.git(d, "commit-tree", "HEAD^{tree}", "-m", fmt.Sprint("wip ", time.Now().UnixNano())))
		}, "not known to have come from a server"},
		{"tracking ref made by hand", func(d string) {
			forge.clone(d)
			forge.git(d, "update-ref", "refs/remotes/origin/x", forge.git(d, "commit-tree", "HEAD^{tree}", "-m", fmt.Sprint("wip ", time.Now().UnixNano())))
		}, "not known to have come from a server"},
		{"clone of a local repository, its address changed to the server", func(d string) {
			src := filepath.Join(t.TempDir(), "src")
			forge.clone(src)
			forge.commit(src, "mine")
			forge.git("", "clone", "-q", "--no-tags", src, d)
			forge.git(d, "remote", "set-url", "origin", forgeURL+"repo.git")
			must(t, os.RemoveAll(src))
		}, "not known to have come from a server"},
		{"second remote on a local repository that is gone", func(d string) {
			src := filepath.Join(t.TempDir(), "src")
			forge.clone(src)
			forge.commit(src, "mine")
			forge.clone(d)
			forge.git(d, "remote", "add", "other", src)
			settle(t, d)
			forge.git(d, "fetch", "-q", "other")
			must(t, os.RemoveAll(src))
		}, "not known to have come from a server"},
		{"pull request heads fetched into branches, and a worktree of one", func(d string) {
			main := filepath.Join(d, "main")
			forge.clone(main)
			forge.pullHead(7)
			forge.pullHead(8)
			settle(t, main)
			forge.git(main, "fetch", "-q", "origin", "refs/pull/7/head:refs/heads/pr7")
			forge.git(main, "fetch", "-q", "origin", "refs/pull/8/head:refs/heads/pr8")
			forge.git(main, "worktree", "add", "-q", filepath.Join(d, "wt"), "pr7")
		}, ""},
		{"pull request head recorded by deskgit", func(d string) {
			forge.clone(d)
			sha := forge.pullHead(9)
			forge.git(d, "fetch", "-q", "--no-write-fetch-head", filepath.Join(forge.path, "repo.git"), "refs/pull/9/head:refs/heads/pr9")
			must(t, os.WriteFile(filepath.Join(d, ".git", FetchedFile), []byte(sha+"\t\t'refs/pull/9/head' of "+forgeURL+"repo.git\n"), 0600))
		}, ""},
		{"clone of a local checkout that has it from the server", func(d string) {
			forge.git("", "clone", "-q", "--shared", role, d)
		}, ""},
		{"unpushed commit in a clone of a local checkout", func(d string) {
			forge.git("", "clone", "-q", role, d)
			forge.commit(d, "mine")
		}, "not known to have come from a server"},
		{"unpushed commit pushed only to a local checkout", func(d string) {
			forge.git("", "clone", "-q", role, d)
			forge.git(d, "checkout", "-q", "-b", "mine")
			forge.commit(d, "mine")
			forge.git(d, "push", "-q", "origin", "HEAD:refs/heads/"+filepath.Base(d))
		}, "not known to have come from a server"},
		{"clean worktree of an outside checkout", func(d string) { forge.git(role, "worktree", "add", "-q", "--detach", d) }, ""},
		{"worktree of an outside checkout with a commit", func(d string) {
			forge.git(role, "worktree", "add", "-q", "--detach", d)
			forge.commit(d, "mine")
		}, "not known to have come from a server"},
		{"repository an outside worktree uses", func(d string) {
			forge.clone(d)
			forge.git(d, "worktree", "add", "-q", "--detach", filepath.Join(t.TempDir(), "wt"))
		}, "linked worktree outside this task"},
		{"repository with its own worktree", func(d string) {
			forge.clone(filepath.Join(d, "main"))
			forge.git(filepath.Join(d, "main"), "worktree", "add", "-q", "--detach", filepath.Join(d, "wt"))
		}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := scratchStore(t)
			quietSystem(s)
			r := expiredDesk(t, s)
			entry := "copy-" + strings.NewReplacer(" ", "-", ",", "").Replace(c.name)
			dir := filepath.Join(r.Work(), entry)
			c.make(dir)
			dry := rowOf(t, s, r, false)
			row := rowOf(t, s, r, true)
			if row.Action != "reclaim-work" || exists(t, filepath.Join(r.Work(), "build")) {
				t.Fatalf("ordinary work beside it kept: %+v", row)
			}
			if exists(t, filepath.Join(dir, "ran")) {
				t.Fatal("judging it ran a program from its configuration")
			}
			if exists(t, dir) != (c.want != "") {
				t.Fatalf("entry kept=%v, want kept=%v: %+v", exists(t, dir), c.want != "", row)
			}
			if c.want != "" && (len(row.Kept) != 1 || !strings.HasPrefix(row.Kept[0], entry+": ") || !strings.Contains(row.Kept[0], c.want)) {
				t.Fatalf("kept entry not named with its reason: %+v", row)
			}
			if !slices.Equal(dry.Kept, row.Kept) || dry.Action != row.Action {
				t.Fatalf("dry run disagrees: %+v %+v", dry, row)
			}
			// What is left holds only that entry, and the next row still names it.
			if c.want != "" {
				if row = rowOf(t, s, r, true); row.Action != "keep" || len(row.Kept) != 1 || !strings.Contains(row.Reason, "not proved pushed") {
					t.Fatalf("later sweep: %+v", row)
				}
			}
		})
	}
	if left := forge.git(role, "status", "--porcelain"); left != "" {
		t.Fatal("outside checkout touched", left)
	}
}

// The ruling on finished tasks is unchanged: a failed task past its grace loses its Git
// data, pushed or not.
//
// regression: #7286
func TestScratchFinishedGitRulingKept(t *testing.T) {
	forge := newProofForge(t)
	s := scratchStore(t)
	quietSystem(s)
	r := finishedOld(t, s, 1)
	forge.clone(filepath.Join(r.Work(), "copy"))
	forge.commit(filepath.Join(r.Work(), "copy"), "mine")
	if row := rowOf(t, s, r, true); row.Action != "reclaim-work" || exists(t, filepath.Join(r.Work(), "copy")) {
		t.Fatalf("row: %+v", row)
	}
}

// A work dir that is itself a repository is one unit: one untracked file keeps all of
// it, and once clean all of it goes.
//
// regression: #5353
func TestScratchDeadDeskRootRepo(t *testing.T) {
	forge := newProofForge(t)
	s := scratchStore(t)
	quietSystem(s)
	r := expiredDesk(t, s)
	forge.clone(filepath.Join(r.Work(), "tmp"))
	for _, name := range []string{".git", "one"} {
		must(t, os.Rename(filepath.Join(r.Work(), "tmp", name), filepath.Join(r.Work(), name)))
	}
	must(t, os.Remove(filepath.Join(r.Work(), "tmp")))
	row := rowOf(t, s, r, true) // "build" is untracked
	if row.Action != "keep" || len(row.Kept) != 1 || !exists(t, filepath.Join(r.Work(), "one")) {
		t.Fatalf("part of an unpushed repository taken: %+v", row)
	}
	must(t, os.Remove(filepath.Join(r.Work(), "build")))
	if row = rowOf(t, s, r, true); row.Action != "reclaim-work" || workWidth(t, r) != 0 {
		t.Fatalf("clean repository kept: %+v", row)
	}
}

// A repository that a kept one borrows objects from, or is a worktree of, stays with it.
//
// regression: #5353
func TestScratchDeadDeskGitDependence(t *testing.T) {
	forge := newProofForge(t)
	for _, kind := range []string{"borrowed objects", "linked worktree"} {
		t.Run(kind, func(t *testing.T) {
			s := scratchStore(t)
			quietSystem(s)
			r := expiredDesk(t, s)
			lender, user := filepath.Join(r.Work(), "lender"), filepath.Join(r.Work(), "user")
			forge.clone(lender)
			if kind == "linked worktree" {
				forge.git(lender, "worktree", "add", "-q", "--detach", user)
			} else {
				forge.git("", "clone", "-q", "--reference", lender, forgeURL+"repo.git", user)
			}
			must(t, os.WriteFile(filepath.Join(user, "new"), []byte("new"), 0600))
			row := rowOf(t, s, r, true)
			if !exists(t, lender) || !exists(t, user) || len(row.Kept) != 2 {
				t.Fatalf("lender taken from under a kept repository: %+v", row)
			}
			must(t, os.Remove(filepath.Join(user, "new")))
			if row = rowOf(t, s, r, true); exists(t, lender) || exists(t, user) {
				t.Fatalf("both clean, still kept: %+v", row)
			}
		})
	}
}

// Work added to a repository between the plan and its removal keeps the task, and a
// removal cut short is finished by the next sweep although what is left of the
// repository can no longer be judged.
//
// regression: #5353
func TestScratchDeadDeskGitRecheck(t *testing.T) {
	forge := newProofForge(t)
	s := scratchStore(t)
	quietSystem(s)
	r := expiredDesk(t, s)
	dir := filepath.Join(r.Work(), "copy")
	forge.clone(dir)
	looks := 0
	holders := s.sys.holders
	s.sys.holders = func(ctx context.Context) (cellstop.ScratchUse, error) {
		if looks++; looks == 2 { // asked again right before removal
			forge.commit(dir, "mine")
		}
		return holders(ctx)
	}
	if row := rowOf(t, s, r, true); row.Action != "keep" || len(row.Kept) != 1 || !exists(t, dir) {
		t.Fatalf("new commit not seen before removal: %+v", row)
	}
	s.sys.holders = holders
	settle(t, dir)
	forge.git(dir, "push", "-q", "origin", "HEAD:refs/heads/later")
	original := s.remove
	s.remove = func(target string, seen pins) error {
		if strings.Contains(target, "copy") {
			must(t, os.RemoveAll(filepath.Join(s.Path, target, ".git", "refs")))
			must(t, os.Remove(filepath.Join(s.Path, target, "one")))
			return os.ErrDeadlineExceeded
		}
		return original(target, seen)
	}
	if rep, err := s.Sweep(DefaultPolicy(), true); err == nil || !rep.Partial {
		t.Fatal("interrupted removal reported as clean", rep)
	}
	s.remove = original
	if row := rowOf(t, s, r, true); row.Action != "reclaim-work" || workWidth(t, r) != 0 {
		t.Fatalf("half-removed repository kept: %+v", row)
	}
}

// The report counts what goes with no proof: files outside any repository, and files a
// repository ignores.
//
// regression: #5353
func TestScratchDeadDeskCounts(t *testing.T) {
	forge := newProofForge(t)
	s := scratchStore(t)
	quietSystem(s)
	r := expiredDesk(t, s)
	plantFiles(t, r.Work(), "notes/a.md", "notes/b.md")
	dir := filepath.Join(r.Work(), "copy")
	forge.clone(dir)
	must(t, os.WriteFile(filepath.Join(dir, ".git/info/exclude"), []byte(".env\nout/\n"), 0600))
	plantFiles(t, dir, ".env", "out/x", "out/y")
	for _, apply := range []bool{false, true} {
		row := rowOf(t, s, r, apply)
		if row.LooseFiles != 3 || row.IgnoredFiles != 3 || !strings.Contains(row.Reason, "3 files outside any repository and 3 that a repository ignores") {
			t.Fatalf("apply=%v: %+v", apply, row)
		}
	}
}

// The first entry to go can be a repository: it goes under the name it was set aside with.
//
// regression: #5353
func TestScratchDeadDeskGitFirst(t *testing.T) {
	forge := newProofForge(t)
	s := scratchStore(t)
	quietSystem(s)
	r := expiredDesk(t, s)
	must(t, os.Remove(filepath.Join(r.Work(), "build"))) // ordinary entries go before repositories
	forge.clone(filepath.Join(r.Work(), "copy"))
	if row := rowOf(t, s, r, true); row.Action != "reclaim-work" || workWidth(t, r) != 0 {
		t.Fatalf("left behind: %+v", row)
	}
}

// A proved repository under a work dir its owner may not write is still reclaimed.
//
// regression: #5353
func TestScratchDeadDeskReadOnlyWork(t *testing.T) {
	forge := newProofForge(t)
	s := scratchStore(t)
	quietSystem(s)
	r := expiredDesk(t, s)
	forge.clone(filepath.Join(r.Work(), "copy"))
	must(t, os.Chmod(r.Work(), 0555))
	t.Cleanup(func() { _ = os.Chmod(r.Work(), 0700) })
	if row := rowOf(t, s, r, true); row.Action != "reclaim-work" || workWidth(t, r) != 0 {
		t.Fatalf("read-only work dir: %+v", row)
	}
}

func TestOnServer(t *testing.T) {
	const ssh = "ssh" + "://"
	scp := func(host string) string { return host + ":" + "o/r" }
	for address, want := range map[string]bool{
		"https://forge.example/o/r.git": true, ssh + "forge.example:22/o/r": true, "git@" + scp("forge.example"): true, scp("forge.example"): true,
		"https://[2001:db8::1]/r": true, "/a/b": false, "../b": false, "file:///a": false, "file://host/a": false, "ext::sh -c x": false,
		"ext::https://forge.example/r": false, "fd::3": false, "https:///r": false, "http://localhost/r": false, ssh + "127.0.0.1/r": false,
		"http://[::ffff:127.0.0.1]/r": false, "http://[::ffff:0.0.0.0]/r": false, "http://0/r": false, "http://2130706433/r": false, "http://0x7f.1/r": false, scp("127.1"): false,
		"http://forge.localhost/r": false, "git://x.y.LocalHost.:9418/r": false, scp("forge.localhost"): false, "http://localhost./r": false,
		"http://localhost6/r": false, "http://localhost6.localdomain6/r": false, "http://ip6-localhost/r": false, "http://ip6-loopback/r": false,
		"http://[::1%25lo]/r": false, "http://127。0。0。1/r": false,
		"https://notlocalhost/r": true, "https://localhosts.example/r": true, "https://forge.localhost.example/r": true,
		"https://192.0.2.7/r": true, "https://10forge.example/r": true,
		scp("localhost"): false, "http://[::1]/r": false, "c:/r": false, "./" + scp("a"): false, ".": false, "": false,
	} {
		if got := onServer(address); got != want {
			t.Errorf("onServer(%q) = %v", address, got)
		}
	}
}

// The machine's own name and addresses are not a server's either.
//
// regression: #5353
func TestOnServerOwnNames(t *testing.T) {
	name, err := os.Hostname()
	must(t, err)
	short, _, _ := strings.Cut(name, ".")
	hosts := []string{name, strings.ToUpper(name) + ".", short, short + ".local"}
	all, err := net.InterfaceAddrs()
	must(t, err)
	for _, a := range all {
		ip, _, err := net.ParseCIDR(a.String())
		must(t, err)
		hosts = append(hosts, ip.String())
	}
	for _, host := range hosts {
		if strings.Contains(host, ":") {
			host = "[" + host + "]"
		}
		if onServer("https://" + host + "/r") {
			t.Error("a name of this machine passed for a server's")
		}
	}
}

// askForge answers as the server under forgeURL would, without a network.
func askForge(t *testing.T, s *Store, f *proofForge) *[]string {
	t.Helper()
	var asked []string
	s.AskServers(func(string) error { return nil })
	s.servers.list = func(_ context.Context, address string) ([]byte, error) {
		asked = append(asked, address)
		repo, ok := strings.CutPrefix(address, forgeURL)
		if !ok {
			return nil, errors.New("unreachable")
		}
		return exec.Command("git", "ls-remote", filepath.Join(f.path, repo)).Output()
	}
	return &asked
}

// Clones without any record, as from before this version, are kept by a sweep, which never
// asks a server. When a person has it ask, exactly what the server names goes, bare
// clones included; what it lacks, what is dirty and what cannot be asked about stays.
//
// regression: #5353
func TestScratchAskServers(t *testing.T) {
	forge := newProofForge(t)
	s := scratchStore(t)
	quietSystem(s)
	r := expiredDesk(t, s)
	at := func(name string) string { return filepath.Join(r.Work(), name) }
	forget := func(dir string) { // nothing local shows where its commits came from
		_ = os.RemoveAll(filepath.Join(dir, "logs"))
		_ = os.Remove(filepath.Join(dir, "FETCH_HEAD"))
		forge.git(dir, "pack-refs", "--all")
	}
	for _, name := range []string{"saved", "unsaved", "dirty", "stashed", "tagged", "offline"} {
		forge.clone(at(name))
	}
	forge.commit(at("unsaved"), "mine")
	forge.git(at("tagged"), "tag", "-a", "-m", "my notes", "note")
	must(t, os.WriteFile(filepath.Join(at("stashed"), "one"), []byte("two"), 0600))
	forge.git(at("stashed"), "stash", "-q")
	forge.git(at("offline"), "remote", "set-url", "origin", "https://user:secret@gone.example/repo.git")
	pull := forge.pullHead(7)
	forge.git(at("saved"), "fetch", "-q", filepath.Join(forge.path, "repo.git"), "refs/pull/7/head:refs/heads/pr7")
	for _, name := range []string{"saved", "unsaved", "dirty", "stashed", "tagged", "offline"} {
		forget(filepath.Join(at(name), ".git"))
	}
	must(t, os.WriteFile(filepath.Join(at("dirty"), "new"), []byte("new"), 0600))
	forge.git("", "clone", "-q", "--bare", forgeURL+"repo.git", at("bare.git"))
	forge.git("", "clone", "-q", "--mirror", forgeURL+"repo.git", at("mirror.git"))
	// A server may show refs it keeps for itself; only branches, tags and pull request
	// heads are taken for saved.
	forge.clone(at("internal"))
	forge.commit(at("internal"), "mine")
	forge.git(at("internal"), "push", "-q", "origin", "HEAD:refs/keep/x")
	forget(filepath.Join(at("internal"), ".git"))

	quiet := rowOf(t, s, r, false)
	if len(quiet.Kept) != 9 || pull == "" || strings.Contains(strings.Join(quiet.Kept, " "), "asked") {
		t.Fatalf("an ordinary sweep cleared a clone without a record: %+v", quiet)
	}
	asked := askForge(t, s, forge)
	for _, apply := range []bool{false, true} {
		*asked = nil
		s.servers.answers, s.servers.asked = map[string]serverAnswer{}, nil
		rep := sweep(t, s, DefaultPolicy(), apply)
		row := rowsByID(rep)[r.Record.ID]
		if len(*asked) != 2 || len(rep.Asked) != 2 {
			t.Fatalf("each server is asked once: %v %+v", *asked, rep.Asked)
		}
		b, err := json.Marshal(rep)
		must(t, err)
		if strings.Contains(string(b), "secret") {
			t.Fatalf("a credential in the report: %s", b)
		}
		if want := []string{"build", "bare.git", "mirror.git", "saved"}; len(row.Removes) != len(want) {
			t.Fatalf("apply=%v removes %v, want %v", apply, row.Removes, want)
		}
		for name, why := range map[string]string{"unsaved": "asked and does not show it", "internal": "asked and does not show it", "tagged": "refs/tags/note", "dirty": "uncommitted", "stashed": "stash", "offline": "could not be asked: unreachable"} {
			if !slices.ContainsFunc(row.Kept, func(k string) bool { return strings.HasPrefix(k, name+": ") && strings.Contains(k, why) }) {
				t.Fatalf("apply=%v %s not kept for %q: %q", apply, name, why, row.Kept)
			}
			if !exists(t, at(name)) {
				t.Fatal("deleted", name)
			}
		}
		for _, name := range []string{"bare.git", "mirror.git", "saved"} {
			if exists(t, at(name)) == apply {
				t.Fatalf("apply=%v exists(%s)=%v", apply, name, !apply)
			}
		}
	}
}

// An answer that names no ref is no answer: a web page reads like an empty repository.
//
// regression: #5353
func TestScratchAskWebPage(t *testing.T) {
	for _, page := range []string{"", "<html>please\tsign in</html>\n"} {
		a := serverAsker{answers: map[string]serverAnswer{}, tell: func(string) error { return nil }, list: func(context.Context, string) ([]byte, error) { return []byte(page), nil }}
		if _, err := a.has(t.Context(), forgeURL+"repo.git"); err == nil || len(a.asked) != 1 || a.asked[0].Error == "" {
			t.Fatalf("%q passed for a server's answer: %v %+v", page, err, a.asked)
		}
	}
}

// The user's own ssh command is used, and none when there is none.
//
// regression: #5353
func TestScratchUserSSH(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	if got := userSSH(t.Context()); got != "ssh" {
		t.Fatal(got)
	}
	must(t, os.WriteFile(filepath.Join(home, ".gitconfig"), []byte("[core]\n\tsshCommand = ssh -i /keys/mine\n"), 0600))
	if got := userSSH(t.Context()); got != "ssh -i /keys/mine" {
		t.Fatal(got)
	}
}

// The question to a server runs outside any repository, may not prompt, and refuses an
// address that is not a server's, also when the user's configuration makes it one.
//
// regression: #5353
func TestScratchListServer(t *testing.T) {
	src := filepath.Join(t.TempDir(), "src")
	sourceGit(t, t.TempDir(), "init", "-q", src)
	a := serverAsker{list: listServer, tell: func(string) error { return nil }, answers: map[string]serverAnswer{}}
	for _, address := range []string{src, "file://" + src, "ext::sh -c true"} {
		if _, err := a.has(t.Context(), address); err == nil {
			t.Fatalf("%q was asked", address)
		}
	}
	home := t.TempDir()
	must(t, os.WriteFile(filepath.Join(home, ".gitconfig"), []byte("[url \""+src+"\"]\n\tinsteadOf = https://forge.example/repo\n"), 0600))
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	if _, err := listServer(t.Context(), "https://forge.example/repo"); err == nil {
		t.Fatal("a server's address led to a local path and was answered")
	}
	if !redirects(t.Context(), configEnv(os.Environ())) {
		t.Fatal("the user's rewrite to a local path was not noticed")
	}
	scpForm := "forge.example" + ":" + "o/r"
	for address, want := range map[string]string{
		"https://user:secret@forge.example/r?token=x": "https://forge.example/r",
		"git@" + scpForm:                                         scpForm,
		"/srv/git@" + scpForm:                                    "malformed address",
		"https://bob:12/SECRET@forge.example/r":                  "https: malformed address",
		"bob:12/SECRET@forge.example":                            "malformed address",
		"git@" + scpForm + "\x1b[2K\r[scratch] asking\u009b\x7f": scpForm + `\x1b[2K\r[scratch] asking\u009b\x7f`,
	} {
		if got := shownAddress(address); got != want {
			t.Errorf("shownAddress(%q) = %q", address, got)
		}
	}
}

// A rule of the user's that sends a server's address to this machine is not followed: a
// server here does not speak for the one that was named. Nothing connects, and the clone stays
// with that reason. One that leads to another server is followed, and said before it is
// asked.
//
// regression: #5353
func TestScratchAskRedirected(t *testing.T) {
	here, err := net.Listen("tcp", "127.0.0.1:0")
	must(t, err)
	t.Cleanup(func() { _ = here.Close() })
	reached := make(chan struct{}, 1)
	go func() {
		if c, err := here.Accept(); err == nil {
			_ = c.Close()
			reached <- struct{}{}
		}
	}()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, ".gitconfig"))
	rule := func(to string) {
		must(t, os.WriteFile(filepath.Join(home, ".gitconfig"), []byte("[url \""+to+"\"]\n\tinsteadOf = "+forgeURL+"\n"), 0600))
	}
	rule("git://" + here.Addr().String() + "/")

	forge := newProofForge(t)
	s := scratchStore(t)
	quietSystem(s)
	r := expiredDesk(t, s)
	forge.git("", "clone", "-q", "--bare", forgeURL+"repo.git", filepath.Join(r.Work(), "copy")) // no record clears it
	var told []string
	s.AskServers(func(address string) error { told = append(told, address); return nil })
	row := rowOf(t, s, r, true)
	if len(row.Kept) != 1 || !strings.Contains(row.Kept[0], "sends its address to this machine") || len(told) != 0 {
		t.Fatalf("told %q, kept %q", told, row.Kept)
	}
	select {
	case <-reached:
		t.Fatal("the server on this machine was contacted")
	default:
	}

	// Programs send every name below localhost here without a lookup.
	_, port, _ := net.SplitHostPort(here.Addr().String())
	rule("http://forge.localhost:" + port + "/")
	s.AskServers(func(address string) error { told = append(told, address); return nil })
	if row = rowOf(t, s, r, true); len(row.Kept) != 1 || len(told) != 0 {
		t.Fatalf("told %q, kept %q", told, row.Kept)
	}

	// A password with a slash in it is neither shown nor sent anywhere.
	for address, why := range map[string]string{
		"https://bob:12/SECRET@forge.example/r": "its address is malformed", // not even given to Git
		forgeURL + "repo.git":                   "to a malformed one",
	} {
		rule("https://bob:12/SECRET@mirror.example/")
		a := serverAsker{answers: map[string]serverAnswer{}, tell: func(string) error { t.Error("said that it asks"); return nil },
			list: func(context.Context, string) ([]byte, error) { t.Error("asked"); return nil, nil }}
		_, err := a.has(t.Context(), address)
		if err == nil || !strings.Contains(err.Error(), why) || strings.Contains(fmt.Sprint(err, a.asked), "SECRET") {
			t.Errorf("%v %+v", err, a.asked)
		}
	}

	rule("https://mirror.example/")
	s.AskServers(func(address string) error { told = append(told, address); return nil })
	s.servers.list = func(context.Context, string) ([]byte, error) {
		if want := []string{`"` + forgeURL + `repo.git", which your Git configuration sends to "https://mirror.example/repo.git"`}; !slices.Equal(told, want) {
			t.Errorf("before the contact it said %q, want %q", told, want)
		}
		return nil, errors.New("unreachable")
	}
	rowOf(t, s, r, true)
	if len(told) != 1 {
		t.Fatalf("said %q", told)
	}
}

// A work dir that is itself a bare repository goes when it is proved, and a removal that
// was cut short leaves no repository behind that could not be judged.
//
// regression: #5353
func TestScratchBareRoot(t *testing.T) {
	forge := newProofForge(t)
	s := scratchStore(t)
	quietSystem(s)
	r := expiredDesk(t, s)
	must(t, os.RemoveAll(r.Work()))
	forge.git("", "clone", "-q", "--bare", forgeURL+"repo.git", r.Work())
	if row := rowOf(t, s, r, true); row.Action != "keep" || len(row.Kept) != 1 {
		t.Fatalf("row: %+v", row)
	}
	askForge(t, s, forge)
	original := s.remove
	s.remove = func(string, pins) error { return os.ErrDeadlineExceeded }
	if _, err := s.Sweep(DefaultPolicy(), true); err == nil {
		t.Fatal("not cut short")
	}
	s.remove = original
	if row := rowOf(t, s, r, true); row.Action != "reclaim-work" || workWidth(t, r) != 0 {
		t.Fatalf("row: %+v", row)
	}
}
