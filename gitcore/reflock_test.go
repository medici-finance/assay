package gitcore

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/medici-finance/assay/gitcore/gittest"
)

// reflock_test.go — refs are removed and written under git's own locks (#10457). Where a test
// needs a concurrent git, it runs one at a fixed point (packedRefsRead) or plays one by holding
// a lock; only TestRefRemovalUnderPackRefsLoop depends on timing.

const (
	stalePruned = "refs/remotes/origin/gone"
	staleStaged = stageNamespace + "00/0/refs/heads/x"
	staleLocal  = "refs/heads/gone"
)

// removals are the three ways gitcore removes a ref. Each removes ref from work.
var removals = []struct {
	name, ref string
	remove    func(repo *Repo, origin string) error
}{
	{"prune", stalePruned, func(repo *Repo, origin string) error {
		return repo.Fetch(FetchOpts{URL: origin, Prune: true, RefSpecs: []string{trackingSpec}})
	}},
	{"staged", staleStaged, func(repo *Repo, _ string) error { return repo.dropStage(stageNamespace+"00/", func(string) {}) }},
	{"DeleteLocalRef", staleLocal, func(repo *Repo, _ string) error { return repo.DeleteLocalRef(staleLocal) }},
}

func shortLockWaits(t *testing.T) {
	t.Helper()
	packed, ref := packedRefsLockWait, refLockWait
	packedRefsLockWait, refLockWait = 30*time.Millisecond, 30*time.Millisecond
	t.Cleanup(func() { packedRefsLockWait, refLockWait = packed, ref })
}

func onPackedRefsRead(t *testing.T, f func()) {
	t.Helper()
	packedRefsRead = f
	t.Cleanup(func() { packedRefsRead = func() {} })
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readTestFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func hasRef(f *gittest.Fixture, name string) bool {
	_, err := f.Git("rev-parse", "--verify", "-q", name)
	return err == nil
}

// packedWithStaleRef is a clone with ref packed.
func packedWithStaleRef(t *testing.T, ref string) (origin, work *gittest.Fixture) {
	t.Helper()
	origin = gittest.NewFixture(t)
	work = cloneFixture(t, origin.Dir)
	mustFixtureGit(t, work, "update-ref", "--create-reflog", ref, "HEAD")
	mustFixtureGit(t, work, "pack-refs", "--all")
	return origin, work
}

// noLockLeft checks that no lock and no unfinished copy is left, and that git can use the refs.
func noLockLeft(t *testing.T, f *gittest.Fixture) {
	t.Helper()
	dir := filepath.Join(f.Dir, ".git")
	_ = filepath.WalkDir(dir, func(path string, _ os.DirEntry, err error) error {
		if err == nil && (strings.HasSuffix(path, ".lock") || strings.HasPrefix(filepath.Base(path), "packed-refs.")) {
			t.Errorf("left behind: %s", path)
		}
		return nil
	})
	mustFixtureGit(t, f, "pack-refs", "--all")
	if out, err := f.Git("fsck", "--strict"); err != nil || strings.Contains(out, "error") {
		t.Errorf("git fsck: %v: %s", err, out)
	}
	if out := mustFixtureGit(t, f, "for-each-ref", stageNamespace); out != "" {
		t.Errorf("staged refs left: %s", out)
	}
}

// While another process holds packed-refs.lock, packed-refs is not changed, the lock stays, the
// ref and its reflog stay, and the failure is reported.
func TestRefRemovalKeepsHeldPackedRefsLock(t *testing.T) {
	for _, tc := range removals {
		for _, loose := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/loose=%v", tc.name, loose), func(t *testing.T) {
				if loose && tc.ref == staleStaged {
					t.Skip("a loose staged ref needs no packed-refs.lock")
				}
				shortLockWaits(t)
				origin, work := packedWithStaleRef(t, tc.ref)
				if loose {
					mustFixtureGit(t, work, "commit", "-q", "--allow-empty", "-m", "newer")
					mustFixtureGit(t, work, "update-ref", tc.ref, "HEAD")
				}
				packed := filepath.Join(work.Dir, ".git", "packed-refs")
				before, value := readTestFile(t, packed), mustFixtureGit(t, work, "rev-parse", tc.ref)
				writeTestFile(t, packed+".lock", "theirs")

				err := tc.remove(openFixture(t, work), origin.Dir)
				if err == nil || !strings.Contains(err.Error(), "packed-refs.lock") {
					t.Errorf("removal with packed-refs.lock held = %v, want an error that names the lock", err)
				}
				if tc.name == "prune" && !errors.Is(err, ErrRefsNotUpdated) {
					t.Errorf("prune = %v, want ErrRefsNotUpdated", err)
				}
				if got := readTestFile(t, packed); got != before {
					t.Errorf("packed-refs changed under somebody else's lock:\n%s\nwas:\n%s", got, before)
				}
				if got, err := os.ReadFile(packed + ".lock"); err != nil || string(got) != "theirs" {
					t.Errorf("the lock of the other process: %q, %v", got, err)
				}
				if got, err := work.Git("rev-parse", tc.ref); err != nil || got != value {
					t.Errorf("%s = %q, %v; want it kept at %s", tc.ref, got, err, value)
				}
				if _, err := os.Stat(filepath.Join(work.Dir, ".git", "logs", filepath.FromSlash(tc.ref))); err != nil {
					t.Errorf("the reflog of a ref that was not removed: %v", err)
				}

				// The next run, with the lock gone, removes it.
				if err := os.Remove(packed + ".lock"); err != nil {
					t.Fatal(err)
				}
				if err := tc.remove(openFixture(t, work), origin.Dir); err != nil || hasRef(work, tc.ref) {
					t.Errorf("removal after the lock was released: %v, ref left: %v", err, hasRef(work, tc.ref))
				}
				noLockLeft(t, work)
			})
		}
	}
}

