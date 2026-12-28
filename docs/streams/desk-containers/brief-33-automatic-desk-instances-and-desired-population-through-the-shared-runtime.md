---
brief: assay:assay:desk-containers:33
title: Automatic desk instances and desired population through the shared runtime
why: Operators need multiple independently configured workers and reviewers without duplicate work, deliberately multiplied role targets or up restarting desks intentionally left paused.
wave: 11
depends: ["graph-execution/27", "desk-containers/15", "desk-containers/16", "desk-containers/17", "desk-containers/18"]
unblocks: ["desk-containers/19", "desk-containers/20", "desk-containers/22", "desk-containers/28"]
effort: M
gate: human
risk: {regulatory: no, customer: no, irreversible: yes, sensitive-data: no}
gate-why: Changes desired-population, instance identity and legacy-to-managed ownership interpretation; the human confirms that paused work, role pacing targets and independent safety limits survive migration before enrollment.
decision-trigger: spec
decision-issue: 5502
issues: []
schema: brief-v2
version: 5
authored: 2026-10-25 by Assay architecture authoring session
sources:
  - "2026-12-17 amendment for #5503, freshness-checked at 796b690b4e6ce6bf65dcea4f8cb2dc4660cb4307 (main). The pickup decision on #5502 remains open."
  - docs/proposals/non-ci-architecture/30-desk-instances-and-rolling-replacement.md
  - "freshness-checked 2026-10-25 @ 57196d5da (fetched public main; launcher, cadence, width and existing claim/admission seams inspected)"
  - "2026-11-04 routing: instance stop and drain deltas moved here from completed desk-containers/16 and /18; parallel compatibility brief desk-containers/31 (shared cellctl files, no ordering edge) noted under Ground rules"
  - "2026-11-08 routing: the completed seam, stop, up and drain briefs are left unchanged on main (no routing notes); the Definition of Done below carries their instance deltas"
exec-tier: strong
exec-tier-why: Desired-state convergence, concurrent name allocation and cross-module instance ownership require design judgment.
domain: complicated
consumers:
  - "cellconfig/: follow-up desk-containers/33 (desired-population contract and resolution)"
  - "tools/desk/cmd/cellctl/: follow-up desk-containers/33 (configuration, automatic names, up convergence and cell-op extension)"
  - "tools/desk/internal/cellop/: follow-up desk-containers/33 (required instance contract negotiation)"
  - "loopadmin/ standing clients and instance ownership: out-of-scope (consumed from graph-execution/26–27, not reimplemented)"
  - "tools/desk/internal/deskkit/cellstopflag.go: follow-up desk-containers/33 (instance-targeted stop mapping beside desk-containers/16 stops)"
  - "tools/desk/cmd/cellctl/drain.go: follow-up desk-containers/33 (instance selectors, exact-instance drain and admission barrier on desk-containers/18)"
  - "tools/desk/cmd/cellctl/ rolling replacement: follow-up desk-containers/19"
  - "tools/desk/cmd/cellctl/ compatibility Kubernetes routing: out-of-scope (desk-containers/31; stays singleton per role here)"
  - "managed Kubernetes renderer/operator: follow-up desk-containers/28"
  - "served schema/public client: follow-up cell-api/01 (its instance extension and I1 consume this contract after I4)"
files:
    - cellconfig/
    - tools/desk/cmd/cellctl/cell.go
    - tools/desk/cmd/cellctl/cobra.go
    - tools/desk/cmd/cellctl/desk.go
    - tools/desk/cmd/cellctl/up.go
    - tools/desk/cmd/cellctl/up_converge.go
    - tools/desk/cmd/cellctl/launch.go
    - tools/desk/go.mod
    - tools/desk/go.sum
    - tools/desk/cmd/cellctl/instances.go
    - tools/desk/cmd/cellctl/instances_test.go
    - tools/desk/cmd/cellctl/drain.go
    - tools/desk/internal/deskkit/
    - tools/desk/internal/cellop/
    - spec/cell-op-v1.md
    - schemas/cell-op-v1.json
    - docs/cellctl.md
    - docs/cellctl-desk-instances.md
    - docs/proposals/non-ci-architecture/desk-instance-words.txt
    - tools/cellctl/testdata/
    - tools/desk/cmd/cellctl/testdata/
    - .github/workflows/ci.yml
    - changelog/desk-instances.md
