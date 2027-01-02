package main

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/tools/desk/internal/cachetest"
)

// compareReads compares the two ways of asking, branch by branch, in the checkout at dir.
func compareReads(t *testing.T, dir string) {
	t.Helper()
	branches, err := listLocalBranches(dir)
	if err != nil {
		t.Fatal(err)
	}
	sc := newSweepCtx(dir)
	var tips []string
	for _, b := range branches {
		if _, ok := sc.mainAncestors[b.sha]; !ok {
			tips = append(tips, b.sha)
		}
	}
	p := newCherryProofs(sc, dir, tips)
	if p.store == nil {
		t.Fatal("the batched reads failed")
	}
	for _, tip := range tips {
		wantCommits, wantMerge, err := branchCommitsAhead(dir, tip)
		if err != nil {
			t.Fatal(err)
		}
		commits, merge, _ := p.commitsAhead(dir, tip)
		slices.Sort(wantCommits)
		slices.Sort(commits)
		if merge != wantMerge || !slices.Equal(commits, wantCommits) {
			t.Errorf("%s: ahead %v merge %v, want %v %v", tip, commits, merge, wantCommits, wantMerge)
		}
		if merge {
			continue
		}
		wantIDs, err := patchIDsForRange(dir, mainlineRef+".."+tip)
		if err != nil {
			t.Fatal(err)
		}
		if ids, _ := p.branchIDs(dir, tip, commits); !maps.Equal(ids, wantIDs) {
			t.Errorf("%s: patch-ids %v, want %v", tip, ids, wantIDs)
		}
	}
	wantMain, err := patchIDsForRange(dir, mainlineRef)
	if err != nil {
		t.Fatal(err)
	}
	landed, err := p.mainline(dir)
	if err != nil || !slices.Equal(slices.Sorted(maps.Keys(landed)), slices.Sorted(maps.Keys(wantMain))) {
		t.Errorf("mainline patch-ids %v (%v), want %v", landed, err, wantMain)
	}
}

// TestBranchGCReadsTheHistoryGitShows: a graft, a replace ref or a shallow boundary takes a side
// branch out of the mainline that git shows. topic has the same patch as a commit on that side
// branch, and no other commit of the mainline has it, so topic is kept: in a first sweep, with
// answers kept before the history was cut, and with answers kept after. Once the cut is gone,
// topic goes as in a sweep that kept nothing.
func TestBranchGCReadsTheHistoryGitShows(t *testing.T) {
	// The merge stays a merge: with one parent left its own diff would be the patch.
	cuts := map[string]func(t *testing.T, dir, merge string) (undo func()){
		"graft": func(t *testing.T, dir, merge string) func() {
			common, err := gitcore.CommonDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(common, "info", "grafts")
			base := mustGit(t, dir, "rev-parse", merge+"^1")
			writeFile(t, file, strings.Join([]string{merge, base, mustGit(t, dir, "rev-parse", base+"^")}, " ")+"\n")
			return func() { _ = os.Remove(file) }
		},
		"replace ref": func(t *testing.T, dir, merge string) func() {
			mustGit(t, dir, "replace", "--graft", merge, merge+"^1", merge+"^1^")
			return func() { mustGit(t, dir, "replace", "-d", merge) }
		},
		"shallow boundary": func(t *testing.T, dir, _ string) func() {
			mustGit(t, dir, "fetch", "-q", "--depth=1", "file://"+filepath.ToSlash(mustGit(t, dir, "remote", "get-url", "origin")), "main")
			common, err := gitcore.CommonDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(common, "shallow")
			if _, err := os.Stat(file); err != nil {
				t.Fatalf("the history was not cut: %v", err)
			}
			return func() { _ = os.Remove(file) }
		},
	}
	places := map[string]func(t *testing.T, work string) (dir string){
		"the checkout": func(_ *testing.T, work string) string { return work },
		"a linked worktree": func(t *testing.T, work string) string {
			dir := filepath.Join(t.TempDir(), "linked")
			mustGit(t, work, "worktree", "add", "-q", "--detach", dir, "main")
			return dir
		},
		"a clone that borrows its objects": func(t *testing.T, work string) string {
			dir := filepath.Join(t.TempDir(), "borrower")
			mustGit(t, "", "clone", "-q", "--shared", work, dir)
			mustGit(t, dir, "remote", "set-url", "origin", mustGit(t, work, "remote", "get-url", "origin"))
			mustGit(t, dir, "update-ref", mainlineRef, mustGit(t, work, "rev-parse", "main"))
			mustGit(t, dir, "branch", "-q", "topic", mustGit(t, work, "rev-parse", "topic"))
			return dir
		},
	}
	for cutName, cut := range cuts {
		for placeName, place := range places {
			for _, kept := range []string{"nothing kept", "kept before", "kept after"} {
				t.Run(cutName+"/"+placeName+"/"+kept, func(t *testing.T) {
					work := newRepo(t)
					withEnv(t, work)
					cachetest.Fresh(t)
					landOnMain(t, work, "base.txt", "base\n")
					for _, b := range []string{"side", "topic"} {
						mustGit(t, work, "checkout", "-q", "-b", b, "main")
						writeFile(t, filepath.Join(work, "change.txt"), "the same change\n")
						mustGit(t, work, "add", "change.txt")
						mustGit(t, work, "commit", "-m", b)
					}
					mustGit(t, work, "checkout", "-q", "main")
					mustGit(t, work, "merge", "-q", "--no-ff", "-m", "merge side", "side")
					mustGit(t, work, "branch", "-q", "-D", "side")
					merge := mustGit(t, work, "rev-parse", "HEAD")
					mustGit(t, work, "update-ref", mainlineRef, merge)
					mustGit(t, work, "push", "-q", "origin", "main")
					dir := place(t, work)

					if kept == "kept before" {
						if res := gcPlanKept(t, dir); res.cherry != 1 {
							t.Fatalf("topic is not collected where the whole history shows, the case tests nothing: %+v", res)
						}
					}
					undo := cut(t, dir, merge)
					if slices.Contains(strings.Split(mustGit(t, dir, "log", "--format=%s", mainlineRef), "\n"), "side") {
						t.Fatal("git still shows the side branch's commit, the case tests nothing")
					}
					compareReads(t, dir)
					if kept == "kept after" {
						gcPlanKept(t, dir)
					}
					for range 2 {
						if res := gcPlan(t, dir, false); !branchExists(t, dir, "topic") || res.cherry != 0 || res.heldUnique != 1 {
							t.Fatalf("topic's patch is not in the mainline that git shows, and the sweep says: %+v", res)
						}
					}
					undo()
					if res := gcPlan(t, dir, true); res.cherry != 1 {
						t.Errorf("with the whole history back topic is still held: %+v", res)
					}
				})
			}
		}
	}
}
