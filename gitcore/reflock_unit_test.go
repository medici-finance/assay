package gitcore

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/medici-finance/assay/gitcore/gittest"
)

// A panic between the read and the write leaves no lock and no unfinished copy.
func TestRefRemovalPanicLeavesNoLock(t *testing.T) {
	_, work := packedWithStaleRef(t, staleLocal)
	onPackedRefsRead(t, func() { panic("stop") })
	func() {
		defer func() {
			if recover() == nil {
				t.Error("no panic")
			}
		}()
		_ = openFixture(t, work).DeleteLocalRef(staleLocal)
	}()
	if !hasRef(work, staleLocal) {
		t.Error("the ref is gone")
	}
	noLockLeft(t, work)
}

// When packed-refs cannot be replaced, the ref stays at its value and no lock is left.
func TestRefRemovalReplaceFailure(t *testing.T) {
	_, work := packedWithStaleRef(t, staleLocal)
	packed := filepath.Join(work.Dir, ".git", "packed-refs")
	content := readTestFile(t, packed)
	// A directory where the file was makes the rename fail, whoever runs the test.
	onPackedRefsRead(t, func() {
		if err := errors.Join(os.Remove(packed), os.MkdirAll(filepath.Join(packed, "x"), 0o755)); err != nil {
			t.Error(err)
		}
	})
	if err := openFixture(t, work).DeleteLocalRef(staleLocal); err == nil {
		t.Error("DeleteLocalRef = nil after a failed replace")
	}
	if err := os.RemoveAll(packed); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, packed, content)
	if _, err := os.Stat(filepath.Join(work.Dir, ".git", "logs", filepath.FromSlash(staleLocal))); err != nil {
		t.Errorf("the reflog of a ref that was not removed: %v", err)
	}
	noLockLeft(t, work)
}

func waitFor(d time.Duration) *lockWait { left := lockWait(d); return &left }

func TestAcquireLock(t *testing.T) {
	file := filepath.Join(t.TempDir(), "f")
	first, err := acquireLock(file, waitFor(0))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := acquireLock(file, waitFor(20*time.Millisecond)); !errors.Is(err, errLockHeld) || !strings.Contains(err.Error(), file+".lock") || !strings.Contains(err.Error(), "safe to delete") {
		t.Errorf("second lock = %v, want errLockHeld, the file and when to delete it", err)
	}
	released := make(chan struct{})
	time.AfterFunc(50*time.Millisecond, func() { first.release(); close(released) })
	second, err := acquireLock(file, waitFor(10*time.Second))
	if err != nil {
		t.Fatalf("lock after the release: %v", err)
	}
	<-released
	first.release() // done already: it must not remove the lock of the second holder
	if _, err := os.Stat(file + ".lock"); err != nil {
		t.Errorf("the second lock: %v", err)
	}
	// Somebody deleted our lock by hand and took it: that one is not ours to remove.
	if err := errors.Join(os.Rename(file+".lock", file+".old"), os.WriteFile(file+".lock", nil, 0o644)); err != nil {
		t.Fatal(err)
	}
	second.release()
	if _, err := os.Stat(file + ".lock"); err != nil {
		t.Errorf("the lock of somebody else: %v", err)
	}
}

func TestSafeRefName(t *testing.T) {
	for name, want := range map[string]bool{
		"refs/heads/a": true, "refs/heads/A.b/c-d": true, "refs/remotes/origin/HEAD": true, "refs/heads/ünï": true,
		"refs/heads/a./b": !windowsNames, "refs/heads/a./b.": false,
		"refs/heads/a.lock": false, "refs/heads/a.lock/b": false, "refs/heads/../../config": false,
		`refs/heads/..\..\config`: false, "refs/heads/c:x": false, "refs/heads/a\n": false, "refs/heads/.a": false, "refs/heads/a.": false,
	} {
		if got := safeRefName(name); got != want {
			t.Errorf("safeRefName(%q) = %v", name, got)
		}
	}
	f := gittest.NewFixture(t)
	for _, name := range []string{"HEAD", "refs/heads/main.lock", "refs/heads/../../HEAD", ""} {
		if err := openFixture(t, f).DeleteLocalRef(name); err == nil {
			t.Errorf("DeleteLocalRef(%q) succeeded", name)
		}
	}
	if !hasRef(f, "HEAD") {
		t.Error("HEAD is gone")
	}
}

