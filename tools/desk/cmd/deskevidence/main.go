// Command deskevidence commits Evidence rows as the verifier App
// (the verifier App) — the unforgeable verify-desk identity
// It replaces hand-editing + `git commit` in the
// verify-desk loop:
//
//	deskevidence <owner/repo> <branch> --evidence-file <repo-path>
//
// Reads the local file at <repo-path>, BodyChecks it, fetches the
// current file from GitHub on <branch> to get the tree SHA, checks
// idempotency (same content at same head → noop), and commits via the
// conditional forge API AS the verifier App. The commit author is
// the verifier App because the API call uses the App's installation
// token — unforgeable (a PAT commit would be example-org, which is the
// whole point).
//
// The tool has NO push, no merge — commit only (weakest-verb). "Commit
// only" does NOT mean the write is local: a forge commit carries the
// branch, so the commit lands on the REMOTE branch as soon as the call
// returns. There is nothing left to push and nothing to stage — including
// on main. Because of that, main/master are never written unless
// VERIFIER_MAIN_OK is exactly "1" in the environment (the prefix
// "refs/heads/" is stripped before the comparison, so refs/heads/main does
// not slip past). Unsanctioned, a landing with --root goes to a side branch
// evidence/<file>-<digest> and a draft change (draftroute.go); without
// --root, or with --flip-verified, --remove-superseded or a verified outcome
// record, it is refused. The repo must be in the compiled-in set
// (deskkit.IsAllowedRepo), and a target named STATUS.md is refused on every
// branch because that file is generated and main's CI is its single writer.
// The command-line refusals are exit 5 and happen before any network call.
//
// Inherits deskkit: Guard, BodyCheck, AllowWrite,
// audit + idempotency, fail-closed.
//
// Exit codes: 0 ok/noop · 3 disabled · 4 rate-limited · 5 refused · 6 unverifiable.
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

