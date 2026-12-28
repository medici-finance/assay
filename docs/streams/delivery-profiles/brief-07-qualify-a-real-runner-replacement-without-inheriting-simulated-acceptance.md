---
brief: assay:assay:delivery-profiles:07
title: "Qualify a real-runner replacement without inheriting simulated acceptance"
why: "Replacing a fake with a real runner changes what has been demonstrated. A new qualification must expose contract drift and cannot reuse simulated acceptance."
wave: 19
depends: ["delivery-profiles/06", "graph-execution/22"]
unblocks: []
effort: M
gate: human
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}
gate-why: "Changes composition, process/session containment or how a simulated capability is represented at an execution/acceptance boundary; driver reviews preservation of existing authority and exact-subject scope."
decision-trigger: spec
issues: []
schema: brief-v2
version: 1
id: 20d73492-ff4f-4113-b9f7-5d42e404bce3
authored: 2026-10-30 by assay-worker
exec-tier: strong
exec-tier-why: Cross-module runtime identity, isolation, lifecycle and qualification claims require consistent boundary reasoning.
domain: complicated
outcome: none
sources:
  - docs/streams/delivery-profiles/brief-02-qualify-deterministic-runner-scenarios-against-the-shared-contract.md
  - docs/streams/delivery-profiles/spec.md
  - spec/milestone-v1.md
  - spec/loop-admin-runner-v1.md
  - docs/library-first.md
  - docs/go-engineering.md
  - "freshness-checked 2026-10-30 at public main 15ab949bd6158c2a9ef469adf362f3fb5d2fca5a"
consumers:
  - "selected real adapter from graph-execution/22: out-of-scope (producer owns harness integration; profile qualification consumes its existing public factory/API)"
  - "loopadmin/runner/conformance/: fixed-here (qualification invokes existing shared cases; any semantic change requires owner-acknowledged amendment)"
  - "public client/service: fixed-here (real-runner qualification traverses the same public clients and handlers from delivery-profiles/05 and /06)"
  - "milestone-support acceptance: out-of-scope (existing acceptance adapter and driver own acceptance; a real-runner test exports evidence without advancing it)"
files:
    - tools/desk/internal/cellapi/integration/
    - tools/desk/testdata/cellapi/deliveryprofiles/
    - examples/delivery-profiles/
    - docs/delivery-profiles.md
    - changelog/delivery-profiles-07.md
checks:
  - id: "1"
    class: ci
    tags: [flow, mutation]
    run: '(cd tools/desk && out=$(mktemp) && trap ''rm -f "$out"'' 0 && GOWORK=off go test -count=1 -v -run ''^TestProfileReplacement$'' ./internal/cellapi/integration/... > "$out" && grep -F -- ''--- PASS: TestProfileReplacement '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: and named PASS. Actual selected real adapter and fake run shared cases; deliberate contract mismatch fails, unavailable real runtime is not skipped.
  - id: "2"
    class: ci
    tags: [flow, mutation]
    run: '(cd tools/desk && out=$(mktemp) && trap ''rm -f "$out"'' 0 && GOWORK=off go test -count=1 -v -run ''^TestProfileRealJourney$'' ./internal/cellapi/integration/... > "$out" && grep -F -- ''--- PASS: TestProfileRealJourney '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: and named PASS. Real client/host/supervisor/adapter execute the separately authorized local workload and cleanup; exact actual subject is recorded.
  - id: "3"
    class: ci
    tags: [flow, mutation]
    run: '(cd tools/desk && out=$(mktemp) && trap ''rm -f "$out"'' 0 && GOWORK=off go test -count=1 -v -run ''^TestProfileNoInheritance$'' ./internal/cellapi/integration/... > "$out" && grep -F -- ''--- PASS: TestProfileNoInheritance '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: and named PASS. Fake, stale or wrong-environment evidence cannot satisfy real-required qualification; historical fake result remains readable.
  - id: "4"
    class: ci
    tags: [dereference]
    run: statusgen --root . --consumers --brief delivery-profiles/07
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^summary: [1-9][0-9]* corroborated, 0 disproved, [0-9]+ unchecked, 0 brief\(s\) claiming nothing$'}
      - {kind: exit, op: unknown, value: "2"}
    text: pre-merge only; exit 0 at implementation diff; actual edited consumers corroborate routing. Out-of-scope rationale remains a reviewer judgment.
    unmatched:
      - Whether each out-of-scope reason holds (reviewer).
      - 'Entries whose site is prose, not a path, always print UNCHECKED; the reviewer checks them: the selected real adapter and the public client/service.'
      - The tool prints UNCHECKED for every entry the branch leaves word for word, so the change must reword at least one entry with a path (for example to `fixed-here`), or this fails; a branch that does not touch the brief file gets exit 2.
      - 'Runs on the implementation branch only: once the brief is merged there is nothing left to compare with `origin/main` and it answers could not check (exit 2), so from then on it must name the merge with `--delivery <merge commit> --base <its first parent>`.'
  - id: "5"
    class: ci
    tags: [flow, mutation]
    run: '(cd tools/desk && out=$(mktemp) && trap ''rm -f "$out"'' 0 && GOWORK=off go test -count=1 -v -run ''^TestProfileRealSecrets$'' ./internal/cellapi/integration/... > "$out" && grep -F -- ''--- PASS: TestProfileRealSecrets '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'and named PASS. Actual selected real-adapter path: missing credential produces zero launch/provider sends; real-shaped non-secret sentinel planted in harness stderr, provider error, trace and failed-run residue never reaches logs/export/retained artifacts. Plant a no-redaction mutation to prove failure; ambient fallback and host-secret access remain refused.'
  - id: F2
    class: model
    target: 'Does check 5 catch the faults that its words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check 5: real-shaped non-secret sentinel planted in harness stderr, provider error, trace and failed-run residue never reaches logs/export/retained artifacts. Plant a no-redaction mutation to prove failure; ambient fallback and host-secret access remain refused. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
