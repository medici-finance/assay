package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/reviewhome"
)

func finishedReview(t *testing.T) (string, reviewhome.Receipt, string) {
	t.Helper()
	work := newRepo(t)
	withEnv(t, work)
	r, admin := finishedReviewIn(t, work, "example-org/tracker", "tracker--pr-42")
	return work, r, admin
}

// finishedReviewIn is a confirmed review checkout cut from work whose PR and claim live in
// repo. A repo other than the fixture origin is the cross-repository dispatch: the checkout
// base's origin is not the PR's repository.
func finishedReviewIn(t *testing.T, work, repo, key string) (reviewhome.Receipt, string) {
	t.Helper()
	target, _ := openPRWorktree(t, work, "review-attempt")
	head := mustGit(t, target, "rev-parse", "HEAD")
	mustGit(t, target, "checkout", "--detach", head)
	ref := key + "@20261121T090000Z.0123456789ab"
	runKeyedIn(t, target, key, repo, deskkit.ClaimStoreForgeRef)
	mustGit(t, target, "config", "--worktree", "assay.dispatchRef", ref)
	mustGit(t, target, "config", "--worktree", "assay.reviewAttempt", ref)
	r := reviewhome.Receipt{Home: resolvePath(target), Repo: repo, PR: 42, Key: key, Attempt: ref, Head: head, Review: "review-17"}
	if err := r.Confirm(); err != nil {
		t.Fatal(err)
	}
	admin, _, err := r.Identity()
	if err != nil {
		t.Fatal(err)
	}
	return r, admin
}

// dropTrackingRef deletes every remote-tracking ref at the review head, as a review fetch
// that populated only FETCH_HEAD leaves it, so retirement needs the published PR head.
func dropTrackingRef(t *testing.T, work, head string) {
	t.Helper()
	for ref := range strings.FieldsSeq(mustGit(t, work, "for-each-ref", "--format=%(refname)", "--points-at", head, "refs/remotes/")) {
		mustGit(t, work, "update-ref", "-d", ref)
	}
}

func TestReviewRetirementWaitsForExitThenRetriesUnmerged(t *testing.T) {
	work, r, admin := finishedReview(t)
	old := time.Now().Add(-3 * time.Hour)
	if err := os.Chtimes(filepath.Join(admin, reviewhome.ReceiptFile), old, old); err != nil {
		t.Fatal(err)
	}
	plan := pruneOK(t, "--dry-run")
	if !strings.Contains(plan, "review_oldest=3h") {
		t.Fatal(plan)
	}
	if !strings.Contains(plan, "awaiting reviewer exit") || !strings.Contains(plan, "review_backlog=1") {
		t.Fatal(plan)
	}
	if code, _, _ := runCapBoth(t, []string{"remove", r.Home}); code == 0 {
		t.Fatal("explicit removal bypassed pending review")
	}
	if code, _, _ := runCapBoth(t, []string{"review-exited", r.Home, r.Key + "@20261121T090000Z.000000000000"}); code == 0 {
		t.Fatal("accepted another attempt's exit")
	}
	if _, err := os.Stat(filepath.Join(admin, reviewhome.ExitFile)); !os.IsNotExist(err) {
		t.Fatal("wrong attempt acknowledged")
	}
	// Save local ignored and untracked evidence, then finish while a reader still owns a lock.
	writeFile(t, filepath.Join(r.Home, "notes"), "review evidence")
	writeFile(t, filepath.Join(work, ".git", "info", "exclude"), "ignored-note\n")
	writeFile(t, filepath.Join(r.Home, "ignored-note"), "ignored evidence")
	bareLock(t, work, r.Home)
	rc, out, diag := runCapBoth(t, []string{"review-exited", r.Home, r.Attempt})
	if rc != 0 || !strings.Contains(out, "queued") {
		t.Fatalf("%d: %s %s", rc, out, diag)
	}
	plan = pruneOK(t, "--reclaim-stale-locks", "--lock-ttl", "1ns")
	assertLocked(t, work, r.Home, true)
	plan = pruneOK(t, "--reap-dead-sessions", "--no-singleton")
	assertLocked(t, work, r.Home, true)
	if !strings.Contains(plan, "review_backlog=1") || strings.Contains(plan, "review_backlog_bytes=0 ") {
		t.Fatal(plan)
	}
	mustGit(t, work, "worktree", "unlock", r.Home)
	for _, name := range []string{"notes", "ignored-note"} {
		if plan := pruneOK(t, "--no-singleton"); !strings.Contains(plan, "files require handoff") {
			t.Fatal(plan)
		}
		if err := os.Remove(filepath.Join(r.Home, name)); err != nil {
			t.Fatal(err)
		}
	}
	// A queued tree can become active again. The ordinary sweep applies its idle gate.
	if plan := pruneOK(t, "--no-singleton", "--min-idle", "1h"); !strings.Contains(plan, "inside the 1h") {
		t.Fatal(plan)
	}
	ageActivity(t, work, r.Home, 2*time.Hour)
	plan = pruneOK(t, "--min-idle", "1h", "--dry-run")
	if !strings.Contains(plan, "review_retired=1 review_backlog=0") {
		t.Fatal(plan)
	}
	assertExists(t, r.Home)
	plan = pruneOK(t, "--no-singleton", "--min-idle", "1h")
	if !strings.Contains(plan, "review_retired=1 review_backlog=0") {
		t.Fatal(plan)
	}
	gone(t, r.Home, plan)
	if _, err := os.Stat(admin); !os.IsNotExist(err) {
		t.Fatalf("registration survived: %v", err)
	}
}

