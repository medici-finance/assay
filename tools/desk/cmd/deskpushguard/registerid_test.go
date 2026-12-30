package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// NOTE on naming: #746 (foreigncommit_test.go) has landed. registerid.go's own source
// helpers are now collapsed onto that file's shared shaRe/gitOut/branchIsAncestorOfMain
// (#764 item 3). These regID*-prefixed TEST fixture helpers are retained deliberately: they
// still coexist in one package with foreigncommit_test.go's own runGit*/write* fixtures, and
// the prefix keeps the two test files free of redeclared symbols. Collapsing the test
// fixtures too is a separate, purely-cosmetic follow-up and is intentionally out of scope here.

// regIDRunGitT runs git in dir and fails the test on error, returning trimmed stdout.
//
// It is a thin alias of foreigncommit_test.go's runGitT rather than its own exec call, so
// that the auto-maintenance guard documented there (`gc.auto=0` / `maintenance.auto=false`,
// set on the invocation AND written into every repo created) covers this file's fixtures
// too. These fixtures run the identical `init --bare` / `commit` / `push`-to-a-local-bare
// sequence that forks git's detached `maintenance run --auto` child into a `t.TempDir()`,
// and that child races Go's cleanup the same way here as there — measured at 156 forks
// across this file's tests before the alias, 0 after. Keeping the guard in ONE helper is
// what stops the two fixture files drifting apart on it.
func regIDRunGitT(t *testing.T, dir string, args ...string) string {
	t.Helper()
	return runGitT(t, dir, args...)
}

// regIDWriteFile writes content to relPath under dir, creating parent directories as
// needed, then returns the absolute path written.
func regIDWriteFile(t *testing.T, dir, relPath, content string) string {
	t.Helper()
	full := filepath.Join(dir, relPath)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("MkdirAll %s: %v", filepath.Dir(full), err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile %s: %v", full, err)
	}
	return full
}

// newRegisterIDCollisionFixture reproduces #72's second unique failure shape verbatim:
// tracker#566 reused `id: F-39`. Two workers, EACH correctly cutting a worktree from
// origin/main (neither branch contains the other's commits — this is not #22's
// wrong-base bug), independently add a findings-register entry and happen to pick the same
// id. It returns the SECOND worker's clone (the one about to push and collide) plus its own
// branch name and head sha.
func newRegisterIDCollisionFixture(t *testing.T, firstID, secondID string) (dir, ownBranch, ownSHA string) {
	t.Helper()
	remoteDir := t.TempDir()
	regIDRunGitT(t, remoteDir, "init", "--bare", "-b", "main")

	seed := t.TempDir()
	regIDRunGitT(t, seed, "init", "-b", "main")
	regIDRunGitT(t, seed, "config", "user.email", "seed@test")
	regIDRunGitT(t, seed, "config", "user.name", "seed")
	regIDRunGitT(t, seed, "remote", "add", "origin", remoteDir)
	regIDWriteFile(t, seed, "README.md", "# repo\n")
	regIDRunGitT(t, seed, "add", ".")
	regIDRunGitT(t, seed, "commit", "-m", "chore: initial commit on main")
	regIDRunGitT(t, seed, "push", "origin", "main")

	// Worker A: cuts fresh from origin/main, adds a findings entry claiming firstID, pushes
	// its branch to origin (an in-flight sibling PR — not yet merged to origin/main).
	workerA := t.TempDir()
	regIDRunGitT(t, workerA, "clone", remoteDir, ".")
	regIDRunGitT(t, workerA, "config", "user.email", "a@test")
	regIDRunGitT(t, workerA, "config", "user.name", "worker-a")
	regIDRunGitT(t, workerA, "checkout", "-b", "worker-a-branch", "origin/main")
	regIDWriteFile(t, workerA, "docs/streams/findings/2026-08-01-worker-a-finding.md",
		"---\nid: "+firstID+"\ndate: \"2026-08-01\"\ntitle: \"worker A's finding\"\n---\n\nBody.\n")
	regIDRunGitT(t, workerA, "add", ".")
	regIDRunGitT(t, workerA, "commit", "-m", "docs(findings): worker A's finding")
	regIDRunGitT(t, workerA, "push", "origin", "worker-a-branch")

	// Worker B: ALSO cuts fresh from origin/main (same point — worker A's branch is not yet
	// merged, so origin/main hasn't moved), adds its OWN findings entry, and — the bug —
	// independently picks the same id.
	workerB := t.TempDir()
	regIDRunGitT(t, workerB, "clone", remoteDir, ".")
	regIDRunGitT(t, workerB, "config", "user.email", "b@test")
	regIDRunGitT(t, workerB, "config", "user.name", "worker-b")
	regIDRunGitT(t, workerB, "checkout", "-b", "worker-b-branch", "origin/main")
	regIDWriteFile(t, workerB, "docs/streams/findings/2026-08-01-worker-b-finding.md",
		"---\nid: "+secondID+"\ndate: \"2026-08-01\"\ntitle: \"worker B's finding\"\n---\n\nBody.\n")
	regIDRunGitT(t, workerB, "add", ".")
	regIDRunGitT(t, workerB, "commit", "-m", "docs(findings): worker B's finding")
	headSHA := regIDRunGitT(t, workerB, "rev-parse", "HEAD")

	// Worker B hasn't pushed yet — but worker B's clone already has worker A's branch
	// visible as origin/worker-a-branch (fetched at clone time, since worker A pushed
	// before worker B cloned), exactly as a real pre-push hook would see it.
	return workerB, "worker-b-branch", headSHA
}

