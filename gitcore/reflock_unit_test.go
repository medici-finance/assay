package gitcore

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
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

func TestAcquireLock(t *testing.T) {
	file := filepath.Join(t.TempDir(), "f")
	first, err := acquireLock(file, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := acquireLock(file, time.Now().Add(20*time.Millisecond)); !errors.Is(err, fs.ErrExist) {
		t.Errorf("second lock = %v, want ErrExist", err)
	}
	time.AfterFunc(50*time.Millisecond, first.release)
	second, err := acquireLock(file, time.Now().Add(10*time.Second))
	if err != nil {
		t.Fatalf("lock after the release: %v", err)
	}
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
func TestStoredAs(t *testing.T) {
	disk := fstest.MapFS{"refs/heads/fix": {}, "refs/heads/Dir/x": {}}
	for name, want := range map[string]bool{
		"refs/heads/fix": true, "refs/heads/Fix": false, "refs/heads/Dir/x": true, "refs/heads/dir/x": false, "refs/heads/none": false,
	} {
		got := storedAs(name, func(dir string) ([]os.DirEntry, error) {
			return fs.ReadDir(disk, path.Clean(dir))
		})
		if got != want {
			t.Errorf("storedAs(%q) = %v, want %v", name, got, want)
		}
	}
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
			if err := repo.writeRef("refs/x/a", old, was); !errors.Is(err, errRefChanged) {
				t.Errorf("packed=%v: writeRef expecting %s = %v, want errRefChanged", packed, was, err)
			}
		}
		if got := mustFixtureGit(t, f, "rev-parse", "refs/x/a"); got != next.String() {
			t.Errorf("packed=%v: refs/x/a = %s, want %s", packed, got, next)
		}
	}
	if err := repo.writeRef("refs/x/a", old, &next); err != nil {
		t.Error(err)
	}
	if err := repo.writeRef("refs/x/new/b", old, &none); err != nil {
		t.Error(err)
	}
	if got := mustFixtureGit(t, f, "for-each-ref", "--format=%(objectname)", "refs/x/"); got != old.String()+"\n"+old.String() {
		t.Errorf("refs/x/ = %s", got)
	}
	noLockLeft(t, f)
}
