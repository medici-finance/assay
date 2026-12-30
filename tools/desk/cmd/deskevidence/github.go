package main

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// github.go — deskevidence's identity + forge wiring.
//
// SINCE THE FORGE MIGRATION deskevidence no longer builds net/http against a hardcoded
// api.github.com, no longer signs an App JWT, and no longer performs the
// installation-token exchange itself. All of that is the identity layer: the verifier role's
// credential is read in process through deskkit.WriteVerbRoleCredential (mintVerifierToken
// below — never a `desktoken` fork, #5457), and every forge read and write goes through the
// resolved deskkit.Forge, under the verifier App's custody.
// This is the same shape deskreply uses for its worker token — the tool holds the already-minted token and hands it to the resolver, which never mints twice
// and never falls back to an ambient CLI identity.

// ghToken holds the verifier App installation token minted for the target repo. deskevidence
// ALWAYS mints it before any forge call — pre-work admission's read of the attestation record
// included (admitLanding) — so every read and every write is performed as the verifier App.
//
// An EMPTY value is a HARD REFUSAL, never a fallback (custody minter below). With no minted
// token the write would land as whatever identity the ambient credential holds — the exact
// ambient-identity lane the custody rules retire, and unlike a failed read it cannot be taken
// back once an Evidence row is committed under the wrong actor.
var ghToken string

// forgeAPIBase is a TEST-ONLY override of the API base the resolved backend is pointed at. It
// is EMPTY in production, meaning "the backend's own default", so this tool binds no forge host
// literal of its own — and there is deliberately no flag or environment variable that sets it.
var forgeAPIBase string

// init installs deskevidence's already-minted verifier token as the GitHub custody step
// deskkit.ForgeFor calls.
func init() {
	deskkit.SetGitHubCustodyMinter(githubCustodyMint)
}

// githubCustodyMint is the GitHub custody step deskkit.ForgeFor's resolver calls: it hands
// the token this tool has ALREADY minted (ghToken) to the backend, and refuses — never falls
// back — when no token has been minted. The base URL is read HERE, at call time, so a per-test
// override of forgeAPIBase still reaches the Forge the resolver produces. Named (rather than an
// init-local closure) so the empty-token refusal is directly exercised by a test.
func githubCustodyMint(role string, repo deskkit.ForgeRepo) (token, baseURL string, err error) {
	if ghToken == "" {
		return "", "", errors.New(
			"refusing to reach the forge with no minted verifier token — deskevidence never falls back " +
				"to an ambient forge identity/keyring")
	}
	return ghToken, forgeAPIBase, nil
}

// forgeForFn resolves the forge that serves a repo under the verifier App's custody. It is a
// package var so a test can substitute a recording fake without a live forge; production binds
// it to forgeFor.
var forgeForFn = forgeFor

// forgeFor resolves the forge serving owner/name. Which forge it is comes from the resolver
// (the roster's binding, else an unambiguous origin host, else a refusal) — never from a flag,
// an environment variable, or a default.
func forgeFor(owner, name string) (deskkit.Forge, deskkit.ForgeRepo, error) {
	fr := deskkit.ForgeRepo{Owner: owner, Name: name}
	fg, err := deskkit.ForgeFor(fr, "verifier")
	if err != nil {
		return nil, fr, err
	}
	return fg, fr, nil
}

// mintTokenFn returns the fixed verifier role credential for this invocation;
// the existing forge hook also retains its baseline ghToken binding. It is a package var so a
// test can inject a token without a real credential read; production binds it to mintVerifierToken.
var mintTokenFn = mintVerifierToken

// publishIdentityGateFn is the seam for deskkit.PublishIdentityMatchesRole. setupFake stubs
// it no-op (the test roots are not git repositories); the dedicated fail-first tests restore
// the real gate. Production uses the real gate.
var publishIdentityGateFn = deskkit.PublishIdentityMatchesRole

// productionPublishIdentityGateFn records the production binding before any test replaces it,
// so a gate quietly stubbed out in the shipped binary fails its seam-reality test loudly.
var productionPublishIdentityGateFn = publishIdentityGateFn

