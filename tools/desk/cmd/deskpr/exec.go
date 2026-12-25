package main

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// execCommand is the single seam through which every git and gh invocation flows.
// Production binds it to exec.Command; tests wrap it to RECORD every argv (so the
// "no --force in any git argv / --draft always present" assertions are checked on the
// real constructed argv) while still delegating to a real process. Nothing else in
// this package constructs commands, so there is exactly one place argv is built.
var execCommand = exec.Command

// publicRepoGateFn is the seam for deskkit.PublicRepoGate — tests set it to a no-op
// stub so they don't need a real GitHub API connection. Production uses the real gate.
var publicRepoGateFn = deskkit.PublicRepoGate

// productionGateFn records what publicRepoGateFn was bound to at init, before any test
// could replace it. TestGateSeamIsRealInProduction compares it against
// deskkit.PublicRepoGate, so a seam that was never wired to the real gate — or was
// quietly rebound — fails loudly instead of leaving every gate test vacuous.
var productionGateFn = publicRepoGateFn

// publishIdentityGateFn is the seam for deskkit.PublishIdentityMatchesRole — tests set it
// to a no-op stub so a fixture whose commits are authored under an arbitrary identity does
// not trip the gate, and the dedicated fail-first tests exercise the real check. Production
// uses the real gate.
var publishIdentityGateFn = deskkit.PublishIdentityMatchesRole

// productionPublishIdentityGateFn records what publishIdentityGateFn was bound to at init,
// before any test could replace it — the same seam-reality guard productionGateFn provides
// for the public-repo gate, so a gate quietly stubbed out in the shipped binary fails loudly
// instead of leaving its tests vacuous.
var productionPublishIdentityGateFn = publishIdentityGateFn

// publishIdentityGate refuses (exit 5) when any commit the push would publish —
// refs/remotes/origin/<base>..<source>, minus what remoteTip already holds — is not authored AND
// committed by this session role's bound identity (#1490 lane B: the push-time layer that
// stops a mis-attributed commit reaching the forge however the worktree acquired its stale
// identity). The role is resolved from the session loop identity, the same resolution
// mintWorkerToken uses for the token the PR is authored under, so the gate and the PR author
// agree on who this session is.
//
// remoteTip (#1967) is the commit the remote branch this push updates already holds, so the
// gate judges only the commits the push ADDS; "" judges the whole range. deskkit uses it only
// when it passes the gate's fail-closed rules, and widens to the whole range otherwise. Each
// caller's choice is pinned by TestPubIdentityCallersTip. tipWhy is why an offline
// tracking snapshot supplied no tip (deskkit.PublishTrackingTip), so a refusal names it;
// "" everywhere else. Source is the immutable hash used by both the identity walk and
// the eventual push.
func publishIdentityGate(dir, base, remoteTip, tipWhy, source string) error {
	role, _, rerr := deskkit.SessionTokenRole("deskpr")
	if rerr != nil {
		return rerr
	}
	return publishIdentityGateFn(deskkit.PublishIdentityInput{Dir: dir, Base: base, RemoteTip: remoteTip, RemoteTipWhy: tipWhy, Source: source, Role: role})
}

// noteSignedAppCommits prints a notice, and never refuses, when a commit about to be pushed
// is authored by a role App and carries a signature (#9738). base, remoteTip and source are
// the values the publish-identity gate was just given, so both read the same commits.
func noteSignedAppCommits(dir, base, remoteTip, source string) {
	signed, err := deskkit.SignedRoleAppCommits(dir, base, remoteTip, source)
	if err != nil {
		_, _ = fmt.Fprintf(deskprStderr, "signed-commit: could-not-check whether the commits to be pushed carry a signature (%v)\n", err)
		return
	}
	if len(signed) == 0 {
		return
	}
	shas := make([]string, 0, len(signed))
	for _, c := range signed {
		shas = append(shas, shortSHA(c.SHA))
	}
	_, _ = fmt.Fprintf(deskprStderr, "signed-commit: NOTICE — %d commit(s) authored by a role App carry a signature: %s. "+
		"A host whose git config sets commit.gpgsign=true signs an App's commit with the key that config names, "+
		"usually the operator's. Unless the App has its own signing key, pass `-c commit.gpgsign=false` on every "+
		"commit and merge. This is a notice, not a refusal; a commit already pushed is not rewritten.\n",
		len(signed), strings.Join(shas, ", "))
}

// ghToken holds the App installation token value set by mintWorkerToken. It is handed to the
// resolved forge backend by the GitHub custody minter (github.go) and to the public-repo gate's
// HTTPRepoInfoFetcher. An EMPTY value is a HARD REFUSAL at the custody step — deskpr never falls
// back to an ambient forge identity (the retired `--as-app=false` path).
var ghToken string

// mintedRole is the App role mintWorkerToken resolved for this session (worker by default,
// verifier under DESK_LOOP=verify-desk, …). forgeFor passes it to deskkit.ForgeFor so the
// resolver's custody binding and the PR author are the same App.
var mintedRole = "worker"