const usage = `deskevidence — commit Evidence rows as the verifier App (the verifier App).

USAGE:
  deskevidence <owner/repo> <branch> --evidence-file <repo-path> [--root <dir>]
               [--brief-path <repo-path>] [--append-only] [--allow-shrink]
               [--row <NN> [--row <NN> ...]] [--dry-run] [--acceptance-forge]
  deskevidence <owner/repo> <branch> --outcome-record <local-file> [--outcome-only | --flip-verified]
               [--root <dir>] [--dry-run]
  deskevidence <owner/repo> <branch> --run-record <local-file> [--root <dir>] [--dry-run]
  deskevidence batch <owner/repo> --manifest <file> [--dry-run]
  deskevidence batch <owner/repo> --drop <stream>/<NN> --branch <branch> [--dry-run]
  deskevidence check <record-file>
  deskevidence flip --root <worktree> --brief <stream>/<NN> --sha <sha> [--base main] [--dry-run]
  deskevidence --version

--acceptance-forge explicitly permits fresh read-only corroboration of protected
acceptance transitions and recorded human rulings by child statusgen audits. It supplies no
approval verdict. Without it amended acceptance remains held; ordinary records
retain their existing behavior. Each approval target is printed before contact.
The closure lint covers the whole landed tree, including other briefs' transitions.
For the closure being recorded, unknown repository authority and unavailable or
refuted approvals still refuse;
this flag neither isolates Git configuration nor falls back to a human login.
Opted-in audits receive only this invocation's minted verifier credential on GitHub, and no
credential on GitLab, where deskread takes the verifier's own. Without opt-in, audits receive a noncredential refusal marker, closing stored-login fallback;
a decision gate requiring a recorded human ruling remains held because it cannot authenticate.
Local flip corroboration requires an existing
verifier session and a proven, authorized repository origin; it never changes roles.

--outcome-record with --flip-verified is the paired landing: the verified record and the
flip to verified land together, and a verified record for an implemented brief is accepted
only there. No other order is sanctioned; the rule is written once, in
docs/witness-readers.md, "Flip and outcome record ordering".

--run-record lands the record "statusgen verifyrun" wrote for a brief of a converted stream (one
with a records/ directory). Move the file out of --root first: the verifier home must be as it was
dispatched. The bytes and the name do not change. The other routes refuse a converted stream.

batch lands several such records in one draft change (` + "`deskevidence batch --help`" + `).

check runs, offline, the gates --outcome-record applies to the record's own bytes, before any
landing is attempted (` + "`deskevidence check --help`" + `).

A landing refuses a <branch> that already backs a merged change, or a closed one with no
open change beside it: a finished change's branch is never written again. Cut a branch
whose name is unique to the pass.

Commits the content of the local file at --evidence-file (a repo-relative path)
to the same path on <branch> through a conditional forge write, using the verifier
credential. GitHub batches admission and destination reads, then commits only if
the validated file revision is unchanged. GitLab retains its protected-branch MR path.

--root <dir> resolves a repo-relative --evidence-file against <dir> (e.g. the verifier
worktree) instead of the current working directory, so a stale cwd cannot read the wrong
checkout's copy (#1709). The path committed to the branch stays the repo-relative one.

--append-only refuses a commit that would leave FEWER rows than the remote already holds
(a shrink is almost always a stale-base/wrong-file mistake). It is auto-enabled for .jsonl
sidecars; --allow-shrink overrides it when a row reduction is genuinely intended.

When the target's REMOTE content carries a generated Briefs table (the marker-wrapped
<!-- statusgen:briefs:begin/end --> region a stream README's regenerated table lives in),
--row <NN> (repeatable) is REQUIRED and names which row(s) this landing may touch. The
committed content is REBASED onto the remote: only the named rows' lifecycle cells
(Status / Verified / Reviewed) come from the local file — the named rows' authoring cells,
every other row, and everything outside the markers come from the remote unchanged, so a
stale local copy can never revert an unrelated row. A local row that disagrees with the
remote outside the named set is reported (never written) as
"stale-local: row <NN> differed and was NOT written". Refused: a named row absent from
either table, a duplicated row key, a named row whose cell count differs from the header, a
mid-line carriage return, and a stream README carrying a marker literal whose region does
not parse. The write is conditional on the content re-fetched immediately before it, so a
table change after that re-check is refused, not overwritten. A target with no such table
is unaffected by any of this.

When --brief-path is given, the evidence content (from --evidence-file) is appended
to the brief file at --brief-path in the Evidence section, and THAT file is committed.
Otherwise the file at --evidence-file is committed as-is. Refused there: any path in the
outcome records directory (use --outcome-record); a brief whose text outside ## Evidence
differs from the target branch's copy (use --brief-path); and a landing that would remove
what that copy holds, namely any line under a brief's ## Evidence, or any line of a
README.md with no Briefs table except the table line of a row named with --row. A line
edited in place counts as removed. --allow-shrink permits a removal that is intended; it
never lifts the outside-Evidence refusal.

The target path (--brief-path when set, --evidence-file otherwise) must resolve under
docs/streams/, and the landing must not introduce any statusgen PROBLEM (checked via
statusgen --root <dir> --lint against the landing worktree, before vs. after the pending
write) — both refused before the write, a pre-existing red elsewhere in the repo never
blocks a clean landing.

A row whose Runner cell carries (reads sha256:<hex>) lands in ONE commit with its
read-set file docs/streams/<stream>/reads/<hex>. The file is taken from the run's
state directory (git rev-parse --git-path assay-read-sets under --root), never from
the worktree, and is copied before any forge call. If the file is absent there, or
hashes to another digest, the landing is refused before any write. Land before the
verifier worktree is removed. A digest the branch already names needs no file.

For a new verified outcome, the writer lints the landed tree. A PROBLEM naming a
brief the record closes, or lacking a recognizable brief key, refuses the record.
A PROBLEM naming another brief prints as a notice. The writer also requires
statusgen brief --check-verified with its Evidence attribution check (verified/done,
dated stamp, passing witnesses and accepted Evidence attribution).
The brief and stream README must already match the target branch. Evidence-only
implemented landings must not append verified outcomes; verify-fail is unchanged.

flip (#2074) commits one gate: model brief's implemented → verified board flip, its
stamp derived from the recorded strict **VERIFY: PASS**, as a LOCAL commit by the
verifier App's bot identity on the worktree's branch — never main, never pushed
(` + "`deskevidence flip --help`" + `).

Exit: 0 ok/noop · 3 disabled · 4 rate-limited · 5 refused · 6 unverifiable.`

func main() {
	os.Exit(deskkit.PerfRun("deskevidence", nil, os.Args[1:], func([]string) int {
		// The roster class is an EXPLICIT declaration, never the zero value by accident
		// (a correctness review found: SetToolClass had no caller anywhere,
		// so "ClassWrite is the safe default" was true only by luck). This tool ACTS on
		// the roster, so it is ciEligible=false: it reads the config-home file and never
		// the environment, in CI as well as locally.
		deskkit.SetToolClass(deskkit.ClassForTool(false))
		// P3: echo the effective roster once per run. Every tool that reads a configured
		// control surface echoes it — a value that lives in settings rather than in a diff
		// is only visible at RUN time, and a NARROWING must be as visible as a widening.
		deskkit.EchoEffectiveConfig(os.Stderr)
		if !deskkit.CheckVerbActivation(os.Stderr) {
			return deskkit.ExitUnverifiable
		}
		return run(os.Args[1:])
	}))
}

// childOptions carries this invocation's explicit permission and admitted role custody.
// It is a value, never package state shared by concurrent calls.
type childOptions struct {
	acceptanceForge bool
	// asksForge lets statusgen read the forge through deskread, which uses the session's own
	// read credential. No credential is handed to the child for it.
	asksForge  bool
	credential deskkit.RoleCredential
	// repo is the repository that the landing or the flip is for, as owner/name.
	repo string
	// renew returns the landing's credential, minted again if its life has run down
	// (admitLanding). Every copy carries it, so a child started late in a check that was
	// handed one copy up front still starts on a live credential (#9484).
	renew func() (deskkit.RoleCredential, error)
	// rev is the commit statusgen reads in place of the working tree.
	rev string
	// roots tells statusgen where the repositories beside this one are checked out.
	roots string
	// with is what lands in the same commit as the file under judgement: its read sets.
	with []boardEdit
	// judged takes what a clean decision gate was judged on, for the write window.
	judged *judgement
	// inputs is the file that one run of the decision gate writes that to.
	inputs string
}

