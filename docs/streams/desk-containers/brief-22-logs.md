---
brief: assay:assay:desk-containers:22
title: "`cellctl logs <cell> [role] [--lines N]` — read a desk window's recent output from whichever cockpit holds it"
why: >-
  When a desk fails at launch, its error is printed in its own window. In a multi-tab cockpit
  that means opening each tab to find the line. On 2026-10-14, four desks failed with the same
  lock error, and each one had to be read from its own pane. `logs` reads a role's window
  through the cockpit's own API and prints it, for one role or all of them, so the console
  cockpit can show it too.
wave: 12
depends: ["desk-containers/15", "desk-containers/18", "desk-containers/33"]
unblocks: []
effort: S
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
version: 3
authored: 2026-10-14 by a worker-desk fan-out session (assay:author-brief, opus-5.5; requested by the driver)
sources:
  - "docs/proposals/non-ci-architecture/21-cell-operator-surface.md (added by this PR) — classifies this verb as an interim bridge and names its target owner"
  - "Incident 2026-10-14: four role panes each held `cellctl: interactive launch: deskkit: advisory lock is held by another process`, found by reading every pane through the cockpit's pane-read command"
  - "tools/desk/cmd/cellctl/herdr_workspace.go — each cell owns a herdr workspace receipt; role tabs are labelled by role; tmux windows are named by role in session `<cell>-cell`"
  - "freshness-checked 2026-10-14 @ 0cb900584 (origin/main) — no logs verb"
exec-tier: any
domain: clear
consumers:
  - "target owner — projection and interaction (terminals), served through the R7 Cell API: out-of-scope (this verb is an interim bridge on today's tools, per docs/proposals/non-ci-architecture/21-cell-operator-surface.md)"
  - "tools/desk/cmd/cellctl (new logs verb): follow-up desk-containers/22 (this brief)"
  - "docs/cellctl.md: follow-up desk-containers/22 (this brief)"
  - "the console cockpit (the side panel's log view): out-of-scope (the console cockpit lives in a separate repository; follow-up PR there)"
files:
    - tools/desk/cmd/cellctl/logs.go
    - tools/desk/cmd/cellctl/cobra.go
    - docs/cellctl.md
    - changelog/desk-containers-22-logs.md
    - tools/desk/cmd/cellctl/logs_test.go
