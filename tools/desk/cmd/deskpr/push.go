package main

// push.go — deskpr's push, IN-PROCESS.
//
// The push used to be `git push -u origin <branch>`: a git child that authenticated with
// whatever the environment carried — a credential helper, a keychain entry, an insteadOf
// rewrite — which is why the preflight had to PROBE what that transport would do. It is now
// gitcore.Push with the role App's token held in memory and presented to exactly one URL:
//
//   - an https destination (the only forge shape pushDestinationGate admits) is pushed to the
//     RESOLVED forge's canonical https URL for the gated repo, built by
//     deskkit.ForgeGitEndpointForCheckout from the same custody ForgeFor uses (deskpr's
//     already-minted ghToken on GitHub). The configured push URL's host is never the host the
//     token is presented to.
//   - a local destination (a file:// URL or an absolute path — the offline fixtures) reaches no
//     forge, so it is pushed with no credential at all.
//
// NO FORCE IS POSSIBLE. The refspecs carry no "+" and PushOpts.Force is never set, so a push
// that would need force (a rewritten branch, a diverged PR head) is refused by the protocol —
// TestForcePushRejected pins it.
//
// THE PRE-PUSH HOOK STILL RUNS. An in-process push runs no hooks, but the repository's
// configured pre-push hook (core.hooksPath — the desk push guard where it is installed) is a
// guard deskpr's own pushes have always passed through. runPrePushHook (deskkit.PrePushHook)
// resolves it the way git does and runs it with git's hook contract before any byte is sent;
// a non-zero exit stops the push, exactly as it stopped `git push`.

