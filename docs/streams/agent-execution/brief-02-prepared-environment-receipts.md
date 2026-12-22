---
brief: "assay:assay:agent-execution:02"
title: "Prepared-environment receipts and reusable workspace port"
why: "Starting a healthy process in the wrong repository or with incomplete tools wastes work and produces misleading evidence. An explicit preparation result lets callers establish readiness before launch."
wave: 2
depends: ["agent-execution/01"]
unblocks: ["agent-execution/03", "agent-execution/06", "agent-execution/07"]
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
consumers: ["loopadmin/workspace: fixed-here", "loopadmin/runner: fixed-here (exports DecodeStrict and CheckPreservation for reuse)", "loopadmin/supervisor: follow-up agent-execution/03", "workflow/executionqualification: follow-up agent-execution/04", "loopadmin/adapters/axcompat: follow-up agent-execution/06", "workflow/workspace: out-of-scope (candidate freeze and acceptance remain graph-execution/23 and /28)"]
version: 4
id: "d3782f80-bb6f-4b7d-9ed5-36994224e9d9"
---

# Brief 02 — Prepared-environment receipts and reusable workspace port

> **Requested amendment — 25 October 2026:** the [desk-instance contract](../../proposals/non-ci-architecture/30-desk-instances-and-rolling-replacement.md) and the Task/Verify additions below amend this unfinished delivery. Earlier singleton/sequential source accounts remain history; unchanged acceptance and gates remain.


## Context

files: `spec/prepared-environment-v1.md` (planned), `schemas/prepared-environment-v1.json` (planned), `loopadmin/workspace/` (planned), `loopadmin/testdata/workspace/` (planned), `loopadmin/testdata/mutations.json`, `loopadmin/README.md` — All new paths are implementation deliverables. Include a changelog fragment and module/path-trigger changes where the implementation needs them.

single-point-of-failure: readiness receipt validation — backed by the workspace adapter checking actual revision/configuration and supervisor current-authority checks in /03.

facts: As inspected on 2026-10-16 at main `ec8d77e56627a7c2269f3d143ef6a31f3e41bd02`: LaunchRequest.Workspace is currently a string reference. loopadmin/workspace does not exist. The runtime-resource-v1 schema covers five non-Git resource classes; it does not authorize Git workspace deletion. Existing candidate references belong to graph-execution/28 and are consumed by /23.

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

1. Define the prepared-environment receipt schema and pure Go types: caller/invocation, owner incarnation/generation reference, allocation/repository/exact revisions, recipe/tool/skill versions and harness-component bundle digest, optional image digest, approved writable paths, effective tool/network policy references, outcome, validation provenance and artifacts. Keep secrets out. Candidate/acceptance identities are opaque references validated by their existing caller owner, not new domain types.
2. Implement a small preparation/reconcile/validate port and deterministic orchestration over injected resource/Git adapters. No direct subprocess, network, new store, Git engine or maintenance scheduler. Ready requires effective configuration to match every mandatory input; fake adapters exercise the same production validator. Keep schemas and code covered by positive and drift-negative tests.
3. Persist/recover receipt references through caller-owned storage interfaces. Rebinding a cached environment to a new invocation requires current authorization, policy, identity and actual revision checks. Partial/unknown preparation is reconciled before retry. File restoration must not re-clone over unpublished changes.
4. Preserve existing retention/release ownership. A missing receipt, expired TTL or unknown allocation never authorizes deletion; this port emits a typed hold or delegates to the existing retirement owner. Add named flow and negative tests with executable mutations and document compatibility and changelog.

- **Instance amendment:** Bind reusable preparation and workspace readiness to instance/generation where execution-specific; one compatible shared cell preparation may be reused but writable instance workspaces stay separate. A successor gets its own retained workspace binding, and any allowed file/session restoration preserves the source subject and explicit capabilities.

## Interface contract

A pinned caller/invocation, profile and externally validated ownership enter. Typed observations, preparation/qualification references and explicit unknowns leave with that identity. A receipt, restored session or healthy environment grants no scheduling, provider-write or acceptance authority. Unsupported mandatory semantics refuse; no silent model, backend or fresh-session fallback.

## Verify

These named tests, fixtures and mutations are deliverables of this brief; they have not been run at authoring time. Each row must exercise the production path and fail under its named mutation, rather than merely checking a file exists. Reports use the resulting evidence; independent review owns design adequacy. The consumer row runs on the delivery branch against its pre-merge base; post-merge verification uses that retained branch/base, not an empty main-to-main diff.