// A branch that git packs between the read and the write of packed-refs is not lost, from the
// main checkout and from a linked worktree.
func TestBranchPackedDuringRefRemovalSurvives(t *testing.T) {
	for _, tc := range removals {
		for _, linked := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/linked=%v", tc.name, linked), func(t *testing.T) {
				origin, work := packedWithStaleRef(t, tc.ref)
				dir := work.Dir
				if linked {
					dir = filepath.Join(t.TempDir(), "wt")
					mustFixtureGit(t, work, "worktree", "add", "-q", "--detach", dir, "HEAD")
				}
				repo, err := Open(dir)
				if err != nil {
					t.Fatal(err)
				}
				ran := false
				onPackedRefsRead(t, func() {
					if ran {
						return
					}
					ran = true
					mustFixtureGit(t, work, "branch", "fresh")
					// It either packs the branch or finds the lock held.
					_, _ = work.Git("-c", "core.packedRefsTimeout=0", "pack-refs", "--all")
				})
				if err := tc.remove(repo, origin.Dir); err != nil {
					t.Fatal(err)
				}
				if !ran {
					t.Fatal("the concurrent pack-refs did not run")
				}
				if !hasRef(work, "refs/heads/fresh") {
					t.Error("refs/heads/fresh is lost")
				}
				if hasRef(work, tc.ref) {
					t.Errorf("%s is still there", tc.ref)
				}
				noLockLeft(t, work)
				if !hasRef(work, "refs/heads/fresh") || hasRef(work, tc.ref) {
					t.Error("the refs changed when git packed them afterwards")
				}
			})
		}
	}
}

// The other order: git holds the lock and is about to write a packed-refs that has a new branch
// and still has the ref. The removal waits and works on git's result. For the staging namespace
// the ref is not in packed-refs yet when the removal starts.
func TestRefRemovalWaitsForPackInProgress(t *testing.T) {
	for _, tc := range removals {
		t.Run(tc.name, func(t *testing.T) {
			origin := gittest.NewFixture(t)
			work := cloneFixture(t, origin.Dir)
			mustFixtureGit(t, work, "pack-refs", "--all")
			mustFixtureGit(t, work, "update-ref", tc.ref, "HEAD")
			packed := filepath.Join(work.Dir, ".git", "packed-refs")
			writeTestFile(t, packed+".lock", "")
			head := mustFixtureGit(t, work, "rev-parse", "HEAD")
			_, refs, _ := strings.Cut(readTestFile(t, packed), "\n") // no header: the refs are not sorted
			next := refs + head + " refs/heads/fresh\n" + head + " " + tc.ref + "\n"
			repo := openFixture(t, work)

			done := make(chan error, 1)
			go func() { done <- tc.remove(repo, origin.Dir) }()
			select {
			case err := <-done:
				t.Fatalf("the removal did not wait for packed-refs.lock (%v)", err)
			case <-time.After(300 * time.Millisecond):
			}
			writeTestFile(t, packed+".new", next)
			if err := errors.Join(os.Rename(packed+".new", packed), os.Remove(packed+".lock")); err != nil {
				t.Fatal(err)
			}
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			if !hasRef(work, "refs/heads/fresh") || hasRef(work, tc.ref) {
				t.Errorf("fresh kept: %v, %s left: %v", hasRef(work, "refs/heads/fresh"), tc.ref, hasRef(work, tc.ref))
			}
			noLockLeft(t, work)
		})
	}
}

