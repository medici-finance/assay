// Command deskpushguard is a git pre-push hook that refuses a push to a branch
// whose PR is MERGED or CLOSED. It reads the pre-push hook's stdin ref lines, queries
// gh for each branch's PR state, and exits non-zero only on positive MERGED/CLOSED
// confirmation. Fail-OPEN: any ambiguity or error allows the push. This inverts the
// desk-tools fail-closed convention.
//
// A PR lookup has three outcomes, never two: a PR found, positively no PR, or LOOKUP-FAILED
// (#8022). The lookup tries `gh pr view` (GraphQL) first and, when that fails, the REST pulls
// endpoint by head branch. When both fail the push is still allowed for now, but the guard
// prints a LOOKUP-FAILED notice and audits it as could-not-check: a lookup that did not run is
// never reported the way a clean "no PR" result is. Refusing that state with exit 6 is the
// planned next step once the REST fallback has proven reliable.
//
// It ALSO refuses a push that introduces a new register entry (docs/streams/findings/ or
// docs/streams/intake/) whose `id:` frontmatter collides with an entry already present on
// some OTHER open (not-yet-merged) remote branch — see registerid.go. This is #72's second
// unique failure shape (tracker#566 reused `id: F-39`): two branches, each individually cut
// correctly from origin/main, can independently pick the same register id; the collision is
// invisible on either branch alone (each adds exactly one new, locally-unique-looking entry)
// and today only reds main's CI after the second one merges. This check is independent of
// the foreign-commit/merge-masquerade check below — it looks at cross-branch content
// collisions, not commit ancestry, and a branch that trips it carries no foreign commit at
// all.
//
// It ALSO refuses a push carrying a foreign commit (a commit dragged in from a sibling
// branch/PR because the worktree was cut from the wrong base) or a single-parent commit
// masquerading as a merge — see foreigncommit.go. This is the mechanical form of the
// worker-desk skill's manual "Pre-PR self-check" (#22, #72): the 2026-07-30
// recurrence on #22 showed a worker briefed against this in writing do it anyway, so the
// check now runs on every push instead of depending on a worker remembering a manual step.
// That check — and the register-id check's base, its sibling candidates and its liveness
// probe, and the URL fallback — all use the ACTUAL push-target remote named by args[0] below,
// never an assumed `origin` (#1201): a worktree's own `origin` remote can point at a
// different repo than the one a given push targets, and comparing against the wrong repo's
// main misreports every real commit on the branch as foreign. With no remote name at all the
// remote-dependent checks are COULD-NOT-CHECK, never a quiet substitution of `origin`.
//
// It does NOT call deskkit.Guard() — the guard must run even when the desk-tools
// kill-switch is armed, because a stopped desk still must not orphan commits.
//
// Hook contract:
//
//	git invokes .githooks/pre-push <remote-name> <remote-url> (core.hooksPath)
//	stdin: <local-ref> <local-sha> <remote-ref> <remote-sha> (one per line)
//
// Environment:
//
//	DESKPUSHGUARD_OFF=1        skip the check (with stderr warning)
//	DESKPUSHGUARD_FAKE_STATE=X  fake the gh response (testing only)
//	DESKPUSHGUARD_SCAN_OVERRIDE=<why>  audited override of an overridable outbound-check
//	                                   refusal (see outbound.go)
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// execCommand is the seam for testing — production binds exec.Command.
var execCommand = exec.Command

type prInfo struct {
	State  string `json:"state"`
	Number int    `json:"number"`
}

func main() {
	os.Exit(deskkit.PerfRun("deskpushguard", nil, os.Args[1:], func([]string) int {
		return run(os.Args[1:], os.Stdin, os.Stderr)
	}))
}

