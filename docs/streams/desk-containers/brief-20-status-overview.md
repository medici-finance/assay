---
brief: assay:assay:desk-containers:20
title: "`cellctl status <cell>` as a cell overview — per-role liveness, model, heartbeat, claims, stop state, plus comms, cache, locks and tool version"
why: >-
  Answering "what is my cell doing?" today takes six commands and a process listing: cadence
  status, comms checkpoints, cache status, lock holders, the dispatch claims, and which
  binary is installed. One `status` that answers all of it, and is also the inventory that
  `doctor`, `gc` and the console cockpit read, removes most of the manual digging from the
  2026-10-14 recovery.
wave: 12
depends: ["desk-containers/15", "desk-containers/16", "desk-containers/33"]
unblocks: ["desk-containers/21", "desk-containers/23", "desk-containers/29"]
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
version: 3
authored: 2026-10-14 by a worker-desk fan-out session (assay:author-brief, opus-5.5; requested by the driver)
sources:
  - "docs/proposals/non-ci-architecture/21-cell-operator-surface.md (added by this PR) — classifies this verb as an interim bridge and names its target owner"
  - "Driver request 2026-10-14: cell-level verbs so an operator does not run things per desk"
  - "Incident 2026-10-14: the recovery needed `cadence status`, the comms checkpoint, `cache status`, `lsof` on the cell's lock files, the dispatch-claim list and `ps` to find two `cellctl` processes holding `.reset.lock` and a scratch task lock"
  - "tools/desk/cmd/cellctl/status.go — house cell: one cadence line per role; scrubbed cell: running/stopped/stale-lock"
  - "freshness-checked 2026-10-14 @ 0cb900584 (origin/main) — status reports no claims, comms, cache, lock holders or version"
exec-tier: any
domain: complicated
consumers:
  - "target owner — projection and interaction, served through the R7 Cell API (authenticated queries; stream `cell-api`, active for implementation): out-of-scope (this verb is an interim bridge on today's tools, per docs/proposals/non-ci-architecture/21-cell-operator-surface.md)"
  - "tools/desk/cmd/cellctl/status.go: follow-up desk-containers/20 (this brief; the existing per-role cadence line stays as the first column set, so current readers keep working)"
  - "tools/desk/internal/cellop (planned) inventory reader: follow-up desk-containers/20 (this brief; doctor and gc reuse it)"
  - "docs/cellctl.md: follow-up desk-containers/20 (this brief)"
  - "the console cockpit (the desk rail and side panel render this document): out-of-scope (the console cockpit lives in a separate repository; follow-up PR there)"
files:
    - tools/desk/cmd/cellctl/status.go
    - tools/desk/internal/cellop/inventory.go
    - docs/cellctl.md
    - changelog/desk-containers-20-status-overview.md
    - tools/desk/cmd/cellctl/status_test.go
