package main

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// execCommand is the single seam through which every child process this tool starts flows.
// Production binds it to exec.Command; tests wrap it to RECORD every argv so the "no git
// push on any path" assertion runs against the real constructed argv. Nothing else in this
// package constructs commands, so there is exactly one place argv is built.
//
// SINCE THE FORGE MIGRATION the only binaries that reach it are `git` (read-only worktree
// facts, plus the one worktree-scoped config write recordWorkpadID makes); the credential is
// read in process (#5457). Every forge read and write goes through the resolved deskkit.Forge,
// so there is no forge CLI to launch and no ambient CLI identity to fall back to.
var execCommand = exec.Command

// publicRepoGateFn is the seam for deskkit.PublicRepoGate — tests set it to a no-op
// stub so they don't need a real GitHub API connection. Production uses the real gate.
var publicRepoGateFn = deskkit.PublicRepoGate

// productionGateFn records what publicRepoGateFn was bound to at init, before any test
// could replace it. TestGateSeamIsRealInProduction compares it against
// deskkit.PublicRepoGate, so a seam that was never wired to the real gate — or was
// quietly rebound — fails loudly instead of leaving every gate test vacuous.
var productionGateFn = publicRepoGateFn

// ghToken holds the App installation token value set by mintReplyToken. deskreply ALWAYS
// mints it before any forge call, so every read and every write is performed as a role App
// (the worker, or the verifier: see replyRole).
//
// WHY AN EMPTY VALUE IS A HARD REFUSAL AND NEVER A FALLBACK. deskreply writes a comment
// under a role identity. With no minted token the write would land as whatever account the
// ambient credential happens to hold — in practice the operator's own login — and reads
// afterwards, in the timeline and to everyone after, as a human's words. That is exactly the
// ambient-identity lane the custody rules retire, and unlike a failed read it cannot be
// taken back once written. The refusal is enforced in TWO independent places: this package
// refuses to hand the resolver an empty token (forgeCustody, below), and both Forge backends
// refuse to build a client without one at the transport floor.
var ghToken string

// forgeAPIBase is a TEST-ONLY override of the API base the resolved GitHub backend is
// pointed at. It is EMPTY in production, meaning "the backend's own default" — so this tool
// binds no forge host literal of its own, and there is deliberately no flag or environment
// variable that sets it.
var forgeAPIBase string

// init installs deskreply's already-minted role token as the GitHub custody step
// deskkit.ForgeFor calls.
//
// WHY A HOOK RATHER THAN ForgeFor's DEFAULT PATH. deskreply mints with an explicit
// `--repo` (#562: the worker App is installed on more than one account, and an omitted
// --repo mints for the wrong installation — a token with no access to the target repo).
// That mint has already happened by the time any forge call is made, so letting the resolver
// mint again would both duplicate the work and reintroduce the question of which
// installation it resolved. Handing it the token this tool already holds keeps ONE mint,
// with the repo scoping the #562 fix put there.
//
// The base URL is read HERE, at call time, so a per-test override still reaches the Forge
// this produces.
func init() {
	deskkit.SetGitHubCustodyMinter(func(role string, repo deskkit.ForgeRepo) (token, baseURL string, err error) {
		if ghToken == "" {
			return "", "", errors.New(
				"refusing to reach the forge with no minted " + role + " token — deskreply never falls back to " +
					"an ambient forge identity/keyring")
		}
		return ghToken, forgeAPIBase, nil
	})
}

// forgeFor resolves the forge that serves repo, under role's custody. Which forge
// it is comes from the resolver (the roster's binding, else an unambiguous origin host, else
// a refusal naming the configuration that would answer) — never from a flag, an environment
// variable, or a default.
func forgeFor(repo, role string) (deskkit.Forge, deskkit.ForgeRepo, error) {
	owner, name := splitOwnerRepo(repo)
	fr := deskkit.ForgeRepo{Owner: owner, Name: name}
	if owner == "" || name == "" {
		return nil, fr, deskkit.Unverifiable("cannot parse owner/name from "+repo, nil)
	}
	fg, err := deskkit.ForgeFor(fr, role)
	if err != nil {
		return nil, fr, err
	}
	return fg, fr, nil
}

// forgeForFn is the seam cmdReply resolves its forge through; tests swap in a forge whose
// issue and merge-request sequences collide.
var forgeForFn = forgeFor

// replyKind parses --kind (#5020) with the shared deskkit.ParseTargetKind, so a bad value
// is refused in the same words as the sibling verbs. An empty flag yields "" — the
// untyped path, byte-identical to the verb before the flag. issue is a valid kind but not
// one this verb can act on: deskreply verifies the number as YOUR OWN open change
// (GetPullRequest + CheckOwnPR), so a note posted on an issue at the same number would
// land on an object the own-PR check never read.
func replyKind(flagVal string) (deskkit.TargetKind, error) {
	if flagVal == "" {
		return "", nil
	}
	kind, err := deskkit.ParseTargetKind(flagVal)
	if err != nil {
		return "", err
	}
	if kind == deskkit.TargetIssue {
		return "", deskkit.Refused("refused: --kind issue: deskreply only replies on your own " +
			"pull/merge request — to comment on an issue use deskfile attach --kind issue")
	}
	return kind, nil
}

