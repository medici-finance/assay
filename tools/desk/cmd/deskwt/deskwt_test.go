package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// fixtureRepoPath is the trailing path of the fixture origin. It parses (parseRepo) to the
// allowed repo `example-org/tracker`, and because the origin is a LOCAL bare repo under the
// test's temp dir (never a network URL), `role-init`'s fresh `git fetch origin main` succeeds
// offline exactly as it would against a real remote.
const fixtureRepoPath = "example-org/tracker.git"

// --- fixtures -------------------------------------------------------------------

func mustGit(t testing.TB, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	if dir != "" {
		cmd.Dir = dir
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func writeFile(t testing.TB, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// newRepo builds a scratch main checkout on `main`, one commit deep, whose origin is a
// LOCAL bare repo (path ending in fixtureRepoPath, so it parses to an allowed repo) holding
// the same commit, and whose refs/remotes/origin/{main,HEAD} are set (no network) so
// `origin/main` resolves for `deskwt add --base` and `role-init`'s fresh fetch succeeds.
func newRepo(t testing.TB) string {
	t.Helper()
	root := t.TempDir()
	work := filepath.Join(root, "work")
	mustGit(t, "", "init", "-b", "main", work)
	mustGit(t, work, "config", "user.email", "t@e.st")
	mustGit(t, work, "config", "user.name", "Test")
	mustGit(t, work, "config", "commit.gpgsign", "false")
	bare := filepath.Join(root, "origin", fixtureRepoPath)
	mustGit(t, "", "init", "--bare", "-b", "main", bare)
	mustGit(t, work, "remote", "add", "origin", bare)

	writeFile(t, filepath.Join(work, "README.md"), "seed\n")
	mustGit(t, work, "add", "README.md")
	mustGit(t, work, "commit", "-m", "init")
	mustGit(t, work, "push", "--quiet", "origin", "main")
	mainSHA := mustGit(t, work, "rev-parse", "HEAD")
	mustGit(t, work, "update-ref", "refs/remotes/origin/main", mainSHA)
	mustGit(t, work, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	return work
}

// originBare returns the path of the fixture's local bare origin for a work checkout made
// by newRepo — so a test can advance origin's main behind the checkout's back and prove
// role-init cut its worktree from the FRESH tip, not the stale remote-tracking ref.
func originBare(t *testing.T, work string) string {
	t.Helper()
	return mustGit(t, work, "remote", "get-url", "origin")
}

// withEnv points deskkit's runtime dir at a fresh HOME, binds getwd to work, overrides
// the sanctioned tmp prefix at a fresh temp dir (so add/remove is portable & offline),
// and installs the in-process command recorder. Returns the recorded argv slice.
// fixtureTokenValue is what the fixture minter writes into the token file. It is a fixture,
// not a credential; the credential-fill test reads it back through git's own helper chain.
const fixtureTokenValue = "fixture-token-not-a-secret"

func withEnv(t *testing.T, work string) *[][]string {
	t.Helper()
	// CI may supply a proxy or CA bundle. Clear inherited transport settings
	// before individual cases install the values they intend to exercise.
	for _, pair := range os.Environ() {
		key, _, _ := strings.Cut(pair, "=")
		upper := strings.ToUpper(key)
		switch upper {
		case "HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "GIT_PROXY_COMMAND", "CURL_CA_BUNDLE", "SSL_CERT_FILE", "SSL_CERT_DIR":
			t.Setenv(key, "")
		default:
			if strings.HasPrefix(upper, "GIT_SSL_") || strings.HasPrefix(upper, "GIT_PROXY_SSL_") {
				t.Setenv(key, "")
			}
		}
	}
	fixtureHome := t.TempDir()
	t.Setenv("HOME", fixtureHome)
	// Pin git's global config to the fixture HOME's own file. Git reads $HOME/.gitconfig only
	// while GIT_CONFIG_GLOBAL is unset, so a caller that pins it (the declared verifier
	// environment sets it to /dev/null) would otherwise fail every `git config --global` write
	// with "could not lock config file", and a precondition written to $HOME/.gitconfig would
	// never be read. Pinning it here keeps both on the fixture's file, whatever the caller holds.
	pinFixtureGlobalConfig(t.Setenv, fixtureHome)
	plantFixtureRoster(t, fixtureHome)
	t.Setenv("DESK_TOOLS_DISABLED", "")
	t.Setenv("CLAUDE_SESSION_ID", "test")
	// prune's cache pressure pass discovers marked cache roots under the cells root. Pin
	// it to a fixture path (no cells) so a test run on a machine that exports CELLS_ROOT
	// can never enumerate — let alone pressure-check — the operator's real cell caches.
	t.Setenv("CELLS_ROOT", filepath.Join(fixtureHome, "no-cells-here"))
	t.Setenv("XDG_DATA_HOME", "")

	oldwd := getwd
	getwd = func() (string, error) { return work, nil }
	t.Cleanup(func() { getwd = oldwd })

	// Every fixture worktree is seconds old, so the prune activity gate (activity.go)
	// would hold all of them; the suite's gate tests were written for the content gates.
	// The activity gate's own tests re-arm it with --min-idle.
	oldIdle := defaultMinIdle
	defaultMinIdle = 0
	t.Cleanup(func() { defaultMinIdle = oldIdle })

	oldTmp := tmpBaseDir
	tmpBaseDir = filepath.Join(t.TempDir(), "wtroot")
	if err := os.MkdirAll(tmpBaseDir, 0o755); err != nil {
		t.Fatalf("mkdir tmpBaseDir: %v", err)
	}
	t.Cleanup(func() { tmpBaseDir = oldTmp })

	// role-init's two envelope seams (#1309 item 7): a fixture has no App credential to mint
	// and no forge to preflight against, so the minter hands back a fixture token FILE (its
	// path, never a value on stdout) and the preflight is green unless a test says otherwise.
	oldCred := roleCredential
	roleCredential = func(role string, repo deskkit.ForgeRepo, originURL string) (deskkit.RoleCredential, error) {
		p := filepath.Join(fixtureHome, role+"-token-fixture")
		if err := os.WriteFile(p, []byte(fixtureTokenValue+"\n"), 0o600); err != nil {
			return deskkit.RoleCredential{}, err
		}
		return deskkit.RoleCredential{Token: fixtureTokenValue, Path: p}, nil
	}
	t.Cleanup(func() { roleCredential = oldCred })
	oldPf := roleInitPreflight
	roleInitPreflight = func(deskkit.PreflightRequest) error { return nil }
	t.Cleanup(func() { roleInitPreflight = oldPf })

	calls := &[][]string{}
	oldExec := execCommand
	execCommand = func(name string, args ...string) *exec.Cmd {
		*calls = append(*calls, append([]string{name}, args...))
		return oldExec(name, args...)
	}
	t.Cleanup(func() { execCommand = oldExec })
	return calls
}

func runCapErr(t *testing.T, args []string) (int, string) {
	t.Helper()
	var rc int
	out := capturePipe(t, &os.Stderr, func() { rc = run(args) })
	return rc, out
}

// --- argv assertions ------------------------------------------------------------

func gitCalls(calls [][]string) [][]string {
	var out [][]string
	for _, c := range calls {
		if len(c) > 0 && filepath.Base(c[0]) == "git" {
			out = append(out, c)
		}
	}
	return out
}

func anyGitForce(calls [][]string) bool {
	for _, c := range gitCalls(calls) {
		for _, a := range c[1:] {
			if strings.HasPrefix(a, "--force") || a == "-f" {
				return true
			}
		}
	}
	return false
}

// hasWorktreeVerb reports whether any recorded git argv is `git worktree <verb> ...`.
func hasWorktreeVerb(calls [][]string, verb string) bool {
	for _, c := range gitCalls(calls) {
		for i, a := range c {
			if a == "worktree" && i+1 < len(c) && c[i+1] == verb {
				return true
			}
		}
	}
	return false
}

func resetCalls(calls *[][]string) { *calls = nil }

// assertExists fails if path was destroyed — the strongest proof that a refusal path
// touched nothing on disk.
func assertExists(t testing.TB, path string) {
	t.Helper()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected %s to still exist (a refusal must destroy nothing); got: %v", path, err)
	}
}

// --- add: happy path + clean remove -----------------------

func TestAddThenCleanRemoveSucceeds(t *testing.T) {
	work := newRepo(t)
	calls := withEnv(t, work)

	if rc := run([]string{"add", "happy"}); rc != deskkit.ExitOK {
		t.Fatalf("add rc = %d, want 0", rc)
	}
	target := filepath.Join(tmpBaseDir, "tracker-happy")
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("expected worktree dir %s to exist: %v", target, err)
	}
	if !hasWorktreeVerb(*calls, "add") {
		t.Fatalf("expected a `git worktree add`; git calls: %v", gitCalls(*calls))
	}
	if anyGitForce(*calls) {
		t.Fatalf("a git argv carried a force flag on add: %v", gitCalls(*calls))
	}

	resetCalls(calls)
	if rc := run([]string{"remove", target}); rc != deskkit.ExitOK {
		t.Fatalf("remove rc = %d, want 0", rc)
	}
	// Genuinely gone: dir removed AND not in `git worktree list`.
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("worktree dir %s still exists after remove (err=%v)", target, err)
	}
	list := mustGit(t, work, "worktree", "list", "--porcelain")
	if strings.Contains(list, target) {
		t.Fatalf("worktree still registered after remove:\n%s", list)
	}
	if !hasWorktreeVerb(*calls, "prune") {
		t.Fatalf("expected a `git worktree prune`; git calls: %v", gitCalls(*calls))
	}
	if anyGitForce(*calls) {
		t.Fatalf("a git argv carried a force flag on remove: %v", gitCalls(*calls))
	}
}

// --- add refusals ---------------------------------------------------------------

func TestAddExistingTargetRefuses(t *testing.T) {
	work := newRepo(t)
	calls := withEnv(t, work)
	target := filepath.Join(tmpBaseDir, "tracker-dup")
	if err := os.MkdirAll(target, 0o755); err != nil { // pre-existing target
		t.Fatalf("mkdir target: %v", err)
	}
	if rc := run([]string{"add", "dup"}); rc != deskkit.ExitRefused {
		t.Fatalf("add over existing target rc = %d, want 5", rc)
	}
	if hasWorktreeVerb(*calls, "add") {
		t.Fatalf("git worktree add ran despite an existing target: %v", gitCalls(*calls))
	}
}

func TestAddBadBaseUnverifiable(t *testing.T) {
	work := newRepo(t)
	calls := withEnv(t, work)
	if rc := run([]string{"add", "bb", "--base", "origin/does-not-exist"}); rc != deskkit.ExitUnverifiable {
		t.Fatalf("add with unresolvable --base rc = %d, want 6", rc)
	}
	if hasWorktreeVerb(*calls, "add") {
		t.Fatalf("git worktree add ran despite a bad --base: %v", gitCalls(*calls))
	}
}

func TestAddFlagAfterNameParsed(t *testing.T) {
	// Usage puts <name> before flags; verify that order works and a bad
	// --base placed AFTER the name is still caught (exit 6, not mis-parsed).
	work := newRepo(t)
	withEnv(t, work)
	if rc := run([]string{"add", "ord", "--base", "origin/nope"}); rc != deskkit.ExitUnverifiable {
		t.Fatalf("flags-after-name bad base rc = %d, want 6", rc)
	}
}

func TestAddRepoNotAllowedRefuses(t *testing.T) {
	work := newRepo(t)
	mustGit(t, work, "remote", "set-url", "origin", "https://github.com/otheruser/otherrepo.git")
	calls := withEnv(t, work)
	if rc := run([]string{"add", "x"}); rc != deskkit.ExitRefused {
		t.Fatalf("add in repo outside the set rc = %d, want 5", rc)
	}
	if hasWorktreeVerb(*calls, "add") {
		t.Fatalf("git worktree add ran in a disallowed repo: %v", gitCalls(*calls))
	}
}

func TestAddBadNameRefuses(t *testing.T) {
	work := newRepo(t)
	calls := withEnv(t, work)
	for _, bad := range []string{"../escape", "a/b", "..", "-flaggy"} {
		resetCalls(calls)
		// "--" ends option parsing, so a dash-led name reaches the name rule itself.
		if rc := run([]string{"add", "--", bad}); rc != deskkit.ExitRefused {
			t.Fatalf("add name %q rc = %d, want 5", bad, rc)
		}
		if hasWorktreeVerb(*calls, "add") {
			t.Fatalf("git worktree add ran for a bad name %q: %v", bad, gitCalls(*calls))
		}
	}
	// Without "--" a dash-led word is an unknown flag: a usage error, refused before any
	// effect (the Cobra port's one parse-error code).
	resetCalls(calls)
	if rc := run([]string{"add", "-flaggy"}); rc != 2 {
		t.Fatalf("add -flaggy rc = %d, want 2 (usage)", rc)
	}
	if len(*calls) != 0 {
		t.Fatalf("a usage error ran git: %v", gitCalls(*calls))
	}
}

// --- remove refusals ------------------------------------------------------------

// TestRemoveSymlinkOutsidePrefixRefuses is the meaningful path-safety test: the arg is under the
// worktrees prefix TEXTUALLY, but resolves (EvalSymlinks) to a dir OUTSIDE every prefix,
// so a resolved-path check refuses it (a naive textual prefix check would wrongly pass).
func TestRemoveSymlinkOutsidePrefixRefuses(t *testing.T) {
	work := newRepo(t)
	calls := withEnv(t, work)
	wtDir := filepath.Join(work, ".claude", "worktrees")
	if err := os.MkdirAll(wtDir, 0o755); err != nil {
		t.Fatalf("mkdir worktrees: %v", err)
	}
	outside := filepath.Join(t.TempDir(), "outside-target")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatalf("mkdir outside: %v", err)
	}
	link := filepath.Join(wtDir, "sneaky")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	rc, errout := runCapErr(t, []string{"remove", link})
	if rc != deskkit.ExitRefused {
		t.Fatalf("symlink-outside remove rc = %d, want 5", rc)
	}
	if !strings.Contains(errout, "outside the sanctioned") {
		t.Fatalf("expected an outside-prefix refusal; got: %s", errout)
	}
	assertExists(t, outside)
	if hasWorktreeVerb(*calls, "prune") {
		t.Fatalf("a destructive prune ran on a symlink resolving outside the prefix: %v", gitCalls(*calls))
	}
}

