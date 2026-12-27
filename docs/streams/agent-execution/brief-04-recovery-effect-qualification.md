---
brief: "assay:assay:agent-execution:04"
title: "Qualify restored execution against ownership and external effects"
why: "Restoring an environment cannot establish that its worker still owns the work or that an earlier publication failed. Integrated fault tests must catch duplicate effects and stale restored owners."
wave: 14
depends: ["agent-execution/03", "graph-execution/21", "graph-execution/25"]
unblocks: ["agent-execution/05"]
effort: "M"
gate: "model"
risk: {"regulatory": "no", "customer": "no", "irreversible": "no", "sensitive-data": "no"}
issues: []
schema: "brief-v2"
authored: "2026-10-16 by execution architecture authoring session"
sources: ["docs/proposals/non-ci-architecture/27-agent-execution-environments.md", "freshness-checked 2026-10-16 @ ec8d77e56627a7c2269f3d143ef6a31f3e41bd02 (origin/main)", "spec/loop-admin-runner-v1.md", "docs/celld-session-host-spec.md"]
exec-tier: "strong"
exec-tier-why: "Cross-component protocol, recovery and authority boundaries require design judgment."
domain: "complicated"
outcome: "none"
consumers: ["workflow/executionqualification: follow-up agent-execution/04 (this brief; flips to fixed-here when the implementation edits the path)", "workflow/controller: out-of-scope (implementation remains graph-execution/21; exercised through its public interface)", "workflow/publication: out-of-scope (implementation remains graph-execution/25; exercised through its public interface)", "loopadmin/supervisor: out-of-scope (implementation remains graph-execution/26; exercised through its public interface)", "tools/desk/internal/cellop: follow-up agent-execution/05"]
version: 3
id: "6edf4528-9b57-4291-82ac-098d25c57c1a"
files:
    - workflow/executionqualification/
    - workflow/testdata/executionqualification/
    - workflow/testdata/mutations.json
    - docs/reports/agent-execution/recovery.md