func (o childOptions) args(args ...string) []string {
	result := append([]string(nil), args...)
	if o.acceptanceForge {
		result = append(result, "--acceptance-forge")
	} else if o.asksForge {
		result = append(result, "--forge")
	}
	if o.rev != "" {
		result = append(result, "--rev", o.rev)
	}
	return result
}

// unasked ends a refusal for want of an answer that nobody was allowed to fetch.
func (o childOptions) unasked() string {
	if o.acceptanceForge {
		return ""
	}
	return "; statusgen was not permitted to ask the forge: add --acceptance-forge and land it again"
}

func run(args []string) int {
	options := childOptions{}
	filtered := make([]string, 0, len(args))
	for _, a := range args {
		if a == "--acceptance-forge" {
			options.acceptanceForge = true
		} else {
			filtered = append(filtered, a)
		}
	}
	args = filtered

	// --version / help are pure reads: no kill-switch gate, no audit line.
	if len(args) == 1 && (args[0] == "--version" || args[0] == "-version") {
		sha, built := deskkit.Version()
		fmt.Printf("deskevidence sourceSHA=%s builtAt=%s releaseTag=%s\n", sha, built, deskkit.ReleaseTagOrDev())
		return deskkit.ExitOK
	}
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprintln(os.Stderr, usage)
		if len(args) == 0 {
			return deskkit.ExitRefused
		}
		return deskkit.ExitOK
	}
	if len(args) > 0 && args[0] == "flip" && deskkit.HelpOnly(args) {
		fmt.Fprintln(os.Stderr, flipUsage)
		return deskkit.ExitOK
	}
	if args[0] == "batch" && deskkit.HelpOnly(args) {
		_, _ = fmt.Fprintln(os.Stderr, batchUsage)
		return deskkit.ExitOK
	}
	if args[0] == "check" && deskkit.HelpOnly(args) {
		_, _ = fmt.Fprintln(os.Stderr, checkUsage)
		return deskkit.ExitOK
	}

	// kill-switch check is the FIRST action of the tool. Guard writes its
	// own result=disabled audit line and maps to exit 3.
	if err := deskkit.Guard(); err != nil {
		fmt.Fprintln(os.Stderr, "deskevidence: "+err.Error())
		return deskkit.ExitCodeOf(err)
	}

	// Outward verbs present a LOOP IDENTITY. The kill switch's per-loop halt is
	// `STOP.<loop>`, matched against $DESK_LOOP; with the variable unset nothing matches,
	// so a stop flag a human is holding never fires and this verb keeps writing while the
	// operator believes it has been halted. The boot verb has checked this since it was
	// written — an outward verb run OUTSIDE a booted window did not, which is the gap.
	if err := deskkit.RequireLoopIdentity("deskevidence"); err != nil {
		fmt.Fprintln(os.Stderr, "deskevidence: "+err.Error())
		return deskkit.ExitCodeOf(err)
	}

	// Running from source (go run / unstamped) is a drift risk — say so loudly.
	deskkit.WarnIfUnpinned(stderr)

	// `check` (#8548) reads one local file: no audit lock, no write budget, no credential.
	if args[0] == "check" {
		err := runCheck(args[1:], stdout)
		if err != nil {
			_, _ = fmt.Fprintln(stderr, "deskevidence: "+err.Error())
		}
		return deskkit.ExitCodeOf(err)
	}

	// `flip` (#2074) is a LOCAL commit on a branch — no forge write, so it takes
	// no audit lock and no write budget; the PR that carries it does.
	if args[0] == "flip" {
		// Brief-reading version gate (example-stream/06 §6): a stamped deskevidence
		// below v1.0.0 refuses a brief-v2 tree (exit 6).
		if code := deskkit.RefuseIfTreeV2BelowV1(deskkit.RootsFromArgs(args), deskkit.EffectiveToolVersion(version), "deskevidence", os.Stderr); code != 0 {
			return code
		}

		err := runFlip(args[1:], options)
		if err != nil && !deskkit.IsHelpRequest(err) {
			_, _ = fmt.Fprintln(stderr, "deskevidence: "+err.Error())
		}
		return deskkit.ExitCodeOf(err)
	}

	// runOutward holds the audit flock across the write window and writes the
	// single audit line (#227).
	// The refusal goes to the package-level stderr (helpers.go), which IS os.Stderr in
	// production and the captured buffer under test — so a test can assert on the
	// refusal's wording (the origin a scan refusal names, #1161) the same way it asserts
	// on the notices the flow prints to the same writer.
	err := runOutward(args, options)
	if err != nil && !deskkit.IsHelpRequest(err) {
		_, _ = fmt.Fprintln(stderr, "deskevidence: "+err.Error())
	}
	return deskkit.ExitCodeOf(err)
}