import (
	"fmt"
	"os/exec"
	"strings"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// pushSpec is one in-process push: which local ref goes to which remote branch.
type pushSpec struct {
	dir       string // the worktree pushed from
	repo      string // the owner/name the origin gate decided on
	originURL string // origin's fetch URL as git resolves it — a forge-kind hint only
	srcRef    string // "refs/heads/<branch>" or "HEAD"
	dstBranch string // the remote branch name (no refs/heads/ prefix)
	// setUpstream also records the pushed branch as srcRef's upstream (branch.<b>.remote and
	// branch.<b>.merge) — what `git push -u` did on create. Only meaningful when srcRef is a
	// refs/heads/ branch.
	setUpstream   bool
	checkedSource string        // update carries the immutable hash its identity gate checked
	proof         *publishProof // present when create has checked the live destination
	// upToDate, when set, is made true by a push that moved no remote ref (the remote already
	// held the commit). update reads it so a push that changed nothing is a noop, not progress
	// that renews the HEARTBEAT lease (#6510).
	upToDate *bool
}

// pushFn is the push seam. Production binds pushBranch; a test that needs to observe or fail
// the push substitutes its own.
var pushFn = pushBranch

// endpointFn resolves the https push endpoint (URL + in-memory credential). Production binds
// deskkit.ForgeGitEndpointForCheckout under the session's minted role.
var endpointFn = func(repo, originURL string) (deskkit.ForgeGitEndpoint, error) {
	return deskkit.ForgeGitEndpointForCheckout(repo, mintedRole, originURL)
}

// hookCommand builds the pre-push hook process. It is NOT git: the hook is whatever the
// repository configured. A package var so a test can observe it.
var hookCommand = exec.Command

// pushBranch pushes s.srcRef to refs/heads/<s.dstBranch> in-process. It re-reads git's own
// resolution of origin's push URL (pushDestinationGate already required exactly one https URL
// naming s.repo, or a local destination) and refuses anything else rather than trusting that
// the gate ran.
func pushBranch(s pushSpec) error {
	dest, endpoint, err := pushEndpoint(s)
	if err != nil {
		return err
	}

	repo, oerr := gitcore.Open(s.dir)
	if oerr != nil {
		return deskkit.Unverifiable("cannot open "+s.dir+" as a git repository", oerr)
	}
	hash, rerr := repo.Resolve(s.srcRef)
	if rerr != nil {
		return deskkit.Unverifiable("cannot resolve "+s.srcRef, rerr)
	}
	if s.checkedSource != "" && s.checkedSource != hash.String() {
		return deskkit.Refused("refused: push source changed after publish-identity checking; re-run")
	}
	dstRef := "refs/heads/" + s.dstBranch
	var required []string
	if s.proof != nil {
		if s.proof.destination != dest || s.proof.url != endpoint.URL || s.proof.ref != dstRef || s.proof.head != hash.String() {
			return deskkit.Refused("refused: push destination or source changed after publish-identity checking; re-run")
		}
		if s.proof.tip != "" {
			required = []string{s.proof.tip + ":" + dstRef}
		}
	}

	// The pre-push hook gets the destination git would have handed it — the configured push
	// URL, not the credentialed endpoint (which carries no userinfo either way).
	if herr := runPrePushHook(s.dir, dest, s.srcRef, hash.String(), dstRef); herr != nil {
		return herr
	}

	// The refspec's source is the RESOLVED commit, never the ref name: go-git skips a
	// symbolic source (an attached HEAD) without error, so "HEAD:<dst>" from a branch
	// checkout would report success having pushed nothing. A hash source is pushed as
	// exactly that commit, fast-forward-checked against the remote's current value — and it
	// is the same sha the pre-push hook was just shown.
	updated, perr := repo.PushUpdated(gitcore.PushOpts{
		URL:               endpoint.URL,
		RefSpecs:          []string{hash.String() + ":" + dstRef},
		Auth:              endpoint.Auth,
		RequireRemoteRefs: required,
	})
	if perr != nil {
		return deskkit.Unverifiable("git push failed", perr)
	}
	if !updated && s.upToDate != nil {
		*s.upToDate = true
	}
	recordPushed(repo, s, dstRef, hash.String())
	return nil
}

// recordPushed writes back the local state a `git push` used to leave and an in-process push
// does not (gitcore.Push goes through a transient remote, so go-git updates no tracking ref):
//
//   - refs/remotes/origin/<dst> at the pushed commit (through origin's own fetch refspec), as
//     every `git push origin` did. deskpr update's offline publish-identity anchor
//     (deskkit.PublishTrackingTip) reads it, and so does `deskwt remove`'s pushed-commits guard through
//     the upstream;
//   - on create (setUpstream), branch.<b>.remote=origin and branch.<b>.merge=refs/heads/<dst>,
//     as `git push -u` did. Without them `deskwt remove` refuses the worktree ("no upstream").
//
// The push has already landed, so a failure here is reported, never turned into a push
// failure. A missing tracking ref or upstream leaves both readers on their fail-closed side
// (deskwt refuses to remove; the identity gate judges the whole range).
func recordPushed(repo *gitcore.Repo, s pushSpec, dstRef, hash string) {
	if _, err := repo.UpdateRemoteTracking("origin", dstRef, hash); err != nil {
		fmt.Fprintf(deskprStderr, "deskpr: WARNING — pushed, but could not record the remote-tracking ref for %s: %v\n", dstRef, err)
	}
	if !s.setUpstream || !strings.HasPrefix(s.srcRef, "refs/heads/") {
		return
	}
	b := strings.TrimPrefix(s.srcRef, "refs/heads/")
	for _, kv := range [][2]string{{"branch." + b + ".remote", "origin"}, {"branch." + b + ".merge", dstRef}} {
		if _, err := git(s.dir, "config", kv[0], kv[1]); err != nil {
			fmt.Fprintf(deskprStderr, "deskpr: WARNING — pushed, but could not set %s: %v\n", kv[0], err)
			return
		}
	}
}

// runPrePushHook runs the repository's pre-push hook (deskkit.PrePushHook) for this push:
// remote name "origin" and the configured push URL as argv, the one ref update on stdin. The
// hook path is git's own answer (`rev-parse --git-path hooks/pre-push`, core.hooksPath
// applied) through this package's git seam. A non-zero exit stops the push.
func runPrePushHook(dir, remoteURL, srcRef, srcSHA, dstRef string) error {
	h := deskkit.PrePushHook{
		Dir: dir,
		HookPath: func() (string, error) {
			return git(dir, "rev-parse", "--path-format=absolute", "--git-path", "hooks/pre-push")
		},
		Command: hookCommand,
		Stderr:  deskprStderr,
	}
	if err := h.Run("origin", remoteURL, srcRef, srcSHA, dstRef); err != nil {
		return deskkit.Unverifiable("git push failed", err)
	}
	return nil
}

// pushEndpoint is the single destination resolver for the proof and the push. A
// configured host never receives the credential: HTTPS uses the custody endpoint.
func pushEndpoint(s pushSpec) (string, gitcore.ListOpts, error) {
	out, err := git(s.dir, "remote", "get-url", "--push", "--all", "origin")
	if err != nil {
		return "", gitcore.ListOpts{}, deskkit.Unverifiable("cannot resolve origin's push destination", err)
	}
	dests := splitURLList(out)
	if len(dests) != 1 {
		return "", gitcore.ListOpts{}, deskkit.Refused(fmt.Sprintf("refused: origin resolves to %d push destinations; deskpr pushes to exactly one", len(dests)))
	}
	dest := dests[0]

	var endpoint gitcore.ListOpts
	switch classifyPushDest(dest) {
	case pushLocal:
		if localPushFixture == nil || !localPushFixture(dest) {
			return "", gitcore.ListOpts{}, deskkit.Refused("refused: deskpr requires an HTTPS push destination")
		}
		endpoint.URL = dest
	case pushHTTPS:
		slug, perr := parseRepo(dest)
		if perr != nil || slug != s.repo {
			return "", gitcore.ListOpts{}, deskkit.Refused("refused: origin's push destination " + deskkit.RedactRemoteUserinfo(dest) + " does not name " + s.repo)
		}
		ep, eerr := endpointFn(s.repo, s.originURL)
		if eerr != nil {
			return "", gitcore.ListOpts{}, eerr
		}
		endpoint = ep.Opts
	default:
		return "", gitcore.ListOpts{}, deskkit.Refused("refused: origin's push destination " + deskkit.RedactRemoteUserinfo(dest) + " is not an https URL")
	}

	return dest, endpoint, nil
}