// A ref that got another value after the decision to remove it is kept and reported, and the
// others of the same call are removed.
func TestRefRemovalKeepsUpdatedRef(t *testing.T) {
	for _, state := range []string{"loose", "packed", "symbolic"} {
		t.Run(state, func(t *testing.T) {
			_, work := packedWithStaleRef(t, stalePruned)
			mustFixtureGit(t, work, "update-ref", stalePruned+"-2", "HEAD")
			decided := plumbing.NewHash(mustFixtureGit(t, work, "rev-parse", "HEAD"))
			mustFixtureGit(t, work, "commit", "-q", "--allow-empty", "-m", "newer")
			switch state {
			case "symbolic":
				mustFixtureGit(t, work, "symbolic-ref", stalePruned, "refs/remotes/origin/main")
			default:
				mustFixtureGit(t, work, "update-ref", stalePruned, "HEAD")
			}
			if state == "packed" {
				mustFixtureGit(t, work, "pack-refs", "--all")
			}
			want := mustFixtureGit(t, work, "rev-parse", stalePruned)

			got := openFixture(t, work).removeRefs([]refRemoval{{stalePruned, &decided}, {stalePruned + "-2", &decided}}, "")
			if got[0].removed || got[0].err == nil || !got[1].removed || got[1].err != nil {
				t.Errorf("outcomes = %+v, want the first refused and the second removed", got)
			}
			if now, err := work.Git("rev-parse", stalePruned); err != nil || now != want {
				t.Errorf("%s = %q, %v; want %s", stalePruned, now, err, want)
			}
			if hasRef(work, stalePruned+"-2") {
				t.Errorf("%s-2 is still there", stalePruned)
			}
			noLockLeft(t, work)
		})
	}
}

// All refs of one fetch go in one rewrite of packed-refs, a packed staged ref with them.
func TestFetchPrunesInOneRewrite(t *testing.T) {
	origin := gittest.NewFixture(t)
	work := cloneFixture(t, origin.Dir)
	var in strings.Builder
	head := mustFixtureGit(t, work, "rev-parse", "HEAD")
	for i := range 60 {
		fmt.Fprintf(&in, "%s refs/remotes/origin/old/%d\n", head, i)
	}
	fmt.Fprintf(&in, "%s refs/heads/keep\n", head)
	packed := filepath.Join(work.Dir, ".git", "packed-refs")
	writeTestFile(t, packed, in.String())
	mustFixtureGit(t, work, "pack-refs", "--all")
	reads := 0
	onPackedRefsRead(t, func() { reads++ })

	if err := openFixture(t, work).Fetch(FetchOpts{URL: origin.Dir, Prune: true, RefSpecs: []string{trackingSpec}}); err != nil {
		t.Fatal(err)
	}
	if reads != 1 {
		t.Errorf("packed-refs was rewritten %d times, want once", reads)
	}
	if left := mustFixtureGit(t, work, "for-each-ref", "refs/remotes/origin/old/"); left != "" {
		t.Errorf("stale refs left:\n%s", left)
	}
	if !hasRef(work, "refs/heads/keep") {
		t.Error("refs/heads/keep is lost")
	}
	noLockLeft(t, work)

	mustFixtureGit(t, work, "update-ref", stalePruned, "HEAD")
	mustFixtureGit(t, work, "update-ref", staleStaged, "HEAD")
	mustFixtureGit(t, work, "pack-refs", "--all")
	if o := openFixture(t, work).removeRefs([]refRemoval{{name: stalePruned}}, stageNamespace+"00/"); o[0].err != nil {
		t.Fatal(o[0].err)
	}
	if left := mustFixtureGit(t, work, "for-each-ref", stalePruned, stageNamespace); left != "" {
		t.Errorf("left after one rewrite: %s", left)
	}
}