func run(args []string, stdin io.Reader, stderr io.Writer) int {
	if len(args) > 0 && (args[0] == "--version" || args[0] == "-version") {
		sha, built := deskkit.Version()
		fmt.Printf("deskpushguard sourceSHA=%s builtAt=%s releaseTag=%s\n", sha, built, deskkit.ReleaseTagOrDev())
		return deskkit.ExitOK
	}
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help" || args[0] == "help") {
		fmt.Fprintf(stderr, "deskpushguard — git pre-push hook: refuse push to MERGED/CLOSED PR branch\n")
		fmt.Fprintf(stderr, "usage: deskpushguard <remote-name> <remote-url>   (hook invocation; stdin carries the ref lines)\n")
		fmt.Fprintf(stderr, "       deskpushguard hook-install [--dir <githooks-dir>] [--force]\n")
		fmt.Fprintf(stderr, "                                     write the platform-correct pre-push shim(s) into <dir>\n")
		fmt.Fprintf(stderr, "                                     (default .githooks) -- sh on unix; pre-push + pre-push.cmd\n")
		fmt.Fprintf(stderr, "                                     on windows. Both shims resolve the deskpushguard binary\n")
		fmt.Fprintf(stderr, "                                     from PATH -- no absolute install-location literal.\n")
		return deskkit.ExitOK
	}
	if len(args) > 0 && args[0] == "hook-install" {
		return runHookInstall(args[1:], stderr)
	}

	// Running from source (unstamped) is a drift risk.
	deskkit.WarnIfUnpinned(stderr)

	// Read the remote name and URL from args. git invokes:
	//   pre-push <remote-name> <remote-url>
	// remoteName is the ACTUAL remote this push is going to (#1201) — it is the answer to
	// "which remote", already handed to the hook by git itself, so nothing downstream may
	// substitute an assumed `origin` for it. A worktree's own `origin` remote can
	// legitimately point at a different repo than the one a given push targets (e.g. a
	// worktree cut from a shared checkout whose `origin` is a sibling repo, with the real
	// target added under a second remote name); resolving refs/remotes/origin/main
	// unconditionally in that shape compares the branch against the WRONG repo's history and
	// misreports every real commit as foreign.
	//
	// An ABSENT args[0] stays empty. There is no default: a guess at the remote is exactly the
	// defect, so every remote-dependent check below reports COULD-NOT-CHECK for it (the
	// fail-open contract, said out loud) rather than judging some other remote's main.
	remoteName := ""
	if len(args) >= 1 && strings.TrimSpace(args[0]) != "" {
		remoteName = strings.TrimSpace(args[0])
	}
	remoteURL := ""
	if len(args) >= 2 {
		remoteURL = args[1]
	}

	// Parse stdin refs.
	sc := bufio.NewScanner(stdin)
	sc.Buffer(make([]byte, 0, 64*1024), 1*1024*1024)

	var refs []refLine
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		ref, ok := parseRef(line)
		if !ok {
			continue
		}
		refs = append(refs, ref)
	}

	if len(refs) == 0 {
		return deskkit.ExitOK
	}

	// DESKPUSHGUARD_OFF escape hatch.
	if os.Getenv("DESKPUSHGUARD_OFF") == "1" {
		for _, ref := range refs {
			fmt.Fprintf(stderr, "deskpushguard: DESKPUSHGUARD_OFF=1 — skipping guard for branch %s\n", ref.branch)
		}
		auditSkip(stderr, refs)
		return deskkit.ExitOK
	}

	// Register-id collision check: mechanical detection of a NEW register entry `id:` (new
	// relative to the pushed remote's main — #189, #1201) that collides with one already
	// claimed by another in-flight branch ON THAT REMOTE. Candidate siblings come from
	// already-fetched remote-tracking branches under refs/remotes/<remoteName>/, so the
	// ordinary push makes no gh/network call; the only network touch is a single
	// `git ls-remote <remoteName>` on the rare collision path, to confirm a sibling ref is
	// still live before refusing (a stale merged-and-deleted ref is dropped, #189). It
	// degrades to could-not-check, never an error, when the remote is unreachable, matching
	// this tool's fail-open-on-ambiguity contract. Runs regardless of whether the repo below is
	// derivable, since it needs only the remote NAME.
	var collisions []registerIDCollision
	for _, ref := range refs {
		cs, cerr := checkRegisterIDCollisions("", remoteName, ref.branch, ref.localSHA)
		if cerr != nil {
			// checkRegisterIDCollisions currently never returns a non-nil error (it fails
			// open internally); kept so a future stricter variant has somewhere to report.
			fmt.Fprintf(stderr, "deskpushguard: cannot check %s for register-id collisions: %v — allowing (fail-open)\n", ref.branch, cerr)
			continue
		}
		collisions = append(collisions, cs...)
	}

	// Derive repo from remote URL. Fail-OPEN: if we can't parse the remote, skip the
	// MERGED/CLOSED PR-state check (it needs gh+repo), but still enforce any register-id
	// collision already found above.
	var blocked []blockedRef
	var lookupFailed []uncheckedRef
	repo, err := deriveRepo(remoteURL, remoteName)
	if err != nil {
		fmt.Fprintf(stderr, "deskpushguard: cannot derive repo from remote %q: %v — skipping PR-state check (fail-open)\n", deskkit.RedactRemoteUserinfo(remoteURL), err)
	} else {
		// Check each ref.
		for _, ref := range refs {
			info, err := fetchPR(repo, ref.branch)
			if err != nil {
				// LOOKUP-FAILED (#8022): both the GraphQL and the REST lookup failed, so the
				// merged/closed check did not run. Still allowed for now, but announced as a
				// non-pass and audited as could-not-check — never the silence of "no PR".
				_, _ = fmt.Fprintf(stderr, "deskpushguard: LOOKUP-FAILED for %s: the merged/closed PR-state check did NOT run (%v). "+
					"This is NOT a pass. Allowing the push for now (fail-open); check by hand with "+
					"`gh pr list --repo %s --head %s --state all`.\n", ref.branch, err, repo, ref.branch)
				lookupFailed = append(lookupFailed, uncheckedRef{branch: ref.branch, reason: err.Error()})
				continue
			}
			if info == nil {
				// No PR found for this branch — allow.
				continue
			}
			if info.State == "MERGED" || info.State == "CLOSED" {
				blocked = append(blocked, blockedRef{branch: ref.branch, pr: info.Number, state: info.State})
			}
		}
	}
	if len(lookupFailed) > 0 {
		auditLookupFailed(stderr, lookupFailed)
	}

	// Foreign-commit / merge-masquerade check (#22, #72): mechanical form of
	// the worker-desk skill's manual "Pre-PR self-check". Local-only (no gh/network call),
	// so it runs regardless of whether the remote/repo above was derivable.
	var laundered []foreignRefFinding
	var masqueraded []masqueradeRefFinding
	var strayBased []strayBaseRefFinding
	var unchecked []uncheckedRef
	for _, ref := range refs {
		found, cerr := checkForeignCommits("", remoteName, ref.branch, ref.localSHA)
		if cerr != nil {
			// checkForeignCommits currently never returns a non-nil error (it reports
			// could-not-check inline); kept so a future stricter variant has somewhere to report.
			fmt.Fprintf(stderr, "deskpushguard: cannot check %s for foreign commits: %v — allowing (fail-open)\n", ref.branch, cerr)
			continue
		}
		for _, f := range found.foreign {
			laundered = append(laundered, foreignRefFinding{branch: ref.branch, commit: f})
		}
		for _, m := range found.masquerades {
			masqueraded = append(masqueraded, masqueradeRefFinding{branch: ref.branch, commit: m})
		}
		for _, s := range found.strayBases {
			strayBased = append(strayBased, strayBaseRefFinding{branch: ref.branch, base: s})
		}
		for _, r := range found.indeterminate {
			unchecked = append(unchecked, uncheckedRef{branch: ref.branch, reason: r})
		}
	}

	// The outbound-write check (desktools-v2/10) over what each ref publishes: its branch
	// name, every commit message in <remote>/main..<sha>, and the range's ADDED lines — the
	// SAME function deskpr's pre-push scan calls, so a push by any route meets one check.
	// Unlike the heuristics above it REFUSES on a finding (exit 5), because what it catches
	// is not recoverable once pushed. A range it cannot read is COULD-NOT-CHECK: warned,
	// audited, and allowed, per this hook's client-side fail-open contract — never a pass.
	outboundRefusals, outboundUnchecked := checkOutbound(stderr, remoteName, repo, refs)
	unchecked = append(unchecked, outboundUnchecked...)

	// COULD-NOT-CHECK is announced BEFORE any verdict, and whether or not the push is refused.
	// Silence used to mean two different things — "looked, found nothing" and "could not
	// look" — and only one of them is safe. Per brief-10 a client-side hook does not wedge a
	// push on indeterminacy, so this warns and audits rather than refusing; what it must never
	// do is let an unverifiable base pass as a verified one.
	if len(unchecked) > 0 {
		for _, u := range unchecked {
			fmt.Fprintf(stderr, "deskpushguard: COULD-NOT-CHECK the base of %s: %s. This is NOT "+
				"a clean bill of health — the base was never verified. Allowing the push "+
				"(fail-open, brief-10); re-check by hand with `git log refs/remotes/%s/main..HEAD`.\n",
				u.branch, u.reason, orRemotePlaceholder(remoteName))
		}
		auditUnchecked(stderr, unchecked)
	}

	if len(blocked) > 0 || len(laundered) > 0 || len(masqueraded) > 0 || len(strayBased) > 0 || len(collisions) > 0 ||
		len(outboundRefusals) > 0 {
		for _, o := range outboundRefusals {
			fmt.Fprintf(stderr, "refusing: %s: %s\n", o.branch, o.msg)
		}
		for _, b := range blocked {
			msg := fmt.Sprintf("refusing: PR #%d for %s is %s — a merged/closed PR is DONE; open a NEW branch for follow-up.",
				b.pr, b.branch, b.state)
			fmt.Fprintln(stderr, msg)
		}
		for _, l := range laundered {
			// The remediation is spelled refs/remotes/origin/main deliberately: the bare
			// `origin/main` form this message used to suggest is exactly what produces the
			// stray-base cut below when a refs/heads/origin/main exists.
			fmt.Fprintf(stderr, "refusing: %s: commit %s (%q) is also reachable from %s — foreign commit dragged in from a sibling branch, not main. Re-cut with `git worktree add <path> refs/remotes/%s/main --detach` (#22).\n",
				l.branch, shortSHA(l.commit.sha), l.commit.subject, l.commit.sourceBranch, orRemotePlaceholder(remoteName))
		}
		for _, s := range strayBased {
			fmt.Fprintf(stderr, "refusing: %s: branch point %s is the tip of the STRAY LOCAL branch refs/heads/origin/main, not refs/remotes/%s/main (%s)%s — this ref was cut from a stale shadow of main. `git worktree add <path> origin/main --detach` picks refs/heads/ over refs/remotes/ and only warns. Re-cut with `git worktree add <path> refs/remotes/%s/main --detach` (#22).\n",
				s.branch, shortSHA(s.base.strayTip), orRemotePlaceholder(remoteName), shortSHA(s.base.trueBase), behindPhrase(s.base.behind), orRemotePlaceholder(remoteName))
		}
		for _, m := range masqueraded {
			fmt.Fprintf(stderr, "refusing: %s: commit %s (%q) claims to be a merge but has fewer than two parents — fake rebase masquerade (#72).\n",
				m.branch, shortSHA(m.commit.sha), m.commit.subject)
		}
		for _, c := range collisions {
			fmt.Fprintf(stderr, "refusing: %s: register entry %s claims id %q, already claimed by %s on %s (%s) — rename/re-derive the id before pushing.\n",
				c.branch, c.ownPath, c.id, c.sourcePath, c.sourceBranch, c.sourceLive.note())
		}
		if len(blocked) > 0 {
			auditBlock(stderr, blocked)
		}
		if len(laundered) > 0 || len(masqueraded) > 0 || len(strayBased) > 0 {
			auditForeign(stderr, laundered, masqueraded, strayBased)
		}
		if len(collisions) > 0 {
			auditRegisterCollision(stderr, collisions)
		}
		return deskkit.ExitRefused
	}

	return deskkit.ExitOK
}

