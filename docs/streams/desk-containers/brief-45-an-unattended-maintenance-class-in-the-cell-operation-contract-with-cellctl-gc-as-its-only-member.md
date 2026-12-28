---
brief: assay:assay:desk-containers:45
title: An unattended maintenance class in the cell-operation contract, with cellctl gc as its only member
why: >-
  Finished desk files pile up on machines nobody tidies. The one command that cleans every kind of
  them acts only when a person confirms it at a terminal. This writes the rules under which that
  command may clean up unattended, removing only finished work, so that a schedule can be built on
  them.
wave: 8
depends: ["desk-containers/15"]
unblocks: ["desk-containers/46"]
effort: M
gate: human
risk: {regulatory: no, customer: no, irreversible: yes, sensitive-data: no}
gate-why: >-
  Today the cell cleanup command deletes only after a person confirms at a terminal. This opens
  that rule for one command, which deletes files that the tool cannot restore, including unpushed
  Git data in finished scratch tasks. The human confirms that the
  class is acceptable, that it is closed to every other command without a new decision, and that
  the desk-session refusal is a mistake guard, not authorization.
decision-trigger: creation
issues: []
schema: brief-v2
version: 1
authored: 2026-12-22 by assay-issue-loop-app (scoped from issue #5371)
sources:
  - "Issue #5371: about 73 GB of scratch on one host, none of it reclaimable that day; the 2026-12-21 scope comment names this work."
  - "Ruling C on issue #7280 (https://github.com/medici-finance/assay/issues/7280#issuecomment-7045128391): the scheduled apply is held until this class is specified."
  - "DR-cell-op-contract: the terminal-only choice this brief amends for one command."
  - "freshness-checked 2026-12-22 @ 631d760dd1 (origin/main): spec/cell-op-v1.md, schemas/cell-op-v1.json, tools/desk/cmd/cellctl/{gc.go,cobra.go,cellop_cli.go,cadence.go,consent_flag_test.go}, tools/desk/cmd/deskwt/{prune.go,prunesingleton.go,claimfree.go,admissionhold.go}, tools/desk/cmd/deskboot/boot.go, tools/desk/internal/cellscratch/store.go, tools/desk/internal/cellcache/maintenance.go. No maintenance class exists."
exec-tier: strong
exec-tier-why: >-
  Yes to (a) the class boundary is a design choice, (b) spec, schema, command tree and four
  documents must agree, and (c) a deletion race can survive tests that only cover the happy path.
domain: complicated
outcome: none
consumers:
  - "spec/cell-op-v1.md: follow-up desk-containers/45 (this brief: the class section and the amended sections)"
  - "schemas/cell-op-v1.json: follow-up desk-containers/45 (this brief: the new reason and the partial description)"
  - "tools/desk/internal/cellop/: follow-up desk-containers/45 (this brief: the reason constant and its schema test)"
  - "tools/desk/cmd/cellctl/: follow-up desk-containers/45 (this brief: the form, its gate and the consent lists)"
  - "tools/desk/cmd/deskwt/: follow-up desk-containers/45 (this brief: the lock, claim and admission re-read before a removal)"
  - "docs/cellctl.md: follow-up desk-containers/45 (this brief: the gc section)"
  - "docs/cellctl-cli-reference.md: follow-up desk-containers/45 (this brief: the new form)"
  - "docs/cellctl-machine-seam.md: follow-up desk-containers/45 (this brief: the class beside the three forms)"
  - "docs/proposals/non-ci-architecture/21-cell-operator-surface.md: follow-up desk-containers/45 (this brief: its two gc table rows)"
  - "the desk supervisor that will call the form: follow-up desk-containers/46 (the schedule)"
  - "the console cockpit, which reads cell-op-v1 results: out-of-scope (separate repository; the new reason value needs a follow-up there)"
files:
    - spec/cell-op-v1.md
    - schemas/cell-op-v1.json
    - tools/desk/cmd/cellctl/gc.go
    - tools/desk/cmd/cellctl/cobra.go
    - tools/desk/cmd/cellctl/cellop_cli.go
    - tools/desk/cmd/cellctl/consent_flag_test.go
    - tools/desk/cmd/cellctl/maintain.go
    - tools/desk/cmd/cellctl/maintain_test.go
    - tools/desk/internal/cellop/
    - tools/desk/cmd/deskwt/prune.go
    - tools/desk/cmd/deskwt/claimfree.go
    - tools/desk/cmd/deskwt/admissionhold.go
    - docs/cellctl.md
    - docs/cellctl-cli-reference.md
    - docs/cellctl-machine-seam.md
    - docs/proposals/non-ci-architecture/21-cell-operator-surface.md
    - docs/streams/decisions/DR-desk-containers-45.md
    - changelog/cellctl-gc-maintain.md
checks:
  - id: "1"
    class: host
    tags: [flow, risk-bearing]
    env: tree
    run: '(o=$(mktemp) && trap ''rm -f "$o"'' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run ''^TestMaintainFlow$'' > "$o" 2>&1 && grep -F -- ''--- PASS: TestMaintainFlow '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestMaintainFlow \('}
    text: Named PASS (planned). The test builds the binary and runs it with no terminal and no marker on a fixture cell that holds a finished and a live scratch task, an over-budget cache, and a merged and a dirty worktree. The finished task and the merged worktree are gone. The live task and the dirty worktree remain. Standard output validates against the schema, with one action per target.
    unmatched:
      - 'Only inside the test, which its PASS line does not show: the built binary runs with no terminal and no marker on the fixture cell; the finished task and the merged worktree are gone, the live task and the dirty worktree remain; standard output validates against the schema with one action for each target.'
      - The implementer creates TestMaintainFlow under this name; it is not in the tree today.
  - id: "2"
    class: host
    env: tree
    run: '(o=$(mktemp) && trap ''rm -f "$o"'' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run ''^TestMaintainRefusals$'' > "$o" 2>&1 && grep -F -- ''--- PASS: TestMaintainRefusals '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestMaintainRefusals \('}
    text: 'Named PASS (planned). Each case removes nothing and names its reason: each of the three desk markers alone; each stop-flag path; an unreadable stop flag; no role; `--maintain` with `--plan`, `--run` or `--apply`; a cell name that is not this cell. `--run` off a terminal still refuses `not-interactive`.'
    unmatched:
      - 'Only inside the test, which its PASS line does not show: each case removes nothing and names its reason: each of the three desk markers alone, each stop-flag path, an unreadable stop flag, no role, `--maintain` with `--plan`, `--run` or `--apply`, and a cell name that is not this cell; `--run` off a terminal still refuses `not-interactive`.'
      - The implementer creates TestMaintainRefusals under this name; it is not in the tree today.
  - id: "3"
    class: host
    tags: [mutation]
    env: tree
    run: '(o=$(mktemp) && trap ''rm -f "$o"'' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run ''^TestMaintainClassClosed$'' > "$o" 2>&1 && grep -F -- ''--- PASS: TestMaintainClassClosed '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestMaintainClassClosed \('}
    text: Named PASS (planned). The real tree passes. A planted second command carrying `--maintain`, a listed command missing from the tree, and a planted widening flag on gc's form are each reported by name.
    unmatched:
      - 'Only inside the test, which its PASS line does not show: the real tree passes; a planted second command with `--maintain`, a listed command missing from the tree and a planted widening flag on the form of gc are each reported by name.'
      - The implementer creates TestMaintainClassClosed under this name; it is not in the tree today.
  - id: "4"
    class: host
    tags: [mutation, risk-bearing]
    env: tree
    run: '(o=$(mktemp) && trap ''rm -f "$o"'' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run ''^TestMaintainRemeasures$'' > "$o" 2>&1 && grep -F -- ''--- PASS: TestMaintainRemeasures '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestMaintainRemeasures \('}
    text: 'Named PASS (planned). With the gate bypassed, an item that is finished when listed and becomes live before removal is kept, for a scratch task and for a worktree. The worktree cases each change one signal after prune''s first read of it: a lock is taken; the dispatch claim is taken again with no lock; a run is recorded in a worktree that had none, with its claim held; a verifier admission is recorded. Each of the lock, claim and admission reads failing at that point also keeps the worktree. Every kept worktree''s skip names its signal. A control worktree with no change is removed.'
    unmatched:
      - 'Only inside the test, which its PASS line does not show: with the gate bypassed, a scratch task and a worktree that become live before removal are kept; each worktree case changes one signal after the first read (a lock, the claim taken again, a run recorded with its claim, a verifier admission); a failed read of the lock, the claim or the admission also keeps it; every skip names its signal; the unchanged control is removed.'
      - The implementer creates TestMaintainRemeasures under this name; it is not in the tree today.
  - id: "5"
    class: host
    env: tree
    run: '(o=$(mktemp) && trap ''rm -f "$o"'' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run ''^TestMaintainPartialFailure$'' > "$o" 2>&1 && grep -F -- ''--- PASS: TestMaintainPartialFailure '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestMaintainPartialFailure \('}
    text: Named PASS (planned). A failing `deskwt` leaves the other targets run and the outcome `partial`. The same holds when the first target is the one that fails. A prune that stood aside for another sweep is `not-run`, and the outcome stays `ok` when nothing failed. When every target fails the outcome is `failed`. The recorded child call carries the role, on `--maintain` and on `--run`.
    unmatched:
      - 'Only inside the test, which its PASS line does not show: a failing `deskwt` leaves the other targets run and the outcome `partial`, also when the first target fails; a prune that stood aside is `not-run` and the outcome stays `ok`; when every target fails the outcome is `failed`; the recorded child call carries the role on `--maintain` and on `--run`.'
      - The implementer creates TestMaintainPartialFailure under this name; it is not in the tree today.
  - id: "6"
    class: host
    tags: [dereference]
    env: tree
    run: '(o=$(mktemp) && trap ''rm -f "$o"'' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run ''^TestMaintainSpecMatches$'' > "$o" 2>&1 && grep -F -- ''--- PASS: TestMaintainSpecMatches '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestMaintainSpecMatches \('}
    text: Named PASS (planned). The table in the spec's Maintenance class section equals the code's list, and the reason enum in the schema, the reasons listed in the spec's §2 and the reasons the code can emit are the same set. A planted extra table row fails, and so does a reason removed from §2 alone.
    unmatched:
      - 'Only inside the test, which its PASS line does not show: the table of the spec equals the list in the code; the reasons in the schema, in section 2 of the spec and in the code are the same set; a planted extra table row fails, and so does a reason removed from section 2 alone.'
      - The implementer creates TestMaintainSpecMatches under this name; it is not in the tree today.
  - id: "7"
    class: host
    env: tree
    run: 'grep -nH -F -- ''--maintain'' spec/cell-op-v1.md && grep -nH -F -- ''--maintain'' docs/cellctl.md && grep -nH -F -- ''--maintain'' docs/cellctl-cli-reference.md && grep -nH -F -- ''--maintain'' docs/cellctl-machine-seam.md && grep -nH -F -- ''--maintain'' docs/proposals/non-ci-architecture/21-cell-operator-surface.md && grep -E ''^ruling: "https://github.com/medici-finance/assay/issues/[0-9]+#issuecomment-[0-9]+"$'' docs/streams/decisions/DR-desk-containers-45.md'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^spec/cell-op-v1\.md:[0-9]+:.*--maintain'}
      - {kind: stdout, op: regex, value: '(?m)^docs/cellctl\.md:[0-9]+:.*--maintain'}
      - {kind: stdout, op: regex, value: '(?m)^docs/cellctl-cli-reference\.md:[0-9]+:.*--maintain'}
      - {kind: stdout, op: regex, value: '(?m)^docs/cellctl-machine-seam\.md:[0-9]+:.*--maintain'}
      - {kind: stdout, op: regex, value: '(?m)^docs/proposals/non-ci-architecture/21-cell-operator-surface\.md:[0-9]+:.*--maintain'}
      - {kind: stdout, op: regex, value: '(?m)^ruling: "https://github\.com/medici-finance/assay/issues/[0-9]+#issuecomment-[0-9]+"$'}
    text: 'Every grep matches: each of the five documents names the form, and the decision record carries its `ruling:` line. On base none of them names the form, so the first grep fails.'
    unmatched:
      - 'That the linked comment is the ruling of the driver: the reviewer opens it.'
  - id: "8"
    class: host
    env: tree
    run: grep -n -F 'Maintenance class' spec/cell-op-v1.md && statusgen --root . --consumers --brief desk-containers/45 --delivery "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA"
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^[0-9]+:.*Maintenance class'}
      - {kind: stdout, op: regex, value: '(?m)^summary: 10 corroborated, 0 disproved, 1 unchecked\b'}
      - {kind: exit, op: unknown, value: "2"}
    text: The spec section is found (red on base), and the summary reads `10 corroborated, 0 disproved, 1 unchecked`. The one UNCHECKED obligation is the `out-of-scope` console entry.
    unmatched:
      - 'That the one unchecked entry is the console entry marked out of scope: the reviewer confirms it.'
  - id: F1
    class: model
    target: 'Do checks 3 and 6 catch the faults that their words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check 3: A planted second command carrying `--maintain`, a listed command missing from the tree, and a planted widening flag on gc''s form are each reported by name. Check 6: A planted extra table row fails, and so does a reason removed from §2 alone. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
---

# Brief 45 — An unattended maintenance class in the cell-operation contract, with cellctl gc as its only member

## Context

files: `spec/cell-op-v1.md`, `schemas/cell-op-v1.json`,
`tools/desk/cmd/cellctl/{gc.go,cobra.go,cellop_cli.go,consent_flag_test.go}`,
`tools/desk/cmd/cellctl/maintain.go` (planned),
`tools/desk/cmd/cellctl/maintain_test.go` (planned), `tools/desk/internal/cellop/`,
`tools/desk/cmd/deskwt/{prune.go,claimfree.go,admissionhold.go}`,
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
  part. §10 makes the terminal refusal a conformance item. §6 opens "Every state-changing
  invocation requires stdin and stdout to be terminals", with no exception, and §2 lists the
  reasons and defines `partial` in prose. §5 lets `up` and `down` run off a terminal.
  `DR-cell-op-contract` records the terminal choice, because any same-account process could apply
  without even the mistake guard.
- **What already deletes unattended.** Every desk supervisor sweeps scratch, every 6 hours by
  default (`scratch_maintain.go`). Supervisors in cadence mode also trim the Go cache between
  passes. Every desk boot runs `deskwt prune` once (`tools/desk/cmd/deskboot/boot.go`), and an
  operator can install a host timer that runs `deskwt prune --interval` (`tools/desk/README.md`,
  "The prune loop"). None of these goes through `cellctl gc`.
- **What gc does.** `cellctl gc <cell>` is a dry run over three kinds of target: `scratch`,
  `go-cache` and one `worktrees:<root>` per checkout (`gc.go`, `gcTargets`). `--run` and `--apply`
  change state on a terminal only, through `gcApplyAction`.
- **What each target keeps and deletes.** None of them needs a person present to be correct.
  - `cellscratch` sweeps under a maintenance lease and keeps a live task. Git data in scratch is
    disposable (`docs/cellctl-scratch.md`, "Git data in scratch is disposable"): an acknowledged
    task goes whole, and a finished task never acknowledged loses its work directory after 24
    hours, unpushed commits included.
  - `cellcache` takes its own locks and re-validates before it removes.
  - `deskwt prune` keeps a worktree that is locked, current, unmerged, claimed by a dispatched run,
    recently admitted for verification, or has uncommitted changes to tracked files. Its clean
    check ignores untracked files, so an untracked or git-ignored file in a merged worktree is
    deleted with it. Its exclusive lock only stops a second sweep: `prunesingleton.go` calls it an
    efficiency mechanism, never a safety control, and dispatch does not take it. It also retires an exited review
    checkout whose head is published, merged or not (`reviewretire.go`), and deletes local branches
    whose content is proven to be on main (`branchgc.go`).
- **Prune reads three "in use" signals early.** The ordinary removal reads none of them again, so
  a change later in the same sweep is not seen:
  - the worktree lock list (`prune.go`, `lockedWorktrees`), read before the candidate loop;
  - the verifier admissions (`admissionhold.go`, `verifierAdmissions`), read once per sweep;
  - the dispatch claims (`claimfree.go`, `claimFor`), answered from one listing per repository per
    sweep. `claimStillFree` in the same file reads a fresh listing. The dead-session removal, review
    retirement and `deskwt remove` call it; the ordinary removal, which this form uses, does not.
  Dispatching into an existing home takes the claim and does not lock the worktree, so a lock
  re-read alone would miss it.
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
CLI adapter; removal rules stay in `cellscratch`, `cellcache` and `deskwt`. The one change there
makes `deskwt prune` stricter (Task 4). Task 2 and Verify rows 2 and 4 hold that boundary.

design-fit:
  owner: `spec/cell-op-v1.md` (it owns which invocations may change state, and how); cellctl implements it
  contract: none (it amends cell-op-v1 in place)
  retires: [the "off a terminal gc is plan-only" rule for this one form, the empty role on the worktrees apply]
  weight: verbs +0, flags +1 (`--maintain`), refusal reasons +1 (`stopped`), spec sections +1, class entries +1
  why-add: The terminal path cannot serve an unattended supervisor, and widening `--apply` would open every verb that uses it. A separate, closed form keeps the terminal rule intact for all of them. Removing the hold without a class was considered and is what the ruling forbids.

**Single point of failure.** Who may start the form is not a control: any process under the
operator's account can run it, as it can run `rm`. The design therefore depends on two things
that fail for different reasons: the form can only name finished work (no flag widens it), and
each target checks again, at the moment it removes, that the item has not come back into use.
Scratch and the build cache do that under their own locks; worktrees do it by reading the lock,
the claim and the admission afresh (Task 4). Prune's own exclusive lock is not part of this
argument. Verify rows 3 and 4 break the two one at a time.

## Read first

- `spec/cell-op-v1.md` §1, §2 and §§5 to 10.
- `docs/streams/decisions/DR-cell-op-contract.md`: this brief amends one of its choices.
- `tools/desk/cmd/cellctl/gc.go` in full, and `consent_flag_test.go`.
- Related, not needed to start: `desk-containers/24` (the gc verb), `desk-containers/46` (the schedule).

## Human decision

Desk windows leave finished temporary folders, build caches and git worktrees on the machine. One
cleanup command covers all three, but it deletes nothing unless a person runs it at a terminal and
types a confirmation. An earlier ruling held any scheduled run of that command until the rules for
it were written down. This decision is whether to accept those rules.

Some cleanup already runs with nobody watching. Every desk window clears finished temporary folders
every six hours. Windows that work in timed passes also trim the build cache, and each desk clears
finished worktrees once when it starts. Between starts, worktrees are cleared only on a machine
where an operator has installed a separate timer for it. A window left open for a person never
trims the build cache.

The proposed rules:

- A closed list of unattended maintenance commands. It has one entry: the cleanup command.
  Adding a second entry needs a new recorded decision.
- The unattended form removes only work each cleaner already treats as finished, and re-checks
  each item just before it removes it. For a worktree, that second check is whether it has been
  locked, taken by a new run or admitted for verification since the pass began; if that cannot be
  read, the worktree stays. An instant remains between the check and the deletion. No option widens
  what may be removed.
- It takes one cell. Worktrees are cleared for each code checkout that cell uses, so if two cells
  share a checkout, one cell's run covers both. The other cell's own stop flag does not hold that
  run.
- It obeys the stop flags, and it refuses when started from inside a desk session.
- It writes a record of what it removed.

What each cleaner deletes, by its existing rules:
- **Temporary folders:** a finished task's folder goes, with any Git data in it. Commits that were
  never pushed go too. A task that ended cleanly can go at the next cleanup; one that failed, or
  was never signed off, loses its working files after 24 hours. A task still running is kept.
- **Worktrees:** one is removed only when its commits are merged and no tracked file has changed.
  An untracked or ignored file left in a merged worktree, such as local settings or test output,
  is deleted with it. Unmerged commits, changed tracked files, locked worktrees and worktrees a
  current run holds are kept. The same cleaner removes two more things. A finished review's
  checkout goes once the review has been handed over and the commit it was reading is published,
  even if that commit is not merged. A local branch goes only when everything on it is already on
  the main branch.
- **Build cache:** entries over the size limit go. They can be rebuilt.

What this gives up: this command no longer needs a person at a terminal. The desk-session refusal
guards against mistakes; it is not authorization. A program running under the operator's account
could start the cleanup, and could equally delete the files itself. The tool cannot restore what
it deletes.

Accepting this does not start any schedule. That is a separate decision.

Options:
1. **Accept the class with cleanup as its only member (recommended)** — the rules are written into
   the contract, the command gains the unattended form, and scheduling work can follow.
2. **Keep cleanup at a terminal only** — nothing changes. Today's partial cleanup goes on, clearing
   worktrees between desk starts still needs the separate timer or a person, and the scheduling work is withdrawn.

Default if no answer: none — blocks until answered

## Ground rules

- Authoring this brief implements nothing. Implementation is a draft PR on its own branch, opened
  only after the human has chosen option 1.
- Never push to main, trigger a workflow or run a mutating infrastructure command.
- Tests use temporary cells, scratch roots, caches and repositories. None touches the operator's
  real cell or caches.
- Do not weaken a removal rule in `cellscratch`, `cellcache` or `deskwt`. If a step seems to need
  that, stop and report NEEDS_CONTEXT. The re-reads in Task 4 (lock, claim and
  admission) make prune stricter and are intended; make no other change to these rules.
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
   - what it never skips: the second check of each item immediately before it is removed, the
     `desk-session` refusal, the stop flags, the one-cell scope and the result document;
   - the plain statement that the `desk-session` refusal is a mistake guard and not authorization.

   Then amend §1, §2, §5, §6, §8, §9 and §10 so none of them contradicts it. In §2, add `stopped`
   to the list of reasons, and define the outcomes of a class run as Task 5 states them. The
   schema's `outcome` description defines `partial` as a later action failing: change it with §2,
   so that both allow the failure in either order. In §6,
   exempt the class from the opening terminal sentence and from the plan, confirm and consume
   steps. API apply and approval-based apply stay deferred.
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
     `--apply` too. Change the ordinary removal in `deskwt prune` to read three things
     again, after the `before_remove` hook and immediately before the delete:
     - the worktree's lock state;
     - the run key the worktree records now, and that key's dispatch claim from a fresh listing
       (`claimStillFree`), never from the sweep's cached one;
     - the worktree's verifier admission.

     Any of them showing the worktree in use keeps it, and so does any that cannot be read. The
     skip names which one. A worktree that still records no run key has no claim to read. This
     costs one claim listing per removed worktree, which is accepted.
5. **Report.** Emit one `cell-op-v1` result with one action per target, naming each item removed.
   - A target that had nothing to do is `ok`. A prune that stood aside because another sweep holds
     its lock, or has just finished, is `not-run`, with that reason in `detail`.
   - The outcome is `ok` when no target failed; a `not-run` target does not change that. It is
     `partial` when at least one target failed and at least one was `ok`, in either order, and
     `failed` when at least one failed and none was `ok`.
6. **Hold the class closed.** Extend `consent_flag_test.go` with a `maintenanceClass` list beside
   `cellopEnumerated`. The tree walk fails on any command that carries `--maintain` outside the
   list, on any listed command that does not exist, and on a list longer than the spec's table.
   `approvalNames` stays forbidden everywhere.
7. **Documents.** Update `docs/cellctl.md` (the gc section), `docs/cellctl-cli-reference.md`,
   `docs/cellctl-machine-seam.md`, amendment 21's two gc table rows (`Continuing operations` and
   `gc`), the gc help text and the `gc.go` header comment. Each must stop saying that an off-terminal gc is plan-only, and must say that
   nothing schedules this form yet.

## Interface contract

- `cellctl gc <cell> --role <role> --maintain [--json]` is the only form in the maintenance class.
  `up` and `down` keep their existing off-terminal rule, and the supervisors' own scratch and
  cache maintenance is unchanged by this brief.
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
| The spec says one thing and the code another | row 6 for the class table and the reasons; the terminal wording in §6 is review-only |
| A document still tells operators that cleanup needs a terminal | row 7 shows each names the form; stale wording is review-only |
| The class ships without a real human ruling | row 7 checks the link's shape; `statusgen --corroborate` in CI reads the comment |

## Evidence
<!-- appended at implementation time: one row per Verify item, filled by someone who did NOT implement. -->

## Review
Gate: human (from frontmatter). The reviewer records the verdict and date.