func TestCheckRegisterIDCollisions_DetectsCrossBranchStyleCollision(t *testing.T) {
	dir, ownBranch, ownSHA := newRegisterIDCollisionFixture(t, "F-39", "F-39")

	// First: confirm the ALREADY-COVERED failure shape (foreign/laundered commits) reports
	// NOTHING here — this is the gap #746 leaves. Worker B's branch is cut correctly from
	// origin/main and carries no commit reachable from worker A's branch, so an
	// ancestry-based check has nothing to find.
	if hasAnyCommitReachableFromOtherBranch(t, dir, ownBranch, ownSHA) {
		t.Fatalf("fixture invariant broken: worker B's commit should not be reachable from any sibling branch")
	}

	collisions, err := checkRegisterIDCollisions(dir, "origin", ownBranch, ownSHA)
	if err != nil {
		t.Fatalf("checkRegisterIDCollisions error: %v", err)
	}
	if len(collisions) != 1 {
		t.Fatalf("expected exactly 1 collision, got %d: %+v", len(collisions), collisions)
	}
	c := collisions[0]
	if c.id != "F-39" {
		t.Errorf("collision id = %q, want F-39", c.id)
	}
	if !strings.Contains(c.ownPath, "worker-b-finding.md") {
		t.Errorf("collision ownPath = %q, want worker-b-finding.md", c.ownPath)
	}
	if c.sourceBranch != "origin/worker-a-branch" {
		t.Errorf("collision sourceBranch = %q, want origin/worker-a-branch", c.sourceBranch)
	}
	if !strings.Contains(c.sourcePath, "worker-a-finding.md") {
		t.Errorf("collision sourcePath = %q, want worker-a-finding.md", c.sourcePath)
	}
}

func TestCheckRegisterIDCollisions_DifferentIDsReportNothing(t *testing.T) {
	dir, ownBranch, ownSHA := newRegisterIDCollisionFixture(t, "F-legit-alpha", "F-legit-beta")

	collisions, err := checkRegisterIDCollisions(dir, "origin", ownBranch, ownSHA)
	if err != nil {
		t.Fatalf("checkRegisterIDCollisions error: %v", err)
	}
	if len(collisions) != 0 {
		t.Errorf("expected 0 collisions with distinct ids, got %+v", collisions)
	}
}

func TestCheckRegisterIDCollisions_FailsOpenOnNonSHA(t *testing.T) {
	collisions, err := checkRegisterIDCollisions(t.TempDir(), "origin", "some-branch", "not-a-sha")
	if err != nil {
		t.Fatalf("expected fail-open (nil error), got %v", err)
	}
	if collisions != nil {
		t.Errorf("expected nil collisions on non-SHA input, got %+v", collisions)
	}
}

func TestCheckRegisterIDCollisions_FailsOpenWhenOriginMainUnresolvable(t *testing.T) {
	dir := t.TempDir()
	regIDRunGitT(t, dir, "init", "-b", "main")
	regIDRunGitT(t, dir, "config", "user.email", "x@test")
	regIDRunGitT(t, dir, "config", "user.name", "x")
	regIDRunGitT(t, dir, "commit", "--allow-empty", "-m", "chore: only commit, no origin remote at all")
	sha := regIDRunGitT(t, dir, "rev-parse", "HEAD")

	collisions, err := checkRegisterIDCollisions(dir, "origin", "main", sha)
	if err != nil {
		t.Fatalf("expected fail-open (nil error), got %v", err)
	}
	if collisions != nil {
		t.Errorf("expected nil collisions when origin/main is unresolvable, got %+v", collisions)
	}
}

// hasAnyCommitReachableFromOtherBranch is a tiny local re-implementation of the "is this
// commit reachable from some other remote branch" ancestry test that foreigncommit.go's
// checkForeignCommits performs (that file doesn't exist on this branch yet — the change
// that adds it is not merged as of this writing) — used here only to make this
// test's "the existing ancestry-based approach finds nothing" claim self-verifying rather
// than asserted in a comment.
func hasAnyCommitReachableFromOtherBranch(t *testing.T, dir, ownBranch, sha string) bool {
	t.Helper()
	out := regIDRunGitT(t, dir, "branch", "-r", "--contains", sha)
	ownRemote := "origin/" + ownBranch
	for _, raw := range strings.Split(out, "\n") {
		b := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), "* "))
		if b == "" || b == ownRemote {
			continue
		}
		return true
	}
	return false
}

