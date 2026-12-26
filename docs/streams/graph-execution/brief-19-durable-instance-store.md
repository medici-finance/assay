---
brief: assay:assay:graph-execution:19
title: Durable instance store and production coverage binding
why: A task must survive its parent process without losing intent, artifacts or the evidence obligations that make
  it acceptable.
wave: 6
depends: ["graph-execution/09", "graph-execution/03", "statusgen/15", "graph-execution/28", "graph-execution/29", "graph-execution/04", "graph-execution/16", "graph-execution/30", "graph-execution/36"]
unblocks:
- graph-execution/23
- graph-execution/21
- "forge-neutral/37"
- "forge-neutral/38"
- "forge-neutral/41"
effort: L
gate: model
risk:
  regulatory: 'no'
  customer: 'no'
  irreversible: 'no'
  sensitive-data: 'no'
issues: []
schema: brief-v2
authored: 2026-10-02 by task-workflow authoring session
sources:
- docs/streams/graph-execution/task-workflow-program.md
- freshness-checked 2026-10-02 @ 307fe16992caef53fa46c52622753dd400c7b42a
- docs/proposals/non-ci-architecture/20-amendment-manifest.md — R2 owner row, R2 amendment scope, storage-routing and claim-store conflicts
- docs/proposals/non-ci-architecture/11-target-architecture.md — lines 92, 96, 98, 100 (PostgreSQL operational store, per-cell database/role)
- docs/proposals/non-ci-architecture/14-storage-forge-graph.md — lines 7, 13, 24, 34, 46, 50-56, 76 (one runtime implementation, transactional intent, reconstruction, authority incarnation)
- docs/proposals/non-ci-architecture/15-regression-from-day-one.md — lines 13, 34, 51, 54, 56, 72-75 (claim-test intent, real PostgreSQL layer, new obligations)
- docs/proposals/non-ci-architecture/16-delivery-sequence.md — lines 56, 69, 104 (R2 deliverables, operating obligations, no silent store fallback)
- docs/proposals/non-ci-architecture/19-progressive-adoption-and-oversight.md — line 49 (no SQLite runtime)
- "medici-finance/assay#2500 — maintainer ratification of the whole target @ 23f655f5d (approval activates nothing)"
- freshness-checked 2026-10-13 @ 4696d598e58820806d0bcf8c9b2dd87f29115400
- docs/proposals/non-ci-architecture/23-runtime-contract-alignment.md — 2026-10-14 consumer amendment
exec-tier: strong
exec-tier-why: Durable state, authority and cross-component failure cases require design judgment.
domain: complicated
consumers:
- 'workflow/controller: follow-up graph-execution/21'
- 'statusgen/gate: follow-up graph-execution/19 (this brief; flips to fixed-here when the implementation edits the path)'
- 'workflow/workspace: follow-up graph-execution/23'
- 'workflow/store PostgreSQL coordination schema (spec/coordination-store-v1.md): follow-up graph-execution/19 (this brief; flips to fixed-here when the implementation edits the path)'
- 'drainloop transactional intent/outbox handoff seam: follow-up graph-execution/04 (19 implements it in PostgreSQL)'
- 'drainloop operator incarnation and ownership-generation seam (spec/operator-incarnation-v1.md): follow-up graph-execution/16 (19 stores the activation record it checks)'
- 'loopadmin execution journal: follow-up graph-execution/26 (same engine, own schema; no Go dependency on workflow)'
- 'tools/desk/cmd/deskclaim-ref claim tests: out-of-scope (their intent is carried here as TestPGClaimHolderSemantics per graph-execution/29 inventory; the command is unchanged)'
- 'forge-neutral file/served claim store (forge-neutral/22-32): out-of-scope (supported legacy desk-tools claim path; applicability note in the forge-neutral README; retirement is the non-CI R8 decision)'
version: 11
id: ead4e747-4d61-4ec6-abaf-332873c79b21
files:
    - workflow/go.mod
    - workflow/README.md
    - docs/lifecycle.md
    - workflow/store/
    - workflow/bindings/
    - workflow/testdata/store/
    - statusgen/domain/
    - statusgen/gate/
    - statusgen/instance.go
    - changelog/graph-execution-19-durable-instance-store.md
    - spec/coordination-store-v1.md
    - workflow/store/migrations/
    - workflow/store/reconstruct/
    - workflow/testdata/reconstruct/
    - .github/workflows/assay-workflow.yml
