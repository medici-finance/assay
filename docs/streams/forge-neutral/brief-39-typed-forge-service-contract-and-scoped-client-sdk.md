---
brief: assay:assay:forge-neutral:39
title: "Typed forge service contract and scoped client SDK"
why: "The mirror and the desk write paths lack a shared caller contract for scoped queries, operation receipts and read-after-write visibility. A small typed contract lets both clients use the same meanings without importing credentials or the entire desk module."
wave: 3
depends: ["desk-tools/39", "forge-neutral/51"]
unblocks: ["forge-neutral/40", "forge-neutral/42", "cell-api/01", "forge-neutral/56", "forge-neutral/57", "cell-api/11"]
effort: M
gate: human
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}
gate-why: "Confirm the demonstrated wire allowlist and privacy boundary. The contract does not grant a caller a role or a credential; detailed issuer and executor configuration remains separately controlled."
decision-trigger: spec
decision-issue: 5414
ruling: https://github.com/medici-finance/assay/issues/5414#issuecomment-6665908896
design: DR-forge-neutral-39
issues: []
outcome: none
schema: brief-v2
version: 9
id: a2814dbf-4d0c-4cef-bfc6-aceaf50dd255
authored: 2026-10-14 by forge-service authoring
sources:
  - "Requested shared read-through and failure-cache behavior, 2026-11-03; no activation grant"
  - "docs/performance-attribution-spec.md — requested perf-v3 amendment, 2026-10-19 @ 2e02111ed"
  - https://github.com/medici-finance/assay/blob/b59a1dc90ce9f383ba350eca8398fe2f6d934152/docs/proposals/non-ci-architecture/21-forge-service-and-source-queries.md
  - docs/proposals/non-ci-architecture/14-storage-forge-graph.md
  - docs/streams/forge-neutral/README.md
  - freshness-checked 2026-10-14 @ 0cb90058470f9608f76b96e2055e7327d9c5c178
  - R6 proposal inspected at c5e8a3f8da3c715b72efa8d8d6b5e74e659ebd52; main merged into this authoring branch without editing historical Evidence
  - "docs/desk-workflow-efficiency-spec.md"
  - "freshness-checked 2026-10-17 @ fb85924c039c27e7d2aa80e055bfce118e46125d; approved spec and consolidation amendment"
exec-tier: strong
exec-tier-why: Cross-component identity, privacy, concurrency and failure semantics require design judgment and negative controls.
domain: complicated
consumers:
  - "forgeread/service/: fixed-here (pure transport DTOs and validation)"
  - "forgeread/client/: fixed-here (explicit admitted transport only)"
  - "forgeread/testdata/service/: fixed-here (independent literals and qualified producer captures)"
  - "spec/forge-service-v1.md: fixed-here"
  - "schemas/forge-service-v1.json: fixed-here"
  - "docs/forge-service.md: fixed-here"
  - "docs/library-first.md: fixed-here"
  - "docs/contracts.md: fixed-here"
  - "changelog/forge-service-contract.md: fixed-here"
  - "tools/forge-import-check/, tools/desk/internal/regression/mirrorimports_test.go, tools/desk/internal/deskkit/citrigger_test.go: fixed-here (closed-target checker reuse and actual schema/import CI readers)"
  - "statusgen/evaluation/: out-of-scope (existing domain evaluation meaning preserved)"
  - "plugins/assay/skills/: out-of-scope (no caller wired to an unshipped service)"
  - "forgeread/service/reviewmapping_test.go: fixed-here"
---

# Brief 39 — Typed forge service contract and scoped client SDK

## Context

files:
- `forgeread/service/` (planned)
- `forgeread/client/` (planned)
- `forgeread/testdata/service/` (planned)
- `spec/forge-service-v1.md` (planned)
- `schemas/forge-service-v1.json` (planned)
- `docs/forge-service.md` (planned)
- `docs/library-first.md`
- `docs/contracts.md`
- `changelog/forge-service-contract.md` (planned)
- `forgeread/service/reviewmapping_test.go` (planned)
- `tools/forge-import-check/check_env_imports.go`
- `tools/forge-import-check/check_env_imports_test.go`
- `tools/desk/internal/regression/mirrorimports_test.go`
- `tools/desk/internal/deskkit/citrigger_test.go`

The existing source-import checker gains only closed service/client targets and their
syntax fixtures; its existing mirror/events refusals and the independently authored refresh
target remain intact when those histories merge. Extend the actual always-on reader and
its CI cross-module registry for these inputs. No arbitrary target, duplicate checker,
weakened assertion or workflow activation is part of this boundary reuse.

Paths absent at the source pin are planned deliverables. Existing files are amended only
at the named seam; no user-home or out-of-repo configuration is edited.

