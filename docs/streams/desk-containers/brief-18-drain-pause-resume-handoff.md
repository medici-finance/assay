---
brief: assay:assay:desk-containers:18
title: "`cellctl drain|pause|resume <cell> [role...]` — CLI adapter onto the runner-lifecycle drain/pause/resume transitions and the handoff record, implemented on today's stop flags and cadence as the interim mechanism"
why: >-
  Closing desk windows by hand kills whatever the desks were doing. Agents die mid-task, their
  claims sit held until they time out, the cadence checkpoints are left "unfinished", and the
  next session starts with no idea what the last one was in the middle of. In the target
  architecture, draining, pausing, resuming and handing off are states and transitions of the
  one runner lifecycle contract. This brief gives the operator those transitions now, as
  `cellctl` verbs that are adapters onto the transition vocabulary, running on today's stop
  flags and cadence supervisor as an explicitly interim implementation. The verbs keep their
  meaning when the lifecycle contract replaces the mechanism underneath.
wave: 9
depends: ["desk-containers/15", "desk-containers/16", "desk-containers/17"]
unblocks: ["desk-containers/19", "desk-containers/21", "desk-containers/22", "desk-containers/29"]
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
version: 2
authored: 2026-10-14 by a worker-desk fan-out session (assay:author-brief, opus-5.5; requested by the driver)
sources:
  - "Driver request 2026-10-14: a `drain <cell>` that drains the loops first and then shuts down, with a handoff note; the driver's stated preference (relayed, pending ratification via the medici-finance/assay#2890 merge): these are runner-lifecycle states/transitions; cellctl verbs are adapters; today's STOP-flag/cadence mechanism is the interim first implementation, not the design"
  - "docs/proposals/non-ci-architecture/21-cell-operator-surface.md (added by this PR) §Lifecycle states and transitions — the state set, transitions, invariants and the interim mapping this brief implements"
  - "docs/proposals/non-ci-architecture/11-target-architecture.md §Runtime durability — 'a terminal or agent chat must not be its memory'; 'A lease timeout does not cancel an external request already in flight'; a failed acknowledgment is 'an unknown outcome to reconcile'"
  - "Incident 2026-10-14: five hand-closed desk windows left five unfinished cadence checkpoints, a failed comms checkpoint, held dispatch claims waiting out their TTL, and ten orphaned background loops"
  - "desk-containers/16 — the interim cell-scoped stop flag behind `pause`"
  - "tools/desk/README.md — `desksupervise status --json` joins dispatch claims with liveness; claims carry the owning session"
  - "tools/desk/cmd/cellctl/down.go and cadence.go (`stopCadences`) — `down` writes each cadence-mode role's STOP file, waits up to 20 s for its lease and refuses on an unfinished pass; interactive-mode role sessions are hard-killed with the cockpit session; then it closes the recorded surface"
  - "freshness-checked 2026-10-14 @ caca38a58 (origin/main) — no drain, pause or resume verb; `cadence <cell> stop|resume` controls the cadence supervisor, not the loops' own stop check"
exec-tier: strong
exec-tier-why: (b) spans the stop flags, dispatch claims, cadence supervisors and the skill bodies against a transition vocabulary another owner will implement; (c) wait/timeout/shutdown ordering is concurrency
domain: complicated
consumers:
  - ".cursor/skills/** (generated mirror of the skill bodies): follow-up desk-containers/18 (this brief; regenerated with `deskinstall --harness cursor`)"
  - "tools/desk/cmd/cellctl (drain/pause/resume adapters): follow-up desk-containers/18 (this brief)"
  - "plugins/assay/skills/{the-desk,pr-review-desk,verify-desk,worker-desk,intake-desk}/SKILL.md (write the handoff record on a cell drain; read it at boot): follow-up desk-containers/18 (this brief)"
  - "plugins/assay/references/handoff-note.md (planned): follow-up desk-containers/18 (this brief)"
  - "docs/cellctl.md: follow-up desk-containers/18 (this brief)"
  - "the runner lifecycle and ownership contract (target owner of these transitions and of the durable handoff record): out-of-scope (graph-execution R2/R3 packages; this brief's mechanism is interim and is replaced there, per docs/proposals/non-ci-architecture/21-cell-operator-surface.md)"
  - "tools/desk/cmd/cellctl/cobra.go (`down` Use becomes `down <cell> [role...]`), tools/cellctl/testdata/cellctl-shell-oracle.sh (cell-qualified `<cell>-<role>` window names and the per-role `down`), and tools/desk/cmd/cellctl/testdata/cli-nonhelp-golden.json plus the usage text `TestUsageMatchesOracle` compares: follow-up desk-containers/18 (this brief; oracle and goldens move together as deliberate diffs)"
  - "the console cockpit (renders drain/pause/resume results and plans only via the shared cell-op contract; never applies): out-of-scope (the console cockpit lives in a separate repository; follow-up PR there)"
files:
    - tools/desk/cmd/cellctl/lifecycle.go
    - tools/desk/cmd/cellctl/drain.go
    - tools/desk/cmd/cellctl/cobra.go
    - tools/desk/cmd/cellctl/down.go
    - tools/desk/cmd/cellctl/role_surface.go
    - tools/desk/cmd/cellctl/up.go
    - plugins/assay/skills/the-desk/SKILL.md
    - plugins/assay/skills/pr-review-desk/SKILL.md
    - plugins/assay/skills/verify-desk/SKILL.md
    - plugins/assay/skills/worker-desk/SKILL.md
    - plugins/assay/skills/intake-desk/SKILL.md
    - plugins/assay/references/handoff-note.md
    - docs/cellctl.md
    - changelog/desk-containers-18-drain.md
    - tools/desk/cmd/cellctl/drain_test.go
