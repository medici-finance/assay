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

// gcPlanKept is gcPlan as a dry run, followed by what a live sweep does besides deleting: it keeps
// the answers. A dry run keeps none.
func gcPlanKept(t *testing.T, work string) branchGCResult {
	t.Helper()
	res := gcPlan(t, work, true)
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
	if _, err := p.mainline(work); err != nil {
		t.Fatal(err)
	}
	p.save()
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
	gcPlanKept(t, work)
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
	gcPlanKept(t, work) // writes a true store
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
	step("a colour setting", func() { mustGit(t, work, "config", "color.ui", "always") })
	step("a submodule's setting", func() { mustGit(t, work, "config", "submodule.x.ignore", "all") })
	step("a setting nobody has listed", func() { mustGit(t, work, "config", "i18n.logOutputEncoding", "UTF-16") })
	step("a pager", func() { t.Setenv("GIT_PAGER_IN_USE", "1"); t.Setenv("TERM", "xterm") })
	step("another terminal under the pager", func() { t.Setenv("TERM", "dumb") })
	modules := filepath.Join(work, ".gitmodules")
	step(".gitmodules, not tracked", attrs(modules, "[submodule \"x\"]\n\tpath = x\n"))
	step("tracked .gitmodules", func() { mustGit(t, work, "add", modules) })
	step("committed .gitmodules", func() { mustGit(t, work, "commit", "-m", "modules") })
	step("a folder that is not tracked", attrs(filepath.Join(work, "new", ".gitattributes"), "*.txt -diff\n"))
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
	step("another commit under a replacement", func() { mustGit(t, work, "commit", "--allow-empty", "-m", "next") })
	step("a week", func() {
		sweepNow = func() time.Time { return time.Now().AddDate(0, 0, 7) }
		t.Cleanup(func() { sweepNow = time.Now })
	})

	// What changes from day to day and shapes no diff leaves the store where it is.
	path := openPatchStore(sc, work).path
	for _, key := range []string{"branch.x.remote", "remote.x.url", "user.name", "assay.runKey"} {
		mustGit(t, work, "config", key, "y")
	}
	if got := openPatchStore(sc, work).path; got != path {
		t.Error("settings that shape no diff started a new store")
	}
	// A diff that shows a submodule's own history depends on more than can be told here.
	mustGit(t, work, "config", "diff.submodule", "log")
	if got := openPatchStore(sc, work).path; got != "" {
		t.Errorf("with diff.submodule=log the store is at %q, want none", got)
	}
	mustGit(t, work, "config", "--unset", "diff.submodule")
	// These name what git also reads; it can change under the same name.
	mustGit(t, work, "config", "attr.tree", "main")
	if got := openPatchStore(sc, work).path; got != "" {
		t.Errorf("with attr.tree set the store is at %q, want none", got)
	}
	mustGit(t, work, "config", "--unset", "attr.tree")
	for _, file := range []string{"~root" + "/attributes", "~", "%(prefix)/etc/attributes", ":(optional)attributes"} {
		mustGit(t, work, "config", "core.attributesFile", file)
		if got := openPatchStore(sc, work).path; got != "" {
			t.Errorf("with core.attributesFile=%s the store is at %q, want none", file, got)
		}
	}
	mustGit(t, work, "config", "core.attributesFile", own)
	inner := filepath.Join(work, "a", "inner")
	mustGit(t, work, "init", "-q", inner)
	if got := openPatchStore(sc, work).path; got != "" {
		t.Errorf("with a repository nested in the checkout the store is at %q, want none", got)
	}
	_ = os.RemoveAll(inner)
	mustGit(t, work, "worktree", "add", "-q", "--detach", filepath.Join(work, ".claude", "worktrees", "w"))
	if got := openPatchStore(sc, work).path; got != path {
		t.Errorf("with a worktree where deskwt puts them the store is at %q, want %q", got, path)
	}
	for _, name := range elsewhereEnv {
		t.Setenv(name, "x")
		if got := openPatchStore(sc, work).path; got != "" {
			t.Errorf("with %s set the store is at %q, want none", name, got)
		}
		_ = os.Unsetenv(name)
	}
	if got := openPatchStore(sc, work).path; got != path {
		t.Errorf("with all of them unset the store is at %q, want %q", got, path)
	}
}

