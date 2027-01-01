package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// getwd is the seam for the tool's working directory (the worktree it runs in).
// Production uses os.Getwd; tests point it at a scratch worktree fixture without
// os.Chdir (which would race parallel processes).
var getwd = os.Getwd

const maxBodyBytes = 16 * 1024 // body cap (16 KiB)

// gitFacts is the positively-verified worktree state preflight establishes before any
// write. deskreply reads it with READ-ONLY git; it never pushes.
type gitFacts struct {
	dir    string
	branch string // current branch; "" on a detached HEAD (#1901: admitted only at the PR's head commit)
	head   string // full SHA of the HEAD commit
	repo   string // owner/name parsed from origin
}

// auditCtx accumulates the fields for the ONE audit line every invocation emits
// ("audit every path"). finalize is deferred so exactly one line is written no matter
// which branch returns.
type auditCtx struct {
	repo          string
	pr            *int
	head          string // PR head oid (the idempotency "headSHA")
	bodyDigest    string
	detail        string
	successResult string // ResultOK unless a noop set it to ResultNoop
}

func (a *auditCtx) log(result, detail string) {
	var headp *string
	if a.head != "" {
		h := a.head
		headp = &h
	}
	// A reply is an outward comment post: success renews a fresh HEARTBEAT lease (#6510).
	_ = deskkit.LogOutwardAct(deskkit.Entry{
		Tool:       "deskreply",
		Verb:       "reply",
		Result:     result,
		Detail:     detail,
		Repo:       a.repo,
		PR:         a.pr,
		HeadSHA:    headp,
		BodyDigest: a.bodyDigest,
		ArgsDigest: deskkit.ArgsDigest(os.Args[1:]),
	})
}

// finalize maps the terminal error (or success) to exactly one audit result.
func (a *auditCtx) finalize(err error) {
	// A help screen is not an invocation of the verb, so it appends NO row. The ledger this
	// would land in is append-only, never rotated, and counted per tool for the write budget
	// and the circuit breaker (deskkit/audit.go, ratelimit.go) — see helprequest.go.
	if deskkit.IsHelpRequest(err) {
		return
	}
	if err == nil {
		result := a.successResult
		if result == "" {
			result = deskkit.ResultOK
		}
		a.log(result, a.detail)
		return
	}
	var result string
	switch deskkit.ExitCodeOf(err) {
	case deskkit.ExitDisabled:
		result = deskkit.ResultDisabled
	case deskkit.ExitRateLimited:
		result = deskkit.ResultRateLimited
	case deskkit.ExitRefused:
		result = deskkit.ResultRefused
	default:
		result = deskkit.ResultUnverifiable
	}
	a.log(result, err.Error())
}