// TestRemoveSharedCheckoutRefusedByIdentity proves the identity refusal even when the
// dirty/upstream/ahead checks would all PASS: main is clean, has an upstream, and is at
// its upstream — so ONLY the git-common-dir-parent identity check can refuse it.
func TestRemoveSharedCheckoutRefusedByIdentity(t *testing.T) {
	work := newRepo(t)
	mustGit(t, work, "branch", "--set-upstream-to=origin/main", "main")
	calls := withEnv(t, work)
	rc, errout := runCapErr(t, []string{"remove", work})
	if rc != deskkit.ExitRefused {
		t.Fatalf("remove shared checkout rc = %d, want 5", rc)
	}
	if !strings.Contains(errout, "identity") {
		t.Fatalf("expected an identity refusal; got: %s", errout)
	}
	assertExists(t, work)
	if hasWorktreeVerb(*calls, "prune") {
		t.Fatalf("a destructive prune ran on the shared checkout: %v", gitCalls(*calls))
	}
}

func TestRemoveUnregisteredRefuses(t *testing.T) {
	work := newRepo(t)
	calls := withEnv(t, work)
	// A path UNDER the sanctioned tmp prefix that is not a registered worktree.
	ghost := filepath.Join(tmpBaseDir, "tracker-ghost")
	if err := os.MkdirAll(ghost, 0o755); err != nil {
		t.Fatalf("mkdir ghost: %v", err)
	}
	if rc := run([]string{"remove", ghost}); rc != deskkit.ExitRefused {
		t.Fatalf("remove unregistered path rc = %d, want 5", rc)
	}
	assertExists(t, ghost)
	if hasWorktreeVerb(*calls, "prune") {
		t.Fatalf("a destructive prune ran on an unregistered path: %v", gitCalls(*calls))
	}
}