type refLine struct {
	branch   string
	localSHA string
}

type blockedRef struct {
	branch string
	pr     int
	state  string
}

// foreignRefFinding pairs a laundered commit with the ref it was found on.
type foreignRefFinding struct {
	branch string
	commit foreignCommit
}

// strayBaseRefFinding pairs a stray-base cut with the ref it was found on.
type strayBaseRefFinding struct {
	branch string
	base   strayBase
}

// uncheckedRef pairs a could-not-check reason with the ref whose base could not be verified.
type uncheckedRef struct {
	branch string
	reason string
}

// behindPhrase renders the commit-count clause of the stray-base diagnostic, omitting it when
// the count could not be taken (behind < 0) rather than printing a misleading "0 commits".
func behindPhrase(behind int) string {
	if behind < 0 {
		return ""
	}
	return fmt.Sprintf(", leaving it %d commit(s) behind main", behind)
}

// masqueradeRefFinding pairs a single-parent merge-masquerade commit with the ref it was
// found on.
type masqueradeRefFinding struct {
	branch string
	commit mergeMasquerade
}

func parseRef(line string) (refLine, bool) {
	parts := strings.Fields(line)
	if len(parts) < 2 {
		return refLine{}, false
	}
	// The pre-push hook feeds one line per ref as
	//   <local-ref> <local-sha> <remote-ref> <remote-sha>
	// The branch being UPDATED is named by the REMOTE ref (parts[2]), not the local
	// ref (parts[0]). On an ordinary by-name push the two spell the same branch, but a
	// detached-HEAD update push — `git push origin HEAD:refs/heads/<branch>`, the standard
	// shape when a resume/shepherd worker updates an existing PR branch from an isolated
	// worktree — has a LOCAL ref of `HEAD`. Deriving the branch from the local side then
	// yields the literal name "HEAD", which has two downstream failures: fetchPR looks up a
	// PR for a branch that does not exist (a silent fail-open no-op), and — worse — the
	// foreign-commit self-exclusion compares against `origin/HEAD`, which never matches the
	// real branch, so the PR's OWN already-published commits are reported as foreign commits
	// "dragged in from a sibling branch" and the push is refused. Prefer the remote ref so the
	// branch name is always the one actually being written; fall back to the local ref only
	// when the remote side is absent (e.g. a short test line with fewer than three fields).
	refName := parts[0]
	if len(parts) >= 3 && parts[2] != "" {
		refName = parts[2]
	}
	var branch string
	if strings.HasPrefix(refName, "refs/heads/") {
		// Keep the FULL slashed branch name (e.g. fix/issue-108). filepath.Base
		// collapses it to the last segment (issue-108), so fetchPR looks up a
		// branch that does not exist, finds no PR, and the guard fails OPEN on
		// the house slash-branch convention — a silent no-op (#267).
		branch = strings.TrimPrefix(refName, "refs/heads/")
	} else {
		// Tags and other refs keep their leaf name (e.g. refs/tags/v1.0 -> v1.0).
		branch = filepath.Base(refName)
	}
	// "HEAD" is never a real branch to look up or self-exclude against — it only appears
	// when neither side of the refspec named a branch (a bare-HEAD line, or the local-side
	// fallback above on a detached push whose remote ref was somehow missing). Refuse to
	// derive a branch from it rather than resurrect the origin/HEAD mismatch this fix removes.
	if branch == "." || branch == "/" || branch == "" || branch == "HEAD" {
		return refLine{}, false
	}
	localSHA := ""
	if len(parts) >= 2 {
		localSHA = parts[1]
	}
	return refLine{branch: branch, localSHA: localSHA}, true
}