checks:
  - id: "1"
    class: host
    run: go -C tools/desk test ./cmd/cellctl/ ./internal/cellop/ -run 'TestStatusOverview|TestInventory' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
  - id: "2"
    class: host
    run: go -C tools/desk test ./internal/cellop/ -run 'TestInventoryNeverTryLocks' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: with a fixture process holding a cell lock, inventory names the holder and never acquires or contends for the lock
  - id: "3"
    class: host
    run: go -C tools/desk test ./internal/cellop/ -run 'TestInventoryNullNotZero' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: an unreadable cache root yields `null` and could-not-check, not 0 bytes
  - id: "4"
    class: host
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestStatusLegacyPrefix' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: the first line per role is byte-identical to the pre-change format
  - id: "5"
    class: model
    tags: [flow, dereference, risk-bearing]
    target: 'On a live cell: `cellctl status <cell> --json`, then check three of its claims by hand (one harness pid with `ps -o lstart=`, one lock holder with `lsof`, the cache bytes against `cellctl cache <cell> status`)'
    text: |-
      What to look at: On a live cell run `cellctl status <cell> --json`, then check one harness pid with `ps -o lstart=`, one lock holder with `lsof`, and the cache bytes against `cellctl cache <cell> status`. Pass: all three match; commands and outputs are recorded.
      all three match. Record the commands and outputs.
  - id: 6j
    class: host
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestStatusEmitsCellOpV1' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: '`status --json` output validates against `schemas/cell-op-v1.json` (planned) and stdout carries nothing else; this brief owns its verb''s adoption of the desk-containers/15 contract'
  - id: "6"
    class: host
    run: statusgen --root . --lint
    expect:
      - {kind: exit, op: ==, value: "0"}
  - id: 6a
    class: host
    run: statusgen --root . --consumers --brief desk-containers/20
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the `consumers:` routing holds against the branch diff
  - id: I1
    class: host
    tags: [flow, mutation]
    run: '(o=$(mktemp) && trap ''rm -f "$o"'' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run ''^TestStatusDeskInstances$'' > "$o" 2>&1 && grep -F -- ''--- PASS: TestStatusDeskInstances '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestStatusDeskInstances \('}
    text: 'Named test executes (zero matching tests is not a pass); Two workers/three reviewers plus paused/draining member appear independently in JSON/human output; unknown occupancy is not zero. Mutation: deduplicate members by role makes the test fail.'
    unmatched:
      - 'What the test itself contains, which its PASS line does not show: two workers, three reviewers and a paused or draining member appear independently in the JSON and the human output; unknown occupancy is not zero'
      - 'Mutation, not run by this command: deduplicate members by role; the test must fail'
  - id: F1
    class: model
    target: 'Does check I1 catch the faults that its words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check I1: Mutation: deduplicate members by role makes the test fail. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
---

# Brief 20 — `cellctl status <cell>` as a cell overview

> **Requested amendment — 25 October 2026:** the [desk-instance contract](../../proposals/non-ci-architecture/30-desk-instances-and-rolling-replacement.md) and the Task/Verify additions below amend this unfinished delivery. Earlier singleton/sequential source accounts remain history; unchanged acceptance and gates remain.


## Context
files:
- `tools/desk/cmd/cellctl/status.go`, `status_test.go`
- `tools/desk/internal/cellop/inventory.go` (planned) — one reader for every probe below, shared with brief 21 and brief 24
- `docs/cellctl.md`
- `changelog/desk-containers-20-status-overview.md` (planned)

facts:
- **Interim bridge.** In the target, cell status is an authenticated Cell API query over projections that carry their revision, watermark and coverage. `cellop.Inventory` and this verb are the interim reader. Its `--json` document is the desk-containers/15 result, so the API can serve the same document. Fields that read today's interim state (cadence checkpoints, flag files) are named as such in `evidence{}`.
- Per role: window present in the recorded cockpit (yes/no/could-not-check); harness pid + process start time; model and harness from the launch record; cadence `running`, `last`, heartbeat age; dispatch claims held by the role's session (count, oldest age); stop state (machine-wide, cell, role, from desk-containers/16).
- Cell rows: comms (checkpoint outcome, gateway pid alive, queued/held counts); go cache (logical bytes vs budget, available vs floor, active consumer records); lock holders (every lock under the cell's `run/` plus `.reset.lock`, with holder pid, command and start time, or "free"); tool version (`cellctl version` vs the pin the cell was booted with, flagging an older binary).
- Read-only. Every probe that cannot measure reports `null` + could-not-check, never a default. The result is `ok` with per-field nulls when probes could not measure; exit 6 only when the cell itself cannot be loaded (the read-verb rule in desk-containers/15).
- Text output keeps today's per-role cadence line first, unchanged, then the new columns. `--json` is the desk-containers/15 result with `evidence{}` carrying every field.
- The probe set is one function, `cellop.Inventory(cell)`, so `doctor` and `gc` never re-measure differently.

## Ground rules
- NEVER git push / trigger workflows. Stop at `implemented`.
- No writes, no lock acquisition. Lock holders are found by inspection (`lsof`-equivalent per platform), never by try-locking.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Desk-instance scope — 25 October 2026

Read the [instance contract](../../proposals/non-ci-architecture/30-desk-instances-and-rolling-replacement.md) and refresh affected active claims/PRs before implementation. This is a source-pinned **adapt** handoff from public main `57196d5da`, not evidence of deployment. The Task and Verify additions below carry this owner's delta; unchanged obligations remain.

## Task
1. Write `cellop.Inventory` with the probes above, each independently could-not-check.
2. Rebuild `status` text and `--json` on it, keeping the existing line as the prefix.
3. Docs; changelog fragment.

- **Instance amendment:** Render /33 instance-aware results: cell/role/name/instance/generation, desired versus observed state, profile, paused/draining predecessors and successor readiness, estimated role occupancy/target, freshness and optional instance refill target. Preserve aggregate and individual unknowns and independent effect/acceptance dimensions. Role-only legacy output is explicitly limited rather than collapsing required instance data.

## Verify (executable — no prose-only DoD items)

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

## Review
Gate: model. All four risk answers are no: read-only. The reviewer checks row 5.