// TestBranchGCAttributesOfANamedTree: git can take its attributes from a tree named in a setting.
// A branch held under what that tree said is collected once its change has landed and the tree has
// moved on, as it is by a sweep that kept nothing.
func TestBranchGCAttributesOfANamedTree(t *testing.T) {
	for name, use := range map[string]func(t *testing.T, work string){
		"attr.tree":       func(t *testing.T, work string) { mustGit(t, work, "config", "attr.tree", "refs/attrs") },
		"GIT_ATTR_SOURCE": func(t *testing.T, _ string) { t.Setenv("GIT_ATTR_SOURCE", "refs/attrs") },
	} {
		t.Run(name, func(t *testing.T) {
			work := newRepo(t)
			withEnv(t, work)
			t.Setenv("XDG_CACHE_HOME", t.TempDir())
			mustGit(t, work, "checkout", "-q", "-b", "plain")
			mustGit(t, work, "commit", "--allow-empty", "-m", "no attributes")
			mustGit(t, work, "checkout", "-q", "-b", "marked")
			writeFile(t, filepath.Join(work, ".gitattributes"), "*.txt -diff\n")
			mustGit(t, work, "add", ".gitattributes")
			mustGit(t, work, "commit", "-m", "attributes")
			mustGit(t, work, "update-ref", "refs/attrs", "marked")
			mustGit(t, work, "checkout", "-q", "-b", "topic", "main")
			writeFile(t, filepath.Join(work, "z.txt"), "one\ntwo\n")
			mustGit(t, work, "add", "z.txt")
			mustGit(t, work, "commit", "-m", "topic")
			mustGit(t, work, "checkout", "-q", "main")
			use(t, work)
			if got := mustGit(t, work, "check-attr", "diff", "z.txt"); !strings.HasSuffix(got, ": unset") {
				t.Skipf("this git takes no attributes from there: %s", got)
			}
			gcPlanKept(t, work)
			mustGit(t, work, "update-ref", "refs/attrs", "plain")
			landOnMain(t, work, "z.txt", "one\ntwo\n")
			res := gcPlan(t, work, true)
			for _, v := range res.plan {
				if v.name == "topic" && !v.collect {
					t.Errorf("topic is still held: %s", v.reason)
				}
			}
		})
	}
}

// TestBranchGCOddSweepLeavesNothingBehind: a sweep whose diffs are coloured proves nothing. The
// next plain sweep collects what one that kept nothing collects.
func TestBranchGCOddSweepLeavesNothingBehind(t *testing.T) {
	for name, odd := range map[string]func(t *testing.T, work string) (undo func()){
		"color.ui": func(t *testing.T, work string) func() {
			mustGit(t, work, "config", "color.ui", "always")
			return func() { mustGit(t, work, "config", "--unset", "color.ui") }
		},
		"color.diff": func(t *testing.T, work string) func() {
			mustGit(t, work, "config", "color.diff", "always")
			return func() { mustGit(t, work, "config", "--unset", "color.diff") }
		},
		"pager": func(t *testing.T, _ string) func() {
			t.Setenv("TERM", "xterm")
			t.Setenv("GIT_PAGER_IN_USE", "1")
			return func() { _ = os.Unsetenv("GIT_PAGER_IN_USE") }
		},
	} {
		t.Run(name, func(t *testing.T) {
			work, _ := proofFixture(t, 1)
			undo := odd(t, work)
			if res := gcPlanKept(t, work); res.cherry != 0 {
				t.Fatalf("a coloured diff proved %d branches, the case tests nothing", res.cherry)
			}
			undo()
			if res := gcPlan(t, work, true); res.cherry != 1 || res.heldUnique != 1 {
				t.Errorf("after the coloured sweep a plain one collects %d and holds %d, want 1 and 1", res.cherry, res.heldUnique)
			}
		})
	}
}

// TestBranchGCMissingObjectIsNotAnswered: a file of the mainline's history is gone from the object
// store. A kept answer would hide that; the sweep says could-not-check, as one that kept nothing
// does, and collects only what needs no diff.
func TestBranchGCMissingObjectIsNotAnswered(t *testing.T) {
	work, _ := proofFixture(t, 2)
	gcPlanKept(t, work)
	gone := mustGit(t, work, "rev-parse", "main:second-0.txt")
	obj := filepath.Join(work, ".git", "objects", gone[:2], gone[2:])
	_ = os.Chmod(obj, 0o600)
	if err := os.Remove(obj); err != nil {
		t.Fatal(err)
	}
	kept := gcLocalBranches(newSweepCtx(work), work, true)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	fresh := gcLocalBranches(newSweepCtx(work), work, true)
	if kept.cherry != 0 || kept.merged != 2 || len(kept.warns) != 1 || !strings.Contains(kept.warns[0], "could-not-check: the mainline patch-id set could not be built") {
		t.Errorf("with an object missing: %d cherry-clean, %d merged, warnings %v; want 0, 2 and could-not-check", kept.cherry, kept.merged, kept.warns)
	}
	if !slices.Equal(kept.plan, fresh.plan) || !slices.Equal(kept.warns, fresh.warns) {
		t.Errorf("a filled store changed the answer:\nfilled %+v\nempty  %+v", kept, fresh)
	}
}

