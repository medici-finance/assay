package main

// edit_test.go — `deskpr edit`, the verb that corrects an OPEN PR's body/title text.
//
// FAIL-FIRST. Every assertion here was observed RED before edit.go existed: with no `edit`
// case in main.go's switch, `run([]string{"edit", …})` fell through to the unknown-
// subcommand arm and returned exit 5 for every one of them. That makes the four refusal
// subtests pass VACUOUSLY on the unfixed tree — a refusal for the wrong reason. Five went
// genuinely RED there and cannot be satisfied by any refusal at all:
// TestEditSuccessPostsTheReviewNotice, TestEditMayAddATrailerToAPreTrailerPR,
// TestEditNoopsWhenTheTextAlreadyMatches, TestEditReportsALandedEditWhoseNoticeFailed and
// TestEditGoesThroughThePublicRepoGate.
//
// Because the refusal cases cannot rest on the exit code alone, each asserts on the
// refusal's OWN evidence — zero `gh pr edit`/`gh pr comment` argv, and where two guards
// would both produce exit 5, on the message that says which one fired — and each names,
// in its comment, the mutation that re-reds it against the FIXED code. Those mutations
// were run: A (drop the trailer-immutability arm) reds TestEditRefusesATrailerChange;
// dropping the body scan reds TestEditRefusesASecretInTheBody; dropping the title scan
// reds TestEditRefusesASecretInTheTitle; dropping the no-open-PR arm panics
// TestEditRefusesWithNoOpenPR on a nil PR; dropping the noop reds
// TestEditNoopsWhenTheTextAlreadyMatches; dropping the comment post reds
// TestEditSuccessPostsTheReviewNotice; dropping the public-repo gate reds
// TestEditGoesThroughThePublicRepoGate.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// writeTempFile stages a --body-file for a subtest and returns its path.
func writeTempFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "body.md")
	writeFile(t, path, content)
	return path
}

// editCalls returns the recorded `gh pr edit` argvs — the writes this verb exists to make,
// and the thing every refusal test must show ZERO of.
func editCalls(calls [][]string) [][]string {
	var out [][]string
	for _, c := range ghCalls(calls) {
		if len(c) >= 3 && c[1] == "pr" && c[2] == "edit" {
			out = append(out, c)
		}
	}
	return out
}

// commentCalls returns the recorded `gh pr comment` argvs — the re-review notice.
func commentCalls(calls [][]string) [][]string {
	var out [][]string
	for _, c := range ghCalls(calls) {
		if len(c) >= 3 && c[1] == "pr" && c[2] == "comment" {
			out = append(out, c)
		}
	}
	return out
}

// argAfter returns the value following flag in an argv, or "" when the flag is absent.
func argAfter(c []string, flag string) string {
	for i, a := range c {
		if a == flag && i+1 < len(c) {
			return c[i+1]
		}
	}
	return ""
}

// TestEditRefusesWithNoOpenPR — the branch has no OPEN PR, so there is nothing to edit.
// The listing is --state open, so this ONE refusal is also how a merged or a closed PR is
// refused: neither appears in it. Nothing may be written on this path.
//
// Re-red against the fixed code: delete the `if pr == nil { return … }` arm in cmdEdit and
// this goes from exit 5 to a nil-pointer panic reading pr.Number — i.e. the guard is what
// the refusal rests on, not an accident of the fake.
func TestEditRefusesWithNoOpenPR(t *testing.T) {
	work := newBaseFixture(t)
	calls := withEnv(t, work)
	// FAKEGH_LIST_HAS_PR deliberately UNSET: `gh pr list --state open` returns [].
	bodyPath := writeTempFile(t, "corrected text\nBrief: fixture/01\n")

	rc := run([]string{"edit", "--body-file", bodyPath})
	if rc != deskkit.ExitRefused {
		t.Fatalf("edit with no open PR rc = %d, want %d (refused)", rc, deskkit.ExitRefused)
	}
	if got := editCalls(*calls); len(got) != 0 {
		t.Fatalf("the refusal still edited the PR: %v", got)
	}
	if got := commentCalls(*calls); len(got) != 0 {
		t.Fatalf("the refusal still posted the re-review notice: %v", got)
	}
}