// cmdReply implements the single verb `deskreply <owner/repo> <pr> --body-file F`.
// Flow: parse args → read+scan body → verify worktree is my own PR's checkout
// → verify the PR is OPEN, same-repository and this checkout is its own (my branch is its head branch, or my
// HEAD is its head commit — deskkit.CheckOwnPR) → idempotency
// → rate limit → PostComment through the resolved forge, as the worker App → audit.
func cmdReply(args []string) (err error) {
	ac := &auditCtx{}
	defer func() { ac.finalize(err) }()

	// The documented signature places the two positionals FIRST, then flags:
	//   deskreply <owner/repo> <pr> --body-file F
	// Reject anything that does not start with the two positionals (a leading "-" is a
	// misplaced flag or a typo) so we never mis-read a flag as a repo.
	if len(args) < 2 || strings.HasPrefix(args[0], "-") || strings.HasPrefix(args[1], "-") {
		return deskkit.Refused("refused: usage: deskreply <owner/repo> <pr> --body-file F")
	}
	repo := args[0]
	prArg := args[1]

	fs := flag.NewFlagSet("deskreply", flag.ContinueOnError)
	fs.SetOutput(new(strings.Builder)) // suppress flag's own output; we craft messages
	bodyFile := fs.String("body-file", "", "path to a file containing the reply body (required)")
	applyOverride, _ := deskkit.RegisterOutboundOverride(fs, "deskreply", "reply")
	workpad := fs.Bool("workpad", false, "upsert ONE workpad comment per PR instead of always posting a new reply — find the newest unresolved workpad comment authored by the worker identity and edit it in place, or create the first one")
	dryRun := fs.Bool("dry-run", false, "report what would happen without posting or editing anything: with --workpad, WORKPAD: would edit #<id> / WORKPAD: would create; on the plain reply path, run every check (including the forge reads a real reply performs) and stop before the post")
	explain := fs.Bool("explain", false, "on a secret-scan refusal, also print a scan-explain line naming the rule id and line number (never the offending span)")
	kindFlag := fs.String("kind", "", "force the object kind for <pr>: mr (pr is accepted as an alias of mr) — matters when GitLab's separate issue/MR sequences both have a match at this number; default resolves automatically. issue is refused: deskreply only replies on your own PR")
	if perr := fs.Parse(args[2:]); perr != nil {
		// TIER TWO: `-h`/`--help` in any spelling reaches flag.Parse as flag.ErrHelp. A help
		// screen is not a refusal and writes no audit row — the finalizer skips it
		// (deskkit/helprequest.go).
		if deskkit.IsHelpRequest(perr) {
			return deskkit.ErrHelpRequested
		}
		return deskkit.Refused("refused: bad flags: " + perr.Error())
	}
	defer func() { deskkit.MaybeExplain(os.Stderr, *explain, err) }()
	if fs.NArg() != 0 {
		return deskkit.Refused("refused: unexpected extra arguments after <owner/repo> <pr>")
	}
	if strings.TrimSpace(*bodyFile) == "" {
		return deskkit.Refused("refused: --body-file is required (no stdin/inline body)")
	}
	if verr := applyOverride(); verr != nil {
		return verr
	}
	kind, kerr := replyKind(*kindFlag)
	if kerr != nil {
		return kerr
	}
	// --dry-run used to refuse outright without --workpad, so the plain reply path had no
	// rehearsal at all. It is now widened: on the plain path it runs every check a real
	// reply runs — including the forge reads (GetPullRequest, the write-budget gate) — and stops
	// immediately before PostComment, exactly as --workpad's own dry-run already stops
	// before its write. It is NOT an offline check (unlike deskpr --check): it is a
	// rehearsal of the real call, so a network hiccup a real reply would hit, this hits too.

	pr, prErr := strconv.Atoi(prArg)
	if prErr != nil || pr <= 0 {
		return deskkit.Refused("refused: PR must be a positive integer, got " + prArg)
	}
	ac.pr = &pr

	if !deskkit.IsAllowedRepo(repo) {
		return deskkit.Refused("refused: " + repo + " is not in the desk-tools repo set")
	}
	ac.repo = repo

	// Body: file only, 16 KiB cap, then the ONE outbound-write check (desktools-v2/10) on
	// this target, before any preflight, mint or network: the credential arms and the
	// impersonation guard, personal data and — on a target not stated private — the
	// self-containment scan and the withheld register. A refusal advertises the audited
	// --force-scan-override (#585) where the ruling allows one, and an override taken here
	// writes its row BEFORE the post. The checking Forge re-runs the check at the write.
	body, berr := readBody(*bodyFile)
	if berr != nil {
		return berr
	}
	if serr := deskkit.OutboundCheck(deskkit.OutboundWrite{Repo: repo, Kind: deskkit.OutboundKindComment, NumberHint: pr,
		Fields: []deskkit.OutboundField{{Name: "body", Text: string(body)}}}); serr != nil {
		return serr
	}
	ac.bodyDigest = deskkit.Sha256Hex(body)

	// #1195: a body over the forge's comment limit, or carrying the workpad marker more
	// than once (a body that re-embedded its predecessor), is refused on BOTH paths before
	// any preflight/mint/gate work — the plain path here, the workpad path again inside
	// cmdWorkpadUpsert for callers that enter it with a body already in hand.
	if cerr := checkCommentBody(body); cerr != nil {
		return cerr
	}

	// A worker reply MAY carry a typed persistent finding block referencing a finding's fix
	// or counter-evidence (additive — a legacy reply carries none and this is a no-op).
	// Validate it for the WORKER role before any preflight/mint/network: a worker may move a
	// finding to fixed-awaiting-review or disputed, but it CANNOT author a reviewer's
	// resolution of a blocking finding, nor hand-assert the arbitration cap — those refuse
	// here, with zero side effects, the same as every other cheap body check above.
	if verr := deskkit.ValidateReviewFindingBlock(body, deskkit.RoleWorker); verr != nil {
		return verr
	}

	// --workpad posts/edits ONE marked comment; a body without the marker is a caller
	// error (the body was meant for `deskreply <owner/repo> <pr> --body-file F`, the plain
	// reply path) and is refused BEFORE any preflight/mint/gate work runs, exactly like
	// every other cheap body check above it.
	if *workpad && !deskkit.HasWorkpadMarker(string(body)) {
		return deskkit.SchemaRefusal("deskreply", "--dry-run", "refused: --workpad body does not carry the exact-match workpad marker "+
			"line ("+deskkit.WorkpadMarker+") — copy the template in `deskreply --help` (WORKPAD BODY) before posting.")
	}

	// This must be the worker's OWN PR. Establish the worktree facts, then
	// confirm the positional repo is this worktree's origin — a worker replies on the PR
	// that lives in its own origin; replying elsewhere is the desk's job via deskpost.
	dir, gerr := getwd()
	if gerr != nil {
		return deskkit.Unverifiable("cannot resolve working directory", gerr)
	}
	facts, perr := preflight(dir)
	if perr != nil {
		return perr
	}
	if facts.repo != repo {
		return deskkit.Refused(fmt.Sprintf(
			"refused: %s is not this worktree's origin (%s) — deskreply only replies on your own PR",
			repo, facts.repo))
	}

	// Mint/rewrite the role App installation token, scoped to THIS repo (facts.repo,
	// already verified above to equal the caller-given repo), so every subsequent forge
	// call (view PR state and post comment) authenticates as the App
	// installation that actually has access to it (#562: omitting --repo let desktoken
	// fall back to its example-org default, minting a token for the wrong installation
	// whenever deskreply ran against a medici-finance/* repo).
	role, roleErr := startingRole()
	if roleErr != nil {
		return roleErr
	}
	if merr := mintReplyToken(facts.repo, role); merr != nil {
		return deskkit.Unverifiable("cannot mint "+role+" token for deskreply", merr)
	}

	// WHICH FORGE serves this repo is the resolver's answer, taken once and used for every
	// read and the write below. It is resolved AFTER the mint (the resolver is handed the
	// token this tool already holds) and BEFORE the first forge call, so no read and no
	// write can happen on an ambient credential.
	fg, fr, ferr := forgeForFn(repo, role)
	if ferr != nil {
		return ferr
	}

	// Public-repo gate: refuse an outward write unless the repo is authorized
	// (private, or a listed allowed-repos entry whose :public or :internal tag is at least
	// as exposed as the live visibility — see deskkit.PublicRepoGate).
	// The gate's visibility read goes through the SAME forge backend already resolved
	// above (fg) — never a second, hardcoded GitHub-only client (assay#1054): a
	// GitLab-resolved repo must have its visibility answered by GitLab's own API, not
	// GitHub's, and fg is already whichever backend the resolver picked.
	// The change is asked for at the same time and judged after the gate, as before.
	reads := deskkit.NewReadAhead(fg)
	defer reads.Stop()
	fg = reads.Forge()
	readChange := deskkit.Ahead(reads, func() (*deskkit.PullRequest, error) { return reads.Forge().GetPullRequest(fr, pr) })
	owner, name := splitOwnerRepo(repo)
	fetcher := reads.Visibility(fr)
	if gerr := publicRepoGateFn(fetcher, owner, name); gerr != nil {
		return gerr
	}

	// Establish the head repository before comparing branch names or commit IDs.
	// Both can be identical across repositories.
	view, verr := readChange()
	if verr != nil {
		return deskkit.Unverifiable("cannot read PR state — refuse rather than guess", verr)
	}
	if view == nil || view.State == "" || view.HeadRef == "" {
		return deskkit.Unverifiable(fmt.Sprintf("the forge reported PR #%d without a state or head branch", pr), nil)
	}
	if view.URL != "" {
		ac.detail = view.URL
	}
	switch view.CrossRepo {
	case deskkit.CrossRepoSame:
	case deskkit.CrossRepoFork:
		return deskkit.Refused(fmt.Sprintf("refused: PR #%d has a head in another repository", pr))
	default:
		return deskkit.Unverifiable(fmt.Sprintf("cannot confirm the head repository of PR #%d", pr), nil)
	}
	// The own-PR guard is the ONE shared deskkit.CheckOwnPR (#1901): the PR must be OPEN, and
	// this checkout is its own when its branch IS the PR's head branch OR its HEAD commit IS
	// the PR's head commit (exactly — a descendant with unpushed commits is refused). The
	// second rule is what lets a rework worker on a neutral branch, whose PR head branch git
	// will not let it check out, reply from the head commit it pushed.
	if _, oerr := deskkit.CheckOwnPR("deskreply",
		deskkit.OwnPRLocal{Branch: facts.branch, Head: facts.head},
		deskkit.OwnPRRemote{Number: pr, State: view.State, HeadRef: view.HeadRef, HeadOid: view.HeadSHA},
	); oerr != nil {
		return oerr
	}
	ac.head = view.HeadSHA

	// The PR's author settles which App speaks. A verifier window on a PR the verifier App
	// did not open drops to the worker here, before any write.
	postAs, roleErr := replyRole(role, view.Author.Login, pr)
	if roleErr != nil {
		return roleErr
	}
	if postAs != role {
		if merr := mintReplyToken(facts.repo, postAs); merr != nil {
			return deskkit.Unverifiable("cannot mint "+postAs+" token for deskreply", merr)
		}
		if fg, fr, ferr = forgeForFn(repo, postAs); ferr != nil {
			return ferr
		}
	}

	// --workpad replaces everything below this point with the find-or-create upsert
	// decision (workpad.go): it has its own write-budget check and its own post/edit call,
	// and it never falls through to the plain-reply idempotency/post logic.
	if *workpad {
		return cmdWorkpadUpsert(ac, fg, fr, postAs, dir, repo, pr, kind, body, *dryRun)
	}

	// idempotency, key (repo, pr, headSHA, bodyDigest): this exact reply body already
	// posted at this PR head → noop, no `gh pr comment`. SelectEntries fails CLOSED on a
	// corrupt audit file (exit 6) BEFORE the dedup decision, so corruption can never
	// masquerade as "already done" and skip a needed post.
	entries, lerr := deskkit.SelectEntries(deskkit.OnPR(repo, pr))
	if lerr != nil {
		return lerr // already an Unverifiable *DeskError (exit 6)
	}
	if alreadyReplied(entries, repo, pr, ac.head, ac.bodyDigest) {
		ac.successResult = deskkit.ResultNoop
		ac.detail = fmt.Sprintf("identical reply already posted at head %s%s", shortSHA(ac.head), urlSuffix(view.URL))
		fmt.Printf("noop: identical reply already posted on PR #%d at %s\n", pr, shortSHA(ac.head))
		return nil
	}

	// Outward-write rate limit — counts ALL deskreply attempts in the last
	// rolling hour, checked immediately before the post.
	if werr := deskkit.AllowWrite("deskreply", repo, pr); werr != nil {
		return werr
	}

	// --dry-run (plain path): every check above already ran — the secret scan, the
	// self-containment scan, the own-PR/open/head-branch verification (a real forge
	// read), the idempotency check, and the write-budget gate just above. Stop here,
	// immediately before the one mutating call, exactly where --workpad's own dry-run
	// stops before its write.
	if *dryRun {
		obo, oerr := deskkit.OnBehalfOfLine("", repo)
		if oerr != nil {
			return oerr
		}
		ac.successResult = deskkit.ResultDryRun
		ac.detail = fmt.Sprintf("dry-run: would post on PR #%d%s — trailer: %s", pr, urlSuffix(view.URL), obo)
		fmt.Printf("DRY-RUN: would post on PR #%d (trailer: %s)\n", pr, obo)
		return nil
	}

	// On-behalf-of trailer (multi-principal/01), appended to the POSTED body only — the
	// idempotency key (ac.bodyDigest) above stays keyed on the caller-supplied body, so an
	// identical retry from a different session still dedupes. Resolved this late
	// (immediately before the one mutating call) so every check above it — including the
	// write-budget gate — still runs on a body-shape refusal before this one is reached.
	postBody, oerr := deskkit.AppendOnBehalfOf(body, "", repo)
	if oerr != nil {
		return oerr
	}

	// The post. PostComment is the ONLY mutating forge operation deskreply can reach: the
	// resolved backend exposes review, ready-flip and create as separate operations this
	// tool never calls, and there is no generic request method on the seam to reach them
	// through. The body travels as a value, not as a file path in an argv, so there is no
	// longer a temp file to stage or a flag position for anything to be injected into.
	ref, cErr := postReply(fg, fr, pr, kind, string(postBody))
	if cErr != nil {
		return deskkit.Unverifiable("posting the reply comment failed", cErr)
	}
	if ref != nil && ref.URL != "" {
		ac.detail = "commented " + ref.URL
		fmt.Println(ref.URL)
	} else {
		ac.detail = "commented on PR #" + strconv.Itoa(pr)
		fmt.Printf("commented on PR #%d\n", pr)
	}
	return nil
}

