---
brief: assay:assay:desk-containers:21
title: "`cellctl doctor <cell>` — diagnose every known way a cell gets stuck, name the cause, and offer the fix as one confirmed plan"
why: >-
  Each refusal on 2026-10-14 was correct and each named only itself: a busy lock without its
  holder, an unfinished checkpoint without saying whether its process lived, a full cache
  without saying which records held it, and an installed binary missing a fix already on main.
  Working out the cause took a process listing and the source code every time. `doctor` runs
  every known check at once, names the cause in operator terms, and offers each safe fix in
  one plan the operator confirms at the terminal.
wave: 14
depends: ["desk-containers/15", "desk-containers/18", "desk-containers/20", "desk-containers/23"]
unblocks: ["desk-containers/24"]
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
version: 3
authored: 2026-10-14 by a worker-desk fan-out session (assay:author-brief, opus-5.5; requested by the driver)
sources:
  - "docs/proposals/non-ci-architecture/21-cell-operator-surface.md (added by this PR) — classifies this verb as an interim bridge and names its target owner"
  - "Incident 2026-10-14: `interactive launch: deskkit: advisory lock is held by another process` with no holder named; five `unfinished cadence pass` refusals; `comms last shutdown failed`; go cache at 70.5 GB against a 64 GiB budget pinned by ten consumer records, five from dead sessions; an installed v1.0.41 missing the #2709 fix (6d576a565, merged two minutes after the tag)"
  - "#2880 — reconcile classification (dead/alive/could-not-check by pid + start time) and marker-only orphan stop; doctor calls it, never re-implements it"
  - "#2879 — stale go-cache consumer records; doctor reports them, and once #2879 lands per-record recovery doctor offers it"
  - "desk-containers/20 — `cellop.Inventory`, the single probe set doctor reads"
  - "freshness-checked 2026-10-14 @ 0cb900584 (origin/main) — no doctor verb; `cellctl check` audits launch preconditions, not runtime state"
exec-tier: strong
exec-tier-why: (b) every finding crosses a different store (cadence, comms, cache, locks, pins, tokens) and the fixes reuse three other verbs; (c) offering a fix on a misclassified record is the error tests built on clean fixtures miss
domain: complicated
consumers:
  - "target owner — projection and interaction (explanations, hold reasons, recovery actions) and cell operation (recovery): out-of-scope (this verb is an interim bridge on today's tools, per docs/proposals/non-ci-architecture/21-cell-operator-surface.md)"
  - "tools/desk/cmd/cellctl (new doctor verb): follow-up desk-containers/21 (this brief)"
  - "docs/cellctl.md: follow-up desk-containers/21 (this brief)"
  - "the console cockpit (a doctor panel rendering findings and showing fix plans (read/plan-only)): out-of-scope (the console cockpit lives in a separate repository; follow-up PR there)"
files:
    - tools/desk/cmd/cellctl/doctor.go
    - tools/desk/cmd/cellctl/cobra.go
    - docs/cellctl.md
    - changelog/desk-containers-21-doctor.md
    - tools/desk/cmd/cellctl/doctor_test.go