// orRemotePlaceholder spells a remote name inside a suggested command, or a visible
// placeholder when the hook was not told the remote — never a guessed name.
func orRemotePlaceholder(remoteName string) string {
	if remoteName == "" {
		return "<remote>"
	}
	return remoteName
}

// deriveRepo extracts "owner/repo" from the push target's remote URL.
// Handles HTTPS, git@, and ssh:// URLs.
func deriveRepo(remoteURL, remoteName string) (string, error) {
	// The URL normally comes from git's hook invocation (args[1]). If empty, fall back to
	// the configured remote NAMED remoteName — the same remote the caller already resolved
	// from args[0] (never an assumed `origin`; see run()'s own doc comment and #1201) — an
	// in-process, local config read (no network touch), matching `git remote get-url
	// <remoteName>` / `git config --get remote.<remoteName>.url`, migrated onto gitcore
	// (#951) exactly as deskgit's and deskkit preflight's own `remote get-url` reads were
	// migrated in an earlier PR (Repo.RemoteURL).
	//
	// With neither a URL nor a remote name there is nothing to derive the repo FROM: the
	// caller's fail-open path reports it (PR-state check skipped) instead of this function
	// reading some other remote's URL and checking the PR state of the wrong repository.
	if remoteURL == "" {
		if remoteName == "" {
			return "", fmt.Errorf("the hook was given neither a remote name nor a remote URL")
		}
		repo, err := openRepo("")
		if err != nil {
			return "", fmt.Errorf("cannot get %s URL: %w", remoteName, err)
		}
		// SlugRemoteURL refuses when config this reader does not merge could change the
		// URL git fetches from. It reads the fetch URL: a pushurl or pushInsteadOf is not
		// consulted, so this fallback checks the fetch repository's PRs.
		url, err := deskkit.SlugRemoteURL(repo, remoteName)
		if err != nil {
			return "", fmt.Errorf("cannot get %s URL: %w", remoteName, err)
		}
		remoteURL = strings.TrimSpace(url)
	}

	return parseRepo(remoteURL)
}