func TestRemoveDirtyStagedTrackedRefuses(t *testing.T) {
	work := newRepo(t)
	calls := withEnv(t, work)
	if rc := run([]string{"add", "dirty"}); rc != deskkit.ExitOK {
		t.Fatalf("add rc = %d, want 0", rc)
	}
	target := filepath.Join(tmpBaseDir, "tracker-dirty")
	// Create a file and stage it (a TRACKED, uncommitted change) — do not commit.
	writeFile(t, filepath.Join(target, "wip.txt"), "work in progress\n")
	mustGit(t, target, "add", "wip.txt")

	resetCalls(calls)
	if rc := run([]string{"remove", target}); rc != deskkit.ExitRefused {
		t.Fatalf("remove dirty (staged tracked) rc = %d, want 5", rc)
	}
	assertExists(t, target)
	if hasWorktreeVerb(*calls, "prune") {
		t.Fatalf("a destructive prune ran on a dirty worktree: %v", gitCalls(*calls))
	}
}

func TestRemoveModifiedTrackedRefuses(t *testing.T) {
	work := newRepo(t)
	calls := withEnv(t, work)
	if rc := run([]string{"add", "mod"}); rc != deskkit.ExitOK {
		t.Fatalf("add rc = %d, want 0", rc)
	}
	target := filepath.Join(tmpBaseDir, "tracker-mod")
	// Modify an already-tracked file (unstaged) — a dirty tracked change.
	writeFile(t, filepath.Join(target, "README.md"), "seed\nmodified\n")

	resetCalls(calls)
	if rc := run([]string{"remove", target}); rc != deskkit.ExitRefused {
		t.Fatalf("remove dirty (modified tracked) rc = %d, want 5", rc)
	}
	assertExists(t, target)
	if hasWorktreeVerb(*calls, "prune") {
		t.Fatalf("a destructive prune ran on a modified-tracked worktree: %v", gitCalls(*calls))
	}
}