---

# Brief 07 — Qualify a real-runner replacement without inheriting simulated acceptance

## Context

files: `tools/desk/internal/cellapi/integration/` (planned), `tools/desk/testdata/cellapi/deliveryprofiles/` (planned), `examples/delivery-profiles/` (planned), `docs/delivery-profiles.md` (planned), `changelog/delivery-profiles-07.md` (planned)

facts:
- Source baseline: public main `15ab949bd6158c2a9ef469adf362f3fb5d2fca5a`, inspected 30 October 2026; [spec source inventory](spec.md#sources-and-observed-baseline--30-october-2026) distinguishes shipped code from planned owners.
- `loopadmin/runner/fake` and `runner/conformance` exist. `loopadmin/supervisor` is graph-execution/26's unfinished producer. Public `deskd/` is a compatibility source placement; cell-api/01–04 own R7 delivery. Their Task/Verify and completed Evidence are unchanged by this plan.
- Paths and tests introduced here are planned implementation deliverables. At pickup recheck actual published APIs/module imports, source/contract/guideline revisions, claims/overlap and the host/client's delivered paths; record continue/adapt/hold and owner acknowledgement for any changed seam.

layering: existing public integration harness and real runner adapter owns this slice. Pure contract functions accept values; host adapters own transport/files/processes. Reuse existing service/supervisor/runner and preserve independent authority checks. No new service, execution engine, claim store, credential broker or acceptance authority.

design-fit:
  owner: "existing public integration harness and real runner adapter"
  contract: "spec/delivery-profile-v1.md planned by /01; spec/loop-admin-runner-v1.md and spec milestone supported-scope contract remain authoritative."
  retires: ["duplicate selected-journey setup or scope inference replaced in this delivery; enumerate actual replaced sites at pickup"]
  weight: "No new binary, service, framework or durable store; bounded library/host/test changes. Measure actual complexity at implementation, no reduction claimed now."
  why-add: "Existing owners lack this explicit profile composition/journey; another orchestration or mock-service layer would duplicate their semantics."

single-point-of-failure: the milestone-support/06 acceptance boundary must bind exact profile, version and subject; delivery-profiles/07 exports qualification evidence and cannot accept itself. Independent real/fake subject checks and driver acceptance back that boundary; row 3 proves evidence applicability only and does not replace the acceptance gate.

## Read first

- [Controlling draft spec and criterion coverage](spec.md), [plan and real blocking heads](README.md).
- `spec/loop-admin-runner-v1.md`, `spec/milestone-v1.md`, `docs/library-first.md`, `docs/go-engineering.md`.
- `docs/streams/cell-api/README.md`, `docs/streams/graph-execution/README.md`; read the named producer's actual implementation/qualified API before reuse.

Routed consumer obligations: `delivery-profiles/02`. Consume their declared interfaces; these references do not invent additional start dependencies.

## Ground rules

- Parked draft: no dispatch or runtime activation until source approval and stream admission; own isolated branch and draft PR only. No ready flip, merge, tag, pin, cluster/production contact or release.
- Preserve gates, current-subject/actor/fence checks and private custody. Synthetic data only unless a separate bounded local invocation is explicitly authorized for /07.
- Consume shared public APIs in-process; no subprocess RPC to a CLI, copied state machine or imported foreign internal package. Local replace is source qualification only, not published compatibility.
- Never fill Evidence or mark verified/done as implementer. Missing required runtime/database/support is explicit could-not-check, never a passing skip.

## Human decision

Driver reviews this bounded boundary and its inherited authority checks. Recommended:
approve the scoped design; alternatives request corrections or hold. Source approval
alone does not supply a missing per-brief ruling, runtime permission or acceptance.
Default if no answer: none — blocks until answered.

## Task

1. Wait for compatible delivered graph-execution/22 adapter and explicit driver selection of supported disposable local host/invocation scope. Record actual model/harness/artifact, capabilities and required credentials scope; no provider/cluster permission is inferred from profile selection. Unsupported or unavailable real adapter stays unqualified.
2. Require driver-supplied invocation-scoped credentials through the selected graph-execution/22 adapter's existing approved custody boundary. The profile host receives only an opaque reference, never the secret; it issues/brokers nothing. Absent/invalid credentials or unsupported custody fail before launch with zero provider sends and no ambient/config-file fallback. Keep /03 containment unchanged; only the explicitly authorized adapter's existing secret-delivery channel is allowed, and any provider contact still needs its own grant. Run shared /02 contract cases against both fake and selected real adapter at pinned revisions, then rerun the same real client/service/supervisor journey using the actual real adapter. Capability equivalence covers declared lifecycle/interfaces only, never model output quality or unmeasured performance.
3. Use a new profile subject/version as /01 requires, retain fake-profile evidence unchanged, and export fresh criteria and cleanup evidence. Prove fake or stale receipts cannot satisfy real-required acceptance; an explicitly simulated consumer may still use the fake profile.
4. Keep deterministic fake scenarios for regression, document differences/unsupported observations and local rollback to the previous profile selection. No production adoption, tag, pin, workflow, live cluster contact or automatic acceptance. Scope extension beyond approved local invocation is a new driver decision.

## Deliverables and DoD

The Task's production paths, canonical docs, shared consumer routes and named positive /
negative tests are delivered together. Update owning generated API/docs via that owner's
actual generator (record command at pickup), not hand-edited generated output; the public
Go library docs are source Markdown and need no invented site build. Preserve existing
normal startup/identity behavior. Include the declared per-PR changelog fragment. Review
must examine actual consumer flow and limitations, not only imports or file existence.

## Verify

Every test below is a FUTURE deliverable, not an authoring-time result. Commands run from
public repository root. Each requires a named PASS to reject vacuous selectors. The test
must exercise the production seam and fail under the specified wrong-but-plausible
mutation. Implement executable mutation recipes under the selected module's testdata,
record actual commands/digests and restore each mutation before the next check.


## Pre-mortem

A structurally correct profile with a confident false scope is the primary failure.
Verify rows deliberately corrupt that interpretation and exercise the adjacent consumer.
Additional negative controls are the specific mutation in each Expect cell. Review owns
scope adequacy, approved permission and whether the captured UI depicts the promised
operator journey; code/test agreement alone cannot settle those judgments.

## Evidence

<!-- Independent verifier records exact source/artifact/profile/scenario/environment,
commands/exits, named PASS and failing control, coverage/unknowns and evidence location.
No implementation or acceptance evidence exists in this authoring change. -->

## Review

Gate: human. Preserve the controlling risks, exact-subject boundary and independent checks. A draft authoring PR completes no brief and accepts no milestone.