checks:
  - id: "1"
    class: host
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestDoctorFindings' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: one fixture per finding code produces that code and its evidence
  - id: "2"
    class: host
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestDoctorNeverTouchesAlive' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: an alive or could-not-check record is reported but absent from the fix plan; a mutant that plans a fix for it fails
  - id: "3"
    class: host
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestDoctorApplyRestale' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: a record that comes alive between `--plan` and `--apply` makes the apply refuse `plan-stale`
  - id: 4b
    class: host
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestBareDoctorChangesNothing' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: bare `doctor` on a pseudo-terminal, with every finding fixable, changes nothing and writes no plan (file-tree, `run/plans/` and process-table snapshots unchanged), and prints no plan id; `doctor --apply` off a TTY is refused `not-interactive`
  - id: "4"
    class: host
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestDoctorNonTTYReadOnly' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: off a TTY, plain `doctor` writes nothing (file-tree hash unchanged)
  - id: "5"
    class: model
    tags: [flow, dereference]
    target: 'Reproduce the 2026-10-14 incident on a disposable house cell: start five stub desks, kill their windows, leave a stub background loop carrying the marker, and hold a cell lock with a stale own-cell process; then `cellctl doctor <cell>` (findings only), then `cellctl doctor <cell> --plan` for the plan id, then `cellctl doctor <cell> --apply <plan-id>` on a TTY, typing the plan''s confirm code'
    text: |-
      What to look at: Inject the four faults the row lists, then run `cellctl doctor <cell>`, `--plan`, and `--apply <plan-id>` with the confirm code. Pass: the findings name each injected fault; after the confirm a second `doctor` reports none; `cellctl up <cell>` starts all roles with no prompt.
      findings name each injected fault; after the confirm, a second `doctor` reports none and `cellctl up <cell>` starts all roles with no prompt
  - id: 6j
    class: host
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestDoctorEmitsCellOpV1' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: '`doctor --json` output validates against `schemas/cell-op-v1.json` (planned) and stdout carries nothing else; this brief owns its verb''s adoption of the desk-containers/15 contract'
  - id: "6"
    class: host
    run: statusgen --root . --lint
    expect:
      - {kind: exit, op: ==, value: "0"}
  - id: 6a
    class: host
    run: statusgen --root . --consumers --brief desk-containers/21
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the `consumers:` routing holds against the branch diff
  - id: I1
    class: host
    tags: [flow, mutation]
    run: '(o=$(mktemp) && trap ''rm -f "$o"'' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run ''^TestDoctorDeskInstances$'' > "$o" 2>&1 && grep -F -- ''--- PASS: TestDoctorDeskInstances '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestDoctorDeskInstances \('}
    text: 'Named test executes (zero matching tests is not a pass); Stale repair intent cannot stop a replacement or resume a paused peer; pacing backoff shows the estimated work/target and freshness rather than an exact reserved-slot claim. Mutation: address repairs by role only makes the test fail.'
    unmatched:
      - 'What the test itself contains, which its PASS line does not show: a stale repair intent cannot stop a replacement or resume a paused peer; pacing backoff shows estimated work, target and freshness, not an exact reserved-slot claim'
      - 'Mutation, not run by this command: address repairs by role only; the test must fail'
  - id: F1
    class: model
    target: 'Does check I1 catch the faults that its words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check I1: Mutation: address repairs by role only makes the test fail. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
  - id: F2
    class: model
    target: 'Does check 2 catch the faults that its words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check 2: a mutant that plans a fix for it fails. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
---

# Brief 21 — `cellctl doctor <cell>`

> **Requested amendment — 25 October 2026:** the [desk-instance contract](../../proposals/non-ci-architecture/30-desk-instances-and-rolling-replacement.md) and the Task/Verify additions below amend this unfinished delivery. Earlier singleton/sequential source accounts remain history; unchanged acceptance and gates remain.


## Context
files:
- `tools/desk/cmd/cellctl/doctor.go` (planned), `doctor_test.go` (planned)
- `tools/desk/cmd/cellctl/cobra.go` — register `doctor`
- `docs/cellctl.md` — §doctor with the finding catalogue
- `changelog/desk-containers-21-doctor.md` (planned)

facts:
- **Interim bridge.** doctor is an interim bridge over today's tools. In the target, its findings are the projection domain's 'hold reason and recovery action', exposed through the Cell API, and its fixes are owner actions (runtime coordination for reconcile, cell operation for recovery). It keeps no state that would have to be migrated.
- Findings, each with a stable code, the evidence, and either a fix action or "no automatic fix" plus the exact command:
  - `lock-held`: holder pid, command, start time, and whether the holder is this cell's live supervisor (expected) or a stale own-cell process. The fix is the existing opt-in stale-holder end, only for proven-stale own-cell holders.
  - `cadence-unfinished` / `comms-unfinished`: the fix is #2880's reconcile for that record.
  - `orphan-process`: marker-carrying, re-parented, harness gone (#2880's definition). The fix is #2880's stop.
  - `cache-over-budget` / `cache-stale-record`: bytes, budget, and records with their liveness. The fix is `cache clean`; per-record recover only once #2879 ships it, otherwise "no automatic fix" naming #2879.
  - `binary-behind-pin` / `binary-behind-known-fix`: installed `cellctl version` older than the cell's pin, or a known-fix list naming a later release. The fix is "no automatic fix" naming `upgrade` (desk-containers/23).
  - `token-expired`: a role's minted token past expiry. The fix is "no automatic fix"; the token re-mints on the desk's next verb, so this is informational.
  - `stop-flag-held`: a machine-wide, cell or role stop is set, which is why loops are idle. The fix is "no automatic fix" naming `resume`.
- **Bare `doctor` is read-only, on a TTY or off one.** It prints the findings and what each fix would do, writes no plan and changes nothing. The fix plan comes only from `doctor --plan`, which persists it under the cell's `run/plans/` (desk-containers/15) and prints its id. Fixes apply **only** through `doctor --apply <plan-id>`: on a TTY it shows the plan, the operator types its confirm code (a convenience confirm, not an authorization control), and every fix's precondition evidence is re-measured. Off a TTY, `doctor --apply` is refused `not-interactive` (desk-containers/15 row 8). `doctor --plan` works anywhere.
- `doctor` never kills a process or clears a record that the inventory classes `alive` or could-not-check.
- Exit 0 when there are no findings, 1 when findings remain after the run, 6 when a probe could not check.

## Ground rules
- CLI built on the desktools-v2 Cobra/Viper foundation (desktools-v2 cli-contract.md §7): every new command, verb or launcher this brief adds uses that shared foundation (added 2026-10-18).
- NEVER git push / trigger workflows. Stop at `implemented`.
- Every fix calls an existing verb or #2880's functions; doctor adds no new mutation of its own.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Desk-instance scope — 25 October 2026

Read the [instance contract](../../proposals/non-ci-architecture/30-desk-instances-and-rolling-replacement.md) and refresh affected active claims/PRs before implementation. This is a source-pinned **adapt** handoff from public main `57196d5da`, not evidence of deployment. The Task and Verify additions below carry this owner's delta; unchanged obligations remain.

## Task
1. Implement the finding catalogue over `cellop.Inventory`.
2. Implement bare `doctor` as read-only, and the `doctor --apply` interactive path.
3. Docs (catalogue with codes and fixes); changelog fragment.

- **Instance amendment:** Diagnose instance-specific lease/workspace/UID and desired-population drift plus partial replacement and pacing/backoff observations. Plans bind instance/generation and desired revision; never repair a paused peer by starting it, reclaim another instance or reset a role budget. Retain existing independent precondition remeasurement and plan protections.

## Verify (executable — no prose-only DoD items)

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

## Review
Gate: model. All four risk answers are no: every fix is an existing, already-confirmed mutation, re-verified at apply. The reviewer checks rows 2, 3 and 5.