checks:
  - id: "1"
    class: service
    tags: [flow, mutation]
    env: service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN
    run: 'cd workflow && : "${ASSAY_TEST_POSTGRES_DSN:?address of a disposable PostgreSQL server that the runner starts for this check}" && GOWORK=off go test -count=1 -v -run ''^TestWorkflowStoreRestartBinding$'' ./...'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestWorkflowStoreRestartBinding \('}
      - {kind: output, op: excludes, value: '--- SKIP:'}
    needs: [database]
    text: 'named PASS; real PostgreSQL restart preserves work and all pattern obligations; the stored shared qualified work, candidate/acceptance, required-fact completeness, reevaluation generation and separate progress states reach domain.Assess and the real evaluator unchanged; missing binding, missing or could-not-check required facts hold, while valid complete facts retain their supported result; mutation controls, each planted independently: reload instances without their pattern-obligation binding; round unknown required facts to present — each must make the named test fail, while the healthy positive baseline passes'
    unmatched:
      - 'Only inside the test, not in its output: real PostgreSQL restart preserves work and all pattern obligations; the stored shared qualified work, candidate/acceptance, required-fact completeness, reevaluation generation and separate progress states reach domain.Assess and the real evaluator unchanged; missing binding, missing or could-not-check required facts hold, while valid complete facts retain their supported result.'
      - 'Not run by this command, the verifier plants it: mutation controls, each planted independently: reload instances without their pattern-obligation binding; round unknown required facts to present — each must make the named test fail, while the healthy positive baseline passes.'
  - id: "2"
    class: service
    tags: [flow, mutation]
    env: service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN
    run: 'cd workflow && : "${ASSAY_TEST_POSTGRES_DSN:?address of a disposable PostgreSQL server that the runner starts for this check}" && GOWORK=off go test -count=1 -v -run ''^TestWorkflowStoreIncompleteRestoreDenied$'' ./...'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestWorkflowStoreIncompleteRestoreDenied \('}
      - {kind: output, op: excludes, value: '--- SKIP:'}
    needs: [database]
    text: 'named PASS; real PostgreSQL restore retains a valid shared record and evaluator result; missing artifact or tampered acceptance (including version/digest and its exact candidate binding) refuses restore; any changed candidate repository/base commit/base tree/commit/tree/manifest or stale reevaluation generation is refused by the actual assessment seam before current-result reuse; mutation controls, each planted independently: skip manifest validation on restore; substitute a different candidate; substitute a different acceptance definition; overwrite the recorded reevaluation generation as current when rebuilding observations — each must make the named test fail, while the healthy positive baseline passes'
    unmatched:
      - 'Only inside the test, not in its output: real PostgreSQL restore retains a valid shared record and evaluator result; missing artifact or tampered acceptance (including version/digest and its exact candidate binding) refuses restore; any changed candidate repository/base commit/base tree/commit/tree/manifest or stale reevaluation generation is refused by the actual assessment seam before current-result reuse.'
      - 'Not run by this command, the verifier plants it: mutation controls, each planted independently: skip manifest validation on restore; substitute a different candidate; substitute a different acceptance definition; overwrite the recorded reevaluation generation as current when rebuilding observations — each must make the named test fail, while the healthy positive baseline passes.'
  - id: "3"
    class: ci
    tags: [flow, mutation]
    run: '(cd workflow && routing_out=$(mktemp) && trap ''rm -f "$routing_out"'' 0 && GOWORK=off go test -count=1 -v -run "^TestWorkflowStoreStaleTransitionDenied$" ./... > "$routing_out" && grep -q -- "--- PASS: TestWorkflowStoreStaleTransitionDenied " "$routing_out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS; two expected-version transitions cannot both advance; mutation: drop the expected-version predicate from the transition write — the named test must fail'
  - id: "4"
    class: ci
    tags: [flow, mutation]
    run: '(cd workflow && routing_out=$(mktemp) && trap ''rm -f "$routing_out"'' 0 && GOWORK=off go test -count=1 -v -run "^TestStoreBypassFenced$" ./... > "$routing_out" && grep -q -- "--- PASS: TestStoreBypassFenced " "$routing_out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS; with the store''s expected-version predicate bypassed, a stale owner generation''s transition is still refused by the existing ownership authority''s fence and no effect is recorded; mutation: accept a transition whose owner generation the ownership authority has fenced — the named test must fail'
  - id: "5"
    class: service
    tags: [flow, mutation]
    env: service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN
    run: 'cd workflow && : "${ASSAY_TEST_POSTGRES_DSN:?address of a disposable PostgreSQL server that the runner starts for this check}" && GOWORK=off go test -count=1 -v -run ''^TestPGIntentClaimOneTxn$'' ./...'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestPGIntentClaimOneTxn \('}
      - {kind: output, op: excludes, value: '--- SKIP:'}
    needs: [database]
    text: 'named PASS against a real disposable PostgreSQL; admission, claim generation and effect intent commit in one transaction before the executor is invoked, and a crash after commit resumes from the outbox exactly once; mutation: commit the effect intent in a separate transaction after invoking the executor — the named test must fail'
    unmatched:
      - 'Only inside the test, not in its output: admission, claim generation and effect intent commit in one transaction before the executor is invoked, and a crash after commit resumes from the outbox exactly once.'
      - 'Not run by this command, the verifier plants it: mutation: commit the effect intent in a separate transaction after invoking the executor — the named test must fail.'
  - id: "6"
    class: service
    tags: [flow, mutation]
    env: service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN
    run: 'cd workflow && : "${ASSAY_TEST_POSTGRES_DSN:?address of a disposable PostgreSQL server that the runner starts for this check}" && GOWORK=off go test -count=1 -v -run ''^TestPGDeleteReconstructs$'' ./...'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestPGDeleteReconstructs \('}
      - {kind: output, op: excludes, value: '--- SKIP:'}
    needs: [database]
    text: 'named PASS; after the whole database is dropped, reconstruction from Git-definition, published-evidence and fake forge-read fixtures recovers canonical identities and obligations, marks lost attempts unknown, holds unknown resources and starts with admission paused; mutation: treat a missing attempt row as never started instead of unknown — the named test must fail'
    unmatched:
      - 'Only inside the test, not in its output: after the whole database is dropped, reconstruction from Git-definition, published-evidence and fake forge-read fixtures recovers canonical identities and obligations, marks lost attempts unknown, holds unknown resources and starts with admission paused.'
      - 'Not run by this command, the verifier plants it: mutation: treat a missing attempt row as never started instead of unknown — the named test must fail.'
  - id: "7"
    class: service
    tags: [flow, mutation]
    env: service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN
    run: 'cd workflow && : "${ASSAY_TEST_POSTGRES_DSN:?address of a disposable PostgreSQL server that the runner starts for this check}" && GOWORK=off go test -count=1 -v -run ''^TestPGRollbackStaleRefused$'' ./...'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestPGRollbackStaleRefused \('}
      - {kind: output, op: excludes, value: '--- SKIP:'}
    needs: [database]
    text: 'named PASS; restoring an earlier backup while an old capability survives starts the store paused, the old capability cannot admit an effect even when its SQL generation reappears, and a stale outbox entry is reconciled or held, never replayed; mutation: accept the restored activation record as current without checking the operator incarnation — the named test must fail'
    unmatched:
      - 'Only inside the test, not in its output: restoring an earlier backup while an old capability survives starts the store paused, the old capability cannot admit an effect even when its SQL generation reappears, and a stale outbox entry is reconciled or held, never replayed.'
      - 'Not run by this command, the verifier plants it: mutation: accept the restored activation record as current without checking the operator incarnation — the named test must fail.'
  - id: "8"
    class: service
    tags: [flow, mutation, risk-bearing]
    env: service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN
    run: 'cd workflow && : "${ASSAY_TEST_POSTGRES_DSN:?address of a disposable PostgreSQL server that the runner starts for this check}" && GOWORK=off go test -count=1 -v -run ''^TestPGClaimHolderSemantics$'' ./...'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestPGClaimHolderSemantics \('}
      - {kind: output, op: excludes, value: '--- SKIP:'}
    needs: [database]
    text: 'named PASS; a live holder refuses a second claim, a malformed claim is refused, a non-holder release leaves the claim intact, a stale-generation release or publication is refused and an unknown transport outcome holds; mutation: release on holder-name match without comparing role, lane, attempt and generation — the named test must fail'
    unmatched:
      - 'Only inside the test, not in its output: a live holder refuses a second claim, a malformed claim is refused, a non-holder release leaves the claim intact, a stale-generation release or publication is refused and an unknown transport outcome holds.'
      - 'Not run by this command, the verifier plants it: mutation: release on holder-name match without comparing role, lane, attempt and generation — the named test must fail.'
  - id: "9"
    class: service
    tags: [flow, mutation]
    env: service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN
    run: 'cd workflow && : "${ASSAY_TEST_POSTGRES_DSN:?address of a disposable PostgreSQL server that the runner starts for this check}" && GOWORK=off go test -count=1 -v -run ''^TestPGPendingFeedbackDurable$'' ./...'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestPGPendingFeedbackDurable \('}
      - {kind: output, op: excludes, value: '--- SKIP:'}
    needs: [database]
    text: 'named PASS; feedback racing attempt completion survives each crash boundary and is not cleared with the previous generation, and retirement resumes from its last recorded step; mutation: clear pending feedback by work ID instead of by generation — the named test must fail'
    unmatched:
      - 'Only inside the test, not in its output: feedback racing attempt completion survives each crash boundary and is not cleared with the previous generation, and retirement resumes from its last recorded step.'
      - 'Not run by this command, the verifier plants it: mutation: clear pending feedback by work ID instead of by generation — the named test must fail.'
  - id: "10"
    class: ci
    tags: [mutation]
    run: '(cd workflow && routing_out=$(mktemp) && trap ''rm -f "$routing_out"'' 0 && GOWORK=off go test -count=1 -v -run "^TestNoSQLiteRuntimeStore$" ./... > "$routing_out" && grep -q -- "--- PASS: TestNoSQLiteRuntimeStore " "$routing_out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS; no package under `workflow/store` imports a SQLite or other embedded database driver, and an unreachable database refuses rather than falling back; mutation: add an embedded-driver import under `workflow/store` — the named test must fail'
  - id: "11"
    class: ci
    tags: [dereference, mutation]
    run: '(cd workflow && routing_out=$(mktemp) && trap ''rm -f "$routing_out"'' 0 && GOWORK=off go test -count=1 -v -run "^TestCoordinationSpecMatchesMigrations$" ./... > "$routing_out" && grep -q -- "--- PASS: TestCoordinationSpecMatchesMigrations " "$routing_out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS; every table and column `spec/coordination-store-v1.md` (planned) names exists in `workflow/store/migrations/` (planned), and every migrated table is named in the contract; mutation: drop one column from the contract text — the named test must fail'
  - id: "12"
    class: service
    tags: [flow, mutation]
    env: service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN
    run: 'cd workflow && : "${ASSAY_TEST_POSTGRES_DSN:?address of a disposable PostgreSQL server that the runner starts for this check}" && GOWORK=off go test -count=1 -v -run ''^TestPGContextRestore$'' ./store/'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestPGContextRestore \('}
      - {kind: output, op: excludes, value: '--- SKIP:'}
    needs: [database]
    text: 'named PASS; real PostgreSQL reload/restore retains old cutoff and expiry; binding flow holds stale context and accepts current context; mutation: replace expiry with restore time'
    unmatched:
      - 'Only inside the test, not in its output: real PostgreSQL reload/restore retains old cutoff and expiry; binding flow holds stale context and accepts current context.'
      - 'Not run by this command, the verifier plants it: mutation: replace expiry with restore time.'
  - id: "13"
    class: service
    tags: [flow, mutation]
    env: service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN
    run: 'cd workflow && : "${ASSAY_TEST_POSTGRES_DSN:?address of a disposable PostgreSQL server that the runner starts for this check}" && GOWORK=off go test -count=1 -v -run ''^TestPGOperationCountSeedAndBrake$'' ./...'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestPGOperationCountSeedAndBrake \('}
      - {kind: output, op: excludes, value: '--- SKIP:'}
    needs: [database]
    text: 'named PASS against a real disposable PostgreSQL; with at least two processes and a seed at most half the cap, after the pacing counter rows are dropped mid-window, the estimate is re-derived from the window''s effect intents and receipts before each admission, and restarts and concurrent processes admit no more than cap + C; with intents committed but every pacing-row update skipped, admissions still stay within cap + C; after whole-database loss one reset is recorded, admissions stay within 2 × (cap + C), and a second reset, or a reset record deleted while the activation record survives, treats the window as exhausted; an unknown brake count holds; mutation: seed the lost estimate at zero, keep a per-process estimate, or admit against the cached pacing row instead of the re-derived estimate — the named test must fail'
    unmatched:
      - 'Only inside the test, not in its output: with at least two processes and a seed at most half the cap, after the pacing counter rows are dropped mid-window, the estimate is re-derived from the window''s effect intents and receipts before each admission, and restarts and concurrent processes admit no more than cap + C; with intents committed but every pacing-row update skipped, admissions still stay within cap + C; after whole-database loss one reset is recorded, admissions stay within 2 × (cap + C), and a second reset, or a reset record deleted while the activation record survives, treats the window as exhausted; an unknown brake count holds.'
      - 'Not run by this command, the verifier plants it: mutation: seed the lost estimate at zero, keep a per-process estimate, or admit against the cached pacing row instead of the re-derived estimate — the named test must fail.'
  - id: I1
    class: host
    tags: [flow, mutation]
    env: service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN
    run: '(o=$(mktemp) && trap ''rm -f "$o"'' 0 && cd workflow && GOWORK=off go test -count=1 -v ./store/... -run ''^TestDeskInstanceRestore$'' > "$o" 2>&1 && grep -F -- ''--- PASS: TestDeskInstanceRestore '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestDeskInstanceRestore \('}
    text: 'Disposable PostgreSQL restores two workers/three reviewers, paused peer and partial replacement without workflow rows, a second successor or renewed authority. A missing/stale pacing cache is labelled unknown and refreshed best-effort, not treated as a required slot ledger. Mutation: couple role counter reconstruction/update to publication or capacity admission, or drop paused/ownership history, makes the test fail.'
    unmatched:
      - 'Only inside the test, not in its output: two workers and three reviewers restored without workflow rows or renewed authority.'
      - 'Not run by this command: coupling the role counter to admission, or dropping the paused history.'
      - 'Only inside the test: the paused peer and partial replacement come back without a second successor, and a missing or stale pacing cache is labelled unknown and refreshed best-effort.'
  - id: F1
    class: model
    target: 'Do checks 1, 2, 5, 6, 7, 8, 9, 12, 13 and I1 catch the faults that their words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check 1: mutation controls, each planted independently: reload instances without their pattern-obligation binding; round unknown required facts to present — each must make the named test fail, while the healthy positive baseline passes. Check 2: mutation controls, each planted independently: skip manifest validation on restore; substitute a different candidate; substitute a different acceptance definition; overwrite the recorded reevaluation generation as current when rebuilding observations — each must make the named test fail, while the healthy positive baseline passes. Check 5: mutation: commit the effect intent in a separate transaction after invoking the executor — the named test must fail. Check 6: mutation: treat a missing attempt row as never started instead of unknown — the named test must fail. Check 7: mutation: accept the restored activation record as current without checking the operator incarnation — the named test must fail. Check 8: mutation: release on holder-name match without comparing role, lane, attempt and generation — the named test must fail. Check 9: mutation: clear pending feedback by work ID instead of by generation — the named test must fail. Check 12: mutation: replace expiry with restore time. Check 13: mutation: seed the lost estimate at zero, keep a per-process estimate, or admit against the cached pacing row instead of the re-derived estimate — the named test must fail. Check I1: Mutation: couple role counter reconstruction/update to publication or capacity admission, or drop paused/ownership history, makes the test fail. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
  - id: F2
    class: model
    target: 'Do checks 3, 4, 10 and 11 catch the faults that their words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check 3: mutation: drop the expected-version predicate from the transition write — the named test must fail. Check 4: mutation: accept a transition whose owner generation the ownership authority has fenced — the named test must fail. Check 10: mutation: add an embedded-driver import under `workflow/store` — the named test must fail. Check 11: mutation: drop one column from the contract text — the named test must fail. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
---

# Brief 19 — Durable instance store and production coverage binding

> **Requested amendment — 25 October 2026:** the [desk-instance contract](../../proposals/non-ci-architecture/30-desk-instances-and-rolling-replacement.md) and the Task/Verify additions below amend this unfinished delivery. Earlier singleton/sequential source accounts remain history; unchanged acceptance and gates remain.


## Context

files: `workflow/go.mod` (planned), `workflow/README.md` (planned), `docs/lifecycle.md`, `workflow/store/` (planned), `workflow/bindings/` (planned), `workflow/testdata/store/` (planned), `statusgen/domain/`, `statusgen/gate/`, `statusgen/instance.go` (planned), `changelog/graph-execution-19-durable-instance-store.md` (planned). Added by the R2 amendment (2026-10-13): `spec/coordination-store-v1.md` (planned), `workflow/store/migrations/` (planned), `workflow/store/reconstruct/` (planned), `workflow/testdata/reconstruct/` (planned), `.github/workflows/assay-workflow.yml` (planned).

facts: The graph instance, admission and recovery contracts are the canonical source. The workflow module is new at the inspected revision. Existing role capabilities and human merge/verification gates remain binding. All named commands/tests below are implementation deliverables, not tests already run.

single-point-of-failure: the store's expected-version/generation predicate on every transition write — behind it, the existing ownership authority's fence, which refuses a restored or stale writer even when the store is bypassed.

## Read first

- [Task workflow specification](task-workflow-program.md).
- [Stream dependencies and rollout](README.md).
- [Structured input contract](work-input-amendment.md).

## Ground rules

- Work in an isolated branch; no merge, deployment or live infrastructure contact.
- Offline fixtures/fake providers only in this brief; a concrete adapter does not authorize provider calls.
- Stop at implemented; independent verification owns verified/done.
- Preserve one canonical work identity and one claim authority; no credentials in packets or results.

## Library-first amendment — 2026-10-08

Read `docs/library-first.md`. The two evaluators are `statusgen/board` (may a brief start) and
`statusgen/gate` (do its checks count as passed); this brief owns durable bindings and their
observations. Pin the statusgen module, preserve its unknown/held outcomes and test the real
binding-to-evaluator flow. Do not create a second
`graphcontract` package or move the evaluator into workflow. Store acceptance, admission,
process lifecycle and effect authority remain distinct.

## Non-CI R2 amendment — 2026-10-13 (PostgreSQL coordination and reconstruction)

The maintainer ratified the non-CI target (medici-finance/assay#2500, revision 23f655f5d);
approval activates nothing. This section supersedes the **engine choice** in Task 1 and the
2026-10-02 routing that permitted an embedded SQLite store; every other obligation above
stands. Owner row: package R2 in the [amendment manifest](../../proposals/non-ci-architecture/20-amendment-manifest.md).

- **One runtime store: PostgreSQL.** The store is the cell's PostgreSQL coordination
  database (target 11:92, 14:7, 14:24): attempts, leases and claim generations, schedules,
  effect intents and receipts, pending decisions and feedback, and retirement progress. One
  database and restricted application role per cell (11:100, 14:13). There is no SQLite
  runtime and no second interchangeable online backend (14:7, 19:49); SQLite may later be an
  offline read-only projection format, which this brief does not build. A missing or
  unreachable database refuses; it never falls back to another store (16:104).
- **Contract `coordination-store-v1`.** `spec/coordination-store-v1.md` (planned) names the
  tables this brief owns, the versioned migration ledger, the activation record and the
  reconstruction inputs. Migrations are versioned and forward-only; an unsupported mandatory
  schema version refuses.
- **Transactional handoff.** Admission, claim generation and the effect intent commit in one
  PostgreSQL transaction before any executor is invoked; delivery uses an outbox with stable
  operation identities (14:34). This is the PostgreSQL implementation of the store-neutral
  handoff seam graph-execution/04 defines; a crash with the database intact resumes from the
  outbox, and stale outbox entries are never replayed blindly (13:71).
- **Incarnation binding.** The store keeps an activation record naming the operator
  incarnation it was activated under; the incarnation itself lives outside PostgreSQL per
  graph-execution/16's `spec/operator-incarnation-v1.md` (planned) (14:50). A mismatched or
  missing incarnation starts the store paused; a restored SQL generation never revives an old
  capability (14:56, 15:51).
- **Reconstruction.** After whole-database deletion, rebuild canonical identities and
  outstanding obligations from Git definitions, published evidence and forge reads supplied as
  fixtures; mark lost attempts unknown; inventory unknown resources and hold them, never delete
  them as orphans (14:46, 14:76, 15:54). Admission starts paused. Recovery time and loss
  classes are written into the contract as declared limits, not promised zero loss.
- **Carried claim-test intent.** The claim semantics graph-execution/29 routes here (15:13):
  live-holder refusal, malformed claims, transport uncertainty and acknowledgment, plus
  stale-generation release and publication (15:44).
- **Operating obligations (16:69).** Pending feedback survives every crash boundary and is
  cleared only for its own generation (15:72); retirement progress persists each completed step
  so it resumes without guessing (15:74).
- **Tests use a real disposable PostgreSQL** (15:34). The rows below require
  `ASSAY_TEST_POSTGRES_DSN` pointing at a disposable server the test may create and drop
  databases on; an unset DSN fails the row and a test must never skip itself into a PASS.
  The module's CI job provides that service. No production credentials. The planned workflow file is a test-only job with a disposable service container and no secrets, so the four risk answers stand; workflow-file changes may need a maintainer push under the repository's server-side controls.
- **Single point of failure (R2).** The transition write's expected-version/generation
  predicate inside the current incarnation. Behind it: the effect boundary's incarnation and
  generation check from graph-execution/16, which refuses a stale capability even when the
  store is bypassed (graph-execution/16's row 7).
- Risk answers re-checked: unchanged (disposable databases and fixtures only; no live
  contact). Effort rises to L, the ceiling; anything beyond the rows below is a new brief.

## R3 and later follow-ups — not in this amendment

Exclusive repository assignment (R3) and publication/effect identity (R4) amend other briefs;
nothing here pre-empts them.

## Public runtime context amendment — 2026-10-14

The code of /30 left with the statusgen rebuild on 25 December 2026; its format stays
(`spec/evaluation-context-v1.md`). Whichever of this brief and /14 comes first writes the reader and
the validity check for that format in `statusgen/domain`, and the other uses them.
Persist that versioned context, dependency/coverage fingerprint and validity bounds beside
existing candidate/acceptance bindings; no new coordination ledger or operational backend.
Restoring an old valid-looking result cannot renew its time/access/ownership validity.
Return source cutoff and incomplete context explicitly through the binding adapter; /14
still performs current authority checks. Add `TestPGContextRestore` to the existing real
PostgreSQL suite: store a context, restore/reload it after its lease/access bound, and prove
its binding-to-evaluator flow cannot admit the action. A valid positive case must remain.
No mandatory Git journal or signature infrastructure is introduced. Existing Evidence remains.

## Operation-count accounting amendment — 2026-10-15

The store consumes the target's [brake and pacing contract](../../proposals/non-ci-architecture/11-target-architecture.md#pacing-counts-are-best-effort-brakes-fail-closed).
**Brake** counts (write ceilings, daily and new-issue caps, the circuit breaker, child-launch
and retry budgets, cumulative attempt budgets) keep transactional records and fail closed:
unknown brake usage after restart or reconstruction holds the governed effect until it is
reconstructed from retained evidence or an explicitly authorized reset is recorded.

**Pacing** count updates are not a mandatory part of admission's intent/outbox transaction
and need no global lock across network work or exact budget-slot reservation. The store
keeps one shared pacing estimate, never a per-process one. For an effect-class count it
re-derives the estimate before each admission from the window's effect intents and
receipts it already holds; that is a bounded window query, not an audit-history replay.
A cached pacing row may exist only as an optimisation: it never counts as the source, and
a skipped or failed row update cannot lower the estimate. A read-class count is seeded
from its last retained count in one shared row. Effect-class counts are bounded by cap + C, or 2 × (cap + C) after the reset;
read-class counts have no numeric bound. After whole-database loss, when neither survives, it records at most one reset per
window, limiter scope and operator incarnation and treats a second unseeded reset as an exhausted window. The
reset record lives where its absence is detectable within one incarnation, for example
beside the incarnation's activation record, so a missing record is read as exhausted,
never as no reset. Unknown
usage never becomes a fresh allowance, and a missing estimate is reported, not zero.

Required intent, effect identity, approval, incarnation and unknown-outcome records remain
transactional and fail closed as already specified. Qualify against target doc 15's
§Operation-count qualification cases; row 13 below carries that obligation and is red until
the named test exists. Existing Task/Verify rows and Evidence are preserved.

## Consumer integration amendment — 2026-10-23

Version 8 strengthens Tasks 3–4 and Verify rows 1–2 with actual shared-domain record persistence and assessment, exact restored bindings, positive baselines and independent mutation controls. Verify rows 3–13, dependencies and historical Evidence remain unchanged. These prospective implementation obligations are mapped in [the acceptance and consumer integration manifest](../../proposals/non-ci-architecture/20-amendment-manifest.md#contract-acceptance-and-consumer-integration--23-october-2026); no passing result is claimed.

## Desk-instance scope — 25 October 2026

Read the [instance contract](../../proposals/non-ci-architecture/30-desk-instances-and-rolling-replacement.md) and refresh affected active claims/PRs before implementation. This is a source-pinned **adapt** handoff from public main `57196d5da`, not evidence of deployment. The Task and Verify additions below carry this owner's delta; unchanged obligations remain.

## PostgreSQL foundation precursor — 2026-11-03

[Brief 36](brief-36-canonical-postgresql-foundation-for-read-only-consumers.md) brings forward only this owner's module, explicit PostgreSQL connection boundary, one forward-only migration ledger, foundation-only contract section and disposable test harness. It has no execution, claims, admission, outbox, activation or reconstruction APIs, so its start does not require this brief's effect-bearing dependencies. It is the same `workflow/store` owner, not a second database or interchangeable backend.

This brief consumes the landed compatible foundation and extends its single manifest. All existing dependencies, Tasks and 13 Verify Class/Command pairs remain; no parent row is discharged by the foundation delivery. In particular rows 10–11 still cover the complete runtime/schema obligations and may not be satisfied by relabelling a ledger-only schema as the full contract. The domain-table section remains explicitly planned until this brief implements it. Full binding, incarnation, transactional handoff, reconstruction, claim semantics, brake/pacing and restore qualification remain here.

Read-only mirror persistence may use that landed foundation after its own explicit prerequisite amendment, without waiting for write/execution delivery. That consumer must extend the same migrations and preserve its full joined persistence acceptance, retention gate and independent admission checks. Full /19 completion is still required by any consumer whose unchanged contract names the full runtime delivery.

The inspected open desk-instance authoring PRs 5033 and 4429 add enduring desk records and a separate restore obligation to this unfinished owner. This additive split does not supersede their requested scope, introduce exact role-capacity slots or qualify their future rows; recheck their actual landed revision before extending domain schemas.

## Task

1. Create the workflow Go module and a single-controller SQLite store (engine superseded 2026-10-13: PostgreSQL per the R2 amendment above) with transactions, versioned migrations and content-addressed artifact references. Select and pin a maintained driver; document supported filesystem/durability assumptions. Persist canonical instance/node/attempt IDs, revisions, wait/stop state and artifact manifests. No second work identity or claim authority.
2. Implement expected-version/generation transitions, complete export/import and restore validation. Reject missing artifacts, unsupported mandatory schema and stale ownership; never acknowledge a transition before durability. Restore is passive until the existing ownership authority fences the previous owner.
3. Connect real instance-to-pattern-node bindings to coverage. Consume `statusgen/gate` and `statusgen/board`; the old `statusgen/coverage.go` is gone. Update binding adapters without changing evaluator semantics. Do not copy coverage logic into workflow. No binding found for a declared instance means held, not an unpatterned success. Import /28's verification-domain-v1 records rather than defining another candidate or acceptance binding. Persist qualified work, exact candidate and acceptance version/digest, required-fact completeness, reevaluation generation and separate progress states; after restart/restore, feed those actual records through `domain.Assess` into `statusgen/board` and `statusgen/gate`. `domain.Assess` left with the rebuild too: write it in `statusgen/domain` as `spec/verification-domain-v1.md` describes it, on top of those two and never as a second judge. Present observation never means passed observation, and supported assessment never grants acceptance.
4. Add restart, version-conflict, missing-artifact and stale-acceptance flow fixtures, and one fixture that bypasses the store's expected-version predicate to show the ownership fence still refuses a stale writer. The restart/restore fixtures must use the real store-to-shared-record-to-evaluator path, with valid recovery positive controls and missing/could-not-check facts, changed candidate/definition and stale-generation negatives. Keep reevaluation generation distinct from ownership generation. Wire cross-module CI paths for statusgen and workflow so consumer tests run on changes in either. Update lifecycle/storage documentation and the changelog.
5. (R2, 2026-10-13) Write `spec/coordination-store-v1.md` (planned) and implement the store on PostgreSQL with versioned migrations, one transaction for admission, claim generation and effect intent, an outbox with stable operation identities that implements graph-execution/04's handoff seam, and the activation record graph-execution/16's incarnation check reads. Add a static guard that the runtime store imports no SQLite or other embedded engine. Provide the disposable PostgreSQL service in the module's CI job. Add a test that resolves the contract's named tables and columns against the migrations in both directions.
6. (R2) Implement whole-database reconstruction over supplied Git-definition, published-evidence and forge-read fixtures, and backup rollback that starts paused under a mismatched incarnation. Mark lost attempts unknown, hold unknown resources and never replay stale outbox entries blindly.
7. (R2) Carry the claim-test intent (holder/role/lane/attempt/generation compare, malformed claims, transport uncertainty, stale-generation release/publication) and persist pending feedback and decisions per generation plus retirement progress per completed step.

- **Instance amendment:** Extend the existing coordination contract/migrations with enduring desk identities, desired-entry binding/revision, replacement links and persistent paused/draining state. Keep exact item/authority claims and effect intents under their existing owners. Role occupancy is a derived best-effort gauge/cache, never a durable slot ledger or atomic capacity gate. Desk/supervisor records work without workflow instances; restore reconciles ownership independently and refreshes approximate pacing without blocking on counter maintenance.

## Interface contract

Pinned instance/attempt/subject and actor capability enter; typed state, evidence and receipts leave with the same identity. Unknown outcomes remain unknown. Consumers must refuse unsupported mandatory fields and stale generations.

## Verify


## Pre-mortem and dispatch checks

The plausible wrong implementations are the negative cases named in Verify: stale acceptance, missing durable data, or a bypass that still returns success. Each row must exercise production code and an independent expected outcome, not only serialization. Bypass the upper controller in at least one authority test. Each +mutation row names its mutation, and that mutation must turn the row's named test red. Facts, declared files, risks, consumers and sizing were re-checked against main at 307fe16992caef53fa46c52622753dd400c7b42a on 2026-10-02, after merging main; final implementation design adequacy remains review-only. R2 amendment facts, declared files, edges, consumers and sizing were re-checked against main at 4696d598e on 2026-10-13; rows 5–11 were run at that head and are red because the workflow module and the named tests do not exist yet.

## Evidence

<!-- Independent verifier records command, exit, named result, subject/environment and date. -->

## Review

Gate: model. Confirm scope, exact-subject evidence, independent failure controls and cross-component flow. No test result changes merge authority.