// On a file system that ignores case a packed name can open the loose file of another ref.
func TestSpellingStored(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"refs/heads/fix", "refs/heads/Dir/x"} {
		writeTestFile(t, filepath.Join(root, filepath.FromSlash(name)), "")
	}
	names := spelling{}
	for name, want := range map[string]bool{
		"refs/heads/fix": true, "refs/heads/Fix": false, "refs/heads/Dir/x": true, "refs/heads/dir/x": false, "refs/heads/none": false,
	} {
		if got := names.stored(root, name); got != want {
			t.Errorf("stored(%q) = %v, want %v", name, got, want)
		}
	}
	if none := spelling(nil); !none.stored(root, "refs/heads/Fix") {
		t.Error("without case folding every name is its own")
	}
}

// Where case is ignored, each directory is listed once for all refs, with all their locks held.
func TestRefRemovalListsDirectoriesOnce(t *testing.T) {
	_, work := packedWithStaleRef(t, staleLocal)
	was := foldsCase
	foldsCase = true
	t.Cleanup(func() { foldsCase, listDir = was, os.ReadDir })
	head := plumbing.NewHash(mustFixtureGit(t, work, "rev-parse", "HEAD"))
	var refs []refRemoval
	for i := range 50 {
		name := fmt.Sprintf("refs/remotes/origin/loose/%d", i)
		for _, root := range []string{".git", ".git/logs"} {
			writeTestFile(t, filepath.Join(work.Dir, filepath.FromSlash(root), filepath.FromSlash(name)), head.String()+"\n")
		}
		refs = append(refs, refRemoval{plumbing.ReferenceName(name), &head})
	}
	lists := map[string]int{}
	listDir = func(dir string) ([]os.DirEntry, error) {
		lists[dir]++
		for _, ref := range refs {
			if _, err := os.Lstat(filepath.Join(work.Dir, ".git", filepath.FromSlash(ref.name.String())+".lock")); err != nil {
				t.Errorf("%s was listed without the lock of %s", dir, ref.name)
			}
		}
		return os.ReadDir(dir)
	}
	for i, o := range openFixture(t, work).removeRefs(refs, "") {
		if o.err != nil || !o.removed {
			t.Fatalf("%s: %+v", refs[i].name, o)
		}
	}
	if len(lists) == 0 {
		t.Error("no directory was listed")
	}
	for dir, n := range lists {
		if n != 1 {
			t.Errorf("%s was listed %d times", dir, n)
		}
	}
	noLockLeft(t, work)
}