// alreadyReplied is the pure predicate over entries already loaded (and verified) by
// deskkit.LoadEntries. It reports whether an identical reply body was already posted on
// this PR at this head — matching the full (repo, pr, headSHA, bodyDigest) key with a
// terminal result of ok/noop. A prior REFUSAL never counts (a refusal followed by a state
// change is a legitimate retry).
func alreadyReplied(entries []deskkit.Entry, repo string, pr int, head, digest string) bool {
	for i := range entries {
		e := &entries[i]
		if e.Repo == repo &&
			e.Verb == "reply" &&
			e.PR != nil && *e.PR == pr &&
			e.HeadSHA != nil && *e.HeadSHA == head &&
			e.BodyDigest == digest &&
			(e.Result == deskkit.ResultOK || e.Result == deskkit.ResultNoop) {
			return true
		}
	}
	return false
}

// preflight verifies the worktree is a git checkout, records its branch and HEAD commit, and
// resolves its origin repo (owner/name). A detached HEAD is recorded as branch "" rather than
// refused here (#1901): the own-PR guard admits it only when HEAD is exactly the PR's head
// commit. An unresolvable HEAD or an unreadable origin is unverifiable (exit 6); an origin
// outside the deskkit set is refused (exit 5).
func preflight(dir string) (*gitFacts, error) {
	gitRepo, gerr := gitcore.Open(dir)
	if gerr != nil || !gitRepo.InsideWorkTree() {
		return nil, deskkit.Unverifiable("not inside a git worktree", gerr)
	}
	branch, err := gitRepo.AbbrevRefHEAD()
	if err != nil {
		return nil, deskkit.Unverifiable("cannot resolve current branch", err)
	}
	if branch == "HEAD" {
		branch = ""
	}
	headHash, herr := gitRepo.Resolve("HEAD")
	if herr != nil {
		return nil, deskkit.Unverifiable("cannot resolve HEAD commit", herr)
	}
	originURL, oerr := deskkit.SlugRemoteURL(gitRepo, "origin")
	if errors.Is(oerr, gitcore.ErrRemoteScopeUnmerged) {
		return nil, deskkit.Unverifiable("origin could be changed by worktree-scope or include config", oerr)
	}
	if oerr != nil {
		return nil, deskkit.Unverifiable("cannot read remote.origin.url", oerr)
	}
	repo, rerr := parseRepo(originURL)
	if rerr != nil {
		return nil, deskkit.Unverifiable("cannot parse origin repo", rerr)
	}
	if !deskkit.IsAllowedRepo(repo) {
		return nil, deskkit.Refused("refused: origin " + repo + " is not in the desk-tools repo set")
	}
	return &gitFacts{dir: dir, branch: branch, head: headHash.String(), repo: repo}, nil
}