// publishIdentityGate judges unpublished branch commits before and after flip's
// local commit. Publication rechecks the live destination; conditional forge-file writes
// use the separate admitted-source boundary below instead. tipWhy is why the
// snapshot supplied no tip, so a refusal names it (deskkit.PublishTrackingTip).
func publishIdentityGate(dir, base, remoteTip, tipWhy string) error {
	if strings.TrimSpace(dir) == "" {
		dir = "."
	}
	// Flip pins the shared offline estimate before making its local commit.
	return publishIdentityGateFn(deskkit.PublishIdentityInput{
		Dir: dir, Base: strings.TrimPrefix(base, "refs/heads/"), RemoteTip: remoteTip, Role: "verifier",
		RemoteTipWhy: tipWhy,
	})
}

// publishEvidenceIdentityGate judges the immutable admitted source against the
// fetched-main history it was dispatched from, not against the destination of a
// conditional file write. No source commit is pushed by either Evidence lane.
// The shared gate still rejects new foreign commits; the landing retains its
// verifier-token custody, attestation binding, CAS and landed-author checks.
func publishEvidenceIdentityGate(dir string, receipt deskkit.VerifierReceipt) error {
	if receipt.Binding.Source == "" {
		return deskkit.Refused("publish-identity: Evidence has no admitted source")
	}
	return publishIdentityGateFn(deskkit.PublishIdentityInput{
		Dir: dir, Base: "main", Source: receipt.Binding.Source,
		RemoteTip: "", Role: "verifier",
	})
}

// verifierCredentialLife is the life a landing needs left on its credential. The paired lint
// audits alone have been measured at about 20 minutes, ahead of the closure audits and the
// write; an installation token lives about 60, so this reuses only one minted minutes ago.
const verifierCredentialLife = 50 * time.Minute

// mintVerifierToken reads the verifier role's credential for the repo's owner READ-ONLY through
// deskkit.WriteVerbRoleCredential (never the desktoken binary, so never its rotation path —
// #5457), then sets it as ghToken so every subsequent forge call authenticates as the verifier.
//
// The repo is not optional (mirrors deskreply/#562): an App installed on more than one account
// resolves the wrong installation when the owner is omitted — a token with no access to the
// target repo. The repo deskevidence passes is the one it just validated against its repo set.
//
// deskevidence lands Evidence as the verifier App by design, including for a verifier agent
// a coordinator window dispatched, so under another loop the helper admits the audited
// cross-role override (#6069) rather than refusing it. The reason names this verb.
//
// The credential must also outlast the statusgen audits that run under it (#8395): a cached
// one with less than verifierCredentialLife left is replaced by a fresh mint of the same role.
func mintVerifierToken(repoSlug string) (deskkit.RoleCredential, error) {
	defer deskkit.RequireRoleTokenLife(verifierCredentialLife)()
	cred, err := deskkit.WriteVerbRoleCredential("deskevidence", "verifier", repoSlug)
	if err != nil {
		return deskkit.RoleCredential{}, err
	}
	ghToken = cred.Token
	return cred, nil
}

// verifierBotDisplay is for MESSAGE TEXT only — never a comparison.
func verifierBotDisplay() string { return deskkit.RoleAppLoginOrEmpty("verifier") }

// isVerifierBot is a MATCHER for the Evidence commit's git author against the verifier App's
// bound bot login. An unbound role yields ok=false and an empty author matches nothing — the
// two states checkAttribution keeps distinct (an unbound role is a REFUSAL, an empty author is
// could-not-check).
func isVerifierBot(author string) bool {
	want, ok := deskkit.RoleAppLogin("verifier")
	if !ok || author == "" {
		return false
	}
	return author == want
}