// TestEditRefusesATrailerChange — the body's link trailer is the derived board's edge from
// the PR to its work item. A body-rewrite verb that could re-point it (or drop it) would
// make that edge assertable exactly once, at create time, and silently revocable forever
// after. The PR's current body carries `Brief: fixture/01`; a replacement naming
// `Issue: #77` is refused, and nothing is written.
//
// Re-red against the fixed code: drop the `hadLink && oldLink != newLink` refusal in
// cmdEdit and this subtest alone goes green-to-red — the edit succeeds (exit 0) with the
// PR re-pointed at a different work item.
func TestEditRefusesATrailerChange(t *testing.T) {
	t.Run("changed", func(t *testing.T) {
		work := newBaseFixture(t)
		calls := withEnv(t, work)
		t.Setenv("FAKEGH_LIST_HAS_PR", "1")
		t.Setenv("FAKEGH_PR_BODY", "the original body\nBrief: fixture/01\n")
		bodyPath := writeTempFile(t, "corrected text\nIssue: #77\n")

		rc := run([]string{"edit", "--body-file", bodyPath})
		if rc != deskkit.ExitRefused {
			t.Fatalf("edit re-pointing the trailer rc = %d, want %d (refused)", rc, deskkit.ExitRefused)
		}
		if got := editCalls(*calls); len(got) != 0 {
			t.Fatalf("the refusal still edited the PR: %v", got)
		}
	})

	// regression: F-resolving-trailer
	// Turning `Issue: #77` (related, do not close) into `Fixes: #77` (close on merge) on an
	// existing PR changes what the link asserts, so it is a trailer change and is refused.
	t.Run("issue to resolving", func(t *testing.T) {
		work := newBaseFixture(t)
		calls := withEnv(t, work)
		t.Setenv("FAKEGH_LIST_HAS_PR", "1")
		t.Setenv("FAKEGH_PR_BODY", "the original body\nIssue: #77\n")
		bodyPath := writeTempFile(t, "corrected text\nFixes: #77\n")

		rc := run([]string{"edit", "--body-file", bodyPath})
		if rc != deskkit.ExitRefused {
			t.Fatalf("edit Issue: -> Fixes: rc = %d, want %d (refused)", rc, deskkit.ExitRefused)
		}
		if got := editCalls(*calls); len(got) != 0 {
			t.Fatalf("the refusal still edited the PR: %v", got)
		}
	})

	// Removal is the same rule seen from the other side, and it is caught EARLIER — by the
	// same requireTrailer grammar create runs, before any network call. Asserting it here
	// pins that a replacement body cannot simply drop the link.
	t.Run("removed", func(t *testing.T) {
		work := newBaseFixture(t)
		calls := withEnv(t, work)
		t.Setenv("FAKEGH_LIST_HAS_PR", "1")
		bodyPath := writeTempFile(t, "corrected text with no link line at all\n")

		rc := run([]string{"edit", "--body-file", bodyPath})
		if rc != deskkit.ExitRefused {
			t.Fatalf("edit dropping the trailer rc = %d, want %d (refused)", rc, deskkit.ExitRefused)
		}
		if got := editCalls(*calls); len(got) != 0 {
			t.Fatalf("the refusal still edited the PR: %v", got)
		}
		if got := ghCalls(*calls); len(got) != 0 {
			t.Fatalf("the trailer grammar must refuse BEFORE any forge call; made %d: %v", len(got), got)
		}
	})
}

// TestEditRefusesASecretInTheBody — the replacement body faces the same secret scan the
// create path runs over the body it publishes, with the same audited
// --force-scan-override. A body carrying a credential is exit 5 and writes nothing.
//
// Re-red against the fixed code: remove the HandleScanRefusal(…, ScanSurface("PR body", …))
// call at the top of cmdEdit and the credential lands on the PR at exit 0.
func TestEditRefusesASecretInTheBody(t *testing.T) {
	work := newBaseFixture(t)
	calls := withEnv(t, work)
	t.Setenv("FAKEGH_LIST_HAS_PR", "1")
	bodyPath := writeTempFile(t, "token ghp_"+strings.Repeat("a", 30)+"\nBrief: fixture/01\n")

	rc := run([]string{"edit", "--body-file", bodyPath})
	if rc != deskkit.ExitRefused {
		t.Fatalf("edit with a credential in the body rc = %d, want %d (refused)", rc, deskkit.ExitRefused)
	}
	if got := editCalls(*calls); len(got) != 0 {
		t.Fatalf("the refusal still edited the PR: %v", got)
	}
	if got := ghCalls(*calls); len(got) != 0 {
		t.Fatalf("the body scan must refuse BEFORE any forge call; made %d: %v", len(got), got)
	}
}