// postReply is the ONE write both reply paths make. With no --kind it is the untyped
// PostComment (which resolves the kind itself and refuses a colliding number); with a kind
// it is PostCommentTyped, which routes on the stated kind alone and never reads or writes
// the other object at that number.
func postReply(fg deskkit.Forge, fr deskkit.ForgeRepo, pr int, kind deskkit.TargetKind, body string) (*deskkit.CommentRef, error) {
	if kind == "" {
		return fg.PostComment(fr, pr, body)
	}
	return fg.PostCommentTyped(fr, pr, kind, body)
}

// runCmd executes name+args in dir and returns trimmed stdout. Commands are ALWAYS
// built from an explicit argv slice — never a shell string and never a caller-supplied
// flag. deskreply forwards NO caller flag into a child process: the only external values
// that reach an argv are the repo and the worktree path, each in a fixed argv position, so
// no external input can inject an option.
func runCmd(dir, name string, args ...string) (string, error) {
	cmd := execCommand(name, args...)
	cmd.Dir = dir
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	err := cmd.Run()
	stdout := strings.TrimSpace(out.String())
	if err != nil {
		return stdout, fmt.Errorf("%s %s: %w (%s)", name, deskkit.RedactRemoteArgv(args),
			err, deskkit.RedactRemoteUserinfo(deskkit.StripControl(strings.TrimSpace(errb.String()))))
	}
	return stdout, nil
}

// git runs a git subcommand in dir. deskreply never pushes, commits, or touches a tracked
// file — there is no code path that builds any of those verbs, so none can reach git
// through this seam. The one config-WRITE call site (recordWorkpadID, workpad.go) sets a
// single worktree-scoped key (`git config --worktree assay.workpad <id>`, gated behind
// enabling extensions.worktreeConfig first) — repository METADATA local to this checkout,
// never a ref, an object, a tracked file, or the remote. Every other call in this package
// is a read (rev-parse / config --get).
func git(dir string, args ...string) (string, error) {
	return runCmd(dir, "git", args...)
}

// workerRole and verifierRole are the only identities deskreply posts under. The reviewer is
// not one of them, from any window or on any PR.
const (
	workerRole   = "worker"
	verifierRole = "verifier"
)

// startingRole is the role deskreply reads the PR as: the verifier in the verifier's own
// window, the worker everywhere else. A session role that cannot be read is a refusal.
func startingRole() (string, error) {
	role, _, err := deskkit.SessionTokenRole("deskreply")
	if err != nil {
		return "", err
	}
	if role == verifierRole {
		return verifierRole, nil
	}
	return workerRole, nil
}

// replyRole is the role deskreply posts as. The verifier App speaks only when the session is
// the verifier's AND the PR's author is the verifier App (#9515), so a reply on its own
// Evidence PR does not read as another role's. Every other pairing posts as the worker. In
// the verifier's window an unreadable author or an unbound verifier role is a refusal: a
// guess either way could post under the wrong name.
func replyRole(start, author string, pr int) (string, error) {
	if start != verifierRole {
		return workerRole, nil
	}
	verifier, ok := deskkit.RoleAppLogin(verifierRole)
	if !ok {
		return "", deskkit.Unverifiable("cannot resolve the verifier App identity (role \"verifier\" is "+
			"unbound in the roster), so which App this reply posts as is unknown", nil)
	}
	if strings.TrimSpace(author) == "" {
		return "", deskkit.Unverifiable(fmt.Sprintf(
			"the forge reported PR #%d without an author, so which App this reply posts as is unknown", pr), nil)
	}
	if deskkit.SameActor(author, verifier) {
		return verifierRole, nil
	}
	return workerRole, nil
}

// mintReplyToken reads role's credential SCOPED TO repo's owner READ-ONLY through
// deskkit.WriteVerbRoleCredential (never the desktoken binary, so never its rotation path —
// #5457), then sets it as ghToken so every subsequent forge call authenticates as that role.
//
// The repo is not optional here (#562): the worker App is installed on more than one
// account, and the installation is chosen by the repo's owner. Without it,
// deskreply running against another org's repo would silently mint a token for the WRONG
// installation — one with no access to the target repo — and the subsequent reads would fail
// with a "Could not resolve to a Repository" error, surfacing as deskreply's exit 6. Passing
// the caller's own already-verified repo (deskreply only ever calls this with the repo it
// just confirmed via preflight() matches this worktree's origin) makes resolution
// deterministic regardless of which worktree/remote deskreply happens to run in.
//
// For the worker role the helper admits the audited cross-role override (#6069) under another
// loop rather than refusing it; the reason names this verb. The verifier role has no override
// here: the helper refuses it outside the verifier's own loop.
func mintReplyToken(repo, role string) error {
	cred, err := deskkit.WriteVerbRoleCredential("deskreply", role, repo)
	if err != nil {
		return err
	}
	ghToken = cred.Token
	return nil
}