// refs/heads/Fix is packed and the loose file and the reflog are those of refs/heads/fix. This
// plays a file system that ignores case: the files open under the name Fix, and a listing shows
// them as fix. Only the packed entry goes.
func TestRefRemovalKeepsFilesOfOtherSpelling(t *testing.T) {
	_, work := packedWithStaleRef(t, "refs/heads/Fix")
	was := foldsCase
	foldsCase = true
	t.Cleanup(func() { foldsCase, listDir = was, os.ReadDir })
	listDir = func(dir string) ([]os.DirEntry, error) {
		if strings.HasSuffix(filepath.ToSlash(dir), "refs/heads") {
			return fs.ReadDir(fstest.MapFS{"fix": {}}, ".")
		}
		return os.ReadDir(dir)
	}
	head := mustFixtureGit(t, work, "rev-parse", "HEAD")
	gitDir := filepath.Join(work.Dir, ".git")
	loose, log := filepath.Join(gitDir, "refs", "heads", "Fix"), filepath.Join(gitDir, "logs", "refs", "heads", "Fix")
	writeTestFile(t, loose, head+"\n")
	if err := openFixture(t, work).DeleteLocalRef("refs/heads/Fix"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(readTestFile(t, filepath.Join(gitDir, "packed-refs")), "refs/heads/Fix") {
		t.Error("refs/heads/Fix is still packed")
	}
	for _, file := range []string{loose, log} {
		if _, err := os.Stat(file); err != nil {
			t.Errorf("a file of refs/heads/fix: %v", err)
		}
	}
}

// Another process deletes refs/heads/Zed and creates refs/heads/zed with the same value just before
// the lock is taken. On a file system that ignores case both names have one lock file, so a listing
// made with that lock held is right and an older one is not. This plays such a file system: the
// name on disk is Zed until the lock is there, and zed from then on.
func TestRefRemovalListsUnderTheLock(t *testing.T) {
	_, work := packedWithStaleRef(t, "refs/heads/other")
	was := foldsCase
	foldsCase = true
	t.Cleanup(func() { foldsCase, listDir = was, os.ReadDir })
	listDir = func(dir string) ([]os.DirEntry, error) {
		if !strings.HasSuffix(filepath.ToSlash(dir), "refs/heads") {
			return os.ReadDir(dir)
		}
		name := "zed"
		if _, err := os.Lstat(filepath.Join(work.Dir, ".git", "refs", "heads", "Zed.lock")); err != nil {
			name = "Zed"
		}
		return fs.ReadDir(fstest.MapFS{name: {}}, ".")
	}
	mustFixtureGit(t, work, "update-ref", "--create-reflog", "refs/heads/Zed", "HEAD")
	if err := openFixture(t, work).DeleteLocalRef("refs/heads/Zed"); !errors.Is(err, errOtherSpelling) {
		t.Errorf("DeleteLocalRef = %v, want errOtherSpelling", err)
	}
	for _, file := range []string{"refs/heads/Zed", "logs/refs/heads/Zed"} {
		if _, err := os.Stat(filepath.Join(work.Dir, ".git", filepath.FromSlash(file))); err != nil {
			t.Errorf("a file of refs/heads/zed: %v", err)
		}
	}
	noLockLeft(t, work)
}

// go-git makes the object files it writes read-only only when the filesystem can change modes.
func TestFetchedObjectsAreReadOnly(t *testing.T) {
	origin := gittest.NewFixture(t)
	work := cloneFixture(t, origin.Dir)
	origin.CommitFile(t, "n.txt", "n\n", "next")
	if err := openFixture(t, work).Fetch(FetchOpts{URL: origin.Dir, RefSpecs: []string{trackingSpec}}); err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(work.Dir, ".git", "objects", "*", "*"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no object files: %v", err)
	}
	for _, f := range files {
		if fi, err := os.Stat(f); err != nil || fi.Mode().Perm()&0o222 != 0 {
			t.Errorf("%s: mode %v, %v", filepath.Base(f), fi.Mode(), err)
		}
	}
}

// go-git cannot read a reftable repository, so no ref of one is ever written here.
func TestReftableRepositoryIsRefused(t *testing.T) {
	f := gittest.NewFixture(t)
	mustFixtureGit(t, f, "config", "core.repositoryFormatVersion", "1")
	config := filepath.Join(f.Dir, ".git", "config")
	writeTestFile(t, config, readTestFile(t, config)+"[extensions]\n\trefStorage = reftable\n")
	if _, err := Open(f.Dir); err == nil {
		t.Error("Open of a reftable repository succeeded")
	}
}

// A write names the value it replaces. When the ref has another one by then, it stays.
func TestRefUpdateKeepsUpdatedRef(t *testing.T) {
	f := gittest.NewFixture(t)
	old := plumbing.NewHash(mustFixtureGit(t, f, "rev-parse", "HEAD"))
	next := plumbing.NewHash(f.CommitFile(t, "n.txt", "n\n", "next"))
	repo, none := openFixture(t, f), plumbing.ZeroHash
	for _, packed := range []bool{false, true} {
		mustFixtureGit(t, f, "update-ref", "refs/x/a", next.String())
		if packed {
			mustFixtureGit(t, f, "pack-refs", "--all")
		}
		for _, was := range []*plumbing.Hash{&old, &none} {
			if err := repo.writeRef("refs/x/a", old, was, waitFor(time.Second)); !errors.Is(err, errRefChanged) {
				t.Errorf("packed=%v: writeRef expecting %s = %v, want errRefChanged", packed, was, err)
			}
		}
		if got := mustFixtureGit(t, f, "rev-parse", "refs/x/a"); got != next.String() {
			t.Errorf("packed=%v: refs/x/a = %s, want %s", packed, got, next)
		}
	}
	if err := repo.writeRef("refs/x/a", old, &next, waitFor(time.Second)); err != nil {
		t.Error(err)
	}
	if err := repo.writeRef("refs/x/new/b", old, &none, waitFor(time.Second)); err != nil {
		t.Error(err)
	}
	if got := mustFixtureGit(t, f, "for-each-ref", "--format=%(objectname)", "refs/x/"); got != old.String()+"\n"+old.String() {
		t.Errorf("refs/x/ = %s", got)
	}
	noLockLeft(t, f)
}

// While a removal waits for packed-refs.lock it holds no ref lock: git can update the ref in that
// time, and a process stopped then leaves no lock. The updated ref is kept.
func TestRefRemovalHoldsNoRefLockWhileWaiting(t *testing.T) {
	origin, work := packedWithStaleRef(t, stalePruned)
	packed := filepath.Join(work.Dir, ".git", "packed-refs")
	writeTestFile(t, packed+".lock", "")
	old := plumbing.NewHash(mustFixtureGit(t, work, "rev-parse", stalePruned))
	next := origin.CommitFile(t, "n.txt", "n\n", "next")
	mustFixtureGit(t, work, "fetch", "-q", "origin", "main")
	repo, done := openFixture(t, work), make(chan []refOutcome, 1)
	go func() { done <- repo.removeRefs([]refRemoval{{stalePruned, &old}}, "") }()
	refLock := filepath.Join(work.Dir, ".git", filepath.FromSlash(stalePruned)+".lock")
	time.Sleep(200 * time.Millisecond)
	free := 0
	for range 100 {
		if _, err := os.Lstat(refLock); errors.Is(err, fs.ErrNotExist) {
			free++
		}
		time.Sleep(time.Millisecond)
	}
	if free < 50 {
		t.Errorf("the ref lock was held in %d of 100 looks while the removal waited", 100-free)
	}
	if _, err := work.Git("-c", "core.filesRefLockTimeout=2000", "update-ref", stalePruned, next); err != nil {
		t.Errorf("git cannot update the ref while the removal waits: %v", err)
	}
	if err := os.Remove(packed + ".lock"); err != nil {
		t.Fatal(err)
	}
	if got := <-done; got[0].removed || !errors.Is(got[0].err, errRefChanged) {
		t.Errorf("outcome = %+v, want errRefChanged", got[0])
	}
	if got := mustFixtureGit(t, work, "rev-parse", stalePruned); got != next {
		t.Errorf("%s = %s, want %s", stalePruned, got, next)
	}
	noLockLeft(t, work)
}

// The new packed-refs is complete on disk before packed-refs.lock is taken, for a prune and for
// the staging namespace, and it is what packed-refs becomes.
func TestRefRemovalWritesBeforeLocking(t *testing.T) {
	for _, tc := range removals {
		t.Run(tc.name, func(t *testing.T) {
			origin, work := packedWithStaleRef(t, tc.ref)
			var draft os.FileInfo
			onPackedRefsRead(t, func() {
				found, err := filepath.Glob(filepath.Join(work.Dir, ".git", "packed-refs.new-*"))
				if err != nil || len(found) != 1 {
					t.Errorf("copies written before the lock: %v, %v; want one", found, err)
					return
				}
				if draft, err = os.Stat(found[0]); err != nil {
					t.Error(err)
				}
			})
			if err := tc.remove(openFixture(t, work), origin.Dir); err != nil {
				t.Fatal(err)
			}
			packed := filepath.Join(work.Dir, ".git", "packed-refs")
			if now, err := os.Stat(packed); err != nil || draft == nil || !os.SameFile(now, draft) {
				t.Errorf("packed-refs is not the file written before the lock (%v)", err)
			}
			if hasRef(work, tc.ref) {
				t.Errorf("%s is still there", tc.ref)
			}
			noLockLeft(t, work)
		})
	}
}

// The limit for ref locks counts the time spent waiting for ref locks. A removal that waited
// longer than that for packed-refs.lock can still wait for a ref lock.
func TestRefLockLimitStartsAfterPackedRefsLock(t *testing.T) {
	_, work := packedWithStaleRef(t, staleLocal)
	was := refLockWait
	refLockWait = 600 * time.Millisecond
	t.Cleanup(func() { refLockWait = was })
	packed := filepath.Join(work.Dir, ".git", "packed-refs.lock")
	ref := filepath.Join(work.Dir, ".git", filepath.FromSlash(staleLocal)+".lock")
	writeTestFile(t, packed, "")
	writeTestFile(t, ref, "")
	done := make(chan error, 1)
	repo := openFixture(t, work)
	go func() { done <- repo.DeleteLocalRef(staleLocal) }()
	time.Sleep(time.Second)
	if err := os.Remove(packed); err != nil {
		t.Fatal(err)
	}
	time.Sleep(150 * time.Millisecond)
	if err := os.Remove(ref); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil || hasRef(work, staleLocal) {
		t.Errorf("DeleteLocalRef = %v, ref left: %v", err, hasRef(work, staleLocal))
	}
	noLockLeft(t, work)
}

// Many locked refs to write share one limit.
func TestRefLockLimitIsSharedByWrites(t *testing.T) {
	origin := gittest.NewFixture(t)
	work := cloneFixture(t, origin.Dir)
	was := refLockWait
	refLockWait = 500 * time.Millisecond
	t.Cleanup(func() { refLockWait = was })
	for i := range 12 {
		name := fmt.Sprintf("new-%d", i)
		mustFixtureGit(t, origin, "branch", name)
		if i > 0 {
			writeTestFile(t, filepath.Join(work.Dir, ".git", "refs", "remotes", "origin", name+".lock"), "")
		}
	}
	start := time.Now()
	err := openFixture(t, work).Fetch(FetchOpts{URL: origin.Dir, RefSpecs: []string{trackingSpec}})
	if took := time.Since(start); took > 11*refLockWait/2 {
		t.Errorf("Fetch with 11 locked refs took %v; they share a limit of %v", took, refLockWait)
	}
	if !errors.Is(err, ErrRefsNotUpdated) || strings.Count(err.Error(), "another git process holds the lock") != 11 {
		t.Errorf("Fetch = %v, want all 11 locked refs reported", err)
	}
	if !hasRef(work, "refs/remotes/origin/new-0") {
		t.Error("the ref that is not locked was not written")
	}
}

// A fetch that has nothing packed to remove succeeds although packed-refs.lock is held, but it
// waited for it, so it says so and names the file: through Warn, or on standard error.
func TestFetchWarnsOfLeftoverPackedRefsLock(t *testing.T) {
	shortLockWaits(t)
	origin := gittest.NewFixture(t)
	work := cloneFixture(t, origin.Dir)
	lock := filepath.Join(work.Dir, ".git", "packed-refs.lock")
	var warned []string
	opts := FetchOpts{URL: origin.Dir, RefSpecs: []string{trackingSpec}, Warn: func(m string) { warned = append(warned, m) }}
	repo := openFixture(t, work)
	if err := repo.Fetch(opts); err != nil || len(warned) != 0 {
		t.Fatalf("Fetch without a lock = %v, warnings %q", err, warned)
	}
	writeTestFile(t, lock, "")
	if err := repo.Fetch(opts); err != nil {
		t.Fatal(err)
	}
	if len(warned) != 1 || !strings.Contains(warned[0], lock) || !strings.Contains(warned[0], "safe to delete") {
		t.Errorf("warnings = %q, want one that names %s and says when to delete it", warned, lock)
	}

	out, err := os.Create(filepath.Join(t.TempDir(), "stderr"))
	if err != nil {
		t.Fatal(err)
	}
	stderr := os.Stderr
	os.Stderr = out
	opts.Warn = nil
	err = repo.Fetch(opts)
	os.Stderr = stderr
	if cerr := out.Close(); err != nil || cerr != nil {
		t.Fatal(err, cerr)
	}
	if got := readTestFile(t, out.Name()); !strings.HasPrefix(got, "warning: ") || !strings.Contains(got, lock) {
		t.Errorf("standard error = %q", got)
	}
}

// A fetch that fails does not say that it is complete, whether it failed before or after the wait
// for packed-refs.lock.
func TestFailedFetchIsNotCalledComplete(t *testing.T) {
	for _, tc := range []string{"missing source", "refused prune"} {
		t.Run(tc, func(t *testing.T) {
			shortLockWaits(t)
			origin, work := packedWithStaleRef(t, stalePruned)
			url := origin.Dir
			if tc == "missing source" {
				url = filepath.Join(t.TempDir(), "none")
			}
			writeTestFile(t, filepath.Join(work.Dir, ".git", "packed-refs.lock"), "")
			var warned []string
			err := openFixture(t, work).Fetch(FetchOpts{
				URL: url, Prune: true, RefSpecs: []string{trackingSpec}, Warn: func(m string) { warned = append(warned, m) },
			})
			if err == nil {
				t.Error("Fetch = nil, want an error")
			}
			if len(warned) != 0 {
				t.Errorf("Fetch = %v, but it warned %q", err, warned)
			}
		})
	}
}

// Every name that git accepts can be stored, apart from those that Windows would turn into another
// file or a device.
func TestSafeRefNameAcceptsWhatGitAccepts(t *testing.T) {
	f := gittest.NewFixture(t)
	parts := []string{"a", "a.", ".a", "a.b", "a..b", "a.lock", "a.lock.", "lock", "-a", "@", "a@{b", "{", "a b", "a~b", "a^b",
		"a:b", "a?b", "a*b", "a[b", `a\b`, "a]b", "a\x7fb", "a\tb", "a'b", `a"b`, "a<b>|c", "a%b", "a$b", "a#b", "a!b", "ü", "\u200c", "a\xffb",
		"nul", "HEAD", ".", "..", ""}
	var names []string
	for _, p := range parts {
		names = append(names, "refs/"+p, "refs/heads/"+p, "refs/heads/"+p+"/x", "refs/heads/x/"+p+"/y", "refs/heads/x/"+p)
		for _, q := range []string{"a", "a.", "a.lock", "@"} {
			names = append(names, "refs/heads/"+p+q, "refs/heads/"+q+p, "refs/heads/"+p+"/"+q)
		}
	}
	accepted := 0
	for _, name := range names {
		if _, err := f.Git("check-ref-format", name); err != nil {
			continue
		}
		accepted++
		if !safeRefName(name) && !windowsNames {
			t.Errorf("git accepts %q, safeRefName does not", name)
		}
	}
	if accepted < 100 {
		t.Errorf("git accepted only %d of %d names", accepted, len(names))
	}
}

// Branches that git accepts and that are easy to refuse by mistake: a component that ends in a
// dot, and one so long that its lock file cannot have the usual name. A fetch stores them, moves
// them and prunes them.
func TestFetchAndPruneUnusualNames(t *testing.T) {
	for what, branch := range map[string]string{"inner dot": "foo./bar", "long": strings.Repeat("n", 253)} {
		t.Run(what, func(t *testing.T) {
			if windowsNames {
				t.Skip("Windows cannot store the name")
			}
			origin := gittest.NewFixture(t)
			work := cloneFixture(t, origin.Dir)
			// git itself cannot lock the long name, so it is given to the origin packed.
			setBranch := func(sha string) {
				writeTestFile(t, filepath.Join(origin.Dir, ".git", "packed-refs"), sha+" refs/heads/"+branch+"\n")
			}
			tracking := "refs/remotes/origin/" + branch
			repo, opts := openFixture(t, work), FetchOpts{URL: origin.Dir, Prune: true, RefSpecs: []string{trackingSpec}}
			for _, sha := range []string{mustFixtureGit(t, origin, "rev-parse", "HEAD"), origin.CommitFile(t, "n.txt", "n\n", "next")} {
				setBranch(sha)
				if err := repo.Fetch(opts); err != nil {
					t.Fatal(err)
				}
				if got := mustFixtureGit(t, work, "rev-parse", tracking); got != sha {
					t.Errorf("%s = %s, want %s", tracking, got, sha)
				}
			}
			if err := os.Remove(filepath.Join(origin.Dir, ".git", "packed-refs")); err != nil {
				t.Fatal(err)
			}
			if err := repo.Fetch(opts); err != nil || hasRef(work, tracking) {
				t.Errorf("prune = %v, ref left: %v", err, hasRef(work, tracking))
			}
			noLockLeft(t, work)
		})
	}
}

// The lock of a name too long for <ref>.lock is one that git fsck accepts, and where case is ignored,
// spellings that open the same file share it.
func TestLockOfLongName(t *testing.T) {
	if windowsNames {
		t.Skip("Windows cannot store the name")
	}
	was := foldsCase
	t.Cleanup(func() { foldsCase = was })
	dir, long := t.TempDir(), strings.Repeat("n", 252)
	for _, foldsCase = range []bool{false, true} {
		held, err := tryLock(filepath.Join(dir, "n"+long))
		if err != nil {
			t.Fatal(err)
		}
		if base := filepath.Base(held.path); strings.HasPrefix(base, ".") || !strings.HasSuffix(base, lockSuffix) {
			t.Errorf("lock file %q", base)
		}
		other, err := tryLock(filepath.Join(dir, "N"+long))
		if foldsCase != errors.Is(err, errLockHeld) {
			t.Errorf("case ignored: %v, second spelling: %v", foldsCase, err)
		}
		if err == nil {
			other.release()
		}
		held.release()
	}
}

// One ref that cannot be stored does not stop the others, and is the only one the error names.
func TestFetchStoresTheOthersBesideRefusedName(t *testing.T) {
	was := windowsNames
	windowsNames = true
	t.Cleanup(func() { windowsNames = was })
	if was {
		t.Skip("the fixture cannot hold the name")
	}
	origin := gittest.NewFixture(t)
	work := cloneFixture(t, origin.Dir)
	mustFixtureGit(t, origin, "branch", "aaa")
	mustFixtureGit(t, origin, "branch", "foo./bar")
	mustFixtureGit(t, origin, "branch", "zzz")
	err := openFixture(t, work).Fetch(FetchOpts{URL: origin.Dir, RefSpecs: []string{trackingSpec}})
	if !errors.Is(err, ErrRefsNotUpdated) || strings.Count(err.Error(), "refs/remotes/") != 2 || !strings.Contains(err.Error(), "refs/remotes/origin/foo./bar (") {
		t.Errorf("Fetch = %v, want an error about foo./bar alone", err)
	}
	for _, name := range []string{"aaa", "zzz"} {
		if !hasRef(work, "refs/remotes/origin/"+name) {
			t.Errorf("%s was not stored", name)
		}
	}
}

// Where case is ignored, refs/heads/Foo opens the file of refs/heads/foo. Deleting Foo removes
// nothing then, and says so. In a prune, Foo is gone, which is what the prune wanted.
func TestDeleteLocalRefReportsOtherSpelling(t *testing.T) {
	_, work := packedWithStaleRef(t, "refs/heads/other")
	was := foldsCase
	foldsCase = true
	t.Cleanup(func() { foldsCase, listDir = was, os.ReadDir })
	listDir = func(dir string) ([]os.DirEntry, error) {
		if strings.HasSuffix(filepath.ToSlash(dir), "refs/heads") {
			return fs.ReadDir(fstest.MapFS{"foo": {}}, ".")
		}
		return os.ReadDir(dir)
	}
	mustFixtureGit(t, work, "update-ref", "--create-reflog", "refs/heads/Foo", "HEAD")
	repo := openFixture(t, work)
	if err := repo.DeleteLocalRef("refs/heads/Foo"); err == nil || !strings.Contains(err.Error(), "differs only in case") {
		t.Errorf("DeleteLocalRef = %v, want an error that names the reason", err)
	}
	head := plumbing.NewHash(mustFixtureGit(t, work, "rev-parse", "HEAD"))
	if o := repo.removeRefs([]refRemoval{{"refs/heads/Foo", &head}}, "")[0]; o.err != nil || !o.removed {
		t.Errorf("prune = %+v, want success", o)
	}
	for _, file := range []string{"refs/heads/Foo", "logs/refs/heads/Foo"} {
		if _, err := os.Stat(filepath.Join(work.Dir, ".git", filepath.FromSlash(file))); err != nil {
			t.Errorf("a file of refs/heads/foo: %v", err)
		}
	}
	if err := repo.DeleteLocalRef("refs/heads/absent"); err != nil {
		t.Errorf("DeleteLocalRef of an absent ref = %v", err)
	}
	noLockLeft(t, work)
}