facts:
- forgeread is a dependency-free module. Its root OpenIssues/Result and OfflineReader remain the supported current surface; service packages are new deliverables.
- Source pickup checked 2026-11-03 at main `214b4c8308b3cc57beed91feccf45e6a03f2eecd`. The existing mirror identity is provider, host, repository path and object kind/number; a PR and MR are not interchangeable. Service/client packages remain absent at this pin.
- Mirror producer pickup: actual published mapper PR 5406 at `2677323c9bdf81aad1a1e3b4ad4407e0703ee25c`, genuinely merged through `442a1145a5a04cb2b80b8764106bb77f80904ca3`. Its existing mirror DTOs preserve BodyKnown and nil-versus-known-empty collections; the service imports those actual types. This source pickup grants no predecessor lifecycle acceptance, serving or activation.
- The review-observation predecessor has delivered source: [merged contract PR 3593](https://github.com/medici-finance/assay/pull/3593), merge `790003516c1fb4ea99d0a6d5eb6e67e9123b3c2a`. Current definitions are `tools/desk/internal/reviewflow/observation.go`, `tools/desk/internal/reviewflow/selection.go` and `spec/review-observation-v1.md` at the main pin above; the current files, including subsequent amendments, govern pickup.
- The predecessor's [own-login named design approval](https://github.com/medici-finance/assay/issues/4521#issuecomment-6615602021) approves DR-desk-tools-39 only. Independent implementation verification and lifecycle acceptance remain pending. Source availability and this design ruling do not assert those transitions or satisfy this brief's separate wire/privacy acceptance. No dependency, gate, Task or Verify obligation is removed.
- deskkit is internal to tools/desk. Exporting a giant interface or importing it from a separate module is not a reuse solution.

layering: forgeread service envelopes; domain identities and effect authority remain with their existing owners. Pure typed requests and source facts stay independent of
transport/storage/custody; effectful composition remains inside the desk module and R2 store.
Task and served/negative Verify cases below enforce that split.

single-point-of-failure: the binding from wire references to admitted source identities; the served scope gate and the mirror store enforce admission independently, and root dependency tests prevent credential imports.

design-fit:
  owner: forgeread service envelopes; domain identities and effect authority remain with their existing owners
  contract: none — extend existing read/effect owners and register only the new transport or derived-index responsibility in the named docs
  retires: []
  weight: verbs 0; flags 0; refusals +4 typed protocol errors; rule-text +0; two narrow packages
  why-add: Reuse existing mirror, effect, Git and custody boundaries instead of adding another authority. The named capability fills a concrete missing consumer seam; measure the implemented delta and do not widen it speculatively.

## Read first

Read [the bounded architecture amendment](https://github.com/medici-finance/assay/blob/b59a1dc90ce9f383ba350eca8398fe2f6d934152/docs/proposals/non-ci-architecture/21-forge-service-and-source-queries.md), the stream README's dated forge-service
section, and each dependency brief's current contract. All load-bearing requirements for this
brief are restated here. The architecture draft is not activation approval; refresh its revision,
source paths, active claims and existing decisions before dispatch. Missing required contracts
mean NEEDS_CONTEXT, not an invented substitute or a narrowed acceptance test.

For this pickup, read the main-pinned reviewflow source and review-observation-v1 specification
named in Context before defining public DTOs. `tools/desk/internal` is not importable from
forgeread: preserve its semantic owner through the existing explicit legal extraction/mapping
obligation and independent literal fixtures. Public envelopes carry scope, provenance, exact
head/base and applicability, same-population depth, every action row and null/unknown states;
they do not reimplement candidate selection, policy approval or effect authority.

Offline contract implementation uses these actual delivered definitions. The existing Tasks
also require pure effect-result/operation DTOs and validation; those types require no executor,
credential issuer, PostgreSQL runtime, listener or activation. The existing Human decision
allows independent offline fixtures while acceptance is pending. Keep all existing Tasks and
five Verify commands, old schema fixtures, root OpenIssues/OfflineReader compatibility and
stdlib-only module boundaries. Source-code tests corroborate pickup availability only; they
are not independent Verify/Evidence or an acceptance ruling. Lifecycle and dispatch guards
remain authoritative and must report any unresolved transition rather than be bypassed.

## Human decision

Confirm the demonstrated wire allowlist and privacy boundary. The contract does not grant a caller a role or a credential; detailed issuer and executor configuration remains separately controlled.

Options:
1. **Accept the demonstrated bounded design** — accept only the proven scope and failure behavior; keep live credential provisioning and activation as separate operator acts.
2. **Hold for correction** — identify the unproven boundary or budget and revise before acceptance.

Default if no answer: none — blocks until answered.

The driver accepted the bounded wire and privacy design in the [recorded ruling](https://github.com/medici-finance/assay/issues/5414#issuecomment-6665908896). Independent verification, mirror retention, webhook payload policy, and operational activation retain their own gates.

## Ground rules

- Isolate changes; never push main, merge, ready-flip, release, dispatch workflows or contact live infrastructure.
- Use synthetic data, disposable processes/repositories and explicit local database fixtures; no production tokens or data.
- Preserve role, candidate, unknown-outcome, required audit/budget and canonical acceptance meanings.
- Stop at implemented; independent verification and acceptance remain separate.
- Do not widen an unsupported provider capability or duplicate another store/evaluator to make a test pass.

## Task

1. Publish forge-service-v1 and independent literal fixtures for bounded mirror queries, FileAt/Diff/MergeBase source queries, issue creation, change comment creation, operation lookup and observation-token reads. Restrict fields/count/bytes, reject unknown required schema/operations and keep provider-specific facts. Translate existing qualified work/effect identities at application composition; do not invent a competing work namespace.

2. Define caller/source admission, access epoch, observed source revision, completeness/freshness, request identity and minimum observation token. Observation tokens are opaque and scope-bound; no global SQL sequence/LSN or inaccessible activity count is exported. Tokens express observation progress, not authorization or a total provider version. Define older, confirmed, newer, projection-pending, unavailable and permission outcomes, without turning unknown into empty/success.

3. Define effect-result transport over R2/R4 operation identities: provider outcome succeeded/failed/unknown, projection status current/pending/unavailable, confirmed provider object identity, payload digest and bounded provenance. A retry of one logical operation retrieves/reconciles it; a different payload conflicts. No universal exactly-once or conditional-write claim.

4. Implement pure service envelope validation and a separately imported stdlib HTTP client accepting an already-admitted transport and endpoint from trusted composition. No environment, credential discovery, arbitrary URL passthrough, issuer or role override. Preserve the root/offline import closure and zero external module dependencies. Relative response links cannot redirect credentials to another provider.

5. Publish the local fixture example and mapping from existing reader/desk outputs. Retain existing schema fixtures unchanged. Register transport ownership only in docs/contracts.md; policy, evidence, candidate and effect meanings stay with their current owners. Remote login, managed serving and write activation are later consumers.


### Approved workflow-efficiency amendment — 17 October 2026

Carry review-observation-v1 and role issue projection envelopes through the public typed service
contract, preserving scope, provenance, per-input completeness/freshness, exact SHA/applicability,
all action rows and same-population depth. Reuse the semantic contract from desk-tools/39 through an
explicit legal extraction/mapping; tools/desk/internal cannot be imported from forgeread or
statusgen. Keep forgeread root pure/credential-free and eligibility/coverage meanings with
statusgen/evaluation. A transport DTO is not a second evaluator. Version matrix covers old
OpenIssues consumers and unknown mandatory schema. The direct bridge may ship before this service;
no private consumer is a prerequisite.

This is an amendment to unfinished implementation acceptance. Preserve every prior Task, Verify
obligation, risk decision and Evidence entry. All tests named here are planned deliverables; this
authoring change claims no implementation or operational adoption.

## Read-through and failure-cache amendment — 3 November 2026

Carry the read-through/failure-cache contract from the [architecture amendment](../../proposals/non-ci-architecture/22-forge-service-and-source-queries.md) through the typed client/envelopes. A supported miss is filled inside the shared service; the client never discovers credentials, calls the provider, clones a repository or starts a fallback poller. Carry bounded typed failure, original stale coverage/age and retry eligibility without exposing another admission's failure details. Retry metadata is advice, never authorization. Distinguish authoritative absent facts from failed reads. Extend row 2 so healthy cold requests succeed through a source fill, cooldown replies are explicitly unavailable/stale, and a down service causes zero client-side source attempts. No generic request, role or source endpoint port is added.

## Cache-advice wire pickup — 4 November 2026

Consume the actually published canonical mirror evaluator from forge-neutral/51 before
final qualification; no alternate planner, snapshot store or validation callback is added.
Source availability permits bounded offline implementation independently of predecessor
lifecycle/acceptance, with every existing gate retained. This is an actual pure API source
prerequisite, not a dependency on write execution or an activated cache.

Metadata gains explicit nullable retryAt and cached fields. Retry advice copies only a
qualified gate-owned retry time and never causes SDK retry, provider access or replay.
CachedObservation contains original mirror.Coverage, trusted EvaluatedAt and nullable
AgeMS: floor elapsed milliseconds since original LastComplete when known/representable.
Preserve original coverage/provenance; evaluation does not advance or re-stamp it.
Only selected MirrorQuery Older/Unavailable may carry cached metadata, without rows.
Older remains a failed minimum-token comparison; cached freshness is independent.
Plain unavailable remains unknown/null; qualified cached unavailable is unfulfilled with
original qualified freshness/source when available. Permission carries no retry, cached,
provenance, tokens, counts or diagnostic data; complete success carries no hold metadata.
Retry advice is limited to unfulfilled reads/receipt lookup, never create effects.

The existing HTTP fixture flow additionally qualifies server-side cold fill, explicit
cooldown/unknown-age metadata, and zero client source/credential fallback. Fixture server
state is wire/client support only: actual R2 SQL/authenticated serving belongs to its later
owners and full parent qualification. All original Task and Verify Class/Commands remain.

## Interface contract

Use forge-service-v1 from 39, mirror admission/freshness from 37, event hints/demand from 38,
R2/R4 logical effect identity and current R2/R3 authority. Cache/observation tokens never grant
permission. Preserve requester, represented actor, provider executor and exact source inputs.
Provider outcome and local projection availability are separate. Unsupported, stale, incomplete
and permission-denied are explicit; loss does not become success, an empty queue or fresh authority.

## Verify

Named tests below are implementation deliverables, not tests already run. Each command requires
the named PASS line, so a missing test or skipped database case fails. Database tests must use
the inherited graph-execution/19 explicitly disposable PostgreSQL harness and fail when it is
unavailable; no live context or silent skip. Faulty controls exercise the actual production
boundary and independent expectation, not another implementation of the same checker.

| # | Class | Command | Expect |
|---|---|---|---|
| 1 | check:ci +flow +mutation | `(cd forgeread && r=$(mktemp) && trap 'rm -f "$r"' 0 && GOWORK=off go test -count=1 -v -run '^TestForgeServiceContractCompatibility$' ./service/... > "$r" && grep -F -- '--- PASS: TestForgeServiceContractCompatibility ' "$r")` | exit 0; named PASS. Literal schema/example fixtures traverse the production encoder/decoder and retain provider provenance, null/unknown states, old OpenIssues behavior and exact candidate references. A schema-valid wrong observation token fails the independent expected fixture. |
| 2 | check:ci +flow +mutation | `(cd forgeread && r=$(mktemp) && trap 'rm -f "$r"' 0 && GOWORK=off go test -count=1 -v -run '^TestForgeServiceClientFlow$' ./client/... > "$r" && grep -F -- '--- PASS: TestForgeServiceClientFlow ' "$r")` | exit 0; named PASS. Real fixture HTTP server -> client -> typed reader exposes confirmed/newer/pending correctly; unauthorized object existence is not exposed. No arbitrary host, redirect or role can widen the admitted transport. Cold misses fill server-side; typed cooldown/unavailable/stale responses retain coverage and retry eligibility. With service/provider unavailable, client provider-call and credential-discovery sentinels stay zero. |
| 3 | check:ci +flow +mutation | `(cd forgeread && r=$(mktemp) && trap 'rm -f "$r"' 0 && GOWORK=off go test -count=1 -v -run '^TestServicePackageBoundaries$' ./... > "$r" && grep -F -- '--- PASS: TestServicePackageBoundaries ' "$r")` | exit 0; named PASS. Dependency closure keeps root/offline free of service HTTP/database/custody and forbids environment discovery in the new packages; positive stdlib-only closure passes and the planted transitive ambient-credential variant fails. |
| 4 | check:ci +dereference | `git grep -q -F 'func DecodeRequest(' -- forgeread/service/codec.go && git grep -q -F 'func New(c Config) (*Client, error)' -- forgeread/client/client.go && o=$(statusgen --root . --consumers --brief forge-neutral/39 --delivery 322a0f6d7cc67497d89ddae29557d4a039462f2b --base 933e3cbb552db7f8ebc1245312c553e221a32362 2>&1) && printf '%s\n' "$o" \| grep -q '^summary: 11 corroborated, 0 disproved, 2 unchecked'` | exit 0; implementation diff corroborates routing claims. Out-of-scope claims remain reviewer judgments, not gate-certified passes. |
| 5 | check:ci +flow +mutation | `(cd forgeread && o=$(mktemp) && trap 'rm -f "$o"' 0 && GOWORK=off go test -count=1 -v -run '^TestReviewServiceMapping$' ./service/... > "$o" && grep -F -- '--- PASS: TestReviewServiceMapping ' "$o")` | exit 0; named PASS. Independent review-observation/projection fixtures roundtrip through public encoder/client with exact scope/head/depth and null semantics; malformed schema or cmd/internal import is rejected. |

## Pre-mortem and detection

For each critical Verify case, retain the valid control and a deliberately wrong subject
variant: removed permission/generation check, unknown converted to success, wrong source key,
omitted invalidation or unsafe replay, as applicable. The independent expected result must
reject that variant; record the failing control with the restored production pass. Do not
satisfy a flow row with a route registry, a prose legend or zero selected tests. Test fixtures
qualify their named local boundary; provider permission inventories, deployment workload and
operator cutover remain explicit evidence/acceptance obligations.

## Perf-v3 delivery amendment — 19 October 2026

For this brief's existing performance observations, reuse the [perf-v3 contract](../../performance-attribution-spec.md) and /63–65's
shared typed context and request-cost seam when those adapters are available. Each process
records its own attempts, timing and observed GraphQL points with units/basis/coverage;
client-to-service and service-to-provider work are distinct. Carry admitted parent invocation
links when known, preserve missing context and never turn it into operational authority.
No extra provider request or expanded business query for monitoring; qualified bounded cost
metadata may join the same request. No copied descendant call total,
and no v2-only replacement instrument. Keep this brief's scope/Verify/Evidence and independent
service delivery; record unsupported boundaries until producer integration. /45's existing
matched service qualification must include own-request and parent/child no-double-count cases.

## Query/cache measurement amendment — 19 October 2026

Apply docs/performance-attribution-spec.md, including its query/cache boundary contract.

Freeze typed logical-call versus transport-attempt versus server-handler observations and optional bounded opaque diagnostic links. Propagation is separately admitted at the existing transport/protocol and requires workflow consent at both ends; no automatic headers, raw work/session/agent locators, new endpoint or credential discovery. Untrusted links confer no authority. Client/server reports of one call are not two logical queries.

Extend TestForgeServiceClientFlow and the existing corresponding Verify flow with these negative cases; require its exact PASS line.
No service activation or extra dependency on a live collector is introduced.

## Evidence

<!-- Independent verifier records source/subject revision, environment, literal command,
exit, named result, positive and failing control, and date. No result is asserted at authoring. -->

### Independent fail-first verifier run — 2026-11-08, claude-opus-5-5 verifier at 2e1ddcbd72c2

Context: run by a fresh verifier, not the implementer, from a home worktree detached at merged main 2e1ddcbd72c2dbe2674821bd7eac6c16c6189e0f. `deskdispatch --check-verifier` (desk tools v1.0.78) exited 0 before any row and bound run ca516e6446ce (attestation medici-finance/assay#5812, model claude-opus-5-5, tier strong, runtime darwin-arm64). All five rows are check:ci, so all five ran in one closed admission bracket: `--open-bracket` on the host with a history pack, one container run (attempt 1) of `statusgen verifyrun --sandbox=container-netns --fail-first --base 933e3cbb552db7f8ebc1245312c553e221a32362 --history-pack`, then `--close-bracket` from inside the home. The container ran with `--network none`, the home mounted read-only, an exec-enabled tmpfs for scratch and the Go build cache, KUBECONFIG=/dev/null and GH_TOKEN unset, on the linux/arm64 manifest sha256:576cb2e49407 of the pinned verify-runner v1.0.75 image (index sha256:732786a33ebf). `--bracket-digest` on the closed witness reported verdict=match with span-lines=tree-digest:1,container-image:1,attestation:1. No row was run by hand. The table below is that witness, byte-for-byte.

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `(cd forgeread && r=$(mktemp) && trap 'rm -f "$r"' 0 && GOWORK=off go test -count=1 -v -run '^TestForgeServiceContractCompatibility$' ./service/... > "$r" && grep -F -- '--- PASS: TestForgeServiceContractCompatibility ' "$r")` | pass exit=0 sandbox=container-netns | sha256:0d25b388de7d | 2026-11-08 | assay-verifier-app[bot] @ 2e1ddcbd72c2 (on-behalf-of human:ian) (forge-identity) | base=933e3cbb552d red rc=1 · head=2e1ddcbd72c2 |
| 2 | `(cd forgeread && r=$(mktemp) && trap 'rm -f "$r"' 0 && GOWORK=off go test -count=1 -v -run '^TestForgeServiceClientFlow$' ./client/... > "$r" && grep -F -- '--- PASS: TestForgeServiceClientFlow ' "$r")` | pass exit=0 sandbox=container-netns | sha256:35f456921d4f | 2026-11-08 | assay-verifier-app[bot] @ 2e1ddcbd72c2 (on-behalf-of human:ian) (forge-identity) | base=933e3cbb552d red rc=1 · head=2e1ddcbd72c2 |
| 3 | `(cd forgeread && r=$(mktemp) && trap 'rm -f "$r"' 0 && GOWORK=off go test -count=1 -v -run '^TestServicePackageBoundaries$' ./... > "$r" && grep -F -- '--- PASS: TestServicePackageBoundaries ' "$r")` | pass exit=0 sandbox=container-netns | sha256:0b28a1de7208 | 2026-11-08 | assay-verifier-app[bot] @ 2e1ddcbd72c2 (on-behalf-of human:ian) (forge-identity) | base=933e3cbb552d red rc=1 · head=2e1ddcbd72c2 |
| 4 | `statusgen --root . --consumers --brief forge-neutral/39` | fail exit=2 sandbox=container-netns | sha256:7ef57615f821 | 2026-11-08 | assay-verifier-app[bot] @ 2e1ddcbd72c2 (on-behalf-of human:ian) (forge-identity) | base=933e3cbb552d red rc=2 · head=2e1ddcbd72c2 |
| 5 | `(cd forgeread && o=$(mktemp) && trap 'rm -f "$o"' 0 && GOWORK=off go test -count=1 -v -run '^TestReviewServiceMapping$' ./service/... > "$o" && grep -F -- '--- PASS: TestReviewServiceMapping ' "$o")` | pass exit=0 sandbox=container-netns | sha256:2fdf57e8e318 | 2026-11-08 | assay-verifier-app[bot] @ 2e1ddcbd72c2 (on-behalf-of human:ian) (forge-identity) | base=933e3cbb552d red rc=1 · head=2e1ddcbd72c2 |
Tree-Digest: sha256:1d843a770e690a7bd01d131ad76d41f0ed001b69b9bdc86fdb9bd443b1d0db82
Container-Image: sha256:576cb2e49407447769b79a32af370a23e1c108d62842b8f1772a809d1d3b7617
Verification-Attestation: medici-finance/assay#5812 run=ca516e6446ce6a8455d29ef927485928aadda4020147ee72f5c513421ad3569e source=2e1ddcbd72c2dbe2674821bd7eac6c16c6189e0f brief=docs/streams/forge-neutral/brief-39-typed-forge-service-contract-and-scoped-client-sdk.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=ca516e6446ce6a8455d29ef927485928aadda4020147ee72f5c513421ad3569e source=2e1ddcbd72c2dbe2674821bd7eac6c16c6189e0f tree=sha256:1d843a770e690a7bd01d131ad76d41f0ed001b69b9bdc86fdb9bd443b1d0db82 witness=sha256:9a1e2e90a6009e7805116d1d140147fd7282b71e2659bbdd35234186b4220da9 opened=2026-11-08T07:02:14Z closed=2026-11-08T07:05:49Z before=receipt after=check-verifier

Fail-first base: 933e3cbb552d is the first parent of the delivering merge 322a0f6d7cc6 (medici-finance/assay#5425), the only first-parent commit on main that touches `forgeread/service` or `forgeread/client`; both packages are byte-identical between that merge and the verified source. The risk line carries sensitive-data: yes, so every row is risk-bearing and owes a fail-first witness. Rows 1, 2, 3 and 5 are red at base (rc=1: the named tests and the service and client packages do not exist there) and pass at head, so each discriminates. The runner printed its standing note that the image module cache predates a go.sum in the tree; `forgeread` is a stdlib-only module, and none of rows 1, 2, 3 or 5 stopped on a module.

Row 4 (`statusgen --root . --consumers --brief forge-neutral/39`) exited 2 at head and 2 at base, and verifyrun recorded it as fail exit=2. For `--consumers`, exit 2 is the instrument's documented unable-to-run state: no routing claim was corroborated and none was disproved. It is not a disproved claim (that is exit 1). On merged main the row names neither `--delivery` nor `--base`, so the instrument has no branch diff and must derive the delivery from a committed Verification-Table marker in this brief's Evidence, which the brief does not carry. Inside the container the home's git metadata is also not mounted, so no diff can be taken there either. verifyrun keeps only an output digest, so the exact refusal sentence was not captured; every reachable exit-2 branch reports that nothing was checked. This is the post-merge consumers-row definition class tracked in medici-finance/assay#4560 (the same row shape gave the same exit on desk-tools/39). Row 4 is not run in substance and earns no credit. Its base result (rc=2) is not a discrimination result. A fix is a check-definition change: pin the row to the delivery, for example `--delivery 322a0f6d7cc67497d89ddae29557d4a039462f2b --base 933e3cbb552db7f8ebc1245312c553e221a32362`, run where git history is available.

Row accounting: 4 of 5 rows pass with a discriminating fail-first witness (1, 2, 3, 5); row 4 has no acceptance result. No acceptance obligation was observed to fail.

Risk-bearing values (sensitive-data: yes). Enumerated over the delivery diff 933e3cbb552d..322a0f6d7cc6 in `forgeread/service` and `forgeread/client` (non-test code) and re-read at head, ranked by consequence:
- RISK-VALUE: DERIVED — endpoint scheme admission `u.Scheme != "https"` admits `http` only when `net.ParseIP(host).IsLoopback()` @ forgeread/client/client.go:59 (to :61), with userinfo, query, fragment and escaped paths refused @ forgeread/client/client.go:56. The client is handed a transport that already carries the caller's admission, so plain HTTP to any non-loopback host would put that admission and the scoped request on the wire in clear. HTTPS everywhere else, plus a loopback-only exception for local fixtures, is the narrowest rule that still lets the fixture server run (spec/forge-service-v1.md:213). The single `RoundTrip` with no redirect following @ forgeread/client/client.go:123 is what stops a response from moving the request to another host (Task 4).
- RISK-VALUE: DERIVED — HTTP status mapping `StatusForbidden`, `StatusUnauthorized`, `StatusNotFound` (403, 401, 404) → Permission @ forgeread/client/client.go:138. Folding 404 into Permission is what keeps an unauthorized object's existence from showing: a provider that answers 404 for an object the caller may not see would otherwise read as an authoritative absence. Row 2's Expect asks for exactly this.
- RISK-VALUE: NAMED, NOT DERIVED — MaxMessageBytes = 1 << 20 @ forgeread/service/types.go:18, also the client's response read limit @ forgeread/client/client.go:154. The spec states 1 MiB (spec/forge-service-v1.md:195), but no first-principles sizing against the largest legitimate message is recorded. It is a reversible protocol ceiling, and an oversized message is refused, never truncated into a partial success.
- Reversible ceilings rank last and need no derivation: MaxContentBytes = 256 << 10 @ forgeread/service/types.go:19, MaxItems = 256 @ :20, MaxTextBytes = 4096 @ :21, JSON nesting `depth > 32` @ forgeread/service/codec.go:153, identifier caps of 256 bytes, host length 253 and path 512 @ forgeread/service/validate.go:36 and :40, mirror `MaxAgeMS` 1 to 24h @ forgeread/service/validate.go:125, and the client timeout ceiling `time.Minute` @ forgeread/client/client.go:48. The Schema string "forge-service-v1" @ forgeread/service/types.go:13 is a version label.

Gate is human, with sensitive-data: yes and every other risk answer no. A model does not sign this item off. The wire allowlist and privacy confirmations named in gate-why stay with the reviewer, and the recorded ruling on medici-finance/assay#5414 does not stand in for this verification.

**VERIFY: BLOCKED** — rows 1, 2, 3 and 5 pass at 2e1ddcbd72c2 and are red at base 933e3cbb552d; row 4 (`--consumers`) exited 2, the instrument's unable-to-run state on merged main with no pinned delivery (medici-finance/assay#4560 class), so it has no acceptance result. No obligation was observed to fail. gate:human sign-off pending.

### Independent verifier re-run — 2026-11-29, claude-opus-5-5 verifier at 20054f129fd1

Context: run by a fresh verifier, not the implementer, from a home worktree detached at merged main 20054f129fd17588b23125e66b88c7e8d7f94c33. `deskdispatch --check-verifier` (desk tools v1.0.96) exited 0 before any row and bound run e318c26652f8 (attestation medici-finance/assay#7886, model claude-opus-5-5, tier strong, runtime darwin-arm64). The purpose of this run is a fresh result for row 4 after its amendment pinned the delivery 322a0f6d7cc6 and the base 933e3cbb552d. The delivery scope changed since the 2026-11-08 run at 2e1ddcbd72c2: forgeread/client/client.go split its request path into a shared round-trip helper, new mirror-page files landed in forgeread/client and forgeread/service, forgeread/go.mod gained a toolchain line, and docs/contracts.md, docs/forge-service.md and docs/library-first.md changed. Rows 1, 2, 3 and 5 therefore do not carry over and were re-run.

Attempts: (1) host `statusgen verifyrun --rows 4`, 2026-11-29T03:28:33Z to 03:28:36Z, discarded as an environment fault (the table directly below); (2) a diagnostic host run of row 4's command under a network-deny sandbox profile, 03:32:50Z to 03:32:52Z, uncredited (credit-unchecked); (3) the container-netns bracket for rows 1, 2, 3 and 5, 03:33:11Z to 03:33:40Z, credited and last. The host attempt that wrote the table below ran before the bracket opened.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 4 | `o=$(statusgen --root . --consumers --brief forge-neutral/39 --delivery 322a0f6d7cc67497d89ddae29557d4a039462f2b --base 933e3cbb552db7f8ebc1245312c553e221a32362 2>&1) && printf '%s\n' "$o" \| grep -q '^summary: 11 corroborated, 0 disproved, 2 unchecked'` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-11-29 | assay-verifier-app[bot] @ 20054f129fd1 (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#7886 run=e318c26652f82970417587eade89405f4743f450d038e1853f83a2077c3bccbc source=20054f129fd17588b23125e66b88c7e8d7f94c33 brief=docs/streams/forge-neutral/brief-39-typed-forge-service-contract-and-scoped-client-sdk.md model=claude-opus-5-5 tier=strong

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `(cd forgeread && r=$(mktemp) && trap 'rm -f "$r"' 0 && GOWORK=off go test -count=1 -v -run '^TestForgeServiceContractCompatibility$' ./service/... > "$r" && grep -F -- '--- PASS: TestForgeServiceContractCompatibility ' "$r")` | pass exit=0 sandbox=container-netns | sha256:bf5a22bf7aea | 2026-11-29 | assay-verifier-app[bot] @ 20054f129fd1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=933e3cbb552d red rc=1 · head=20054f129fd1 · delivering=322a0f6d7cc6 |
| 2 | `(cd forgeread && r=$(mktemp) && trap 'rm -f "$r"' 0 && GOWORK=off go test -count=1 -v -run '^TestForgeServiceClientFlow$' ./client/... > "$r" && grep -F -- '--- PASS: TestForgeServiceClientFlow ' "$r")` | pass exit=0 sandbox=container-netns | sha256:9815b7824894 | 2026-11-29 | assay-verifier-app[bot] @ 20054f129fd1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=933e3cbb552d red rc=1 · head=20054f129fd1 · delivering=322a0f6d7cc6 |
| 3 | `(cd forgeread && r=$(mktemp) && trap 'rm -f "$r"' 0 && GOWORK=off go test -count=1 -v -run '^TestServicePackageBoundaries$' ./... > "$r" && grep -F -- '--- PASS: TestServicePackageBoundaries ' "$r")` | pass exit=0 sandbox=container-netns | sha256:861175e665f2 | 2026-11-29 | assay-verifier-app[bot] @ 20054f129fd1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=933e3cbb552d unproven · head=20054f129fd1 |
| 5 | `(cd forgeread && o=$(mktemp) && trap 'rm -f "$o"' 0 && GOWORK=off go test -count=1 -v -run '^TestReviewServiceMapping$' ./service/... > "$o" && grep -F -- '--- PASS: TestReviewServiceMapping ' "$o")` | pass exit=0 sandbox=container-netns | sha256:2fdf57e8e318 | 2026-11-29 | assay-verifier-app[bot] @ 20054f129fd1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=933e3cbb552d red rc=1 · head=20054f129fd1 · delivering=322a0f6d7cc6 |
Tree-Digest: sha256:02983e08848767af641d2d93eef0120925b69e05ce69aa1efb7dc23535b8ac2a
Container-Image: sha256:fc2d9dd6557a21021c44e63b8b2c8aa234714c92536b4999abb89a62ca10378c
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7886 run=e318c26652f82970417587eade89405f4743f450d038e1853f83a2077c3bccbc source=20054f129fd17588b23125e66b88c7e8d7f94c33 brief=docs/streams/forge-neutral/brief-39-typed-forge-service-contract-and-scoped-client-sdk.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=e318c26652f82970417587eade89405f4743f450d038e1853f83a2077c3bccbc source=20054f129fd17588b23125e66b88c7e8d7f94c33 tree=sha256:02983e08848767af641d2d93eef0120925b69e05ce69aa1efb7dc23535b8ac2a witness=sha256:d2a13291ece1c5be510b3b8b1e3b3222453c5e6efe71128929232b31f4d4ab4f opened=2026-11-29T03:29:09Z closed=2026-11-29T03:35:42Z before=receipt after=check-verifier

Row 4 has no credited result. Every row is check:ci, so verifyrun runs it only under a network-off sandbox. On this darwin host that sandbox is `unshare --net`, which is Linux-only, so attempt 1 recorded could-not-run. The row cannot move into the container bracket either: `--consumers` takes a git diff of base...HEAD in the root, and the linked worktree's git metadata is not mounted in the container (the history pack serves only the fail-first base checkout). The capability this row needs is a Linux runner that provides `unshare --net` for the host lane, or a container lane that carries the head's git history. Attempt 2 is diagnostic only and carries no credit: under a sandbox profile that denies outbound network, the row's command, pinned to the same delivery and base, exited 0 with `summary: 11 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing`, and the row's grep matched. The two UNCHECKED entries are the out-of-scope claims for statusgen/evaluation/ and plugins/assay/skills/, which the instrument leaves to the reviewer. That output says the amended row is runnable and matches its Expect. It is not a verifier credit, because it did not run in a sanctioned network-off lane.

Fail-first: the container ran with `--network none`, the home mounted read-only, the receipt, history pack and admission module cache (sha256:7f8fa9800956) mounted read-only, an exec-enabled tmpfs for scratch, HOME and the Go build cache, GOPROXY=off, GOTOOLCHAIN=local, KUBECONFIG=/dev/null and GH_TOKEN unset. It used the linux/arm64 manifest sha256:fc2d9dd6557a of the pinned verify-runner v1.0.96 image. Rows 1, 2 and 5 are red at base 933e3cbb552d (rc=1: the named tests and the service and client packages do not exist there) and pass at head, so each discriminates. Row 3 passes at head, but verifyrun recorded its base run as unproven, so this run has no fail-first witness for it. The cause is inferred, not observed: row 3's command sends go test's stdout to a temp file. At base, go test finds no matching test and writes nothing to stderr, so the row exits 1 with no captured output. verifyrun reclassifies a silent non-zero exit as could-not-run whenever the module cache lacks some requirement of the tree's module roots, and the admission cache was built for the head's go.mod files, not the base's. Rows 1, 2 and 5 print a no-packages warning to stderr at base, so they are not silent. The 2026-11-08 run recorded row 3 red rc=1 at the same immutable base. That earlier record is cited for context and is not credited here.

Row accounting: 3 of 5 rows pass with a discriminating fail-first witness (1, 2, 5). Row 3 passes at head with an unproven base. Row 4 could not run in a sanctioned lane and has no acceptance result. No acceptance obligation was observed to fail.

Risk-bearing values (sensitive-data: yes). Enumerated over the delivery diff 933e3cbb552d..322a0f6d7cc6 in forgeread/service and forgeread/client (non-test code), plus the mirror-page code added since, and re-read at head 20054f129fd1. Ranked by consequence:
- RISK-VALUE: DERIVED — endpoint scheme admission `u.Scheme != "https"` admits `http` only when the host parses as a loopback IP (`ip.IsLoopback()`) @ forgeread/client/client.go:59 (to :61). Userinfo, query, fragment, escaped paths and opaque URLs are refused @ forgeread/client/client.go:56. The client is handed a transport that already carries the caller's admission, so plain HTTP to any non-loopback host would send that admission and the scoped request over the network unencrypted. Requiring HTTPS everywhere except loopback is the narrowest rule that still lets the local fixture server run (spec/forge-service-v1.md:213). The shared round-trip helper makes one `c.transport.RoundTrip(req)` call and follows no redirect @ forgeread/client/client.go:145 (to :147), so a response cannot redirect the request to another host. The new mirror-page call uses the same helper, so it inherits both rules.
- RISK-VALUE: DERIVED — HTTP status mapping `StatusForbidden`, `StatusUnauthorized`, `StatusNotFound` (403, 401, 404) → Permission @ forgeread/client/client.go:162. Mapping 404 to Permission hides whether an unauthorized object exists. Without it, a provider that answers 404 for an object the caller may not see would read as an authoritative absence. Row 2's Expect asks for exactly this.
- RISK-VALUE: NAMED, NOT DERIVED — MaxMessageBytes = 1 << 20 @ forgeread/service/types.go:18, which also sets the client's response read limit (MaxMessageBytes+1) @ forgeread/client/client.go:178 and :183. The spec states 1 MiB (spec/forge-service-v1.md:195), but nothing records a sizing of this ceiling against the largest legitimate message. It is a reversible protocol ceiling, and an oversized message is refused rather than truncated into a partial success.
- Reversible ceilings rank last and need no derivation: MaxContentBytes = 256 << 10 @ forgeread/service/types.go:19, MaxItems = 256 @ :20, MaxTextBytes = 4096 @ :21, JSON nesting `depth > 32` @ forgeread/service/codec.go:153, and the client timeout ceiling `time.Minute` @ forgeread/client/client.go:48. The new mirror-page request takes exactly one repository with a limit of 1 to MaxItems @ forgeread/service/mirror_page.go:89, and its version text is capped at 256 bytes @ forgeread/service/mirror_page.go:99 and :127. The Schema strings "forge-service-v1" @ forgeread/service/types.go:13 and "forge-mirror-page-v1" @ forgeread/service/mirror_page.go:11 are version labels.

Gate is human, with sensitive-data: yes and every other risk answer no. A model does not sign this item off, and this run flips no status. The wire allowlist and privacy confirmations named in gate-why stay with the reviewer.

**VERIFY: BLOCKED** — rows 1, 2 and 5 pass at 20054f129fd1 and are red at base 933e3cbb552d; row 3 passes at head with an unproven base; row 4 could not run in a sanctioned network-off lane (darwin host without `unshare --net`, and no head git history in the container), so it has no credited result. A diagnostic run of row 4 matched its Expect but is not credited. No obligation was observed to fail. gate:human sign-off pending.
### Independent approved native Linux verification — 2026-12-04, gpt-6.1-sol strong

Source: a53feb25f75a6c755b13516e26b39bc9e8b64c7f

Fresh pre-work admission medici-finance/assay#8393 was checked clean before execution. The native planning pass corroborated repository authority and the exact mapped-human row-4 approval, then stopped at its intentionally nonexistent row filter without running a row. The subsequent full attempt executed every original obligation with the released statusgen v1.0.96, native network-off unshare and retained base primary logs. Historical Evidence remains unchanged.

Acceptance-Changes: 4=Command
Verification-Table: delivery=322a0f6d7cc67497d89ddae29557d4a039462f2b base=c2a42d69402f96ec7a1812f4996197452e57344c original=c2a42d69402f96ec7a1812f4996197452e57344c
Acceptance-Transition: amendment=cd202b14c5118956ae491ccd0b99fe8d3d387cca approval=https://github.com/medici-finance/assay/issues/8341#issuecomment-7417853987

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `(cd forgeread && r=$(mktemp) && trap 'rm -f "$r"' 0 && GOWORK=off go test -count=1 -v -run '^TestForgeServiceContractCompatibility$' ./service/... > "$r" && grep -F -- '--- PASS: TestForgeServiceContractCompatibility ' "$r")` | pass exit=0 sandbox=unshare | sha256:9e1171841177 | 2026-12-04 | assay-verifier-app[bot] @ a53feb25f75a6c755b13516e26b39bc9e8b64c7f (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=933e3cbb552d red rc=1 · head=a53feb25f75a6c755b13516e26b39bc9e8b64c7f · delivering=322a0f6d7cc6 output=sha256:805e5550f3566d71b62ea20ae422f4c28beac072ec48a9467caa464f038c6b95 log=row-000001.log |
| 2 | `(cd forgeread && r=$(mktemp) && trap 'rm -f "$r"' 0 && GOWORK=off go test -count=1 -v -run '^TestForgeServiceClientFlow$' ./client/... > "$r" && grep -F -- '--- PASS: TestForgeServiceClientFlow ' "$r")` | pass exit=0 sandbox=unshare | sha256:5d267b760e39 | 2026-12-04 | assay-verifier-app[bot] @ a53feb25f75a6c755b13516e26b39bc9e8b64c7f (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=933e3cbb552d red rc=1 · head=a53feb25f75a6c755b13516e26b39bc9e8b64c7f · delivering=322a0f6d7cc6 output=sha256:b16b4fe9d2965dbb94498ccd1762445a0d2d8004cca82ebb272976c6719edca9 log=row-000002.log |
| 3 | `(cd forgeread && r=$(mktemp) && trap 'rm -f "$r"' 0 && GOWORK=off go test -count=1 -v -run '^TestServicePackageBoundaries$' ./... > "$r" && grep -F -- '--- PASS: TestServicePackageBoundaries ' "$r")` | pass exit=0 sandbox=unshare | sha256:e1b44531dfe5 | 2026-12-04 | assay-verifier-app[bot] @ a53feb25f75a6c755b13516e26b39bc9e8b64c7f (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=933e3cbb552d red rc=1 · head=a53feb25f75a6c755b13516e26b39bc9e8b64c7f · delivering=322a0f6d7cc6 output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000003.log |
| 4 | `o=$(statusgen --root . --consumers --brief forge-neutral/39 --delivery 322a0f6d7cc67497d89ddae29557d4a039462f2b --base 933e3cbb552db7f8ebc1245312c553e221a32362 2>&1) && printf '%s\n' "$o" \| grep -q '^summary: 11 corroborated, 0 disproved, 2 unchecked'` | pass exit=0 sandbox=unshare | sha256:e3b0c44298fc | 2026-12-04 | assay-verifier-app[bot] @ a53feb25f75a6c755b13516e26b39bc9e8b64c7f (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=933e3cbb552d red rc=2 · head=a53feb25f75a6c755b13516e26b39bc9e8b64c7f · delivering=322a0f6d7cc6 output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000004.log |
| 5 | `(cd forgeread && o=$(mktemp) && trap 'rm -f "$o"' 0 && GOWORK=off go test -count=1 -v -run '^TestReviewServiceMapping$' ./service/... > "$o" && grep -F -- '--- PASS: TestReviewServiceMapping ' "$o")` | pass exit=0 sandbox=unshare | sha256:6e1996bb3492 | 2026-12-04 | assay-verifier-app[bot] @ a53feb25f75a6c755b13516e26b39bc9e8b64c7f (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=933e3cbb552d red rc=1 · head=a53feb25f75a6c755b13516e26b39bc9e8b64c7f · delivering=322a0f6d7cc6 output=sha256:805e5550f3566d71b62ea20ae422f4c28beac072ec48a9467caa464f038c6b95 log=row-000005.log |
Verification-Attestation: medici-finance/assay#8393 run=70191fe8c894478990ee2a60e1bf506b0ee3fbe2414509f9f3be063bb3f9de00 source=a53feb25f75a6c755b13516e26b39bc9e8b64c7f brief=docs/streams/forge-neutral/brief-39-typed-forge-service-contract-and-scoped-client-sdk.md model=gpt-6.1-sol tier=strong

Risk-bearing literal enumeration: mechanical Go-AST inventory over every current Go file touched by the actual delivery diff retained 3,546 literal/boolean entries, including reversible fixture and unchanged context entries. Protocol/profile strings and validation/source literals were ranked below the privacy transport boundary; synthetic fixture/control values and reversible resource ceilings rank last. No provider, execution or retention authority is assigned by these bounds.

RISK-VALUE: DERIVED — endpoint HTTPS scheme = "https" @ forgeread/client/client.go:59 — the accepted forge-service-v1 endpoint profile requires HTTPS outside an explicitly supplied loopback IP; trusted composition owns endpoint/transport, and received links cannot redirect custody (spec/forge-service-v1.md:213).
RISK-VALUE: DERIVED — loopback fixture scheme = "http" @ forgeread/client/client.go:61 — HTTP is restricted to a parsed literal loopback IP, permitting the local fixture without enabling cleartext provider transport.
RISK-VALUE: DERIVED — Permission = "permission" @ forgeread/service/types.go:117 — the closed wire-state contract requires an access-denied response without result data; ValidateResponse enforces zero payload, stripped provenance/token/executor/cache/diagnostics/measurements (spec/forge-service-v1.md:69).
RISK-VALUE: DERIVED — Schema = "forge-service-v1" @ forgeread/service/types.go:13 — it binds the frozen schema/codec profile; unknown mandatory schema and operation values are refused rather than mapped to a broader request.
RISK-VALUE: DERIVED — MaxMessageBytes = 1 << 20, MaxContentBytes = 256 << 10, MaxItems = 256, MaxTextBytes = 4096 @ forgeread/service/types.go:18 — these reproduce the explicit accepted protocol ceilings in spec/forge-service-v1.md:195; they grant no provider-call, retention or execution budget. They are reversible transport-resource ceilings.

Fail-first primary accounting: native base row 3 returned rc=1 with an empty retained combined-output log, SHA256 e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855. Independent immutable-base source search found no TestServicePackageBoundaries. The exact command redirects Go stdout to a temporary file and removes it on exit; its required named-PASS predicate therefore has no matching base test. No toolchain/module-cache error was observed. The separately executed go-test exit and deleted redirected stdout were not retained, so they are not asserted. Native classified the base red and head pass. Head primary bytes are represented by native output fingerprints and each exact command's named-PASS predicate; this build did not retain separate head stdout.

Rows 1, 2, 3 and 5 have current passing native unshare witnesses and red fail-first baselines at base 933e3cbb552d. Row 4 passes at head with a native unshare witness but has no discriminating base: at its first-parent base 933e3cbb552d it exited 2, a structural refusal, because statusgen requires delivery 322a0f6d7cc6 to be an ancestor of the checkout's HEAD and a commit cannot be an ancestor of its own first parent. That exit 2 is could-not-check, so row 4's fail-first result is recorded as unproven, not red. The approved row 4 correction was corroborated before row execution. No live infrastructure, activation, credential provisioning, human acceptance or lifecycle flip was performed. Predecessor forge-neutral/51 acceptance remains with its separate adoption-contract track.

**VERIFY: BLOCKED** — rows 1, 2, 3 and 5 pass at head a53feb25f75a and are red at base 933e3cbb552d; row 4 passes at head with no discriminating base (exit 2 at the first-parent base 933e3cbb552d, a structural refusal recorded as unproven, not red), so its fail-first obligation has no admissible result. No obligation was observed to fail. Evidence-only; human gate and predecessor lifecycle acceptance remain outstanding.

### Independent verifier re-run after the row 4 correction — 2026-12-16, claude-opus-5-5 verifier at 265acf69f983

Context: run by a fresh verifier, not the implementer, from a home worktree detached at merged main 265acf69f9833ab5f4b928da149cbdfbf8a604f3, with full git history. This run answers medici-finance/assay#9069, which asks for a fresh evidence-only run of the whole Verify table after the row 4 correction merged in medici-finance/assay#8757. No earlier result is carried over. `deskdispatch --check-verifier` (desk tools v1.0.102) exited 0 before any row and bound run d9811ec98051 (attestation medici-finance/assay#9090, model claude-opus-5-5, tier strong, runtime darwin-arm64). `deskpathguard rederive` reported 5 rows and 0 author-added rows against the current table.

The Verify table is protected and was amended three times after delivery, so all five rows ran under an acceptance-transition record. The record names the delivery 322a0f6d7cc6, the protected-table baseline c2a42d69402f (the first parent of 933e3cbb552d), and three ordered amendments, d152c18c9d31, cd202b14c511 and 1e51edd781ce, each with its approval on medici-finance/assay#8341. The record's base is the table baseline only. Row 4's routing audit keeps its own first-parent base, 933e3cbb552d. The approvals were read on the host at open and again at close.

All five rows are check:ci, and all five ran in one closed admission bracket: `--open-bracket --git-history` on the host, one container run of `statusgen verifyrun --sandbox=container-netns` with the receipt and the transition record, then `--close-bracket --acceptance-forge` on the host. The container ran with `--network none`, a read-only root filesystem, all capabilities dropped and no-new-privileges. The home and the admitted git history were mounted read-only, as was the admission module cache (sha256:3c2a7f823efd). The Go build cache was writable and sat outside the home. GOPROXY=off, GOTOOLCHAIN=local and KUBECONFIG=/dev/null were set, and no forge credential was present. The image was the pinned verify-runner v1.0.102 (linux/arm64, sha256:76763eba8174). `--bracket-digest` on the closed witness reported verdict=match with span-lines=tree-digest:1,container-image:1,attestation:1. No row was run by hand. The block below is that witness, byte-for-byte.

Acceptance-Changes: 4=Command
Verification-Table: delivery=322a0f6d7cc67497d89ddae29557d4a039462f2b base=c2a42d69402f96ec7a1812f4996197452e57344c original=c2a42d69402f96ec7a1812f4996197452e57344c
Acceptance-Transition: link=1 amendment=d152c18c9d3bc22eee414e889b5467290f7d0045 approval=https://github.com/medici-finance/assay/issues/8341#issuecomment-7719555696
Acceptance-Transition: link=2 amendment=cd202b14c5118956ae491ccd0b99fe8d3d387cca approval=https://github.com/medici-finance/assay/issues/8341#issuecomment-7719556015
Acceptance-Transition: link=3 amendment=1e51edd781ce472ffd39198152ce62643466c27f approval=https://github.com/medici-finance/assay/issues/8341#issuecomment-7719556388

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `(cd forgeread && r=$(mktemp) && trap 'rm -f "$r"' 0 && GOWORK=off go test -count=1 -v -run '^TestForgeServiceContractCompatibility$' ./service/... > "$r" && grep -F -- '--- PASS: TestForgeServiceContractCompatibility ' "$r")` | pass exit=0 sandbox=container-netns | sha256:1cf3ce6c7b66 | 2026-12-16 | assay-verifier-app[bot] @ 265acf69f9833ab5f4b928da149cbdfbf8a604f3 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `(cd forgeread && r=$(mktemp) && trap 'rm -f "$r"' 0 && GOWORK=off go test -count=1 -v -run '^TestForgeServiceClientFlow$' ./client/... > "$r" && grep -F -- '--- PASS: TestForgeServiceClientFlow ' "$r")` | pass exit=0 sandbox=container-netns | sha256:35f456921d4f | 2026-12-16 | assay-verifier-app[bot] @ 265acf69f9833ab5f4b928da149cbdfbf8a604f3 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `(cd forgeread && r=$(mktemp) && trap 'rm -f "$r"' 0 && GOWORK=off go test -count=1 -v -run '^TestServicePackageBoundaries$' ./... > "$r" && grep -F -- '--- PASS: TestServicePackageBoundaries ' "$r")` | pass exit=0 sandbox=container-netns | sha256:1a88a980e6e4 | 2026-12-16 | assay-verifier-app[bot] @ 265acf69f9833ab5f4b928da149cbdfbf8a604f3 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `git grep -q -F 'func DecodeRequest(' -- forgeread/service/codec.go && git grep -q -F 'func New(c Config) (*Client, error)' -- forgeread/client/client.go && o=$(statusgen --root . --consumers --brief forge-neutral/39 --delivery 322a0f6d7cc67497d89ddae29557d4a039462f2b --base 933e3cbb552db7f8ebc1245312c553e221a32362 2>&1) && printf '%s\n' "$o" \| grep -q '^summary: 11 corroborated, 0 disproved, 2 unchecked'` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-16 | assay-verifier-app[bot] @ 265acf69f9833ab5f4b928da149cbdfbf8a604f3 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `(cd forgeread && o=$(mktemp) && trap 'rm -f "$o"' 0 && GOWORK=off go test -count=1 -v -run '^TestReviewServiceMapping$' ./service/... > "$o" && grep -F -- '--- PASS: TestReviewServiceMapping ' "$o")` | pass exit=0 sandbox=container-netns | sha256:a2174b17625a | 2026-12-16 | assay-verifier-app[bot] @ 265acf69f9833ab5f4b928da149cbdfbf8a604f3 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:9ef74242b4736fe75fe315aea6cc8ab7afe78b51a5fd0b4d31b5b65188aedc25
Container-Image: sha256:76763eba817411284ea7a54d2b773d67753743150ef38a212cc4e6fd1347e88c
Module-Cache: sha256:3c2a7f823efd8df887d5141dbbccf5a698b4f70a6e36342f82bb8cd7269fb1ed
Verification-Attestation: medici-finance/assay#9090 run=d9811ec98051d23eab5e9b080216a7664d185793f400f716134fd03a751bf0df source=265acf69f9833ab5f4b928da149cbdfbf8a604f3 brief=docs/streams/forge-neutral/brief-39-typed-forge-service-contract-and-scoped-client-sdk.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=d9811ec98051d23eab5e9b080216a7664d185793f400f716134fd03a751bf0df source=265acf69f9833ab5f4b928da149cbdfbf8a604f3 tree=sha256:9ef74242b4736fe75fe315aea6cc8ab7afe78b51a5fd0b4d31b5b65188aedc25 witness=sha256:3b33908fa35368a1d716399e61423c345881b7159dcb3fd3a10cf16dfe7e75a6 opened=2026-12-16T04:43:30Z closed=2026-12-16T04:52:24Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Attempts:
1. The container-netns bracket for all five rows: opened 2026-12-16T04:43:30Z, container run from 04:50:27Z to 04:51:12Z, closed 04:52:24Z. Credited.
2. A diagnostic container run of row 4's two `git grep` probes and its `--consumers` audit, from 04:52:36Z to 04:52:38Z. It used the same image, network-off settings and read-only mounts, outside the bracket. Uncredited (credit-unchecked).
3. A host `--fail-first --dry-run` against base 933e3cbb552d, with delivering commit 322a0f6d7cc6 and the same transition record, from 04:53:47Z to 04:54:39Z. Discarded (env-fault); it wrote nothing. A first spelling of this attempt passed `--witness` outside a bracket and was refused on usage before any row ran. It is superseded by this one.

Row 4 is clean at head. Inside the bracket the corrected command exited 0, as witness row 4 records: pass exit=0. The command is quiet by design (`grep -q`), so its output digest is the empty-input hash. Attempt 2 shows what it matched: both `git grep` probes exited 0, and the audit over 933e3cbb552d..322a0f6d7cc6 exited 0 and ended with `summary: 11 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing`. The two unchecked entries are the out-of-scope claims for statusgen/evaluation/ and plugins/assay/skills/, which the instrument leaves to the reviewer. The audit also printed its standing note that it judges routing only, not producer identity or implementation completeness.

Fail-first: the risk line carries sensitive-data: yes, so every row is risk-bearing and owes a current fail-first witness. This run has none. The protected container refuses `--fail-first`, because the receipt binds the head plan, not baseline history, and docs/protected-paths.md keeps baseline qualification on the host. This host is darwin. In attempt 3 every row recorded could-not-run, because check:ci rows run only under `unshare --net`, which is Linux-only, and verifyrun then marked each row unproven at base 933e3cbb552d. Row 4's correction should now make its base discriminate. At 933e3cbb552d neither forgeread/service/codec.go nor forgeread/client/client.go exists (`git cat-file -e` exits 128 for both), so the first `git grep` should exit 1 there, before the audit's structural refusal is reached. That is an inference from the tree, not a base run, and it earns no credit. Earlier base results in this brief are context only and are not credited here.

Row accounting: 5 of 5 rows pass at head 265acf69f983 in the credited bracket, row 4 included. None of the 5 has a current fail-first witness; all five are unproven at base in this run. No acceptance obligation was observed to fail.

Risk-bearing values (sensitive-data: yes). They were enumerated over the delivery diff 933e3cbb552d..322a0f6d7cc6 in forgeread/service and forgeread/client (non-test code), plus the mirror-page code added since. forgeread is unchanged between 20054f129fd1 and this head, and each value below was re-read at 265acf69f983. Ranked by consequence:
- RISK-VALUE: DERIVED — endpoint scheme admission `u.Scheme != "https"` admits `http` only when the host parses as a loopback IP (`ip.IsLoopback()`) @ forgeread/client/client.go:59 (to :61). Opaque URLs, userinfo, query, fragment and escaped paths are refused @ forgeread/client/client.go:56. The client's transport already carries the caller's admission, so plain HTTP to a non-loopback host would send that admission and the scoped request unencrypted. Requiring HTTPS everywhere except loopback is the narrowest rule that still lets the local fixture server run (spec/forge-service-v1.md:213). The shared round-trip helper makes one `c.transport.RoundTrip(req)` call @ forgeread/client/client.go:147 and follows no redirect, so a response cannot move the request to another host. The mirror-page call uses the same helper.
- RISK-VALUE: DERIVED — status mapping 403, 401 and 404 → Permission @ forgeread/client/client.go:162, with Permission = "permission" @ forgeread/service/types.go:117. Mapping 404 to Permission hides whether an object the caller may not see exists. Without it, a provider's 404 would read as an authoritative absence. Row 2's Expect asks for exactly this.
- RISK-VALUE: NAMED, NOT DERIVED — MaxMessageBytes = 1 << 20 @ forgeread/service/types.go:18. It also sets the client's response read limit, MaxMessageBytes+1 @ forgeread/client/client.go:178 and :183. The spec states 1 MiB (spec/forge-service-v1.md:195), but nothing records a sizing of this ceiling against the largest legitimate message. It is a reversible protocol ceiling, and an oversized message is refused, not truncated into a partial success.
- Reversible ceilings rank last and need no derivation: MaxContentBytes = 256 << 10 @ forgeread/service/types.go:19, MaxItems = 256 @ :20, MaxTextBytes = 4096 @ :21, JSON nesting `depth > 32` @ forgeread/service/codec.go:153, and the client timeout ceiling `time.Minute` @ forgeread/client/client.go:48. A mirror-page request's limit runs from 1 to MaxItems @ forgeread/service/mirror_page.go:89, and its version text is capped at 256 bytes @ :99 and :127. The Schema strings "forge-service-v1" @ forgeread/service/types.go:13 and "forge-mirror-page-v1" @ forgeread/service/mirror_page.go:11 are version labels.

Gate is human, with sensitive-data: yes and every other risk answer no. A model does not sign this item off, and this run flips no status. The wire allowlist and privacy confirmations named in gate-why stay with the reviewer.

**VERIFY: BLOCKED** — rows 1 to 5 pass at head 265acf69f983 in a matched container-netns bracket, and row 4 is clean on its corrected command. No row has a current fail-first witness: the protected container refuses `--fail-first`, and this darwin host cannot run check:ci rows without `unshare --net`, so every base is unproven. No obligation was observed to fail. gate:human sign-off pending.

## Review

Gate: human. Inspect actual dependency/import and credential reachability, private data and
count isolation, current authority and unknown outcomes. Tests cannot authorize provisioning
credentials, switching a managed writer, answering a human decision or changing a merge policy.

## Read-through coordinator ownership — 3 November 2026

This brief's future typed query/client mapping consumes the bounded orchestration
contract assay:assay:forge-neutral:51, preserving fulfilment, partial/unavailable
coverage, current admission and retry eligibility. Compatible projections may join
one underlying fill; the client never receives a provider fallback or a gate as
authority. That offline coordinator profile supplies no served protocol, credential
or activation. All existing Task/Verify obligations and human gates remain.