// TestRemoveUntrackedArtifactDoesNotBlock proves the carve-out: an untracked build
// artifact must NOT block removal (else the verb would fire on every real worktree).
func TestRemoveUntrackedArtifactDoesNotBlock(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	if rc := run([]string{"add", "arti"}); rc != deskkit.ExitOK {
		t.Fatalf("add rc = %d, want 0", rc)
	}
	target := filepath.Join(tmpBaseDir, "tracker-arti")
	writeFile(t, filepath.Join(target, "node_modules", "pkg", "index.js"), "// build artifact\n")
	writeFile(t, filepath.Join(target, "untracked.log"), "noise\n")

	if rc := run([]string{"remove", target}); rc != deskkit.ExitOK {
		t.Fatalf("remove with only untracked artifacts rc = %d, want 0 (must not block)", rc)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("worktree dir %s still exists after remove", target)
	}
}

func TestRemoveUnpushedCommitsRefuses(t *testing.T) {
	work := newRepo(t)
	calls := withEnv(t, work)
	if rc := run([]string{"add", "ahead"}); rc != deskkit.ExitOK {
		t.Fatalf("add rc = %d, want 0", rc)
	}
	target := filepath.Join(tmpBaseDir, "tracker-ahead")
	// A commit ahead of the upstream (origin/main) — unpushed.
	writeFile(t, filepath.Join(target, "new.txt"), "new\n")
	mustGit(t, target, "add", "new.txt")
	// deskwt add (no --role) clears the worktree identity (#1490); supply one to commit.
	mustGit(t, target, "-c", "user.name=Test", "-c", "user.email=t@e.st", "commit", "-m", "unpushed work")

	resetCalls(calls)
	if rc := run([]string{"remove", target}); rc != deskkit.ExitRefused {
		t.Fatalf("remove with unpushed commits rc = %d, want 5", rc)
	}
	assertExists(t, target)
	if hasWorktreeVerb(*calls, "prune") {
		t.Fatalf("a destructive prune ran with unpushed commits: %v", gitCalls(*calls))
	}
}