// parseRepo extracts owner/repo from a GitHub URL.
func parseRepo(url string) (string, error) {
	// git@github.com:owner/repo.git
	if strings.HasPrefix(url, "git@") {
		// git@github.com:owner/repo.git
		parts := strings.SplitN(url, ":", 2)
		if len(parts) == 2 {
			path := strings.TrimSuffix(parts[1], ".git")
			return path, nil
		}
	}
	// ssh://git@github.com/owner/repo.git
	if strings.HasPrefix(url, "ssh://") {
		rest := strings.TrimPrefix(url, "ssh://")
		if idx := strings.Index(rest, "@"); idx >= 0 {
			rest = rest[idx+1:]
		}
		if idx := strings.Index(rest, "/"); idx >= 0 {
			path := strings.TrimSuffix(rest[idx+1:], ".git")
			return path, nil
		}
	}
	// https://github.com/owner/repo.git (and variants)
	if strings.HasPrefix(url, "https://") || strings.HasPrefix(url, "http://") {
		rest := url
		if idx := strings.Index(rest, "://"); idx >= 0 {
			rest = rest[idx+3:]
		}
		// Remove host part
		if idx := strings.Index(rest, "/"); idx >= 0 {
			path := strings.TrimSuffix(rest[idx+1:], ".git")
			return path, nil
		}
	}
	return "", fmt.Errorf("cannot parse repo from URL: %s", deskkit.RedactRemoteUserinfo(url))
}

