---
brief: assay:assay:graph-execution:42
title: Supervise bounded invocations through the durable journal
why: "One durable lifecycle owner lets desks and workflow stages reconcile bounded work without duplicate launches, model waiters or regained capacity after restart."
wave: 6
depends: ["graph-execution/41", "graph-execution/16", "graph-execution/28", "graph-execution/29"]
unblocks: ["graph-execution/43"]
split-from: graph-execution/26
effort: M
gate: human
risk: {regulatory: no, customer: no, irreversible: yes, sensitive-data: no}
gate-why: "Composes durable process state with role/profile/generation and launch brakes. Human acceptance confirms every new launch and receipt delivery rechecks current authority, including direct lower-boundary calls."
decision-trigger: spec
issues: [5492]
schema: brief-v2
version: 2
id: 4665c5e6-0de1-49c5-a39f-4dd335bac0ed
authored: 2026-11-05 by statusgen newbrief
sources:
- docs/streams/graph-execution/brief-26-shared-loop-admin.md
- docs/streams/graph-execution/task-workflow-program.md
- docs/proposals/non-ci-architecture/20-amendment-manifest.md
- docs/go-engineering.md
- "freshness-checked 2026-11-05 @ 7f61cff94b188d46b4e38e6259798d85bb5d4510"
- "PR #4157: delivered current-owner startup preparation; reused, not reimplemented"
exec-tier: strong
exec-tier-why: "Cross-module custody, durable failure recovery and independent lower-boundary authority checks require design judgment."
domain: complicated
outcome: none
consumers:
- "loopadmin/supervisor/: follow-up graph-execution/42 (this child; only implementation may change to fixed-here)"
- "loopadmin/runner/: follow-up graph-execution/42 (this child; only implementation may change to fixed-here)"
- "loopadmin/README.md: follow-up graph-execution/42 (this child; only implementation may change to fixed-here)"
- "docs/loop-admin.md: follow-up graph-execution/42 (this child; only implementation may change to fixed-here)"
- "docs/contracts.md: follow-up graph-execution/42 (this child; only implementation may change to fixed-here)"
files:
    - loopadmin/supervisor/
    - loopadmin/testdata/supervisor/
    - loopadmin/runner/
    - loopadmin/README.md
    - docs/loop-admin.md
    - docs/contracts.md
    - changelog/graph-execution-42-supervisor.md