checks:
  - id: I1
    class: host
    tags: [flow, mutation]
    run: '(o=$(mktemp) && trap ''rm -f "$o"'' 0 && go -C cellconfig test -count=1 -v ./... -run ''^TestDeskPopulation$'' > "$o" 2>&1 && grep -F -- ''--- PASS: TestDeskPopulation '' "$o" && awk ''/^[[:space:]]*--- SKIP: TestDeskPopulation/ {bad=1} /^--- PASS: TestDeskPopulation [(]/ {ok++} END {exit !(ok==1 && !bad)}'' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestDeskPopulation \('}
    text: 'Named PASS. Legacy ROLES normalizes aliases and deduplicates. Two mixed-profile workers, three reviewers and a paused entry survive. Mixed inputs, duplicate explicit singletons and unsupported required versions refuse before effects. At both cell.env ingestion paths, feed literal command substitution, backticks and shell separators with a harmless private marker-file probe. Require refusal or literal data and no marker. Mutations: collapse by role, evaluate values as shell.'
    unmatched:
      - 'Only inside the test, which its PASS line does not show: legacy ROLES normalizes aliases and removes doubles; two mixed-profile workers, three reviewers and a paused entry survive; mixed inputs, doubled explicit singletons and unsupported required versions refuse before effects; at both cell.env reading paths, command substitution, backticks and shell separators are refused or kept as plain text, and the harmless marker file is never made.'
      - 'Mutation, not run by this command: collapse by role; evaluate values as shell. The test must fail for each.'
      - The implementer creates TestDeskPopulation under this name; it is not in the tree today.
  - id: I2
    class: host
    tags: [flow, mutation, risk-bearing]
    run: '(o=$(mktemp) && trap ''rm -f "$o"'' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run ''^TestDeskNames$'' > "$o" 2>&1 && grep -F -- ''--- PASS: TestDeskNames '' "$o" && awk ''/^[[:space:]]*--- SKIP: TestDeskNames/ {bad=1} /^--- PASS: TestDeskNames [(]/ {ok++} END {exit !(ok==1 && !bad)}'' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestDeskNames \('}
    text: 'Named PASS. Check 200 distinct 3–4 letter words, concurrent collision retry, reserved names, exhaustion hold, stable repeated up, ambiguous short selectors and long Kubernetes locators. Mutations: overwrite a live binding, regenerate on every up.'
    unmatched:
      - 'Only inside the test, which its PASS line does not show: 200 distinct words of 3 to 4 letters, retry on a concurrent collision, reserved names, hold on exhaustion, a stable name on repeated up, ambiguous short selectors and long Kubernetes locators.'
      - 'Mutation, not run by this command: overwrite a live binding; make a new name on every up. The test must fail for each.'
      - The implementer creates TestDeskNames under this name; it is not in the tree today.
  - id: I3
    class: host
    tags: [flow, mutation]
    run: '(o=$(mktemp) && trap ''rm -f "$o"'' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run ''^TestDeskPopulationUp$'' > "$o" 2>&1 && grep -F -- ''--- PASS: TestDeskPopulationUp '' "$o" && awk ''/^[[:space:]]*--- SKIP: TestDeskPopulationUp/ {bad=1} /^--- PASS: TestDeskPopulationUp [(]/ {ok++} END {exit !(ok==1 && !bad)}'' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestDeskPopulationUp \('}
    text: 'Named PASS. Exercise real config/client/supervisor fixtures. Preserve paused and draining peers and reuse IDs. Refuse spoofed names, mismatched bindings and stale generations below the caller. Pace across both repositories, tolerate temporary over/under and correct after refresh. Even under stale estimates, item claims, effect fences and hard brakes hold. Mutations: clear pause, key leases by role, trust a name, multiply the role target per instance, count only local work, ignore a hard brake.'
    unmatched:
      - 'Only inside the test, which its PASS line does not show: the real config, client and supervisor fixtures; paused and draining peers kept and IDs reused; spoofed names, mismatched bindings and stale generations refused below the caller; pacing across both repositories that tolerates a temporary over or under and corrects after refresh; item claims, effect fences and hard brakes hold even under stale estimates.'
      - 'Mutation, not run by this command: clear a pause; key leases by role; trust a name; multiply the role target by instance; count only local work; ignore a hard brake. The test must fail for each.'
      - The implementer creates TestDeskPopulationUp under this name; it is not in the tree today.
  - id: I4
    class: host
    tags: [flow, neighbour]
    run: '(o=$(mktemp) && trap ''rm -f "$o"'' 0 && go -C tools/desk test -count=1 -v ./internal/cellop/... -run ''^TestDeskInstanceReaders$'' > "$o" 2>&1 && grep -F -- ''--- PASS: TestDeskInstanceReaders '' "$o" && awk ''/^[[:space:]]*--- SKIP: TestDeskInstanceReaders/ {bad=1} /^--- PASS: TestDeskInstanceReaders [(]/ {ok++} END {exit !(ok==1 && !bad)}'' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestDeskInstanceReaders \('}
    text: Named PASS. Real result/plan and adjacent readers retain role, instance, generation, desired revision, profile and replacement link. Reject stale plans and unsupported required state before writes. Check legacy singleton goldens and ensure no reader flattens multiple entries.
    unmatched:
      - 'Only inside the test, which its PASS line does not show: real result, plan and adjacent readers keep role, instance, generation, desired revision, profile and replacement link; stale plans and unsupported required state are refused before writes; legacy singleton goldens hold; no reader flattens several entries.'
      - The implementer creates TestDeskInstanceReaders under this name; it is not in the tree today.
  - id: I5
    class: host
    tags: [flow, mutation]
    run: '(o=$(mktemp) && trap ''rm -f "$o"'' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run ''^TestDeskInstanceStops$'' > "$o" 2>&1 && grep -F -- ''--- PASS: TestDeskInstanceStops '' "$o" && awk ''/^[[:space:]]*--- SKIP: TestDeskInstanceStops/ {bad=1} /^--- PASS: TestDeskInstanceStops [(]/ {ok++} END {exit !(ok==1 && !bad)}'' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestDeskInstanceStops \('}
    text: 'Named PASS. Pause one worker across repeated up. Its peer continues. Bypass the iteration check and call deskkit.Guard directly for each worker. Repeat separately with a machine, cell or role stop active. Instance resume and up leave each stronger stop intact and both matching workers blocked at both layers. Foreign stops survive. Mutations: stop the whole role for a single pause, omit the Guard check, let resume clear a stronger stop.'
    unmatched:
      - 'Only inside the test, which its PASS line does not show: one worker stays paused across repeated up while its peer continues; the direct call of deskkit.Guard for each worker, without the iteration check; the same again with a machine, cell and role stop active; instance resume and up leave each stronger stop and both matching workers blocked at both layers; foreign stops survive.'
      - 'Mutation, not run by this command: stop the whole role for a single pause; leave out the Guard check; let resume clear a stronger stop. The test must fail for each.'
      - The implementer creates TestDeskInstanceStops under this name; it is not in the tree today.
  - id: I6
    class: host
    tags: [flow, mutation]
    run: '(o=$(mktemp) && trap ''rm -f "$o"'' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run ''^TestDrainDeskInstance$'' > "$o" 2>&1 && grep -F -- ''--- PASS: TestDrainDeskInstance '' "$o" && awk ''/^[[:space:]]*--- SKIP: TestDrainDeskInstance/ {bad=1} /^--- PASS: TestDrainDeskInstance [(]/ {ok++} END {exit !(ok==1 && !bad)}'' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestDrainDeskInstance \('}
    text: 'Named PASS. After the admission barrier reject new dispatch, retain child claims to completion and keep a peer running. Unknown handoff or stop, identity mismatch and timeout hold the owner. For both drain --now and abandon, off-TTY permits only a read-only plan. Missing or wrong confirmation, foreign ownership and changed generation refuse without effects. Exact terminal confirmation affects only the planned subject. Mutations: close peers, admit past the barrier, report unknown as drained, skip the plan, bypass TTY or confirmation.'
    unmatched:
      - 'Only inside the test, which its PASS line does not show: new dispatch refused after the admission barrier, child claims kept to completion, a peer kept running; unknown handoff or stop, identity mismatch and timeout hold the owner; drain --now and abandon permit only a read-only plan without a terminal; a missing or wrong confirmation, foreign ownership and a changed generation refuse without effects; an exact confirmation touches only the planned subject.'
      - 'Mutation, not run by this command: close peers; admit past the barrier; report unknown as drained; skip the plan; bypass the terminal or the confirmation. The test must fail for each.'
      - The implementer creates TestDrainDeskInstance under this name; it is not in the tree today.
  - id: I7
    class: host
    run: statusgen --root . --lint
    expect:
      - {kind: stdout, op: contains, value: 'LINT: PASS'}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output contains "LINT: PASS"'
  - id: I8
    class: host
    tags: [flow, dereference]
    run: test -n "$ASSAY_DELIVERY_SHA" && test -n "$ASSAY_DELIVERY_BASE_SHA" && statusgen --root . --consumers --brief desk-containers/33 --delivery "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA"
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: zero disproved and independent resolution of every required consumer at the pinned delivery and first parent. Unchecked is never proof.
  - id: F1
    class: model
    target: 'Do checks I1, I2, I3, I5 and I6 catch the faults that their words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check I1: Mutations: collapse by role, evaluate values as shell. Check I2: Mutations: overwrite a live binding, regenerate on every up. Check I3: Mutations: clear pause, key leases by role, trust a name, multiply the role target per instance, count only local work, ignore a hard brake. Check I5: Mutations: stop the whole role for a single pause, omit the Guard check, let resume clear a stronger stop. Check I6: Mutations: close peers, admit past the barrier, report unknown as drained, skip the plan, bypass TTY or confirmation. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