// parseRepo extracts owner/name from a git remote URL in every shape git accepts, plus the
// rewritten/hybrid forms an `insteadOf` config or a bad URL-composition bakes onto an ssh
// host-alias remote (issue 1470). It is a thin wrapper over the single shared parser in
// deskkit, so the ssh-alias/hybrid handling lives in exactly one place across deskwt,
// deskpr, deskreply and preflight and the class cannot recur from a drifted copy.
func parseRepo(raw string) (string, error) {
	return deskkit.RemoteRepoSlug(raw)
}

// readBody reads the --body-file, refusing one over the cap. The size is decided from the
// file's metadata BEFORE a byte of it is read: the cap used to be checked on the bytes after
// os.ReadFile had already loaded them, which for the 115 GB workpad body #1195 found meant
// reading 115 GB to refuse it. The post-read check stays for a file that grows between
// the two calls.
func readBody(bodyFile string) ([]byte, error) {
	if err := deskkit.CheckClaimScratchFile("--body-file", bodyFile); err != nil {
		return nil, err
	}
	st, err := os.Stat(bodyFile)
	if err != nil {
		return nil, deskkit.Unverifiable("cannot read --body-file", err)
	}
	if st.Size() > maxBodyBytes {
		return nil, deskkit.Refused(oversizedBodyMessage(st.Size()))
	}
	b, err := os.ReadFile(bodyFile)
	if err != nil {
		return nil, deskkit.Unverifiable("cannot read --body-file", err)
	}
	if len(b) > maxBodyBytes {
		return nil, deskkit.Refused(oversizedBodyMessage(int64(len(b))))
	}
	return b, nil
}

func oversizedBodyMessage(size int64) string {
	return fmt.Sprintf("refused: body is %d bytes, over deskreply's %d-byte cap (the forge itself caps a comment "+
		"at %d characters) — write the body file fresh each time (`>`), never by appending the previous "+
		"workpad to it (`>>`)", size, maxBodyBytes, maxCommentChars)
}

func urlSuffix(url string) string {
	if url == "" {
		return ""
	}
	return " (" + url + ")"
}

func shortSHA(sha string) string {
	if len(sha) > 8 {
		return sha[:8]
	}
	return sha
}

// splitOwnerRepo splits "owner/name" into its components.
func splitOwnerRepo(repo string) (owner, name string) {
	parts := strings.SplitN(repo, "/", 2)
	if len(parts) != 2 {
		return "", ""
	}
	return parts[0], parts[1]
}
