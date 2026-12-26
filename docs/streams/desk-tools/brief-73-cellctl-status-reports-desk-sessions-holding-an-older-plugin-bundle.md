---
brief: assay:assay:desk-tools:73
title: cellctl status reports desk sessions holding an older plugin bundle
why: >-
  A desk session loads the plugin bundle once, when it starts. After a catch-up PR merges and the
  pin moves, every session that is already running keeps the older skills until it is relaunched.
  Nothing tells the operator which sessions those are. `cellctl cycle` already does the remedy
  (drain, sync the plugin to the pin, restart, confirm a heartbeat), but no record says which
  bundle each running session started with. This brief records it at launch and reports any
  session behind the pin in `cellctl status`, naming the `cellctl cycle` line to run.
wave: 1
depends: []
unblocks: []
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: [9460]
schema: brief-v2
version: 4
authored: 2026-12-21 by a scoping session for issue 9460
sources:
  - "medici-finance/assay#9460 — item 4 of the catch-up proposal: after the catch-up merges, cellctl reports which of the cell's desk sessions still hold the older bundle and need a relaunch"
  - "tools/desk/cmd/cellctl/cycle.go (cycleSync, claudeSync, cursorSync, marketplacePin, pinVersion, projectRecord, claudePluginCLI, cycleRestart), read at c21c198038 — the remedy exists; no launch-time bundle is recorded anywhere"
  - "tools/desk/cmd/cellctl/status.go (cmdStatus), cadence.go (cadenceDir, printCadenceStatus, runInteractiveHarness), launch.go (deskLaunch and its harness branch), cell.go (houseMechanicsKind: house and peer), read at c21c198038"
  - freshness-checked 2026-12-21 @ c21c198038 (origin/main)
consumers:
  - "tools/desk/cmd/cellctl/launch.go: follow-up desk-tools/73 (this brief; the launch path writes the bundle record)"
  - "tools/desk/cmd/cellctl/cadence.go: follow-up desk-tools/73 (this brief; the cadenced and interactive runs write the record per harness start; status prints the bundle line)"
  - "tools/desk/cmd/cellctl/bundlerecord.go: follow-up desk-tools/73 (this brief; new: the record type, its reader and the stale decision)"
  - "tools/desk/cmd/cellctl/status.go: follow-up desk-tools/73 (this brief; house and peer cells print one bundle line per role)"
  - "docs/cellctl.md: follow-up desk-tools/73 (this brief; the `status` section documents the bundle line and its remedy)"
  - "tools/desk/cmd/cellctl/kube_compat.go: out-of-scope (kubeStatus reports pods, not cadence dirs; a pod restarts on a new image, which is a different remedy)"
files:
    - tools/desk/cmd/cellctl/launch.go
    - tools/desk/cmd/cellctl/cadence.go
    - tools/desk/cmd/cellctl/cycle.go
    - tools/desk/cmd/cellctl/status.go
    - tools/desk/cmd/cellctl/bundlerecord.go
    - docs/cellctl.md
    - changelog/cellctl-status-bundle.md
    - tools/desk/cmd/cellctl/bundlerecord_test.go