// checkAttribution reads the git author the forge recorded on the Evidence write and decides
// whether it carries the unforgeable verifier identity. States, ordered deliberately:
//
//   - the verifier role is UNBOUND → REFUSED (exit 6). Ordered first, because it is the only
//     state in which this function does not know what the right answer looks like.
//   - isVerifierBot(author)          → proven. nil.
//   - author == ""                   → the forge reported no author on the write. GitLab's file
//     write reports none, so this is the ordinary answer on a GitLab landing. Before giving up,
//     RESOLVE the landed commit's account ONLINE through the typed forge (resolveAuthorOnline,
//     #1477): GetCommit maps the commit's author EMAIL to the committing account's USERNAME
//     (GitLab: GET /users?search=), which is exactly the roster login the verifier binding
//     carries — the field the commit's author_name (a DISPLAY name on GitLab) does NOT hold.
//     Only a username the forge DID resolve decides (match → proven; a DIFFERENT one → WRONG);
//     an unresolvable account or a read failure stays COULD NOT CHECK (warned, exit stays 0) —
//     never rounded up to a pass and never a rejection this tree invents.
//   - author is some OTHER login     → PROVEN WRONG (exit 6), naming what landed. The write is
//     already on the remote (a Contents-API write is not a local commit), so this is a report
//     rather than a prevention — which is why it must be loud.
//
// fg/fr/sha are the seam this fallback uses. Receipt callers first dereference the exact
// commit in checkWriteAttribution and retain the response-author check as well.
func checkAttribution(fg deskkit.Forge, fr deskkit.ForgeRepo, sha, author string) (detail string, err error) {
	want, bound := deskkit.RoleAppLogin("verifier")
	switch {
	case !bound:
		return "attribution=REFUSED (verifier role unbound)", deskkit.Unverifiable(
			"cannot check the Evidence commit's attribution: "+deskkit.RequireRole("verifier").Error(), nil)
	case isVerifierBot(author):
		return "author=" + want, nil
	case author == "":
		if d, verr, resolved := resolveAuthorOnline(fg, fr, sha, want); resolved {
			return d, verr
		}
		fmt.Fprintf(stderr, "deskevidence: WARNING: the forge reported no author on the Evidence write "+
			"and the committing account could not be resolved online — could NOT verify it is attributed to %s\n", want)
		return "attribution=could-not-check", nil
	default:
		return "attribution=WRONG (" + author + ")", deskkit.Unverifiable(
			"the Evidence write landed attributed to "+author+", not "+want+
				" — the Evidence row does NOT carry the verifier identity; check the verifier App custody binding", nil)
	}
}

// resolveAuthorOnline is the ONLINE counterpart to statusgen's offline display-name fallback
// (#1477): it turns the GitLab-landing could-not-check into a real attribution check by
// resolving the LANDED commit's account to its USERNAME through the TYPED forge — never a forge
// CLI (TestNoForgeCLIShellout). GetCommit maps the commit's author EMAIL to the committing
// GitLab account's username (GET /users?search=), which is the roster login the verifier
// binding carries; the commit's author_name is the account DISPLAY name, which is why the write
// itself reported no usable author.
//
// It is fail-closed toward could-not-check and never toward a pass: resolved=false (the caller
// then stays could-not-check) whenever there is no sha to resolve, the forge read fails (no
// token, transport, permission), or the forge could not resolve the commit to an account
// (empty AuthorLogin). Only a username the forge DID resolve is a verdict — equal to the
// verifier login (case-insensitive) is PROVEN, a DIFFERENT resolved username is WRONG (exit 6),
// the same disposition an OTHER login gets on the GitHub path.
func resolveAuthorOnline(fg deskkit.Forge, fr deskkit.ForgeRepo, sha, want string) (detail string, err error, resolved bool) {
	if fg == nil || strings.TrimSpace(sha) == "" {
		return "", nil, false
	}
	c, cerr := fg.GetCommit(fr, sha)
	if cerr != nil || c == nil || strings.TrimSpace(c.AuthorLogin) == "" {
		return "", nil, false
	}
	return resolvedCommitAuthor(c.AuthorLogin, want)
}

func resolvedCommitAuthor(login, want string) (string, error, bool) {
	if strings.EqualFold(login, want) {
		return "author=" + want + " (resolved online: the landed commit's forge account username matches the verifier binding)", nil, true
	}
	return "attribution=WRONG (online-resolved " + login + ")", deskkit.Unverifiable(
		"the Evidence write landed attributed online to "+login+", not "+want+
			" — the Evidence row does NOT carry the verifier identity; check the verifier App custody binding", nil), true
}