func TestRemoveNoUpstreamRefuses(t *testing.T) {
	work := newRepo(t)
	calls := withEnv(t, work)
	if rc := run([]string{"add", "noup"}); rc != deskkit.ExitOK {
		t.Fatalf("add rc = %d, want 0", rc)
	}
	target := filepath.Join(tmpBaseDir, "tracker-noup")
	// Drop the upstream the tracking-add set up → a branch with NO upstream.
	mustGit(t, target, "branch", "--unset-upstream")

	resetCalls(calls)
	if rc := run([]string{"remove", target}); rc != deskkit.ExitRefused {
		t.Fatalf("remove with no upstream rc = %d, want 5", rc)
	}
	assertExists(t, target)
	if hasWorktreeVerb(*calls, "prune") {
		t.Fatalf("a destructive prune ran on a no-upstream branch: %v", gitCalls(*calls))
	}
}

// TestRemoveDetachedHeadOnRemoteSucceeds is the #851 fix: a detached-HEAD worktree whose
// commit is PROVABLY present on the remote (reachable from a remote-tracking ref) is
// removable. This is the review-kit shape — a review kit checks the PR head out as a
// detached HEAD, so the reviewer worktree is never a branch and never an ancestor of
// origin/main. Its commit was fetched FROM the remote, so removing the worktree loses
// nothing; refusing it (the old blanket "detached ⇒ refuse") wedged the review lane after
// one review. "No upstream" and "not on the remote" are different questions, and only the
// second justifies refusing.
func TestRemoveDetachedHeadOnRemoteSucceeds(t *testing.T) {
	work := newRepo(t)
	calls := withEnv(t, work)
	if rc := run([]string{"add", "revhead"}); rc != deskkit.ExitOK {
		t.Fatalf("add rc = %d, want 0", rc)
	}
	target := filepath.Join(tmpBaseDir, "tracker-revhead")
	// Detach at the current tip — which is origin/main, reachable from refs/remotes/origin/main.
	// A detached HEAD with NO upstream, but a commit that is provably pushed.
	mustGit(t, target, "checkout", "--detach", "HEAD")

	resetCalls(calls)
	if rc := run([]string{"remove", target}); rc != deskkit.ExitOK {
		t.Fatalf("remove of a detached HEAD whose commit is on the remote rc = %d, want 0 (#851)", rc)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("expected %s to be removed (a proven-pushed detached HEAD is reclaimable); stat err = %v", target, err)
	}
	if !hasWorktreeVerb(*calls, "prune") {
		t.Fatalf("the safe-remove primitive did not run its `git worktree prune`: %v", gitCalls(*calls))
	}
}