// fetchPR returns the PR info for a branch, (nil, nil) when it POSITIVELY found no PR, and an
// error when the lookup failed — the LOOKUP-FAILED state (#8022). An error, an empty answer
// and an unparseable answer are all failures: none of them may collapse into "no PR", which
// the caller treats as a pass. It tries `gh pr view` (GraphQL) first; when that fails it looks
// the PR up through the REST pulls endpoint, which an App installation token can read even
// when its GraphQL repository lookup does not resolve.
func fetchPR(repo, branch string) (*prInfo, error) {
	// Testing seam: DESKPUSHGUARD_FAKE_STATE overrides gh invocation.
	if fake := os.Getenv("DESKPUSHGUARD_FAKE_STATE"); fake != "" {
		if fake == "NONE" {
			return nil, nil
		}
		return &prInfo{State: fake, Number: 42}, nil
	}

	info, gqlErr := fetchPRGraphQL(repo, branch)
	if gqlErr == nil {
		return info, nil
	}
	info, restErr := fetchPRREST(repo, branch)
	if restErr == nil {
		return info, nil
	}
	return nil, fmt.Errorf("GraphQL lookup: %v; REST fallback: %v", gqlErr, restErr)
}

// fetchPRGraphQL is the `gh pr view` lookup. (nil, nil) only on gh's own "no pull requests
// found" answer.
func fetchPRGraphQL(repo, branch string) (*prInfo, error) {
	cmd := execCommand("gh", "pr", "view", branch, "--repo", repo, "--json", "state,number")
	var stdout, stderrBuf strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderrBuf

	err := cmd.Run()
	out := strings.TrimSpace(stdout.String())
	if err != nil {
		// "no pull requests found for branch" → exit code 1, not an error for our purposes.
		errOut := strings.TrimSpace(stderrBuf.String())
		if strings.Contains(errOut, "no pull requests found") || strings.Contains(out, "no pull requests found") {
			return nil, nil
		}
		return nil, fmt.Errorf("gh pr view: %w (stderr: %s)", err, errOut)
	}
	if out == "" {
		return nil, fmt.Errorf("gh pr view: empty answer")
	}
	var info prInfo
	if err := json.Unmarshal([]byte(out), &info); err != nil {
		return nil, fmt.Errorf("gh pr view: unparseable answer: %w", err)
	}
	if info.Number == 0 || info.State == "" {
		return nil, fmt.Errorf("gh pr view: answer names no PR number or state")
	}
	return &info, nil
}