checks:
  - id: "1"
    class: ci
    tags: [flow]
    run: 'cd tools/desk && L=$(mktemp) && trap ''rm -f "$L"'' 0 && go test ./cmd/cellctl/ -run ''^TestLaunchRecordsBundle$'' -count=1 -v -timeout 300s > "$L" 2>&1; grep -F -e ''--- PASS: TestLaunchRecordsBundle '' "$L" && ! grep -F -e ''--- FAIL'' "$L"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'With a fake plugin list reporting `1.0.104`, starting a role writes `bundle.json` with that version, the cell and the role. A failing list whose error text names a local path writes an empty version with `reason` exactly `plugin-cli-failed`, `bundle.json` contains none of the error text, and the launch still proceeds. Two cadenced runs write the record twice. Red at base: the test does not exist'
  - id: "2"
    class: ci
    tags: [flow, mutation]
    run: 'cd tools/desk && L=$(mktemp) && trap ''rm -f "$L"'' 0 && go test ./cmd/cellctl/ -run ''^TestStatusReportsBundle$'' -count=1 -v -timeout 300s > "$L" 2>&1; grep -F -e ''--- PASS: TestStatusReportsBundle '' "$L" && ! grep -F -e ''--- FAIL'' "$L"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'Running role with record `1.0.104` and pin `v1.0.105`: the `stale` line names `cellctl cycle <cell> <role>`. Equal: `current`. Record `1.0.106` and pin `v1.0.105`: `ahead launched=1.0.106 pin=v1.0.105`, with no `cellctl cycle` in the line. No record: `could-not-check: no-record`. A record naming another role: `could-not-check: record-other-role`. A record with an empty version: `could-not-check: version-empty/<its reason>`. No status line contains any text of the fake plugin error. Stopped role, and a cadenced role between runs (`running=false` with the supervisor up): no bundle line. The cell dir''s file tree is identical before and after status. Red at base: the test does not exist. Mutation: compare for inequality and not order, so a record ahead of the pin reads stale, and the ahead subtest must fail because it expects the `ahead` line'
  - id: "3"
    class: ci
    tags: [neighbour]
    run: cd tools/desk && go vet ./cmd/cellctl/ && L=$(mktemp) && trap 'rm -f "$L"' 0 && go test ./cmd/cellctl/ -count=1 -timeout 1200s > "$L" 2>&1 && ! grep -E -e '^(--- )?FAIL' "$L" && grep -q -e '\[bundle\]' ../../docs/cellctl.md
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'cellctl passes in full, the cycle tests and the generated CLI reference test included, and `docs/cellctl.md` documents the line. Red at base: `docs/cellctl.md` has no `[bundle]` line'
  - id: "4"
    class: host
    tags: [flow, dereference]
    run: test -n "${ASSAY_DELIVERY_SHA:-}" && test -n "${ASSAY_DELIVERY_BASE_SHA:-}" && ! grep -q -e '[:] follow-up ' docs/streams/desk-tools/brief-73-cellctl-status-reports-desk-sessions-holding-an-older-plugin-bundle.md && o=$(mktemp) && trap 'rm -f "$o"' 0 && statusgen --root . --consumers --brief desk-tools/73 --delivery "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA" > "$o" 2>&1 && grep -F -e '0 disproved, 1 unchecked' "$o"
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'the summary reads `0 disproved, 1 unchecked`. The one unchecked entry is the `out-of-scope` consumer, which the tool leaves to the reviewer. Red at base: the consumers still read follow-up'
  - id: F2
    class: model
    target: 'Does check 2 catch the faults that its words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check 2: Mutation: compare for inequality and not order, so a record ahead of the pin reads stale, and the ahead subtest must fail because it expects the `ahead` line. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
---

# Brief 73 — cellctl status reports desk sessions holding an older plugin bundle

## Dependencies

None. It reads the pin and the install the same way `cellctl cycle` does. It does not need the
catch-up verb to exist: any pin move, by hand or by catch-up, makes a session stale.

## Context

files:
- `tools/desk/cmd/cellctl/launch.go` — `deskLaunch`, the branch that starts the harness (`runCadencedHarness`, `runInteractiveHarness`, `runForeground`)
- `tools/desk/cmd/cellctl/cadence.go` — `cadenceDir`, `printCadenceStatus`, `runInteractiveHarness`, and the cadenced run loop
- `tools/desk/cmd/cellctl/cycle.go` — `marketplacePin`, `pinVersion`, `projectRecord`, `claudePluginCLI` (read, not changed)
- `tools/desk/cmd/cellctl/status.go` — `cmdStatus`
- **add** `tools/desk/cmd/cellctl/bundlerecord.go` (planned), `bundlerecord_test.go` (planned)
- `docs/cellctl.md` — the "`status` — a read, not a check" section
- **add** `changelog/cellctl-status-bundle.md` (planned)

facts:
- **The remedy already exists.** `cellctl cycle <cell> [role...]` drains a role, syncs its plugin
  placement to the worktree's marketplace pin (`claudeSync`, `cursorSync`), restarts it and
  confirms a heartbeat. This brief adds no remedy.
- **What is missing is the launch record.** cellctl reads the installed project record
  (`projectRecord` over `claude plugin list --json`) only during a cycle. Nothing records which
  bundle a session loaded when it started. The only launch timestamp is in the role-secret
  receipt, which carries no bundle.
