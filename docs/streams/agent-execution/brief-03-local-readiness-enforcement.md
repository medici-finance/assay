---
brief: "assay:assay:agent-execution:03"
title: "Enforce qualified profiles and workspace readiness in local execution"
why: "New contracts only help when the real launch path consumes them. The first local adapter must refuse mismatched environments before starting a process, while preserving existing launcher and custody boundaries."
wave: 10
depends: ["agent-execution/01", "agent-execution/02", "graph-execution/22", "graph-execution/26"]
unblocks: ["agent-execution/04", "agent-execution/05", "agent-execution/08", "agent-execution/09"]
effort: "M"
gate: "human"
risk: {"regulatory": "no", "customer": "no", "irreversible": "yes", "sensitive-data": "no"}
issues: []
schema: "brief-v2"
authored: "2026-10-16 by execution architecture authoring session"
sources: ["docs/proposals/non-ci-architecture/27-agent-execution-environments.md", "freshness-checked 2026-10-16 @ ec8d77e56627a7c2269f3d143ef6a31f3e41bd02 (origin/main)", "spec/loop-admin-runner-v1.md", "docs/celld-session-host-spec.md"]
exec-tier: "strong"
exec-tier-why: "Cross-component protocol, recovery and authority boundaries require design judgment."
domain: "complicated"
outcome: "none"
consumers: ["loopadmin/supervisor: follow-up agent-execution/03 (this brief; flips to fixed-here when the implementation edits the path)", "loopadmin/adapters/localharness: follow-up agent-execution/03 (this brief; flips to fixed-here when the implementation edits the path)", "workflow/executionqualification: follow-up agent-execution/04", "tools/desk/internal/cellop: follow-up agent-execution/05", "tools/desk/cmd/cellctl: out-of-scope (resolved argv and enrollment remain graph-execution/27; no new builder)"]
version: 3
id: "1740cfc2-3d30-4c26-b8b2-a4a369e3df7a"
gate-why: "Extends the actual process-launch gate beside inference credentials; the operator confirms the resolved profile, effective mount/environment restrictions and independent custody boundary before adoption."
decision-trigger: "spec"
files:
    - loopadmin/supervisor/
    - loopadmin/adapters/localharness/
    - loopadmin/testdata/localharness/
    - loopadmin/testdata/mutations.json
    - docs/workflow-runner-qualification.md