// TestRemoveDetachedHeadNotOnRemoteRefuses proves the invariant HOLDS: a detached HEAD whose
// commit is on NO remote is genuinely-unpushed work, and remove STILL refuses it. The #851
// relaxation is precisely scoped to a commit proven present on the remote; it never weakens
// the never-remove-unpushed-work guard.
func TestRemoveDetachedHeadNotOnRemoteRefuses(t *testing.T) {
	work := newRepo(t)
	calls := withEnv(t, work)
	if rc := run([]string{"add", "orphanhead"}); rc != deskkit.ExitOK {
		t.Fatalf("add rc = %d, want 0", rc)
	}
	target := filepath.Join(tmpBaseDir, "tracker-orphanhead")
	// A new commit that was never pushed, then detach onto it: a genuinely-unpushed detached
	// HEAD whose commit is reachable from no remote-tracking ref.
	writeFile(t, filepath.Join(target, "unpushed.txt"), "unpushed\n")
	mustGit(t, target, "add", "unpushed.txt")
	// deskwt add (no --role) clears the worktree identity (#1490); supply one to commit.
	mustGit(t, target, "-c", "user.name=Test", "-c", "user.email=t@e.st", "commit", "-m", "unpushed detached work")
	mustGit(t, target, "checkout", "--detach", "HEAD")

	resetCalls(calls)
	if rc := run([]string{"remove", target}); rc != deskkit.ExitRefused {
		t.Fatalf("remove of an unpushed detached HEAD rc = %d, want 5 (the unpushed-work invariant must hold)", rc)
	}
	assertExists(t, target)
	if hasWorktreeVerb(*calls, "prune") {
		t.Fatalf("a destructive prune ran on an unpushed detached HEAD: %v", gitCalls(*calls))
	}
}

