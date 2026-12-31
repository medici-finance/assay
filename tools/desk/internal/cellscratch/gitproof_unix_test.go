//go:build darwin || linux

package cellscratch

import (
	"fmt"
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
	f.git("", "clone", "-q", "--bare", seed, filepath.Join(f.path, "repo.git"))
	return f
}

func (f *proofForge) git(dir string, args ...string) string {
	f.t.Helper()
	all := []string{"-c", "url." + f.path + "/.insteadOf=" + forgeURL, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}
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
			forge.git(d, "config", "branch.main.note", "x")
			at := time.Now().Add(10 * time.Second)
			must(t, os.Chtimes(filepath.Join(d, ".git/config"), at, at))
		}, "not known to have come from a server"},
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
		{"bare repository", func(d string) { forge.git("", "clone", "-q", "--bare", forgeURL+"repo.git", d) }, "bare repository"},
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
			forge.git("", "clone", "-q", src, d)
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
	s.sys.holders = func() (cellstop.ScratchUse, error) {
		if looks++; looks == 2 { // asked again right before removal
			forge.commit(dir, "mine")
		}
		return holders()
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
		scp("localhost"): false, "http://[::1]/r": false, "c:/r": false, "./" + scp("a"): false, ".": false, "": false,
	} {
		if got := onServer(address); got != want {
			t.Errorf("onServer(%q) = %v", address, got)
		}
	}
}
