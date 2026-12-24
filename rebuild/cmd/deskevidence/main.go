// deskevidence commits Evidence rows, outcome records and verified flips as the verifier App.
package main

import (
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/readercaps"
)

const usage = `deskevidence — commit Evidence rows as the verifier App (the verifier App).

USAGE:
  deskevidence <owner/repo> <branch> --evidence-file <repo-path> [--root <dir>]
               [--brief-path <repo-path>] [--append-only] [--allow-shrink]
               [--row <NN> [--row <NN> ...]] [--dry-run] [--acceptance-forge]
  deskevidence <owner/repo> <branch> --outcome-record <local-file> [--outcome-only | --flip-verified]
               [--root <dir>] [--dry-run]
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
Opted-in audits receive only this invocation's minted GitHub verifier credential. Without
opt-in, audits receive a noncredential refusal marker, closing stored-login fallback;
a decision gate requiring a recorded human ruling remains held because it cannot authenticate.
Local flip corroboration requires an existing
verifier session and a proven, authorized repository origin; it never changes roles.

--outcome-record with --flip-verified is the paired landing: the verified record and the
flip to verified land together, and a verified record for an implemented brief is accepted
only there. No other order is sanctioned; the rule is written once, in
docs/witness-readers.md, "Flip and outcome record ordering".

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
Otherwise the file at --evidence-file is committed as-is. Two targets are refused there: any
path in the outcome records directory (use --outcome-record), and a brief whose text
outside ## Evidence differs from the target branch's copy (use --brief-path).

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

const checkUsage = `deskevidence check <record-file>

Runs on one verify-outcome record the gates the --outcome-record landing applies to the record's
own bytes: JSON and keys, brief, ts, outcome, the run's join keys, attempts, row_results and row
counts, and, for a verify-fail or blocked record, blocker_kind, blocker_ref and the wake receipt.
It reads that file only: no token, forge, admission or write. It names the first refusal, as the
landing would.

A pass is not a landing verdict: admission, forge reads, Evidence binding and board closure run
only at landing.

Exit: 0 passed · 3 disabled · 5 refused · 6 unreadable.`

const flipUsage = `deskevidence flip — commit one gate: model brief's implemented → verified flip as the verifier App, on a branch.

USAGE:
  deskevidence flip --root <worktree> --brief <stream>/<NN> --sha <sha> [--base main] [--dry-run] [--acceptance-forge]

Runs ` + "`statusgen verifyflip`" + ` (the stamp is derived from the recorded strict
**VERIFY: PASS**; refused on a verdict/sha/runner mismatch, gate: human, any risk: yes,
irreversible), refuses if the flip introduces a statusgen PROBLEM or the tree does not
then present a verified closure, and commits the README alone as the verifier App's bot
identity on the current branch. Refused on main/master, a detached HEAD, staged changes,
a README that differs from HEAD, or unpublished commits the publish-identity gate
would refuse. The offline range uses origin's tracking ref for this branch (never
its upstream); missing or divergent tips judge the whole branch, and a refusal
says why the tip was not used. Publication
rechecks the live destination. Nothing is pushed: open the draft PR from the worktree with deskpr.

The after-lint judges the COMMITTED flip (some checks read history, not the tree), so a
refusal there — and --dry-run — makes the commit and then takes it back off the branch
(reset --soft to the parent, README restored): the branch, index and tree end as they began.`

func main() {
	kit.Main(kit.Command{Name: tool, NoGuard: true, Run: run, Report: func(w io.Writer, err error) { fmt.Fprintln(w, tool+": "+err.Error()) }})
}

const corroborate = "--acceptance-forge"

func run(args []string) error {
	child := auditor{acceptance: slices.Contains(args, corroborate)}
	args = slices.DeleteFunc(slices.Clone(args), func(a string) bool { return a == corroborate })
	if len(args) == 0 {
		return tell(usage, kit.Exit(kit.ExitRefused))
	}
	switch verb, help := args[0], kit.HelpOnly(args); {
	case len(args) == 1 && (verb == "--version" || verb == "-version"):
		fmt.Println(kit.VersionLine(tool))
		return nil
	case slices.Contains([]string{"-h", "--help", "help"}, verb):
		return tell(usage, nil)
	case help && verb == "flip":
		return tell(flipUsage, nil)
	case help && verb == "check":
		return tell(checkUsage, nil)
	}
	if err := kit.Guard(); err != nil {
		return err
	}
	if err := kit.RequireLoopIdentity(tool); err != nil {
		return err
	}
	kit.WarnIfUnpinned(os.Stderr)
	switch args[0] {
	case "check":
		return check(args[1:])
	case "flip":
		if err := readercaps.RefuseTree(tool, args, os.Stderr); err != nil {
			return err
		}
		return flip(args[1:], child)
	}
	return outward(args, child)
}

func tell(text string, err error) error {
	fmt.Fprintln(os.Stderr, text)
	return err
}