// TestEditRefusesASecretInTheTitle — the title is the OTHER surface this verb publishes,
// so it is scanned too. A create whose title carried a credential was already refused;
// an edit that could set the same title without the scan would be the bypass.
func TestEditRefusesASecretInTheTitle(t *testing.T) {
	work := newBaseFixture(t)
	calls := withEnv(t, work)
	t.Setenv("FAKEGH_LIST_HAS_PR", "1")
	bodyPath := writeTempFile(t, "corrected text\nBrief: fixture/01\n")

	rc := run([]string{"edit", "--body-file", bodyPath, "--title", "ghp_" + strings.Repeat("b", 30)})
	if rc != deskkit.ExitRefused {
		t.Fatalf("edit with a credential in the title rc = %d, want %d (refused)", rc, deskkit.ExitRefused)
	}
	if got := editCalls(*calls); len(got) != 0 {
		t.Fatalf("the refusal still edited the PR: %v", got)
	}
}

// TestEditSuccessPostsTheReviewNotice — the whole point of the verb, and the one thing
// no refusal can imitate.
//
// It asserts three things a naive "call gh pr edit" implementation would miss:
//   - the edit argv carries --body-file (a real file, staged by the tool) and --title, and
//     names the PR the branch actually owns (#42, from the listing);
//   - a `gh pr comment` follows it, naming both changed surfaces — because a body edit
//     moves NO head SHA, so a head-keyed review monitor sees nothing otherwise. This is the
//     cell-reported invisibility the verb exists to close;
//   - NOTHING is pushed. `deskpr edit` touches text, never commits.
func TestEditSuccessPostsTheReviewNotice(t *testing.T) {
	work := newBaseFixture(t)
	calls := withEnv(t, work)
	t.Setenv("FAKEGH_LIST_HAS_PR", "1")
	t.Setenv("FAKEGH_PR_BODY", "the original body\nBrief: fixture/01\n")
	t.Setenv("FAKEGH_PR_TITLE", "the original title")
	bodyPath := writeTempFile(t, "the corrected body\nBrief: fixture/01\n")

	rc := run([]string{"edit", "--body-file", bodyPath, "--title", "the corrected title"})
	if rc != deskkit.ExitOK {
		t.Fatalf("edit rc = %d, want 0; calls: %v", rc, *calls)
	}

	edits := editCalls(*calls)
	if len(edits) != 1 {
		t.Fatalf("want exactly 1 `gh pr edit` call, got %d: %v", len(edits), edits)
	}
	e := edits[0]
	if !callContainsAll(e, "pr", "edit", "42", "-R", "example-org/tracker") {
		t.Fatalf("edit argv does not name the branch's own PR: %v", e)
	}
	if argAfter(e, "--body-file") == "" {
		t.Fatalf("edit argv carries no --body-file: %v", e)
	}
	if got := argAfter(e, "--title"); got != "the corrected title" {
		t.Fatalf("edit argv --title = %q, want %q", got, "the corrected title")
	}

	comments := commentCalls(*calls)
	if len(comments) != 1 {
		t.Fatalf("want exactly 1 `gh pr comment` re-review notice, got %d: %v — a body edit moves no head "+
			"SHA, so without this comment the change is invisible to a head-keyed review monitor",
			len(comments), comments)
	}
	if !callContainsAll(comments[0], "pr", "comment", "42", "-R", "example-org/tracker") {
		t.Fatalf("the notice was not posted on the branch's own PR: %v", comments[0])
	}

	if anyPush(*calls) {
		t.Fatalf("edit pushed — it edits TEXT and must never touch commits; calls: %v", *calls)
	}
	if anyGitForce(*calls) {
		t.Fatal("edit emitted a git force flag")
	}

	// The notice must NAME what changed; "something changed" gives a reviewer nothing to
	// act on. Assert on the rendered text rather than on the file the fake consumed.
	notice := reviewNotice([]string{"body", "title"})
	for _, want := range []string{"body and title", "re-review requested", "no head SHA"} {
		if !strings.Contains(notice, want) {
			t.Fatalf("the re-review notice does not mention %q:\n%s", want, notice)
		}
	}
}