---

# Brief 33 — Automatic desk instances and desired population

## Context

files: `cellconfig/` (desired-population schema/parser/resolution and fixtures),
`tools/desk/cmd/cellctl/{cell.go,cobra.go,desk.go,up.go,up_converge.go,launch.go}`,
`tools/desk/go.mod`, `tools/desk/go.sum` (if needed),
`tools/desk/cmd/cellctl/instances.go` (planned), `tools/desk/cmd/cellctl/instances_test.go` (planned),
`tools/desk/cmd/cellctl/drain.go`, `tools/desk/internal/deskkit/` (Guard, cellstopflag.go and tests),
`tools/desk/internal/cellop/`, `spec/cell-op-v1.md`, `schemas/cell-op-v1.json`,
`docs/cellctl.md`, `docs/cellctl-desk-instances.md` (planned),
`docs/proposals/non-ci-architecture/desk-instance-words.txt` (versioned naming input),
`tools/cellctl/testdata/`, `tools/desk/cmd/cellctl/testdata/`,
`.github/workflows/ci.yml` (cross-module triggers),
`changelog/desk-instances.md` (planned).

facts (main 796b690b4):
- configuration: `cellconfig/config/schema/cells.go` describes scheduled roles. The desk population needs a separate parser. `tools/desk/cmd/cellctl/cell.go` normalizes legacy role names and removes duplicates.
- operations: desk-containers/15–18 are implemented. They supply the machine contract, stop flags, singleton convergence and drain. Preserve their Evidence and test the instance changes here.
- readers: `spec/cell-op-v1.md` and `tools/desk/internal/cellop/` use fixed formats. The extension rules in amendment 29 are a proposal. Task 4 must establish the reader contract before any writer uses it.
- ownership: graph-execution/27 is a prerequisite for instance-aware standing clients. Keep R2/R3 as the sole owner of binding, admission and leases. Its upstream graph-execution/26 still owes the joined run.
- build: `tools/desk/go.mod` and the compile scope in `.github/workflows/ci.yml` do not yet include cellconfig. Task 5 must cover both sides of the module boundary.