// TestBranchGCReadsALogInAnotherEncoding: git writes its log in UTF-16 when told to, a `commit`
// line that patch-id cannot read. The proofs are the same.
func TestBranchGCReadsALogInAnotherEncoding(t *testing.T) {
	work, _ := proofFixture(t, 2)
	mustGit(t, work, "config", "i18n.logOutputEncoding", "UTF-16")
	for range 2 {
		if res := gcPlanKept(t, work); res.cherry != 2 || res.heldUnique != 2 {
			t.Errorf("%d cherry-clean and %d with unique work, want 2 and 2", res.cherry, res.heldUnique)
		}
	}
}

// TestBranchGCKeptAnswerOutlivesGrowth: git shortens the blob names in a diff to a length that
// grows with the repository, and the patch-id of a binary change includes them. A branch kept
// before the repository grew is still recognised when its change lands after.
func TestBranchGCKeptAnswerOutlivesGrowth(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	mustGit(t, work, "checkout", "-q", "-b", "topic")
	writeFile(t, filepath.Join(work, "pic"), "\x00\x01")
	mustGit(t, work, "add", "pic")
	mustGit(t, work, "commit", "-m", "picture")
	mustGit(t, work, "checkout", "-q", "main")
	if res := gcPlanKept(t, work); res.heldUnique != 1 {
		t.Fatalf("before the change landed: %+v", res)
	}
	short := mustGit(t, work, "rev-parse", "--short", "topic")
	var blobs strings.Builder
	for i := range 70000 {
		body := fmt.Sprintf("o%d\n", i)
		fmt.Fprintf(&blobs, "blob\ndata %d\n%s", len(body), body)
	}
	grow := execCommand("git", "fast-import", "--quiet")
	grow.Dir, grow.Stdin = work, strings.NewReader(blobs.String())
	if out, err := grow.CombinedOutput(); err != nil {
		t.Fatalf("git fast-import: %v\n%s", err, out)
	}
	if now := mustGit(t, work, "rev-parse", "--short", "topic"); len(now) == len(short) {
		t.Fatalf("git still shortens to %d digits, the case tests nothing", len(now))
	}
	landOnMain(t, work, "pic", "\x00\x01")
	if res := gcPlan(t, work, true); res.cherry != 1 {
		t.Errorf("after it landed the branch is still held: %+v", res)
	}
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
	if res := gcPlanKept(t, work); res.heldUnique != 1 {
		t.Fatalf("before the change landed: %+v", res)
	}
	landOnMain(t, work, "gen/.gitattributes", "lock.txt -diff\n")
	landOnMain(t, work, "gen/lock.txt", "one\ntwo\n")
	for range 2 {
		if res := gcPlanKept(t, work); res.cherry != 1 || res.heldUnique != 0 {
			t.Fatalf("after it landed the branch is still held: %+v", res)
		}
	}
}

// everyFile is what is under root: each path with its mode, time and content.
func everyFile(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(root, func(path string, _ os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		files[path] = fmt.Sprint(info.Mode(), info.ModTime().UnixNano())
		if info.Mode().IsRegular() {
			body, err := os.ReadFile(path)
			files[path] += " " + string(body)
			return err
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// TestBranchGCDryRunWritesNothing: a dry run may read the answers that were kept, and leaves the
// cache directory and the repository exactly as they were, whether or not anything was kept and
// whether or not it worked out something new.
func TestBranchGCDryRunWritesNothing(t *testing.T) {
	work, calls := proofFixture(t, 2)
	cache := os.Getenv("XDG_CACHE_HOME")
	dryRun := func(when string) {
		t.Helper()
		cached, repo := everyFile(t, cache), everyFile(t, work)
		resetCalls(calls)
		if plan := pruneOK(t, "--dry-run"); !strings.Contains(plan, "COLLECT branch squashed-1") {
			t.Fatalf("%s: the plan collects nothing:\n%s", when, plan)
		}
		if !maps.Equal(everyFile(t, cache), cached) {
			t.Errorf("%s: a dry run wrote to the cache directory", when)
		}
		if !maps.Equal(everyFile(t, work), repo) {
			t.Errorf("%s: a dry run wrote to the repository", when)
		}
	}
	dryRun("nothing kept")
	all := countVerb(*calls, "patch-id")
	gcPlanKept(t, work)
	if len(everyFile(t, cache)) < 4 {
		t.Fatal("nothing was kept, the case tests nothing")
	}
	dryRun("answers kept")
	if n := countVerb(*calls, "patch-id"); n != 1 || all < 2 {
		t.Errorf("%d diff pipelines with answers kept and %d without, want 1 and more", n, all)
	}
	landOnMain(t, work, "later.txt", "later\n")
	dryRun("a commit nobody has diffed yet")
}
