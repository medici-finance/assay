package main

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// proofFixture is a repository whose mainline has moved on and whose local branches cover every
// class: n of each. The mainline already carries each squashed-<i>'s change as its own commit.
func proofFixture(t *testing.T, n int) (work string, calls *[][]string) {
	t.Helper()
	work = newRepo(t)
	calls = withEnv(t, work)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	base := mustGit(t, work, "rev-parse", "HEAD")
	commit := func(file, content string) {
		writeFile(t, filepath.Join(work, file), content)
		mustGit(t, work, "add", file)
		mustGit(t, work, "commit", "-m", file)
	}
	for i := range n {
		mustGit(t, work, "branch", fmt.Sprintf("merged-%d", i), base)
		mustGit(t, work, "checkout", "-q", "-b", fmt.Sprintf("unique-%d", i), base)
		commit(fmt.Sprintf("unique-%d.txt", i), "only here\n")
		commit(fmt.Sprintf("shared-%d.txt", i), "landed\n")
		mustGit(t, work, "checkout", "-q", "-b", fmt.Sprintf("squashed-%d", i), base)
		commit(fmt.Sprintf("shared-%d.txt", i), "landed\n")
		commit(fmt.Sprintf("second-%d.txt", i), "landed too\n")
		mustGit(t, work, "checkout", "-q", "-b", fmt.Sprintf("empty-%d", i), fmt.Sprintf("squashed-%d", i))
		mustGit(t, work, "commit", "--allow-empty", "-m", "nothing in it")
	}
	mustGit(t, work, "checkout", "-q", "main")
	for i := range n {
		landOnMain(t, work, fmt.Sprintf("shared-%d.txt", i), "landed\n")
		landOnMain(t, work, fmt.Sprintf("second-%d.txt", i), "landed too\n")
	}
	mustGit(t, work, "checkout", "-q", "-b", "mergey", "unique-0")
	mustGit(t, work, "merge", "--no-ff", "-m", "merge main", "main")
	mustGit(t, work, "checkout", "-q", "main")
	resetCalls(calls)
	return work, calls
}

func gcPlan(t *testing.T, work string, dryRun bool) branchGCResult {
	t.Helper()
	res := gcLocalBranches(newSweepCtx(work), work, dryRun)
	if len(res.warns) != 0 {
		t.Fatalf("the branch GC warned: %v", res.warns)
	}
	return res
}

func countVerb(calls [][]string, verb string) (n int) {
	for _, c := range gitCalls(calls) {
		if len(c) > 1 && c[1] == verb {
			n++
		}
	}
	return n
}

// TestBranchGCDiffsEachCommitOnce is the scaling claim, counted rather than timed: the number of
// git processes does not grow with the branches, a second sweep only repeats the proofs it would
// collect on, and a landing after that still makes its branch redundant.
func TestBranchGCDiffsEachCommitOnce(t *testing.T) {
	work, calls := proofFixture(t, 6)
	first := gcPlan(t, work, true)
	if got := len(gitCalls(*calls)); got > 14 {
		t.Errorf("the first sweep over 25 branches ran %d git processes, want at most 14: %v", got, gitCalls(*calls))
	}
	resetCalls(calls)
	second := gcPlan(t, work, true)
	// One pipeline, over the collected branches' commits and their mainline matches only: the
	// repeat of a proof that rests on kept answers.
	if d, l := countVerb(*calls, "patch-id"), countVerb(*calls, "log"); d > 1 || l > 1 {
		t.Errorf("a sweep with nothing new ran %d patch-id and %d log processes, want at most one of each", d, l)
	}
	if !slices.Equal(first.plan, second.plan) || first.cherry != 6 || first.merged != 6 || first.heldUnique != 6 || first.heldUnproven != 7 {
		t.Fatalf("the plan changed or is wrong:\nfirst  %+v\nsecond %+v", first, second)
	}

	// unique-3's missing change lands; only now is that branch redundant.
	landOnMain(t, work, "unique-3.txt", "only here\n")
	resetCalls(calls)
	third := gcPlan(t, work, false)
	if !slices.Contains(third.deleted, "unique-3") || third.heldUnique != 5 || third.cherry != 7 {
		t.Errorf("after its change landed, unique-3 was not collected as cherry-clean: %+v", third)
	}
	if n := countVerb(*calls, "update-ref"); n != 1 {
		t.Errorf("13 deletes ran %d update-ref processes, want 1", n)
	}
	if n := countVerb(*calls, "worktree"); n != 2 {
		t.Errorf("the holder set was read %d times, want once before the proofs and once before the deletes", n)
	}
}

// TestBranchGCBatchedReadsMatchPerBranchReads compares the two ways of asking, branch by branch.
func TestBranchGCBatchedReadsMatchPerBranchReads(t *testing.T) {
	work, _ := proofFixture(t, 3)
	branches, err := listLocalBranches(work)
	if err != nil {
		t.Fatal(err)
	}
	sc := newSweepCtx(work)
	var tips []string
	for _, b := range branches {
		if _, ok := sc.mainAncestors[b.sha]; !ok {
			tips = append(tips, b.sha)
		}
	}
	p := newCherryProofs(sc, work, tips)
	if p.store == nil {
		t.Fatal("the batched reads failed")
	}
	for _, tip := range tips {
		wantCommits, wantMerge, err := branchCommitsAhead(work, tip)
		if err != nil {
			t.Fatal(err)
		}
		commits, merge, _ := p.commitsAhead(work, tip)
		slices.Sort(wantCommits)
		slices.Sort(commits)
		if merge != wantMerge || !slices.Equal(commits, wantCommits) {
			t.Errorf("%s: ahead %v merge %v, want %v %v", tip, commits, merge, wantCommits, wantMerge)
		}
		if merge {
			continue
		}
		wantIDs, err := patchIDsForRange(work, mainlineRef+".."+tip)
		if err != nil {
			t.Fatal(err)
		}
		if ids, _ := p.branchIDs(work, tip, commits); !maps.Equal(ids, wantIDs) {
			t.Errorf("%s: patch-ids %v, want %v", tip, ids, wantIDs)
		}
	}
	wantMain, err := patchIDsForRange(work, mainlineRef)
	if err != nil {
		t.Fatal(err)
	}
	landed, err := p.mainline(work)
	if err != nil || !slices.Equal(slices.Sorted(maps.Keys(landed)), slices.Sorted(maps.Keys(wantMain))) {
		t.Errorf("mainline patch-ids %v (%v), want %v", landed, err, wantMain)
	}
}