func TestReviewRetirementRechecksAttemptHeadAndClaim(t *testing.T) {
	work, r, admin := finishedReview(t)
	if err := r.Acknowledge(admin); err != nil {
		t.Fatal(err)
	}
	holdClaim(t, work, r.Key)
	held := pruneOK(t, "--dry-run")
	if !strings.Contains(held, "cannot prove release") {
		t.Fatal(held)
	}
	mustGit(t, r.Home, "checkout", "--detach", "origin/main")
	held = pruneOK(t, "--reap-dead-sessions", "--no-singleton")
	if !strings.Contains(held, "HEAD changed") {
		t.Fatal(held)
	}
	assertExists(t, r.Home)
	mustGit(t, r.Home, "config", "--worktree", "assay.dispatchRef", r.Key+"@20261121T090000Z.000000000000")
	if err := r.Confirm(); err == nil {
		t.Fatal("reused path accepted old finish")
	}
}

func TestReviewExitedRetiresImmediatelyWhenEligible(t *testing.T) {
	work, r, _ := finishedReview(t)
	// A review fetch may populate only FETCH_HEAD, with no tracking ref for the PR.
	ref := mustGit(t, work, "for-each-ref", "--format=%(refname)", "--points-at", r.Head, "refs/remotes/origin/")
	mustGit(t, work, "update-ref", "-d", ref)
	mustGit(t, originBare(t, work), "update-ref", "refs/pull/42/head", r.Head)
	rc, out, diag := runCapBoth(t, []string{"review-exited", r.Home, r.Attempt})
	if rc != 0 || !strings.Contains(out, "review checkout retired") {
		t.Fatalf("%d %s %s", rc, out, diag)
	}
	gone(t, r.Home, diag)
}

func TestReviewRetirementRetriesFailedGitRemoval(t *testing.T) {
	_, r, admin := finishedReview(t)
	original := execCommand
	t.Cleanup(func() { execCommand = original })
	attempts := 0
	execCommand = func(name string, args ...string) *exec.Cmd {
		if name == "git" && len(args) >= 4 && slices.Equal(args[len(args)-4:], []string{"worktree", "remove", "--", r.Home}) {
			attempts++
			if attempts == 1 {
				return exec.Command("git", "not-a-command")
			}
		}
		return original(name, args...)
	}
	rc, out, diag := runCapBoth(t, []string{"review-exited", r.Home, r.Attempt})
	if rc != 0 || !strings.Contains(out, "queued") || attempts != 1 {
		t.Fatalf("failed removal: %d %s %s", rc, out, diag)
	}
	if _, err := os.Stat(filepath.Join(admin, reviewhome.ExitFile)); err != nil {
		t.Fatal(err)
	}
	plan := pruneOK(t, "--no-singleton")
	if attempts != 2 || !strings.Contains(plan, "review_retired=1 review_backlog=0") {
		t.Fatal(plan)
	}
	gone(t, r.Home, plan)
	rc, out, diag = runCapBoth(t, []string{"review-exited", r.Home, r.Attempt})
	if rc != 0 || !strings.Contains(out, "already absent") {
		t.Fatalf("duplicate exit after removal: %d %s %s", rc, out, diag)
	}
}

