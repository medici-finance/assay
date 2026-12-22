---
brief: assay:assay:desk-containers:45
title: An unattended maintenance class in the cell-operation contract, with cellctl gc as its only member
why: >-
  Finished desk files pile up until the disk is nearly full and new work is refused (about 73 GB
  on one host), because the cleanup command only acts when a person confirms it at a terminal.
  This writes the rules under which that one command may clean up unattended, removing only
  finished work, so that a schedule can be built on them.
wave: 8
depends: ["desk-containers/15"]
unblocks: ["desk-containers/46"]
effort: M
gate: human
risk: {regulatory: no, customer: no, irreversible: yes, sensitive-data: no}
gate-why: >-
  Today no cell operation may change state without a person at a terminal. This opens that rule
  for one command, which deletes files that the tool cannot restore. The human confirms that the
  class is acceptable, that it is closed to every other command without a new decision, and that
  the desk-session refusal is a mistake guard, not authorization.
decision-trigger: creation
issues: []
schema: brief-v2
version: 1
authored: 2026-12-22 by assay-issue-loop-app (scoped from issue #5371)
sources:
  - "Issue #5371: finished desk scratch, caches and worktrees fill the disk; the 2026-12-21 scope comment names this work."
  - "Ruling C on issue #7280 (https://github.com/medici-finance/assay/issues/7280#issuecomment-7045128391): the scheduled apply is held until this class is specified."
  - "DR-cell-op-contract: the terminal-only choice this brief amends for one command."
  - "freshness-checked 2026-12-22 @ 631d760dd1 (origin/main): spec/cell-op-v1.md, schemas/cell-op-v1.json, tools/desk/cmd/cellctl/{gc.go,cobra.go,cellop_cli.go,cadence.go,consent_flag_test.go}, tools/desk/cmd/deskwt/prunesingleton.go, tools/desk/internal/cellcache/maintenance.go. No maintenance class exists."
exec-tier: strong
exec-tier-why: >-
  Yes to (a) the class boundary is a design choice, (b) spec, schema, command tree and four
  documents must agree, and (c) a deletion race can survive tests that only cover the happy path.
domain: complicated
outcome: none
consumers:
  - "spec/cell-op-v1.md: follow-up desk-containers/45 (this brief: the class section and the amended sections)"
  - "schemas/cell-op-v1.json: follow-up desk-containers/45 (this brief: the new reason)"
  - "tools/desk/internal/cellop/: follow-up desk-containers/45 (this brief: the reason constant and its schema test)"
  - "tools/desk/cmd/cellctl/: follow-up desk-containers/45 (this brief: the form, its gate and the consent lists)"
  - "docs/cellctl.md: follow-up desk-containers/45 (this brief: the gc section)"
  - "docs/cellctl-cli-reference.md: follow-up desk-containers/45 (this brief: the new form)"
  - "docs/cellctl-machine-seam.md: follow-up desk-containers/45 (this brief: the class beside the three forms)"
  - "docs/proposals/non-ci-architecture/21-cell-operator-surface.md: follow-up desk-containers/45 (this brief: the gc paragraph)"
  - "the desk supervisor that will call the form: follow-up desk-containers/46 (the schedule)"
  - "the console cockpit, which reads cell-op-v1 results: out-of-scope (separate repository; the new reason value needs a follow-up there)"
---

# Brief 45 — An unattended maintenance class in the cell-operation contract, with cellctl gc as its only member

## Context

files: `spec/cell-op-v1.md`, `schemas/cell-op-v1.json`,
`tools/desk/cmd/cellctl/{gc.go,cobra.go,cellop_cli.go,consent_flag_test.go}`,
`tools/desk/cmd/cellctl/maintain.go` (planned),
`tools/desk/cmd/cellctl/maintain_test.go` (planned), `tools/desk/internal/cellop/`,
`docs/cellctl.md`, `docs/cellctl-cli-reference.md`, `docs/cellctl-machine-seam.md`,
`docs/proposals/non-ci-architecture/21-cell-operator-surface.md`,
`docs/streams/decisions/DR-desk-containers-45.md` (planned),
`changelog/cellctl-gc-maintain.md` (planned).

facts (freshness-checked 2026-12-22 @ 631d760dd1):

- **The hold.** The 2026-11-20 ruling on issue #7280 reads "C — ship cellctl gc as dry-run only;
  hold the scheduled --apply until a non-interactive maintenance class is specified in
  cell-op-v1." `gc.go`'s header comment repeats it. No such class exists in the spec today.
- **What the spec says now.** §5 refuses every state-changing invocation off a terminal, "any
  future `--apply`" included. §8: "There is no `--yes` and no flag that skips the confirm, the
  re-measure or the consume." §9 lists "any non-interactive or API apply" as not to be built in
  part. §10 makes the terminal refusal a conformance item. `DR-cell-op-contract` records the same
  choice, because any same-account process could apply without even the mistake guard.
- **What gc does.** `cellctl gc <cell>` is a dry run over three kinds of target: `scratch`,
  `go-cache` and one `worktrees:<root>` per checkout (`gc.go`, `gcTargets`). `--run` and `--apply`
  change state on a terminal only, through `gcApplyAction`.
- **The targets already protect live work.** `cellscratch` sweeps under a maintenance lease and
  keeps a live task. `cellcache` takes its own locks and re-validates before it removes.
  `deskwt prune` takes an exclusive lock and applies its safety gates (locked, dirty, unpushed,
  unmerged, current) to each worktree. None of them needs a person present to be correct.
- **A gap in apply.** The dry run passes the role to `deskwt prune`; `gcApplyAction` passes an
  empty role (`gc.go`, the `worktrees:` case).
- **The gates.** `gateStateChanging` (`cellop_cli.go`) refuses `not-interactive`, then
  `desk-session` when `ASSAY_CELL`, `DESK_LOOP` or `DESK_SESSION` is set. Stop flags are read by
  `cadenceGuard(role)` (`cadence.go`).
- **The tests that hold the line.** `consent_flag_test.go` keeps `cellopEnumerated`,
  `cellopConsentNames`, `cellopConsentCarveOuts` and `approvalNames`. `TestNoApprovalSurface`,
  `TestOneApplyPath` and `TestConsentTreeChecks` walk the command tree with them.
- **Schema.** The `reason` enum in `schemas/cell-op-v1.json` has no value for "a stop flag is set".

layering: no new component. The class is a second gate beside `gateStateChanging` in the existing
CLI adapter; removal rules stay in `cellscratch`, `cellcache` and `deskwt`, which this brief does
not change. Task 2 and Verify rows 2 and 4 hold that boundary.

design-fit:
  owner: `spec/cell-op-v1.md` (it owns which invocations may change state, and how); cellctl implements it
  contract: none (it amends cell-op-v1 in place)
  retires: [the "off a terminal gc is plan-only" rule for this one form, the empty role on the worktrees apply]
  weight: verbs +0, flags +1 (`--maintain`), refusal reasons +1 (`stopped`), spec sections +1, class entries +1
  why-add: The terminal path cannot serve an unattended supervisor, and widening `--apply` would open every verb that uses it. A separate, closed form keeps the terminal rule intact for all of them. Removing the hold without a class was considered and is what the ruling forbids.

**Single point of failure.** Who may start the form is not a control: any process under the
operator's account can run it, as it can run `rm`. The design therefore depends on two things
that fail for different reasons: the form can only name finished work (no flag widens it), and
each target re-checks liveness under its own lock at the moment it removes. Verify rows 3 and 4
break them one at a time.

## Read first

- `spec/cell-op-v1.md` §1 and §§5 to 10.
- `docs/streams/decisions/DR-cell-op-contract.md`: this brief amends one of its choices.
- `tools/desk/cmd/cellctl/gc.go` in full, and `consent_flag_test.go`.
- Related, not needed to start: `desk-containers/24` (the gc verb), `desk-containers/46` (the schedule).

## Human decision

Desk windows leave finished temporary folders, build caches and git worktrees on the machine. The
cleanup command removes only finished ones, but it changes nothing unless a person runs it at a
terminal and types a confirmation. On one busy host about 73 GB built up and new work was refused
because the disk was nearly full. An earlier ruling held any unattended cleanup until the rules
for it were written down. This decision is whether to accept those rules.

The proposed rules:

- A closed list of unattended maintenance commands. It has one entry: the cleanup command.
  Adding a second entry needs a new recorded decision.
- The unattended form removes only work each cleaner already treats as finished, and re-checks
  each item at the moment it removes it. No option widens that.
- It works on one cell only, it obeys the stop flags, and it refuses when started from inside a
  desk session.
- It writes a record of what it removed.

What this gives up: today no cell operation can change state without a person at a terminal.
After this, one can. The desk-session refusal guards against mistakes; it is not authorization.
A program running under the operator's account could start the cleanup, and could equally delete
the files itself. A deleted worktree or cache is not recoverable from the tool, although the
cleaners keep anything uncommitted, unpushed or unmerged.

Accepting this does not start any schedule. That is a separate decision.

Options:
1. **Accept the class with cleanup as its only member (recommended)** — the rules are written into
   the contract, the command gains the unattended form, and scheduling work can follow.
2. **Keep cleanup at a terminal only** — nothing changes. Disk use stays a manual chore, and the
   scheduling work is withdrawn.

Default if no answer: none — blocks until answered

## Ground rules

- Authoring this brief implements nothing. Implementation is a draft PR on its own branch, opened
  only after the human has chosen option 1.
- Never push to main, trigger a workflow or run a mutating infrastructure command.
- Tests use temporary cells, scratch roots, caches and repositories. None touches the operator's
  real cell or caches.
- Do not weaken a removal rule in `cellscratch`, `cellcache` or `deskwt`. If a step seems to need
  that, stop and report NEEDS_CONTEXT.
- `--run`, `--apply` and every other verb keep their terminal rule and their existing tests.
- Stop at `implemented`; a non-implementer verifies.

## Task

1. **Record the ruling.** Land `docs/streams/decisions/DR-desk-containers-45.md` (planned) with the human's
   own comment as `ruling:`. It amends `DR-cell-op-contract` for this one class and says so; do
   not edit that record's text.
2. **Specify the class.** Add a section "Maintenance class" to `spec/cell-op-v1.md` with:
   - the closed list, as a table with one row: `cellctl gc <cell> --role <role> --maintain`;
   - the admission rule: a new row needs its own decision record;
   - what the class skips: the terminal test, the stored plan, the typed confirm and the consume;
   - what it never skips: the re-measure of each item under the target's own lock, the
     `desk-session` refusal, the stop flags, the one-cell scope and the result document;
   - the plain statement that the `desk-session` refusal is a mistake guard and not authorization.

   Then amend §1, §5, §8, §9 and §10 so none of them contradicts it. API apply and
   approval-based apply stay deferred.
3. **Add the gate.** In `maintain.go`, declare the class as one list in code and a
   `gateMaintenance` that runs before the verb loads anything. In order, it refuses:
   `desk-session` when a marker is set, and `stopped` (a new reason) when `cadenceGuard(role)`
   finds a stop flag. A flag it cannot read refuses as could-not-check, never as clear. An
   invocation outside the list keeps `gateStateChanging`.
4. **Add the form.** `cellctl gc <cell> --role <role> --maintain [--json]`. `--role` is required.
   It is exclusive with `--plan`, `--run` and `--apply`, and it takes no path, age, size or force
   option. It runs every target in turn; one target's failure is recorded and does not stop the
   next. For each target:
   - `scratch`: open the store with `cellscratch.OpenMaintenance` and sweep with the cell's own policy.
   - `go-cache`: `cellcache.Maintain`, which skips the walk when its accounting is fresh.
   - `worktrees:<root>`: `deskwt prune` as today, with the role passed. Pass it on `--run` and
     `--apply` too. A prune that skipped because another sweep holds its lock, or has just
     finished, is reported as skipped, not failed.
5. **Report.** Emit one `cell-op-v1` result with one action per target, naming each item removed.
   The outcome is `ok`, `partial` when some targets failed, or `failed` when all did.
6. **Hold the class closed.** Extend `consent_flag_test.go` with a `maintenanceClass` list beside
   `cellopEnumerated`. The tree walk fails on any command that carries `--maintain` outside the
   list, on any listed command that does not exist, and on a list longer than the spec's table.
   `approvalNames` stays forbidden everywhere.
7. **Documents.** Update `docs/cellctl.md` (the gc section), `docs/cellctl-cli-reference.md`,
   `docs/cellctl-machine-seam.md`, amendment 21's gc paragraph, the gc help text and the `gc.go`
   header comment. Each must stop saying that an off-terminal gc is plan-only, and must say that
   nothing schedules this form yet.

## Interface contract

- `cellctl gc <cell> --role <role> --maintain [--json]` is the only unattended state-changing form.
- Results are `cell-op-v1`. A refused run removes nothing and carries `desk-session` or `stopped`.
- `desk-containers/46` calls the form as a child process and reads the result. It adds no second
  removal path.

## Definition of Done

- The spec, the schema, the code's class list and the documents agree.
- Verify rows 1 to 8 pass and each is red on the delivery's base.
- The existing consent, gc, scratch, cache and prune tests pass unchanged, except the lists that
  Task 6 extends.

## Verify

Rows 1 to 7 are planned tests: each must be red on the base because the test does not exist there.
Exit statuses inside a test are asserted by that test.

| # | Class | Env | Command | Expect |
|---|---|---|---|---|
| 1 | check +flow | tree | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run '^TestMaintainFlow$' > "$o" 2>&1 && grep -F -- '--- PASS: TestMaintainFlow ' "$o")` | Named PASS (planned). The test builds the binary and runs it with no terminal and no marker on a fixture cell that holds a finished and a live scratch task, an over-budget cache, and a merged and a dirty worktree. The finished task and the merged worktree are gone. The live task and the dirty worktree remain. Standard output validates against the schema, with one action per target. |
| 2 | check | tree | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run '^TestMaintainRefusals$' > "$o" 2>&1 && grep -F -- '--- PASS: TestMaintainRefusals ' "$o")` | Named PASS (planned). Each case removes nothing and names its reason: each of the three desk markers alone; each stop-flag path; an unreadable stop flag; no role; `--maintain` with `--plan`, `--run` or `--apply`; a cell name that is not this cell. `--run` off a terminal still refuses `not-interactive`. |
| 3 | check +mutation | tree | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run '^TestMaintainClassClosed$' > "$o" 2>&1 && grep -F -- '--- PASS: TestMaintainClassClosed ' "$o")` | Named PASS (planned). The real tree passes. A planted second command carrying `--maintain`, a listed command missing from the tree, and a planted widening flag on gc's form are each reported by name. |
| 4 | check +mutation | tree | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run '^TestMaintainRemeasures$' > "$o" 2>&1 && grep -F -- '--- PASS: TestMaintainRemeasures ' "$o")` | Named PASS (planned). With the gate bypassed, an item that is finished when listed and becomes live before removal is kept, for a scratch task and for a worktree. |
| 5 | check | tree | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run '^TestMaintainPartialFailure$' > "$o" 2>&1 && grep -F -- '--- PASS: TestMaintainPartialFailure ' "$o")` | Named PASS (planned). A failing `deskwt` leaves the other targets run and the outcome `partial`. A prune skipped by its own lock is reported skipped. The recorded child call carries the role, on `--maintain` and on `--run`. |
| 6 | check +dereference | tree | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run '^TestMaintainSpecMatches$' > "$o" 2>&1 && grep -F -- '--- PASS: TestMaintainSpecMatches ' "$o")` | Named PASS (planned). The table in the spec's Maintenance class section equals the code's list, and the reason enum in the schema equals the reasons the code can emit. A planted extra table row fails. |
| 7 | check | tree | `grep -n -F -- '--maintain' spec/cell-op-v1.md && grep -n -F -- '--maintain' docs/cellctl.md && grep -n -F -- '--maintain' docs/cellctl-cli-reference.md && grep -n -F -- '--maintain' docs/cellctl-machine-seam.md && grep -n -F -- '--maintain' docs/proposals/non-ci-architecture/21-cell-operator-surface.md && grep -E '^ruling: "https://github.com/medici-finance/assay/issues/[0-9]+#issuecomment-[0-9]+"$' docs/streams/decisions/DR-desk-containers-45.md` | Every grep matches: each of the five documents names the form, and the decision record carries its `ruling:` line. On base none of them names the form, so the first grep fails. |
| 8 | check | tree | `grep -n -F 'Maintenance class' spec/cell-op-v1.md && statusgen --root . --consumers --brief desk-containers/45 --delivery "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA"` | The spec section is found (red on base), and the summary reads `9 corroborated, 0 disproved, 1 unchecked`. The one UNCHECKED obligation is the `out-of-scope` console entry. |

The wording of the amended spec sections, and whether the documents still imply the old rule
somewhere, are the reviewer's to judge; no row can prove them.

## Pre-mortem

| Failure mode of the work | Caught by |
|---|---|
| The form deletes something a desk is using | rows 1 and 4 |
| A second command quietly joins the class | row 3 |
| A later flag widens what may be removed | row 3 |
| The terminal rule for `--run` or `--apply` is loosened by accident | row 2 |
| A stop flag is set and cleanup runs anyway | row 2 |
| One broken checkout stops cleanup of everything else | row 5 |
| The spec says one thing and the code another | row 6 |
| A document still tells operators that cleanup needs a terminal | row 7 shows each names the form; stale wording is review-only |
| The class ships without a real human ruling | row 7 checks the link's shape; `statusgen --corroborate` in CI reads the comment |

## Evidence
<!-- appended at implementation time: one row per Verify item, filled by someone who did NOT implement. -->

## Review
Gate: human (from frontmatter). The reviewer records the verdict and date.