// TestEditMayAddATrailerToAPreTrailerPR — the one asymmetry in the trailer rule, and it is
// deliberate. `deskpr update` refuses a PR whose body predates the trailer requirement and
// tells the worker to "edit the body, then re-run update"; before this verb, that
// instruction named no verb at all. A CURRENT body with no link may therefore GAIN one —
// which is not a bypass, because the replacement still faces the full exactly-one grammar.
func TestEditMayAddATrailerToAPreTrailerPR(t *testing.T) {
	work := newBaseFixture(t)
	calls := withEnv(t, work)
	t.Setenv("FAKEGH_LIST_HAS_PR", "1")
	t.Setenv("FAKEGH_PR_BODY", "a body written before the trailer rule existed\n")
	bodyPath := writeTempFile(t, "a body written before the trailer rule existed\nBrief: fixture/01\n")

	rc := run([]string{"edit", "--body-file", bodyPath})
	if rc != deskkit.ExitOK {
		t.Fatalf("edit adding a trailer to a pre-trailer PR rc = %d, want 0; calls: %v", rc, *calls)
	}
	if got := editCalls(*calls); len(got) != 1 {
		t.Fatalf("want exactly 1 `gh pr edit` call, got %d: %v", len(got), got)
	}
}

// TestEditNoopsWhenTheTextAlreadyMatches — update keys its noop on the head SHA; an edit
// moves no head, so the only honest answer to "has this already been done" is the content
// already on the PR. A noop must in particular not post a SECOND re-review comment on a PR
// nothing changed on — repeat notices are how a monitor learns to ignore them.
func TestEditNoopsWhenTheTextAlreadyMatches(t *testing.T) {
	work := newBaseFixture(t)
	calls := withEnv(t, work)
	t.Setenv("FAKEGH_LIST_HAS_PR", "1")
	t.Setenv("FAKEGH_PR_BODY", "already correct\n\\/usr/bin/tool\nBrief: fixture/01\n") // as GitLab holds it
	bodyPath := writeTempFile(t, "already correct\n/usr/bin/tool\nBrief: fixture/01\n")

	rc := run([]string{"edit", "--body-file", bodyPath})
	if rc != deskkit.ExitOK {
		t.Fatalf("edit noop rc = %d, want 0; calls: %v", rc, *calls)
	}
	if got := editCalls(*calls); len(got) != 0 {
		t.Fatalf("the noop still edited the PR: %v", got)
	}
	if got := commentCalls(*calls); len(got) != 0 {
		t.Fatalf("the noop still posted a re-review notice: %v", got)
	}
}

// TestEditReportsALandedEditWhoseNoticeFailed — the notice is not decoration. When the edit
// LANDS but the comment does not post, exit 0 would tell the caller the review desk had
// been informed when it had not, and a bare failure would read as "the edit failed" and
// send them to re-run it. Exit 6 carrying BOTH facts is the only reading that leaves
// nothing silent.
func TestEditReportsALandedEditWhoseNoticeFailed(t *testing.T) {
	work := newBaseFixture(t)
	calls := withEnv(t, work)
	t.Setenv("FAKEGH_LIST_HAS_PR", "1")
	t.Setenv("FAKEGH_PR_BODY", "the original body\nBrief: fixture/01\n")
	t.Setenv("FAKEGH_COMMENT_FAIL", "1")
	bodyPath := writeTempFile(t, "the corrected body\nBrief: fixture/01\n")

	rc := run([]string{"edit", "--body-file", bodyPath})
	if rc != deskkit.ExitUnverifiable {
		t.Fatalf("edit whose notice failed rc = %d, want %d (unverifiable)", rc, deskkit.ExitUnverifiable)
	}
	if got := editCalls(*calls); len(got) != 1 {
		t.Fatalf("the edit itself should have landed exactly once, got %d: %v", len(got), got)
	}
}

// TestEditRefusesWithoutABodyFile — --body-file is the only way a replacement body reaches
// the gates, so its absence is a refusal before anything else happens.
//
// It asserts on the refusal's MESSAGE, not just its exit code, and that distinction is the
// whole test: with the --body-file check deleted, readBody("", "") hands back an EMPTY body
// which the trailer grammar then refuses for a different reason — same exit 5, same zero
// forge calls, an operator told to add a trailer to a body they never supplied. Pinning the
// text is what makes the mutation visible. cmdEdit is called directly (rather than through
// run) because run reports only the code; the message goes to stderr.
func TestEditRefusesWithoutABodyFile(t *testing.T) {
	work := newBaseFixture(t)
	calls := withEnv(t, work)
	t.Setenv("FAKEGH_LIST_HAS_PR", "1")

	err := cmdEdit([]string{"--title", "a new title"})
	if deskkit.ExitCodeOf(err) != deskkit.ExitRefused {
		t.Fatalf("edit without --body-file rc = %d, want %d (refused)", deskkit.ExitCodeOf(err), deskkit.ExitRefused)
	}
	if !strings.Contains(err.Error(), "--body-file") {
		t.Fatalf("the refusal does not name the missing flag: %v", err)
	}
	if got := ghCalls(*calls); len(got) != 0 {
		t.Fatalf("the refusal still made %d forge call(s): %v", len(got), got)
	}
}

