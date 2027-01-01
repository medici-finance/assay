package gitcore

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// Cleaning up the directories of a removed ref never removes a file: a branch can have the name
// of one of those directories.
func TestRefRemovalKeepsRefNamedLikeDirectory(t *testing.T) {
	const parent, child = "refs/heads/a", "refs/heads/a/b"
	for _, packed := range []bool{false, true} {
		t.Run(fmt.Sprintf("delete/packed=%v", packed), func(t *testing.T) {
			_, work := packedWithStaleRef(t, "refs/heads/other")
			mustFixtureGit(t, work, "branch", "a")
			if packed {
				mustFixtureGit(t, work, "pack-refs", "--all")
			}
			log := filepath.Join(work.Dir, ".git", "logs", "refs", "heads", "a")
			before := readTestFile(t, log)
			// With a loose a, the child cannot even be locked, and git says so too.
			if err := openFixture(t, work).DeleteLocalRef(child); (err == nil) != packed {
				t.Errorf("DeleteLocalRef(%s) = %v", child, err)
			}
			if !hasRef(work, parent) {
				t.Errorf("%s is gone", parent)
			}
			if after, err := os.ReadFile(log); err != nil || string(after) != before {
				t.Errorf("the reflog of %s: %q, %v", parent, after, err)
			}
			noLockLeft(t, work)
		})
	}
	t.Run("prune", func(t *testing.T) {
		origin, work := packedWithStaleRef(t, stalePruned+"/y")
		mustFixtureGit(t, origin, "branch", "gone") // it exists, so it is not pruned
		loose := filepath.Join(work.Dir, ".git", filepath.FromSlash(stalePruned))
		writeTestFile(t, loose, mustFixtureGit(t, work, "rev-parse", "HEAD")+"\n")
		err := openFixture(t, work).Fetch(FetchOpts{URL: origin.Dir, Prune: true, RefSpecs: []string{trackingSpec}})
		if err == nil {
			t.Error("Fetch = nil, want the ref that cannot be locked reported")
		}
		if _, err := os.Stat(loose); err != nil {
			t.Errorf("%s: %v", stalePruned, err)
		}
	})
}

// The same when the ref is created at the moment its directory is cleaned up: directories are
// removed by a call that fails on a file.
func TestRemoveEmptyDirectoriesKeepsFiles(t *testing.T) {
	refs := t.TempDir()
	file := filepath.Join(refs, "remotes", "origin", "k")
	writeTestFile(t, file, "ref\n")
	removeEmptyParents(refs, "refs/remotes/origin/k/x")
	removeIfEmptyTree(file)
	if _, err := os.Stat(file); err != nil {
		t.Errorf("the ref k: %v", err)
	}
	deep := filepath.Join(refs, "remotes", "origin", "d", "e")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	removeEmptyParents(refs, "refs/remotes/origin/d/e/f")
	if _, err := os.Stat(filepath.Dir(deep)); !os.IsNotExist(err) {
		t.Errorf("empty directories are left: %v", err)
	}
	if _, err := os.Stat(filepath.Join(refs, "remotes", "origin")); err != nil {
		t.Errorf("refs/remotes/origin: %v", err)
	}
}

// git creates k when the lock of the last ref below the directory k is released and the directory
// is not removed yet.
func TestRefCreatedBeforeDirectoryIsRemoved(t *testing.T) {
	_, work := packedWithStaleRef(t, stalePruned+"/x")
	refLocksReleased = func() { mustFixtureGit(t, work, "update-ref", "--create-reflog", stalePruned, "HEAD") }
	t.Cleanup(func() { refLocksReleased = func() {} })
	if o := openFixture(t, work).removeRefs([]refRemoval{{name: stalePruned + "/x"}}, "")[0]; o.err != nil || !o.removed {
		t.Fatalf("outcome = %+v", o)
	}
	if !hasRef(work, stalePruned) {
		t.Errorf("%s is lost", stalePruned)
	}
	if _, err := os.Stat(filepath.Join(work.Dir, ".git", "logs", filepath.FromSlash(stalePruned))); err != nil {
		t.Errorf("its reflog: %v", err)
	}
	noLockLeft(t, work)
}