single-point-of-failure: A wrong entry-to-instance binding can stop a peer or
restart a paused desk. I1–I2 exercise configuration and allocation. I3 checks
generation below the caller, I4 rejects incompatible readers, I5 exercises the
Guard independently and I6 checks the exact target before a destructive action.

layering: Task 1 keeps parsing and selection pure in cellconfig. Tasks 2–4 use
public supervisor and cell-op contracts from cellctl. I1–I4 exercise the module
boundaries. Tasks 6–7 preserve independent admission and stop enforcement in I5–I6.
Do not import tools/desk/internal across modules or add a second queue, supervisor,
credential broker or database.

design-fit:
  owner: cell operation/configuration, consuming existing loopadmin coordination
  contract: spec/cell-op-v1.md and the versioned population extension from Task 4
  retires: [role-only managed instance selection, one-window-as-population assumption]
  weight: verbs +0 required, flags instance selector as needed, refusal predicates collision/exhaustion/ambiguity/unsupported required capability; exact delta reviewed at pickup
  why-add: One config/selector owner removes singleton coupling; a separate launcher or population controller would fork ownership.

## Read first

- [Desk-instance amendment](../../proposals/non-ci-architecture/30-desk-instances-and-rolling-replacement.md).
- [Standing clients](../graph-execution/brief-27-standing-desk-loop-admin.md).
- [Machine seam](brief-15-cell-op-machine-seam.md) and [existing up](brief-17-up-converges-the-cell.md).
- [Library boundaries](../../library-first.md) and [JSON extension contract](../../proposals/non-ci-architecture/29-extensible-json-contracts.md).

