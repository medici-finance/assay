package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// countBaseReads counts the two ways a sweep reads origin from a base's config: git's own
// resolution (`git remote get-url --all origin`) and the parse in this process.
func countBaseReads(t *testing.T, calls *[][]string) (git, parsed func() int) {
	t.Helper()
	real, n := readOrigin, 0
	readOrigin = func(dir string) (string, string, error) { n++; return real(dir) }
	t.Cleanup(func() { readOrigin = real })
	git = func() (k int) {
		for _, c := range gitCalls(*calls) {
			if slices.Equal(c[1:], []string{"remote", "get-url", "--all", "origin"}) {
				k++
			}
		}
		return k
	}
	return git, func() int { return n }
}

// provisionedReviews is n finished, acknowledged review checkouts of repo, each with a key that
// has to be compared with the transport deskwt provisions from the checkout base.
func provisionedReviews(t *testing.T, work, repo, stream string, n int) (homes []string) {
	t.Helper()
	for i := range n {
		landOnMain(t, work, "mainline.txt", fmt.Sprintf("before review %d\n", i)) // the next line marches past it
		r, admin := finishedReviewAt(t, work, fmt.Sprintf("review-%d", i), repo, stream+"--pr-42")
		mustGit(t, r.Home, "config", "--worktree", "credential.helper", "")
		if err := r.Acknowledge(admin); err != nil {
			t.Fatal(err)
		}
		homes = append(homes, r.Home)
	}
	return homes
}

// otherService is an origin for which deskwt provisions no transport.
const otherService = "https://example.invalid:444/example-org/tracker.git"

// However many checkouts a sweep compares with their base, it works the transport out once, and
// reads the origin their claims were taken in once. The next sweep does it again.
func TestSweepReadsABaseOnce(t *testing.T) {
	work := newRepo(t)
	calls := withEnv(t, work)
	provisionedReviews(t, work, "example-org/tracker", "tracker", 4)
	git, parsed := countBaseReads(t, calls)
	for sweep := 1; sweep <= 2; sweep++ {
		resetCalls(calls)
		before := parsed()
		plan := pruneOK(t, "--dry-run")
		if !strings.Contains(plan, "review_would_retire=4 review_backlog=0") {
			t.Fatal(plan)
		}
		if g, p := git(), parsed()-before; g != 1 || p != 1 {
			t.Errorf("sweep %d over 4 review checkouts asked git for origin %d times and parsed the config %d times, want 1 and 1", sweep, g, p)
		}
	}
	// An origin that no transport can be derived from is not asked again either, and holds every
	// checkout.
	mustGit(t, work, "config", "remote.origin.url", otherService)
	resetCalls(calls)
	plan := pruneOK(t, "--dry-run")
	if n := strings.Count(plan, "provisions from this checkout base cannot be derived"); n != 4 {
		t.Errorf("%d checkouts held for an origin on another service, want 4:\n%s", n, plan)
	}
	if g := git(); g != 1 {
		t.Errorf("git was asked %d times for an origin it has answered for, want 1", g)
	}
}

// The answers for one base say nothing about another.
func TestSweepKeepsBasesApart(t *testing.T) {
	work, other := newRepo(t), newRepo(t)
	withEnv(t, work)
	mustGit(t, other, "remote", "set-url", "origin", "https://github.com/example-org/other.git")
	sc := newSweepCtx(work)
	for range 2 {
		if mine, err := sc.roleTransport(work); err != nil || mine.helperKey != "" {
			t.Errorf("the first base's transport names %q (%v), want no helper", mine.helperKey, err)
		}
		if theirs, err := sc.roleTransport(other); err != nil || theirs.helperKey != roleHelperKey("github.com") {
			t.Errorf("the second base's transport names %q (%v)", theirs.helperKey, err)
		}
	}
}

// The last check of a review checkout before its removal looks at the base's config as it is then.
// Here it changes while the check before that one is still running.
func TestReviewRetirementLastCheckIsLive(t *testing.T) {
	for name, set := range map[string][]string{
		"origin":    {"remote.origin.url", otherService},
		"insteadOf": {"url.https://example.invalid:444/.insteadOf", ""}, // the fixture's origin, filled in below
	} {
		t.Run(name, func(t *testing.T) {
			work := newRepo(t)
			withEnv(t, work)
			home := provisionedReviews(t, work, "example-org/tracker", "tracker", 1)[0]
			config := filepath.Join(mustGit(t, home, "rev-parse", "--absolute-git-dir"), "config.worktree")
			before, err := os.ReadFile(config)
			if err != nil {
				t.Fatal(err)
			}
			value := set[1]
			if value == "" {
				value = originBare(t, work)
			}
			real, statuses := execCommand, 0
			execCommand = func(name string, args ...string) *exec.Cmd {
				if slices.Contains(args, "status") {
					if statuses++; statuses == 2 {
						mustGit(t, work, "config", set[0], value)
					}
				}
				return real(name, args...)
			}
			t.Cleanup(func() { execCommand = real })
			plan := pruneOK(t, "--no-singleton", "--no-branches")
			if statuses < 2 {
				t.Fatalf("the checkout was looked at %d times, the case tests nothing:\n%s", statuses, plan)
			}
			if !strings.Contains(plan, "provisions from this checkout base cannot be derived") || !strings.Contains(plan, "review_retired=0 review_backlog=1") {
				t.Errorf("a checkout went on what its base's config said before:\n%s", plan)
			}
			assertExists(t, home)
			if after, err := os.ReadFile(config); err != nil || string(after) != string(before) {
				t.Errorf("the held checkout's config.worktree is %q (%v), want it back as it was", after, err)
			}
		})
	}
}