// TestBranchGCKeptAnswerNeverDeletes plants a well-formed store that calls every unmerged
// commit's patch landed. Collecting on it would destroy the only copy of unique work.
func TestBranchGCKeptAnswerNeverDeletes(t *testing.T) {
	work, _ := proofFixture(t, 2)
	gcPlan(t, work, true) // writes a true store
	sc := newSweepCtx(work)
	st := openPatchStore(sc, work)
	if len(st.ids) == 0 {
		t.Fatal("the first sweep kept nothing")
	}
	unique := []string{mustGit(t, work, "rev-parse", "unique-0"), mustGit(t, work, "rev-parse", "unique-0~1")}
	landed := []string{st.ids[mustGit(t, work, "rev-parse", "main")], st.ids[mustGit(t, work, "rev-parse", "main~1")]}
	for i, c := range unique {
		st.ids[c] = landed[i]
	}
	st.dirty = true
	st.save(func(string) bool { return true })

	res := gcPlan(t, work, false)
	if !branchExists(t, work, "unique-0") {
		t.Fatalf("a branch with unique work was deleted on a kept answer: %+v", res)
	}
	i := slices.IndexFunc(res.plan, func(v branchGCVerdict) bool { return v.name == "unique-0" })
	if !strings.Contains(res.plan[i].reason, "no longer matches the mainline commit") {
		t.Errorf("unique-0 held for %q", res.plan[i].reason)
	}
	// The bad answer is gone: the next sweep says why the branch is really kept.
	res = gcPlan(t, work, false)
	i = slices.IndexFunc(res.plan, func(v branchGCVerdict) bool { return v.name == "unique-0" })
	if !strings.Contains(res.plan[i].reason, "unique patch(es)") {
		t.Errorf("after the bad answer was dropped, unique-0 held for %q", res.plan[i].reason)
	}
}

// TestBranchGCOneMovedBranchHoldsOnlyItself: a branch that gains a commit between its proof and
// the batch's transaction is kept, and the rest of the batch still goes.
func TestBranchGCOneMovedBranchHoldsOnlyItself(t *testing.T) {
	work, calls := proofFixture(t, 3)
	want := mustGit(t, work, "rev-parse", "unique-1")
	real, reads := listBranchHolders, 0
	listBranchHolders = func(dir string) (map[string]string, error) {
		if reads++; reads == 2 {
			mustGit(t, work, "update-ref", "refs/heads/merged-1", want)
		}
		return real(dir)
	}
	t.Cleanup(func() { listBranchHolders = real })
	res := gcLocalBranches(newSweepCtx(work), work, false)
	if got := mustGit(t, work, "rev-parse", "merged-1"); got != want {
		t.Fatalf("the moved branch is at %s, want %s", got, want)
	}
	if res.merged != 2 || res.cherry != 3 || len(res.warns) != 1 || !strings.Contains(res.warns[0], "branch merged-1 was proven merged but its ref could not be deleted") {
		t.Errorf("merged %d cherry %d warns %v, want 2, 3 and one warning naming merged-1", res.merged, res.cherry, res.warns)
	}
	if anyGitForce(*calls) {
		t.Errorf("a git argv carried a force flag: %v", gitCalls(*calls))
	}
}

// TestBranchGCUnreadableBranchHoldsOnlyItself: a tip whose commit object is gone fails the
// batched read; the per-branch reads then hold that branch alone.
func TestBranchGCUnreadableBranchHoldsOnlyItself(t *testing.T) {
	work, _ := proofFixture(t, 2)
	sha := mustGit(t, work, "rev-parse", "unique-1")
	obj := filepath.Join(work, ".git", "objects", sha[:2], sha[2:])
	_ = os.Chmod(obj, 0o600)
	if err := os.Remove(obj); err != nil {
		t.Skipf("the tip is not a loose object: %v", err)
	}
	res := gcLocalBranches(newSweepCtx(work), work, false)
	if !branchExists(t, work, "unique-0") || res.cherry != 2 || res.merged != 2 || res.heldUnproven < 1 {
		t.Errorf("one unreadable branch changed the others' verdicts: %+v", res)
	}
}

// TestBranchGCStoreIdentity: a setting that changes how a diff is written starts a new store.
func TestBranchGCStoreIdentity(t *testing.T) {
	work, _ := proofFixture(t, 1)
	sc := newSweepCtx(work)
	before := openPatchStore(sc, work).path
	mustGit(t, work, "config", "diff.algorithm", "histogram")
	changed := openPatchStore(sc, work).path
	writeFile(t, filepath.Join(work, ".gitattributes"), "*.txt -diff\n")
	attrs := openPatchStore(sc, work).path
	if before == "" || before == changed || changed == attrs {
		t.Errorf("store paths %q, %q, %q must all differ", before, changed, attrs)
	}
}
