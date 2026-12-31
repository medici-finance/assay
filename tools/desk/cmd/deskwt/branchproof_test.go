package main

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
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
		if reads++; reads == 1 { // the branches are listed, nothing is judged yet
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

// TestBranchGCReadsHoldersLast: what is left to do between the holder read and the deletes is the
// commit alone. Every ref of the batch is already locked and checked when the holders are read,
// so a branch that a worktree took before that is seen, and then holds only itself.
func TestBranchGCReadsHoldersLast(t *testing.T) {
	work, calls := proofFixture(t, 3)
	locked := func(branch string) bool {
		_, err := os.Stat(filepath.Join(work, ".git", "refs", "heads", branch+".lock"))
		return err == nil
	}
	real, reads := listBranchHolders, 0
	listBranchHolders = func(dir string) (map[string]string, error) {
		held, err := real(dir)
		switch reads++; reads {
		case 1: // seen by no read before the deletes
			mustGit(t, work, "worktree", "add", "-q", filepath.Join(t.TempDir(), "late"), "merged-1")
		case 2:
			for _, b := range []string{"merged-0", "merged-1", "merged-2", "squashed-0", "squashed-2"} {
				if !locked(b) {
					t.Errorf("%s was not locked yet when the holders were read", b)
				}
			}
		}
		return held, err
	}
	t.Cleanup(func() { listBranchHolders = real })
	res := gcLocalBranches(newSweepCtx(work), work, false)
	if !branchExists(t, work, "merged-1") || locked("merged-1") {
		t.Fatal("a branch that a worktree took during the sweep was deleted, or left locked")
	}
	if res.merged != 2 || res.cherry != 3 || res.checkedOut != 1 || len(res.warns) != 0 {
		t.Errorf("merged %d cherry %d checked out %d warns %v, want 2, 3, 1 and none", res.merged, res.cherry, res.checkedOut, res.warns)
	}
	if anyGitForce(*calls) {
		t.Errorf("a git argv carried a force flag: %v", gitCalls(*calls))
	}
}

// TestBranchGCUnreadHoldersKeepEveryBranch: who holds what cannot be read just before the
// deletes, so nothing goes, and each branch says why.
func TestBranchGCUnreadHoldersKeepEveryBranch(t *testing.T) {
	work, _ := proofFixture(t, 2)
	real, reads := listBranchHolders, 0
	listBranchHolders = func(dir string) (map[string]string, error) {
		if reads++; reads > 1 {
			return nil, errors.New("unreadable")
		}
		return real(dir)
	}
	t.Cleanup(func() { listBranchHolders = real })
	res := gcLocalBranches(newSweepCtx(work), work, false)
	if len(res.deleted) != 0 || res.collected() != 0 || len(res.warns) != 4 || !strings.Contains(res.warns[0], "could not be re-read before its delete (left in place)") {
		t.Errorf("deleted %v, warnings %v, want none deleted and four warnings", res.deleted, res.warns)
	}
}

// TestBranchGCSymbolicBranchIsJudgedInItsTurn: a branch that only points at another one says
// nothing once that one is gone. It is kept, with the warning, as when branches went one by one.
func TestBranchGCSymbolicBranchIsJudgedInItsTurn(t *testing.T) {
	work, _ := proofFixture(t, 2)
	mustGit(t, work, "symbolic-ref", "refs/heads/zz-link", "refs/heads/squashed-0") // after its target
	mustGit(t, work, "symbolic-ref", "refs/heads/aa-link", "refs/heads/squashed-1") // before it
	res := gcLocalBranches(newSweepCtx(work), work, false)
	if _, err := os.Lstat(filepath.Join(work, ".git", "refs", "heads", "zz-link")); err != nil {
		t.Errorf("the link whose target went first was deleted: %v", err)
	}
	if want := []string{"aa-link", "merged-0", "merged-1", "squashed-0", "squashed-1"}; !slices.Equal(res.deleted, want) {
		t.Errorf("deleted %v, want %v", res.deleted, want)
	}
	if len(res.warns) != 1 || !strings.Contains(res.warns[0], "branch zz-link was proven cherry-clean but its ref could not be deleted (left in place)") {
		t.Errorf("warnings %v, want one that names zz-link", res.warns)
	}
}

// TestBranchGCStoreIdentity: whatever changes how a diff is written starts a new store.
func TestBranchGCStoreIdentity(t *testing.T) {
	work, _ := proofFixture(t, 1)
	conf := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", conf)
	writeFile(t, filepath.Join(work, "a", "b", "c.txt"), "x\n")
	mustGit(t, work, "add", "a")
	mustGit(t, work, "commit", "-m", "a folder")
	sc := newSweepCtx(work)
	seen := map[string]string{}
	step := func(what string, change func()) {
		change()
		path := openPatchStore(sc, work).path
		if was, old := seen[path]; old || path == "" {
			t.Errorf("after %s the store is at %q, as after %s", what, path, was)
		}
		seen[path] = what
		if again := openPatchStore(sc, work).path; again != path {
			t.Errorf("after %s the store moved with nothing changed", what)
		}
	}
	attrs := func(at, text string) func() { return func() { writeFile(t, at, text) } }
	nested := filepath.Join(work, "a", "b", ".gitattributes")
	step("nothing", func() {})
	step("a diff setting", func() { mustGit(t, work, "config", "diff.algorithm", "histogram") })
	step("root attributes", attrs(filepath.Join(work, ".gitattributes"), "*.txt -diff\n"))
	step("a folder's attributes, not tracked", attrs(nested, "*.txt -diff\n"))
	step("the attributes of a folder that holds only folders", attrs(filepath.Join(work, "a", ".gitattributes"), "*.txt text\n"))
	step("tracked attributes", func() { mustGit(t, work, "add", nested) })
	step("tracked attributes missing from the checkout", func() { _ = os.Remove(nested) })
	step("the repository's attributes", attrs(filepath.Join(work, ".git", "info", "attributes"), "*.md -diff\n"))
	step("the operator's attributes", attrs(filepath.Join(conf, "git", "attributes"), "*.md -diff\n"))
	own := filepath.Join(t.TempDir(), "own")
	step("another attributes file", func() { writeFile(t, own, "*.c -diff\n"); mustGit(t, work, "config", "core.attributesFile", own) })
	step("its text", attrs(own, "*.h -diff\n"))
	step("a replaced commit", func() { mustGit(t, work, "replace", "HEAD", "HEAD~1") })
	step("a week", func() {
		sweepNow = func() time.Time { return time.Now().AddDate(0, 0, 7) }
		t.Cleanup(func() { sweepNow = time.Now })
	})
}

// TestBranchGCAttributesOfAFolderAppear: main lands a branch's change together with attributes
// that change how it is diffed. The answers kept from before no longer match, and the branch is
// collected as it is by a sweep that kept nothing.
func TestBranchGCAttributesOfAFolderAppear(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	mustGit(t, work, "checkout", "-q", "-b", "topic")
	writeFile(t, filepath.Join(work, "gen", "lock.txt"), "one\ntwo\n")
	mustGit(t, work, "add", "gen")
	mustGit(t, work, "commit", "-m", "lock")
	mustGit(t, work, "checkout", "-q", "main")
	if res := gcPlan(t, work, true); res.heldUnique != 1 {
		t.Fatalf("before the change landed: %+v", res)
	}
	landOnMain(t, work, "gen/.gitattributes", "lock.txt -diff\n")
	landOnMain(t, work, "gen/lock.txt", "one\ntwo\n")
	for range 2 {
		if res := gcPlan(t, work, true); res.cherry != 1 || res.heldUnique != 0 {
			t.Fatalf("after it landed the branch is still held: %+v", res)
		}
	}
}
