// Command deskreply is the WORKER-side desk tool.
// It encodes ONE workflow verb — "post a plain reply comment on MY OWN open PR" — as the
// worker App (in the verifier's window, on a PR the verifier App opened, as the verifier
// App: #9515), so the author can satisfy the PR review loop policy's step 2 (workers
// MUST reply on findings) without a permission prompt every iteration.
//
// Identity separation is the POINT of this tool: the worker voice and the reviewer
// App voice never share a tool. deskreply reads the worker or verifier App token in
// process (deskkit.WriteVerbRoleCredential); it NEVER mints the reviewer App token — it never reads REVIEWER_APP_ID /
// REVIEWER_INSTALL_ID / any reviewer App key, and never imports deskpost's mint code.
// The unforgeable review gate depends on the reviewer App's voice being mintable ONLY
// via deskpost's audited path; a worker tool that could post as the reviewer App would
// break it. deskreply also has no review/verdict/ready verb: a worker tool
// cannot emit anything a board or desk would read as a reviewer signal.
//
// Exit codes (deskkit contract): 0 success/noop, 3 disabled,
// 4 rate-limited, 5 refused, 6 unverifiable. See deskkit/exitcodes.go.
package main

import (
	"fmt"
	"os"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

const usage = `deskreply — post a plain reply comment, or upsert a workpad comment, on YOUR OWN
open pull request.

USAGE:
  deskreply <owner/repo> <pr> --body-file F [--kind mr] [--dry-run]
  deskreply <owner/repo> <pr> --workpad --body-file F [--kind mr] [--dry-run]
  deskreply --version

deskreply posts as the worker App, never as the reviewer App. One exception: under the
verify-desk loop, on a PR the verifier App opened, it posts as the verifier App. In that
loop it refuses (exit 6) when the PR's author cannot be read. It has
TWO verbs, both scoped to YOUR OWN open PR: a plain reply (always a new comment), and
--workpad (find the newest unresolved comment authored by the posting identity that
carries the workpad marker and edit it in place, or create the first one — never a
second). Neither verb reviews, verdicts, readies, or merges. Before writing, it
checks that the PR is OPEN and its head is in the same repository. This checkout must
match the head branch or the exact head commit. A fork is refused (exit 5). An
unconfirmed head repository is unverifiable (exit 6).

--dry-run runs every check the real call runs — including the forge reads (the PR's
open/head-branch state, and with --workpad, the candidate comment list) — and stops
immediately before the one mutating call, exit 0, writing nothing. On the plain path it
prints "DRY-RUN: would post on PR #<n>"; with --workpad it prints "WORKPAD: would edit
#<id>" or "WORKPAD: would create". It is a REHEARSAL, not an offline check: it still
opens a connection to the forge, so a network outage a real reply would hit, this hits
too — rehearse the shape, not the reachability.

--kind mr (pr is accepted as an alias of mr) forces the object kind for <pr>. It matters
when GitLab's separate issue/MR sequences both have a match at this number: without it
the post refuses with could-not-check (exit 6); with it the note goes to the merge
request's thread only, never the issue's. On GitHub it is accepted and changes nothing.
--kind issue is refused (exit 5): deskreply only replies on your own PR; comment on an
issue with deskfile attach --kind issue. Any other value is refused as the sibling verbs
refuse it.

The body is read from --body-file only (no stdin / inline body), is capped at 16 KiB, and
is secret-scanned; there is no override flag.

Exit: 0 ok/noop · 3 disabled · 4 rate-limited · 5 refused · 6 unverifiable.` + workpadGuide

const workpadGuide = `

WORKPAD BODY — supported with installed binaries (no source checkout needed).
Exactly one <!-- assay:workpad --> marker must be on its own line, outside a code
fence. Use the four sections below in order. The optional stamp must be safe for
the PR's audience; omit machine paths, session identifiers and scratch names.
Set REPO and PR to your own open PR, then replace the example section content.
In a dispatched run, SCRATCH is the folder your assignment names under "Your
scratch folder"; a body file outside it is refused.

SCRATCH="${TMPDIR:-/tmp}"   # dispatched run: your scratch folder's full path
WORKPAD=$(mktemp "$SCRATCH/workpad.XXXXXX")
cat > "$WORKPAD" <<'WORKPAD_BODY'
<!-- assay:workpad -->
example@abc1234

## Plan
- Describe the next step.

## Acceptance criteria
- Copy the item's acceptance criteria.

## Validation
_none yet_

## Notes
_none yet_
WORKPAD_BODY
export DESK_LOOP=worker-desk
deskreply "$REPO" "$PR" --workpad --body-file "$WORKPAD" --dry-run

Only after the rehearsal succeeds, run the same command without --dry-run to
upsert your one workpad. Dry-run performs forge reads but posts nothing; it is
not an offline command. A template is body data, never posting authorization.

OPTIONAL Go renderer — requires a source checkout of medici-finance/assay and Go.
It calls the real internal deskkit.Render library; it is not an installed command
or an API import available to consumer modules. From that checkout's root:

go -C tools/desk run ./examples/workpad-render > "$WORKPAD" <<'WORKPAD_JSON'
{"Stamp":"example@abc1234","Plan":"- Describe the next step.","Acceptance":"- Copy the item's acceptance criteria.","Validation":"_none yet_","Notes":"_none yet_"}
WORKPAD_JSON

The source renderer only formats stdin JSON. Its output still goes through the
same deskreply --workpad --body-file and --dry-run checks above; neither example
changes exact-marker validation, PR ownership, identity, scanning or budgets.`

func main() {
	os.Exit(deskkit.PerfRun("deskreply", nil, os.Args[1:], func([]string) int {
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
		// deskreply OPTS IN with deskkit.UsageHelp, the SAME predicate run() answers with its usage
		// screen before Guard, so the two cannot disagree about which invocation is help.
		if deskkit.UsageHelp(os.Args[1:]) {
			deskkit.EchoConfigHelpNotice(os.Stderr)
		} else {
			deskkit.EchoEffectiveConfig(os.Stderr)
		}
		if !deskkit.CheckVerbActivation(os.Stderr) {
			return deskkit.ExitUnverifiable
		}
		return run(os.Args[1:])
	}))
}

func run(args []string) int {
	// --version / help are pure reads: no kill-switch gate, no audit line.
	if len(args) == 1 && (args[0] == "--version" || args[0] == "-version") {
		sha, built := deskkit.Version()
		fmt.Printf("deskreply sourceSHA=%s builtAt=%s releaseTag=%s\n", sha, built, deskkit.ReleaseTagOrDev())
		return deskkit.ExitOK
	}
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, usage)
		return deskkit.ExitRefused
	}

	// TIER ONE of the help retrofit (deskkit/helprequest.go). A SUBCOMMAND help request —
	// `deskreply <sub> --help` — is a request for a help screen, not an invocation of the verb, and
	// until this it was recorded as `refused: bad flags: flag: help requested`: exit 5 plus one
	// row appended to a ledger the write budget counts and nothing rotates (1,043 such rows
	// measured on one operating desk host over 32 days). It returns HERE, before Guard, and
	// writes nothing. HelpOnly matches only the unambiguous single-token shape, so a `--help`
	// that is another flag's VALUE cannot be mistaken for one; every wider spelling falls
	// through to cmdReply's own parse, which hands flag.ErrHelp to deskkit.IsHelpRequest
	// (tier two): it prints usage, exits 0, and the finalizer writes no row.
	//
	// deskkit.UsageHelp is that form plus a leading `help`, `-h` or `--help` (any arguments after
	// it). It is the predicate main() picks the echo with, so the echo and this answer cannot
	// drift apart (medici-finance/assay#3754).
	if deskkit.UsageHelp(args) {
		fmt.Fprintln(os.Stderr, usage)
		return deskkit.ExitOK
	}

	// The kill-switch check is the FIRST action of the tool. Guard writes its own
	// result=disabled audit line and maps to exit 3.
	if err := deskkit.Guard(); err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		return deskkit.ExitCodeOf(err)
	}

	// Outward verbs present a LOOP IDENTITY. The kill switch's per-loop halt is
	// `STOP.<loop>`, matched against $DESK_LOOP; with the variable unset nothing matches,
	// so a stop flag a human is holding never fires and this verb keeps writing while the
	// operator believes it has been halted. The boot verb has checked this since it was
	// written — an outward verb run OUTSIDE a booted window did not, which is the gap.
	if err := deskkit.RequireLoopIdentity("deskreply"); err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		return deskkit.ExitCodeOf(err)
	}

	// Running from source (go run / unstamped) is a drift risk — say so loudly.
	deskkit.WarnIfUnpinned(os.Stderr)

	err := cmdReply(args)
	if deskkit.IsHelpRequest(err) {
		// TIER TWO terminus: print the help screen the operator asked for, exit 0.
		fmt.Fprintln(os.Stderr, usage)
		return deskkit.ExitOK
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
	}
	return deskkit.ExitCodeOf(err)
}