checks:
  - id: "1"
    class: host
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestLogs' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: stub tmux/herdr binaries record the exact read invocation per cockpit
  - id: "2"
    class: host
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestLogsOwnCellOnly' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: a role tab in another cell's workspace is never read; the call is refused
  - id: "3"
    class: host
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestLogsNeverWrites' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: no send-keys/input call is ever made
  - id: "4"
    class: model
    tags: [flow, dereference, risk-bearing]
    target: '`cellctl logs <cell> worker-desk --lines 20`'
    text: |-
      What to look at: On a live herdr cell run `cellctl logs <cell> worker-desk --lines 20`. Pass: exit 0 and the lines match what the worker-desk tab shows; both are recorded.
      On a live herdr cell:
      output matches what the worker-desk tab shows on screen; record both
  - id: 5j
    class: host
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestLogsEmitsCellOpV1' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: '`logs --json` output validates against `schemas/cell-op-v1.json` (planned) and stdout carries nothing else; this brief owns its verb''s adoption of the desk-containers/15 contract'
  - id: "5"
    class: host
    run: statusgen --root . --lint
    expect:
      - {kind: exit, op: ==, value: "0"}
  - id: 5a
    class: host
    run: statusgen --root . --consumers --brief desk-containers/22
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the `consumers:` routing holds against the branch diff
  - id: I1
    class: host
    tags: [flow, mutation]
    run: '(o=$(mktemp) && trap ''rm -f "$o"'' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run ''^TestLogsDeskInstances$'' > "$o" 2>&1 && grep -F -- ''--- PASS: TestLogsDeskInstances '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestLogsDeskInstances \('}
    text: 'Named test executes (zero matching tests is not a pass); Ambiguous role selector refuses without reading peer logs; exact instance selects only its current surface and wrong UID/foreign cell refuses. Mutation: choose the first role match makes the test fail.'
    unmatched:
      - 'What the test itself contains, which its PASS line does not show: an ambiguous role selector is refused without reading peer logs; an exact instance selects only its current surface; a wrong UID or foreign cell is refused'
      - 'Mutation, not run by this command: choose the first role match; the test must fail'
  - id: F1
    class: model
    target: 'Does check I1 catch the faults that its words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check I1: Mutation: choose the first role match makes the test fail. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
---

# Brief 22 — `cellctl logs`

> **Requested amendment — 25 October 2026:** the [desk-instance contract](../../proposals/non-ci-architecture/30-desk-instances-and-rolling-replacement.md) and the Task/Verify additions below amend this unfinished delivery. Earlier singleton/sequential source accounts remain history; unchanged acceptance and gates remain.


## Context
files:
- `tools/desk/cmd/cellctl/logs.go` (planned), `logs_test.go` (planned)
- `tools/desk/cmd/cellctl/cobra.go` — register `logs`
- `docs/cellctl.md`
- `changelog/desk-containers-22-logs.md` (planned)

facts:
- **Interim bridge.** logs is an interim bridge: it reads today's cockpit panes. In the target, terminal attachment and output are projection-and-interaction concerns served through the Cell API; 'notifications and terminal attachment are not durable ownership'.
- tmux: `tmux capture-pane -p -t <window_id> -S -<N>`, using the window id verified below (role windows are named `<cell>-<role>`, desk-containers/18). herdr: read the pane of the role's tab in the cell's recorded workspace, using herdr's pane-read command (re-check its exact flags against the installed herdr before writing; do not use memory). orca: the terminal's scrollback via orca's read command where one exists, otherwise could-not-check naming the gap.
- Only panes in the cell's own recorded session or workspace are read, never another cell's. Before reading, `logs` re-verifies the same identity binding as desk-containers/18's per-role stop: session, cell-qualified `<cell>-<role>` name, and the harness pid and start time. Any mismatch or stale receipt refuses `surface-identity-mismatch` / `surface-stale`, and nothing is read.
- No role means every role in `ROLES` plus comms, each under a header. `--lines` defaults to 50.
- `--json` returns the desk-containers/15 result with each role's lines in `evidence.lines[]`. An absent window is `state: absent`, not an error.
- Pane text can carry secrets a desk echoed. `logs` prints what is already on the operator's screen and stores nothing.

## Ground rules
- CLI built on the desktools-v2 Cobra/Viper foundation (desktools-v2 cli-contract.md §7): every new command, verb or launcher this brief adds uses that shared foundation (added 2026-10-18).
- NEVER git push / trigger workflows. Stop at `implemented`.
- Read-only: never send keys or input to a pane.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Desk-instance scope — 25 October 2026

Read the [instance contract](../../proposals/non-ci-architecture/30-desk-instances-and-rolling-replacement.md) and refresh affected active claims/PRs before implementation. This is a source-pinned **adapt** handoff from public main `57196d5da`, not evidence of deployment. The Task and Verify additions below carry this owner's delta; unchanged obligations remain.

## Task
1. Implement `logs` for the three cockpits with the ownership check; register; docs; changelog fragment.

- **Instance amendment:** Resolve logs by immutable instance binding and current generation/surface receipt. A role with several instances requires explicit instance selection or an explicitly labelled multi-instance view; never choose the first peer. Validate namespace/Pod UID/container for managed logs and retain caller/cell/custody filtering.

## Verify (executable — no prose-only DoD items)

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

## Review
Gate: model. All four risk answers are no: read-only, and only for panes the cell itself owns. The reviewer checks row 2.