// TestEditGoesThroughThePublicRepoGate — the gate is asked about the REPOSITORY being
// written to (authorization is repository-scoped now, not per-item), so the repo argument
// is pinned, and a refusal must stop the edit.
func TestEditGoesThroughThePublicRepoGate(t *testing.T) {
	work := newBaseFixture(t)
	calls := withEnv(t, work)
	t.Setenv("FAKEGH_LIST_HAS_PR", "1")

	var gotOwner, gotRepo string
	var called int
	publicRepoGateFn = func(_ deskkit.RepoInfoFetcher, owner, repo string) error {
		called++
		gotOwner, gotRepo = owner, repo
		return deskkit.Refused("public-repo gate: stub refusal")
	}
	bodyPath := writeTempFile(t, "the corrected body\nBrief: fixture/01\n")

	if rc := run([]string{"edit", "--body-file", bodyPath}); rc != deskkit.ExitRefused {
		t.Fatalf("edit rc = %d, want %d (refused)", rc, deskkit.ExitRefused)
	}
	if called != 1 {
		t.Fatalf("gate called %d times, want exactly 1", called)
	}
	if gotOwner != "example-org" || gotRepo != "tracker" {
		t.Fatalf("gate asked about %s/%s, want example-org/tracker — a gate asked about the wrong "+
			"repo reads the wrong repo's visibility", gotOwner, gotRepo)
	}
	if got := editCalls(*calls); len(got) != 0 {
		t.Fatalf("the gate refused but the PR was still edited: %v", got)
	}
}

// TestEditRefusesWithNoLoopIdentity — edit is an OUTWARD verb, so it faces the same
// $DESK_LOOP check as create: with the variable unset a STOP.<loop> flag a human is
// holding has nothing to match and the halt silently fails.
func TestEditRefusesWithNoLoopIdentity(t *testing.T) {
	work := newBaseFixture(t)
	calls := withEnv(t, work)
	t.Setenv("DESK_LOOP", "")
	t.Setenv("FAKEGH_LIST_HAS_PR", "1")
	bodyPath := writeTempFile(t, "the corrected body\nBrief: fixture/01\n")

	if rc := run([]string{"edit", "--body-file", bodyPath}); rc != deskkit.ExitRefused {
		t.Fatalf("edit with $DESK_LOOP unset rc = %d, want %d (refused)", rc, deskkit.ExitRefused)
	}
	if got := ghCalls(*calls); len(got) != 0 {
		t.Fatalf("the refusal still made %d forge call(s): %v", len(got), got)
	}
}

// TestTrailerLinkIsTotal pins trailerLink's contract directly: it must answer "this body
// asserts no link" for every shape requireTrailer REFUSES, rather than erroring. The
// immutability comparison rests on that totality — a helper that returned a partial value
// for a malformed body could report a spurious CHANGE and refuse a legitimate correction.
func TestTrailerLinkIsTotal(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		want string
		ok   bool
	}{
		{"brief", "text\nBrief: fixture/01\n", "Brief: fixture/01", true},
		{"issue", "text\nIssue: #77\n", "Issue: #77", true},
		{"issue no hash", "text\nIssue: 77\n", "Issue: #77", true},
		{"none", "just prose\n", "", false},
		{"both kinds", "Brief: a/01\nIssue: #2\n", "", false},
		{"duplicate", "Brief: a/01\nBrief: b/02\n", "", false},
		{"fenced only", "```\nBrief: a/01\n```\n", "", false},
		{"scan carrier", deskkit.ScanBodyMarker + "\ngenerated\n", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := trailerLink([]byte(tc.body))
			if got != tc.want || ok != tc.ok {
				t.Fatalf("trailerLink = (%q, %v), want (%q, %v)", got, ok, tc.want, tc.ok)
			}
		})
	}
}