checks:
  - id: "1"
    class: ci
    tags: [flow, mutation, dereference]
    run: '(cd workflow && execution_out=$(mktemp) && trap ''rm -f "$execution_out"'' 0 && GOWORK=off go test -count=1 -v -run "^TestExecutionRestoreLostPublishReply$" ./... > "$execution_out" && grep -q -- "--- PASS: TestExecutionRestoreLostPublishReply " "$execution_out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS; real controller/publication and supervisor retain one logical effect after provider commit plus lost reply; mutation: retry publication with a fresh logical effect key — the named test must fail'
  - id: "2"
    class: ci
    tags: [flow, mutation]
    run: '(cd workflow && execution_out=$(mktemp) && trap ''rm -f "$execution_out"'' 0 && GOWORK=off go test -count=1 -v -run "^TestExecutionRestoreStaleOwnerBypass$" ./... > "$execution_out" && grep -q -- "--- PASS: TestExecutionRestoreStaleOwnerBypass " "$execution_out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS; a restored stale owner is rejected at the executor even with controller validation bypassed; mutation: skip the executor generation check — the named test must fail'
  - id: "3"
    class: ci
    tags: [flow, mutation]
    run: '(cd workflow && execution_out=$(mktemp) && trap ''rm -f "$execution_out"'' 0 && GOWORK=off go test -count=1 -v -run "^TestExecutionRestoreStopBudgetAndMissingState$" ./... > "$execution_out" && grep -q -- "--- PASS: TestExecutionRestoreStopBudgetAndMissingState " "$execution_out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS; unconfirmed stop, paused work and missing preserved state hold; known spend remains charged and unknown usage remains unknown; mutation: reset cumulative spend when the process is recreated — the named test must fail'
  - id: "4"
    class: ci
    run: statusgen --consumers --brief agent-execution/04 --base $(git merge-base origin/main HEAD)
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: declared implementation sites and follow-up references corroborate; out-of-scope judgments remain UNCHECKED and reviewer-owned; completeness is not proved
  - id: I1
    class: host
    tags: [flow, mutation]
    run: '(o=$(mktemp) && trap ''rm -f "$o"'' 0 && cd loopadmin && GOWORK=off go test -count=1 -v ./... -run ''^TestDeskReplaceRecovery$'' > "$o" 2>&1 && grep -F -- ''--- PASS: TestDeskReplaceRecovery '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestDeskReplaceRecovery \('}
    text: 'Named test executes (zero matching tests is not a pass); Faults before/after successor start, lost external acknowledgment and backup rollback produce at most one successor and no duplicated effect, reset safety budget or implicit resume; pacing estimates refresh best-effort. Mutation: release unknown predecessor ownership makes the test fail at the fake provider boundary.'
    unmatched:
      - 'What the test itself contains, which its PASS line does not show: faults before and after successor start, a lost external acknowledgment and a backup rollback give at most one successor and no duplicated effect, reset safety budget or implicit resume; pacing estimates refresh best-effort'
      - 'Mutation, not run by this command: release unknown predecessor ownership; the test must fail at the fake provider boundary'
  - id: F1
    class: model
    target: 'Does check I1 catch the faults that its words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check I1: Mutation: release unknown predecessor ownership makes the test fail at the fake provider boundary. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
  - id: F2
    class: model
    target: 'Do checks 1, 2 and 3 catch the faults that their words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check 1: mutation: retry publication with a fresh logical effect key — the named test must fail. Check 2: mutation: skip the executor generation check — the named test must fail. Check 3: mutation: reset cumulative spend when the process is recreated — the named test must fail. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
---

# Brief 04 — Qualify restored execution against ownership and external effects

> **Requested amendment — 25 October 2026:** the [desk-instance contract](../../proposals/non-ci-architecture/30-desk-instances-and-rolling-replacement.md) and the Task/Verify additions below amend this unfinished delivery. Earlier singleton/sequential source accounts remain history; unchanged acceptance and gates remain.


## Context

files: `workflow/executionqualification/` (planned), `workflow/testdata/executionqualification/` (planned), `workflow/testdata/mutations.json` (planned), `docs/reports/agent-execution/recovery.md` (planned). All new paths are implementation deliverables. Include a changelog fragment and module/path-trigger changes where the implementation needs them.

single-point-of-failure: current-owner check at effect admission — backed by unresolved-operation reservations in coordination and provider revision/idempotency preconditions where supported.

facts: As inspected on 2026-10-16 at main `ec8d77e56627a7c2269f3d143ef6a31f3e41bd02`: workflow is absent at the source baseline. graph-execution/21 and /25 must deliver the real controller and publication path first; /04 recovery, /16 incarnation and /19 PostgreSQL remain their inherited dependencies. The qualification package is a test consumer of those implementations, not another controller, effect ledger or claim store.

Contract-consumption: agent-execution/02 supplies prepared-environment receipt and workspace-port types exercised here.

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

1. Build a bounded integration fixture around the implemented controller, supervisor and publication code with disposable PostgreSQL and an injected fake forge. Test setup provisions only its own synthetic database; ignore ambient DSNs and provider credentials, refuse non-fixture endpoints, and require no cluster or model network access. Do not substitute hand-built scheduling logic.
2. Inject faults after effect intent, after fake-provider commit but before acknowledgment, during cancellation, and during workspace/process restoration. Assert one stable logical operation with reconciliation or explicit hold; delivery retries cannot mint a second effect. Count calls at the fake-provider boundary, not by reading only a local success row.
3. Restore an old generation/incarnation and preserve paused/waiting state and cumulative usage. Bypass the upper controller, then require the role executor to reject a stale external action. Test missing workspace/session state, unsupported process continuity and unconfirmed stop; no new admission, replacement or budget reset is inferred.
4. Add executable mutations for each named failure, run the inherited recovery/conformance suites and retain a scrubbed report with exact subject, DB/profile versions, command results and limitations. This proves the fixture backend only; provider fencing and live profile activation stay separately qualified.

- **Instance amendment:** Add overlapping replacement to existing real supervisor/executor recovery fixtures. A durable predecessor admission barrier permits a distinct successor to start unrelated claimed work while the old assignment drains; unknown old attempt/effect retains its claim/reservation. Same-instance restart and fencing remain strict. Conversation/process continuity is never inferred from files.

## Interface contract

A pinned caller/invocation, profile and externally validated ownership enter. Typed observations, preparation/qualification references and explicit unknowns leave with that identity. A receipt, restored session or healthy environment grants no scheduling, provider-write or acceptance authority. Unsupported mandatory semantics refuse; no silent model, backend or fresh-session fallback.

## Verify

These named tests, fixtures and mutations are deliverables of this brief; they have not been run at authoring time. Each row must exercise the production path and fail under its named mutation, rather than merely checking a file exists. Reports use the resulting evidence; independent review owns design adequacy. The consumer row runs on the delivery branch against its pre-merge base; post-merge verification uses that retained branch/base, not an empty main-to-main diff.


## Pre-mortem and dispatch checks

The plausible wrong deliveries are precisely the mutations listed in Verify. Each must turn its named row red and the unmodified production flow green. The implementation records its executable mutation command/map entry beside the test so a non-implementer can repeat it. In particular, bypass the upper validation layer where the row names an independent lower control. Source baseline, declared consumers, module visibility, risk answers and M sizing were checked at authoring; design adequacy and report interpretation remain review-only. Recheck them at pickup rather than treating this dated inventory as current runtime proof.

## Evidence

<!-- Independent verifier appends exact command, exit, named result, subject/environment and date. -->

## Review

Gate: model. Review exact-subject evidence, compatibility, independent failure controls and cross-component flow. Implementation verification grants no live activation or merge authority.
