// Command deskpost posts the reviewer App's verdict, plain comments, and the
// draft→ready flip AS the configured reviewer App — the unforgeable
// review-gate identity. It centralises the App-token mint and encodes the review-
// gate policy in code:
//
//   - reviews are posted BY THE APP so a PR author cannot self-approve;
//   - the TRUST GATE (deskkit/trust.go) refuses every verb (exit 5, audited) on a PR
//     authored outside the trusted desk identities unless the blessing authority's comment blesses it;
//   - a review must be head-pinned (--head, the FULL SHA — an abbreviated one is a
//     form error, not a head mismatch: see headFormError) — a verdict never lands on
//     unreviewed code;
//   - the ready flip happens ONLY when the App has APPROVED at the CURRENT head, CI is
//     green, (for risk-classed PRs) a Security-Review: pass verdict exists at head, the
//     desk-decided condition deskflip enforces holds (deskkit.DeskDecidedRefusal, #1694),
//     and no `Hold-until: #N` line in the description is unlifted (deskkit.HoldUntilGate);
//   - the security verdict is its own verb and its own REVIEW (`security-review`), because
//     the flip gate reads reviews and never comments — a comment-shaped pass is invisible
//     to it (#513 / #438);
//   - ready = "ready for HUMAN review"; merge is always the owner's.
//
// `finish` (finish.go) posts no fourth kind of comment or review: it runs one of the two
// verdict verbs and reads the verdict back. It does make one write the other verbs do not —
// it releases the review-dispatch claim named by --claim, which must be this change's claim
// for the lane whose verdict it just posted — and it writes a second audit line for that
// release. It checks the holder and the checkout's dispatch ref before releasing.
//
// The tool has NO other verbs — no merge, close, un-ready, edit, or label. `ready`'s
// post-flip backstop is the one un-ready, and it is never a verb of its own (ruling:
// https://github.com/medici-finance/assay/issues/6242#issuecomment-6812384155).
// Every invocation runs the deskkit kill switch first, audits exactly one line (`finish`:
// one for the post step and, when it reaches the release, one for the release),
// and fails closed on anything it cannot positively verify.
package main