// TestEditActorNeverMisnamesItself — the notice says who edited the PR, and a comment that
// misnames its own author is worse than one that is vague. Since the ambient `--as-app=false`
// path is retired, the edit always posts as the minted session-role App: under the worker loop
// it names the worker App, and on an unmapped loop it falls back to the neutral "the desk"
// rather than claiming a role this session may not be acting as.
func TestEditActorNeverMisnamesItself(t *testing.T) {
	t.Setenv("DESK_LOOP", "worker-desk")
	if got := editActor(); got != "the worker App" {
		t.Fatalf("editActor() = %q, want %q", got, "the worker App")
	}
	t.Setenv("DESK_LOOP", "")
	if got := editActor(); strings.Contains(got, "App") {
		t.Fatalf("editActor() on an unmapped loop = %q — it must not claim an App it cannot resolve", got)
	}
}

// TestEditByPROwnHeadCommit is #1901's acceptance for `deskpr edit --pr N`, widened by #2085:
// a worktree on a differently-named branch (or a detached HEAD) — because git would not let it
// check out the PR head branch another worktree holds — may correct that PR's body.
//
// Two admission rules. Rule 1 (#1901, deskkit.CheckOwnPR): the checkout is the PR's own — its
// branch is the head branch or its HEAD is exactly the head commit — whatever the PR's body or
// repository. Rule 2 (#2085): any other checkout (a different commit, a descendant, a desk
// window with no commits ahead) is admitted only for a same-repository PR whose current body
// already carries a link trailer, which immutability then holds fixed. A trailer-less PR, a
// fork PR, or a PR whose head repository the forge does not report refuses from a foreign
// checkout, as does a merged/closed PR from any checkout — each with nothing written.
//
// FAIL-FIRST (S2): before rule 2 existed, three of the "foreign checkout" refusals below
// (trailer-less, fork, head repository not reported) ran to rc 0 with the body replaced —
// findEditTarget checked only that the PR was open. The fourth (a PR linked to a different
// work item) is the misdirect rule 2 relies on trailer immutability to catch; it pins that.
func TestEditByPROwnHeadCommit(t *testing.T) {
	cases := []struct {
		name   string
		setup  func(t *testing.T, w string)
		prHead string // FAKEGH_PR_HEAD
		oidOf  string // "HEAD" | "HEAD~1" | "" (a foreign commit)
		state  string // FAKEGH_PR_STATE ("" = open)
		body   string // FAKEGH_PR_BODY, the PR's CURRENT body ("" = linked to fixture/01)
		cross  string // FAKEGH_PR_CROSS ("" = same repository; "fork"; "unknown")
		want   int
	}{
		{name: "branch equal", prHead: "feature/test-branch", oidOf: "", want: deskkit.ExitOK},
		{
			name:   "different branch, HEAD == headRefOid",
			setup:  func(t *testing.T, w string) { mustGit(t, w, "checkout", "-b", "neutral-rework") },
			prHead: "feature/held-elsewhere", oidOf: "HEAD", want: deskkit.ExitOK,
		},
		{
			name:   "different branch, HEAD != headRefOid (#2085)",
			setup:  func(t *testing.T, w string) { mustGit(t, w, "checkout", "-b", "neutral-rework") },
			prHead: "feature/held-elsewhere", oidOf: "", want: deskkit.ExitOK,
		},
		{
			name: "desk worktree with no commits ahead of main (#2085)",
			setup: func(t *testing.T, w string) {
				mustGit(t, w, "checkout", "-b", "desk-window", "refs/remotes/origin/main")
			},
			prHead: "feature/held-elsewhere", oidOf: "", want: deskkit.ExitOK,
		},
		{
			name: "different branch, HEAD is a descendant of headRefOid (#2085)",
			setup: func(t *testing.T, w string) {
				mustGit(t, w, "checkout", "-b", "neutral-rework")
				writeFile(t, filepath.Join(w, "next.txt"), "unpushed\n")
				mustGit(t, w, "add", "next.txt")
				mustGit(t, w, "commit", "-m", "unpushed on top of the PR head")
			},
			prHead: "feature/held-elsewhere", oidOf: "HEAD~1", want: deskkit.ExitOK,
		},
		{
			name:   "detached HEAD at headRefOid",
			setup:  func(t *testing.T, w string) { mustGit(t, w, "checkout", "--detach", "HEAD") },
			prHead: "feature/held-elsewhere", oidOf: "HEAD", want: deskkit.ExitOK,
		},
		{
			name:   "merged (closed) PR, HEAD == headRefOid",
			setup:  func(t *testing.T, w string) { mustGit(t, w, "checkout", "-b", "neutral-rework") },
			prHead: "feature/held-elsewhere", oidOf: "HEAD", state: "closed", want: deskkit.ExitRefused,
		},
		// Rule 1 holds whatever the PR's body or repository.
		{name: "own branch, trailer-less PR", prHead: "feature/test-branch", body: "a pre-trailer body\n", want: deskkit.ExitOK},
		{
			name:   "own head commit, fork PR",
			setup:  func(t *testing.T, w string) { mustGit(t, w, "checkout", "-b", "neutral-rework") },
			prHead: "feature/held-elsewhere", oidOf: "HEAD", cross: "fork", want: deskkit.ExitOK,
		},
		// Rule 2's refusals: a foreign checkout (a desk window) naming a PR it is not bound to.
		{
			name: "foreign checkout, trailer-less PR (S2)",
			setup: func(t *testing.T, w string) {
				mustGit(t, w, "checkout", "-b", "desk-window", "refs/remotes/origin/main")
			},
			prHead: "feature/held-elsewhere", body: "a human's PR, no link line\n", want: deskkit.ExitRefused,
		},
		{
			name: "foreign checkout, fork PR (S2)",
			setup: func(t *testing.T, w string) {
				mustGit(t, w, "checkout", "-b", "desk-window", "refs/remotes/origin/main")
			},
			prHead: "feature/held-elsewhere", cross: "fork", want: deskkit.ExitRefused,
		},
		{
			name: "foreign checkout, head repository not reported (S2)",
			setup: func(t *testing.T, w string) {
				mustGit(t, w, "checkout", "-b", "desk-window", "refs/remotes/origin/main")
			},
			prHead: "feature/held-elsewhere", cross: "unknown", want: deskkit.ExitUnverifiable,
		},
		{
			name: "foreign checkout, PR linked to a different work item (S2)",
			setup: func(t *testing.T, w string) {
				mustGit(t, w, "checkout", "-b", "desk-window", "refs/remotes/origin/main")
			},
			prHead: "feature/held-elsewhere", body: "someone else's PR\nIssue: #77\n", want: deskkit.ExitRefused,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			work := newBaseFixture(t)
			if tc.setup != nil {
				tc.setup(t, work)
			}
			calls := withEnv(t, work)
			oid := "1111111111111111111111111111111111111111"
			if tc.oidOf != "" {
				oid = mustGit(t, work, "rev-parse", tc.oidOf)
			}
			t.Setenv("FAKEGH_PR_OID", oid)
			t.Setenv("FAKEGH_PR_HEAD", tc.prHead)
			if tc.state != "" {
				t.Setenv("FAKEGH_PR_STATE", tc.state)
			}
			body := tc.body
			if body == "" {
				body = "the original body\nBrief: fixture/01\n"
			}
			t.Setenv("FAKEGH_PR_BODY", body)
			if tc.cross != "" {
				t.Setenv("FAKEGH_PR_CROSS", tc.cross)
			}
			bodyPath := writeTempFile(t, "the corrected body\nBrief: fixture/01\n")

			rc := run([]string{"edit", "--pr", "42", "--body-file", bodyPath})
			if rc != tc.want {
				t.Fatalf("edit --pr 42 rc = %d, want %d; calls: %v", rc, tc.want, *calls)
			}
			edits := editCalls(*calls)
			if tc.want == deskkit.ExitOK {
				if len(edits) != 1 || !callContainsAll(edits[0], "pr", "edit", "42") {
					t.Fatalf("want exactly one edit of PR #42, got %v", edits)
				}
			} else if len(edits) != 0 || len(commentCalls(*calls)) != 0 {
				t.Fatalf("the refusal still wrote: edits %v, comments %v", edits, commentCalls(*calls))
			}
			if anyPush(*calls) {
				t.Fatalf("edit pushed: %v", *calls)
			}
		})
	}
}

