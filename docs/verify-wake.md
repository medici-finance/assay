# Verify wake: when a held brief is re-run

A verify run that does not pass (`verify-fail` or `blocked`) lands an outcome record that
carries a wake receipt (`wake_schema: verify-wake-v1`). `deskevidence --outcome-record`
derives the receipt when it lands the record:

- `inputs` holds one `file:<path>` key per path in the brief's `## Context` `files:` list that
  exists at the admitted observation's Source commit. A listed directory contributes one
  `file:<dir>/` key whose digest covers every file under it, so a change to any member wakes
  the held work. The keys also include the brief itself, hashed as its Evidence lands
  (`file:<brief>`, which `deskevidence` checks against the landed brief), the brief without its
  own `## Evidence` (`brief:<brief>`), and the tool version. When a receipt carries
  `brief:<brief>`, the planner compares that key instead of `file:<brief>`, so an Evidence edit
  never wakes the receipt it sits beside, while a Verify-table edit still does
  ([Evidence verdict and held state](verifyloop-evidence-verdict.md)). The record's `sha` names that Evidence commit, which may follow a repair;
  hashes of observed content ensure an existing-file content repair wakes the failed work.
  A change to declared paths, path kinds or a declared directory's file membership between
  Source and Evidence requires fresh independent dispatch and verification at the current
  target branch before recording an outcome. The old run cannot provide hashes for new files;
  existing input-coverage checks remain enforced.
- One record names no Evidence commit: a `blocked` or `needs_context` re-run of a brief that
  is already verified or done, whose Evidence append `deskevidence` refuses. It lands with
  `--outcome-record <file> --outcome-only`, states
  `"evidence_withheld":"non-decisive-verdict-on-verified-brief"`, and its `sha` is the
  admitted observation's Source commit. The writer accepts that mode only when the Evidence
  append would be refused, and refuses `evidence_withheld` on any other record.
- `blocker_kind` and `blocker_ref` come from the caller and are required. `blocker_ref` must be
  a reference: `#N`, `<owner>/<repo>#N`, or an issue, pull-request or CI-run URL. A
  placeholder such as `to file` is refused with exit 5. A run URL is accepted, but a run has
  no open or closed state, so the planner always reads it as could-not-check.
- `repo` is set to the repository the record lands in when the caller gave none, so a bare
  `#N` is read in that repository. This applies only to a receipt derived here, never to one
  the caller supplies (next paragraph).

A record that already carries a `verify-wake-v1` receipt is validated as written and is not
derived again. It lands only when the receipt is complete: a `receipt_id`, a `blocker_kind`
and a `wake_predicate` from their closed sets, a reference `blocker_ref`, and the field its
predicate needs (`inputs`, `deadline` or `recheck_reason`). An `explicit-recheck-with-reason`
receipt must also name its `repo` and its `verifier`: neither is filled in, and the planner
honours a recheck of a flagged brief only when both match. Otherwise it is refused with exit
5, naming the field, and nothing lands. `deskevidence check` reports the same refusal offline.
For an input-change receipt, supplied input hashes must also match the admitted Source and
landed Evidence brief. Deadline and explicit-action predicates retain their existing
contracts.

`verifyloop plan` then decides, per brief, whether its latest record is worth another run. It
makes two independent reads, and each one can return could-not-check:

- **Inputs.** Every declared input is hashed again at the current tree and compared with the
  receipt. When the tool version is the only input that differs, the inputs read as unchanged
  (#2310): a tool release by itself does not move a blocker. A tool change together with any
  other changed input still reads as changed.
- **Blocker issue.** The issue named by `blocker_ref` is read through the forge as the verifier
  App. A bare `#N` is read in the record's `repo`, or, when the record has none, in the plan
  root's own repository (its `origin` remote). The read is could-not-check, never "closed", in
  these cases: there is no token, the token is rejected, the reference is not an issue or
  change, the state is unknown, or no repository can be resolved.
- **Repository set.** A reference whose repository is outside the configured repository set
  (the same set the board reader enforces) is could-not-check and is never read. No credential
  is requested for it. Before the first read in each repository, the plan prints that
  repository to stderr. `plan --no-forge` makes no forge call, so every blocker read is
  could-not-check.

## The hold rule

First match wins.

| Receipt | Inputs | Blocker issue | Result |
|---|---|---|---|
| explicit-recheck receipt newer than the hold | any | any (not read) | dispatchable: "recheck: <reason>" |
| absent or incomplete | — | — | dispatchable once: "classification pass, writes a receipt", unless the Evidence verdict holds the brief |
| complete, blocker class `environment`, `check-definition` or `human-action` | every input read, and only source files changed (no brief input) | open, and its thread has no reply since the held run began | **wait** — next actor from the blocker class |
| complete | changed | any | dispatchable: "inputs changed: <path>" |
| complete | unchanged | closed | dispatchable: "blocker closed: <ref>" |
| complete | unchanged | open | **wait** — next actor from the blocker class |
| complete | could-not-check | any | held, surfaced as could-not-check |
| complete | unchanged | could-not-check | held, surfaced as could-not-check |

The third row is the hold through a source-only change. A changed source file can repair an
`implementation` defect, so that class still wakes on any declared input, and an `unknown`
one keeps its classification pass. It cannot supply a missing environment capability, correct
a Verify definition or stand in for a human act, so for those three classes it wakes the brief
only together with one of:

- a changed brief input (`brief:<brief>`, or `file:<brief>` on a receipt with no `brief:`
  key), which is where a Verify-table repair shows;
- a closed blocker;
- a comment on the blocker from an account other than the receipt's verifier and the bound
  verifier role, created after the held run began. The window opens at the receipt's `started`,
  else its `finished`, else its `ts`: a receipt can land hours after its run, and a reply made
  in between must count.

A reply does not wake a brief by itself. It lets the next source change wake it.

The row applies only when every read it rests on was made:

- the receipt's declared scope checks out and every input was read, including at least one
  brief input, each at its recorded revision;
- the blocker is open, and its whole thread was read and holds no such comment;
- the hold covers the whole brief. If any Verify row is runnable, or the held rows do not
  match the Verify table, the full run is dispatched: rows that passed at the old source are
  not carried over as rows to skip.

Anything else falls through to the fourth row and is dispatched as before: an unreadable
input, a blocker or thread that is could-not-check (the plan line names an unread thread), a
`--no-forge` plan, a source with no thread read. A label change, a cross-reference, an edited
comment and a review on a pull-request blocker are not replies. An explicit recheck still
overrides the hold.

On a stream that keeps records the same rule reads the last run's record: its checks take the
place of the rows, `started` (never `at`, which is the end) opens the window for replies, and
the blocker of each check that is left must name an issue. A run records in words why a check
could not finish, which names no issue; then a changed source file starts a new run as before.

Two costs follow. Rows that passed in the held run are not re-run while the brief waits, so a
regression in them shows only at the next wake. And the scan also covers a brief already
marked `verified` whose latest record is blocked or failed: a source change no longer re-runs
it either, and the board keeps showing `verified`. The hold has no age limit; a capability
that arrives without a close or a reply on the blocker needs an explicit recheck.

The explicit recheck is the first row so that it overrides every hold below it. A recheck
receipt older than the hold has been superseded by the hold.

The second row does not apply to a brief whose Evidence already records a live FAIL or
BLOCKED: the Evidence verdict holds it (WAIT with a recorded outcome, could-not-check without
one), and an explicit recheck wakes it. See
[Evidence verdict and held state](verifyloop-evidence-verdict.md).

Every held line names the blocker reference, the wake condition and the next actor (the
blocker class decides who acts next: `implementation` is the worker, `check-definition` is the
brief author, `human-action` is a human, `environment` is the operator, `unknown` is the
verifier). The plan ends with one summary line:

```
verify-desk plan: wait=<n> dispatchable=<n> could-not-check=<n>
```

`wait` counts briefs held on an open blocker or awaiting an Evidence PR merge. Briefs held because a read could not be made are
counted under `could-not-check`, never under `wait` or `dispatchable`.

Receipts whose predicate is `referenced-action-completed` or `declared-deadline-reached`
keep their own evaluation, which is unchanged by this rule.

## Flagged briefs with gathered Evidence

The hold rule above does not decide a brief whose gate is `human` or that has any risk answer
`yes`. Such a brief is never flipped by a model. While its Evidence is empty it is dispatched for
Evidence only. Once its Evidence is gathered it stays `awaiting-human`, with one exception: the
recheck receipt.

A flagged brief with gathered Evidence is dispatched again, Evidence-only, when and only when all
of these hold:

- its latest outcome record is a complete `verify-wake-v1` receipt (complete as defined at the
  top of this page) whose predicate is `explicit-recheck-with-reason` and whose
  `recheck_reason` is not empty;
- the receipt's `verifier` field names the verifier App bound in the roster, and its `repo` is
  the scanned root's own repository;
- the brief is not in repair and its Verify table does not need an online lane.

The plan lists it as `DISPATCH-FOR-EVIDENCE` with the reason
`<gate or risk>; recheck: <reason>`, at the local tier, with `evidence-only` authority. The run
records Evidence rows and the outcome record only. It never gains flip authority: the verified
flip, `--check-verified` and the closure audits treat the brief exactly as before.

The receipt keeps dispatching the brief on every pass while it is the latest record. The run's own
outcome record supersedes it. Under `plan --base-queue` the canonical queue can still hold the
item, as it can any other dispatch.

Nothing else moves a flagged brief. No receipt, an incomplete receipt, a recheck receipt
superseded by a newer record, a receipt that names no verifier or repository or any other one, an
unbound verifier role, an unknown root repository, or a wake on another predicate (changed inputs, a
closed blocker) leaves it `awaiting-human`.

## Pending Evidence PRs

The plan joins both single-root and configured-root queue items to open changes through
the same allowlisted verifier-role forge source as blocker reads. A matching brief is
listed as `awaiting-merge #N` only when the change has a pinned, independent verifier author,
a same-repository immutable head, a complete changed-file read, and real Evidence carrying
the exact closed, never-edited, dispatcher-stamped pre-work attestation. Fenced examples,
unrelated briefs, unbound actors and incomplete cross-repository associations establish no hold.

Only the verifier App can author admitted Evidence, so the join filters on the author the
open-change list reports BEFORE any per-change read. A change by any other account (a
worker, the desk, a human, a fork or deleted account) establishes neither a hold nor
could-not-check and is never read further: no such change can withhold a brief from
dispatch, and an unreadable or oversized one cannot fail the read for another item. A
verifier-authored change is then re-read; its file list must be complete, and its author
must match the verifier login and roster-pinned id. Its read, failure included, is made
once per pass. A verifier-authored change whose files cannot be listed may touch any brief,
so it leaves every item it could affect could-not-check unless another change proves a hold.
Missing files, unreadable populations, an unbound verifier login and unverifiable
provenance of a verifier-authored change are could-not-check.
`--no-forge` cannot establish absence of pending Evidence, so its queue is could-not-check.

Without a failed/blocked wake receipt, pending Evidence holds only at its exact attested
source (both sources for a cross-repository run). This is a deliberate choice for pass
outcomes and receipt-less Evidence: neither carries a re-derivable input map, so no
existing evaluator can tell an unrelated `main` commit from a relevant one, and a pending
pass is re-listed once `main` moves rather than held on a guess. Holding passes across
unrelated advancement needs a pass-side wake receipt first; it is out of scope here. With a receipt, the existing writer
re-derives the original observation's input map; narrowed or substituted maps are rejected.
The existing hold evaluator then decides inputs, blocker, deadline, action, explicit recheck
and partial-row wakes. Only the brief's landed Evidence hash is substituted after both
current and pending plans match the attested plan. Other input keys retain their existing
meaning, including the conservative whole-source key for a cross-repository deliverable.
Declared input membership changes also wake. A newer landed outcome supersedes an older
pending receipt. This scheduling state grants no acceptance or lifecycle authority.

Consumers: `cmdPlan` renders the shared `VerifyLoop.SelectQueue` result; its single-root and
multi-root arms join pending Evidence once after scanning. The engine adapter refuses a
pending or unreadable item at `Dispatch`, before interim or native runners. The two explicit
`verdict` executors use the board-only `scanAwaiting` to execute a requested fresh observation;
they do not discover PRs or turn pending scheduling evidence into a verdict. The stream scan
and outcome readers retain their existing board and record responsibilities.