| # | Class | Command | Expect |
|---|---|---|---|
| 1 | check:ci +flow +mutation +dereference | `(cd loopadmin && execution_out=$(mktemp) && trap 'rm -f "$execution_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestPreparedEnvironmentReadyFlow$" ./... > "$execution_out" && grep -q -- "--- PASS: TestPreparedEnvironmentReadyFlow " "$execution_out")` | exit 0; named PASS; request through preparation port returns ready only for exact revisions, recipe and effective policy; mutation: skip effective repository revision validation — the named test must fail |
| 2 | check:ci +flow +mutation | `(cd loopadmin && execution_out=$(mktemp) && trap 'rm -f "$execution_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestPreparedEnvironmentReuseAndPartialFailure$" ./... > "$execution_out" && grep -q -- "--- PASS: TestPreparedEnvironmentReuseAndPartialFailure " "$execution_out")` | exit 0; named PASS; changed invocation/policy requires rebinding; partial preparation and uncertain release preserve unpublished files; mutation: reuse a ready receipt without checking current policy — the named test must fail |
| 3 | check:ci +flow +mutation | `(cd loopadmin && execution_out=$(mktemp) && trap 'rm -f "$execution_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestPreparedEnvironmentSchemaAndSecrets$" ./... > "$execution_out" && grep -q -- "--- PASS: TestPreparedEnvironmentSchemaAndSecrets " "$execution_out")` | exit 0; named PASS; schema drift, wrong invocation/allocation and credential-bearing receipt data fail with sanitized errors; mutation: omit credential exclusion on a nested receipt field — the named test must fail |
| 4 | check:ci | `git merge-base --is-ancestor f5d9e0a570619970e1be8173a110fbfce3ac23ab HEAD && o=$(mktemp) && trap 'rm -f "$o"' 0 && statusgen --root . --consumers --brief agent-execution/02 --delivery f5d9e0a570619970e1be8173a110fbfce3ac23ab --base 2af225dad6ad798435fb5d595745bc3fffc6da77 > "$o" 2>&1 && grep -F -e 'summary: 5 corroborated, 0 disproved, 1 unchecked,' "$o" && test "$(grep -c -F -e '  CORROBORATED  loopadmin/workspace: fixed-here' -e '  CORROBORATED  loopadmin/runner: fixed-here' -e '  CORROBORATED  loopadmin/supervisor: follow-up agent-execution/03' -e '  CORROBORATED  workflow/executionqualification: follow-up agent-execution/04' -e '  CORROBORATED  loopadmin/adapters/axcompat: follow-up agent-execution/06' -e '  UNCHECKED     workflow/workspace: out-of-scope' "$o")" -eq 6` | exit 0; HEAD contains the delivery merge f5d9e0a5 (PR #7866), and the consumers check runs over that merge against its first parent 2af225da, the pre-merge base; summary 5 corroborated, 0 disproved, 1 unchecked; the two fixed-here sites (loopadmin/workspace, loopadmin/runner) are touched by the delivery diff and the three follow-up references (agent-execution/03, /04, /06) corroborate; the workflow/workspace out-of-scope judgment remains UNCHECKED and reviewer-owned; PRODUCER-DELIVERY stays COULD-NOT-CHECK, so completeness is not proved |
| I1 | check +flow +mutation | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && cd loopadmin && GOWORK=off go test -count=1 -v ./runner/... -run '^TestDeskWorkspaceBinding$' > "$o" 2>&1 && grep -F -- '--- PASS: TestDeskWorkspaceBinding ' "$o")` | Named test executes (zero matching tests is not a pass); Two same-role instances reuse compatible cell preparation without sharing writable workspaces; swapped instance readiness and unsupported continuity refuse. Mutation: use the role workspace for both instances makes the test fail. |

## Pre-mortem and dispatch checks

The plausible wrong deliveries are precisely the mutations listed in Verify. Each must turn its named row red and the unmodified production flow green. The implementation records its executable mutation command/map entry beside the test so a non-implementer can repeat it. In particular, bypass the upper validation layer where the row names an independent lower control. Source baseline, declared consumers, module visibility, risk answers and M sizing were checked at authoring; design adequacy and report interpretation remain review-only. Recheck them at pickup rather than treating this dated inventory as current runtime proof.

## Evidence

<!-- Independent verifier appends exact command, exit, named result, subject/environment and date. -->

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `(cd loopadmin && execution_out=$(mktemp) && trap 'rm -f "$execution_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestPreparedEnvironmentReadyFlow$" ./... > "$execution_out" && grep -q -- "--- PASS: TestPreparedEnvironmentReadyFlow " "$execution_out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-01 | assay-verifier-app[bot] @ afc01d2f9a24 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `(cd loopadmin && execution_out=$(mktemp) && trap 'rm -f "$execution_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestPreparedEnvironmentReuseAndPartialFailure$" ./... > "$execution_out" && grep -q -- "--- PASS: TestPreparedEnvironmentReuseAndPartialFailure " "$execution_out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-01 | assay-verifier-app[bot] @ afc01d2f9a24 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `(cd loopadmin && execution_out=$(mktemp) && trap 'rm -f "$execution_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestPreparedEnvironmentSchemaAndSecrets$" ./... > "$execution_out" && grep -q -- "--- PASS: TestPreparedEnvironmentSchemaAndSecrets " "$execution_out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-01 | assay-verifier-app[bot] @ afc01d2f9a24 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| I1 | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && cd loopadmin && GOWORK=off go test -count=1 -v ./runner/... -run '^TestDeskWorkspaceBinding$' > "$o" 2>&1 && grep -F -- '--- PASS: TestDeskWorkspaceBinding ' "$o")` | pass exit=0 sandbox=container-netns | sha256:131d83f14aa4 | 2026-12-01 | assay-verifier-app[bot] @ afc01d2f9a24 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:1fc3789db683ef830a08b305c7d0f0d2c8f594b89bc29c40177e387cde2e231e
Container-Image: sha256:5cc2c4576396265dd709999e3d87a8293a6b2192816ba53d5efc15b1d1092228
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7943 run=d9c11607a11ffff2e37411c7ef7223baf304db39de08057515ddb2dcad115795 source=afc01d2f9a2450a9ae6bbafa67fe36e7640178ff brief=docs/streams/agent-execution/brief-02-prepared-environment-receipts.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=d9c11607a11ffff2e37411c7ef7223baf304db39de08057515ddb2dcad115795 source=afc01d2f9a2450a9ae6bbafa67fe36e7640178ff tree=sha256:1fc3789db683ef830a08b305c7d0f0d2c8f594b89bc29c40177e387cde2e231e witness=sha256:6dfb1d84d07a5b5a55a06080dc3229ec0735a62ef1b9aa904252ae37c8cc48ec opened=2026-12-01T01:52:18Z closed=2026-12-01T01:54:31Z before=receipt after=check-verifier

### Non-implementer verifier run, 2026-12-01, merged main at afc01d2f9a24

The witness block above is the closed container-netns admission bracket, kept byte for byte. `statusgen verifyrun --bracket-digest` on the witness file reported `verdict=match` (bracket line 11, header line 1, `span-lines=tree-digest:1,container-image:1,attestation:1`).

- **Delivery.** PR #7866, merge commit f5d9e0a570619970e1be8173a110fbfce3ac23ab. Its first parent 2af225dad6ad798435fb5d595745bc3fffc6da77 is the pre-merge base and its second parent d5c1de3698eb2f26dd35806003e556d8fb100521 is the branch head. The brief is unchanged between that branch head and afc01d2f9a24. `deskpathguard rederive` reports 5 rows, all from base, none author-added.
- **Environment.** Image verify-runner v1.0.96 (digest above) with statusgen v1.0.96 and go1.27.4 linux/arm64 inside it, under `--network none --read-only` on the OrbStack engine of a darwin-arm64 host. The module cache came from the open step, mounted read-only with GOPROXY=off and GOTOOLCHAIN=local. KUBECONFIG=/dev/null. Host: git 2.56.1, statusgen v1.0.96.
- **Rows 1, 2, 3 and I1** are the four rows of the witness above, selected with `--rows 1,2,3,I1`. Each passed with exit 0, and each command's own grep checks for its named `--- PASS:` line, so a run that matched zero tests would have failed.
- **Row 4** was kept out of the container run by that `--rows` selection. It is recorded below as could-not-run.
- **Close step.** The first `--close-bracket`, run from a scratch working directory, refused with "the receipt admits brief docs/streams/agent-execution/brief-02-prepared-environment-receipts.md, but this run's brief is docs/streams/agent-execution/brief-02-prepared-environment-receipts.md" and appended nothing. That is the cwd-relative path resolution tracked in medici-finance/assay#5182. The same command, run from inside the verifier home, closed the bracket.

| # | Command | Expected | Observed | Date | Runner |
|---|---------|----------|----------|------|--------|
| 4 | `statusgen --consumers --brief agent-execution/02 --base $(git merge-base origin/main HEAD)` | exit 0; declared implementation sites and follow-up references corroborate; out-of-scope judgments remain UNCHECKED and reviewer-owned; completeness is not proved | could-not-run (check-definition). The row is check:ci, and the darwin host has no network sandbox. The container lane carries no git metadata for the merge-base. The authored command is also branch-relative: on merged main, merge-base origin/main HEAD equals HEAD, so the diff is empty. The brief's own Verify preamble says post-merge verification uses the retained branch and base "not an empty main-to-main diff", and the row carries no --delivery/--base binding for that. Supplemental probe S1 below shows exit 2 with COULD-NOT-CHECK for the authored command. The cause class is tracked in medici-finance/assay#6099 | 2026-12-01 | assay-verifier-app[bot] @ afc01d2f9a24 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |

The supplemental observations below get no acceptance credit and discharge no Verify row. They were run by hand on the host, in a scratch shared clone of the checkout base detached at afc01d2f9a24, outside the verifier home, in the declared verifier Git environment.

| Probe | Command | Observed | Date | Runner |
|-------|---------|----------|------|--------|
| S1 (row 4 as authored) | `statusgen --consumers --brief agent-execution/02 --base $(git merge-base origin/main HEAD)`, with origin/main set to afc01d2f9a24 | exit 2. "COULD-NOT-CHECK: assay:assay:agent-execution:02 is not in the diff against afc01d2f9a2450a9ae6bbafa67fe36e7640178ff, so this run carries no evidence about its claims" | 2026-12-01 | assay-verifier-app[bot] @ afc01d2f9a24 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| S2 (row 4 bound to the delivery) | `statusgen --consumers --brief agent-execution/02 --delivery f5d9e0a570619970e1be8173a110fbfce3ac23ab --base 2af225dad6ad798435fb5d595745bc3fffc6da77` | exit 0. "summary: 5 corroborated, 0 disproved, 1 unchecked". The two fixed-here sites (loopadmin/workspace, loopadmin/runner) and the three follow-ups (agent-execution/03, /04, /06) are CORROBORATED. workflow/workspace out-of-scope is UNCHECKED. It also printed "PRODUCER-DELIVERY: COULD-NOT-CHECK" | 2026-12-01 | assay-verifier-app[bot] @ afc01d2f9a24 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| M1 (row 1 mutation) | apply the loopadmin mutation map entry for TestPreparedEnvironmentReadyFlow (port.go: the repositories check forced true), then run the row 1 test | exit 1; "--- FAIL: TestPreparedEnvironmentReadyFlow"; "wrong effective revision: got ready, want not-ready on repositories". Restored afterwards | 2026-12-01 | assay-verifier-app[bot] @ afc01d2f9a24 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| M2 (row 2 mutation) | apply the map entry for TestPreparedEnvironmentReuseAndPartialFailure (port.go: the prior-policy comparison deleted), then run the row 2 test | exit 1; "--- FAIL: TestPreparedEnvironmentReuseAndPartialFailure"; "changed policy: got ready applies=1, want a rebind to ready". Restored afterwards | 2026-12-01 | assay-verifier-app[bot] @ afc01d2f9a24 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| M3 (row 3 mutation) | apply the map entry for TestPreparedEnvironmentSchemaAndSecrets (receipt.go: the pointer branch of credentialPath returns empty), then run the row 3 test | exit 1; "--- FAIL: TestPreparedEnvironmentSchemaAndSecrets"; "inputs.restore.source.id: got nil, want ErrCredential". Restored afterwards | 2026-12-01 | assay-verifier-app[bot] @ afc01d2f9a24 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| M4 (row I1 mutation) | apply the map entry for TestDeskWorkspaceBinding (port.go: the workspace key drops the instance id and generation), then run the row I1 test in ./runner/... | exit 1; "--- FAIL: TestDeskWorkspaceBinding"; "instance w2: prepared-environment: receipt does not belong to this binding: receipt.inputs.instance". Restored afterwards | 2026-12-01 | assay-verifier-app[bot] @ afc01d2f9a24 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |

Each of M1 to M4 failed in its named test body ("--- FAIL" line), not at build time. After each restore, git status in the scratch clone was clean.

**Risk-bearing values.** The brief's risk metadata is all `no`, and it is not irreversible. Enumeration covered the non-test files of the delivery diff 2af225dad6ad..f5d9e0a570 (loopadmin/workspace port and receipt code, the runner request and execution-profile additions, and the prepared-environment v1 schema).

- **Enumerated.**
  - Version = "prepared-environment/v1" @ loopadmin/workspace/receipt.go:29, plus the schema's matching `const` @ schemas/prepared-environment-v1.json:10
  - revision = `^([0-9a-f]{40}|[0-9a-f]{64})$` @ loopadmin/workspace/receipt.go:209, plus the matching schema pattern @ schemas/prepared-environment-v1.json:60
  - digest = `^sha256:[0-9a-f]{64}$` @ loopadmin/workspace/receipt.go:210, plus the matching schema pattern @ schemas/prepared-environment-v1.json:19
  - the instance workspace key = Cell + "/" + Role + "/" + ID + "#" + Generation @ loopadmin/workspace/port.go:118
  - the writable-path schema pattern = `^[^\\]*$` @ schemas/prepared-environment-v1.json:128
  - the closed sets Outcome {unknown, partial, not-ready, ready}, Result {match, mismatch} and Presence {none, present, unknown}, and the five HoldReason strings. These are labels and need no derivation.
- **Ranked.** Every entry can be undone by an edit and a release.
  - The workspace key ranks first. If it is wrong, two instances share one writable workspace, which is the isolation failure the instance amendment forbids.
  - The revision and digest patterns rank next. If either is loose, "ready" could bind to an abbreviated or ambiguous revision or digest.
  - The version constant and the closed label sets rank last.
- **Derived.**
  - RISK-VALUE: DERIVED — workspace key = Cell + "/" + Role + "/" + ID + "#" + Generation @ loopadmin/workspace/port.go:118 — the instance amendment says writable instance workspaces stay separate and that a successor gets its own retained workspace binding. Including the instance id separates same-role instances, and including the generation gives a successor its own binding. Probe M4 shows that dropping both makes TestDeskWorkspaceBinding refuse the swapped instance.
  - RISK-VALUE: DERIVED — revision = `^([0-9a-f]{40}|[0-9a-f]{64})$` @ loopadmin/workspace/receipt.go:209 — Git object names are 40 lowercase hex characters under SHA-1 and 64 under SHA-256, and Git prints them in lowercase. Accepting only those full lengths enforces the brief's "exact revisions" (Task 1) and refuses abbreviated names. The schema pattern at line 60 is identical.
  - RISK-VALUE: DERIVED — digest = `^sha256:[0-9a-f]{64}$` @ loopadmin/workspace/receipt.go:210 — a SHA-256 digest is 256 bits, which is 64 hex characters, and `sha256:` is the algorithm prefix that the repo's other contracts use. The schema pattern at line 19 is identical.

**Attempts.** The verifier is claude-opus-5-5 (strong tier), admitted under Verification-Attestation medici-finance/assay#7943.

- **Attempt 1** (the admitted container bracket, started 2026-12-01T01:52:18Z, finished 2026-12-01T01:54:31Z, rows_run 4): credited. At run time, `statusgen verifyrun --bracket-digest --witness <file> --credit --source afc01d2f9a2450a9ae6bbafa67fe36e7640178ff` on the scratch witness file printed `verdict=match` and then `credit=could-not-check: --credit needs a --witness file inside a git work tree; <scratch witness file> is not in one` (exit 2), so the run first recorded the attempt as uncredited. After landing, the same command with this brief as the witness, on a clean checkout of the Evidence branch at 734280699fba, printed `bracket=L99 header=L89 witness=sha256:6dfb1d84d07a5b5a55a06080dc3229ec0735a62ef1b9aa904252ae37c8cc48ec recorded=sha256:6dfb1d84d07a5b5a55a06080dc3229ec0735a62ef1b9aa904252ae37c8cc48ec verdict=match span-lines=tree-digest:1,container-image:1,attestation:1 credit=credited` (exit 0). The disposition is corrected to credited.

Probes S1, S2 and M1 to M4 are supplemental observations. They are not acceptance attempts and carry no credit.

rows_passed=4 rows_total=5

**VERIFY: BLOCKED** — 4 of 5 rows pass at afc01d2f9a24 in the network-off container bracket (rows 1, 2, 3 and I1), and each row's named mutation turns its test red. No acceptance obligation was observed to fail. Row 4 (consumers) could not run: it is check:ci, it is branch-relative with an empty diff on merged main, and it has no --delivery/--base binding (check-definition, medici-finance/assay#6099). The status is unchanged.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `(cd loopadmin && execution_out=$(mktemp) && trap 'rm -f "$execution_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestPreparedEnvironmentReadyFlow$" ./... > "$execution_out" && grep -q -- "--- PASS: TestPreparedEnvironmentReadyFlow " "$execution_out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-03 | assay-verifier-app[bot] @ d78ad5a18857 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `(cd loopadmin && execution_out=$(mktemp) && trap 'rm -f "$execution_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestPreparedEnvironmentReuseAndPartialFailure$" ./... > "$execution_out" && grep -q -- "--- PASS: TestPreparedEnvironmentReuseAndPartialFailure " "$execution_out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-03 | assay-verifier-app[bot] @ d78ad5a18857 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `(cd loopadmin && execution_out=$(mktemp) && trap 'rm -f "$execution_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestPreparedEnvironmentSchemaAndSecrets$" ./... > "$execution_out" && grep -q -- "--- PASS: TestPreparedEnvironmentSchemaAndSecrets " "$execution_out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-03 | assay-verifier-app[bot] @ d78ad5a18857 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| I1 | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && cd loopadmin && GOWORK=off go test -count=1 -v ./runner/... -run '^TestDeskWorkspaceBinding$' > "$o" 2>&1 && grep -F -- '--- PASS: TestDeskWorkspaceBinding ' "$o")` | pass exit=0 sandbox=container-netns | sha256:131d83f14aa4 | 2026-12-03 | assay-verifier-app[bot] @ d78ad5a18857 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:86aa8e022f83ca98c8f920a5b263a57422d6931127686fdd0233dda5adf16dea
Container-Image: sha256:4fb5caeee10f1c289d315dffd3b2e0fb62b169c25439ac4b614418a5d547a42b
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#8266 run=dd0eb284a0f952bff46f98c99f63f98ea7299884ca00b610eff9f1d5828ad0a4 source=d78ad5a18857a78fb9aee62c7f746e8f02b564f1 brief=docs/streams/agent-execution/brief-02-prepared-environment-receipts.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=dd0eb284a0f952bff46f98c99f63f98ea7299884ca00b610eff9f1d5828ad0a4 source=d78ad5a18857a78fb9aee62c7f746e8f02b564f1 tree=sha256:86aa8e022f83ca98c8f920a5b263a57422d6931127686fdd0233dda5adf16dea witness=sha256:7b92ec1de7579446fb45250834d11e7a75a6d9ac5efc77af6607544ca44a9720 opened=2026-12-03T16:57:13Z closed=2026-12-03T16:58:33Z before=receipt after=check-verifier

### Non-implementer verifier run, 2026-12-03, merged main at d78ad5a18857

The witness block above is the closed container-netns admission bracket, kept byte for byte. `statusgen verifyrun --bracket-digest` on the witness file reported `verdict=match` (bracket line 11, header line 1, `span-lines=tree-digest:1,container-image:1,attestation:1`).

- **Delivery.** PR #7866, merge commit f5d9e0a570619970e1be8173a110fbfce3ac23ab, an ancestor of d78ad5a18857. Its first parent 2af225dad6ad798435fb5d595745bc3fffc6da77 is the pre-merge base and its second parent d5c1de3698eb2f26dd35806003e556d8fb100521 is the branch head. Since the previous pass source afc01d2f9a24, the workspace package, the runner package and the prepared-environment schema are unchanged; the loopadmin changes in that range are in the mutation tool, the process package, the mutation map and one line of the mutation-gate paragraph in loopadmin/README.md. `deskpathguard rederive` reports 5 rows, all from base, none author-added.
- **Environment.** Image verify-runner v1.0.97 (digest above) with statusgen v1.0.97, go1.27.4 linux/arm64 and git 2.56.1 inside it, under `--network none --read-only` on the OrbStack engine of a darwin-arm64 host, the home mounted read-only. The module cache came from the open step into a new empty directory, mounted read-only with GOPROXY=off and GOTOOLCHAIN=local. KUBECONFIG=/dev/null. Host: statusgen v1.0.97, go1.27.4 darwin/arm64, git configuration isolated per the declared verifier Git environment.
- **Rows 1, 2, 3 and I1** are the four rows of the witness above, selected with `--rows 1,2,3,I1`. Each passed with exit 0, and each command's own grep checks for its named `--- PASS:` line, so a run that matched zero tests would have failed.
- **Row 4** was kept out of the container run by that `--rows` selection, because the container lane has no git metadata for the home. The disjoint host run `statusgen verifyrun --rows 4 --dry-run` refused it as could-not-run, recorded below.

| # | Command | Expected | Observed | Date | Runner |
|---|---------|----------|----------|------|--------|
| 4 | `statusgen --consumers --brief agent-execution/02 --base $(git merge-base origin/main HEAD)` | exit 0; declared implementation sites and follow-up references corroborate; out-of-scope judgments remain UNCHECKED and reviewer-owned; completeness is not proved | could-not-run (check-definition). The host run `statusgen verifyrun --rows 4 --dry-run` exited 2 and printed "check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses unshare --net, a Linux facility, and this host is darwin". The container lane carries no git metadata for the merge-base. The authored command is also branch-relative: on merged main, merge-base origin/main HEAD equals HEAD, so the diff is empty (probe S1). The brief's Verify preamble says post-merge verification uses the retained branch and base, "not an empty main-to-main diff", and the row carries no --delivery/--base binding for that. Row blocker medici-finance/assay#7946; cause class medici-finance/assay#6099 | 2026-12-03 | assay-verifier-app[bot] @ d78ad5a18857 (on-behalf-of human:ian) (forge-identity) |

The supplemental observations below get no acceptance credit and discharge no Verify row. They ran on the host at d78ad5a18857 in the declared verifier Git environment, without a network sandbox: S1 and S2 read the verifier home, and M1 to M4 ran in a scratch copy of the loopadmin and perfrec trees exported with git archive, outside the home, with GOPROXY=off. The home was clean after each.

| Probe | Command | Observed | Date | Runner |
|-------|---------|----------|------|--------|
| S1 (row 4 as authored) | `statusgen --consumers --brief agent-execution/02 --base $(git merge-base origin/main HEAD)` | exit 2. "COULD-NOT-CHECK: assay:assay:agent-execution:02 is not in the diff against d78ad5a18857a78fb9aee62c7f746e8f02b564f1, so this run carries no evidence about its claims" | 2026-12-03 | assay-verifier-app[bot] @ d78ad5a18857 (on-behalf-of human:ian) (forge-identity) |
| S2 (row 4 bound to the delivery) | `statusgen --consumers --brief agent-execution/02 --delivery f5d9e0a570619970e1be8173a110fbfce3ac23ab --base 2af225dad6ad798435fb5d595745bc3fffc6da77` | exit 0. "summary: 5 corroborated, 0 disproved, 1 unchecked". The two fixed-here sites (loopadmin/workspace, loopadmin/runner) and the three follow-ups (agent-execution/03, /04, /06) are CORROBORATED. workflow/workspace out-of-scope is UNCHECKED. It also printed "PRODUCER-DELIVERY: COULD-NOT-CHECK" | 2026-12-03 | assay-verifier-app[bot] @ d78ad5a18857 (on-behalf-of human:ian) (forge-identity) |
| M1 (row 1 mutation) | `GOWORK=off go run ./mutate -map testdata/mutations.json -test TestPreparedEnvironmentReadyFlow`, in the loopadmin copy | exit 0; "KILLED TestPreparedEnvironmentReadyFlow (agent-execution/02 row 1: skip the effective repository revision validation)" | 2026-12-03 | assay-verifier-app[bot] @ d78ad5a18857 (on-behalf-of human:ian) (forge-identity) |
| M2 (row 2 mutation) | the same tool with `-test TestPreparedEnvironmentReuseAndPartialFailure` | exit 0; "KILLED ... (agent-execution/02 row 2: reuse a ready receipt without checking current policy)" | 2026-12-03 | assay-verifier-app[bot] @ d78ad5a18857 (on-behalf-of human:ian) (forge-identity) |
| M3 (row 3 mutation) | the same tool with `-test TestPreparedEnvironmentSchemaAndSecrets` | exit 0; "KILLED ... (agent-execution/02 row 3: omit credential exclusion on a nested (pointer) field)" | 2026-12-03 | assay-verifier-app[bot] @ d78ad5a18857 (on-behalf-of human:ian) (forge-identity) |
| M4 (row I1 mutation) | the same tool with `-test TestDeskWorkspaceBinding` | exit 0; "KILLED TestDeskWorkspaceBinding (agent-execution/02 row I1: use the role workspace for both instances)" | 2026-12-03 | assay-verifier-app[bot] @ d78ad5a18857 (on-behalf-of human:ian) (forge-identity) |

The mutation tool builds an unmutated control copy first, applies the one map replacement, and counts a mutant as killed only when the named test fails; a mutant that does not compile is reported as an error, not a kill.

**Risk-bearing values.** The brief's risk metadata is all `no`, and it is not irreversible. Enumeration covered the non-test files of the delivery diff 2af225dad6ad..f5d9e0a570 (loopadmin/workspace port and receipt code, the runner request and execution-profile additions, and the prepared-environment v1 schema), re-read at d78ad5a18857, where those files are unchanged from the previous pass.

- **Enumerated.**
  - Version = "prepared-environment/v1" @ loopadmin/workspace/receipt.go:29, plus the schema's matching `const` @ schemas/prepared-environment-v1.json:10
  - revision = `^([0-9a-f]{40}|[0-9a-f]{64})$` @ loopadmin/workspace/receipt.go:209, plus the matching schema pattern @ schemas/prepared-environment-v1.json:60
  - digest = `^sha256:[0-9a-f]{64}$` @ loopadmin/workspace/receipt.go:210, plus the matching schema pattern @ schemas/prepared-environment-v1.json:19
  - the instance workspace key = Cell + "/" + Role + "/" + ID + "#" + Generation @ loopadmin/workspace/port.go:118
  - the writable-path schema pattern = `^[^\\]*$` @ schemas/prepared-environment-v1.json:128
  - the closed sets Outcome {unknown, partial, not-ready, ready}, Result {match, mismatch} and Presence {none, present, unknown}, and the five HoldReason strings. These are labels and need no derivation.
- **Ranked.** Every entry can be undone by an edit and a release.
  - The workspace key ranks first. If it is wrong, two instances share one writable workspace, which is the isolation failure the instance amendment forbids.
  - The revision and digest patterns rank next. If either is loose, "ready" could bind to an abbreviated or ambiguous revision or digest.
  - The version constant and the closed label sets rank last.
- **Derived.**
  - RISK-VALUE: DERIVED — workspace key = Cell + "/" + Role + "/" + ID + "#" + Generation @ loopadmin/workspace/port.go:118 — the instance amendment says writable instance workspaces stay separate and that a successor gets its own retained workspace binding. Including the instance id separates same-role instances, and including the generation gives a successor its own binding. Probe M4 shows that replacing it with the role-only key makes TestDeskWorkspaceBinding fail.
  - RISK-VALUE: DERIVED — revision = `^([0-9a-f]{40}|[0-9a-f]{64})$` @ loopadmin/workspace/receipt.go:209 — Git object names are 40 lowercase hex characters under SHA-1 and 64 under SHA-256, and Git prints them in lowercase. Accepting only those full lengths enforces the brief's "exact revisions" (Task 1) and refuses abbreviated names. The schema pattern at line 60 is identical.
  - RISK-VALUE: DERIVED — digest = `^sha256:[0-9a-f]{64}$` @ loopadmin/workspace/receipt.go:210 — a SHA-256 digest is 256 bits, which is 64 hex characters, and `sha256:` is the algorithm prefix that the repo's other contracts use. The schema pattern at line 19 is identical.

**Attempts.** The verifier is claude-opus-5-5 (strong tier), admitted under Verification-Attestation medici-finance/assay#8266.

- **Attempt 1** (started 2026-12-03T16:56:44Z, finished 2026-12-03T16:58:43Z, rows_run 5): the admitted container bracket for rows 1, 2, 3 and I1 (opened 16:57:13Z, closed 16:58:33Z) and the disjoint host run for row 4. Credited. At run time, `statusgen verifyrun --bracket-digest --witness <file> --credit --source d78ad5a18857a78fb9aee62c7f746e8f02b564f1` on the scratch witness file printed `verdict=match` and then `credit=could-not-check: --credit needs a --witness file inside a git work tree` (exit 2), so the run first recorded the attempt as uncredited. After landing, the same command with this brief as the witness, on a clean checkout of the Evidence branch at ca91760f98b7, printed `bracket=L166 header=L156 witness=sha256:7b92ec1de7579446fb45250834d11e7a75a6d9ac5efc77af6607544ca44a9720 recorded=sha256:7b92ec1de7579446fb45250834d11e7a75a6d9ac5efc77af6607544ca44a9720 verdict=match span-lines=tree-digest:1,container-image:1,attestation:1 credit=credited` for this bracket. It exited 1 because the earlier bracket at L99, bound to source afc01d2f9a24, reads `credit=not-credited`. The disposition is corrected to credited.

Probes S1, S2 and M1 to M4 are supplemental observations. They are not acceptance attempts and carry no credit.

rows_passed=4 rows_total=5

**VERIFY: BLOCKED** — 4 of 5 rows pass at d78ad5a18857 in the network-off container bracket (rows 1, 2, 3 and I1), and each row's named mutation is killed. No acceptance obligation was observed to fail. Row 4 (consumers) could not run: it is check:ci with no network sandbox on this host, it is branch-relative with an empty diff on merged main, and it has no --delivery/--base binding (check-definition, medici-finance/assay#7946). The status is unchanged.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `(cd loopadmin && execution_out=$(mktemp) && trap 'rm -f "$execution_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestPreparedEnvironmentReadyFlow$" ./... > "$execution_out" && grep -q -- "--- PASS: TestPreparedEnvironmentReadyFlow " "$execution_out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-14 | assay-verifier-app[bot] @ af683a2dfcd0 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `(cd loopadmin && execution_out=$(mktemp) && trap 'rm -f "$execution_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestPreparedEnvironmentReuseAndPartialFailure$" ./... > "$execution_out" && grep -q -- "--- PASS: TestPreparedEnvironmentReuseAndPartialFailure " "$execution_out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-14 | assay-verifier-app[bot] @ af683a2dfcd0 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `(cd loopadmin && execution_out=$(mktemp) && trap 'rm -f "$execution_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestPreparedEnvironmentSchemaAndSecrets$" ./... > "$execution_out" && grep -q -- "--- PASS: TestPreparedEnvironmentSchemaAndSecrets " "$execution_out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-14 | assay-verifier-app[bot] @ af683a2dfcd0 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| I1 | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && cd loopadmin && GOWORK=off go test -count=1 -v ./runner/... -run '^TestDeskWorkspaceBinding$' > "$o" 2>&1 && grep -F -- '--- PASS: TestDeskWorkspaceBinding ' "$o")` | pass exit=0 sandbox=container-netns | sha256:9e6b27639a29 | 2026-12-14 | assay-verifier-app[bot] @ af683a2dfcd0 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:96ab83aeaba40a753bec7729c75b8ec5f6bd703cb2ea58a39f4338863c9a709c
Container-Image: sha256:600a6ae0d9f4bf613099a962f732a39f3aea481941e12d8c04b0293cc282ba6b
Module-Cache: sha256:3c2a7f823efd8df887d5141dbbccf5a698b4f70a6e36342f82bb8cd7269fb1ed
Verification-Attestation: medici-finance/assay#8838 run=5e666395ff7f97a05695ee5c05585e32320a97de17060639c829e90499824128 source=af683a2dfcd041f36b9a0a210cb3e69009bdc867 brief=docs/streams/agent-execution/brief-02-prepared-environment-receipts.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=5e666395ff7f97a05695ee5c05585e32320a97de17060639c829e90499824128 source=af683a2dfcd041f36b9a0a210cb3e69009bdc867 tree=sha256:96ab83aeaba40a753bec7729c75b8ec5f6bd703cb2ea58a39f4338863c9a709c witness=sha256:27d6e91648390aa19bccb23f1625385b1d1c4507c840612909a28f547c99985a opened=2026-12-14T01:27:11Z closed=2026-12-14T01:27:47Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

### Non-implementer verifier run, 2026-12-14, merged main at af683a2dfcd0

The witness block above is the closed container-netns admission bracket, kept byte for byte. `statusgen verifyrun --bracket-digest` on the witness file reported `verdict=match` (bracket line 11, header line 1, `span-lines=tree-digest:1,container-image:1,attestation:1`).

- **Delivery.** PR #7866, merge commit f5d9e0a570619970e1be8173a110fbfce3ac23ab, an ancestor of af683a2dfcd0. Its first parent 2af225dad6ad798435fb5d595745bc3fffc6da77 is the pre-merge base and its second parent d5c1de3698eb2f26dd35806003e556d8fb100521 is the branch head. Since the previous pass source d78ad5a18857, the workspace package, the prepared-environment schema, its spec and the mutation map are unchanged; in the runner package only request_test.go changed.
- **Environment.** Image verify-runner v1.0.101 (digest above, the pinned v1.0.101 release reference, pulled by digest) with statusgen v1.0.101, go1.27.4 linux/arm64 and git 2.56.1 inside it, under `--network none --read-only --cap-drop ALL --security-opt no-new-privileges` as the host uid:gid on the OrbStack engine of a darwin-arm64 host, the home mounted read-only. The module cache came from the open step into a new empty directory, mounted read-only with GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly; build cache, HOME and TMPDIR were an exec tmpfs. KUBECONFIG=/dev/null. Host: statusgen v1.0.101, go1.27.4 darwin/arm64, git 2.56.1, git configuration isolated per the declared verifier Git environment.
- **Rows 1, 2, 3 and I1** are the four rows of the witness above, selected with `--rows 1,2,3,I1`. Each passed with exit 0, and each command's own grep checks for its named `--- PASS:` line, so a run that matched zero tests would have failed.
- **Row 4** was kept out of the container run by that `--rows` selection, because the container lane has no git metadata for the home and the authored command is branch-relative. The disjoint host run `statusgen verifyrun --rows 4 --dry-run`, made before the bracket opened, refused it as could-not-run, recorded below.

| # | Command | Expected | Observed | Date | Runner |
|---|---------|----------|----------|------|--------|
| 4 | `statusgen --consumers --brief agent-execution/02 --base $(git merge-base origin/main HEAD)` | exit 0; declared implementation sites and follow-up references corroborate; out-of-scope judgments remain UNCHECKED and reviewer-owned; completeness is not proved | could-not-run (check-definition). The host run `statusgen verifyrun --rows 4 --dry-run` exited 2 and printed "check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses unshare --net, a Linux facility, and this host is darwin". The container lane carries no git metadata for the merge-base. The authored command is also branch-relative: on merged main, merge-base origin/main HEAD equals HEAD, so the diff is empty (probe S1). The brief's Verify preamble says post-merge verification uses the retained branch and base, "not an empty main-to-main diff", and the row carries no --delivery/--base binding for that. Row blocker medici-finance/assay#7946 (open); cause class medici-finance/assay#6099 (open) | 2026-12-14 | assay-verifier-app[bot] @ af683a2dfcd0 (on-behalf-of human:ian) (forge-identity) |

The supplemental observations below get no acceptance credit and discharge no Verify row. They ran on the host at af683a2dfcd0 in the declared verifier Git environment, without a network sandbox, before the bracket opened: S1 and S2 read the verifier home, and M1 to M4 ran in a scratch copy of the loopadmin and perfrec trees exported with git archive, outside the home, with GOPROXY=off. The home was clean after each.

| Probe | Command | Observed | Date | Runner |
|-------|---------|----------|------|--------|
| S1 (row 4 as authored) | `statusgen --consumers --brief agent-execution/02 --base $(git merge-base origin/main HEAD)` | exit 2. "COULD-NOT-CHECK: assay:assay:agent-execution:02 is not in the diff against af683a2dfcd041f36b9a0a210cb3e69009bdc867, so this run carries no evidence about its claims" | 2026-12-14 | assay-verifier-app[bot] @ af683a2dfcd0 (on-behalf-of human:ian) (forge-identity) |
| S2 (row 4 bound to the delivery) | `statusgen --consumers --brief agent-execution/02 --delivery f5d9e0a570619970e1be8173a110fbfce3ac23ab --base 2af225dad6ad798435fb5d595745bc3fffc6da77` | exit 0. "summary: 5 corroborated, 0 disproved, 1 unchecked". The two fixed-here sites (loopadmin/workspace, loopadmin/runner) and the three follow-ups (agent-execution/03, /04, /06) are CORROBORATED. workflow/workspace out-of-scope is UNCHECKED. It also printed "PRODUCER-DELIVERY: COULD-NOT-CHECK" | 2026-12-14 | assay-verifier-app[bot] @ af683a2dfcd0 (on-behalf-of human:ian) (forge-identity) |
| M1 (row 1 mutation) | `GOWORK=off GOPROXY=off go run ./mutate -map testdata/mutations.json -test TestPreparedEnvironmentReadyFlow`, in the loopadmin copy | exit 0; "KILLED TestPreparedEnvironmentReadyFlow (agent-execution/02 row 1: skip the effective repository revision validation)" | 2026-12-14 | assay-verifier-app[bot] @ af683a2dfcd0 (on-behalf-of human:ian) (forge-identity) |
| M2 (row 2 mutation) | the same tool with `-test TestPreparedEnvironmentReuseAndPartialFailure` | exit 0; "KILLED TestPreparedEnvironmentReuseAndPartialFailure (agent-execution/02 row 2: reuse a ready receipt without checking current policy)" | 2026-12-14 | assay-verifier-app[bot] @ af683a2dfcd0 (on-behalf-of human:ian) (forge-identity) |
| M3 (row 3 mutation) | the same tool with `-test TestPreparedEnvironmentSchemaAndSecrets` | exit 0; "KILLED TestPreparedEnvironmentSchemaAndSecrets (agent-execution/02 row 3: omit credential exclusion on a nested (pointer) field)" | 2026-12-14 | assay-verifier-app[bot] @ af683a2dfcd0 (on-behalf-of human:ian) (forge-identity) |
| M4 (row I1 mutation) | the same tool with `-test TestDeskWorkspaceBinding` | exit 0; "KILLED TestDeskWorkspaceBinding (agent-execution/02 row I1: use the role workspace for both instances)" | 2026-12-14 | assay-verifier-app[bot] @ af683a2dfcd0 (on-behalf-of human:ian) (forge-identity) |

The mutation tool builds an unmutated control copy first, applies the one map replacement, and counts a mutant as killed only when the named test fails; a mutant that does not compile is reported as an error, not a kill.

**Risk-bearing values.** The brief's risk metadata is all `no`, and it is not irreversible. Enumeration covered the non-test files of the delivery diff 2af225dad6ad..f5d9e0a570 (loopadmin/workspace port and receipt code, the runner request and execution-profile additions, and the prepared-environment v1 schema), re-read at af683a2dfcd0, where those files are unchanged from the previous pass.

- **Enumerated.**
  - Version = "prepared-environment/v1" @ loopadmin/workspace/receipt.go:29, plus the schema's matching `const` @ schemas/prepared-environment-v1.json:10
  - revision = `^([0-9a-f]{40}|[0-9a-f]{64})$` @ loopadmin/workspace/receipt.go:209, plus the matching schema pattern @ schemas/prepared-environment-v1.json:60
  - digest = `^sha256:[0-9a-f]{64}$` @ loopadmin/workspace/receipt.go:210, plus the matching schema pattern @ schemas/prepared-environment-v1.json:19
  - the instance workspace key = Cell + "/" + Role + "/" + ID + "#" + Generation @ loopadmin/workspace/port.go:118
  - the writable-path schema pattern = `^[^\\]*$` @ schemas/prepared-environment-v1.json:128
  - the closed sets Outcome {unknown, partial, not-ready, ready}, Result {match, mismatch} and Presence {none, present, unknown}, and the five HoldReason strings. These are labels and need no derivation.
- **Ranked.** Every entry can be undone by an edit and a release.
  - The workspace key ranks first. If it is wrong, two instances share one writable workspace, which is the isolation failure the instance amendment forbids.
  - The revision and digest patterns rank next. If either is loose, "ready" could bind to an abbreviated or ambiguous revision or digest.
  - The version constant and the closed label sets rank last.
- **Derived.**
  - RISK-VALUE: DERIVED — workspace key = Cell + "/" + Role + "/" + ID + "#" + Generation @ loopadmin/workspace/port.go:118 — the instance amendment says writable instance workspaces stay separate and that a successor gets its own retained workspace binding. Including the instance id separates same-role instances, and including the generation gives a successor its own binding. Probe M4 shows that replacing it with the role-only key makes TestDeskWorkspaceBinding fail.
  - RISK-VALUE: DERIVED — revision = `^([0-9a-f]{40}|[0-9a-f]{64})$` @ loopadmin/workspace/receipt.go:209 — Git object names are 40 lowercase hex characters under SHA-1 and 64 under SHA-256, and Git prints them in lowercase. Accepting only those full lengths enforces the brief's "exact revisions" (Task 1) and refuses abbreviated names. The schema pattern at line 60 is identical.
  - RISK-VALUE: DERIVED — digest = `^sha256:[0-9a-f]{64}$` @ loopadmin/workspace/receipt.go:210 — a SHA-256 digest is 256 bits, which is 64 hex characters, and `sha256:` is the algorithm prefix that the repo's other contracts use. The schema pattern at line 19 is identical.

**Attempts.** The verifier is claude-opus-5-5 (strong tier), admitted under Verification-Attestation medici-finance/assay#8838.

- **Attempt 1** (started 2026-12-14T01:25:37Z, finished 2026-12-14T01:27:47Z, rows_run 5): the disjoint host run for row 4, then the admitted container bracket for rows 1, 2, 3 and I1 (opened 01:27:11Z, closed 01:27:47Z). At run time, `statusgen verifyrun --bracket-digest --witness <file> --credit --source af683a2dfcd041f36b9a0a210cb3e69009bdc867` on the scratch witness file printed `verdict=match` and then `credit=could-not-check: --credit needs a --witness file inside a git work tree` (exit 2), so the attempt is recorded as uncredited (credit-unchecked) until the same check on the landed brief reads `credit=credited`.

Probes S1, S2 and M1 to M4 are supplemental observations. They are not acceptance attempts and carry no credit.

rows_passed=4 rows_total=5

**VERIFY: BLOCKED** — 4 of 5 rows pass at af683a2dfcd0 in the network-off container bracket (rows 1, 2, 3 and I1), and each row's named mutation is killed. No acceptance obligation was observed to fail. Row 4 (consumers) could not run: it is check:ci with no network sandbox on this host, it is branch-relative with an empty diff on merged main, and it has no --delivery/--base binding (check-definition, medici-finance/assay#7946). The status is unchanged.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `(cd loopadmin && execution_out=$(mktemp) && trap 'rm -f "$execution_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestPreparedEnvironmentReadyFlow$" ./... > "$execution_out" && grep -q -- "--- PASS: TestPreparedEnvironmentReadyFlow " "$execution_out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-18 | assay-verifier-app[bot] @ 6c9b2bdfe7d7 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `(cd loopadmin && execution_out=$(mktemp) && trap 'rm -f "$execution_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestPreparedEnvironmentReuseAndPartialFailure$" ./... > "$execution_out" && grep -q -- "--- PASS: TestPreparedEnvironmentReuseAndPartialFailure " "$execution_out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-18 | assay-verifier-app[bot] @ 6c9b2bdfe7d7 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `(cd loopadmin && execution_out=$(mktemp) && trap 'rm -f "$execution_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestPreparedEnvironmentSchemaAndSecrets$" ./... > "$execution_out" && grep -q -- "--- PASS: TestPreparedEnvironmentSchemaAndSecrets " "$execution_out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-18 | assay-verifier-app[bot] @ 6c9b2bdfe7d7 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `git merge-base --is-ancestor f5d9e0a570619970e1be8173a110fbfce3ac23ab HEAD && o=$(mktemp) && trap 'rm -f "$o"' 0 && statusgen --root . --consumers --brief agent-execution/02 --delivery f5d9e0a570619970e1be8173a110fbfce3ac23ab --base 2af225dad6ad798435fb5d595745bc3fffc6da77 > "$o" 2>&1 && grep -F -e 'summary: 5 corroborated, 0 disproved, 1 unchecked,' "$o" && test "$(grep -c -F -e '  CORROBORATED  loopadmin/workspace: fixed-here' -e '  CORROBORATED  loopadmin/runner: fixed-here' -e '  CORROBORATED  loopadmin/supervisor: follow-up agent-execution/03' -e '  CORROBORATED  workflow/executionqualification: follow-up agent-execution/04' -e '  CORROBORATED  loopadmin/adapters/axcompat: follow-up agent-execution/06' -e '  UNCHECKED     workflow/workspace: out-of-scope' "$o")" -eq 6` | pass exit=0 sandbox=container-netns | sha256:9ff29a233201 | 2026-12-18 | assay-verifier-app[bot] @ 6c9b2bdfe7d7 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| I1 | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && cd loopadmin && GOWORK=off go test -count=1 -v ./runner/... -run '^TestDeskWorkspaceBinding$' > "$o" 2>&1 && grep -F -- '--- PASS: TestDeskWorkspaceBinding ' "$o")` | pass exit=0 sandbox=container-netns | sha256:9e6b27639a29 | 2026-12-18 | assay-verifier-app[bot] @ 6c9b2bdfe7d7 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:9b7bdd015326d488fa4b5033e3b693f2c82a00af6a85e9437c67ab5131dd25af
Container-Image: sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5
Module-Cache: sha256:3c2a7f823efd8df887d5141dbbccf5a698b4f70a6e36342f82bb8cd7269fb1ed
Verification-Attestation: medici-finance/assay#9216 run=c2eeff70efaab3ea2aa18660b8355be0b90158c06bae269b7653c10d35c1616a source=6c9b2bdfe7d7c407aa79d017c1284f3ea9eb0bbe brief=docs/streams/agent-execution/brief-02-prepared-environment-receipts.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=c2eeff70efaab3ea2aa18660b8355be0b90158c06bae269b7653c10d35c1616a source=6c9b2bdfe7d7c407aa79d017c1284f3ea9eb0bbe tree=sha256:9b7bdd015326d488fa4b5033e3b693f2c82a00af6a85e9437c67ab5131dd25af witness=sha256:2c6df0dc5681f4b23b0a2fc8919e694c54498571c621c38412f823f6e788e86b opened=2026-12-18T18:16:18Z closed=2026-12-18T18:29:41Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

### Non-implementer verifier run, 2026-12-18, merged main at 6c9b2bdfe7d7

The witness block above is the closed container-netns admission bracket, kept byte for byte. `statusgen verifyrun --bracket-digest` on the witness file reported `verdict=match` (bracket line 12, header line 1, `span-lines=tree-digest:1,container-image:1,attestation:1`).

- **Why this pass.** The three earlier passes held at row 4 because the row was branch-relative and carried no delivery binding (medici-finance/assay#7946). Commit df409d5e2c53 pinned row 4 to the delivery merge and its first parent. `deskpathguard rederive` at 6c9b2bdfe7d7 reports 5 rows, 0 author-added, every row from-base, so the table above is the acceptance table.
- **Delivery.** PR #7866, merge commit f5d9e0a570619970e1be8173a110fbfce3ac23ab, an ancestor of 6c9b2bdfe7d7. Its first parent 2af225dad6ad798435fb5d595745bc3fffc6da77 is the pre-merge base. Since the previous pass source af683a2dfcd0, the workspace and runner packages, the prepared-environment schema, its spec and the mutation map are unchanged; only this brief changed.
- **Environment.** The pinned verify-runner image, started by the digest above with `--pull never`, ran statusgen v1.0.104, go1.27.4 linux/arm64 and git 2.56.1. It ran under `--network none --read-only --cap-drop ALL --security-opt no-new-privileges` as the host uid:gid on the OrbStack engine of a darwin-arm64 host. The home was mounted read-only. HOME, TMPDIR and GOCACHE were on an exec tmpfs. The open step supplied three read-only mounts: the module cache (GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly), a git history built from the admitted source only, and a roster copy. KUBECONFIG=/dev/null. Host: statusgen v1.0.104, go1.27.5 darwin/arm64, git 2.56.1, with git configuration isolated per the declared verifier Git environment.
- **Rows 1, 2, 3 and I1** passed with exit 0. Each command's own grep requires its named `--- PASS:` line, so a run that matched zero tests would have failed.
- **Row 4** passed with exit 0 in the same container run. The row checks that HEAD contains f5d9e0a5 and that the consumers summary line is present, and it requires all six site lines with their exact states. A supplemental host read of the same consumers command, made after the bracket closed, printed "summary: 5 corroborated, 0 disproved, 1 unchecked, 0 brief(s) claiming nothing". It showed loopadmin/workspace and loopadmin/runner corroborated by paths in the delivery diff, the three follow-ups (agent-execution/03, /04, /06) corroborated, and workflow/workspace out-of-scope UNCHECKED. It also printed "PRODUCER-DELIVERY: COULD-NOT-CHECK", as the Expect says. The out-of-scope judgment stays with the reviewer.

The supplemental observations below get no acceptance credit and discharge no Verify row. They ran on the host at 6c9b2bdfe7d7 in the declared verifier Git environment, with GOPROXY=off, after the bracket closed. M1 to M4 ran in a scratch copy of the loopadmin and perfrec trees exported with git archive, outside the home. The home was clean after each.

| Probe | Command | Observed | Date | Runner |
|-------|---------|----------|------|--------|
| M1 (row 1 mutation) | `GOWORK=off GOPROXY=off go run ./mutate -map testdata/mutations.json -test TestPreparedEnvironmentReadyFlow`, in the loopadmin copy | exit 0; "KILLED TestPreparedEnvironmentReadyFlow (agent-execution/02 row 1: skip the effective repository revision validation)" | 2026-12-18 | assay-verifier-app[bot] @ 6c9b2bdfe7d7 (on-behalf-of human:ian) |
| M2 (row 2 mutation) | the same tool with `-test TestPreparedEnvironmentReuseAndPartialFailure` | exit 0; "KILLED TestPreparedEnvironmentReuseAndPartialFailure (agent-execution/02 row 2: reuse a ready receipt without checking current policy)" | 2026-12-18 | assay-verifier-app[bot] @ 6c9b2bdfe7d7 (on-behalf-of human:ian) |
| M3 (row 3 mutation) | the same tool with `-test TestPreparedEnvironmentSchemaAndSecrets` | exit 0; "KILLED TestPreparedEnvironmentSchemaAndSecrets (agent-execution/02 row 3: omit credential exclusion on a nested (pointer) field)" | 2026-12-18 | assay-verifier-app[bot] @ 6c9b2bdfe7d7 (on-behalf-of human:ian) |
| M4 (row I1 mutation) | the same tool with `-test TestDeskWorkspaceBinding` | exit 0; "KILLED TestDeskWorkspaceBinding (agent-execution/02 row I1: use the role workspace for both instances)" | 2026-12-18 | assay-verifier-app[bot] @ 6c9b2bdfe7d7 (on-behalf-of human:ian) |

The mutation tool builds an unmutated control copy first and applies the one map replacement. It counts a mutant as killed only when the named test fails, and reports a mutant that does not compile as an error, not a kill.

**Risk-bearing values.** The brief's risk metadata is all `no`, and it is not irreversible, so there was no fail-first obligation. Enumeration covered the non-test files of the delivery diff 2af225dad6ad..f5d9e0a570: the loopadmin/workspace port and receipt code, the runner request and execution-profile additions, and the prepared-environment v1 schema. They were re-read at 6c9b2bdfe7d7, where each literal sits at the same line as in the previous pass.

- **Enumerated.**
  - Version = "prepared-environment/v1" @ loopadmin/workspace/receipt.go:29, plus the schema's matching `const` @ schemas/prepared-environment-v1.json:10
  - revision = `^([0-9a-f]{40}|[0-9a-f]{64})$` @ loopadmin/workspace/receipt.go:209, plus the matching schema pattern @ schemas/prepared-environment-v1.json:60
  - digest = `^sha256:[0-9a-f]{64}$` @ loopadmin/workspace/receipt.go:210, plus the matching schema pattern @ schemas/prepared-environment-v1.json:19
  - the instance workspace key = Cell + "/" + Role + "/" + ID + "#" + Generation @ loopadmin/workspace/port.go:118
  - the writable-path schema pattern = `^[^\\]*$` @ schemas/prepared-environment-v1.json:128
  - the closed sets Outcome {unknown, partial, not-ready, ready}, Result {match, mismatch} and Presence {none, present, unknown}, and the five HoldReason strings. These are labels and need no derivation.
- **Ranked.** Every entry can be undone by an edit and a release.
  - The workspace key ranks first. If it is wrong, two instances share one writable workspace, which is the isolation failure the instance amendment forbids.
  - The revision and digest patterns rank next. If either is too loose, "ready" could bind to an abbreviated or ambiguous revision or digest.
  - The version constant and the closed label sets rank last.
- **Derived.**
  - RISK-VALUE: DERIVED — workspace key = Cell + "/" + Role + "/" + ID + "#" + Generation @ loopadmin/workspace/port.go:118 — the instance amendment says writable instance workspaces stay separate and a successor gets its own retained workspace binding. The instance id separates same-role instances, and the generation gives a successor its own binding. Probe M4 shows that the role-only key makes TestDeskWorkspaceBinding fail.
  - RISK-VALUE: DERIVED — revision = `^([0-9a-f]{40}|[0-9a-f]{64})$` @ loopadmin/workspace/receipt.go:209 — Git object names are 40 lowercase hex characters under SHA-1 and 64 under SHA-256. Accepting only those full lengths enforces the brief's "exact revisions" (Task 1) and refuses abbreviated names. The schema pattern at line 60 is identical.
  - RISK-VALUE: DERIVED — digest = `^sha256:[0-9a-f]{64}$` @ loopadmin/workspace/receipt.go:210 — a SHA-256 digest is 256 bits, which is 64 hex characters, with the `sha256:` algorithm prefix the repo's other contracts use. The schema pattern at line 19 is identical.

**Attempts.** The verifier is claude-opus-5-5 (strong tier), admitted under Verification-Attestation medici-finance/assay#9216. `deskdispatch --check-verifier` exited 0 before the rows and again after this Evidence edit.

- **Attempt 1** (started 2026-12-18T18:15:55Z, finished 2026-12-18T18:29:41Z, rows_run 5) ran the admitted container bracket for all five rows (opened 18:16:18Z, closed 18:29:41Z). An earlier open-step invocation was refused before any receipt was written, as a usage refusal about its own `--git-history` argument. No row ran then, and only that argument was corrected. At run time, `statusgen verifyrun --bracket-digest --witness <file> --credit --source 6c9b2bdfe7d7c407aa79d017c1284f3ea9eb0bbe` on the scratch witness file printed `verdict=match` and then `credit=could-not-check: --credit needs a --witness file inside a git work tree` (exit 2). The attempt is therefore recorded as uncredited (credit-unchecked) until the same check on the landed brief reads `credit=credited`.

Probes M1 to M4 and the supplemental consumers read are observations only. They are not acceptance attempts and carry no credit.

rows_passed=5 rows_total=5

**VERIFY: PASS** — 5 of 5 rows pass at 6c9b2bdfe7d7 in one closed network-off container bracket (verdict=match), and row 4 now passes against its pinned delivery f5d9e0a5 and base 2af225da. Each row's named mutation is killed (supplemental). Gate: model; risk all `no`.

## Review

Gate: model. Review exact-subject evidence, compatibility, independent failure controls and cross-component flow. Implementation verification grants no live activation or merge authority.