import (
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// perfVerbs is deskpost's registered first-argument set for the opt-in local perf record
// (deskkit.PerfRun): args[0] is recorded only when it is one of these, and as
// "other" otherwise, so no argv text can reach the record.
var perfVerbs = []string{"review", "security-review", "comment", "ready", "finish", "--version", "--help"}

func main() {
	// The roster class is an EXPLICIT declaration, never the zero value by accident
	// (an earlier correctness review found SetToolClass had no caller anywhere
	// in the tree, so every tool was ClassWrite only because nothing ever set it).
	// This tool ACTS on the roster, so ciEligible=false: config-home file only, never
	// the environment, in CI as well as locally.
	deskkit.SetToolClass(deskkit.ClassForTool(false))
	// Every run echoes the EFFECTIVE trust/authority
	// configuration to stderr before it does anything. The roster, the allowed-repo
	// set and the risk-path additions live in repository settings or a config-home
	// file, not in a diff — so the RUN is the only place a change to them becomes
	// visible, and a NARROWING has to be as visible as a widening. Logins and paths
	// only; never a token or a credential path.
	//
	// A help screen is not a run: it prints no configured value (medici-finance/assay#3754).
	// deskpost OPTS IN with isHelpRequest, the SAME predicate run() answers with its usage
	// screen before Guard, so the two cannot disagree about which invocation is help.
	if isHelpRequest(os.Args[1:]) {
		deskkit.EchoConfigHelpNotice(os.Stderr)
	} else {
		deskkit.EchoEffectiveConfig(os.Stderr)
	}
	if !deskkit.CheckVerbActivation(os.Stderr) {
		os.Exit(deskkit.ExitUnverifiable)
	}
	os.Exit(deskkit.PerfRun("deskpost", perfVerbs, os.Args[1:], run))
}

func run(argv []string) int {
	deskkit.WarnIfUnpinned(stderr)

	if len(argv) == 0 {
		usage()
		return 2
	}

	switch argv[0] {
	case "version", "--version", "-v":
		s, b := deskkit.Version()
		fmt.Fprintf(stdout, "deskpost sourceSHA=%s builtAt=%s releaseTag=%s\n", s, b, deskkit.ReleaseTagOrDev())
		return 0
	}

	if isHelpRequest(argv) {
		usage()
		return 0
	}

	// Kill switch FIRST — before parsing args or touching the network. A disabled
	// suite exits 3 after Guard audits result=disabled.
	if err := deskkit.Guard(); err != nil {
		fmt.Fprintln(stderr, "deskpost: "+err.Error())
		return deskkit.ExitCodeOf(err)
	}

	// Outward verbs present a LOOP IDENTITY. The kill switch's per-loop halt is
	// `STOP.<loop>`, matched against $DESK_LOOP; with the variable unset nothing matches,
	// so a stop flag a human is holding never fires and this verb keeps writing while the
	// operator believes it has been halted. The boot verb has checked this since it was
	// written — an outward verb run OUTSIDE a booted window did not, which is the gap.
	if err := deskkit.RequireLoopIdentity("deskpost"); err != nil {
		fmt.Fprintln(stderr, "deskpost: "+err.Error())
		return deskkit.ExitCodeOf(err)
	}

	switch argv[0] {
	case "review":
		return cmdReview(argv)
	case "security-review":
		return cmdSecurityReview(argv)
	case "comment":
		return cmdComment(argv)
	case "ready":
		return cmdReady(argv)
	case "finish":
		return cmdFinish(argv)
	default:
		fmt.Fprintln(stderr, "deskpost: unknown subcommand "+argv[0])
		usage()
		return 2
	}
}

// isHelpRequest reports whether argv is one of the help shapes deskpost answers with its usage
// screen BEFORE Guard: a leading `help`, `-h` or `--help` (any arguments after it), and TIER ONE
// of the help retrofit (deskkit/helprequest.go) — `deskpost <verb> --help`, plus the same form one
// level down for `finish <lane> --help`. HelpOnly matches only the unambiguous single-token
// shape, so a `--help` that is another flag's VALUE cannot be mistaken for one; every wider
// spelling falls through to the verb's own parse, which hands flag.ErrHelp to parseFailCode
// (tier two): usage on stderr, exit 0, no audit row.
//
// main() asks the same question to choose the config echo, so a help screen prints no
// configured value (medici-finance/assay#3754).
func isHelpRequest(argv []string) bool {
	return deskkit.UsageHelp(argv) || (len(argv) > 0 && argv[0] == "finish" && deskkit.HelpOnly(argv[1:]))
}

func cmdReview(argv []string) int {
	a, code, ok := parseVerdictArgs("review", "approve|request-changes", argv)
	if !ok {
		return code
	}
	code = runReview(a.owner, a.name, a.pr, a.verdict, a.head, a.body, argv, a.opts)
	if code == deskkit.ExitRateLimited {
		fmt.Fprint(stderr, fallbackRecipe(a.owner, a.name, a.pr, a.verdict, a.head, a.bodyFile))
	}
	return code
}

// cmdSecurityReview parses the security verdict verb (#513 /
// #438). Identical argument shape to `review` — the DIFFERENCE is entirely in what gets
// submitted (runSecurityReview), which is why the parsing is shared rather than copied.
//
// The exit-4 fallback recipe is deliberately NOT printed here. The recipe tells the caller
// to re-post through a raw `gh pr review --approve|--request-changes`, and neither is this
// verb's shape: a clean pass is a COMMENT-event review, so `--approve` would land the very
// artifact this fix exists to stop the desk from having to post. The correct move on exit 4
// is `--wait`, which the general rate-limit message already names.
func cmdSecurityReview(argv []string) int {
	a, code, ok := parseVerdictArgs("security-review", "pass|fail", argv)
	if !ok {
		return code
	}
	return runSecurityReview(a.owner, a.name, a.pr, a.verdict, a.head, a.body, argv, a.opts)
}

// verdictArgs is one parsed invocation of a verdict verb.
type verdictArgs struct {
	owner, name string
	pr          int
	verdict     string
	head        string
	bodyFile    string
	body        []byte
	opts        postOpts
}

// parseVerdictArgs parses the argument shape both verdict verbs share:
//
//	deskpost <verb> <owner/repo> <pr> --verdict <values> --head <full-40-or-64-char-sha> --body-file F
//
// It returns ok=false with the exit code to use. --head is REQUIRED and must be the FULL
// 40- (or 64-) char SHA on both verbs — an abbreviated one is a form error, not a head mismatch
// (#214): the two call for opposite responses, and a verdict that lands on a commit the
// reviewer did not read is the failure the flag exists to prevent (#197).
//
// extra registers further flags on the same FlagSet (`finish` adds --claim), so a verb that
// wraps a verdict verb parses its arguments HERE rather than in a second copy.
func parseVerdictArgs(verb, verdictValues string, argv []string, extra ...func(*flag.FlagSet)) (verdictArgs, int, bool) {
	var a verdictArgs
	rest := argv[1:]
	if len(rest) < 2 {
		fmt.Fprintf(stderr, "usage: deskpost %s <owner/repo> <pr> --verdict %s --head <full-40-or-64-char-sha> --body-file F\n",
			verb, verdictValues)
		return a, 2, false
	}
	owner, name, ok := splitRepo(rest[0])
	if !ok {
		fmt.Fprintln(stderr, "deskpost: repo must be owner/name, got "+rest[0])
		return a, 2, false
	}
	pr, ok := parsePR(rest[1])
	if !ok {
		fmt.Fprintln(stderr, "deskpost: pr must be a positive integer, got "+rest[1])
		return a, 2, false
	}
	fs := flag.NewFlagSet(verb, flag.ContinueOnError)
	fs.SetOutput(stderr)
	verdict := fs.String("verdict", "", verdictValues)
	head := fs.String("head", "", "the reviewed head SHA — FULL 40- (or 64-) char lowercase hex, not abbreviated (required)")
	bodyFile := fs.String("body-file", "", "path to the review body file (required)")
	raw := addPostFlags(fs)
	for _, add := range extra {
		add(fs)
	}
	if err := fs.Parse(rest[2:]); err != nil {
		return a, parseFailCode(err), false
	}
	opts, ok := raw.resolve()
	if !ok {
		return a, 2, false
	}
	if *verdict == "" || *head == "" || *bodyFile == "" {
		fmt.Fprintf(stderr, "deskpost %s: --verdict, --head and --body-file are all required\n", verb)
		return a, 2, false
	}
	if !isFullSHA(*head) {
		fmt.Fprintf(stderr, "deskpost %s: %s\n", verb, headFormError(*head))
		return a, 2, false
	}
	body, err := os.ReadFile(*bodyFile)
	if err != nil {
		fmt.Fprintf(stderr, "deskpost %s: cannot read --body-file: %s\n", verb, err.Error())
		return a, 2, false
	}
	// The on-behalf-of trailer (multi-principal/01) is appended by the writer
	// (runReview/runSecurityReview), NOT here: idempotency/dedup keys on the body the
	// CALLER supplied, so two sessions posting the same semantic verdict still dedupe —
	// the trailer must not make an identical retry look like a new write.
	return verdictArgs{owner: owner, name: name, pr: pr, verdict: *verdict, head: *head,
		bodyFile: *bodyFile, body: body, opts: opts}, 0, true
}

// fallbackRecipe is printed when a review is rate-limited (exit 4) — the one exit whose
// documented remedy is "run the raw command manually".
//
// WHY THE TOOL EMITS IT (#197). `deskpost review --head` exists so a verdict
// cannot be misattributed to a commit it did not assess. The sanctioned fallback,
// `gh pr review`, has NO head-pinning flag: it attaches to whatever the head is AT POST
// TIME. Observed once — exit 4, re-posted via the install token, and a
// CHANGES_REQUESTED written against an earlier commit landed on a later one that had
// already fixed two of its three findings. Both exit 0; nothing in the output signals it.
// A stale CHANGES_REQUESTED blocks a flip on closed findings; a stale APPROVED certifies
// a commit nobody reviewed.
//
// Under a saturated budget the fallback is the COMMON path, not the rare one, so the
// protection is off more often than on. The head assertion below is what puts it back,
// and it belongs in the tool's own output rather than only in skill prose: the skill lives
// in another repo, and an agent that hits exit 4 reads stderr, not the skill.
func fallbackRecipe(owner, name string, pr int, verdict, head, bodyFile string) string {
	return fmt.Sprintf(`
deskpost review: RATE-LIMITED — the verdict was NOT posted.

If you fall back to the raw command, note that `+"`gh pr review`"+` has NO head-pinning flag
(#197): it attaches to whatever the head is at post time, so a verdict formed
against %s can silently land on a commit nobody reviewed. Re-assert the head and ABORT on
mismatch — do not post a stale verdict:

  cur=$(gh api repos/%s/%s/pulls/%d --jq .head.sha)
  [ "$cur" = "%s" ] || { echo "HEAD MOVED ($cur) — re-review at the new head; DO NOT post"; exit 1; }
  GH_TOKEN=... gh pr review %d -R %s/%s --%s --body-file %s

Preferred: sleep the stated retry-after and attempt ONCE more through deskpost, which
pins the head itself.
`, short(head), owner, name, pr, head, pr, owner, name, verdict, bodyFile)
}

// parseFailCode maps a verb's flag-parse error to the exit code to use. A help request
// (`deskpost <verb> <owner/repo> <n> --help`, any spelling — TIER TWO, deskkit/helprequest.go)
// is a successful read: it prints the verb screen and returns ExitOK, where every other
// parse error is a usage error (exit 2). No verb has written an audit row by the time it
// parses, so a help request leaves the ledger as it found it.
func parseFailCode(err error) int {
	if deskkit.IsHelpRequest(err) {
		usage()
		return deskkit.ExitOK
	}
	return 2
}

// postFlagVals holds the raw --dry-run / --wait / --explain values until fs.Parse has run.
type postFlagVals struct {
	dryRun  *bool
	wait    *string
	explain *bool
	// applyOverride validates --force-scan-override and records the outbound-write check's
	// context for this verb (deskkit.RegisterOutboundOverride).
	applyOverride func() error
}

// addPostFlags registers the cross-verb modifiers on a verb's FlagSet. They are registered
// identically on every mutating verb so a caller never has to remember which verb accepts
// which — an unknown flag is a usage error (exit 2), not a silent ignore.
func addPostFlags(fs *flag.FlagSet) postFlagVals {
	apply, _ := deskkit.RegisterOutboundOverride(fs, "deskpost", fs.Name())
	return postFlagVals{
		applyOverride: apply,
		dryRun: fs.Bool("dry-run", false,
			"run every check and STOP before the write; exit 0, audited dryrun, charges neither meter"),
		wait: fs.String("wait", "",
			"on a rate-limit refusal (exit 4), wait up to this long in-tool for the budget to free (e.g. 20m) "+
				"instead of returning exit 4; default: do not wait"),
		explain: fs.Bool("explain", false,
			"on a secret-scan refusal, also print a scan-explain line naming the rule id and line number (never the offending span)"),
	}
}

// maxWait bounds --wait. The budget window is a ROLLING HOUR, so the longest legitimate
// wait is "just over an hour" — the case where the budget was spent in one burst and the
// oldest charged entry has an almost-full hour left in the window (deskkit reports
// retry-after 3601s for exactly that). 90m leaves headroom for that worst case while still
// refusing a wait that cannot be about this limiter: a tool that can block a session for a
// day is worse than the refusal it is avoiding.
const maxWait = 90 * time.Minute

func (v postFlagVals) resolve() (postOpts, bool) {
	var o postOpts
	if err := v.applyOverride(); err != nil {
		fmt.Fprintln(stderr, "deskpost: "+err.Error())
		return o, false
	}
	o.dryRun = *v.dryRun
	o.explain = *v.explain
	if *v.wait != "" {
		d, err := time.ParseDuration(*v.wait)
		if err != nil {
			fmt.Fprintf(stderr, "deskpost: --wait %q is not a duration (e.g. 90s, 20m): %v\n", *v.wait, err)
			return o, false
		}
		if d < 0 || d > maxWait {
			fmt.Fprintf(stderr, "deskpost: --wait %s is out of range — it must be between 0 and %s "+
				"(the write budget is a ROLLING HOUR, so a longer wait is not waiting for this limiter)\n", d, maxWait)
			return o, false
		}
		o.wait = d
	}
	if o.dryRun && o.wait > 0 {
		// A rehearsal that blocks for twenty minutes is not a rehearsal. Refusing the
		// combination is clearer than silently ignoring one of the two flags.
		fmt.Fprintln(stderr, "deskpost: --dry-run and --wait are mutually exclusive — a dry run makes no "+
			"write, so there is nothing to wait for the budget to permit")
		return o, false
	}
	return o, true
}

// cmdComment takes a bare <number>, which may name EITHER a pull request or an issue.
// GitHub numbers both from one per-repo sequence (#296), so the kind there is resolved
// against the API before anything is posted (resolveTarget) with no caller-declared kind
// needed — a second source of truth that could disagree with the one-sequence remote would
// only add a way to be wrong.
//
// GitLab numbers issues and merge requests in SEPARATE sequences, so `#4` and `!4` routinely
// both exist, and resolveTarget's automatic ordering (PR/MR read first) silently lands on
// whichever one resolves first — with no error to notice the other was meant instead (#1091).
// --kind (issue|mr) is the caller-declared override for exactly that case: given, it forces
// the typed read AND write for the stated kind (resolveTargetKind, deskkit.Forge's
// GetIssueTyped/PostCommentTyped) instead of the ambiguous bare-number resolution. Omitted
// (the default), behaviour is unchanged: automatic resolution, as before this flag existed.
func cmdComment(argv []string) int {
	rest := argv[1:]
	if len(rest) < 2 {
		fmt.Fprintln(stderr, "usage: deskpost comment <owner/repo> <number> --body-file F   (<number> = a PR or an issue)")
		return 2
	}
	owner, name, ok := splitRepo(rest[0])
	if !ok {
		fmt.Fprintln(stderr, "deskpost: repo must be owner/name, got "+rest[0])
		return 2
	}
	pr, ok := parsePR(rest[1])
	if !ok {
		fmt.Fprintln(stderr, "deskpost: number must be a positive integer, got "+rest[1])
		return 2
	}
	fs := flag.NewFlagSet("comment", flag.ContinueOnError)
	fs.SetOutput(stderr)
	bodyFile := fs.String("body-file", "", "path to the comment body file (required)")
	// --head is OPTIONAL here and REQUIRED on the verdict verbs, and the asymmetry is not
	// laziness: `comment` also targets ISSUES, which have no head at all (#296), and most
	// desk comments are not written against a specific commit.
	//
	// When it IS given, it is enforced exactly as `review --head` is (#513,
	// second defect). Without it the tool stamps whichever head is live at POST time into
	// the audit ledger and the idempotency key — on one review the reviewer examined
	// one commit and the recorded head was a later one, because a merge landed mid-review. That
	// one was a clean keep-current merge so the body's conclusions still held, but the tool
	// guaranteed nothing: it would have stamped the new head identically had the push been
	// real work, and a head-pinned claim recorded against a commit nobody read is the same
	// defect #197 closed on the review path.
	head := fs.String("head", "", "assert the PR head the comment was written against — FULL 40- (or 64-) char "+
		"lowercase hex; refuses if the head has moved (optional; not valid on an issue)")
	// --kind forces the object kind instead of the automatic resolution above (#1091). It
	// matters on GitLab, whose issues and merge requests are numbered in separate
	// sequences — #4 and !4 can both exist — so a bare number can silently resolve to the
	// wrong one. Left empty (the default), nothing changes: resolveTarget runs exactly as
	// it always has.
	kindFlag := fs.String("kind", "", "force the object kind for <number>: issue or mr (pr is "+
		"accepted as an alias of mr) — matters when GitLab's separate issue/MR sequences both "+
		"have a match at this number; default resolves automatically")
	raw := addPostFlags(fs)
	if err := fs.Parse(rest[2:]); err != nil {
		return parseFailCode(err)
	}
	opts, ok := raw.resolve()
	if !ok {
		return 2
	}
	if *bodyFile == "" {
		fmt.Fprintln(stderr, "deskpost comment: --body-file is required")
		return 2
	}
	if *head != "" && !isFullSHA(*head) {
		fmt.Fprintln(stderr, "deskpost comment: "+headFormError(*head))
		return 2
	}
	var forcedKind *deskkit.TargetKind
	if *kindFlag != "" {
		k, kerr := deskkit.ParseTargetKind(*kindFlag)
		if kerr != nil {
			// deskkit.ParseTargetKind's own message already names the accepted set; this
			// is a plain flag-parse failure (exit 2), the same class as a bad --head above
			// — nothing has been read or audited yet, so there is nothing to route through
			// the audited refusal path for.
			fmt.Fprintln(stderr, "deskpost comment: --kind: "+kerr.Error())
			return 2
		}
		forcedKind = &k
	}
	body, err := os.ReadFile(*bodyFile)
	if err != nil {
		fmt.Fprintln(stderr, "deskpost comment: cannot read --body-file: "+err.Error())
		return 2
	}
	return runComment(owner, name, pr, *head, forcedKind, body, argv, opts)
}

func cmdReady(argv []string) int {
	rest := argv[1:]
	if len(rest) < 2 {
		fmt.Fprintln(stderr, "usage: deskpost ready <owner/repo> <pr>")
		return 2
	}
	owner, name, ok := splitRepo(rest[0])
	if !ok {
		fmt.Fprintln(stderr, "deskpost: repo must be owner/name, got "+rest[0])
		return 2
	}
	pr, ok := parsePR(rest[1])
	if !ok {
		fmt.Fprintln(stderr, "deskpost: pr must be a positive integer, got "+rest[1])
		return 2
	}
	fs := flag.NewFlagSet("ready", flag.ContinueOnError)
	fs.SetOutput(stderr)
	raw := addPostFlags(fs)
	if err := fs.Parse(rest[2:]); err != nil {
		return parseFailCode(err)
	}
	opts, ok := raw.resolve()
	if !ok {
		return 2
	}
	return runReady(owner, name, pr, argv, opts)
}

func splitRepo(s string) (owner, name string, ok bool) {
	parts := strings.Split(s, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", false
	}
	return parts[0], parts[1], true
}

func parsePR(s string) (int, bool) {
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 {
		return 0, false
	}
	return n, true
}

func usage() {
	fmt.Fprint(stderr, `deskpost — post the reviewer App's verdict / comment / ready-flip

usage:
  deskpost review          <owner/repo> <pr>     --verdict approve|request-changes --head <full-40-or-64-char-sha> --body-file F
  deskpost security-review <owner/repo> <pr>     --verdict pass|fail              --head <full-40-or-64-char-sha> --body-file F
  deskpost comment         <owner/repo> <number> --body-file F [--head <full-40-or-64-char-sha>] [--kind issue|mr]
  deskpost ready           <owner/repo> <pr>
  deskpost finish review|security-review <owner/repo> <pr> --verdict <…> --head <full-40-or-64-char-sha> --body-file F --claim <claim key>
  deskpost version

the two verdict verbs (a risk-classed PR needs BOTH at the same head):
  review           the CORRECTNESS verdict. Body carries 'Verdict: approve|request-changes'.
                   Submitted as APPROVE / REQUEST_CHANGES. Refuses a body carrying a
                   'Security-Review:' line — that verdict goes through security-review,
                   so a security pass can never land as APPROVED.
                   A finding about an encrypted file CITES it by path:line and
                   describes it; a quoted sops footer or envelope is refused (#2060).
  security-review  the SECURITY verdict. Body carries
                   'Security-Review: pass|fail'. A PASS is submitted as a COMMENT-event
                   review — state COMMENTED, so `+"`ready`"+`'s gate (e) can read it while the
                   board's review state is NOT flipped to APPROVED over live correctness
                   findings. A FAIL is submitted as REQUEST_CHANGES. Do NOT post a clean
                   security pass as a plain comment: `+"`ready`"+` admits on reviews, never
                   on comments, so a comment-shaped pass leaves a risk-classed PR
                   unflippable (#513 / #438).
  ready            a description line `+"`Hold-until: #<number>`"+` refuses the flip (exit 6) until that
                   pull request of the same repository has merged; a hold line that cannot be
                   read is exit 5 (hold-until, the condition deskflip and deskautolane run).
  ready            also refuses (exit 6, could-not-check) a head the post-flip check below
                   already returned to draft: a trusted comment carrying that check's hidden
                   marker for the CURRENT head, while a fresh merge-requirement read shows
                   the cause the marker records still holds (#7096). The same condition as
                   deskflip's not-reverted. It is the one read of the comment thread `+"`ready`"+`
                   makes, and it can only refuse, never admit. A comment thread or a
                   requirement read it cannot read is also exit 6. A new head clears it (#6254).

targets:
  comment        reviewer-role callers only: DESK_LOOP must resolve to reviewer.
                 Other roles refuse before minting credentials or reaching the forge.
                 Keep your own loop identity. Use deskfile attach --kind issue for issue
                 comments under your role, or deskreply for your own PR.
                 <number> may be a PULL REQUEST or an ISSUE — GitHub numbers both from one
                 per-repo sequence, so the number names exactly one object and deskpost
                 resolves which kind it is against the API before posting (no flag, no
                 guess). Both kinds get the same body checks, trust gate, budget, audit
                 line and idempotency. --head is optional and PR-only: when given, the
                 comment is refused if the head has moved since it was written.
                 --kind issue|mr forces the object kind instead of the automatic
                 resolution above (pr is accepted as an alias of mr). GitLab numbers
                 issues and merge requests in SEPARATE sequences, so #4 and !4 routinely
                 both exist; without --kind the automatic resolution can silently land on
                 the wrong one. Omitted, behaviour is unchanged.
  review, security-review, ready
                 pull requests ONLY. Given an issue number they refuse (exit 5) and name
                 `+"`comment`"+` — they never report it as unverifiable (exit 6).

after the ready flip:
  ready          reads the forge's merge state (GitHub's mergeStateStatus) with the PR's
                 draft flag, re-reading an UNKNOWN or DRAFT state, or a PR that still reads
                 as a draft, for up to 30s: ready means mergeable per the forge. GitHub
                 reports a draft as BLOCKED, so a draft read is never a revert. DIRTY on a
                 PR that is NOT a draft returns it to draft with one comment naming the
                 state and the head, and exits 5 (exit 6, nothing retried, if the return
                 to draft fails). BLOCKED is computed for the reader, so on a BLOCKED read
                 it reads the requirements every reader sees alike (no merge conflict,
                 the review decision, every required check at the head): any one unmet,
                 a read that fails, or a base-branch rule the read sees but does not
                 evaluate (conversation resolution, signed commits, a merge queue ...)
                 reverts the same way and the comment names it, its marker recording the
                 cause; all met, with no such rule, leaves it ready. When the base branch's
                 list of who may push is read and this App is not on it, that explains
                 BLOCKED: a notice says so and nothing is posted. When the list cannot be
                 read, one short comment says what has passed; when it does not stop this
                 App, the comment says that nothing explains BLOCKED. A mergeable verdict
                 of UNKNOWN is re-read within the
                 same 30s bound; still UNKNOWN then, it is could-not-check and never a
                 recorded cause (#7096).
                 CLEAN, HAS_HOOKS, UNSTABLE and BEHIND leave it ready. Anything else at 30s, a draft included, leaves it ready with a
                 could-not-check comment and notice. This is
                 the only un-ready and never a verb of its own (ruling:
                 https://github.com/medici-finance/assay/issues/6242#issuecomment-6812384155).

finishing a review (one command instead of three):
  finish         `+"`finish review …`"+` / `+"`finish security-review …`"+` take that verb's arguments plus
                 --claim <claim key> (the dispatch claim your assignment names). In order,
                 stopping at the first step that does not succeed:
                   1. post the verdict — the SAME checks, identity, budget and refusals as
                      the verb it names, with that verb's exit code;
                   2. confirm a review by the reviewer identity with this body is recorded
                      at --head (exit 6 if it cannot be read back);
                   3. release the dispatch claim (a claim already gone is not a failure)
                      and write an audit line for the release.
                 Then ONE line on stdout:
                   deskpost finish: review=<link or id> state=<STATE> head=<sha> claim=released|already-released
                 Review assignments supply --review-home <checkout> and --dispatch-ref <attempt>.
                 Finish saves the confirmed review handoff before releasing the claim. After the
                 parent acknowledges reviewer exit, deskwt retires the checkout when eligible.
                 A stop names the step and what was and was not done; nothing after the
                 failed step runs. Running the same command again does not post the verdict
                 a second time: a review by the reviewer identity with this body at --head is
                 found on the change and not re-posted, from this session or another. On a
                 forge with a merge-hold that run still checks the hold against the recorded
                 verdict before it exits 0: it re-arms the hold where the verdict requires
                 one and never releases one (README, "deskpost finish"). The
                 claim is released LAST because the post step needs it held. --claim must be
                 a review claim of this change AND of this lane — a key with a "security"
                 segment for "finish security-review", one without for "finish review" (exit
                 2 otherwise, before anything is posted). Run finish from the assigned review checkout. Its receipt must match the holder and dispatch run.
                 Older claims lacking run evidence stay held for the dispatching desk.
                 With --dry-run only step 1 is rehearsed.

modifiers (every mutating verb; both default off):
  --dry-run       run every check, then STOP before the write. Exit 0, audited 'dryrun' —
                  a result class NEITHER meter counts, so rehearsing a body until it passes
                  costs no charged attempt. It waives nothing: same checks, same order.
  --wait <dur>    on a rate-limit refusal (exit 4), wait in-tool up to <dur> (max 90m) for the
                  budget to free, instead of returning 4. Use this rather than falling back
                  to a raw 'gh pr review' — that command has NO --head flag, so a verdict
                  written against one commit lands on whatever the head is when it runs.

exit codes: 0 ok/noop/dryrun · 3 disabled · 4 rate-limited · 5 refused · 6 unverifiable · 2 usage
`)
}