checks:
  - id: "1"
    class: host
    tags: [flow, mutation]
    run: '(cd loopadmin && o=$(mktemp) && trap ''rm -f "$o"'' 0 && GOWORK=off go test -count=1 -timeout 90s -v -run ''^TestLoopAdminBothModesNoGraph$'' ./supervisor/... > "$o" && grep -F -- ''--- PASS: TestLoopAdminBothModesNoGraph '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestLoopAdminBothModesNoGraph \('}
    text: 'Parent row 1: exit 0; named PASS. Both modes cross one production supervisor/fake adapter; standing composition works with workflow absent. Importing workflow into the supervisor fails the dependency guard exercised by this test.'
    unmatched:
      - 'Only inside the test, not in its output: both modes through one supervisor, workflow absent.'
      - 'Not run by this command: importing workflow into the supervisor.'
  - id: "2"
    class: host
    tags: [flow, mutation]
    run: '(cd loopadmin && o=$(mktemp) && trap ''rm -f "$o"'' 0 && GOWORK=off go test -count=1 -timeout 90s -v -run ''^TestLoopAdminUnknownRestartAndAccounting$'' ./supervisor/... > "$o" && grep -F -- ''--- PASS: TestLoopAdminUnknownRestartAndAccounting '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestLoopAdminUnknownRestartAndAccounting \('}
    text: 'Parent row 2: exit 0; named PASS. Crash between caller intent and journal receipt reconciles once; unknown cancel holds relaunch; usage and limits survive reopen. Relaunch-on-missing-receipt fails.'
    unmatched:
      - 'Only inside the test, not in its output: one reconcile, the hold, and usage kept.'
      - 'Not run by this command: relaunching on a missing receipt.'
  - id: "3"
    class: host
    tags: [flow, mutation]
    run: '(cd loopadmin && o=$(mktemp) && trap ''rm -f "$o"'' 0 && GOWORK=off go test -count=1 -timeout 90s -v -run ''^TestLoopAdminFailClosed$'' ./supervisor/... > "$o" && grep -F -- ''--- PASS: TestLoopAdminFailClosed '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestLoopAdminFailClosed \('}
    text: 'Parent row 5: exit 0; named PASS. Unrecognized caller, unreadable/missing profile or role binding and absent/unreadable budget each start no child. Treating absent budget as unlimited fails.'
    unmatched:
      - 'Only inside the test, not in its output: no child in each of the three cases.'
      - 'Not run by this command: reading an absent budget as unlimited.'
  - id: "4"
    class: host
    tags: [flow, mutation]
    run: '(cd loopadmin && o=$(mktemp) && trap ''rm -f "$o"'' 0 && GOWORK=off go test -count=1 -timeout 90s -v -run ''^TestLoopAdminWaitDoesNotInvokeModel$'' ./supervisor/... > "$o" && grep -F -- ''--- PASS: TestLoopAdminWaitDoesNotInvokeModel '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestLoopAdminWaitDoesNotInvokeModel \('}
    text: 'Parent row 13: exit 0; named PASS. Production timers, unchanged observations and repeated receipts start zero additional invocations; one admitted job starts once and delivers completion in code. Observe-timeout Start mutation fails.'
    unmatched:
      - 'Only inside the test, not in its output: no extra calls from timers or repeats.'
      - 'Not run by this command: starting on an observe timeout.'
      - 'Only inside the test: one admitted job starts once and its completion is delivered in code.'
  - id: "5"
    class: ci
    run: '(test -n "$ASSAY_DELIVERY_SHA" && test -n "$ASSAY_DELIVERY_BASE_SHA" && git merge-base --is-ancestor "$ASSAY_DELIVERY_SHA" refs/remotes/origin/main && consumer_out=$(mktemp) && trap ''rm -f "$consumer_out"'' 0 && statusgen --root . --consumers --brief graph-execution/42 --delivery "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA" > "$consumer_out" && cat "$consumer_out" && grep -Eqx -- ''summary: [1-9][0-9]* corroborated, 0 disproved, 0 unchecked, 0 brief\(s\) claiming nothing'' "$consumer_out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'only for the named landed implementation delivery and its first parent: each `consumers:` entry flips to fixed-here where the diff edits it and corroborates; record exact corroborated/disproved/unchecked counts, none disproved or unchecked. Missing, unknown, not-yet-landed or wrong-parent inputs fail closed. A routing claim the diff contradicts fails.'
  - id: "6"
    class: host
    tags: [flow, mutation]
    run: '(cd loopadmin && o=$(mktemp) && trap ''rm -f "$o"'' 0 && GOWORK=off go test -count=1 -timeout 90s -v -run ''^TestLoopAdminRedactsCredentialCanary$'' ./supervisor/... > "$o" && grep -F -- ''--- PASS: TestLoopAdminRedactsCredentialCanary '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestLoopAdminRedactsCredentialCanary \('}
    text: 'Task 5: exit 0; named PASS. A stateful fake adapter receives argv and returns an error, both carrying a planted credential-shaped canary. The canary never appears in typed status, receipts, returned errors or captured logs. Mutation: pass the adapter error through verbatim; the named test fails.'
    unmatched:
      - 'Only inside the test, not in its output: the canary in no status, receipt, error or log.'
      - 'Not run by this command: passing the adapter error through.'
  - id: "7"
    class: host
    tags: [flow, mutation]
    run: '(cd loopadmin && o=$(mktemp) && trap ''rm -f "$o"'' 0 && GOWORK=off go test -count=1 -timeout 90s -v -run ''^TestLoopAdminStaleGenerationRefused$'' ./supervisor/... > "$o" && grep -F -- ''--- PASS: TestLoopAdminStaleGenerationRefused '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestLoopAdminStaleGenerationRefused \('}
    text: 'Task 2: exit 0; named PASS. A superseded owner generation and a superseded claim generation are each refused at child launch (no adapter Start) and at receipt delivery (the receipt is held, never delivered to the stale holder). Mutations: skip the generation recheck at launch; skip it at receipt delivery; each fails the named test.'
    unmatched:
      - 'Only inside the test, not in its output: refused at launch and held at delivery.'
      - 'Not run by this command: skipping either recheck.'
  - id: "8"
    class: host
    tags: [flow, mutation]
    run: '(cd loopadmin && o=$(mktemp) && trap ''rm -f "$o"'' 0 && GOWORK=off go test -count=1 -timeout 90s -v -run ''^TestDeskInstanceOwners$'' ./supervisor/... > "$o" && grep -F -- ''--- PASS: TestDeskInstanceOwners '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestDeskInstanceOwners \('}
    text: 'Parent row I1: exit 0; named PASS (zero matching tests is not a pass). Distinct mixed-profile peers run, duplicate same-instance starts produce one owner, wrong generation/profile refuses below the caller, and predecessor child usage remains counted during successor start. Mutations: key ownership only by role; treat an unknown stop as released; each fails the named test.'
    unmatched:
      - 'Only inside the test, which its PASS line does not show: distinct mixed-profile peers run; doubled starts of the same instance produce one owner; a wrong generation or profile refuses below the caller; the child usage of a predecessor stays counted while its successor starts.'
      - 'Mutation, not run by this command: key ownership only by role; treat an unknown stop as released. The test must fail for each.'
      - The implementer creates TestDeskInstanceOwners under this name; it is not in the tree today.
  - id: F1
    class: model
    target: 'Do checks 1, 2, 3, 4, 6, 7 and 8 catch the faults that their words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check 1: Importing workflow into the supervisor fails the dependency guard exercised by this test. Check 2: Relaunch-on-missing-receipt fails. Check 3: Treating absent budget as unlimited fails. Check 4: Observe-timeout Start mutation fails. Check 6: Mutation: pass the adapter error through verbatim; the named test fails. Check 7: Mutations: skip the generation recheck at launch; skip it at receipt delivery; each fails the named test. Check 8: Mutations: key ownership only by role; treat an unknown stop as released; each fails the named test. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
---

# Brief 42 — Supervise bounded invocations through the durable journal

## Context

files:
- `loopadmin/supervisor/`
- `loopadmin/testdata/supervisor/`
- `loopadmin/runner/` (only contract-compatible composition seams if needed)
- `loopadmin/README.md`
- `docs/loop-admin.md` (planned)
- `docs/contracts.md`
- `changelog/graph-execution-42-supervisor.md` (planned)

facts: At pickup runner.Adapter already exposes Capabilities, Start, Observe, Cancel and Reconcile, and runner.Client checks extensions, model/profile identity and generation when accepting results. Its invocation map is in-memory and does not replace the planned durable process journal. No supervisor exists. The caller owns work/acceptance and its claim/assignment generation; the cell/group generation is distinct. /16 is implemented on the board, while /20,/28,/29 are verified; fresh independent producer qualification is still required before any live activation.

layering: Compose the existing runner contract, moved process owner and durable journal in one loopadmin supervisor. It owns launch lifecycle and deterministic waits, never queue selection, graph progression, credentials or operator profile administration. Keep real admission at the supervisor boundary and the adapter fence at the lower execution boundary; an earlier caller check cannot substitute for either.

design-fit:
- owner: loopadmin/supervisor for invocation lifecycle; runner for adapter protocol; journal for durable process facts
- contract: spec/loop-admin-runner-v1.md, spec/loop-admin-execution-profile-v1.md and spec/operator-incarnation-v1.md
- retires: no earlier delivered control; this is the remaining parent scope
- weight: no new command/flag/refusal counts are ratified by authoring; the implementation must measure its exact delta, keep additions in the canonical owner and explain each positive dimension. No new scheduler, work store, alternate engine or credential broker is permitted.
- why-add: One durable lifecycle owner lets desks and workflow stages reconcile bounded work without duplicate launches, model waiters or regained capacity after restart.

single-point-of-failure: the journal-admitted invocation boundary; protected operator incarnation and the adapter/caller authority fence remain independent and are exercised with direct bypass fixtures.

## Read first

- [Parent contract](brief-26-shared-loop-admin.md), version 10, including all amendments and its unchanged acceptance table.
- [Task workflow program](task-workflow-program.md), [structured input](work-input-amendment.md) and [stream routing](README.md).
- [Library ownership](../../library-first.md), [Go engineering](../../go-engineering.md), [semantic owners and controls](../../contracts.md).
- [R2 target and amendment ownership](../../proposals/non-ci-architecture/20-amendment-manifest.md), [operator incarnation](../../../spec/operator-incarnation-v1.md).
- [Implementation pickup](../../../plugins/assay/references/implementation-pickup.md); re-establish current source and active claims before effects.

## Ground rules

- This is a proposed split of graph-execution/26. Its parent remains the complete acceptance contract; this authoring does not deliver it or change its prerequisites, gate, Task, Verify or Evidence.
- Work offline in an owned branch. No operational database, provider/model call, image launch, service activation, live desk migration, release, workflow dispatch, merge or ready flip.
- Real PostgreSQL checks use only an explicitly owned disposable fixture. Missing fixture configuration fails its row; no self-skip, ambient database discovery or local embedded substitute.
- Preserve one canonical work identity and claim authority. No effect credential or operator administration in launch code. No credentials in packets, errors, artifacts or logs.
- Retain every existing independent guard and mutation. A control relocation must carry its consumer flow and negative control; any security weakening stops for the human.
- Stop at implemented behind a draft PR; independent verification and the human gate own acceptance. Record before/after weight and fail-first evidence as required by the worker kit.

## Task

1. Implement one shared lifecycle over runner.Adapter and the journal. Standing mode binds caller/desk/role without workflow fields or an instance store. Workflow mode additionally binds canonical instance/node/attempt, with the same adapter, lifecycle and refusal semantics. No workflow Go import, alternate work store or provider-specific supervisor.
2. Start only a journal-admitted invocation with an approved immutable profile, validated assignment/reservation reference, current owner/claim generations, current protected incarnation and bounded budget. Recheck role, profile, stop state, generations, expiry and budget at every child launch and receipt delivery. Share capacity/consumption through the journal across callers and supervisor instances; no process-local mutex as the durable capacity proof.
3. Persist/recover stable identity around caller intent, journal admission receipt and provider acknowledgment. Duplicate requests return/reconcile the same invocation; unknown launch or stop holds until independently reconciled, including missing receipt/database data and crash windows. Bounded restart must not invent another unknown request. Preserve usage unknownness, limits, spent allowance and cancellation/checkpoints through reopen and passive restore.
4. Implement observe/cancel/reconcile and idle retention only for declared supported adapter capabilities. Timers, unchanged observations, repeated receipts and timeout/cancel reconciliation run in code and never call Start as a progress heartbeat or invoke a model waiter. Completion delivery does not count as work acceptance. Viewer attach/detach has no launch path.
5. Expose only sanitized typed lifecycle state for the caller binding, mode, optional workflow identity, model/profile, usage completeness and held state. Refuse unsupported mandatory fields and stale generation. Errors and status exclude argv payloads, credentials and adapter errors that can echo them. Preserve all runner conformance, generation-fence and independent-control fixtures.
6. Deliver both-mode, duplicate/crash/unknown-stop/accounting, fail-closed and zero-wait-launch production-path tests using stateful fake adapters. Link real journal qualification from /41, preserving its environment limits; do not substitute in-memory restart evidence for PostgreSQL. Add each required fail-first mutation and update owner docs/changelog.
7. Parent row I1 (graph-execution/26 instance amendment): key standing ownership and process control by instance plus execution generation, keeping the role binding separate. Distinct mixed-profile instances may run side by side; duplicate same-instance starts yield one owner; a wrong generation or profile is refused below the caller; a predecessor's child usage stays counted while a successor starts; an unknown stop is never treated as released.

## Interface contract

Compose the existing runner contract, moved process owner and durable journal in one loopadmin supervisor. It owns launch lifecycle and deterministic waits, never queue selection, graph progression, credentials or operator profile administration. Keep real admission at the supervisor boundary and the adapter fence at the lower execution boundary; an earlier caller check cannot substitute for either. Caller identity, invocation and current generations remain attached to every typed state, receipt and evidence item. Unknown stays unknown; process success is never work acceptance.

## Verify

The parent-row number in Expect identifies the unchanged obligation this child implements. These tests are prospective deliverables, not observed results. Preserve the original named selectors even where their existing contract names exceed the worker naming preference. Use targeted bounded package runs in the worker; CI owns the full matrix.

For row 5, the independent verifier obtains the actual implementation delivery from its
merged PR and records its full immutable SHA in `ASSAY_DELIVERY_SHA` and its actual
first-parent SHA in `ASSAY_DELIVERY_BASE_SHA`. Neither defaults to HEAD, origin/main or
this authoring PR. Both commits and the fetched mainline must exist locally; the command
requires the delivery to have landed on that mainline before checking its immutable
snapshot. Missing, unknown, not-yet-landed or wrong-parent inputs fail closed. These are
future delivery inputs.


## Pre-mortem and dispatch checks

A retry creates a second unknown invocation: row 2. Role/cell generation is mistaken for a work claim: rows 1–3 use stale and mismatched bindings independently, and row 7 refuses a stale owner or claim generation at launch and at receipt delivery. A credential-bearing adapter error or argv leaks into status, errors or logs: row 6 canary. Observation launches a heartbeat model: row 4 counts actual adapter Start. Standing mode quietly needs graph data: row 1 excludes workflow. Unknown usage becomes zero during reopen: row 2 preserves incomplete readings.

Rows discriminate through the named production mutations; every claimed fact is source-pinned above. Final design adequacy, the mandatory custody API and source/fixture fidelity are independent review obligations, not presence checks. All four parent risk flags and its human gate are conserved. This split authors no runtime profile or operational permission.

## Evidence

<!-- A non-implementer records actual command, exit, named result, immutable subject/environment and date. No prospective row is claimed passed by authoring. -->

## Review

Gate: human. Parent decision issue #5492 remains the decision surface for the complete /26 promise. No child approval is inferred from an empty issue or from authoring this split. At design pickup, present the concrete child acceptance candidate under the existing decision process before activation or final acceptance. The proposed decomposition must be reviewed before dispatch. "Decomposition review" is one event: a driver comment on #5492, under the driver's own login, accepting this split and its routing. The driver posted that comment on 2026-11-15 (https://github.com/medici-finance/assay/issues/5492#issuecomment-6902528386), accepting the split into /40, /41, /42 and /43 as merged; the `gates:` edge on #5492 that held this child off Next-up is removed by the follow-up PR that cites it.