// TestEditDetachedNeedsPR: a detached HEAD has no branch to look a PR up by, so without --pr
// the edit still refuses as before (exit 6) — the detached admission is only ever by the
// named PR's head commit. The refusal names the remedy, --pr N: a detached rework worker
// hits exactly this refusal, and a "check out a feature branch" message would send it to the
// branch git will not let it check out. Mutation: pass detachedRefusal (the create/update
// message) from edit.go and the hint assertion goes red.
func TestEditDetachedNeedsPR(t *testing.T) {
	work := newBaseFixture(t)
	mustGit(t, work, "checkout", "--detach", "HEAD")
	calls := withEnv(t, work)
	t.Setenv("FAKEGH_LIST_HAS_PR", "1")
	bodyPath := writeTempFile(t, "the corrected body\nBrief: fixture/01\n")

	var rc int
	stderr := captureStderr(t, func() {
		rc = run([]string{"edit", "--body-file", bodyPath})
	})
	if rc != deskkit.ExitUnverifiable {
		t.Fatalf("detached edit without --pr rc = %d, want %d", rc, deskkit.ExitUnverifiable)
	}
	if !strings.Contains(stderr, "detached HEAD") || !strings.Contains(stderr, "--pr N") {
		t.Fatalf("detached edit refusal does not point at --pr N; stderr:\n%s", stderr)
	}
	if got := editCalls(*calls); len(got) != 0 {
		t.Fatalf("the refusal still edited: %v", got)
	}
}