checks:
  - id: "1"
    class: host
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestLifecycleTransitions' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: role states move running → pausing → paused → running and running → draining → drained → stopped as amendment 21 defines; an illegal transition (resume from stopped) is refused
  - id: 1b
    class: host
    tags: [mutation]
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestResumeLeavesForeignStops' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: with `DISABLED`, `STOP`, `STOP.worker-desk`, a pre-existing `STOP.cell.<cell>` and `STOP.cell.<other>` present, `pause` then `resume` leaves every one of them in place and removes only the flag `pause` created; `resume --foreign` off a TTY is refused `not-interactive`; a mutant that removes all cell flags fails
  - id: 1c
    class: host
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestPauseResumeDrainRefuseOffTTY' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: '`pause`, `resume`, `resume --foreign`, `drain` and `drain --now`, each with stdin or stdout not a TTY, are refused `not-interactive` and change no flag'
  - id: 1d
    class: host
    tags: [mutation, risk-bearing]
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestRecordedResumeNotExecuted' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: 'request files under the cell asking for `resume`, `start`, `restart`, `drain --now` or a foreign-stop lift, written as a desk could write them, are not executed by the transition interface; recorded `pause` and timed `drain` are, and a recorded per-role `stop` is executed only against a role already paused or drained that re-measures idle, while a recorded `stop` against a BUSY role (an in-flight claim) is refused (an allowlist with a work-safety precondition). A denylist mutant that blocks only resume, start and restart fails on the `drain --now` and foreign-stop cases, and a mutant that executes a recorded stop without the idle/drained check fails on the busy-role case. Two further refusal cases, each with its own mutant: (a) a recorded per-role stop for idle role A leaves a busy sibling B (not named by the record) running, with its window, cadence and in-flight claim intact; a mutant that stops the whole cell fails. (b) A record that claims role A is idle while A holds a claim or a live harness child is refused `role-busy` at the re-measure; a mutant that trusts the record''s claim fails.'
  - id: 1e
    class: host
    tags: [mutation]
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestPerRoleDownClosesOneSurface' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: 'for stub tmux, herdr and orca cockpits: `down <cell> worker-desk` re-verifies identity and issues exactly one single-surface close (`kill-window -t <id>`, `tab close <tab>`, `terminal close --terminal <h>`) for that role and removes its receipt. Each of these refuses and closes nothing: no receipt or an unsupported close (`per-role-close-unsupported`, including a herdr build without `tab close` and an orca build without `--terminal`); a receipt whose id now names **another cell''s** same-role window, or a **sibling''s** window in this cell (`surface-identity-mismatch`); a **stale** receipt whose recorded harness pid is gone or has a different start time (`surface-stale`). A probe that cannot determine identity (a failing herdr `process-info`, an unreadable start time) refuses `surface-identity-mismatch`. Mutants that must each fail: one that treats an unreadable probe as a match, one that skips the identity check, one that closes the whole session, one that closes without a receipt'
  - id: 1f
    class: host
    tags: [mutation]
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestIdleSignalPerMode' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: 'a cadence role between passes (`running=false`, no claim) measures idle; an interactive role (checkpoint `Running: true`) with no claim and no extra child measures harness-idle `could-not-check`, so a recorded stop for it is refused `role-busy` and the interactive drain plan states the could-not-check; the idle re-measure runs after the 20 s cadence wait (a role that takes a claim during the wait is refused); a mutant that reads interactive `Running: true` as busy-forever or as idle fails'
  - id: "2"
    class: host
    tags: [mutation]
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestDrainWaitsForInFlight' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: with a fixture claim held by the cell's session, `stop` is not invoked until the claim releases; a mutant that stops right after pause fails
  - id: "3"
    class: host
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestDrainTimeoutDoesNotStop' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: on timeout the roles stay up, outcome is `partial`, and `next[]` names `drain --now` and `resume`
  - id: "4"
    class: host
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestDrainNowInteractiveOnly' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: '`drain --now` off a TTY is refused `not-interactive`; on a pseudo-terminal with the right confirm code, the result lists every abandoned claim as an unknown outcome'
  - id: "5"
    class: host
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestInterimMappingPinned' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: the single test that names the interim mechanism (cell flag, cadence checkpoint, handoff file) passes, and no other test references the flag path
  - id: "6"
    class: host
    tags: [dereference]
    run: 'r=review-desk; test -d "plugins/assay/skills/$r" || r=pr-review-desk; for s in the-desk $r verify-desk worker-desk intake-desk; do grep -q -F references/handoff-note.md "plugins/assay/skills/$s/SKILL.md" || { echo "missing: $s"; exit 1; }; done'
    expect:
      - {kind: exit, op: ==, value: "0"}
  - id: "7"
    class: human
    tags: [flow, dereference]
    target: '`cellctl drain <cell> --timeout 2m`'
    text: |-
      What to look at: On a disposable house cell with stub desks holding one fixture claim, run `cellctl drain <cell> --timeout 2m` while the claim releases after 30 s. Pass, all of it: the claim releases; one handoff record per role; every targeted role's surface closed and its receipt removed; no harness pid from the receipts alive; `cellctl cadence <cell> status` shows no `unfinished`; a following `cellctl up <cell>` exits 0 with every role `up` and each desk reports reading its record.
      On a disposable house cell with stub desks holding one fixture claim: [command] while the claim releases after 30s
      Operator row: run and witnessed by the driver at an interactive terminal, never by a dispatched verifier. The claim releases; a handoff record exists per role; the cell is stopped (every targeted role's surface is closed and its receipt removed, no role harness pid from the receipts is alive, and `cellctl cadence <cell> status` reports no `unfinished`); `cellctl cadence <cell> status` shows no `unfinished`; a following `cellctl up <cell>` exits 0 with every role `up` and each desk reports reading its record
  - id: 8j
    class: host
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestDrainEmitsCellOpV1' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: '`drain --json` output validates against `schemas/cell-op-v1.json` (planned) and stdout carries nothing else; this brief owns its verb''s adoption of the desk-containers/15 contract'
  - id: "8"
    class: host
    run: statusgen --root . --lint --acceptance-forge
    expect:
      - {kind: exit, op: ==, value: "0"}
    needs: [forge]
  - id: 8a
    class: host
    run: statusgen --root . --consumers --brief desk-containers/18 --delivery 2cbd6178f8400bcb95faae97047a4f38e08be490 --base 560daf9068b8631d945400bf1aa714d0add889f9
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the `consumers:` routing holds against the branch diff
  - id: Q1
    class: model
    target: Can the interim mechanism be replaced in one place? The drain and cycle verbs call the interim functions directly and not through the lifecycle interface, and row 5 looks only at test files. A good answer shows the verbs using the interface, or a document that says the verbs must change too.
  - id: F2
    class: model
    target: 'Do checks 1b, 1d, 1e, 1f and 2 catch the faults that their words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check 1b: a mutant that removes all cell flags fails. Check 1d: A denylist mutant that blocks only resume, start and restart fails on the `drain --now` and foreign-stop cases, and a mutant that executes a recorded stop without the idle/drained check fails on the busy-role case. Two further refusal cases, each with its own mutant: (a) a recorded per-role stop for idle role A leaves a busy sibling B (not named by the record) running, with its window, cadence and in-flight claim intact; a mutant that stops the whole cell fails. (b) A record that claims role A is idle while A holds a claim or a live harness child is refused `role-busy` at the re-measure; a mutant that trusts the record''s claim fails. Check 1e: Mutants that must each fail: one that treats an unreadable probe as a match, one that skips the identity check, one that closes the whole session, one that closes without a receipt. Check 1f: a mutant that reads interactive `Running: true` as busy-forever or as idle fails. Check 2: a mutant that stops right after pause fails. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
---

# Brief 18 — `drain`, `pause`, `resume` adapters and the handoff record

## Context
files:
- `tools/desk/cmd/cellctl/lifecycle.go` (planned) — the transition vocabulary and the interim mechanism behind it, in one place
- `tools/desk/cmd/cellctl/drain.go` (planned), `drain_test.go` (planned)
- `tools/desk/cmd/cellctl/cobra.go` — register `drain`, `pause`, `resume`; role arguments on `down`
- `tools/desk/cmd/cellctl/down.go` — `down <cell> <role...>`, the per-role interim stop
- `tools/desk/cmd/cellctl/role_surface.go` (planned) — per-role surface receipt written at launch (`run/cadence/<role>/surface.json`) and its single-surface close
- `tools/desk/cmd/cellctl/up.go` — record each role's surface receipt when its window opens
- `plugins/assay/skills/{the-desk,pr-review-desk,verify-desk,worker-desk,intake-desk}/SKILL.md` — handoff step and boot read
- `plugins/assay/references/handoff-note.md` (planned)
- `docs/cellctl.md`
- `changelog/desk-containers-18-drain.md` (planned)

facts:
- **The vocabulary is the design; the mechanism is interim.** The states, transitions and invariants are those in amendment 21's §Lifecycle states and transitions: role states `running`, `pausing`, `paused`, `draining`, `drained`, `stopped`; transitions `pause`, `resume`, `drain(timeout)`, `stop`, `start`. They are implemented behind one internal interface in `lifecycle.go`. The interim mechanism, named as such in code comments and in `docs/cellctl.md`, is:
  - `pause`: desk-containers/16's cell flag;
  - `drain`: pause, then wait until each role is idle per its mode, as defined under **Idle signal, per mode** below (cadence: between passes; interactive: no claim and no extra harness child, with harness idleness could-not-check, so the interactive role is stopped only after the operator's TTY confirm);
  - `stop`: **`down <cell> <role...>`**, the per-role interim stop below (never the cell-wide `down <cell>`);
  - the handoff record: a file under the cell.

  When the runner lifecycle contract ships, `lifecycle.go` is re-pointed at it and the verbs do not change.
- **Off a TTY, every form of `pause`, `resume` and `drain` except `--plan` is refused `not-interactive`** (they are state-changing, desk-containers/15 row 8); `--plan` works anywhere.
- **A recorded request is never authority.** A request read from a file under the cell (which any same-account process can write) is executed only if it is on the allowlist of stop / no-new-work transitions: pause, a timed drain, and a per-role stop **only for a role already paused or drained**, executed as pause → re-measure the idle signal → stop (below); a busy role's recorded stop is refused. Everything else, including resume, start, restart, `drain --now` and a foreign-stop lift, is never taken from a record, matching amendment 21's rule for R3.
- `pause <cell> [role...]` moves the targeted roles to `paused` once their loops reach the next iteration boundary. It creates a cell flag only if that flag does not already exist, and it records each flag it created (path, inode, creation time) in `run/lifecycle/pause-record.json` under the cell.
- **`resume` lifts only its own stops.** It removes exactly the flags listed in that record whose identity still matches, then moves those roles back to `running`. It never removes `DISABLED`, `STOP`, `STOP.<loop>`, a cell flag that existed before the pause (for example one an incident responder set), or another cell's flag. Lifting a stop that `pause` did not set is never implicit: `resume --foreign <flag>` writes a desk-containers/15 plan naming that exact flag and applies it only by interactive confirm. It is a deliberate operator act, not an authorization control. Both verbs are idempotent.
- `drain <cell> [role...] [--timeout 20m]` runs `pause`, then waits (polling at most every 10s, bounded by the timeout) for each targeted role to be idle with no in-flight work, collects the handoff record, then runs the per-role stop for each targeted role. **Invariant from the architecture:** draining never cancels an external effect already in flight. Work still running at timeout is listed, and the role stays up. The command exits 1 with `next[]` naming `drain --now` and `resume`.
- **Per-role interim stop: `down <cell> <role...>`.** With role arguments, `down` stops exactly the named roles and never a sibling or another cell's role. Without role arguments it is today's cell-wide `down`: unchanged, never used by these transitions, and it now also removes every role's surface receipt. For each named role, in order:
  1. stop that role's cadence alone: the per-role part of `stopCadences` (the role's STOP file, a 20 s lease wait, and a refusal on an unfinished pass);
  2. **re-measure the idle signal again**, after that wait and immediately before the close (below);
  3. **re-verify the surface identity** against the live cockpit (below);
  4. close exactly that one surface with the single-surface calls cellctl already makes in `closeCommsSurface` (`tools/desk/cmd/cellctl/comms_startup.go`): tmux `kill-window -t <window_id>`; herdr `tab close <tab_id>` (present in herdr 0.9.4, where `herdr tab --help` lists `close`; the build is probed the same way as orca's flag, and an unsupported build refuses); orca `terminal close --terminal <handle>`, only where the orca build advertises `--terminal`;
  5. remove the receipt.

  It never falls back to closing the whole session.
- **Surface receipt, bound to the live surface (a work-safety check, not authorization).**
  - **What is recorded:** at every launch, the role's receipt `run/cadence/<role>/surface.json` records the cockpit, this cell's session, workspace or runtime id, the window, tab or terminal id, the **cell-qualified window name `<cell>-<role>`**, and the role harness's pid and process start time.
    - Window names become cell-qualified at launch, so names cannot collide across cells on the shared tmux server. A colon is avoided because tmux target syntax uses it.
  - **How it is written:** 0600, created with `O_CREAT|O_EXCL|O_NOFOLLOW` in a temporary name, then renamed atomically into the cell-owned 0700 directory. It replaces any previous receipt at every launch, and it is removed on a per-role close and on cell-wide `down`.
  - **Identity check before any close.** Every value must match the live surface:
    - **tmux:** the window's `session_name` equals this cell's session; its `window_name` equals `<cell>-<role>`; and the pane's process tree contains the recorded harness pid, with a start time equal to the recorded one.
    - **herdr:** the tab is in this cell's recorded workspace and carries the `<cell>-<role>` label; and `herdr pane process-info --pane <pane>` (which reports `shell_pid` and the foreground processes) shows the recorded harness pid with its recorded start time.
    - **orca:** the runtime id and terminal handle match, the terminal title is `<cell>-<role>`, and the recorded harness pid and start time are in the terminal's process where the orca build exposes it; a build that does not expose it refuses `surface-identity-mismatch`.
  - **Refusals:** any mismatch, or any value that cannot be read, refuses `surface-identity-mismatch` and closes nothing. A **stale** receipt (the recorded harness pid is gone, or its start time differs) refuses `surface-stale`, is reported, and closes nothing; the operator re-launches or runs cell-wide `down`.
  - **What this protects against:** these checks keep a stale receipt from closing another cell's or a sibling's window. A forger under the same account could close any window directly, so this is not an authorization control.
- **Idle signal, per mode (the work-safety precondition, not a security boundary).** A per-role stop runs only for a role already paused or drained, and executes as pause → re-measure → stop. "Idle" is defined per mode:
  - **cadence-mode role:** between passes, meaning its cadence checkpoint reads `running=false`.
  - **interactive-mode role** (the default; its checkpoint holds `Running: true` until the harness exits, `tools/desk/internal/cellcadence/interactive.go`, so `running=false` never holds):
    - no dispatch claim held by that role's session;
    - no process under the harness pid other than the harness itself and the long-lived helpers recorded at launch;
    - the harness itself idle, with no tool call in flight. **This last part cannot be measured from outside the harness today; it is reported as could-not-check.**

  Consequences:
  - A recorded stop for an interactive role is therefore always refused `role-busy` (could-not-check is never idle).
  - An interactive role is stopped only through the operator's terminal confirm, on a plan whose text states that harness idleness was not measured.
  - A busy result at any re-measure refuses `role-busy`, whatever the request claimed.
  - The residual window is now only the interval between the final re-measure (step 2, after the 20 s wait) and the close (step 4): a tool call that starts inside an already-running harness turn in that instant. Because the role is paused, no new pass or dispatch can begin.
- `drain --now` stops after a 60s handoff bound. It always goes through a desk-containers/15 plan, which lists every in-flight claim that will be abandoned as an unknown outcome to reconcile, and is applied only by the interactive confirm. Applying is an interactive-terminal confirmation only (desk-containers/15): the verb shows the plan and the operator types its confirm code. That is a convenience confirm, not an authorization control. Off a TTY the verb is plan-only.
- **Handoff record** (interim form: `run/handoff/<role>.md` under the cell). It holds the time; the claims the desk held and their state; open PRs it was driving; the decision it was waiting on; and one paragraph on what it was doing. A desk reads its record at boot before its first sweep, then marks it read. The shape is stated once in `plugins/assay/references/handoff-note.md` (planned). In the target, the durable resume state lives in the runtime coordination store, because "a terminal or agent chat must not be its memory". This file is the interim carrier, and amendment 21 records the migration.
- Abandonment is never silent: every claim still held at stop appears in the result's `actions[]` and in the handoff record.

## Ground rules
- CLI built on the desktools-v2 Cobra/Viper foundation (desktools-v2 cli-contract.md §7): every new command, verb or launcher this brief adds uses that shared foundation (added 2026-10-18).
- NEVER git push / trigger workflows. Stop at `implemented`.
- The only process this brief may stop is the named role's own window and harness, through the identity-verified single-surface close of a role that passed the idle re-measure. It never signals any other process: no siblings, no other cell's roles, no orphans (those are `doctor`/`gc` and #2880).
- Do not let the verbs' observable meaning depend on the interim mechanism. Tests assert transitions and states, not flag-file paths, except in the one `lifecycle.go` test that pins the interim mapping.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. Implement the transition interface and the interim mechanism in `lifecycle.go`.
2. Implement `pause`/`resume`/`drain` as adapters over it, adopting the desk-containers/15 result and plan contract.
3. Add the handoff step and boot read through the one reference.
4. Docs, labelling the mechanism interim and pointing to amendment 21; changelog fragment.

## Verify (executable — no prose-only DoD items)

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

Verification-Attestation: medici-finance/assay#5465 run=c025b650af3c039e1374312441177591f5990be77acb8a54cb8a0e61823c404c source=06b5fd87c1f08931928d3aaf26ab1a59cff33b35 brief=docs/streams/desk-containers/brief-18-drain-pause-resume-handoff.md model=claude-opus-5-5 tier=strong

Verifier notes, rows 8 and 8a (the witness rows above carry each command's real exit). Row 8 exited 1 on two PROBLEMs, both on other briefs (desk-tools/37 and desktools-v2/65), each reading "protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required"; no PROBLEM names desk-containers/18. That is the instrument's own could-not-check, not an observed failure of this brief, so row 8 is BLOCKED. Row 8a exited 2 with "--consumers: COULD-NOT-CHECK: assay:assay:desk-containers:18 is not in the diff against 06b5fd87c1f08931928d3aaf26ab1a59cff33b35, and the brief's delivery could not be derived"; the command as written cannot see an already-merged delivery from merged main, so row 8a is BLOCKED.


Risk-bearing values. Trigger: not fired (risk answers all present and no, not irreversible, no risk-classed path); enumerated anyway over the cellctl non-test Go files to which the delivery diff 560daf9068b8..2cbd6178f840 adds lines. Entries: drainPollMax = 10 * time.Second @ tools/desk/cmd/cellctl/drain.go:23; drainDefaultTimeout = 20 * time.Minute @ tools/desk/cmd/cellctl/drain.go:24; drainDefaultHandoffWait = 60 * time.Second @ tools/desk/cmd/cellctl/drain.go:25; poll floor 10 * time.Millisecond @ tools/desk/cmd/cellctl/drain.go:35; cadenceStopWait = 20 * time.Second @ tools/desk/cmd/cellctl/cadence.go:407; STOP file mode 0600 @ tools/desk/cmd/cellctl/cadence.go:444; lease poll 100 * time.Millisecond @ tools/desk/cmd/cellctl/cadence.go:470; pause flag mode 0o600 @ tools/desk/cmd/cellctl/lifecycle.go:303; private file mode 0o600 @ tools/desk/cmd/cellctl/lifecycle.go:821; private dir mode 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:817. Rank: every entry is a reversible operational knob (an edit and a release undoes it); the file modes rank first because a wider mode would let another account read or plant lifecycle records, then the stop wait, then the drain timings.
RISK-VALUE: DERIVED — private file mode = 0o600 @ tools/desk/cmd/cellctl/lifecycle.go:821 — the brief requires receipts written 0600 with O_CREAT|O_EXCL|O_NOFOLLOW into a 0700 cell-owned directory; owner-only read/write is the narrowest mode the owning account can still rewrite, and the same line carries O_EXCL and oNoFollow.
RISK-VALUE: DERIVED — private dir mode = 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:817 — the brief names a cell-owned 0700 directory; owner-only traversal keeps other accounts from listing or racing the temporary name.
RISK-VALUE: DERIVED — cadenceStopWait = 20 * time.Second @ tools/desk/cmd/cellctl/cadence.go:407 — the brief's per-role stop step 1 is "the role's STOP file, a 20 s lease wait", the bound cell-wide down already used; the idle re-measure runs after it.
RISK-VALUE: DERIVED — drainPollMax = 10 * time.Second @ tools/desk/cmd/cellctl/drain.go:23 — the brief says drain polls "at most every 10s"; drainPollCap takes a tenth of the bound, capped at this value.

Attempts: (1) 2026-11-04T20:30:50Z to 2026-11-04T20:33:39Z, direct runs of rows 1 to 8a into scratch logs for diagnosis, discarded (superseded by the witness run); (2) 2026-11-04T20:43:56Z to 2026-11-04T20:46:16Z, the host verifyrun witness above, rows 1, 1b, 1c, 1d, 1e, 1f, 2, 3, 4, 5, 6, 8j, 8, 8a, credited.

**VERIFY: BLOCKED** — 12 of 15 rows pass exit 0 (1, 1b, 1c, 1d, 1e, 1f, 2, 3, 4, 5, 6, 8j); row 7 could-not-run (needs an interactive operator and a disposable house cell); rows 8 and 8a are instrument could-not-check (forge authority reads and delivery derivation), both green in supplemental probes that carry no acceptance credit; no obligation was observed to fail.

Verification-Attestation: medici-finance/assay#5586 run=90d8ebb644917e03b7b044f248521d63c4fc1df913158387ab5ecac6800bc1ab source=e9410e9e13540d3f9565de9d986334ea4b644bce brief=docs/streams/desk-containers/brief-18-drain-pause-resume-handoff.md model=claude-opus-5-5 tier=strong

Verifier notes, 2026-11-06 run at merged main e9410e9e1354 (claude-opus-5-5, installed statusgen v1.0.75, darwin-arm64 host, normal HOME, no forge variable set, KUBECONFIG=/dev/null). No row is classed check:ci, so every row ran on the host and no container bracket applies. Row 7 was not run: its command keeps the `<cell>` placeholder, and it needs an interactive operator terminal (drain off a TTY is refused not-interactive by this brief's own row 1c) plus a disposable house cell with stub desks and a live cockpit, which a dispatched verifier does not have; next actor is an interactive operator session. Row 8 exited 1 on two PROBLEMs, both on other briefs (desk-tools/37 and desktools-v2/65), each saying the protected-table acceptance transition needs --acceptance-forge to confirm human authority; no PROBLEM names desk-containers/18. The row is offline as written, so that exit is the instrument's limit, not a defect of this brief. Row 8a exited 2: on merged main the brief is not in the working diff and carries no committed Verification-Table marker, so the delivery cannot be derived; next actor is the brief author, to pin the row to its delivery range as medici-finance/assay#3574 provides (supp-e shows that form passing).


Risk-bearing values. Trigger: not fired (all four risk answers present and no, not irreversible, no risk-classed path); enumerated anyway over the non-test Go files the delivery diff 560daf9068b8..2cbd6178f840 changes, re-read at e9410e9e1354. Entries: drainPollMax = 10 * time.Second @ tools/desk/cmd/cellctl/drain.go:23; drainDefaultTimeout = 20 * time.Minute @ tools/desk/cmd/cellctl/drain.go:24; drainDefaultHandoffWait = 60 * time.Second @ tools/desk/cmd/cellctl/drain.go:25; poll floor 10 * time.Millisecond @ tools/desk/cmd/cellctl/drain.go:35; cadenceStopWait = 20 * time.Second @ tools/desk/cmd/cellctl/cadence.go:407; STOP file mode 0600 @ tools/desk/cmd/cellctl/cadence.go:444; lease poll 100 * time.Millisecond @ tools/desk/cmd/cellctl/cadence.go:470; pause flag mode 0o600 @ tools/desk/cmd/cellctl/lifecycle.go:303; config dir mode 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:298; private dir mode 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:817; private file mode 0o600 @ tools/desk/cmd/cellctl/lifecycle.go:821. Rank: every entry is a reversible operational knob (an edit and a release undoes it); the file modes rank first because a wider mode would let another account read or plant lifecycle records, then the stop wait, then the drain timings.
RISK-VALUE: DERIVED — private file mode = 0o600 @ tools/desk/cmd/cellctl/lifecycle.go:821 — the brief requires receipts written 0600 with O_CREAT|O_EXCL|O_NOFOLLOW into a cell-owned 0700 directory; owner-only read/write is the narrowest mode the owning account can still rewrite, and the same call carries O_EXCL and oNoFollow.
RISK-VALUE: DERIVED — private dir mode = 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:817 — the brief names a cell-owned 0700 directory; owner-only traversal keeps other accounts from listing it or racing the temporary name.
RISK-VALUE: DERIVED — cadenceStopWait = 20 * time.Second @ tools/desk/cmd/cellctl/cadence.go:407 — the brief's per-role stop step 1 is "the role's STOP file, a 20 s lease wait", the bound cell-wide down already used; the idle re-measure runs after it.
RISK-VALUE: DERIVED — drainPollMax = 10 * time.Second @ tools/desk/cmd/cellctl/drain.go:23 — the brief says drain polls "at most every 10s"; drainPollCap takes a tenth of the bound, capped at this value.
RISK-VALUE: DERIVED — drainDefaultHandoffWait = 60 * time.Second @ tools/desk/cmd/cellctl/drain.go:25 — the brief says "drain --now stops after a 60s handoff bound".

Attempts: (1) 2026-11-06T16:02:11Z to 2026-11-06T16:04:13Z, the host verifyrun witness above, 14 rows executed (1, 1b, 1c, 1d, 1e, 1f, 2, 3, 4, 5, 6, 8j, 8, 8a; row 7 not executed, placeholder), credited. The supplemental probes above ran after it and discharge no row. `statusgen verifyrun --check` on this brief: 12 pass, 2 fail (8, 8a), 1 could-not-run/missing (7) of 15 Verify rows, exit 2.

**VERIFY: BLOCKED** — 12 of 15 rows pass exit 0 (1, 1b, 1c, 1d, 1e, 1f, 2, 3, 4, 5, 6, 8j); row 7 not run (placeholder `<cell>`; needs an interactive operator and a disposable house cell); rows 8 (exit 1, PROBLEMs only on two other briefs' forge-gated acceptance transitions) and 8a (exit 2, delivery not derivable from merged main) are instrument limits of the rows as written, not observed failures of this brief; no acceptance obligation was observed to fail.

Verification-Attestation: medici-finance/assay#5966 run=5d954cab8f6723929696fc61966332986fa90f04ba9cedffd89bc285d0c291ce source=612750a12406f19a96a83e6ea7687d794f772f9f brief=docs/streams/desk-containers/brief-18-drain-pause-resume-handoff.md model=claude-opus-5-5 tier=strong

Verifier notes, 2026-11-10 run at merged main 612750a12406 (claude-opus-5-5, installed statusgen v1.0.81, darwin-arm64 host, cell HOME through the statusgen shim, real Go caches, KUBECONFIG=/dev/null). Admission: deskdispatch --check-verifier exit 0 (medici-finance/assay#5966, run 5d954cab8f67). The Verify table re-derives unchanged: deskpathguard rederive reports 15 rows, 0 author-added, base 612750a12406. No row is classed check:ci, so every row ran on the host through statusgen verifyrun --rows (all 15 IDs) and no container bracket applies. The Runner cells carry the tool's own note that the read recorder is Linux-only on darwin. Row 7 did not execute: its command keeps the `<cell>` placeholder, and it needs an interactive operator terminal (drain off a TTY is refused not-interactive by this brief's own row 1c) plus a disposable house cell with stub desks and a live cockpit, which a dispatched verifier does not have. Row 8 exited 1. Its only PROBLEMs are on three other briefs (desk-tools/37, desktools-v2/65, forge-neutral/54), each saying the protected-table acceptance transition needs --acceptance-forge to confirm human authority. No PROBLEM names desk-containers/18, so the exit reflects the instrument's limit as the row is written (medici-finance/assay#4823), not a defect of this brief. Row 8a exited 2 with "--consumers: COULD-NOT-CHECK: assay:assay:desk-containers:18 is not in the diff against 612750a12406f19a96a83e6ea7687d794f772f9f, and the brief's delivery could not be derived". On merged main the brief is not in the working diff and carries no Verification-Table marker. All three row definitions are the open repair ask medici-finance/assay#5472 (next actor: the brief author, or the driver for row 7).


Risk-bearing values. Trigger: not fired (all four risk answers are present and no; the item is not irreversible; no risk-classed path). Enumerated anyway over the non-test Go files the delivery diff 560daf9068b8..2cbd6178f840 changes, re-read at 612750a12406. Since the delivery, only cadence.go has changed among drain.go, cadence.go, lifecycle.go and role_surface.go: a cellprocess to cellrunner package rename, with no literal touched. Entries:
- drainPollMax = 10 * time.Second @ tools/desk/cmd/cellctl/drain.go:23
- drainDefaultTimeout = 20 * time.Minute @ tools/desk/cmd/cellctl/drain.go:24
- drainDefaultHandoffWait = 60 * time.Second @ tools/desk/cmd/cellctl/drain.go:25
- poll floor 10 * time.Millisecond @ tools/desk/cmd/cellctl/drain.go:35
- cadenceStopWait = 20 * time.Second @ tools/desk/cmd/cellctl/cadence.go:407
- STOP file mode 0600 @ tools/desk/cmd/cellctl/cadence.go:444
- lease poll 100 * time.Millisecond @ tools/desk/cmd/cellctl/cadence.go:470
- config dir mode 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:298
- pause flag mode 0o600 @ tools/desk/cmd/cellctl/lifecycle.go:303
- handoff dir mode 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:611
- private dir mode 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:817
- private file mode 0o600 @ tools/desk/cmd/cellctl/lifecycle.go:821

Rank: every entry is a reversible operational knob that an edit and a release undo. The file modes rank first, because a wider mode would let another account read or plant lifecycle records. The stop wait comes next, then the drain timings.
RISK-VALUE: DERIVED — private file mode = 0o600 @ tools/desk/cmd/cellctl/lifecycle.go:821 — the brief requires receipts written 0600 with O_CREAT|O_EXCL|O_NOFOLLOW into a cell-owned 0700 directory. Owner-only read/write is the narrowest mode the owning account can still rewrite, and the same call carries O_EXCL and oNoFollow.
RISK-VALUE: DERIVED — private dir mode = 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:817 — the brief names a cell-owned 0700 directory. Owner-only traversal keeps other accounts from listing it or racing the temporary name.
RISK-VALUE: DERIVED — cadenceStopWait = 20 * time.Second @ tools/desk/cmd/cellctl/cadence.go:407 — step 1 of the brief's per-role stop is "the role's STOP file, a 20 s lease wait", the same bound cell-wide down already used. The idle re-measure runs after it.
RISK-VALUE: DERIVED — drainPollMax = 10 * time.Second @ tools/desk/cmd/cellctl/drain.go:23 — the brief says drain polls "at most every 10s". drainPollCap takes a tenth of the bound, capped at this value.
RISK-VALUE: DERIVED — drainDefaultHandoffWait = 60 * time.Second @ tools/desk/cmd/cellctl/drain.go:25 — the brief says "drain --now stops after a 60s handoff bound".

Attempts: (1) 2026-11-10T05:44:08Z to 2026-11-10T05:46:25Z, the host verifyrun witness above, 14 rows executed (1, 1b, 1c, 1d, 1e, 1f, 2, 3, 4, 5, 6, 8j, 8, 8a). Row 7 did not execute because of its placeholder. This attempt is credited. The supplemental probes above ran after it and discharge no row.

**VERIFY: BLOCKED** — 12 of 15 rows pass exit 0 (1, 1b, 1c, 1d, 1e, 1f, 2, 3, 4, 5, 6, 8j). Row 7 did not execute (placeholder `<cell>`; it needs an interactive operator and a disposable house cell). Rows 8 and 8a are limits of the rows as written, not observed failures of this brief: row 8 exited 1 with PROBLEMs only on three other briefs' forge-gated acceptance transitions, and row 8a exited 2 because the delivery cannot be derived from merged main. All three rows are covered by the repair ask medici-finance/assay#5472. No acceptance obligation was observed to fail.

Verification-Attestation: medici-finance/assay#6136 run=27ab2955c2d6d36f1f4ae7aee0c3a257774141933b15d38c2a9d1d3d14d59b71 source=cb4946581f6e4a95d9aa8d896fae3d0741c14e77 brief=docs/streams/desk-containers/brief-18-drain-pause-resume-handoff.md model=claude-opus-5-5 tier=strong

Verifier notes, 2026-11-11 run at merged main cb4946581f6e (claude-opus-5-5, installed desk-tools and statusgen v1.0.82, darwin-arm64 host, throwaway HOME holding only the roster, real Go caches, KUBECONFIG=/dev/null). This run replaces the 2026-11-11 admission invalidated by the v1.0.81 to v1.0.82 tool upgrade (medici-finance/assay#6125); nothing from that run is reused. Admission: deskdispatch --check-verifier exit 0 (medici-finance/assay#6136, run 27ab2955c2d6). The Verify table re-derives unchanged: deskpathguard rederive reports 15 rows, 0 author-added, base cb4946581f6e. No row is classed check:ci, so every row ran on the host through statusgen verifyrun --rows (all 15 IDs, --dry-run so the home stayed clean; the table above is its printed witness, copied byte for byte) and no container bracket applies. Row 7 did not execute: its command keeps the `<cell>` placeholder, and it needs an interactive operator terminal (drain off a TTY is refused not-interactive by this brief's own row 1c) plus a disposable house cell with stub desks and a live cockpit, which a dispatched verifier does not have. Row 8 exited 1. Its only PROBLEMs are on three other briefs (desk-tools/37, desktools-v2/65, forge-neutral/54), each saying the protected-table acceptance transition needs --acceptance-forge to confirm human authority; the two lint lines that mention desk-containers/18 are NOTICEs raised by desk-containers/33's depends edge. No PROBLEM names desk-containers/18, so the exit reflects the instrument's limit as the row is written (medici-finance/assay#4823), not a defect of this brief. Row 8a exited 2 with "--consumers: COULD-NOT-CHECK: assay:assay:desk-containers:18 is not in the diff against cb4946581f6e4a95d9aa8d896fae3d0741c14e77, and the brief's delivery could not be derived: the committed Evidence has no Verification-Table marker naming the delivery". All three row definitions are the open repair ask medici-finance/assay#5472 (next actor: the brief author, or the driver for row 7).


Risk-bearing values. Trigger: not fired (all four risk answers are present and no; the item is not irreversible; no risk-classed path). Enumerated anyway over the non-test Go files the delivery diff 560daf9068b8..2cbd6178f840 changes, re-read at cb4946581f6e; git log 612750a12406..cb4946581f6e shows no commit to drain.go, cadence.go, lifecycle.go or role_surface.go, so every line below is unchanged since the 2026-11-10 run. Entries:
- drainPollMax = 10 * time.Second @ tools/desk/cmd/cellctl/drain.go:23
- drainDefaultTimeout = 20 * time.Minute @ tools/desk/cmd/cellctl/drain.go:24
- drainDefaultHandoffWait = 60 * time.Second @ tools/desk/cmd/cellctl/drain.go:25
- poll floor 10 * time.Millisecond @ tools/desk/cmd/cellctl/drain.go:35
- cadenceStopWait = 20 * time.Second @ tools/desk/cmd/cellctl/cadence.go:407
- STOP file mode 0600 @ tools/desk/cmd/cellctl/cadence.go:444
- lease poll 100 * time.Millisecond @ tools/desk/cmd/cellctl/cadence.go:470
- config dir mode 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:298
- pause flag mode 0o600 @ tools/desk/cmd/cellctl/lifecycle.go:303
- handoff dir mode 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:611
- private dir mode 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:817
- private file mode 0o600 @ tools/desk/cmd/cellctl/lifecycle.go:821

Rank: every entry is a reversible operational knob that an edit and a release undo. The file modes rank first, because a wider mode would let another account read or plant lifecycle records. The stop wait comes next, then the drain timings.
RISK-VALUE: DERIVED — private file mode = 0o600 @ tools/desk/cmd/cellctl/lifecycle.go:821 — the brief requires receipts written 0600 with O_CREAT|O_EXCL|O_NOFOLLOW into a cell-owned 0700 directory. Owner-only read/write is the narrowest mode the owning account can still rewrite, and the same call carries O_EXCL and oNoFollow.
RISK-VALUE: DERIVED — private dir mode = 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:817 — the brief names a cell-owned 0700 directory. Owner-only traversal keeps other accounts from listing it or racing the temporary name.
RISK-VALUE: DERIVED — cadenceStopWait = 20 * time.Second @ tools/desk/cmd/cellctl/cadence.go:407 — step 1 of the brief's per-role stop is "the role's STOP file, a 20 s lease wait", the same bound cell-wide down already used. The idle re-measure runs after it.
RISK-VALUE: DERIVED — drainPollMax = 10 * time.Second @ tools/desk/cmd/cellctl/drain.go:23 — the brief says drain polls "at most every 10s". drainPollCap takes a tenth of the bound, capped at this value.
RISK-VALUE: DERIVED — drainDefaultHandoffWait = 60 * time.Second @ tools/desk/cmd/cellctl/drain.go:25 — the brief says "drain --now stops after a 60s handoff bound".

Attempts: (1) 2026-11-11T15:49:21Z to 2026-11-11T15:51:32Z, the host verifyrun witness above, 14 rows executed (1, 1b, 1c, 1d, 1e, 1f, 2, 3, 4, 5, 6, 8j, 8, 8a). Row 7 did not execute because of its placeholder. This attempt is credited. The supplemental probes above ran after it and discharge no row.

**VERIFY: BLOCKED** — 12 of 15 rows pass exit 0 (1, 1b, 1c, 1d, 1e, 1f, 2, 3, 4, 5, 6, 8j). Row 7 did not execute (placeholder `<cell>`; it needs an interactive operator and a disposable house cell). Rows 8 and 8a are limits of the rows as written, not observed failures of this brief: row 8 exited 1 with PROBLEMs only on three other briefs' forge-gated acceptance transitions, and row 8a exited 2 because the delivery cannot be derived from merged main. All three rows are covered by the repair ask medici-finance/assay#5472. No acceptance obligation was observed to fail.

Verification-Attestation: medici-finance/assay#6285 run=3a6d7b55c8da15a451a02468b7691104ab0f992d9c9afa12115d645156e80968 source=680102a0877755feab9ef85dc4e1d3f52a137a54 brief=docs/streams/desk-containers/brief-18-drain-pause-resume-handoff.md model=claude-opus-5-5 tier=strong

Verifier notes, 2026-11-12 run at merged main 680102a08777 (claude-opus-5-5, installed desk-tools and statusgen v1.0.83, darwin-arm64 host, go1.27.4, KUBECONFIG=/dev/null). Admission: deskdispatch --check-verifier exit 0 (medici-finance/assay#6285, run 3a6d7b55c8da). The Verify table re-derives unchanged: deskpathguard rederive reports 15 rows, 0 author-added, base 680102a08777. This is a re-pass because cellctl inputs changed since cb4946581f6e (the down-then-up round trip, stale-recovery and settle fixes touch down.go, lifecycle.go and cadence.go, and add down_settle.go). No row is classed check:ci, so every row ran on the host through statusgen verifyrun --rows (all 15 IDs, --dry-run so the home stayed clean; the table above is its printed witness, copied byte for byte) and no container bracket applies. Row 7 did not execute: its command keeps the `<cell>` placeholder, and it needs an interactive operator terminal (drain off a TTY is refused not-interactive by this brief's own row 1c) plus a disposable house cell with stub desks and a live cockpit, which a dispatched verifier does not have; next actor is an interactive operator session. Row 8 exited 1 with three PROBLEMs, on desk-tools/37, desktools-v2/65 and forge-neutral/54, each saying the protected-table acceptance transition needs --acceptance-forge to confirm human authority; no PROBLEM names desk-containers/18. Row 8a exited 2 with "--consumers: COULD-NOT-CHECK: assay:assay:desk-containers:18 is not in the diff against 680102a0877755feab9ef85dc4e1d3f52a137a54, and the brief's delivery could not be derived". Rows 7, 8 and 8a remain the open repair ask medici-finance/assay#5472.


Risk-bearing values. Trigger: not fired (all four risk answers are present and no; the item is not irreversible; no risk-classed path). Enumerated anyway over the non-test Go files the delivery diff 560daf9068b8..2cbd6178f840 changes, re-read at 680102a08777, plus the one new constant the later round-trip fix adds to the per-role stop path. Since cb4946581f6e, lifecycle.go and cadence.go shifted lines and the down STOP request moved to down_settle.go (now created exclusively); drain.go and role_surface.go carry no changed literal. Entries:
- drainPollMax = 10 * time.Second @ tools/desk/cmd/cellctl/drain.go:23
- drainDefaultTimeout = 20 * time.Minute @ tools/desk/cmd/cellctl/drain.go:24
- drainDefaultHandoffWait = 60 * time.Second @ tools/desk/cmd/cellctl/drain.go:25
- poll floor 10 * time.Millisecond @ tools/desk/cmd/cellctl/drain.go:35
- cadenceStopWait = 20 * time.Second @ tools/desk/cmd/cellctl/cadence.go:407
- downOwnerWait = cadenceStopWait @ tools/desk/cmd/cellctl/down.go:80
- lease poll 100 * time.Millisecond @ tools/desk/cmd/cellctl/cadence.go:472
- down STOP file mode 0600 (O_CREATE|O_EXCL) @ tools/desk/cmd/cellctl/down_settle.go:214
- config dir mode 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:304
- pause flag mode 0o600 (O_CREATE|O_EXCL) @ tools/desk/cmd/cellctl/lifecycle.go:309
- handoff dir mode 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:635
- private dir mode 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:841
- private file mode 0o600 @ tools/desk/cmd/cellctl/lifecycle.go:845

Rank: every entry is a reversible operational knob that an edit and a release undo. The file modes rank first, because a wider mode would let another account read or plant lifecycle records. The stop and owner waits come next, then the drain timings.
RISK-VALUE: DERIVED — private file mode = 0o600 @ tools/desk/cmd/cellctl/lifecycle.go:845 — the brief requires receipts written 0600 with O_CREAT|O_EXCL|O_NOFOLLOW into a cell-owned 0700 directory. Owner-only read/write is the narrowest mode the owning account can still rewrite, and the same call carries O_EXCL and oNoFollow.
RISK-VALUE: DERIVED — private dir mode = 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:841 — the brief names a cell-owned 0700 directory. Owner-only traversal keeps other accounts from listing it or racing the temporary name.
RISK-VALUE: DERIVED — cadenceStopWait = 20 * time.Second @ tools/desk/cmd/cellctl/cadence.go:407 — step 1 of the brief's per-role stop is "the role's STOP file, a 20 s lease wait", the same bound cell-wide down already used. The idle re-measure runs after it.
RISK-VALUE: DERIVED — downOwnerWait = cadenceStopWait @ tools/desk/cmd/cellctl/down.go:80 — the per-role stop waits for the interactive owner within the same 20 s bound as step 1, so the brief's single stated wait is not widened; it resolves to the literal above.
RISK-VALUE: DERIVED — drainPollMax = 10 * time.Second @ tools/desk/cmd/cellctl/drain.go:23 — the brief says drain polls "at most every 10s". drainPollCap takes a tenth of the bound, capped at this value.
RISK-VALUE: DERIVED — drainDefaultHandoffWait = 60 * time.Second @ tools/desk/cmd/cellctl/drain.go:25 — the brief says "drain --now stops after a 60s handoff bound".

Attempts: (1) 2026-11-12T19:54:56Z to 2026-11-12T19:57:03Z, the host verifyrun witness above, 14 rows executed (1, 1b, 1c, 1d, 1e, 1f, 2, 3, 4, 5, 6, 8j, 8, 8a). Row 7 did not execute because of its placeholder. This attempt is credited. The supplemental probes above ran after it and discharge no row.

**VERIFY: BLOCKED** — 12 of 15 rows pass exit 0 (1, 1b, 1c, 1d, 1e, 1f, 2, 3, 4, 5, 6, 8j). Row 7 did not execute (placeholder `<cell>`; it needs an interactive operator and a disposable house cell). Rows 8 and 8a are limits of the rows as written, not observed failures of this brief: row 8 exited 1 with PROBLEMs only on three other briefs' forge-gated acceptance transitions, and row 8a exited 2 because the delivery cannot be derived from merged main. All three rows are covered by the repair ask medici-finance/assay#5472. No acceptance obligation was observed to fail.

Verification-Attestation: medici-finance/assay#6404 run=8d894077c36e969967444b90375a68d298ca620b751e4f60fe1c7c8145fb1f6f source=f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e brief=docs/streams/desk-containers/brief-18-drain-pause-resume-handoff.md model=claude-opus-5-5 tier=strong

Verifier notes, 2026-11-13 run at merged main f9c836b11e51 (claude-opus-5-5, installed desk-tools and statusgen v1.0.83, darwin-arm64 host, go1.27.4, KUBECONFIG=/dev/null). Admission: deskdispatch --check-verifier exit 0 (medici-finance/assay#6404, run 8d894077c36e). The Verify table re-derives unchanged: deskpathguard rederive reports 15 rows, 0 author-added, base f9c836b11e51. This is a re-pass because cellctl inputs changed since 680102a08777: cobra.go gains one end-of-run reset for every in-process entry (#6217) and cellop_cli.go stores plans under two-word ids, with new tests in defaults_test.go and up_planid_test.go. No row is classed check:ci, so every row ran on the host and no container bracket applies. The witness table above is the printed output of one statusgen verifyrun over the whole table (all 15 IDs, --dry-run so the home stayed clean, --timeout 40m), run from 06:49:09Z to 06:50:49Z with a minimal PATH (the cell's desk-tool shims, git, go, jq, /usr/bin, /bin), GOPROXY=off, GOTOOLCHAIN=local, no forge credential and no GIT_CONFIG_GLOBAL, its temporary directory outside the home. The table is copied byte for byte. The home's git status was empty before and after. No installed deskdecision was on that PATH, and the rows select only cellctl tests, so neither known host fault (medici-finance/assay#6279, medici-finance/assay#6389) applies. Row 7 did not execute: its command keeps the `<cell>` placeholder, and it needs an interactive operator terminal (drain off a TTY is refused not-interactive by this brief's own row 1c) plus a disposable house cell with stub desks and a live cockpit, which a dispatched verifier does not have; the next actor is an interactive operator session. Row 8 exited 1 with three PROBLEMs, on desk-tools/37, desktools-v2/65 and forge-neutral/54, each saying the protected-table acceptance transition needs --acceptance-forge to confirm human authority; no PROBLEM names desk-containers/18. Row 8a exited 2 with "--consumers: COULD-NOT-CHECK: assay:assay:desk-containers:18 is not in the diff against f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e, and the brief's delivery could not be derived". Rows 7, 8 and 8a remain the open repair ask medici-finance/assay#5472 (read open on 2026-11-13).


Risk-bearing values. Trigger: not fired (all four risk answers are present and no; the item is not irreversible; no risk-classed path). Enumerated anyway over the non-test Go files the delivery diff 560daf9068b8..2cbd6178f840 changes, plus the round-trip fix's down.go and down_settle.go constants, re-read at f9c836b11e51. Since 680102a08777 only cobra.go and cellop_cli.go changed among non-test cellctl files; neither adds a literal on the pause, drain or stop path, and every line number below is unchanged. Entries:
- drainPollMax = 10 * time.Second @ tools/desk/cmd/cellctl/drain.go:23
- drainDefaultTimeout = 20 * time.Minute @ tools/desk/cmd/cellctl/drain.go:24
- drainDefaultHandoffWait = 60 * time.Second @ tools/desk/cmd/cellctl/drain.go:25
- poll floor 10 * time.Millisecond @ tools/desk/cmd/cellctl/drain.go:35
- cadenceStopWait = 20 * time.Second @ tools/desk/cmd/cellctl/cadence.go:407
- downOwnerWait = cadenceStopWait @ tools/desk/cmd/cellctl/down.go:80
- lease poll 100 * time.Millisecond @ tools/desk/cmd/cellctl/cadence.go:472
- down STOP file mode 0600 (O_CREATE|O_EXCL) @ tools/desk/cmd/cellctl/down_settle.go:214
- config dir mode 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:304
- pause flag mode 0o600 (O_CREATE|O_EXCL) @ tools/desk/cmd/cellctl/lifecycle.go:309
- handoff dir mode 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:635
- private dir mode 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:841
- private file mode 0o600 @ tools/desk/cmd/cellctl/lifecycle.go:845

Rank: every entry is a reversible operational knob that an edit and a release undo. The file modes rank first, because a wider mode would let another account read or plant lifecycle records. The stop and owner waits come next, then the drain timings.
RISK-VALUE: DERIVED — private file mode = 0o600 @ tools/desk/cmd/cellctl/lifecycle.go:845 — the brief requires receipts written 0600 with O_CREAT|O_EXCL|O_NOFOLLOW into a cell-owned 0700 directory. Owner-only read/write is the narrowest mode the owning account can still rewrite, and the same call carries O_EXCL and oNoFollow.
RISK-VALUE: DERIVED — private dir mode = 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:841 — the brief names a cell-owned 0700 directory. Owner-only traversal keeps other accounts from listing it or racing the temporary name.
RISK-VALUE: DERIVED — cadenceStopWait = 20 * time.Second @ tools/desk/cmd/cellctl/cadence.go:407 — step 1 of the brief's per-role stop is "the role's STOP file, a 20 s lease wait", the same bound cell-wide down already used. The idle re-measure runs after it.
RISK-VALUE: DERIVED — downOwnerWait = cadenceStopWait @ tools/desk/cmd/cellctl/down.go:80 — the per-role stop waits for the interactive owner within the same 20 s bound as step 1, so the brief's single stated wait is not widened; it resolves to the literal above.
RISK-VALUE: DERIVED — drainPollMax = 10 * time.Second @ tools/desk/cmd/cellctl/drain.go:23 — the brief says drain polls "at most every 10s". drainPollCap takes a tenth of the bound, capped at this value.
RISK-VALUE: DERIVED — drainDefaultHandoffWait = 60 * time.Second @ tools/desk/cmd/cellctl/drain.go:25 — the brief says "drain --now stops after a 60s handoff bound".

Attempts: (1) 2026-11-13T06:49:09Z to 2026-11-13T06:50:49Z, the host verifyrun witness above, 14 rows executed (1, 1b, 1c, 1d, 1e, 1f, 2, 3, 4, 5, 6, 8j, 8, 8a). Row 7 did not execute because of its placeholder. This attempt is credited. The supplemental probes above ran after it, from 06:51:16Z to 06:53:58Z, and discharge no row.

**VERIFY: BLOCKED** — 12 of 15 rows pass exit 0 (1, 1b, 1c, 1d, 1e, 1f, 2, 3, 4, 5, 6, 8j). Row 7 did not execute (placeholder `<cell>`; it needs an interactive operator and a disposable house cell). Rows 8 and 8a are limits of the rows as written, not observed failures of this brief: row 8 exited 1 with PROBLEMs only on three other briefs' forge-gated acceptance transitions, and row 8a exited 2 because the delivery cannot be derived from merged main. All three rows are covered by the repair ask medici-finance/assay#5472. No acceptance obligation was observed to fail.

Verification-Attestation: medici-finance/assay#6424 run=a952b357e9fc4cf8658332912e9767a17375ba9256ede7269d08ddfeb00ac534 source=a49aa8cb6a2da82207cde13b8c935e652ce29662 brief=docs/streams/desk-containers/brief-18-drain-pause-resume-handoff.md model=claude-opus-5-5 tier=strong

Verifier notes, 2026-11-13 run at merged main a49aa8cb6a2d (claude-opus-5-5, installed desk-tools and statusgen v1.0.83, darwin-arm64 host, go1.27.4, KUBECONFIG=/dev/null). Admission: deskdispatch --check-verifier exit 0 (medici-finance/assay#6424, run a952b357e9fc). The Verify table re-derives unchanged: deskpathguard rederive reports 15 rows, 0 author-added, base a49aa8cb6a2d. This is a re-pass because inputs changed since f9c836b11e51: the intake-desk skill body (one of row 6's five files) and two changelog fragments changed; no file under tools/desk/cmd/cellctl changed. No row is classed check:ci, so every row ran on the host and no container bracket applies. The witness table above is the printed output of one statusgen verifyrun over the whole table (all 15 IDs, --dry-run so the home stayed clean, --timeout 40m), run from 14:57:13Z to 14:59:27Z with a minimal PATH (the cell's desk-tool shims, git, go, jq, /usr/bin, /bin), GOPROXY=off, GOTOOLCHAIN=local, no forge credential and no GIT_CONFIG_GLOBAL, its temporary directory outside the home. The table is copied byte for byte. The home's git status was empty before and after. No installed deskdecision was on that PATH, and the rows select only cellctl tests, so neither known host fault (medici-finance/assay#6279, medici-finance/assay#6389) applies. Row 7 did not execute: its command keeps the `<cell>` placeholder, and it needs an interactive operator terminal (drain off a TTY is refused not-interactive by this brief's own row 1c) plus a disposable house cell with stub desks and a live cockpit, which a dispatched verifier does not have; the next actor is an interactive operator session. Row 8 exited 1 with three PROBLEMs, on desk-tools/37, desktools-v2/65 and forge-neutral/54, each saying the protected-table acceptance transition needs --acceptance-forge to confirm human authority; no PROBLEM names desk-containers/18. Row 8a exited 2 with "--consumers: COULD-NOT-CHECK: assay:assay:desk-containers:18 is not in the diff against a49aa8cb6a2da82207cde13b8c935e652ce29662, and the brief's delivery could not be derived". Rows 7, 8 and 8a remain the open repair ask medici-finance/assay#5472 (read open on 2026-11-13).


Risk-bearing values. Trigger: not fired (all four risk answers are present and no; the item is not irreversible; no risk-classed path). Enumerated anyway over the non-test Go files the delivery diff 560daf9068b8..2cbd6178f840 changes, plus the round-trip fix's down.go and down_settle.go constants, re-read at a49aa8cb6a2d. No file under tools/desk/cmd/cellctl changed since f9c836b11e51, and every line below was re-read at this commit. Entries:
- drainPollMax = 10 * time.Second @ tools/desk/cmd/cellctl/drain.go:23
- drainDefaultTimeout = 20 * time.Minute @ tools/desk/cmd/cellctl/drain.go:24
- drainDefaultHandoffWait = 60 * time.Second @ tools/desk/cmd/cellctl/drain.go:25
- poll floor 10 * time.Millisecond @ tools/desk/cmd/cellctl/drain.go:35
- cadenceStopWait = 20 * time.Second @ tools/desk/cmd/cellctl/cadence.go:407
- downOwnerWait = cadenceStopWait @ tools/desk/cmd/cellctl/down.go:80
- lease poll 100 * time.Millisecond @ tools/desk/cmd/cellctl/cadence.go:472
- down STOP file mode 0600 (O_CREATE|O_EXCL) @ tools/desk/cmd/cellctl/down_settle.go:214
- config dir mode 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:304
- pause flag mode 0o600 (O_CREATE|O_EXCL) @ tools/desk/cmd/cellctl/lifecycle.go:309
- handoff dir mode 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:635
- private dir mode 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:841
- private file mode 0o600 @ tools/desk/cmd/cellctl/lifecycle.go:845

Rank: every entry is a reversible operational knob that an edit and a release undo. The file modes rank first, because a wider mode would let another account read or plant lifecycle records. The stop and owner waits come next, then the drain timings.
RISK-VALUE: DERIVED — private file mode = 0o600 @ tools/desk/cmd/cellctl/lifecycle.go:845 — the brief requires receipts written 0600 with O_CREAT|O_EXCL|O_NOFOLLOW into a cell-owned 0700 directory. Owner-only read/write is the narrowest mode the owning account can still rewrite, and the same call carries O_EXCL and oNoFollow.
RISK-VALUE: DERIVED — private dir mode = 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:841 — the brief names a cell-owned 0700 directory. Owner-only traversal keeps other accounts from listing it or racing the temporary name.
RISK-VALUE: DERIVED — cadenceStopWait = 20 * time.Second @ tools/desk/cmd/cellctl/cadence.go:407 — step 1 of the brief's per-role stop is "the role's STOP file, a 20 s lease wait", the same bound cell-wide down already used. The idle re-measure runs after it.
RISK-VALUE: DERIVED — downOwnerWait = cadenceStopWait @ tools/desk/cmd/cellctl/down.go:80 — the per-role stop waits for the interactive owner within the same 20 s bound as step 1, so the brief's single stated wait is not widened; it resolves to the literal above.
RISK-VALUE: DERIVED — drainPollMax = 10 * time.Second @ tools/desk/cmd/cellctl/drain.go:23 — the brief says drain polls "at most every 10s". drainPollCap takes a tenth of the bound, capped at this value.
RISK-VALUE: DERIVED — drainDefaultHandoffWait = 60 * time.Second @ tools/desk/cmd/cellctl/drain.go:25 — the brief says "drain --now stops after a 60s handoff bound".

Attempts: (1) 2026-11-13T14:57:13Z to 2026-11-13T14:59:27Z, the host verifyrun witness above, 14 rows executed (1, 1b, 1c, 1d, 1e, 1f, 2, 3, 4, 5, 6, 8j, 8, 8a). Row 7 did not execute because of its placeholder. This attempt is credited. The supplemental probes above ran after it, from 14:59:42Z to 15:02:58Z, and discharge no row.

**VERIFY: BLOCKED** — 12 of 15 rows pass exit 0 (1, 1b, 1c, 1d, 1e, 1f, 2, 3, 4, 5, 6, 8j). Row 7 did not execute (placeholder `<cell>`; it needs an interactive operator and a disposable house cell). Rows 8 and 8a are limits of the rows as written, not observed failures of this brief: row 8 exited 1 with PROBLEMs only on three other briefs' forge-gated acceptance transitions, and row 8a exited 2 because the delivery cannot be derived from merged main. All three rows are covered by the repair ask medici-finance/assay#5472. No acceptance obligation was observed to fail.

Verification-Attestation: medici-finance/assay#6637 run=256a95d55263ac8e1b1fe9d8d63266069a0ca76fb7a546e4da8887953b172210 source=0240956217eb1a624609e37d675d2beaf443dfe9 brief=docs/streams/desk-containers/brief-18-drain-pause-resume-handoff.md model=claude-opus-5-5 tier=strong

Verifier notes, 2026-11-16 run at merged main 0240956217eb (claude-opus-5-5, installed desk-tools and statusgen v1.0.85, darwin-arm64 host, go1.27.4, git 2.56.1, KUBECONFIG=/dev/null). Admission: deskdispatch --check-verifier exit 0 before the run and again after it (medici-finance/assay#6637, run 256a95d55263, capability verifier-attestation=checked-clean). The Verify table re-derives unchanged: deskpathguard rederive exit 0, 15 rows, every row from-base. This is a re-pass because inputs changed since a49aa8cb6a2d: drain.go, lifecycle.go, cadence.go and down_settle.go gained a pause-owner stamp (drainOpts.Owner, pauseAs, resumeWhere) and a readDownStop split, and all five of row 6's skill bodies changed. No row is classed check:ci, so every row ran on the host and no container bracket applies. The witness table above is the printed output of one statusgen verifyrun over the whole table (all 15 IDs, --dry-run so the home stayed clean, --timeout 40m), run from 17:09:15Z to 17:18:05Z with a minimal PATH (git, go, jq, the installed statusgen, the cell's desk-tool shims, /usr/bin, /bin), GOPROXY=off, GOTOOLCHAIN=local, no forge credential in the environment, its temporary directory outside the home. The table is copied byte for byte. The home's git status was empty before and after. Row 7 did not execute: its command keeps the `<cell>` placeholder, and it needs an interactive operator terminal (drain off a TTY is refused not-interactive by this brief's own row 1c) plus a disposable house cell with stub desks and a live cockpit, which a dispatched verifier does not have; the next actor is an interactive operator session. Row 8 exited 1 with three PROBLEMs, on desk-tools/37, desktools-v2/65 and forge-neutral/54, each reading "protected table: acceptance transition: could-not-check repository authority: repository origin authority is unavailable: an include may affect authority"; no PROBLEM names desk-containers/18. Row 8a exited 2 with "--consumers: COULD-NOT-CHECK: assay:assay:desk-containers:18 is not in the diff against 0240956217eb1a624609e37d675d2beaf443dfe9, and the brief's delivery could not be derived". Both are the instrument's own could-not-check, not observed failures of this brief. Rows 7, 8 and 8a remain under the repair ask medici-finance/assay#5472 (not re-read this run).


Risk-bearing values. Trigger: not fired (all four risk answers are present and no; the item is not irreversible; no risk-classed path). Enumerated anyway over the non-test Go files the delivery diff 560daf9068b8..2cbd6178f840 changes, plus the round-trip fix's down.go and down_settle.go constants, re-read at 0240956217eb. Since a49aa8cb6a2d the changes to drain.go, lifecycle.go, cadence.go and down_settle.go add a pause-owner field and refactor helpers; they add no literal, and lifecycle.go and cadence.go lines shifted. Entries:
- drainPollMax = 10 * time.Second @ tools/desk/cmd/cellctl/drain.go:23
- drainDefaultTimeout = 20 * time.Minute @ tools/desk/cmd/cellctl/drain.go:24
- drainDefaultHandoffWait = 60 * time.Second @ tools/desk/cmd/cellctl/drain.go:25
- poll floor 10 * time.Millisecond @ tools/desk/cmd/cellctl/drain.go:35
- cadenceStopWait = 20 * time.Second @ tools/desk/cmd/cellctl/cadence.go:414
- downOwnerWait = cadenceStopWait @ tools/desk/cmd/cellctl/down.go:80
- lease poll 100 * time.Millisecond @ tools/desk/cmd/cellctl/cadence.go:479
- down STOP file mode 0600 (O_CREATE|O_EXCL) @ tools/desk/cmd/cellctl/down_settle.go:214
- config dir mode 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:310
- pause flag mode 0o600 (O_CREATE|O_EXCL) @ tools/desk/cmd/cellctl/lifecycle.go:315
- handoff dir mode 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:647
- private dir mode 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:853
- private file mode 0o600 @ tools/desk/cmd/cellctl/lifecycle.go:857

Rank: every entry is a reversible operational knob that an edit and a release undo. The file modes rank first, because a wider mode would let another account read or plant lifecycle records. The stop and owner waits come next, then the drain timings.
RISK-VALUE: DERIVED — private file mode = 0o600 @ tools/desk/cmd/cellctl/lifecycle.go:857 — the brief requires receipts written 0600 with O_CREAT|O_EXCL|O_NOFOLLOW into a cell-owned 0700 directory. Owner-only read/write is the narrowest mode the owning account can still rewrite, and the same call carries O_EXCL and oNoFollow.
RISK-VALUE: DERIVED — private dir mode = 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:853 — the brief names a cell-owned 0700 directory. Owner-only traversal keeps other accounts from listing it or racing the temporary name.
RISK-VALUE: DERIVED — cadenceStopWait = 20 * time.Second @ tools/desk/cmd/cellctl/cadence.go:414 — step 1 of the brief's per-role stop is "the role's STOP file, a 20 s lease wait", the same bound cell-wide down already used. The idle re-measure runs after it.
RISK-VALUE: DERIVED — downOwnerWait = cadenceStopWait @ tools/desk/cmd/cellctl/down.go:80 — the per-role stop waits for the interactive owner within the same 20 s bound as step 1, so the brief's single stated wait is not widened; it resolves to the literal above.
RISK-VALUE: DERIVED — drainPollMax = 10 * time.Second @ tools/desk/cmd/cellctl/drain.go:23 — the brief says drain polls "at most every 10s". drainPollCap takes a tenth of the bound, capped at this value.
RISK-VALUE: DERIVED — drainDefaultHandoffWait = 60 * time.Second @ tools/desk/cmd/cellctl/drain.go:25 — the brief says "drain --now stops after a 60s handoff bound".

Attempts: (1) 2026-11-16T17:09:00Z to 2026-11-16T17:09:00Z, verifyrun with a PATH lacking the desk-tool shims; its pre-work admission could not find deskdispatch and no row executed (0 rows); discarded, superseded by attempt 2. (2) 2026-11-16T17:09:15Z to 2026-11-16T17:18:05Z, the host verifyrun witness above, 14 rows executed (1, 1b, 1c, 1d, 1e, 1f, 2, 3, 4, 5, 6, 8j, 8, 8a). Row 7 did not execute because of its placeholder. This attempt is credited. The supplemental probes above ran after it, from 17:18:25Z to 17:23:28Z, and discharge no row.

**VERIFY: BLOCKED** — 12 of 15 rows pass exit 0 (1, 1b, 1c, 1d, 1e, 1f, 2, 3, 4, 5, 6, 8j). Row 7 did not execute (placeholder `<cell>`; it needs an interactive operator and a disposable house cell). Rows 8 and 8a are limits of the rows as written, not observed failures of this brief: row 8 exited 1 with PROBLEMs only on three other briefs' protected-table acceptance transitions (repository authority could-not-check), and row 8a exited 2 because the delivery cannot be derived from merged main. No acceptance obligation was observed to fail.

Verification-Attestation: medici-finance/assay#6948 run=7b068ae3984aeda879d91e879a6439181dba8d34599fab1d2fa2829fa5d1c266 source=9c845402c8c00d7c14bda75cd5222fff907fd05d brief=docs/streams/desk-containers/brief-18-drain-pause-resume-handoff.md model=claude-opus-5-5 tier=strong

Verifier notes, 2026-11-18 run at merged main 9c845402c8c0 (claude-opus-5-5, installed desk-tools and statusgen v1.0.87, darwin-arm64 host, go1.27.4, git 2.56.1, KUBECONFIG=/dev/null). Admission: deskdispatch --check-verifier exit 0 before the run and again after it (medici-finance/assay#6948, run 7b068ae3984a, capability verifier-attestation=checked-clean). The Verify table re-derives unchanged: deskpathguard rederive reports 15 rows, 0 author-added, base 9c845402c8c0. This is a re-pass because inputs changed since 0240956217eb: 35 files under the cellctl command changed, among them the herdr role-tab labelling fix (medici-finance/assay#6698), which changes role_surface.go, up.go and down.go and adds three row-1e mutants to the lifecycle mutation spec; three of row 6's skill bodies changed too. That fix labels a herdr tab with the bare role, while this brief's Context still describes a cell-prefixed label. The workspace binding is still checked, the old receipt form is still accepted, and no Verify row's Expect is contradicted, so this is a wording drift in the brief, not a failed obligation. No row is classed check:ci, so every row ran on the host and no container bracket applies. The witness table above is the printed output of one statusgen verifyrun over the whole table (all 15 IDs, --dry-run so the home stayed clean, --timeout 40m), run from 16:58:47Z to 17:01:35Z with a minimal PATH (git, go, gofmt, jq, the cell's desk-tool shims, /usr/bin, /bin), the declared Git environment (GIT_CONFIG_GLOBAL=/dev/null, GIT_CONFIG_NOSYSTEM=1, GIT_CONFIG_COUNT=0, GIT_TERMINAL_PROMPT=0), GOPROXY=off, GOTOOLCHAIN=local, no forge credential in the environment, and its temporary directory outside the home. The table is copied byte for byte. The home's git status was empty before and after. Row 7 did not execute: its command keeps the `<cell>` placeholder, and it needs an interactive operator terminal (drain off a TTY is refused not-interactive by this brief's own row 1c) plus a disposable house cell with stub desks and a live cockpit, which a dispatched verifier does not have; the next actor is an interactive operator session. Row 8 exited 1 with three PROBLEMs, on desk-tools/37, desktools-v2/65 and forge-neutral/54, each reading "protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required"; no PROBLEM names desk-containers/18. Row 8a exited 2 with "--consumers: COULD-NOT-CHECK: assay:assay:desk-containers:18 is not in the diff against 9c845402c8c00d7c14bda75cd5222fff907fd05d, and the brief's delivery could not be derived: the committed Evidence has no Verification-Table marker naming the delivery". Both are the instrument's own could-not-check, not observed failures of this brief. Rows 7, 8 and 8a remain under the open repair ask medici-finance/assay#5472 (re-read this run: open).


Risk-bearing values. Trigger: not fired (all four risk answers are present and no; the item is not irreversible; no risk-classed path). Enumerated anyway over the non-test Go files the delivery diff 560daf9068b8..2cbd6178f840 changes, plus the round-trip fix's down.go and down_settle.go constants, re-read at 9c845402c8c0. Since 0240956217eb no literal changed; the per-session stream-roots change shifted cadence.go by five lines and the herdr fix shifted down.go by one. Entries:
- drainPollMax = 10 * time.Second @ tools/desk/cmd/cellctl/drain.go:23
- drainDefaultTimeout = 20 * time.Minute @ tools/desk/cmd/cellctl/drain.go:24
- drainDefaultHandoffWait = 60 * time.Second @ tools/desk/cmd/cellctl/drain.go:25
- poll floor 10 * time.Millisecond @ tools/desk/cmd/cellctl/drain.go:35
- cadenceStopWait = 20 * time.Second @ tools/desk/cmd/cellctl/cadence.go:419
- downOwnerWait = cadenceStopWait @ tools/desk/cmd/cellctl/down.go:79
- lease poll 100 * time.Millisecond @ tools/desk/cmd/cellctl/cadence.go:484
- cell-wide STOP file mode 0600 @ tools/desk/cmd/cellctl/cadence.go:325
- down STOP file mode 0600 (O_CREATE|O_EXCL) @ tools/desk/cmd/cellctl/down_settle.go:214
- config dir mode 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:310
- pause flag mode 0o600 (O_CREATE|O_EXCL) @ tools/desk/cmd/cellctl/lifecycle.go:315
- handoff dir mode 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:647
- private dir mode 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:853
- private file mode 0o600 @ tools/desk/cmd/cellctl/lifecycle.go:857

Rank: every entry is a reversible operational knob that an edit and a release undo. The file modes rank first, because a wider mode would let another account read or plant lifecycle records. The stop and owner waits come next, then the drain timings.
RISK-VALUE: DERIVED — private file mode = 0o600 @ tools/desk/cmd/cellctl/lifecycle.go:857 — the brief requires receipts written 0600 with O_CREAT|O_EXCL|O_NOFOLLOW into a cell-owned 0700 directory. Owner-only read/write is the narrowest mode the owning account can still rewrite, and the same call carries O_EXCL and oNoFollow.
RISK-VALUE: DERIVED — private dir mode = 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:853 — the brief names a cell-owned 0700 directory. Owner-only traversal keeps other accounts from listing it or racing the temporary name.
RISK-VALUE: DERIVED — cadenceStopWait = 20 * time.Second @ tools/desk/cmd/cellctl/cadence.go:419 — step 1 of the brief's per-role stop is "the role's STOP file, a 20 s lease wait", the same bound cell-wide down already used. The idle re-measure runs after it.
RISK-VALUE: DERIVED — downOwnerWait = cadenceStopWait @ tools/desk/cmd/cellctl/down.go:79 — the per-role stop waits for the interactive owner within the same 20 s bound as step 1, so the brief's single stated wait is not widened; it resolves to the literal above.
RISK-VALUE: DERIVED — drainPollMax = 10 * time.Second @ tools/desk/cmd/cellctl/drain.go:23 — the brief says drain polls "at most every 10s". drainPollCap takes a tenth of the bound, capped at this value.
RISK-VALUE: DERIVED — drainDefaultHandoffWait = 60 * time.Second @ tools/desk/cmd/cellctl/drain.go:25 — the brief says "drain --now stops after a 60s handoff bound".

Attempts: (1) 2026-11-18T16:58:47Z to 2026-11-18T17:01:35Z, the host verifyrun witness above, 14 rows executed (1, 1b, 1c, 1d, 1e, 1f, 2, 3, 4, 5, 6, 8j, 8, 8a). Row 7 did not execute because of its placeholder. This attempt is uncredited (credit-unchecked); the correction note below records the credit check. The supplemental probes above ran after it, from 17:01:55Z to 17:15:32Z, and discharge no row. A first supp-f run at 17:04:04Z used a copy that lacked the repository's schema files, so its baseline was red and the harness discarded it; it is a setup fault in the probe, not a finding, and the 17:06:38Z run on a full copy replaces it.

**VERIFY: BLOCKED** — 12 of 15 rows pass exit 0 (1, 1b, 1c, 1d, 1e, 1f, 2, 3, 4, 5, 6, 8j). Row 7 did not execute (placeholder `<cell>`; it needs an interactive operator and a disposable house cell). Rows 8 and 8a are limits of the rows as written, not observed failures of this brief: row 8 exited 1 with PROBLEMs only on three other briefs' protected-table acceptance transitions (human authority could-not-check without --acceptance-forge), and row 8a exited 2 because the delivery cannot be derived from merged main. All three rows are covered by the open repair ask medici-finance/assay#5472. No acceptance obligation was observed to fail.

### Correction note: 2026-11-18, verifier App (claude-opus-5-5 verifier, strong tier), merged main c5df2f7f09bb355c9fcd4aad94994a781112c191

This note corrects the credit statement in the 2026-11-18 pass's Attempts line above. That pass's rows, witness table and verdict stand. No Verify row was re-run for this note.

- `statusgen verifyrun --bracket-digest --witness <this brief> --credit --source 9c845402c8c00d7c14bda75cd5222fff907fd05d` (the source that pass's attestation names), run against this brief as it stood on the Evidence branch, printed no `credit=` line and exited 2. Its stderr reads "statusgen verifyrun --bracket-digest: docs/streams/desk-containers/brief-18-drain-pause-resume-handoff.md carries no Admission-Bracket: line, so there is nothing to check". That pass is a host witness with no container bracket, because no row is classed check:ci, and the credit check reads a witness with no bracket as could-not-check.
- The pass's one attempt (2026-11-18T16:58:47Z to 2026-11-18T17:01:35Z, 14 rows) is therefore uncredited (credit-unchecked), as its outcome record states. The earlier wording, "This attempt is credited", was wrong and is corrected above.
- The brief and every input the outcome record declares are byte-identical at 9c845402c8c0 and at c5df2f7f09bb, the merged main this note's admission binds. The re-issued outcome record therefore observes the same inputs.

Verification-Attestation: medici-finance/assay#7056 run=7cd766002acfb1831926c2530f1145a9debd307c126c1a5265d5445e0638eec5 source=c5df2f7f09bb355c9fcd4aad94994a781112c191 brief=docs/streams/desk-containers/brief-18-drain-pause-resume-handoff.md model=claude-opus-5-5 tier=strong

**VERIFY: BLOCKED** — unchanged from the 2026-11-18 pass above: 12 of 15 rows pass exit 0; rows 7, 8 and 8a are held under the open repair ask medici-finance/assay#5472. No acceptance obligation was observed to fail.

Verification-Attestation: medici-finance/assay#7455 run=599b445e2ecc498d1632874c816c1eb97068c0af6bc1293199a623243bc19140 source=e4acd02ff3eb2724940ece59d38b1f646f9dee9f brief=docs/streams/desk-containers/brief-18-drain-pause-resume-handoff.md model=claude-opus-5-5 tier=strong

Verifier notes, 2026-11-22 run at merged main e4acd02ff3eb (claude-opus-5-5, strong tier; installed desk-tools and statusgen v1.0.91; darwin-arm64 host; go1.27.4; git 2.56.1; KUBECONFIG=/dev/null; the kit's verifier Git environment). This pass replaces the earlier Evidence PR medici-finance/assay#7230 and is a fresh run of the whole table.

- Admission: `deskdispatch --check-verifier` exited 0 before any row ran (medici-finance/assay#7455, run 599b445e2ecc, capability verifier-attestation=checked-clean, source e4acd02ff3eb).
- Table: `deskpathguard rederive` exited 0 and reports 15 rows, 0 author-added, base e4acd02ff3eb. The table at this source is the repaired one. The repair PR medici-finance/assay#7018 merged at efb137c2266e, after the driver's ruling https://github.com/medici-finance/assay/issues/5472#issuecomment-6988533049. Row 8 now carries --acceptance-forge, row 8a pins the delivery merge of medici-finance/assay#5415 (2cbd6178f840) and its first parent (560daf9068b8), and row 7 is marked an operator row that the driver runs and witnesses.
- No row is classed check:ci, so the whole table ran as one host `statusgen verifyrun` with no row selection and no container bracket. Fail-first does not apply: all four risk answers are present and no, and no row is risk-bearing.
- The witness table above is the only record of row results: 14 rows exited 0 and passed; row 7 is could-not-run.
- Rows 8 and 8a pass on their own tool-stamped witness rows, as now written. No row is credited by hand.
- Row 7 is could-not-run. verifyrun refused it on the unsubstituted placeholder <cell>, and its own Expect cell makes it an operator row for the driver at an interactive terminal, never for a dispatched verifier. The next actor is the driver, under the open issue medici-finance/assay#5472 and the ruling above.
- `statusgen verifyrun --check` on this brief exited 2: "14 pass, 0 fail, 1 could-not-run/missing (of 15 Verify rows); 0 author-added with no acceptance credit". Its only non-pass line is "row 7: could-not-run — the witness records could-not-run — the row produced no verdict".
- Credit check: `statusgen verifyrun --bracket-digest --witness` on this brief with `--credit --source e4acd02ff3eb2724940ece59d38b1f646f9dee9f` exited 2, printing "carries no Admission-Bracket: line, so there is nothing to check". The attempt is therefore uncredited (credit-unchecked).


Risk-bearing values. Trigger: not fired. All four risk answers are present and no, the item is not irreversible, and no path is risk-classed. The enumeration was done anyway, over the non-test Go files the delivery diff 560daf9068b8..2cbd6178f840 changes plus the down.go and down_settle.go constants, re-read at e4acd02ff3eb. Since the 2026-11-18 pass no literal changed. The down STOP file mode moved from line 214 to line 194 of down_settle.go. Entries:
- drainPollMax = 10 * time.Second @ tools/desk/cmd/cellctl/drain.go:23
- drainDefaultTimeout = 20 * time.Minute @ tools/desk/cmd/cellctl/drain.go:24
- drainDefaultHandoffWait = 60 * time.Second @ tools/desk/cmd/cellctl/drain.go:25
- poll floor 10 * time.Millisecond @ tools/desk/cmd/cellctl/drain.go:35
- cadenceStopWait = 20 * time.Second @ tools/desk/cmd/cellctl/cadence.go:419
- downOwnerWait = cadenceStopWait @ tools/desk/cmd/cellctl/down.go:79
- lease poll 100 * time.Millisecond @ tools/desk/cmd/cellctl/cadence.go:484
- cell-wide STOP file mode 0600 @ tools/desk/cmd/cellctl/cadence.go:325
- down STOP file mode 0600 (O_CREATE|O_EXCL) @ tools/desk/cmd/cellctl/down_settle.go:194
- config dir mode 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:310
- pause flag mode 0o600 (O_CREATE|O_EXCL) @ tools/desk/cmd/cellctl/lifecycle.go:315
- handoff dir mode 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:647
- private dir mode 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:853
- private file mode 0o600 @ tools/desk/cmd/cellctl/lifecycle.go:857

Rank: every entry is a reversible operational knob that an edit and a release undo. The file modes rank first, because a wider mode would let another account read or plant lifecycle records. The stop and owner waits come next, then the drain timings.
RISK-VALUE: DERIVED — private file mode = 0o600 @ tools/desk/cmd/cellctl/lifecycle.go:857 — the brief requires receipts written 0600 with O_CREAT|O_EXCL|O_NOFOLLOW into a cell-owned 0700 directory. Owner-only read/write is the narrowest mode the owning account can still rewrite, and the same call carries O_EXCL and oNoFollow.
RISK-VALUE: DERIVED — private dir mode = 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:853 — the brief names a cell-owned 0700 directory. Owner-only traversal keeps other accounts from listing it or racing the temporary name.
RISK-VALUE: DERIVED — cadenceStopWait = 20 * time.Second @ tools/desk/cmd/cellctl/cadence.go:419 — step 1 of the brief's per-role stop is "the role's STOP file, a 20 s lease wait", the same bound cell-wide down already used. The idle re-measure runs after it.
RISK-VALUE: DERIVED — downOwnerWait = cadenceStopWait @ tools/desk/cmd/cellctl/down.go:79 — the per-role stop waits for the interactive owner within the same 20 s bound as step 1, so the brief's single stated wait is not widened. It resolves to the literal above.
RISK-VALUE: DERIVED — drainPollMax = 10 * time.Second @ tools/desk/cmd/cellctl/drain.go:23 — the brief says drain polls "at most every 10s". drainPollCap takes a tenth of the bound, capped at this value.
RISK-VALUE: DERIVED — drainDefaultHandoffWait = 60 * time.Second @ tools/desk/cmd/cellctl/drain.go:25 — the brief says "drain --now stops after a 60s handoff bound".

Attempts: (1) 2026-11-22T19:26:00Z to 2026-11-22T19:27:57Z, the host verifyrun witness above, 14 rows executed (1, 1b, 1c, 1d, 1e, 1f, 2, 3, 4, 5, 6, 8j, 8, 8a). Row 7 was refused on its placeholder. The attempt is uncredited (credit-unchecked), per the credit check above. The supplemental probes ran after it, from 19:28:19Z to 19:28:26Z, and discharge no row.

**VERIFY: BLOCKED** — 14 of 15 rows pass on the tool witness (1, 1b, 1c, 1d, 1e, 1f, 2, 3, 4, 5, 6, 8j, 8, 8a). Row 7 is could-not-run: it is the driver's operator row (gate:human) under medici-finance/assay#5472, and a dispatched verifier may not run it. No acceptance obligation was observed to fail.

Verification-Attestation: medici-finance/assay#7569 run=5b60d7a995150d144533e12bde03619105003105a097ec4405f514075eb7f784 source=034614a8c462b094fa7ec9396c4d70f6e6595a80 brief=docs/streams/desk-containers/brief-18-drain-pause-resume-handoff.md model=claude-opus-5-5 tier=strong

Verifier notes, 2026-11-24 run at merged main 034614a8c462 (claude-opus-5-5, strong tier; installed desk-tools and statusgen v1.0.92; darwin-arm64 host; go1.27.4; git 2.56.1; KUBECONFIG=/dev/null; the kit's verifier Git environment). This is a fresh run of the whole table. Since the 2026-11-22 pass at e4acd02ff3eb, nothing under tools/desk/cmd/cellctl or plugins/assay/references/handoff-note.md has changed; the only change under schemas/ is four lines in review-observation-v1.json, which this brief does not use.

- Admission: `deskdispatch --check-verifier` exited 0 before any row ran (medici-finance/assay#7569, run 5b60d7a99515, source 034614a8c462).
- Table: `deskpathguard rederive` reports 15 rows, 0 author-added, base 034614a8c462.
- No row is classed check:ci, so the whole table ran as one host `statusgen verifyrun` with no row selection and no container bracket. Fail-first does not apply: all four risk answers are present and no, and no row is risk-bearing.
- The witness table above is the only record of row results. 13 rows exited 0 and passed (1, 1b, 1c, 1d, 1e, 1f, 2, 3, 4, 5, 6, 8j, 8a). Row 7 is could-not-run. Row 8 is recorded as fail with exit 5. No row is credited by hand.
- Row 7 is could-not-run. verifyrun refused it on the unsubstituted placeholder <cell>. Its Expect cell makes it an operator row for the driver at an interactive terminal, never for a dispatched verifier. The next actor is the driver, under the open issue medici-finance/assay#5472.
- Row 8 recorded exit 5. That exit is the lint's REFUSED-configuration code: the configuration could not be read, so trust-dependent checks could not be checked. Nothing in it says the tree failed lint. Under v1.0.92 each admitted row runs with a fresh, empty HOME and TMPDIR. A host row gets no roster in that HOME, so `statusgen --lint` cannot load its trust configuration and stops before it lints the tree. The same row passed with exit 0 on 2026-11-22 under v1.0.91. The cellctl code, the handoff reference and this brief's Verify table are unchanged since then; only the runner's environment changed. This is a could-not-check by the instrument, not an observed failure of this brief's deliverable. The fix belongs to the verifier lane (give admitted `--acceptance-forge` lint rows the roster) or to the check definition, not to this brief's code. That class is filed as medici-finance/assay#7103 (admitted host rows get no roster), and this row 8 instance was reported there on 2026-11-24.
- `statusgen verifyrun --check` on this brief exited 2: "13 pass, 1 fail, 1 could-not-run/missing (of 15 Verify rows); 0 author-added with no acceptance credit". Its non-pass lines are "row 7: could-not-run — the witness records could-not-run — the row produced no verdict" and "row 8: fail — the witness records a failure".
- Credit check: `statusgen verifyrun --bracket-digest --witness` on this brief with `--credit --source 034614a8c462b094fa7ec9396c4d70f6e6595a80` exited 2, printing "carries no Admission-Bracket: line, so there is nothing to check". The attempt is therefore uncredited (credit-unchecked).

Supplemental host checks. None of them carries acceptance credit, and none discharges a row.
- Row 8's command with the roster in place, run by hand right after the witness (17:11:21Z to 17:12:24Z), with no forge read variable: exit 1, "LINT: FAIL 3 problem(s)". All three PROBLEM lines name other briefs (desk-tools/37, desktools-v2/65, forge-neutral/54). Each one says the human approval for an acceptance transition could not be corroborated, because no forge read variable was set. None names desk-containers/18.
- Row 8's command with an empty HOME and TMPDIR (17:12:57Z): exit 5, "LINT: REFUSED configuration; trust-dependent checks could-not-check". This reproduces the witness's exit and shows its cause.
- Row 8's command with the roster in place and the verifier App's minted read credential as the forge variable (17:14:57Z to 17:16:50Z): exit 0, "LINT: PASS", with zero PROBLEM lines. The acceptance approvals were read from the forge. The output for this brief is NOTICE lines only (gotest-run-vacuous, id-dereference, declared-files, outcome-name), and none of them is a lint problem.
- The eleven go test selectors of rows 1, 1b, 1c, 1d, 1e, 1f, 2, 3, 4, 5 and 8j, run together in one go test invocation with -count=1 -v (17:17:12Z to 17:17:25Z), only to read the PASS lines: exit 0, eleven "--- PASS" lines (one per named test) and zero "--- FAIL", ending "ok github.com/medici-finance/assay/tools/desk/cmd/cellctl 8.404s". Row 6's grep in the same window listed all five SKILL.md files.

Risk-bearing values. Trigger: not fired. All four risk answers are present and no, the item is not irreversible, and no path is risk-classed. The enumeration was done anyway, over the non-test Go files that the delivery diff 560daf9068b8..2cbd6178f840 changes, plus the down.go and down_settle.go constants, re-read at 034614a8c462. Since the 2026-11-22 pass no literal and no line number has changed. Entries:
- drainPollMax = 10 * time.Second @ tools/desk/cmd/cellctl/drain.go:23
- drainDefaultTimeout = 20 * time.Minute @ tools/desk/cmd/cellctl/drain.go:24
- drainDefaultHandoffWait = 60 * time.Second @ tools/desk/cmd/cellctl/drain.go:25
- poll floor 10 * time.Millisecond @ tools/desk/cmd/cellctl/drain.go:35
- cadenceStopWait = 20 * time.Second @ tools/desk/cmd/cellctl/cadence.go:419
- downOwnerWait = cadenceStopWait @ tools/desk/cmd/cellctl/down.go:79
- lease poll 100 * time.Millisecond @ tools/desk/cmd/cellctl/cadence.go:484
- cell-wide STOP file mode 0600 @ tools/desk/cmd/cellctl/cadence.go:325
- down STOP file mode 0600 (O_CREATE|O_EXCL) @ tools/desk/cmd/cellctl/down_settle.go:194
- config dir mode 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:310
- pause flag mode 0o600 (O_CREATE|O_EXCL) @ tools/desk/cmd/cellctl/lifecycle.go:315
- handoff dir mode 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:647
- private dir mode 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:853
- private file mode 0o600 @ tools/desk/cmd/cellctl/lifecycle.go:857

Rank: every entry is a reversible operational knob that an edit and a release can undo. The file modes rank first, because a wider mode would let another account read or plant lifecycle records. The stop and owner waits come next, then the drain timings.
RISK-VALUE: DERIVED — private file mode = 0o600 @ tools/desk/cmd/cellctl/lifecycle.go:857 — the brief requires receipts written 0600 with O_CREAT|O_EXCL|O_NOFOLLOW into a cell-owned 0700 directory. Owner-only read/write is the narrowest mode that still lets the owning account rewrite the file, and the same call carries O_EXCL and oNoFollow.
RISK-VALUE: DERIVED — private dir mode = 0o700 @ tools/desk/cmd/cellctl/lifecycle.go:853 — the brief names a cell-owned 0700 directory. Owner-only traversal keeps other accounts from listing it or racing the temporary name.
RISK-VALUE: DERIVED — cadenceStopWait = 20 * time.Second @ tools/desk/cmd/cellctl/cadence.go:419 — step 1 of the brief's per-role stop is "the role's STOP file, a 20 s lease wait", the same bound that cell-wide down already used. The idle re-measure runs after it.
RISK-VALUE: DERIVED — downOwnerWait = cadenceStopWait @ tools/desk/cmd/cellctl/down.go:79 — the per-role stop waits for the interactive owner within the same 20 s bound as step 1, so the brief's single stated wait is not widened. It resolves to the literal above.
RISK-VALUE: DERIVED — drainPollMax = 10 * time.Second @ tools/desk/cmd/cellctl/drain.go:23 — the brief says drain polls "at most every 10s". drainPollCap takes a tenth of the bound, capped at this value.
RISK-VALUE: DERIVED — drainDefaultHandoffWait = 60 * time.Second @ tools/desk/cmd/cellctl/drain.go:25 — the brief says "drain --now stops after a 60s handoff bound".

Attempts: (1) 2026-11-24T17:10:38Z to 2026-11-24T17:11:13Z, the host verifyrun witness above, 14 rows executed (1, 1b, 1c, 1d, 1e, 1f, 2, 3, 4, 5, 6, 8j, 8, 8a). Row 7 was refused on its placeholder. The attempt is uncredited (credit-unchecked), per the credit check above. The supplemental checks ran after it, from 17:11:21Z to 17:17:25Z, and discharge no row.

**VERIFY: BLOCKED** — 13 of 15 rows pass on the tool witness (1, 1b, 1c, 1d, 1e, 1f, 2, 3, 4, 5, 6, 8j, 8a). Row 7 is could-not-run: it is the driver's operator row (gate:human) under medici-finance/assay#5472, and a dispatched verifier may not run it. Row 8 is could-not-run, although its witness cell reads fail exit=5: exit 5 is the lint's REFUSED-configuration code, not a lint result, because under v1.0.92 the admitted row's fresh HOME has no roster (medici-finance/assay#7103). With the roster and a forge read credential the same command gives "LINT: PASS". No acceptance obligation of this brief was observed to fail.



## Review
Gate: model. All four risk answers are no: the transitions only add stops and stop only the named roles through the per-role `down <cell> <role...>`, after the drain has waited them idle and re-measured the idle signal per mode, and only after re-verifying the window's live identity against its receipt (a mismatch or stale receipt refuses), so a sibling's or another cell's window is not closed; the cell-wide `down` is never used here; abandonment needs an interactive confirm on a plan that lists every abandoned item as an unknown outcome. The reviewer checks rows 2, 4 and 5, the last one being the guarantee that the interim mechanism stays replaceable.