checks:
  - id: "1"
    class: ci
    tags: [flow, mutation, dereference]
    run: '(cd loopadmin && execution_out=$(mktemp) && trap ''rm -f "$execution_out"'' 0 && GOWORK=off go test -count=1 -v -run "^TestLocalPreparedLaunchBothModes$" ./... > "$execution_out" && grep -q -- "--- PASS: TestLocalPreparedLaunchBothModes " "$execution_out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS; both caller modes use the same supervisor/adapter and one readiness-gated process runner; mutation: start the child before validating the preparation receipt — the named test must fail'
  - id: "2"
    class: ci
    tags: [flow, mutation]
    run: '(cd loopadmin && execution_out=$(mktemp) && trap ''rm -f "$execution_out"'' 0 && GOWORK=off go test -count=1 -v -run "^TestLocalPreparedLaunchBoundaryBypass$" ./... > "$execution_out" && grep -q -- "--- PASS: TestLocalPreparedLaunchBoundaryBypass " "$execution_out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS; with supervisor validation bypassed, the adapter still rejects profile/mount/credential-domain widening; mutation: accept a profile with an unauthorized writable mount — the named test must fail'
  - id: "3"
    class: ci
    tags: [flow, mutation]
    run: '(cd loopadmin && execution_out=$(mktemp) && trap ''rm -f "$execution_out"'' 0 && GOWORK=off go test -count=1 -v -run "^TestLocalPreparedLaunchRestoreAndUnknown$" ./... > "$execution_out" && grep -q -- "--- PASS: TestLocalPreparedLaunchRestoreAndUnknown " "$execution_out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS; restored unpublished files survive, missing readiness holds and an unknown launch is not replaced; mutation: reprepare by overwriting an already restored workspace — the named test must fail'
  - id: "4"
    class: ci
    run: statusgen --consumers --brief agent-execution/03 --base $(git merge-base origin/main HEAD)
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: declared implementation sites and follow-up references corroborate; out-of-scope judgments remain UNCHECKED and reviewer-owned; completeness is not proved
  - id: I1
    class: host
    tags: [flow, mutation]
    run: '(o=$(mktemp) && trap ''rm -f "$o"'' 0 && cd loopadmin && GOWORK=off go test -count=1 -v ./adapters/localharness/... -run ''^TestDeskInstanceReadiness$'' > "$o" 2>&1 && grep -F -- ''--- PASS: TestDeskInstanceReadiness '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestDeskInstanceReadiness \('}
    text: 'Named test executes (zero matching tests is not a pass); Mixed-profile peers launch through the real supervisor/adapter; wrong workspace/instance/generation refuses with upper checks bypassed. Mutation: validate role alone makes the test fail.'
    unmatched:
      - 'What the test itself contains, which its PASS line does not show: mixed-profile peers launch through the real supervisor and adapter; a wrong workspace, instance or generation is refused with the upper checks bypassed'
      - 'Mutation, not run by this command: validate the role alone; the test must fail'
  - id: F1
    class: model
    target: 'Does check I1 catch the faults that its words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check I1: Mutation: validate role alone makes the test fail. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
  - id: F2
    class: model
    target: 'Do checks 1, 2 and 3 catch the faults that their words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check 1: mutation: start the child before validating the preparation receipt — the named test must fail. Check 2: mutation: accept a profile with an unauthorized writable mount — the named test must fail. Check 3: mutation: reprepare by overwriting an already restored workspace — the named test must fail. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
---

# Brief 03 — Enforce qualified profiles and workspace readiness in local execution

> **Requested amendment — 25 October 2026:** the [desk-instance contract](../../proposals/non-ci-architecture/30-desk-instances-and-rolling-replacement.md) and the Task/Verify additions below amend this unfinished delivery. Earlier singleton/sequential source accounts remain history; unchanged acceptance and gates remain.


## Context

files: `loopadmin/supervisor/` (planned), `loopadmin/adapters/localharness/` (planned), `loopadmin/testdata/localharness/` (planned), `loopadmin/testdata/mutations.json`, `docs/workflow-runner-qualification.md` (planned) — All new paths are implementation deliverables. Include a changelog fragment and module/path-trigger changes where the implementation needs them.

single-point-of-failure: supervisor launch gate — backed by independent local-adapter effective-profile validation and an isolated child with no operator/publisher credentials.

facts: As inspected on 2026-10-16 at main `ec8d77e56627a7c2269f3d143ef6a31f3e41bd02`: At the source baseline supervisor and localharness are absent. graph-execution/26 owns their process-runner move and PostgreSQL journal; /22 owns the first resolved Claude CLI-profile adapter. This brief follows those implementations and adds readiness/profile enforcement rather than rebuilding them. Celld SDK and remote experiments remain separately scoped.

## Human decision

Decision-trigger: spec

<!-- Pickup-time guidance; the executor authors the decision after the design step.
At pickup, prepare the concrete launcher/profile boundary and negative-path evidence, then author a self-contained options section and file the decision through the existing gate. The decision concerns adoption of the implemented launch boundary; no response permits no activation. Offline construction and fixture tests can proceed under the inherited ground rules.

Contract-consumption: agent-execution/01 supplies the qualified execution-profile types consumed here.
-->

## Read first

- [Controlling future-state amendment](../../proposals/non-ci-architecture/27-agent-execution-environments.md).
- [Stream ownership and dependency waves](README.md).
- [Existing runner protocol](../../../spec/loop-admin-runner-v1.md).
- [Runtime and recovery owners](../../proposals/non-ci-architecture/23-runtime-contract-alignment.md).
- [Cell operator lifecycle](../../proposals/non-ci-architecture/21-cell-operator-surface.md).

## Ground rules

- Own isolated branch and draft PR; no merge, deployment, workflow dispatch or live infrastructure contact.
- Offline fixtures and synthetic credentials only; no model/provider calls, new credential custody or profile activation.
- Preserve existing work identity, coordination/effect owners, historical Evidence and independent acceptance. Stop at implemented; a non-implementer owns verification.
- Refresh source, claims and active PRs at pickup. Missing prerequisites or contradictory contracts require a recorded hold, not a replacement implementation.

## Desk-instance scope — 25 October 2026

Read the [instance contract](../../proposals/non-ci-architecture/30-desk-instances-and-rolling-replacement.md) and refresh affected active claims/PRs before implementation. This is a source-pinned **adapt** handoff from public main `57196d5da`, not evidence of deployment. The Task and Verify additions below carry this owner's delta; unchanged obligations remain.

## Task

1. Consume /01 and /02 in the implemented shared supervisor/local adapter for both standing-desk and workflow modes. Resolve the approved harness/model/backend tuple; validate effective preparation and current authority before invoking the one existing process runner. Refuse required unsupported capabilities or stale receipts before creating a child.
2. Bind observed harness/model/backend and receipt identity to the existing invocation/journal, using its cell PostgreSQL storage and existing stop/budget rules. Never introduce another journal engine, profile argv builder or credential injection path. Workflow fields remain optional in standing mode.
3. Supply the workspace port from the existing profile-bound Git/resource adapter. Reconcile partial setup, preserve restored unpublished files and route release holds to existing retirement owners. Keep profile configuration outside the writable candidate domain. Explicitly test denied host-home, credential/socket and uncontrolled writable-mount access in synthetic profile fixtures.
4. Qualify the real supervisor/adapter code with fixture executables and synthetic credentials, bypassing its upper gate to prove the adapter refusal independently. Run the original runner conformance suite and the named new mutation tests. Produce a scrubbed qualification report with exact versions and limitations; no model/provider calls or live enrollment.

- **Instance amendment:** Consume delivered /01 and extend its supported desk-instance/generation binding in the existing runner contract, then enforce approved instance/generation/profile/readiness on the local production adapter below the caller. Distinct worker/review instances may launch with separate writable workspaces and approximate role work estimates; a stale same-instance owner or profile swap refuses. Preserve parent/child attribution, singleton other roles and zero extra idle requests.

## Interface contract

A pinned caller/invocation, profile and externally validated ownership enter. Typed observations, preparation/qualification references and explicit unknowns leave with that identity. A receipt, restored session or healthy environment grants no scheduling, provider-write or acceptance authority. Unsupported mandatory semantics refuse; no silent model, backend or fresh-session fallback.

## Verify

These named tests, fixtures and mutations are deliverables of this brief; they have not been run at authoring time. Each row must exercise the production path and fail under its named mutation, rather than merely checking a file exists. Reports use the resulting evidence; independent review owns design adequacy. The consumer row runs on the delivery branch against its pre-merge base; post-merge verification uses that retained branch/base, not an empty main-to-main diff.


## Pre-mortem and dispatch checks

The plausible wrong deliveries are precisely the mutations listed in Verify. Each must turn its named row red and the unmodified production flow green. The implementation records its executable mutation command/map entry beside the test so a non-implementer can repeat it. In particular, bypass the upper validation layer where the row names an independent lower control. Source baseline, declared consumers, module visibility, risk answers and M sizing were checked at authoring; design adequacy and report interpretation remain review-only. Recheck them at pickup rather than treating this dated inventory as current runtime proof.

## Evidence

<!-- Independent verifier appends exact command, exit, named result, subject/environment and date. -->

## Review

Gate: human. Review exact-subject evidence, compatibility, independent failure controls and cross-component flow. Implementation verification grants no live activation or merge authority.