// Only the lines of the removed ref go: the header, the peeled values, comments and the mode of
// the file stay, and git reads the same refs as before without that one.
func TestRefRemovalKeepsRestOfPackedRefs(t *testing.T) {
	f := gittest.NewFixture(t)
	mustFixtureGit(t, f, "branch", "a")
	for _, tag := range []string{"v1", "v2", "v3"} {
		mustFixtureGit(t, f, "tag", "-a", "-m", tag, tag)
	}
	mustFixtureGit(t, f, "pack-refs", "--all")
	packed := filepath.Join(f.Dir, ".git", "packed-refs")
	before := strings.Replace(readTestFile(t, packed), "\n", "\n# kept\n", 1)
	if !strings.HasPrefix(before, "# pack-refs with: peeled fully-peeled sorted") {
		t.Fatalf("fixture: %q", before)
	}
	writeTestFile(t, packed, before)
	if err := os.Chmod(packed, 0o640); err != nil {
		t.Fatal(err)
	}
	var want strings.Builder
	skip := false
	for line := range strings.Lines(before) {
		skip = strings.HasSuffix(line, " refs/tags/v2\n") || skip && strings.HasPrefix(line, "^")
		if !skip {
			want.WriteString(line)
		}
	}
	if err := openFixture(t, f).DeleteLocalRef("refs/tags/v2"); err != nil {
		t.Fatal(err)
	}
	if got := readTestFile(t, packed); got != want.String() {
		t.Errorf("packed-refs =\n%s\nwant\n%s", got, want.String())
	}
	if fi, err := os.Stat(packed); err != nil || runtime.GOOS != "windows" && fi.Mode().Perm() != 0o640 {
		t.Errorf("mode = %v, %v; want 0640", fi.Mode(), err)
	}
	// git itself refuses a comment line, so it is asked without.
	writeTestFile(t, packed, strings.Replace(want.String(), "# kept\n", "", 1))
	shown := mustFixtureGit(t, f, "show-ref", "-d")
	if strings.Contains(shown, "v2") || strings.Count(shown, "^{}") != 2 {
		t.Errorf("git show-ref -d:\n%s", shown)
	}
	noLockLeft(t, f)
}

// A packed-refs that is a symbolic link stays one, as with git: the file it names is locked and
// replaced.
func TestRefRemovalFollowsPackedRefsLink(t *testing.T) {
	_, work := packedWithStaleRef(t, staleLocal)
	packed := filepath.Join(work.Dir, ".git", "packed-refs")
	target := filepath.Join(work.Dir, ".git", "shared-packed")
	if err := os.Rename(packed, target); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("shared-packed", packed); err != nil {
		t.Skipf("no symbolic links here: %v", err)
	}
	shortLockWaits(t)
	writeTestFile(t, target+".lock", "")
	if err := openFixture(t, work).DeleteLocalRef(staleLocal); err == nil || !hasRef(work, staleLocal) {
		t.Errorf("DeleteLocalRef with the lock of the linked file held = %v", err)
	}
	if err := os.Remove(target + ".lock"); err != nil {
		t.Fatal(err)
	}
	if err := openFixture(t, work).DeleteLocalRef(staleLocal); err != nil {
		t.Fatal(err)
	}
	if got, err := os.Readlink(packed); err != nil || got != "shared-packed" {
		t.Errorf("packed-refs is no link any more: %q, %v", got, err)
	}
	if hasRef(work, staleLocal) || !hasRef(work, "refs/remotes/origin/main") {
		t.Error("the wrong refs are left")
	}
	// git fsck of newer versions reports the link itself, so the file goes back in its place.
	if err := os.Rename(target, packed); err != nil {
		t.Fatal(err)
	}
	noLockLeft(t, work)
}

// A packed-refs that git would refuse to read is not rewritten, and the loose ref stays too.
func TestRefRemovalRefusesBrokenPackedRefs(t *testing.T) {
	_, work := packedWithStaleRef(t, staleLocal)
	packed := filepath.Join(work.Dir, ".git", "packed-refs")
	good := readTestFile(t, packed)
	loose := filepath.Join(work.Dir, ".git", filepath.FromSlash(staleLocal))
	writeTestFile(t, loose, mustFixtureGit(t, work, "rev-parse", "HEAD")+"\n")
	for name, broken := range map[string]string{
		"cut":     strings.TrimSuffix(good, "\n"),
		"garbage": good + "not a ref line\n",
		"short":   good + "1234 refs/heads/short\n",
		"peeled":  strings.Repeat("^"+strings.Repeat("1", 40)+"\n", 2) + good,
	} {
		t.Run(name, func(t *testing.T) {
			writeTestFile(t, packed, broken)
			if err := openFixture(t, work).DeleteLocalRef(staleLocal); err == nil {
				t.Error("DeleteLocalRef over a broken packed-refs succeeded")
			}
			if got := readTestFile(t, packed); got != broken {
				t.Errorf("packed-refs changed to %q", got)
			}
			if _, err := os.Stat(loose); err != nil {
				t.Errorf("the loose ref: %v", err)
			}
			for _, lock := range []string{packed, loose} {
				if _, err := os.Lstat(lock + ".lock"); !errors.Is(err, fs.ErrNotExist) {
					t.Errorf("%s.lock is left (%v)", lock, err)
				}
			}
		})
	}
}