// The review checkout's configuration is written by the reviewer, which reads untrusted PR
// content. Retirement reads the checkout's index (ls-files, status, and the status Git's own
// `worktree remove` starts), and those reads load the per-worktree config.worktree. A key in
// it can name a program: core.fsmonitor directly, or a clean filter that status runs on a
// stat-dirty tracked file. Retirement holds such a checkout without running the program, from
// the desk's review-exited and from every supervisor prune, and retires it once only
// data-only keys remain.
func TestReviewRetirementRunsNoConfiguredProgram(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the probe program is a POSIX shell script")
	}
	type probe struct {
		name string
		arm  func(t *testing.T, home, script string) []string // returns the keys to unset
	}
	probes := []probe{
		{"fsmonitor", func(t *testing.T, home, script string) []string {
			mustGit(t, home, "config", "--worktree", "core.fsmonitor", script)
			return []string{"core.fsmonitor"}
		}},
		{"clean-filter", func(t *testing.T, home, script string) []string {
			attrs := filepath.Join(t.TempDir(), "attributes")
			writeFile(t, attrs, "* filter=probe\n")
			mustGit(t, home, "config", "--worktree", "core.attributesFile", attrs)
			mustGit(t, home, "config", "--worktree", "filter.probe.clean", script)
			// One tracked file whose stat data no longer matches the index: status hashes it,
			// through the clean filter, to learn the content is unchanged.
			tracked := strings.Split(strings.TrimSpace(mustGit(t, home, "ls-files")), "\n")[0]
			past := time.Now().Add(-48 * time.Hour)
			if err := os.Chtimes(filepath.Join(home, tracked), past, past); err != nil {
				t.Fatal(err)
			}
			return []string{"core.attributesFile", "filter.probe.clean"}
		}},
	}
	for _, p := range probes {
		for _, via := range []string{"review-exited", "prune"} {
			t.Run(p.name+"/"+via, func(t *testing.T) {
				_, r, admin := finishedReview(t)
				dir := t.TempDir()
				marker := filepath.Join(dir, "ran")
				script := filepath.Join(dir, "program")
				writeFile(t, script, "#!/bin/sh\necho ran >> '"+marker+"'\ncat\n")
				if err := os.Chmod(script, 0o755); err != nil {
					t.Fatal(err)
				}
				keys := p.arm(t, r.Home, script)
				if via == "review-exited" {
					rc, stdout, diag := runCapBoth(t, []string{"review-exited", r.Home, r.Attempt})
					if rc != 0 || !strings.Contains(stdout, "queued for prune") || !strings.Contains(stdout, "per-worktree configuration sets") {
						t.Fatalf("%d %s %s", rc, stdout, diag)
					}
				} else {
					if err := r.Acknowledge(admin); err != nil {
						t.Fatal(err)
					}
					out := pruneOK(t, "--no-singleton")
					if !strings.Contains(out, "review_retired=0 review_backlog=1") || !strings.Contains(out, "per-worktree configuration sets") {
						t.Fatal(out)
					}
				}
				assertExists(t, r.Home)
				if ran, err := os.ReadFile(marker); !os.IsNotExist(err) {
					t.Fatalf("retirement ran the checkout's configured program: %q (%v)", ran, err)
				}
				// Only data-only keys left: the next sweep retires it, still running nothing.
				for _, k := range keys {
					mustGit(t, r.Home, "config", "--worktree", "--unset", k)
				}
				plan := pruneOK(t, "--no-singleton")
				if !strings.Contains(plan, "review_retired=1 review_backlog=0") {
					t.Fatal(plan)
				}
				gone(t, r.Home, plan)
				if ran, err := os.ReadFile(marker); !os.IsNotExist(err) {
					t.Fatalf("retirement ran the checkout's configured program: %q (%v)", ran, err)
				}
			})
		}
	}
}