// restPull is the subset of a REST pulls-list item the guard reads.
type restPull struct {
	Number   int     `json:"number"`
	State    string  `json:"state"`
	MergedAt *string `json:"merged_at"`
}

// fetchPRREST looks the PR up by head branch through the REST pulls endpoint
// (GET /repos/{owner}/{repo}/pulls?head={owner}:{branch}&state=all). An empty list is a
// positive "no PR". Like `gh pr view <branch>`, it prefers an open PR, else the newest one.
func fetchPRREST(repo, branch string) (*prInfo, error) {
	owner, _, ok := strings.Cut(repo, "/")
	if !ok || owner == "" {
		return nil, fmt.Errorf("gh api: cannot take the owner from repo %q", repo)
	}
	cmd := execCommand("gh", "api", "-X", "GET", "repos/"+repo+"/pulls",
		"-f", "head="+owner+":"+branch, "-f", "state=all", "-f", "per_page=100")
	var stdout, stderrBuf strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderrBuf
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("gh api pulls: %w (stderr: %s)", err, strings.TrimSpace(stderrBuf.String()))
	}
	var pulls []restPull
	if err := json.Unmarshal([]byte(strings.TrimSpace(stdout.String())), &pulls); err != nil {
		return nil, fmt.Errorf("gh api pulls: unparseable answer: %w", err)
	}
	if len(pulls) == 0 {
		return nil, nil
	}
	pick := pulls[0] // the API lists newest first
	for _, p := range pulls {
		if p.State == "open" {
			pick = p
			break
		}
	}
	var state string
	switch {
	case pick.State == "open":
		state = "OPEN"
	case pick.State == "closed" && pick.MergedAt != nil:
		state = "MERGED"
	case pick.State == "closed":
		state = "CLOSED"
	}
	if pick.Number == 0 || state == "" {
		return nil, fmt.Errorf("gh api pulls: answer names no PR number or a known state (%q)", pick.State)
	}
	return &prInfo{State: state, Number: pick.Number}, nil
}

// auditSkip logs an audit entry recording that the guard was skipped via DESKPUSHGUARD_OFF.
func auditSkip(stderr io.Writer, refs []refLine) {
	// Build a branch list for the audit detail.
	branches := make([]string, len(refs))
	for i, r := range refs {
		branches[i] = r.branch
	}
	detail := fmt.Sprintf("override skip: branches=%s", strings.Join(branches, ","))
	if err := deskkit.Log(deskkit.Entry{
		Tool:   "deskpushguard",
		Verb:   "pre-push",
		Result: deskkit.ResultOK,
		Detail: detail,
	}); err != nil {
		fmt.Fprintf(stderr, "deskpushguard: audit log error: %v\n", err)
	}
}

// auditBlock logs an audit entry recording which branches were blocked.
func auditBlock(stderr io.Writer, blocked []blockedRef) {
	parts := make([]string, len(blocked))
	for i, b := range blocked {
		parts[i] = fmt.Sprintf("%s=#%d/%s", b.branch, b.pr, b.state)
	}
	detail := fmt.Sprintf("refused push to merged/closed PR branch: %s", strings.Join(parts, ", "))
	if err := deskkit.Log(deskkit.Entry{
		Tool:   "deskpushguard",
		Verb:   "pre-push",
		Result: deskkit.ResultRefused,
		Detail: detail,
	}); err != nil {
		fmt.Fprintf(stderr, "deskpushguard: audit log error: %v\n", err)
	}
}