// TestEditOverrideReachesForge — `deskpr edit --force-scan-override` used to record the
// override at the verb's own self-containment check and then refuse at the forge write,
// because the outbound check the checking Forge runs reads the PROCESS override context
// and edit never set it. On a public-repo fixture a body carrying a session id
// must, with the audited override, land exactly once; without it, refuse and write nothing.
//
// regression: #5914
func TestEditOverrideReachesForge(t *testing.T) {
	body := "the corrected body cites session 00000000-0000-4000-8000-000000000001\nBrief: fixture/01\n"
	t.Run("override lands the edit", func(t *testing.T) {
		work := newPublicFixture(t)
		calls := withEnv(t, work)
		t.Setenv("FAKEGH_LIST_HAS_PR", "1")
		t.Setenv("FAKEGH_PR_BODY", "the original body\nBrief: fixture/01\n")
		bodyPath := writeTempFile(t, body)
		err := cmdEdit([]string{"--body-file", bodyPath,
			"--force-scan-override", "synthetic fixture id, not a real session"})
		if err != nil {
			t.Fatalf("edit with an audited override err = %v, want nil — the override the verb "+
				"recorded must reach the forge write", err)
		}
		if curForge.edited == nil {
			t.Fatalf("the override was recorded but no edit was applied; calls: %v", *calls)
		}
	})
	t.Run("no override still refuses", func(t *testing.T) {
		work := newPublicFixture(t)
		withEnv(t, work)
		t.Setenv("FAKEGH_LIST_HAS_PR", "1")
		t.Setenv("FAKEGH_PR_BODY", "the original body\nBrief: fixture/01\n")
		bodyPath := writeTempFile(t, body)
		err := cmdEdit([]string{"--body-file", bodyPath})
		if deskkit.ExitCodeOf(err) != deskkit.ExitRefused ||
			!strings.Contains(err.Error(), "not self-contained") {
			t.Fatalf("err = %v, want exit 5 from the self-containment scan", err)
		}
		assertNoWrites(t)
	})
}

// overrideFlagSites returns the places src names deskkit.ScanOverrideFlag. In this package
// the flag must be registered only through deskkit.RegisterOutboundOverride, the one call
// that also hands the reason to the outbound check the checking Forge runs (#5914); a
// hand-registered flag is how edit came to record an override its own forge write ignored.
func overrideFlagSites(t *testing.T, name string, src any) []string {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, src, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", name, err)
	}
	var out []string
	ast.Inspect(f, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "ScanOverrideFlag" {
			out = append(out, fset.Position(sel.Pos()).String())
		}
		return true
	})
	return out
}

// regression: #5914
func TestOverrideFlagChokePoint(t *testing.T) {
	// Positive control: the matcher must flag a planted hand registration, so a broken
	// matcher fails here instead of reporting the package clean.
	plant := "package main\nfunc f() { _ = fs.String(deskkit.ScanOverrideFlag, \"\", \"\") }\n"
	if got := overrideFlagSites(t, "plant.go", plant); len(got) != 1 {
		t.Fatalf("positive control: matcher found %v in the planted registration, want one site", got)
	}
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("could-not-check: no package sources found (%v)", err)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, rerr := os.ReadFile(name)
		if rerr != nil {
			t.Fatalf("read %s: %v", name, rerr)
		}
		if got := overrideFlagSites(t, name, src); len(got) != 0 {
			t.Errorf("%v registers --force-scan-override by hand — use deskkit.RegisterOutboundOverride "+
				"so the forge-level check receives the same reason", got)
		}
	}
}