func TestRemoveNoForceFlag(t *testing.T) {
	work := newRepo(t)
	calls := withEnv(t, work)
	if rc := run([]string{"add", "force"}); rc != deskkit.ExitOK {
		t.Fatalf("add rc = %d, want 0", rc)
	}
	target := filepath.Join(tmpBaseDir, "tracker-force")
	// Make it dirty so a real --force WOULD have removed it — the tool must reject the
	// flag itself, never honor it.
	writeFile(t, filepath.Join(target, "README.md"), "seed\ndirty\n")

	resetCalls(calls)
	// There is no --force flag, so the word is an unknown flag: refused as a usage error
	// (exit 2) before any effect.
	if rc := run([]string{"remove", "--force", target}); rc != 2 {
		t.Fatalf("remove --force rc = %d, want 2 (no force flag exists)", rc)
	}
	assertExists(t, target)
	if hasWorktreeVerb(*calls, "prune") {
		t.Fatalf("a --force invocation reached the destructive path: %v", gitCalls(*calls))
	}
	if anyGitForce(*calls) {
		t.Fatalf("a force flag reached a git argv: %v", gitCalls(*calls))
	}
}

// --- kill switch (both verbs) ---------------------------------------------------

func TestKillSwitchDisablesBothVerbs(t *testing.T) {
	work := newRepo(t)
	calls := withEnv(t, work)
	t.Setenv("DESK_TOOLS_DISABLED", "1")

	if rc := run([]string{"add", "x"}); rc != deskkit.ExitDisabled {
		t.Fatalf("add under kill switch rc = %d, want 3", rc)
	}
	if rc := run([]string{"remove", filepath.Join(tmpBaseDir, "tracker-x")}); rc != deskkit.ExitDisabled {
		t.Fatalf("remove under kill switch rc = %d, want 3", rc)
	}
	if _, err := os.Stat(filepath.Join(tmpBaseDir, "tracker-x")); !os.IsNotExist(err) {
		t.Fatalf("add created a worktree while the kill switch was armed")
	}
	if hasWorktreeVerb(*calls, "add") || hasWorktreeVerb(*calls, "prune") {
		t.Fatalf("a worktree op ran while the kill switch was armed: %v", gitCalls(*calls))
	}
}

// --- misc -----------------------------------------------------------------------

func TestUnknownSubcommandRefuses(t *testing.T) {
	// An unknown verb is a malformed command line: the usage code, before any effect.
	if rc := run([]string{"frobnicate"}); rc != 2 {
		t.Fatalf("unknown subcommand rc = %d, want 2", rc)
	}
}

func TestNoArgsRefuses(t *testing.T) {
	if rc := run(nil); rc != deskkit.ExitRefused {
		t.Fatalf("no args rc = %d, want 5", rc)
	}
}

func TestVersionOK(t *testing.T) {
	if rc := run([]string{"--version"}); rc != deskkit.ExitOK {
		t.Fatalf("--version rc = %d, want 0", rc)
	}
}

func TestParseRepo(t *testing.T) {
	cases := map[string]string{
		"https://github.com/example-org/tracker.git":              "example-org/tracker",
		"git@github.com:example-org/agents.git":                   "example-org/agents",
		"ssh://git@github.com/example-org/example-reconciler.git": "example-org/example-reconciler",
		// ssh HOST-ALIAS remote (issue 1470) and the hybrid an insteadOf/URL-composition
		// bakes onto it — go-git's RemoteURL returns the RAW value, so the parser must
		// read owner/repo off both without a forge base prefix mangling it.
		"git@github-alias:example-org/example-repo.git":                    "example-org/example-repo",
		"https://github.com/git@github-alias:example-org/example-repo.git": "example-org/example-repo",
	}
	for in, want := range cases {
		got, err := parseRepo(in)
		if err != nil || got != want {
			t.Errorf("parseRepo(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
}