- **Where the pin is.** `marketplacePin(wt)` reads `extraKnownMarketplaces.assay.source.ref` from
  the role worktree's `.claude/settings.json` and accepts only `X.Y.Z` (after the `v`). For a
  Cursor role, the placed bundle's version is in `.cursor/assay-managed.json`.
- **Where status runs.** For a house or peer cell (`houseMechanicsKind`), `cmdStatus` prints one
  `[cadence] role=<r> …` line per known role from that role's cadence dir. A scrubbed cell prints
  one line for the whole cell. A kube or container cell delegates elsewhere.
- **A cadenced role starts a new harness process per run**, so each run loads the bundle afresh.
  The record has to be written where each harness process starts, not once per `deskLaunch`.
- **What "running" means here.** `printCadenceStatus` prints `supervisor=` and `running=` apart.
  Between two cadenced runs the supervisor is up and no harness process exists, so `running=false`
  and no session holds any bundle. The next run loads the bundle afresh. In this brief a role is
  running when its supervisor lease is held and its checkpoint reads `running=true`.

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task instructions.
- Stop at `implemented` — you do not set verified/done (a different, non-implementing identity does).
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.
- **`cellctl status` stays read-only.** It never relaunches, syncs or cycles. It names the command.
- **Recording never blocks a launch.** If the version cannot be read, the record says so and the
  launch goes on.
- **Could-not-check is not current.** A missing or unreadable record, or an unreadable pin, is
  reported as could-not-check, never as up to date.
- **Reasons are fixed codes.** The record's `reason` and the status line's `could-not-check`
  reason are each one code from the closed sets in Task 1 and Task 3. No raw error text, plugin
  CLI output or file path is written to the record or printed by status.

## Task
1. Add a bundle record, `<cadenceDir(role)>/bundle.json`, written atomically:
   `{schema: "bundle-launch-v1", cell, role, harness, version, launched_at, reason}`. `version` is
   the bundle the harness will load: for Claude, the project record's version from the same
   reader `claudeSync` uses; for Cursor, `.cursor/assay-managed.json`'s version. When it is read,
   `reason` is empty. When it cannot be read, `version` is empty and `reason` is exactly one of:
   - `plugin-cli-failed`: the plugin list command failed or timed out;
   - `plugin-not-listed`: the list has no project record for the plugin;
   - `managed-file-missing`: there is no `.cursor/assay-managed.json`;
   - `managed-file-unreadable`: that file cannot be read or parsed;
   - `version-malformed`: a version was found but is not `X.Y.Z`.

   The underlying error goes nowhere: not to the record, not to status output.
2. Write it immediately before each harness process starts: once per run in the cadenced loop, and
   once in the interactive and foreground paths. Reuse the `pluginCLI` seam so tests use a fake.
3. In `cmdStatus` for a house or peer cell, after each role's cadence line, print one line:
   - `[bundle] role=<r> current <v>` when the role is running and its record equals the pin;
   - `[bundle] role=<r> stale launched=<v> pin=<p> — relaunch: cellctl cycle <cell> <r>` when
     the role is running and the record is behind the pin by `deskkit.CompareReleaseTags` (add the
     `v` the record omits). If desk-tools/70 has not landed when this is picked up, add a local
     order function and note it on the PR;
   - `[bundle] role=<r> ahead launched=<v> pin=<p>` when the role is running and the record is
     ahead of the pin by the same order. This line names no relaunch: a cycle would sync the role
     down to the older pin, and the remedy is to move the pin;
   - `[bundle] role=<r> could-not-check: <code>`, where `<code>` is exactly one of `no-record`,
     `record-unreadable`, `record-other-cell`, `record-other-role`, `pin-unreadable`, or
     `version-empty/<reason>` with `<reason>` the record's own code from Task 1;
   - nothing for a role that is not running: a stopped one, or a cadenced one between runs.
4. Document the four lines in `docs/cellctl.md`'s `status` section. Add the changelog
   fragment.

## Verify (executable — no prose-only DoD items)

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

## Review
Gate: model (from frontmatter — all four risk answers no). Reviewer records verdict + date in the stream README table.