// TestRun_RefusesPushCarryingRegisterIDCollision is the end-to-end proof: run() itself,
// invoked exactly as the real pre-push hook would be (stdin ref line, DESKPUSHGUARD
// env), refuses worker B's push and cites the collision rule in stderr, with cwd set to
// worker B's worktree (dir="" in checkRegisterIDCollisions resolves to process cwd, matching
// main.go's own call site).
func TestRun_RefusesPushCarryingRegisterIDCollision(t *testing.T) {
	dir, ownBranch, ownSHA := newRegisterIDCollisionFixture(t, "F-39", "F-39")

	old, err := os.Getwd()
	if err != nil {
		t.Fatalf("os.Getwd: %v", err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("os.Chdir(%s): %v", dir, err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(old); err != nil {
			t.Fatalf("restore os.Chdir(%s): %v", old, err)
		}
	})

	// No PR exists yet for worker-b-branch — DESKPUSHGUARD_FAKE_STATE=NONE mirrors the real
	// "no pull requests found" gh response, so the MERGED/CLOSED half of the guard allows
	// the push and the register-id collision check is the only thing that can refuse it.
	t.Setenv("DESKPUSHGUARD_FAKE_STATE", "NONE")

	stdin := strings.NewReader("refs/heads/" + ownBranch + " " + ownSHA + " refs/heads/" + ownBranch + " 0000000000000000000000000000000000000000\n")
	var stderr strings.Builder
	rc := run([]string{"origin", "https://github.com/medici-finance/assay.git"}, stdin, &stderr)

	if rc != deskkit.ExitRefused {
		t.Fatalf("rc = %d, want ExitRefused(%d). stderr:\n%s", rc, deskkit.ExitRefused, stderr.String())
	}
	if !strings.Contains(stderr.String(), "F-39") {
		t.Errorf("expected stderr to name the colliding id F-39, got:\n%s", stderr.String())
	}
	if !strings.Contains(stderr.String(), "rename/re-derive") {
		t.Errorf("expected stderr to cite the collision rule (rename/re-derive), got:\n%s", stderr.String())
	}
	if !strings.Contains(stderr.String(), "worker-a-branch") {
		t.Errorf("expected stderr to name the sibling source branch, got:\n%s", stderr.String())
	}
}

// Names of files and of branches are printed with every unprintable character escaped.
func TestRun_NamesArePrintedPlainly(t *testing.T) {
	dir, _, _ := newRegisterIDCollisionFixture(t, "F-39", "F-39")
	const folder, odd, oddBranch = "docs/streams/findings/", "x\u202ey\u009bz", "x\u202ey"
	regIDRunGitT(t, dir, "mv", folder+"2026-08-01-worker-b-finding.md", folder+"b"+odd+".md")
	regIDRunGitT(t, dir, "commit", "-m", "docs(findings): another name")
	own := regIDRunGitT(t, dir, "rev-parse", "HEAD")
	regIDRunGitT(t, dir, "checkout", "-q", "-b", "a-"+oddBranch, "origin/worker-a-branch")
	regIDRunGitT(t, dir, "mv", folder+"2026-08-01-worker-a-finding.md", folder+"a"+odd+".md")
	regIDRunGitT(t, dir, "commit", "-m", "docs(findings): another name")
	regIDRunGitT(t, dir, "push", "origin", "a-"+oddBranch, ":worker-a-branch")
	regIDRunGitT(t, dir, "fetch", "-q", "--prune", "origin")
	t.Chdir(dir)
	t.Setenv("DESKPUSHGUARD_FAKE_STATE", "NONE")
	branch := "refs/heads/b-" + oddBranch
	var stderr strings.Builder
	rc := run([]string{"origin", "https://github.com/medici-finance/assay.git"}, strings.NewReader(branch+" "+own+" "+branch+" "+strings.Repeat("0", 40)+"\n"), &stderr)
	out := stderr.String()
	if rc != deskkit.ExitRefused || strings.ContainsAny(out, "\u202e\u009b") {
		t.Errorf("rc = %d, %q", rc, out)
	}
	const shown = `x\u202ey\u009bz`
	for _, want := range []string{`register entry "` + folder + "b" + shown + `.md" claims`, `claimed by "` + folder + "a" + shown + `.md" on`, `a-x\u202ey`, `b-x\u202ey`} {
		if !strings.Contains(out, want) {
			t.Errorf("%s is not in %s", want, out)
		}
	}
	var b strings.Builder
	if n, err := (plain{&b}).Write([]byte("a\tb\xff\"é\r\n")); n != 9 || err != nil || b.String() != "a\tb\\xff\"é\\r\n" {
		t.Errorf("%d, %v, %q", n, err, b.String())
	}
}

// A folder that does not load hides neither the ids of the pushed change nor those of the other branch, and the
// check says that it did not see everything.
func TestRun_RegisterIDsBesideAnUnreadableFolder(t *testing.T) {
	t.Setenv("DESKPUSHGUARD_FAKE_STATE", "NONE")
	const said = "COULD-NOT-CHECK all register ids of worker-b-branch"
	for name, tc := range map[string]struct {
		theirs, gone string
		rc           int
	}{
		"same id, intact":                       {"F-39", "", deskkit.ExitRefused},
		"same id, folder of the push missing":   {"F-39", "HEAD:a", deskkit.ExitRefused},
		"same id, folder of the other missing":  {"F-39", "origin/worker-a-branch:a", deskkit.ExitRefused},
		"same id, a later folder missing":       {"F-39", "HEAD:zz", deskkit.ExitRefused},
		"other id, intact":                      {"F-40", "", deskkit.ExitOK},
		"other id, folder of the push missing":  {"F-40", "HEAD:a", deskkit.ExitOK},
		"other id, folder of the other missing": {"F-40", "origin/worker-a-branch:a", deskkit.ExitOK},
		"same id, but its file missing":         {"F-39", "origin/worker-a-branch:docs/streams/findings/2026-08-01-worker-a-finding.md", deskkit.ExitOK},
	} {
		t.Run(name, func(t *testing.T) {
			dir, own, _ := newRegisterIDCollisionFixture(t, tc.theirs, "F-39")
			for _, branch := range []string{"other", own} { // each side has folders before and after its entry
				if branch == "other" {
					regIDRunGitT(t, dir, "checkout", "-q", "-b", branch, "origin/worker-a-branch")
				} else {
					regIDRunGitT(t, dir, "checkout", "-q", branch)
				}
				regIDWriteFile(t, dir, "a/1", branch)
				regIDWriteFile(t, dir, "zz/1", branch)
				regIDRunGitT(t, dir, "add", ".")
				regIDRunGitT(t, dir, "commit", "-m", "docs: add folders")
			}
			regIDRunGitT(t, dir, "push", "origin", "other:worker-a-branch")
			sha := regIDRunGitT(t, dir, "rev-parse", "HEAD")
			if tc.gone != "" {
				dropObject(t, dir, tc.gone)
			}
			defer chdir(t, dir)()
			var stderr strings.Builder
			rc := run([]string{"origin", "https://github.com/example-org/tracker.git"},
				strings.NewReader("refs/heads/"+own+" "+sha+" refs/heads/"+own+" 0000000000000000000000000000000000000000\n"), &stderr)
			if rc != tc.rc || strings.Contains(stderr.String(), "claims id") != (tc.rc == deskkit.ExitRefused) {
				t.Errorf("rc=%d, want %d\n%s", rc, tc.rc, stderr.String())
			}
			if strings.Contains(stderr.String(), said) != (tc.gone != "") {
				t.Errorf("says that it could not read everything: %v\n%s", tc.gone == "", stderr.String())
			}
		})
	}
}

// TestExtractRegisterID_MatchesStatusgenYAMLSemantics is the #764 item-1 alignment proof:
// the guard now reads the `id:` the SAME way statusgen's authoritative duplicateIDs gate does
// (splitFrontmatter + yaml.v3), not the looser unanchored line regex it used before. Each
// case names a divergence the old regex got wrong.
func TestExtractRegisterID_MatchesStatusgenYAMLSemantics(t *testing.T) {
	cases := []struct {
		name    string
		content string
		want    string
	}{
		{
			name:    "id below a field that holds an indented line of dashes",
			content: "---\nnote: |\n  ---\nid: F-1\n---\n\nBody.\n",
			want:    "F-1",
		},
		{
			name:    "bare id in frontmatter",
			content: "---\nid: F-1\ndate: \"2026-08-01\"\n---\n\nBody.\n",
			want:    "F-1",
		},
		{
			name:    "quoted id in frontmatter",
			content: "---\nid: \"F-2\"\n---\nBody.\n",
			want:    "F-2",
		},
		{
			// yaml.v3 accepts whitespace before the colon and reads the key as "id"; the old
			// `^id:` line regex required the colon flush against "id" and so failed open here,
			// missing a real id (and any collision it carried).
			name:    "whitespace before colon (id :)",
			content: "---\nid : F-3\ndate: \"2026-08-01\"\n---\nBody.\n",
			want:    "F-3",
		},
		{
			// statusgen only ever reads the frontmatter block, so an `id:` appearing only in
			// the body (e.g. a fenced example) is NOT the entry's id. The old multiline regex
			// scanned the whole file and would surface this phantom id.
			name:    "id only in body, not frontmatter",
			content: "---\ndate: \"2026-08-01\"\n---\n\nExample: `id: F-phantom` shown below.\n",
			want:    "",
		},
		{
			// yaml.v3 rejects duplicate mapping keys — statusgen reds authoritatively on the
			// same file — so the guard fails open (skip) rather than silently taking the first,
			// as the old regex did.
			name:    "duplicate id keys",
			content: "---\nid: F-a\nid: F-b\n---\nBody.\n",
			want:    "",
		},
		{
			name:    "no frontmatter fence at all",
			content: "# heading, no fence\nid: F-nope\n",
			want:    "",
		},
		{
			name:    "frontmatter present but no id key",
			content: "---\ndate: \"2026-08-01\"\ntitle: \"x\"\n---\nBody.\n",
			want:    "",
		},
		{
			// CRLF must be normalized (statusgen does this) or the whole file is swallowed as
			// unterminated frontmatter and the id is lost.
			name:    "CRLF line endings",
			content: "---\r\nid: F-crlf\r\ndate: \"2026-08-01\"\r\n---\r\nBody.\r\n",
			want:    "F-crlf",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := extractRegisterID(tc.content); got != tc.want {
				t.Errorf("extractRegisterID() = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestCheckRegisterIDCollisions_DetectsInPlaceModifiedID is the #764 item-2 (MODIFY) proof:
// an id changed IN PLACE on an existing entry is a MODIFY, not an ADD. The old
// `--diff-filter=A` scan let it past the advisory layer; `--diff-filter=AM` catches it.
func TestCheckRegisterIDCollisions_DetectsInPlaceModifiedID(t *testing.T) {
	remoteDir := t.TempDir()
	regIDRunGitT(t, remoteDir, "init", "--bare", "-b", "main")

	seed := t.TempDir()
	regIDRunGitT(t, seed, "init", "-b", "main")
	regIDRunGitT(t, seed, "config", "user.email", "seed@test")
	regIDRunGitT(t, seed, "config", "user.name", "seed")
	regIDRunGitT(t, seed, "remote", "add", "origin", remoteDir)
	regIDWriteFile(t, seed, "README.md", "# repo\n")
	// An existing findings entry already landed on main, id F-original.
	regIDWriteFile(t, seed, "docs/streams/findings/2026-07-01-existing.md",
		"---\nid: F-original\ndate: \"2026-07-01\"\ntitle: \"existing\"\n---\n\nBody.\n")
	regIDRunGitT(t, seed, "add", ".")
	regIDRunGitT(t, seed, "commit", "-m", "chore: initial commit on main")
	regIDRunGitT(t, seed, "push", "origin", "main")

	// Worker A: in-flight sibling ADDS a new entry claiming F-collide.
	workerA := t.TempDir()
	regIDRunGitT(t, workerA, "clone", remoteDir, ".")
	regIDRunGitT(t, workerA, "config", "user.email", "a@test")
	regIDRunGitT(t, workerA, "config", "user.name", "worker-a")
	regIDRunGitT(t, workerA, "checkout", "-b", "worker-a-branch", "origin/main")
	regIDWriteFile(t, workerA, "docs/streams/findings/2026-08-01-worker-a-finding.md",
		"---\nid: F-collide\ndate: \"2026-08-01\"\ntitle: \"worker A\"\n---\n\nBody.\n")
	regIDRunGitT(t, workerA, "add", ".")
	regIDRunGitT(t, workerA, "commit", "-m", "docs(findings): worker A")
	regIDRunGitT(t, workerA, "push", "origin", "worker-a-branch")

	// Worker B: MODIFIES the existing entry in place, re-iding F-original -> F-collide.
	workerB := t.TempDir()
	regIDRunGitT(t, workerB, "clone", remoteDir, ".")
	regIDRunGitT(t, workerB, "config", "user.email", "b@test")
	regIDRunGitT(t, workerB, "config", "user.name", "worker-b")
	regIDRunGitT(t, workerB, "checkout", "-b", "worker-b-branch", "origin/main")
	regIDWriteFile(t, workerB, "docs/streams/findings/2026-07-01-existing.md",
		"---\nid: F-collide\ndate: \"2026-07-01\"\ntitle: \"existing (re-ided in place)\"\n---\n\nBody.\n")
	regIDRunGitT(t, workerB, "add", ".")
	regIDRunGitT(t, workerB, "commit", "-m", "docs(findings): re-id existing entry in place")
	headSHA := regIDRunGitT(t, workerB, "rev-parse", "HEAD")

	collisions, err := checkRegisterIDCollisions(workerB, "origin", "worker-b-branch", headSHA)
	if err != nil {
		t.Fatalf("checkRegisterIDCollisions error: %v", err)
	}
	if len(collisions) != 1 {
		t.Fatalf("expected exactly 1 collision from the in-place MODIFY, got %d: %+v", len(collisions), collisions)
	}
	c := collisions[0]
	if c.id != "F-collide" {
		t.Errorf("collision id = %q, want F-collide", c.id)
	}
	if !strings.Contains(c.ownPath, "2026-07-01-existing.md") {
		t.Errorf("collision ownPath = %q, want the in-place-modified existing.md", c.ownPath)
	}
	if c.sourceBranch != "origin/worker-a-branch" {
		t.Errorf("collision sourceBranch = %q, want origin/worker-a-branch", c.sourceBranch)
	}
}

// TestCheckRegisterIDCollisions_SkipsIdenticalPathButKeepsAddedVsAdded is the
// identical-path false-positive fix's regression proof, asserting BOTH halves in one test so
// the narrowing can never silently disable the real control:
//
//	(a) the SAME register entry file touched on both this branch and an in-flight sibling
//	    (same path, same id) NO LONGER refuses — it is a merge concern, not an id collision;
//	(b) two DIFFERENT files independently claiming the same id STILL refuse — the genuine
//	    added-vs-added collision this guard exists to catch.
//
// Without the ownPath == path skip in checkRegisterIDCollisions, sub-test (a) reports a
// spurious collision (the observed false positive that blocked legitimate pushes).
func TestCheckRegisterIDCollisions_SkipsIdenticalPathButKeepsAddedVsAdded(t *testing.T) {
	t.Run("identical path modified on both sides is NOT a collision", func(t *testing.T) {
		remoteDir := t.TempDir()
		regIDRunGitT(t, remoteDir, "init", "--bare", "-b", "main")

		seed := t.TempDir()
		regIDRunGitT(t, seed, "init", "-b", "main")
		regIDRunGitT(t, seed, "config", "user.email", "seed@test")
		regIDRunGitT(t, seed, "config", "user.name", "seed")
		regIDRunGitT(t, seed, "remote", "add", "origin", remoteDir)
		regIDWriteFile(t, seed, "README.md", "# repo\n")
		// An existing findings entry already on main, id F-shared.
		regIDWriteFile(t, seed, "docs/streams/findings/2026-07-01-existing.md",
			"---\nid: F-shared\ndate: \"2026-07-01\"\ntitle: \"existing\"\n---\n\nBody.\n")
		regIDRunGitT(t, seed, "add", ".")
		regIDRunGitT(t, seed, "commit", "-m", "chore: initial commit on main")
		regIDRunGitT(t, seed, "push", "origin", "main")

		// Worker A: in-flight sibling MODIFIES the SAME existing entry in place, keeping its
		// id F-shared (so A's branch is a non-ancestor of main and carries the same path+id).
		workerA := t.TempDir()
		regIDRunGitT(t, workerA, "clone", remoteDir, ".")
		regIDRunGitT(t, workerA, "config", "user.email", "a@test")
		regIDRunGitT(t, workerA, "config", "user.name", "worker-a")
		regIDRunGitT(t, workerA, "checkout", "-b", "worker-a-branch", "origin/main")
		regIDWriteFile(t, workerA, "docs/streams/findings/2026-07-01-existing.md",
			"---\nid: F-shared\ndate: \"2026-07-01\"\ntitle: \"existing (edited by A)\"\n---\n\nBody, A's edit.\n")
		regIDRunGitT(t, workerA, "add", ".")
		regIDRunGitT(t, workerA, "commit", "-m", "docs(findings): A edits existing entry")
		regIDRunGitT(t, workerA, "push", "origin", "worker-a-branch")

		// Worker B: MODIFIES the SAME file at the SAME path in place, also keeping id F-shared.
		// This is a merge question on one file, NOT an added-vs-added id collision.
		workerB := t.TempDir()
		regIDRunGitT(t, workerB, "clone", remoteDir, ".")
		regIDRunGitT(t, workerB, "config", "user.email", "b@test")
		regIDRunGitT(t, workerB, "config", "user.name", "worker-b")
		regIDRunGitT(t, workerB, "checkout", "-b", "worker-b-branch", "origin/main")
		regIDWriteFile(t, workerB, "docs/streams/findings/2026-07-01-existing.md",
			"---\nid: F-shared\ndate: \"2026-07-01\"\ntitle: \"existing (edited by B)\"\n---\n\nBody, B's edit.\n")
		regIDRunGitT(t, workerB, "add", ".")
		regIDRunGitT(t, workerB, "commit", "-m", "docs(findings): B edits existing entry")
		headSHA := regIDRunGitT(t, workerB, "rev-parse", "HEAD")

		collisions, err := checkRegisterIDCollisions(workerB, "origin", "worker-b-branch", headSHA)
		if err != nil {
			t.Fatalf("checkRegisterIDCollisions error: %v", err)
		}
		if len(collisions) != 0 {
			t.Fatalf("identical-path modify on both sides is a merge concern, not an id collision; expected 0, got %d: %+v", len(collisions), collisions)
		}
	})

	t.Run("different paths with same id IS still a collision", func(t *testing.T) {
		dir, ownBranch, ownSHA := newRegisterIDCollisionFixture(t, "F-39", "F-39")

		collisions, err := checkRegisterIDCollisions(dir, "origin", ownBranch, ownSHA)
		if err != nil {
			t.Fatalf("checkRegisterIDCollisions error: %v", err)
		}
		if len(collisions) != 1 {
			t.Fatalf("added-vs-added collision (distinct paths, same id) must still refuse; expected 1, got %d: %+v", len(collisions), collisions)
		}
		if collisions[0].ownPath == collisions[0].sourcePath {
			t.Fatalf("real collision must be between DIFFERENT paths, got identical: %+v", collisions[0])
		}
	})
}

// TestCheckRegisterIDCollisions_IdAlreadyOnMainSameFile_NotAClaim is the #189 primary proof:
// a branch that MODIFIES an existing findings entry for an unrelated reason (repointing a
// backtick path) WITHOUT touching its `id:` does not stake a new claim on that id — the id is
// already on origin/main in the same file — so it cannot collide with a sibling branch that
// merely carries an unmodified copy of the same entry. Before the fix, the MODIFY was flagged
// against every remote-tracking ref that carried the file, an unsatisfiable refusal (renaming
// an id already on main is the actual defect).
func TestCheckRegisterIDCollisions_IdAlreadyOnMainSameFile_NotAClaim(t *testing.T) {
	remoteDir := t.TempDir()
	regIDRunGitT(t, remoteDir, "init", "--bare", "-b", "main")

	seed := t.TempDir()
	regIDRunGitT(t, seed, "init", "-b", "main")
	regIDRunGitT(t, seed, "config", "user.email", "seed@test")
	regIDRunGitT(t, seed, "config", "user.name", "seed")
	regIDRunGitT(t, seed, "remote", "add", "origin", remoteDir)
	regIDWriteFile(t, seed, "README.md", "# repo\n")
	// An existing findings entry, id F-existing, already landed on main.
	regIDWriteFile(t, seed, "docs/streams/findings/2026-07-01-existing.md",
		"---\nid: F-existing\ndate: \"2026-07-01\"\ntitle: \"existing\"\n---\n\nSee `old/path.md`.\n")
	regIDRunGitT(t, seed, "add", ".")
	regIDRunGitT(t, seed, "commit", "-m", "chore: initial commit on main")
	regIDRunGitT(t, seed, "push", "origin", "main")

	// Worker A: an in-flight sibling that does unrelated work (adds a new unrelated file, so it
	// is NOT an ancestor of main) and thereby still carries an UNMODIFIED copy of the existing
	// entry. It is pushed and live.
	workerA := t.TempDir()
	regIDRunGitT(t, workerA, "clone", remoteDir, ".")
	regIDRunGitT(t, workerA, "config", "user.email", "a@test")
	regIDRunGitT(t, workerA, "config", "user.name", "worker-a")
	regIDRunGitT(t, workerA, "checkout", "-b", "worker-a-branch", "origin/main")
	regIDWriteFile(t, workerA, "docs/notes/unrelated.md", "unrelated work\n")
	regIDRunGitT(t, workerA, "add", ".")
	regIDRunGitT(t, workerA, "commit", "-m", "docs: unrelated work")
	regIDRunGitT(t, workerA, "push", "origin", "worker-a-branch")

	// Worker B: MODIFIES the existing entry for an unrelated reason — repoints the backtick path
	// — leaving the id F-existing untouched.
	workerB := t.TempDir()
	regIDRunGitT(t, workerB, "clone", remoteDir, ".")
	regIDRunGitT(t, workerB, "config", "user.email", "b@test")
	regIDRunGitT(t, workerB, "config", "user.name", "worker-b")
	regIDRunGitT(t, workerB, "checkout", "-b", "worker-b-branch", "origin/main")
	regIDWriteFile(t, workerB, "docs/streams/findings/2026-07-01-existing.md",
		"---\nid: F-existing\ndate: \"2026-07-01\"\ntitle: \"existing\"\n---\n\nSee `new/path.md`.\n")
	regIDRunGitT(t, workerB, "add", ".")
	regIDRunGitT(t, workerB, "commit", "-m", "docs(findings): repoint backtick path")
	headSHA := regIDRunGitT(t, workerB, "rev-parse", "HEAD")

	collisions, err := checkRegisterIDCollisions(workerB, "origin", "worker-b-branch", headSHA)
	if err != nil {
		t.Fatalf("checkRegisterIDCollisions error: %v", err)
	}
	if len(collisions) != 0 {
		t.Fatalf("expected 0 collisions — F-existing is already on main in the same file, not a "+
			"new claim — got %d: %+v", len(collisions), collisions)
	}
}

// TestCheckRegisterIDCollisions_StaleSourceRefDropped is the #189 stale-ref proof: a sibling
// branch that carries a NEW colliding id but was merged and DELETED on the remote leaves a stale
// refs/remotes/origin/<name> behind locally. `git branch -r` still lists it, so before the fix
// the check reported a collision against a branch that no longer exists. Confirming liveness
// against origin (ls-remote) drops the stale ref.
func TestCheckRegisterIDCollisions_StaleSourceRefDropped(t *testing.T) {
	remoteDir := t.TempDir()
	regIDRunGitT(t, remoteDir, "init", "--bare", "-b", "main")

	seed := t.TempDir()
	regIDRunGitT(t, seed, "init", "-b", "main")
	regIDRunGitT(t, seed, "config", "user.email", "seed@test")
	regIDRunGitT(t, seed, "config", "user.name", "seed")
	regIDRunGitT(t, seed, "remote", "add", "origin", remoteDir)
	regIDWriteFile(t, seed, "README.md", "# repo\n")
	regIDRunGitT(t, seed, "add", ".")
	regIDRunGitT(t, seed, "commit", "-m", "chore: initial commit on main")
	regIDRunGitT(t, seed, "push", "origin", "main")

	// Worker A: adds a NEW entry claiming F-99, pushes — worker B fetches origin/worker-a-branch
	// at clone time — then the branch is DELETED on the remote (merged elsewhere and cleaned up).
	workerA := t.TempDir()
	regIDRunGitT(t, workerA, "clone", remoteDir, ".")
	regIDRunGitT(t, workerA, "config", "user.email", "a@test")
	regIDRunGitT(t, workerA, "config", "user.name", "worker-a")
	regIDRunGitT(t, workerA, "checkout", "-b", "worker-a-branch", "origin/main")
	regIDWriteFile(t, workerA, "docs/streams/findings/2026-08-01-a.md",
		"---\nid: F-99\ndate: \"2026-08-01\"\ntitle: \"a\"\n---\n\nBody.\n")
	regIDRunGitT(t, workerA, "add", ".")
	regIDRunGitT(t, workerA, "commit", "-m", "docs(findings): a")
	regIDRunGitT(t, workerA, "push", "origin", "worker-a-branch")

	// Worker B clones (fetching origin/worker-a-branch), then worker A's branch is deleted on the
	// remote — worker B's remote-tracking ref for it is now stale.
	workerB := t.TempDir()
	regIDRunGitT(t, workerB, "clone", remoteDir, ".")
	regIDRunGitT(t, workerB, "config", "user.email", "b@test")
	regIDRunGitT(t, workerB, "config", "user.name", "worker-b")
	regIDRunGitT(t, workerA, "push", "origin", "--delete", "worker-a-branch")

	// Sanity: worker B still carries the stale remote-tracking ref (it did not prune).
	if brOut := regIDRunGitT(t, workerB, "branch", "-r"); !strings.Contains(brOut, "origin/worker-a-branch") {
		t.Fatalf("fixture invariant broken: worker B should still hold the stale origin/worker-a-branch; got:\n%s", brOut)
	}

	regIDRunGitT(t, workerB, "checkout", "-b", "worker-b-branch", "origin/main")
	regIDWriteFile(t, workerB, "docs/streams/findings/2026-08-01-b.md",
		"---\nid: F-99\ndate: \"2026-08-01\"\ntitle: \"b\"\n---\n\nBody.\n")
	regIDRunGitT(t, workerB, "add", ".")
	regIDRunGitT(t, workerB, "commit", "-m", "docs(findings): b")
	headSHA := regIDRunGitT(t, workerB, "rev-parse", "HEAD")

	collisions, err := checkRegisterIDCollisions(workerB, "origin", "worker-b-branch", headSHA)
	if err != nil {
		t.Fatalf("checkRegisterIDCollisions error: %v", err)
	}
	if len(collisions) != 0 {
		t.Fatalf("expected 0 collisions — origin/worker-a-branch is a stale remote-tracking ref "+
			"(deleted on origin) — got %d: %+v", len(collisions), collisions)
	}
}

// TestCheckRegisterIDCollisions_LiveSourceRefReportedAsLive is the #189 ask-3 proof: a real,
// in-flight collision is reported with its source ref confirmed live against origin.
func TestCheckRegisterIDCollisions_LiveSourceRefReportedAsLive(t *testing.T) {
	dir, ownBranch, ownSHA := newRegisterIDCollisionFixture(t, "F-39", "F-39")

	collisions, err := checkRegisterIDCollisions(dir, "origin", ownBranch, ownSHA)
	if err != nil {
		t.Fatalf("checkRegisterIDCollisions error: %v", err)
	}
	if len(collisions) != 1 {
		t.Fatalf("expected exactly 1 collision, got %d: %+v", len(collisions), collisions)
	}
	if collisions[0].sourceLive != livenessLive {
		t.Errorf("sourceLive = %v, want livenessLive — origin/worker-a-branch is still on origin",
			collisions[0].sourceLive)
	}
}

// TestRun_RefusalNamesSourceRefLiveness is the #189 ask-3 end-to-end proof: the refusal message
// tells the reader the colliding source ref is live.
func TestRun_RefusalNamesSourceRefLiveness(t *testing.T) {
	dir, ownBranch, ownSHA := newRegisterIDCollisionFixture(t, "F-39", "F-39")

	old, err := os.Getwd()
	if err != nil {
		t.Fatalf("os.Getwd: %v", err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("os.Chdir(%s): %v", dir, err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(old); err != nil {
			t.Fatalf("restore os.Chdir(%s): %v", old, err)
		}
	})
	t.Setenv("DESKPUSHGUARD_FAKE_STATE", "NONE")

	stdin := strings.NewReader("refs/heads/" + ownBranch + " " + ownSHA + " refs/heads/" + ownBranch + " 0000000000000000000000000000000000000000\n")
	var stderr strings.Builder
	rc := run([]string{"origin", "https://github.com/medici-finance/assay.git"}, stdin, &stderr)

	if rc != deskkit.ExitRefused {
		t.Fatalf("rc = %d, want ExitRefused(%d). stderr:\n%s", rc, deskkit.ExitRefused, stderr.String())
	}
	if !strings.Contains(stderr.String(), "source ref live") {
		t.Errorf("expected stderr to report the source ref liveness (source ref live), got:\n%s", stderr.String())
	}
}

// TestCheckRegisterIDCollisions_DoesNotSkipBranchNamedLikeHEAD is the #764 item-2 (ref-skip)
// proof: a sibling branch whose name merely ENDS in "HEAD" must still be scanned. The old
// HasSuffix(b, "HEAD") skip silently excluded it; the exact-match origin/HEAD skip does not.
func TestCheckRegisterIDCollisions_DoesNotSkipBranchNamedLikeHEAD(t *testing.T) {
	remoteDir := t.TempDir()
	regIDRunGitT(t, remoteDir, "init", "--bare", "-b", "main")

	seed := t.TempDir()
	regIDRunGitT(t, seed, "init", "-b", "main")
	regIDRunGitT(t, seed, "config", "user.email", "seed@test")
	regIDRunGitT(t, seed, "config", "user.name", "seed")
	regIDRunGitT(t, seed, "remote", "add", "origin", remoteDir)
	regIDWriteFile(t, seed, "README.md", "# repo\n")
	regIDRunGitT(t, seed, "add", ".")
	regIDRunGitT(t, seed, "commit", "-m", "chore: initial commit on main")
	regIDRunGitT(t, seed, "push", "origin", "main")

	// Worker A pushes an in-flight sibling branch whose name ends in "HEAD".
	workerA := t.TempDir()
	regIDRunGitT(t, workerA, "clone", remoteDir, ".")
	regIDRunGitT(t, workerA, "config", "user.email", "a@test")
	regIDRunGitT(t, workerA, "config", "user.name", "worker-a")
	regIDRunGitT(t, workerA, "checkout", "-b", "detached-HEAD", "origin/main")
	regIDWriteFile(t, workerA, "docs/streams/findings/2026-08-01-a.md",
		"---\nid: F-99\ndate: \"2026-08-01\"\ntitle: \"a\"\n---\n\nBody.\n")
	regIDRunGitT(t, workerA, "add", ".")
	regIDRunGitT(t, workerA, "commit", "-m", "docs(findings): a")
	regIDRunGitT(t, workerA, "push", "origin", "detached-HEAD")

	workerB := t.TempDir()
	regIDRunGitT(t, workerB, "clone", remoteDir, ".")
	regIDRunGitT(t, workerB, "config", "user.email", "b@test")
	regIDRunGitT(t, workerB, "config", "user.name", "worker-b")
	regIDRunGitT(t, workerB, "checkout", "-b", "worker-b-branch", "origin/main")
	regIDWriteFile(t, workerB, "docs/streams/findings/2026-08-01-b.md",
		"---\nid: F-99\ndate: \"2026-08-01\"\ntitle: \"b\"\n---\n\nBody.\n")
	regIDRunGitT(t, workerB, "add", ".")
	regIDRunGitT(t, workerB, "commit", "-m", "docs(findings): b")
	headSHA := regIDRunGitT(t, workerB, "rev-parse", "HEAD")

	collisions, err := checkRegisterIDCollisions(workerB, "origin", "worker-b-branch", headSHA)
	if err != nil {
		t.Fatalf("checkRegisterIDCollisions error: %v", err)
	}
	if len(collisions) != 1 {
		t.Fatalf("expected the branch ending in HEAD to still be scanned (1 collision), got %d: %+v", len(collisions), collisions)
	}
	if collisions[0].sourceBranch != "origin/detached-HEAD" {
		t.Errorf("sourceBranch = %q, want origin/detached-HEAD", collisions[0].sourceBranch)
	}
}