## Human decision

At pickup on [#5502](https://github.com/medici-finance/assay/issues/5502), present the exact desired-population encoding and legacy migration plan.
Demonstrate that paused desks and busy predecessors survive migration, that independent
refill converges toward the approximate role target, and that hard safety limits remain
intact when multiple workers and reviewers are introduced. No live desk is enrolled by this brief.

The recorded stop-control ruling on #4401 predates the instance-targeted
scope that Task 6 adds. Preserve that human gate: pickup must confirm the ruling covers the
instance mapping or obtain an explicit scoped ruling. Stronger-stop precedence and existing
safety controls remain unchanged.

Options:
1. **Accept the demonstrated scoped migration** — adopt the versioned population representation after its independent checks; runtime activation remains separate.
2. **Hold for correction** — preserve the supported singleton configuration until the missing compatibility or ownership proof is supplied.

Default if no answer: none — blocks until answered

## Ground rules

- Use an isolated branch and draft PR. Do not push, trigger workflows or mutate infrastructure without explicit authorization. Use disposable fixtures only. No deployment, live model calls, credential provisioning or enrollment.
- Stop at `implemented`. The implementer never sets `verified` or `done`. Review-desk owns readiness, verify-desk owns independent Evidence and the human gate owns acceptance.
- Return `NEEDS_CONTEXT` with the conflicting requirement and affected row if instructions, stop authority, version compatibility or the supervisor contract are unclear. Do not infer approval from #4401.
- Check current claims and overlapping PRs at pickup. Preserve the existing decision, dependency and Evidence history.

**Consumer order.** cell-api/01 can inventory the singleton API independently in
wave 8. Its instance extension and Verify I1 must wait for this brief’s published
schema, fixtures and passing I4. Record the exact producer revision in the consumer
evidence. Until then hold that part of cell-api/01 and do not advertise instance
support. This applies even though desk-containers/33 is in wave 11.

desk-containers/31 (trusted compatibility Kubernetes desks) edits the same cellctl command
files in parallel. Neither depends on the other: /31 runs one StatefulSet per role and this
brief's legacy ROLES mapping keeps one implicit entry per role, so either landing order
preserves its behaviour. Whichever lands second merges main and keeps the other's routing
and goldens; a compatibility-profile entry stays singleton here and multiplicity for it refuses.

## Task

1. Publish the exact versioned desired-population encoding in operator-owned cell.env:
   stable desired-entry key, role, qualified profile references, desired running/paused/stopped
   state and optional narrower instance refill target. Parse without shell evaluation. Legacy
   ROLES maps to one implicit entry per role; retain alias normalization and deduplication on that legacy path. Reject mixed
   input and repeated singleton roles in the new encoding before effects. Initially
   only `worker-desk` and `review-desk` permit multiple entries. Treat all values as
   data, including command substitution syntax.
2. Allocate names automatically from the versioned 200-word input, role/harness/provider
   and cell; validate dictionary uniqueness/length. Persist entry-to-instance/name binding
   through the existing coordination owner with atomic collision checks. Retry collisions,
   hold on exhausted namespace, preserve bindings across up/restart and reserve names for
   paused/draining/unreconciled members. New replacement instances get new identities.
   Never derive authority from a descriptive name. Validate platform locator lengths and
   retain full names in metadata when a deterministic shorter locator is required.
3. Adapt desk/up/selectors and worktree/cadence references to the instance-aware graph-execution/27
   APIs. up reads desired population, starts missing running entries, preserves paused and
   stopped entries plus persistent stops and draining predecessors, and never implicitly
   creates a replacement or changes capacity. Exact-instance operations leave peers alone;
   role/cell operations expand explicitly and short selectors refuse ambiguity.
4. Specify the required version or capability in the public schema and implement
   result and plan readers first. Exercise the adjacent old reader before enabling
   writes. Carry role, instance ID, generation, desired revision, profile and
   replacement link. If a reader cannot represent required instance state, refuse
   before applying any plan or writing state. Preserve singleton encodings.
   Document the contract for /18–24, /28 and cell-api/01.

5. Test actual cellconfig → cellctl → standing-client/supervisor flow with fixture
   harnesses and disposable coordination. Keep legacy singleton/goldens compatible where
   behavior is unchanged; record deliberate new-output/oracle differences and widen CI
   paths for every module/fixture the consumer checks read. Update public config/CLI docs
   and changelog. Do not add another implementation of role capacity or item claims.
6. Instance stops (follow-on from desk-containers/16): preserve existing
   machine/cell/role STOP meanings and add instance-targeted stop mapping through the common
   lifecycle owner. An instance pause holds only that instance's new assignments; role/cell
   stops hold every matching instance. Resume removes only the stop it owns, and up never
   removes a pause to satisfy population. Desired paused and runtime persistent stops are both
   respected. Test both the iteration check and the independent tool-layer
   `deskkit.Guard()` with the iteration check bypassed.
7. Instance drain (follow-on from desk-containers/18): drain/pause/resume accept the
   instance selectors and results from Tasks 3–4 and keep per-instance lifecycle/handoff
   records. Role/cell selectors expand explicitly; an instance stop verifies exact
   instance/generation/process or Pod UID and never closes a peer. Expose a durable
   stop-new-admission barrier separate from waiting for drain, so /19 can overlap successor
   startup. Active children keep their item claims and contribute observed work to
   approximate pacing; unknown effects stay held independently. Preserve every existing
   plan/TTY and foreign-stop restriction from /18.

## Threat model

| Failure mode | Detecting row |
|---|---|
| A role key collapses peers, mixed formats are accepted or a value runs as shell code | I1 |
| Allocation overwrites a live binding, reuses a reserved name or renames on every up | I2 |
| A descriptive name or short selector grants authority | I2 for ambiguity and I3 for mismatched identity. cell-api/03 I1 owns API authorization. |
| Convergence clears a pause, shares a lease by role or multiplies the role target | I3 |
| A reader drops required state or applies a stale plan to a replacement | I4 |
| An instance resume defeats a stronger stop or affects a peer | I5 |
| Skipping the iteration check lets a stopped instance call tools | I5 through Guard directly |
| Drain closes a peer, admits new work after its barrier or reports an unknown stop as drained | I6 |
| Forced drain or abandonment bypasses the plan or terminal confirmation | I6 |
| Population estimates override item claims, effect fences or hard safety limits | I3 plus graph-execution/16 row 10 and graph-execution/26 I2 |
| Extra instances gain credentials, Apps, service accounts or repository assignments | no row; review-only. Check deployment bindings in desk-containers/28 and qualification in desk-containers/29. |
| The earlier stop decision is applied to instance stops without confirmation | no row; review-only. Verify scope on #5502 against #4401 before pickup. |
| A consumer claim refers to an unrelated delivery or an unsupported reader | I4 and I8 |

## Verify

These tests are implementation deliverables. Run each mutation separately against a
passing control and require the named case to fail for the intended reason. Record
the failing assertion and restore the control. Missing or skipped cases fail the row.

For I8, verify-desk resolves each named consumer against the actual merged delivery
and its first parent. Supply those full immutable commits as ASSAY_DELIVERY_SHA
and ASSAY_DELIVERY_BASE_SHA. A branch tip or merge base cannot substitute. Record
both pins and corroborated, disproved and unchecked counts. Inspect the actual
reader or call path for each required integration. Hold any unchecked required
consumer. Reviewers judge out-of-scope claims separately.


## Definition of Done

Tasks 1–7 land with the I1–I8 rows independently witnessed on merged main. The shipped
singleton contracts remain supported. The /15 cell-op seam carries instance ID, generation
and desired revision through the reader-first extension in Task 4. An incapable reader
refuses before writes. The /17 `up` command preserves singleton behavior and converges the
desired population without restarting paused, stopped or draining members. Instance
stops preserve the /16 machine, cell and role stop semantics. The /18 operations keep
every plan/TTY and foreign-stop restriction while accepting exact-instance selectors and a
separate stop-new-admission barrier. Those briefs' Evidence is consumed, never rewritten.
Public config/CLI docs and the changelog describe the population encoding and selectors.
Implementation is not activation; the human gate above still binds enrollment.

## Evidence

<!-- Independent verifier records exact implementation SHA, commands, named results,
mutation outcomes, consumer coverage and environment. No implementation evidence yet. -->

## Review

Human gate. Confirm scoped legacy migration, the stop-ruling applicability for Task 6, independent instance ownership/capacity checks,
reader compatibility and effective paused-peer preservation. Passing fixtures do not enroll
live desks, approve a profile or authorize deployment.