func TestDataOnlyWorktreeKeys(t *testing.T) {
	for _, k := range []string{"user.name", "user.email", "assay.runkey", "assay.dispatchRef", "assay.reviewattempt", "assay.claimrepo", "assay.claimstore", "assay.handoffsourceref"} {
		if !reviewhome.DataOnlyWorktreeKey(k) {
			t.Errorf("%s: want data-only", k)
		}
	}
	for _, k := range []string{"core.fsmonitor", "core.attributesfile", "filter.x.clean", "filter.x.process", "include.path", "includeif.gitdir:/x.path", "core.hookspath", "assay.", "assayx.key", "credential.helper"} {
		if reviewhome.DataOnlyWorktreeKey(k) {
			t.Errorf("%s: want held", k)
		}
	}
}

// A cross-repository review: the checkout base's origin is not the PR's repository. The
// open-PR head proof must ask the repository the claim was taken in, never origin.
func TestReviewHeadProofReadsTheReceiptRepository(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	tracking := trackingRepo(t, work)
	r, _ := finishedReviewIn(t, work, "other-org/tracking", "tracking--pr-42")
	dropTrackingRef(t, work, r.Head)
	// origin advertises the same number with this commit; it is not the PR's repository.
	mustGit(t, work, "push", "--quiet", "origin", r.Head+":refs/pull/42/head")
	rc, out, diag := runCapBoth(t, []string{"review-exited", r.Home, r.Attempt})
	if rc != 0 || !strings.Contains(out, "queued") || !strings.Contains(out, "no longer advertises") {
		t.Fatalf("head proof read origin, not other-org/tracking: %d %s %s", rc, out, diag)
	}
	assertExists(t, r.Home)
	// The PR's own repository advertises the confirmed head: the next sweep retires it.
	mustGit(t, work, "push", "--quiet", tracking, r.Head+":refs/pull/42/head")
	plan := pruneOK(t, "--no-singleton")
	if !strings.Contains(plan, "review_retired=1 review_backlog=0") {
		t.Fatal(plan)
	}
	gone(t, r.Home, plan)
}

// No remote-tracking ref and no advertised PR head: the commit may exist only here, so the
// checkout is held.
func TestReviewHeadProofHoldsAnUnpublishedHead(t *testing.T) {
	work, r, _ := finishedReview(t)
	dropTrackingRef(t, work, r.Head)
	rc, out, diag := runCapBoth(t, []string{"review-exited", r.Home, r.Attempt})
	if rc != 0 || !strings.Contains(out, "queued") || !strings.Contains(out, "no longer advertises") {
		t.Fatalf("%d %s %s", rc, out, diag)
	}
	assertExists(t, r.Home)
}

// The backlog size walk is bounded per sweep: a tree the budget cannot finish is
// counted as unknown size and adds no partial bytes.
func TestReviewBacklogSizeWalkIsBounded(t *testing.T) {
	old := reviewSizeBudget
	t.Cleanup(func() { reviewSizeBudget = old })
	reviewSizeBudget = 6
	root := t.TempDir()
	small, large := filepath.Join(root, "small"), filepath.Join(root, "large")
	for i, dir := range []string{small, large} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		n := 2 + 8*i
		for j := 0; j < n; j++ {
			if err := os.WriteFile(filepath.Join(dir, "f"+strconv.Itoa(j)), []byte("abcd"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	var b reviewBacklog
	now := time.Now()
	b.hold(small, nil, now)
	b.hold(large, nil, now)
	if b.pending != 2 || b.bytes != 8 || b.unknownSize != 1 {
		t.Fatalf("pending=%d bytes=%d unknownSize=%d; want 2, 8 and 1", b.pending, b.bytes, b.unknownSize)
	}
	if b.walked > reviewSizeBudget {
		t.Fatalf("walked %d entries past a budget of %d", b.walked, reviewSizeBudget)
	}
}
