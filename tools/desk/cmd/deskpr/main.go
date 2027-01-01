// Command deskpr is the worker-side desk tool.
// It encodes ONE workflow verb — "open the draft PR for the branch I'm on" — plus its
// hot-path siblings "push a follow-up to that same open PR" and "correct that PR's own
// body/title text". create is draft-only BY CONSTRUCTION: no code path can omit --draft.
// update pushes to an EXISTING open PR on the branch — draft or ready-flipped. edit
// replaces the body (and optionally the title) of that same open PR through the gates
// create runs, and pushes nothing. No verb can emit a git --force, and there is no verb
// for close/merge/ready (ready lives in deskpost with its preconditions).
//
// Exit codes (deskkit contract): 0 success/noop, 3 disabled,
// 4 rate-limited, 5 refused, 6 unverifiable. See deskkit/exitcodes.go.
package main

import (
	"fmt"
	"os"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// version is an optional bare-`vX.Y.Z` build stamp (`-ldflags -X main.version`)
// feeding the brief-reading version gate (example-stream/06); empty on a real
// release, where the namespaced ReleaseTag stamp supplies the version.
var version string

const usage = `deskpr — push a feature branch and open (or update) its pull request.

USAGE:
  deskpr create --title T (--body-file F | --body-min B) [--base main] [--decided F]
      [--root DIR] [--explain] [--force-scan-override REASON] [--check | --check-remote]
  deskpr update [--pr N | --branch B]
      [--root DIR] [--explain] [--force-scan-override REASON] [--check]
  deskpr edit --body-file F [--title T] [--pr N] [--decided F]
      [--relink-from N --relink-to M --relink-reason TEXT]
      [--root DIR] [--explain] [--force-scan-override REASON] [--check]
  deskpr --version

Each verb's USAGE line above lists every flag that verb accepts, and no other. The three
shared by all three verbs: --root DIR is the repo root the Brief: trailer resolves against;
--force-scan-override REASON is the audited secret-scan bypass (it demands a reason and
writes an audit row); --explain adds a scan-explain line to a secret-scan refusal.

--decided F (create and edit only) declares a desk-taken REVERSIBLE default (the driver
holds merge, so such a choice needs no ruling first — it needs the PR to say so). A one-way
or human-gated call (merge, weakening a security control, identity/auth, money movement,
durable-data deletion, a release, anything leaving the repo) is never eligible: that stops
for the driver instead. F is a file of numbered items, each carrying all three fields, one
per line:
  1. decision: <what was chosen>
     alternative: <the option not taken>
     cost: <what reversing it costs the driver>
The tool writes (or, on edit, replaces in place) a "## Desk-decided" section in the PR
body and applies the "desk-decided" label together; never write either by hand. An empty
file, an unparsable one, or an item missing a field refuses (exit 5) before any PR call.
With --decided, create also refuses a body that already carries a hand-written
"## Desk-decided" heading (without --decided it does not look). A PR that only transcribes
rulings already recorded elsewhere passes no --decided and carries neither the section nor
the label. deskflip refuses the ready-flip (condition desk-decided) when the section does
not parse, when the label and the section disagree, or while the reviewer's latest verdict
in either lane at the current head carries an "Undeclared-desk-decision:" line. The remedy
for each is "deskpr edit --body-file <the PR's current body> --decided F" on the PR's own
branch (an unchanged body still applies a missing label); the last also needs a fresh
verdict at that head without the line.

--check runs every LOCAL gate the write path runs — flag validity, branch state, the
Brief:/Authors:/Issue: trailer, the secret scan, the public-repo self-containment scan, the
push-transport gate — and stops BEFORE minting a token or opening any connection: exit 0
only when every local gate passed, a failing gate returns its own refusal with its own
exit code, so --check proves local gates only; remote-dependent checks still run on the real
write path. It mints no token and opens no connection. A category it cannot decide
offline (chiefly a bare #N reference, which needs a number from the forge to compare
against) is reported as NOT CHECKED, by name, rather than passing silently — update's
--check cannot check the trailer (it lives on the EXISTING PR's forge-held body) and
edit's cannot check trailer-immutability or the self-containment scan's bare-#N hint (both
need the existing PR's body/number); each names what it skipped. create --check also
reports the public-repo authorization gate as not checked (it needs the live visibility
read) and names create --check-remote as the read-only preflight that runs it — the way
to see, before a live create, that an allowed-repos entry no longer authorizes the live
visibility (for example a project that became public while still listed :internal, which
refuses until the operator changes the entry to :public; an entry authorizes a live read
only when its tag is at least as exposed as the live visibility; :internal is the accurate
tag for an internal project, and the gate only tolerates a :public mislabel there, which
deskboard policydrift reports as drift and which over-ranks the repo as a verifier
cross-repo source, so change it to :internal; no verb rewrites the allowed-repos set).

A live create confirms the destination branch through its credentialed push endpoint,
runs the publish-identity (author/committer) check on only the commits beyond its
confirmed tip, and pins that tip during the plain push. create --check cannot confirm
it: it judges the whole range and reports that limit. The tip narrows nothing else:
the secret scan and the outbound check (here and in the pre-push hook) always judge the
whole branch diff against the default branch, commits already on the destination
included. On a target that is not known-private the outbound check also reads what each
commit of the branch adds, so taking a string out in a later commit does not clear it: push
a new branch without that commit. A commit merged in from the default branch is not read.
A string they refused on an earlier push is refused again by every later
create, --check and --check-remote, each of which needs its own audited override.
For already-published Evidence, use create --check-remote as the read-only preflight:
it explicitly contacts the session App's forge and push destination, reuses the live
source/destination proof, and stops before write budget, push or PR creation. It does
not weaken --check or exempt provider-authored commits. --check and --check-remote
are mutually exclusive. Success is an observation, not a reusable authorization:
a later create repeats every gate and requires the remote tip unchanged during push.
An existing open PR remains create's ordinary no-op (no commits would be pushed).

deskpr create is draft-only by construction: it can only open a DRAFT PR on a
non-default branch. deskpr update pushes a follow-up to an EXISTING open PR on the
branch — draft or ready-flipped. deskpr edit replaces that same open PR's body, and
optionally its title, and pushes nothing: it refuses when the branch has no OPEN PR
(which is also how a merged or closed one is refused), and it runs the trailer,
secret-scan, self-containment, rate-limit and public-repo gates create runs. edit --pr N
names the PR instead of finding it by branch (#1901, #2085). It runs from a different
feature branch, a detached HEAD, or a checkout with no commits ahead of the default branch,
because it pushes nothing; a checkout ON the default branch, or one with staged changes, is
still refused. The PR must be OPEN, and then either this checkout is the PR's own (its
branch is the PR's head branch, or its HEAD is exactly the PR's head commit), or the PR's
head branch is in this repository and its current body already carries a link trailer —
which the edit then cannot change. A fork PR or a trailer-less PR is edited only from its
own checkout.

deskpr update pushes the worktree's branch to its PR by default. update --pr N (or --branch B,
the PR's head branch name on the remote) names the PR instead, for a worktree whose local
branch name differs from the PR's head branch (git allows one worktree per branch): HEAD is
pushed to the head branch the forge reports for that PR (git push origin HEAD:<head-branch>),
and that head branch name is secret-scanned before the push. The PR must be OPEN, its head
branch must be in this repository (a fork PR, or one whose head repository the forge does
not report, is refused), and the push destination must already hold that branch at the
head commit the forge reports. The checkout is admitted by lineage: HEAD must be the PR's
current head commit or a descendant of it (a pure fast-forward; merge, never rebase), and a
PR head already contained in the default branch is refused. The default branch is never a
destination. With --pr N the publish-identity gate judges only the commits the push adds
beyond the head the forge reports, once that head is shown to be an ancestor of HEAD and
what the destination holds; --pr N --check cannot read that head, so it judges the whole
range from the default branch (--branch <head-branch> --check narrows it offline). deskreply keeps its own
checkout-must-be-the-PR's rule. There is
no ready/close/merge verb, and no verb can pass --force to git. Preconditions are
re-verified in-tool; on any state it cannot positively verify it refuses.

LINK TRAILER. Every PR body carries exactly ONE link line, and which one says what the
PR does to its work item:
  Brief: <stream>/<NN>             the PR DELIVERS that brief (implements it). Also accepted:
                                   <stream>:<NN>, <repo>:<stream>:<NN>, <cell>:<repo>:<stream>:<NN>.
  Authors: <stream>/<NN>[, ...]    the PR only AUTHORS (writes the files of) the listed briefs
                                   and delivers none of them — a briefs-authoring PR (#1339).
  Issue: #<N>                      issue-only work with no brief; the issue stays OPEN when
                                   the PR merges (related, do not close).
  Fixes: #<N>                      the RESOLVING form of Issue: — the same edge to every reader,
                                   but the line is also a GitHub closing keyword, so merging the
                                   PR into the default branch closes the issue. Closes: and
                                   Resolves: are accepted and mean the same; owner/repo#<N> names
                                   an issue in another repository. The # is required.
PR TITLE (create). A Brief: trailer prefixes the title as "<stream>/<NN>: <title>", and a
Cross-repo-brief: trailer prefixes its full value ("<alias>:<stream>/<NN>: <title>"), unless the
title already names that id as a whole token (so x/4 never matches inside x/46). Authors:,
Issue: and Fixes: PRs keep their title. --check prints the title it would use. edit --title
sets its title verbatim, with no prefix added.
Every brief named by Brief: or Authors: must resolve to docs/streams/<stream>/brief-<NN>-*.md
under --root. Brief: is read as DELIVERY by the dispatcher's phantom check, the planner and
the derived board, so an authoring PR must not carry it: create REFUSES a Brief: line when
the branch only authors that brief (it adds the brief's file and touches nothing but stream
board READMEs, brief files and changelog fragments) and names the Authors: line to use.
The mirror refusal: create REFUSES an Authors: line unless the branch diff is authoring-only
for EVERY listed id, which includes ADDING each listed brief's file. A diff with a rename is
refused under Authors: (its authoring shape cannot be proven from this local read), while
Brief: leaves such a diff alone. deskflip re-checks the same claim against the PR's
forge-served diff at flip time: an Authors: PR whose complete diff is not authoring-only for
every listed id needs a security review before it can flip.

deskpr edit cannot change the body's link trailer. "Brief: <stream>/<NN>" /
"Authors: <stream>/<NN>[, ...]" / "Issue: #<N>" / "Fixes: #<N>" is the derived board's edge from the PR
to its work item: the replacement body must carry exactly one, and when the PR's current body already has one, the replacement's must match
it. A PR whose current body has NO trailer may gain one — that is the pre-trailer
migration deskpr update tells you to perform. Issue: -> Fixes: (or back) is a link change
and is refused; Fixes: -> Closes: on the same issue is not.

The one exception is an explicit link correction (#5020): --relink-from N --relink-to M
--relink-reason TEXT, all three or none (a partial set, a blank reason given alone
included, a non-positive number, or a reason that is empty, multi-line, over 500 bytes, or
carries a backtick, "<!--", a control or line-separator character, or an invisible
format character (bidi control, zero-width character, BOM) refuses, exit 5, before
any forge call). It runs only from the PR's own checkout (its head branch, or HEAD at its
head commit); --pr N from any other checkout refuses it. It moves only an Issue:/Fixes:
link to an issue in this repository, never a Brief:, Authors:, Cross-repo-brief: or
owner/repo#N link. N must be the number the PR's current trailer carries and the
replacement body's trailer must carry M; Issue: #N -> Fixes: #N on the same number goes
through the same flags. Issue M must exist, be an open issue (a pull request number refuses,
exit 5, recognised only from the forge's own issue-versus-pull-request answer; any other
unreadable read is exit 6, with no second read), have a trusted author or a complete record of
a current blessing (an unreadable trust record is exit 6), and carry no human
gate (gate:human / human-only / security label, [HUMAN GATE] title, "Gate: human" line)
and no decision gate (needs-decision label, decision-gate marker). The reason is
secret- and self-containment-scanned, then recorded with the old and new links in an
audit comment posted on the PR BEFORE the body edit; if that comment cannot be posted,
the body is not edited, and if the edit fails after it, exit 6 says to check whether the
PR body carries the old or the new link before re-running. Because a body edit moves no head SHA,
edit also posts one short comment naming what changed, so a head-keyed review monitor
has an event to see.

gh calls authenticate as this session's App role (credential read in process, never rotated), resolved from the
loop identity ($DESK_LOOP). That is the worker App by default, and the VERIFIER App
under DESK_LOOP=verify-desk — so an Evidence PR is filed under the same App that
authored its branch commits, not misattributed to the worker (#396). When no loop
carries an App role the worker App is the default. The minted App identity is
mandatory: there is no ambient-credential fallback — the former --as-app=false
transition path is retired, and a run that cannot mint a session-role token REFUSES
rather than falling through to an ambient CLI credential. The branch push (committed
code) carries the role App's git authorship; the PR is filed under that same App.

PUBLIC-REPO SELF-CONTAINMENT (#203). When the target repo is not known-private, the
PR body and title are scanned for spans that only resolve inside the authoring house.
This is the ONE place the categories are enumerated; the skill text points here rather
than restating them.

  REFUSED (exit 5) — the span is unambiguous:
    * an absolute machine path under a machine-local root (/Users/, /home/, /private/tmp/,
      /tmp/tracker-; on Windows a drive-letter path under the Users root, or a UNC path
      naming a host and a share)
    * a scratch worktree name (tracker-…) at the start of a token or a path segment;
      the same word inside a hyphenated compound is not one
    * a session id (a hex UUID) or an agent id (agent-…)
    * an owner/name slug, with or without #N, naming a repo the roster marks PRIVATE
    * alias#N where the alias resolves to such a repo
    * a withheld register identifier (a stream slug, or a <slug>/<NN> brief id) from
      ASSAY_WITHHELD_IDENTIFIERS, read from roster.env or from the environment

  NOTICE on stderr, never a refusal — the check could not decide:
    * a bare #N above a number known to exist here (probably another repo's)
    * a bare #N with no reference number available: not checked at all
    * a word that is a PRIVATE repo's short name, 4+ characters (a shorter alias is
      ordinary English and is not noticed at all; its full slug still REFUSES)
    * ASSAY_WITHHELD_IDENTIFIERS not configured in roster.env or the environment:
      that category was not checked

A refusal takes the same audited --force-scan-override as any other scan refusal —
there is no second bypass and no flag that turns the check off. A known-private target
repo, and any repo when the roster is unconfigured, are unaffected.

PUSH TRANSPORT. create and update REFUSE (exit 5) when the resolved PUSH url of origin is
an ssh:// or git@host:path one AND this session presents a bot identity ($DESK_LOOP
resolving to a role App). An SSH push authenticates with whatever key this machine's agent
holds — a human's — so the forge records the HUMAN as the branch author and the App's
permission envelope is bypassed, however the commits are authored. The refusal names the
config key, the url, the acting App and the remedy. The url judged is the one git
will push to — "git remote get-url --push --all origin", a local read with url.<base>.insteadOf
and pushInsteadOf applied — so an https remote a rewrite rule turns into SSH is refused, and
the refusal names the rule. Fetch over SSH stays allowed: an SSH fetch url with an https push
override passes. edit is NOT gated — it pushes nothing. With $DESK_LOOP unset the gate
is inert (a human pushes under their own key). An https push url with no App credential
helper configured is a stderr NOTICE, never a refusal.

Exit: 0 ok/noop · 3 disabled · 4 rate-limited · 5 refused · 6 unverifiable.`

// perfVerbs is deskpr's registered first-argument set for the opt-in local perf record
// (deskkit.PerfRun): args[0] is recorded only when it is one of these, and as
// "other" otherwise, so no argv text can reach the record.
var perfVerbs = []string{"create", "update", "edit", "--version", "--help"}

func main() {
	// The roster class is an EXPLICIT declaration, never the zero value by accident
	// (an earlier correctness review found SetToolClass had no caller anywhere,
	// so "ClassWrite is the safe default" was true only by luck). This tool ACTS on
	// the roster, so it is ciEligible=false: it reads the config-home file and never
	// the environment, in CI as well as locally.
	deskkit.SetToolClass(deskkit.ClassForTool(false))
	// Echo the effective roster once per run. Every tool that reads a configured
	// control surface echoes it — a value that lives in settings rather than in a diff
	// is only visible at RUN time, and a NARROWING must be as visible as a widening.
	//
	// A help screen is not a run: it prints no configured value (medici-finance/assay#3754).
	// deskpr OPTS IN with deskkit.UsageHelp, the SAME predicate run() answers with its usage
	// screen before Guard, so the two cannot disagree about which invocation is help.
	if deskkit.UsageHelp(os.Args[1:]) {
		deskkit.EchoConfigHelpNotice(os.Stderr)
	} else {
		deskkit.EchoEffectiveConfig(os.Stderr)
	}
	if !deskkit.CheckVerbActivation(os.Stderr) {
		os.Exit(deskkit.ExitUnverifiable)
	}
	os.Exit(deskkit.PerfRun("deskpr", perfVerbs, os.Args[1:], run))
}

func run(args []string) int {
	// --version / help are pure reads: no kill-switch gate, no audit line.
	if len(args) == 1 && (args[0] == "--version" || args[0] == "-version") {
		sha, built := deskkit.Version()
		fmt.Printf("deskpr sourceSHA=%s builtAt=%s releaseTag=%s\n", sha, built, deskkit.ReleaseTagOrDev())
		return deskkit.ExitOK
	}
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, usage)
		return deskkit.ExitRefused
	}

	// TIER ONE of the help retrofit (deskkit/helprequest.go). A SUBCOMMAND help request —
	// `deskpr <sub> --help` — is a request for a help screen, not an invocation of the verb, and
	// until this it was recorded as `refused: bad flags: flag: help requested`: exit 5 plus one
	// row appended to a ledger the write budget counts and nothing rotates (1,043 such rows
	// measured on one operating desk host over 32 days). It returns HERE, before Guard, and
	// writes nothing. HelpOnly matches only the unambiguous single-token shape, so a `--help`
	// that is another flag's VALUE cannot be mistaken for one; every wider spelling falls
	// through to the subcommand's own parse, where flag.ErrHelp is recognised instead.
	//
	// deskkit.UsageHelp is that form plus a leading `help`, `-h` or `--help` (any arguments after
	// it). It is the predicate main() picks the echo with, so the echo and this answer cannot
	// drift apart (medici-finance/assay#3754).
	if deskkit.UsageHelp(args) {
		fmt.Fprintln(os.Stderr, usage)
		return deskkit.ExitOK
	}

	// The kill-switch check is the FIRST action of the tool (before flag parsing of
	// the verb's payload). Guard writes its own result=disabled audit line.
	if err := deskkit.Guard(); err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		return deskkit.ExitCodeOf(err)
	}

	// Brief-reading version gate (example-stream/06 §6): a stamped deskpr below
	// v1.0.0 refuses a brief-v2 tree (exit 6).
	if code := deskkit.RefuseIfTreeV2BelowV1(deskkit.RootsFromArgs(args), deskkit.EffectiveToolVersion(version), "deskpr", os.Stderr); code != 0 {
		return code
	}

	// Outward verbs present a LOOP IDENTITY. The kill switch's per-loop halt is
	// `STOP.<loop>`, matched against $DESK_LOOP; with the variable unset nothing matches,
	// so a stop flag a human is holding never fires and this verb keeps writing while the
	// operator believes it has been halted. The boot verb has checked this since it was
	// written — an outward verb run OUTSIDE a booted window did not, which is the gap.
	if err := deskkit.RequireLoopIdentity("deskpr"); err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		return deskkit.ExitCodeOf(err)
	}

	// Running from source (go run / unstamped) is a drift risk — say so loudly.
	deskkit.WarnIfUnpinned(os.Stderr)

	sub, rest := args[0], args[1:]
	var err error
	switch sub {
	case "create":
		err = cmdCreate(rest)
	case "update":
		err = cmdUpdate(rest)
	case "edit":
		err = cmdEdit(rest)
	default:
		fmt.Fprintf(os.Stderr, "deskpr: unknown subcommand %q\n\n%s\n", sub, usage)
		return deskkit.ExitRefused
	}
	if deskkit.IsHelpRequest(err) {
		// TIER TWO terminus: print the help screen the operator asked for, exit 0.
		fmt.Fprintln(os.Stderr, usage)
		return deskkit.ExitOK
	}
	if err != nil {
		// Through the seam (os.Stderr in production) so a test can read the verb's own
		// terminal error — the text a house.callout refusal must keep the callout's words out of.
		fmt.Fprintln(deskprStderr, err.Error())
	}
	return deskkit.ExitCodeOf(err)
}