// With nothing to take out of packed-refs, it is not written, and not created.
func TestRefRemovalLeavesPackedRefsAlone(t *testing.T) {
	f := gittest.NewFixture(t)
	repo := openFixture(t, f)
	packed := filepath.Join(f.Dir, ".git", "packed-refs")
	mustFixtureGit(t, f, "update-ref", "refs/heads/only/loose", "HEAD")
	if err := repo.DeleteLocalRef("refs/heads/only/loose"); err != nil || hasRef(f, "refs/heads/only/loose") {
		t.Fatalf("DeleteLocalRef of a loose ref: %v", err)
	}
	if _, err := os.Lstat(packed); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("packed-refs was created (%v)", err)
	}
	if _, err := os.Lstat(filepath.Join(f.Dir, ".git", "refs", "heads", "only")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the empty directory is left (%v)", err)
	}
	mustFixtureGit(t, f, "pack-refs", "--all")
	mustFixtureGit(t, f, "update-ref", "refs/heads/loose", "HEAD")
	was, err := os.Stat(packed)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"refs/heads/loose", "refs/heads/absent"} {
		if err := repo.DeleteLocalRef(name); err != nil {
			t.Fatal(err)
		}
	}
	if now, err := os.Stat(packed); err != nil || !os.SameFile(was, now) || !now.ModTime().Equal(was.ModTime()) {
		t.Errorf("packed-refs was written with nothing to remove (%v)", err)
	}
	noLockLeft(t, f)
}

// <ref>.lock of a running git: the ref is reported and stays, its lock stays, the listing does
// not fail on it, and the other stale refs are removed.
func TestFetchPruneKeepsLockedRef(t *testing.T) {
	for name, content := range map[string]string{"empty": "", "value": strings.Repeat("1", 40) + "\n"} {
		t.Run(name, func(t *testing.T) {
			shortLockWaits(t)
			origin, work := packedWithStaleRef(t, stalePruned)
			mustFixtureGit(t, work, "update-ref", stalePruned+"-2", "HEAD")
			lock := filepath.Join(work.Dir, ".git", filepath.FromSlash(stalePruned)+".lock")
			writeTestFile(t, lock, content)
			err := openFixture(t, work).Fetch(FetchOpts{URL: origin.Dir, Prune: true, RefSpecs: []string{trackingSpec}})
			if !errors.Is(err, ErrRefsNotUpdated) || !strings.Contains(err.Error(), stalePruned+" (could not be pruned") {
				t.Errorf("Fetch = %v, want the locked ref reported", err)
			}
			if got, err := os.ReadFile(lock); err != nil || string(got) != content {
				t.Errorf("the lock of the other process: %q, %v", got, err)
			}
			if !hasRef(work, stalePruned) || hasRef(work, stalePruned+"-2") {
				t.Errorf("locked ref kept: %v, other stale ref left: %v", hasRef(work, stalePruned), hasRef(work, stalePruned+"-2"))
			}
		})
	}
}

// A fetch and a push record do not write a ref that another process has locked.
func TestRefUpdateRespectsRefLock(t *testing.T) {
	shortLockWaits(t)
	origin := gittest.NewFixture(t)
	work := cloneFixture(t, origin.Dir)
	const main = "refs/remotes/origin/main"
	was := mustFixtureGit(t, work, "rev-parse", main)
	next := origin.CommitFile(t, "n.txt", "n\n", "next")
	lock := filepath.Join(work.Dir, ".git", filepath.FromSlash(main)+".lock")
	writeTestFile(t, lock, "")
	repo := openFixture(t, work)
	err := repo.Fetch(FetchOpts{URL: origin.Dir, RefSpecs: []string{trackingSpec}})
	if !errors.Is(err, ErrRefsNotUpdated) {
		t.Errorf("Fetch over a locked ref = %v, want ErrRefsNotUpdated", err)
	}
	if _, err := repo.UpdateRemoteTracking("origin", "refs/heads/main", next); err == nil {
		t.Error("UpdateRemoteTracking over a locked ref succeeded")
	}
	if got := mustFixtureGit(t, work, "rev-parse", main); got != was {
		t.Errorf("%s = %s, want %s", main, got, was)
	}
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	if err := repo.Fetch(FetchOpts{URL: origin.Dir, RefSpecs: []string{trackingSpec}}); err != nil {
		t.Fatal(err)
	}
	if got := mustFixtureGit(t, work, "rev-parse", main); got != next {
		t.Errorf("%s = %s, want %s", main, got, next)
	}
	noLockLeft(t, work)
}