// listInOrder makes `git worktree list --porcelain` name the given worktrees last, in this order.
func listInOrder(t *testing.T, work string, homes ...string) {
	t.Helper()
	real, file := execCommand, filepath.Join(t.TempDir(), "list")
	execCommand = func(name string, args ...string) *exec.Cmd {
		if !slices.Equal(args, []string{"worktree", "list", "--porcelain"}) {
			return real(name, args...)
		}
		place := func(entry string) int {
			path, _, _ := strings.Cut(strings.TrimPrefix(entry, "worktree "), "\n")
			return slices.Index(homes, resolvePath(path))
		}
		entries := strings.Split(mustGit(t, work, args...), "\n\n")
		slices.SortStableFunc(entries, func(a, b string) int { return place(a) - place(b) })
		writeFile(t, file, strings.Join(entries, "\n\n")+"\n\n")
		return exec.Command("cat", file)
	}
	t.Cleanup(func() { execCommand = real })
}

// The operator's hook runs between the first check of a finished review and its removal. What it
// does to the base's config counts for that checkout and for every later one of the sweep.
func TestReviewRetirementSeesWhatTheHookChanged(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	trackingRepo(t, work) // the claims live in a repository of their own, so origin can go meanwhile
	homes := provisionedReviews(t, work, "other-org/tracking", "tracking", 2)
	plantHooks(t, "before_remove: git -C '"+work+"' config remote.origin.url "+otherService+"\n")
	plan := pruneOK(t, "--no-singleton")
	if n := strings.Count(plan, "provisions from this checkout base cannot be derived"); n != 2 || !strings.Contains(plan, "review_retired=0 review_backlog=2") {
		t.Errorf("%d of 2 checkouts held after the hook changed the base's origin:\n%s", n, plan)
	}
	for _, home := range homes {
		assertExists(t, home)
	}
}

// What the hook of an ordinary removal changed counts for the review checkouts after it.
func TestSweepForgetsTheTransportAfterAHook(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the order of the worktrees is given by cat")
	}
	work := newRepo(t)
	withEnv(t, work)
	plain := addWorktree(t, "plain")
	homes := provisionedReviews(t, work, "other-org/tracking", "tracking", 2)
	trackingRepo(t, work)
	rewrite := "url.https://example.invalid:444/.insteadOf"
	mustGit(t, work, "config", rewrite, originBare(t, work))
	listInOrder(t, work, homes[0], resolvePath(plain), homes[1])
	plantHooks(t, "before_remove: git -C '"+work+"' config --unset "+rewrite+" || true\n")
	plan := pruneOK(t, "--no-singleton", "--no-branches")
	if !strings.Contains(plan, "removed 1 merged") || !strings.Contains(plan, "review_retired=1 review_backlog=1") {
		t.Errorf("want the first review held, the second retired after the hook mended the base:\n%s", plan)
	}
	assertExists(t, homes[0])
}

// A repository whose config is a link that leads out of .git is one go-git refuses to open. The
// sweep then knows nothing of any worktree or branch, and keeps them all.
func TestSweepKeepsAllWhenTheConfigLeadsAway(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	home := addWorktree(t, "done")
	landOnMain(t, work, "next.txt", "moved on\n")
	mustGit(t, work, "branch", "merged", "main~1")
	config, away := filepath.Join(work, ".git", "config"), filepath.Join(t.TempDir(), "config")
	if err := os.Rename(config, away); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(away, config); err != nil {
		t.Skipf("no links here: %v", err)
	}
	plan := pruneOK(t, "--no-singleton", "--reap-dead-sessions")
	if !strings.Contains(plan, "refs/remotes/origin/main history unreadable") || !strings.Contains(plan, "removed 0 merged") {
		t.Errorf("the sweep went on with a config go-git refuses:\n%s", plan)
	}
	assertExists(t, home)
	if !branchExists(t, work, "merged") {
		t.Error("a branch was collected")
	}
}

// Opening a worktree, its status and its upstream each need the config that all worktrees share.
// A sweep parses it once, and again only when it has changed.
func TestSweepParsesTheSharedConfigOnce(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	var homes []string
	for i := range 3 {
		home, _ := openPRWorktree(t, work, fmt.Sprintf("pr-%d", i))
		homes = append(homes, home)
		landOnMain(t, work, "mainline.txt", fmt.Sprintf("after %d\n", i))
	}
	sc := newSweepCtx(work)
	ask := func() {
		t.Helper()
		for _, home := range homes {
			if why := unmergedReason(sc, home); !strings.Contains(why, "active work") {
				t.Errorf("%s: %s", home, why)
			}
			if look, err := dirtyTrackedIn(sc, home); look.Changed != "" || err != nil {
				t.Errorf("%s: status %q (%v), want clean", home, look.Changed, err)
			}
		}
	}
	ask()
	if n := sc.config.Parses(); n != 1 {
		t.Errorf("a sweep over 3 worktrees parsed their shared config %d times, want 1", n)
	}
	mustGit(t, homes[0], "branch", "--unset-upstream")
	if why := unmergedReason(sc, homes[0]); !strings.Contains(why, "active work") {
		t.Errorf("without an upstream: %s", why)
	}
	if n := sc.config.Parses(); n != 2 {
		t.Errorf("after one change the config was parsed %d times in all, want 2", n)
	}
}
