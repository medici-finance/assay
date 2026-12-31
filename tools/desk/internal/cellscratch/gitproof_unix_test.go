//go:build darwin || linux

package cellscratch

import (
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
	t    *testing.T
	path string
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
	f.git(dir, "commit", "-q", "-m", name)
}

func (f *proofForge) clone(dir string) {
	f.t.Helper()
	must(f.t, os.MkdirAll(filepath.Dir(dir), 0700))
	f.git("", "clone", "-q", forgeURL+"repo.git", dir)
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
			forge.git(d, "push", "-q", "origin", "HEAD:refs/heads/"+filepath.Base(d))
		}, ""},
		{"unpushed commit", func(d string) { forge.clone(d); forge.commit(d, "mine") }, "is on no remote-tracking ref"},
		{"unpushed commit on another branch", func(d string) {
			forge.clone(d)
			forge.git(d, "checkout", "-q", "-b", "mine")
			forge.commit(d, "mine")
			forge.git(d, "checkout", "-q", "main")
		}, "is on no remote-tracking ref"},
		{"commit left on a detached head", func(d string) {
			forge.clone(d)
			forge.git(d, "checkout", "-q", "--detach")
			forge.commit(d, "mine")
			forge.git(d, "checkout", "-q", "main")
		}, "is on no remote-tracking ref"},
		{"unpushed commit only a tag names", func(d string) {
			forge.clone(d)
			forge.git(d, "checkout", "-q", "--detach")
			forge.commit(d, "mine")
			forge.git(d, "tag", "mine")
			forge.git(d, "checkout", "-q", "main")
			must(t, os.RemoveAll(filepath.Join(d, ".git/logs")))
		}, "is on no remote-tracking ref"},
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
		}, "stash"},
		{"interrupted operation", func(d string) {
			forge.clone(d)
			must(t, os.WriteFile(filepath.Join(d, ".git/MERGE_HEAD"), []byte(forge.git(d, "rev-parse", "HEAD")), 0600))
		}, "in progress (MERGE_HEAD)"},
		{"submodule", func(d string) {
			forge.clone(d)
			forge.git(d, "update-index", "--add", "--cacheinfo", "160000,"+forge.git(d, "rev-parse", "HEAD")+",sub")
		}, "submodules"},
		{"bare repository", func(d string) { forge.git("", "clone", "-q", "--bare", forgeURL+"repo.git", d) }, "bare repository"},
		{"no remote", func(d string) { forge.git("", "init", "-q", d); forge.commit(d, "mine") }, "is on no remote-tracking ref"},
		{"damaged repository", func(d string) { plantFiles(t, d, ".git/HEAD", "main.go") }, "could-not-check its Git data"},
		{"content filter", func(d string) {
			forge.clone(d)
			forge.git(d, "config", "filter.x.clean", "touch "+filepath.Join(d, "ran"))
		}, "content filter"},
		{"nested unpushed repository", func(d string) {
			forge.clone(filepath.Join(d, "a"))
			forge.clone(filepath.Join(d, "b", "c"))
			forge.commit(filepath.Join(d, "b", "c"), "mine")
		}, "is on no remote-tracking ref"},
		{"review head known from FETCH_HEAD alone", func(d string) {
			forge.clone(d)
			forge.git(d, "fetch", "-q", "origin", "refs/tags/release-side")
			forge.git(d, "checkout", "-q", "FETCH_HEAD")
			head := forge.git(d, "rev-parse", "HEAD")
			must(t, os.WriteFile(filepath.Join(d, ".git/FETCH_HEAD"), []byte(head+"\t\t'refs/pull/7/head' of "+forgeURL+"repo\n"), 0600))
		}, ""},
		{"head fetched from a local path", func(d string) {
			forge.clone(d)
			forge.git(d, "fetch", "-q", "origin", "refs/tags/release-side")
			forge.git(d, "checkout", "-q", "FETCH_HEAD")
			head := forge.git(d, "rev-parse", "HEAD")
			must(t, os.WriteFile(filepath.Join(d, ".git/FETCH_HEAD"), []byte(head+"\t\t'side' of /some/where\n"), 0600))
		}, "is on no remote-tracking ref"},
		{"clone of a local checkout that has it from the server", func(d string) {
			forge.git("", "clone", "-q", "--shared", role, d)
		}, ""},
		{"unpushed commit in a clone of a local checkout", func(d string) {
			forge.git("", "clone", "-q", role, d)
			forge.commit(d, "mine")
		}, "is on no remote-tracking ref"},
		{"unpushed commit pushed only to a local checkout", func(d string) {
			forge.git("", "clone", "-q", role, d)
			forge.git(d, "checkout", "-q", "-b", "mine")
			forge.commit(d, "mine")
			forge.git(d, "push", "-q", "origin", "HEAD:refs/heads/"+filepath.Base(d))
		}, "is on no remote-tracking ref"},
		{"clean worktree of an outside checkout", func(d string) { forge.git(role, "worktree", "add", "-q", "--detach", d) }, ""},
		{"worktree of an outside checkout with a commit", func(d string) {
			forge.git(role, "worktree", "add", "-q", "--detach", d)
			forge.commit(d, "mine")
		}, "is on no remote-tracking ref"},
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
