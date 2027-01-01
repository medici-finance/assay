package main

import (
	"fmt"
	"os"
	"path/filepath"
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

// However many checkouts a sweep compares with their base, it reads the base's config once. The
// next sweep reads it again.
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
		if _, slug, err := sc.originOf(work); err != nil || slug != "example-org/tracker" {
			t.Errorf("origin of the first base is %q (%v)", slug, err)
		}
		if _, slug, err := sc.originOf(other); err != nil || slug != "example-org/other" {
			t.Errorf("origin of the second base is %q (%v)", slug, err)
		}
		mine, err := sc.roleTransport(work)
		if err != nil || mine.helperKey != "" {
			t.Errorf("the first base's transport names %q (%v), want no helper", mine.helperKey, err)
		}
		theirs, err := sc.roleTransport(other)
		if err != nil || theirs.helperKey != roleHelperKey("github.com") {
			t.Errorf("the second base's transport names %q (%v)", theirs.helperKey, err)
		}
	}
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

// The hook of each ordinary removal is told the base's repository as it is then.
func TestPruneHookIsToldTheRepositoryOfNow(t *testing.T) {
	work := newRepo(t)
	calls := withEnv(t, work)
	for _, name := range []string{"one", "two", "three"} {
		addWorktree(t, name)
	}
	landOnMain(t, work, "next.txt", "moved on\n")
	log := filepath.Join(t.TempDir(), "log")
	_, parsed := countBaseReads(t, calls)
	before := parsed()
	if plan := pruneOK(t, "--dry-run"); !strings.Contains(plan, "would remove 3 merged") || parsed() != before {
		t.Fatalf("a dry run parsed the config %d times for hooks it does not run:\n%s", parsed()-before, plan)
	}
	plantHooks(t, "before_remove: echo \"$ASSAY_REPO\" >> '"+log+"'; git -C '"+work+"' remote set-url origin https://github.com/example-org/renamed.git\n")
	if plan := pruneOK(t, "--no-singleton"); !strings.Contains(plan, "removed 3 merged") {
		t.Fatal(plan)
	}
	got, err := os.ReadFile(log)
	if want := "example-org/tracker\nexample-org/renamed\nexample-org/renamed\n"; err != nil || string(got) != want {
		t.Errorf("the hooks were told %q (%v), want %q", got, err, want)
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
			if dirty, err := dirtyTrackedIn(sc, home); dirty != "" || err != nil {
				t.Errorf("%s: status %q (%v), want clean", home, dirty, err)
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