// auditForeign logs an audit entry recording which branches were blocked for carrying a
// foreign (laundered) commit, a single-parent merge masquerade, or a stray-base cut
// (#22, #72).
func auditForeign(stderr io.Writer, laundered []foreignRefFinding, masqueraded []masqueradeRefFinding, strayBased []strayBaseRefFinding) {
	parts := make([]string, 0, len(laundered)+len(masqueraded)+len(strayBased))
	for _, l := range laundered {
		parts = append(parts, fmt.Sprintf("%s: foreign-commit %s from %s", l.branch, shortSHA(l.commit.sha), l.commit.sourceBranch))
	}
	for _, m := range masqueraded {
		parts = append(parts, fmt.Sprintf("%s: merge-masquerade %s", m.branch, shortSHA(m.commit.sha)))
	}
	for _, s := range strayBased {
		parts = append(parts, fmt.Sprintf("%s: stray-base cut from refs/heads/origin/main %s", s.branch, shortSHA(s.base.strayTip)))
	}
	detail := fmt.Sprintf("refused push carrying foreign/laundered commits: %s", strings.Join(parts, ", "))
	if err := deskkit.Log(deskkit.Entry{
		Tool:   "deskpushguard",
		Verb:   "pre-push",
		Result: deskkit.ResultRefused,
		Detail: detail,
	}); err != nil {
		fmt.Fprintf(stderr, "deskpushguard: audit log error: %v\n", err)
	}
}

// auditUnchecked records the refs whose base could NOT be verified.
//
// Result class is ResultUnwritten (#448), not ResultRefused and not ResultOK. ResultRefused is
// a POSITIVE compiled-in determination ("this is disallowed") and nothing was determined here;
// ResultOK would assert a clean bill of health the tool does not have. ResultUnwritten is
// exactly this epistemic state — "a local determination came back short, and no outward write
// was attempted by this tool" — and it is non-charging, which is right for a check that never
// touches a remote. The push itself is still allowed (brief-10 fail-open, exit 0); what the
// audit line guarantees is that reading the log back later distinguishes a push that went out
// UNVERIFIED from one that was checked and found clean.
func auditUnchecked(stderr io.Writer, unchecked []uncheckedRef) {
	parts := make([]string, len(unchecked))
	for i, u := range unchecked {
		parts[i] = fmt.Sprintf("%s: %s", u.branch, u.reason)
	}
	detail := fmt.Sprintf("base NOT verified (could-not-check), push allowed fail-open: %s", strings.Join(parts, "; "))
	if err := deskkit.Log(deskkit.Entry{
		Tool:   "deskpushguard",
		Verb:   "pre-push",
		Result: deskkit.ResultUnwritten,
		Detail: detail,
	}); err != nil {
		fmt.Fprintf(stderr, "deskpushguard: audit log error: %v\n", err)
	}
}

// auditLookupFailed records the refs whose PR lookup failed on both GraphQL and REST
// (#8022). Like auditUnchecked it is ResultUnwritten: nothing was determined, so the log must
// not read as a refusal or as a clean pass.
func auditLookupFailed(stderr io.Writer, failed []uncheckedRef) {
	parts := make([]string, len(failed))
	for i, u := range failed {
		parts[i] = fmt.Sprintf("%s: %s", u.branch, u.reason)
	}
	detail := fmt.Sprintf("PR lookup failed (could-not-check), merged/closed check did not run, push allowed fail-open: %s", strings.Join(parts, "; "))
	if err := deskkit.Log(deskkit.Entry{
		Tool:   "deskpushguard",
		Verb:   "pre-push",
		Result: deskkit.ResultUnwritten,
		Detail: detail,
	}); err != nil {
		_, _ = fmt.Fprintf(stderr, "deskpushguard: audit log error: %v\n", err)
	}
}

// auditRegisterCollision logs an audit entry recording which branches were blocked for
// introducing a register entry whose id collides with one already claimed by another
// in-flight branch.
func auditRegisterCollision(stderr io.Writer, collisions []registerIDCollision) {
	parts := make([]string, len(collisions))
	for i, c := range collisions {
		parts[i] = fmt.Sprintf("%s: id %q (%s) also claimed by %s on %s", c.branch, c.id, c.ownPath, c.sourcePath, c.sourceBranch)
	}
	detail := fmt.Sprintf("refused push introducing colliding register id: %s", strings.Join(parts, ", "))
	if err := deskkit.Log(deskkit.Entry{
		Tool:   "deskpushguard",
		Verb:   "pre-push",
		Result: deskkit.ResultRefused,
		Detail: detail,
	}); err != nil {
		fmt.Fprintf(stderr, "deskpushguard: audit log error: %v\n", err)
	}
}