// runCmd executes name+args in dir and returns trimmed stdout. Commands are ALWAYS
// built from an explicit argv slice — never a shell string and never a caller-supplied
// git flag. Callers pass literal verbs plus values derived from git
// state, so no external input can inject a git option. Only `git` reaches this path
// — deskpr no longer shells a forge CLI, and reads its credential in process (#5457).
func runCmd(dir, name string, args ...string) (string, error) {
	cmd := execCommand(name, args...)
	cmd.Dir = dir
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	err := cmd.Run()
	stdout := strings.TrimSpace(out.String())
	if err != nil {
		// The argv and git's stderr can both carry a remote URL (ls-remote <push URL>), so
		// each is shown with its userinfo masked: a failed read must not print a credential.
		return stdout, fmt.Errorf("%s %s: %w (%s)", name, deskkit.RedactRemoteArgv(args),
			err, deskkit.RedactRemoteUserinfo(deskkit.StripControl(strings.TrimSpace(errb.String()))))
	}
	return stdout, nil
}

// git runs a git subcommand in dir. The argv is fixed by the caller; deskpr never
// forwards a caller flag into it, so a `--force` can never reach git through this path.
func git(dir string, args ...string) (string, error) {
	return runCmd(dir, "git", args...)
}

// pushTransportGate is the PUSH-transport custody gate for the two verbs that push
// (create, update). It runs BEFORE the token mint and any network call, so a
// mis-configured remote costs milliseconds rather than a round trip, and it is NOT wired
// into `edit`, which pushes nothing. See deskkit/pushtransport.go for what it refuses and
// why.
//
// Both readers — `config --list -z` and `remote get-url --push --all origin` — go through
// this package's ONE argv seam, so the recorded argv assertions still see every git call
// the verb makes. runCmd trims trailing
// whitespace, which is harmless here: `-z` records are NUL-delimited, and a trailing NUL
// parses to an empty record the parser drops.
func pushTransportGate(dir, verb string) error {
	return deskkit.CheckPushTransport(deskkit.PushTransportInput{
		Tool: "deskpr", Verb: verb, Dir: dir, Remote: "origin",
		ConfigZ: func() (string, error) { return git(dir, "config", "--list", "-z") },
		// git's own resolution of the push URL, url.<base>.insteadOf / pushInsteadOf rewrites
		// applied, read from local config only (no remote contacted): the gate decides from
		// what git WILL push to, not from the configured string (#884).
		PushURLs: func() (string, error) { return git(dir, "remote", "get-url", "--push", "--all", "origin") },
		Stderr:   deskprStderr,
	})
}

// mintWorkerToken mints or reuses the installation token for the App role THIS session
// acts under and sets it as ghToken, so every subsequent gh invocation (list, create,
// view) authenticates as that App. It resolves the role from the session loop identity via
// deskkit.SessionTokenRole and reads that role's credential READ-ONLY through
// deskkit.WriteVerbRoleCredential (#5457); the WORKER App is the default, kept only when no
// loop is set or the loop carries no App role (see below).
//
// WHY THE ROLE IS RESOLVED, NOT HARDCODED (#396). deskpr create/update/edit all land a PR
// authored by the App whose token this mints. A verify-desk session
// (DESK_LOOP=verify-desk, which SessionTokenRole maps to the verifier role) opens Evidence
// PRs whose branch commits deskevidence already authored as the VERIFIER via the Contents
// API. Hardcoding the worker token here authored the PR under a DIFFERENT App than its own
// commits: on this repo's PR-required main that misattributes verification landings to the
// worker role and defeats any workflow keyed on "PR author is the verifier App". Resolving
// the role keeps PR author and commit author the same App. The name is kept for a
// body-only diff, but the function is no longer worker-only.
//
// WORKER IS THE DEFAULT, NEVER A GUESS. When no loop is set, or the loop carries no App
// role, SessionTokenRole returns an error and this falls back to the worker App — the
// historical behavior, and the right one for an unbadged dispatch — but SAYS SO on
// deskprStderr rather than adopting the default silently, so the fallback is auditable and
// not mistaken for a resolved role identity. It never guesses a NON-worker role: a
// non-worker role is only ever adopted from an explicit, recognised loop identity. (In
// practice deskpr's main() already refuses via RequireLoopIdentity before any subcommand
// runs when the loop is unset or unrecognised, so the fallback is a defensive floor.)
//
// The repo is not optional here (#565, mirroring #563/#562): each App is installed on more
// than one account (e.g. example-org AND medici-finance), and the installation is chosen by
// the repo's owner. Without it, deskpr running against a medici-finance/* repo would
// silently mint a token for the WRONG installation — one with no access to the target repo
// — and the subsequent `gh pr create`/`gh pr view` would fail with a GitHub API "Could not
// resolve to a Repository" error, surfacing as deskpr's exit 6. Passing the caller's own
// already-verified repo (deskpr only ever calls this with the repo it just confirmed via
// preflight() matches this worktree's origin) makes resolution deterministic regardless of
// which worktree/remote deskpr happens to run in. Returns an error, its exit code kept, when
// the credential cannot be read.
func mintWorkerToken(repo string) error {
	// Resolve the App role this session acts under from its loop identity; fall back to
	// the worker App, and say so, when there is no App role to resolve (#396).
	role := "worker"
	if r, _, rerr := deskkit.SessionTokenRole("deskpr"); rerr == nil {
		role = r
	} else {
		fmt.Fprintf(deskprStderr, "deskpr: no App role resolved for this session — defaulting to the worker App token (%v)\n", rerr)
	}
	mintedRole = role
	// Read the role's credential in process, READ-ONLY (#5457): never the desktoken binary,
	// whose no-`--forge` shape rotates a GitLab-bound repo's PAT as a side effect.
	cred, err := deskkit.WriteVerbRoleCredential("deskpr", role, repo)
	if err != nil {
		return err
	}
	ghToken = cred.Token
	return nil
}