// A ref git keeps for each worktree is removed in the worktree the repository was opened in.
func TestDeleteLocalRefPerWorktree(t *testing.T) {
	f := gittest.NewFixture(t)
	wt := &gittest.Fixture{Dir: filepath.Join(t.TempDir(), "wt")}
	mustFixtureGit(t, f, "worktree", "add", "-q", "--detach", wt.Dir, "HEAD")
	const own = "refs/worktree/x"
	mustFixtureGit(t, f, "update-ref", own, "HEAD")
	mustFixtureGit(t, wt, "update-ref", own, "HEAD")
	if err := openFixture(t, wt).DeleteLocalRef(own); err != nil {
		t.Fatal(err)
	}
	if hasRef(wt, own) || !hasRef(f, own) {
		t.Errorf("left in the linked worktree: %v, kept in the main one: %v", hasRef(wt, own), hasRef(f, own))
	}
}

// Real `git pack-refs --all` runs in a loop beside fetches that prune, while branches are
// created. No branch may be lost and no stale ref may come back. GITCORE_REF_STRESS sets the
// duration for a longer run by hand (for example 60s).
func TestRefRemovalUnderPackRefsLoop(t *testing.T) {
	limit := 2 * time.Second
	if v := os.Getenv("GITCORE_REF_STRESS"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			t.Fatal(err)
		}
		limit = d
	}
	origin := gittest.NewFixture(t)
	work := cloneFixture(t, origin.Dir)
	head := mustFixtureGit(t, work, "rev-parse", "HEAD")
	stop, packs := make(chan struct{}), make(chan int)
	go func() {
		n := 0
		defer func() { packs <- n }()
		for ; ; n++ {
			select {
			case <-stop:
				return
			default:
				_, _ = work.Git("pack-refs", "--all")
			}
		}
	}()
	made := make(chan []string)
	go func() {
		var names []string
		defer func() { made <- names }()
		for {
			select {
			case <-stop:
				return
			default:
				name := fmt.Sprintf("refs/heads/made/%d", len(names))
				if _, err := work.Git("update-ref", name, head); err == nil {
					names = append(names, name)
				}
			}
		}
	}()
	repo := openFixture(t, work)
	fetches, stale := 0, 0
	var failed []string
	for end := time.Now().Add(limit); time.Now().Before(end) || fetches == 0; fetches++ {
		stale += 40
		// `git fetch .` creates many refs in one process, which the fixture can run.
		specs := []string{"fetch", "-q", "--no-write-fetch-head", "."}
		for i := range 40 {
			specs = append(specs, fmt.Sprintf("HEAD:refs/remotes/origin/stale-%d-%d", fetches, i))
		}
		_, _ = work.Git(specs...)
		if err := repo.Fetch(FetchOpts{URL: origin.Dir, Prune: true, RefSpecs: []string{trackingSpec}}); err != nil {
			failed = append(failed, err.Error())
		}
	}
	close(stop)
	packed, names := <-packs, <-made
	left := map[string]bool{}
	for name := range strings.FieldsSeq(mustFixtureGit(t, work, "for-each-ref", "--format=%(refname)")) {
		left[name] = true
	}
	lost := 0
	for _, name := range names {
		if !left[name] {
			lost++
		}
	}
	t.Logf("%d pack-refs, %d fetches (%d with an error), %d stale refs, %d branches created, %d lost", packed, fetches, len(failed), stale, len(names), lost)
	if lost > 0 {
		t.Errorf("%d of %d branches created during the run are lost", lost, len(names))
	}
	if len(failed) > 0 {
		t.Logf("first error: %.500s", failed[0])
	}
	if err := repo.Fetch(FetchOpts{URL: origin.Dir, Prune: true, RefSpecs: []string{trackingSpec}}); err != nil {
		t.Errorf("Fetch after the loop: %v", err)
	}
	if out := mustFixtureGit(t, work, "for-each-ref", "refs/remotes/origin/stale-*"); out != "" {
		t.Errorf("stale refs left after a quiet prune: %s", out)
	}
	noLockLeft(t, work)
}