// checkWriteAttribution verifies that the receipt dereferences to the exact commit before
// accepting even a provider-reported verifier author. A blob or a moving branch is no receipt.
func checkWriteAttribution(fg deskkit.Forge, fr deskkit.ForgeRepo, res *deskkit.WriteFileResult) (string, error) {
	if res == nil || res.CommitSHA == "" {
		return "commit=could-not-check", deskkit.Unverifiable("could-not-check: the write returned no landed commit identity", nil)
	}
	want, bound := deskkit.RoleAppLogin("verifier")
	if !bound {
		return checkAttribution(nil, fr, "", res.Author)
	}
	c, err := fg.GetCommit(fr, string(res.CommitSHA))
	if err != nil || c == nil || c.SHA != string(res.CommitSHA) {
		return "commit=could-not-check", deskkit.Unverifiable("could-not-check: the write receipt could not be dereferenced as the exact landed commit", err)
	}
	if res.Author != "" && !isVerifierBot(res.Author) {
		return checkAttribution(nil, fr, "", res.Author)
	}
	if strings.TrimSpace(c.AuthorLogin) != "" {
		detail, err, _ := resolvedCommitAuthor(c.AuthorLogin, want)
		return detail, err
	}
	return checkAttribution(nil, fr, "", res.Author)
}

// landWrite writes in and then reads the landed commit back: it must hold exactly the bytes that
// were judged and written, and change nothing else.
func landWrite(fg deskkit.Forge, fr deskkit.ForgeRepo, in deskkit.WriteFileInput) (*deskkit.WriteFileResult, error) {
	res, err := fg.WriteFile(fr, in)
	if err != nil || res == nil || !res.Changed || res.CommitSHA == "" {
		return res, err // without a commit there is nothing to read; checkWriteAttribution says so
	}
	sha := string(res.CommitSHA)
	written := map[string]bool{in.File: true}
	if err := landedAs(fg, fr, sha, in.File, in.Content, in.Delete); err != nil {
		return nil, err
	}
	for _, c := range in.Companions {
		written[c.File] = true
		if err := landedAs(fg, fr, sha, c.File, c.Content, false); err != nil {
			return nil, err
		}
	}
	commit, err := fg.GetCommit(fr, sha)
	if err != nil || commit == nil || !commit.FilesComplete {
		return res, nil // the list of files is a second look; checkWriteAttribution judges the read
	}
	for _, f := range commit.Files {
		if !written[f.Filename] {
			return nil, deskkit.Unverifiable("commit "+sha+" also changes "+f.Filename+", which was not checked; revert it", nil)
		}
	}
	return res, nil
}

func landedAs(fg deskkit.Forge, fr deskkit.ForgeRepo, sha, file string, want []byte, gone bool) error {
	got, err := fg.ReadFile(fr, deskkit.ReadFileInput{File: file, Ref: sha})
	if gone && (deskkit.IsForgeNotFound(err) || err == nil && got != nil && !got.Exists) {
		return nil
	}
	if err != nil || got == nil {
		return deskkit.Unverifiable("commit "+sha+" landed, but "+file+" could not be read back from it; compare it with what was checked", err)
	}
	plain := got.Kind == deskkit.FileKindRegular || got.Kind == ""
	if gone || !got.Exists || !plain || !bytes.Equal(got.Content, want) {
		return deskkit.Unverifiable("commit "+sha+" landed, but its "+file+" is not the one that was checked; revert it", nil)
	}
	return nil
}

func reportWriteNoop(res *deskkit.WriteFileResult, target string, ac *auditCtx) bool {
	if res == nil || res.Changed {
		return false
	}
	ac.successResult = deskkit.ResultNoop
	ac.detail = fmt.Sprintf("noop: %s already has identical content (content id %s); no commit created", target, res.ContentID)
	fmt.Fprintln(stdout, ac.detail)
	return true
}
