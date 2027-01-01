---
brief: assay:assay:forge-neutral:44
title: "Shared Git object and fetch reuse qualification trial"
why: "Shared Git objects and fetches could reduce repeated work across agents, but a new daemon would also add cache, permission and maintenance duties. A bounded comparison of our existing common-store/worktree paths can establish whether another mechanism earns its cost."
wave: 11
depends: ["forge-neutral/42"]
unblocks: ["forge-neutral/45"]
effort: M
gate: human
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}
gate-why: "Choose whether the measured common-store and fetch-reuse trial justifies a separately scoped production change. The valid outcomes are reuse the current path, author a bounded improvement, or retain uncertainty. No daemon or live fetch is activated by this experiment."
decision-trigger: spec
issues: []
outcome: none
schema: brief-v2
version: 6
id: 1cb50a0e-129b-4009-a1e1-bf9fe498f765
authored: 2026-10-14 by forge-service authoring
sources:
  - "docs/research/2026-10-22-git-ai-cache-and-source-control.md — requested git-ai techniques amendment, 2026-10-22"
  - "https://github.com/feder-cr/git-ai/tree/ecf3ed5e31b2bb148c501451bd09a32d080f2af1 — inspected cachetier and derived/storage documentation; reference implementation only"
  - "freshness-checked 2026-10-22 @ 49d6511daca94a978fff49c00bceea3a0d8af9e6; existing Tasks, Verify, performance amendments and authority gates preserved"
  - "docs/performance-attribution-spec.md — requested perf-v3 amendment, 2026-10-19 @ 2e02111ed"
  - "2026-10-16 performance authoring amendment, inspected origin/main eba941721; docs/streams/desktools-v2/README.md performance priority"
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
  - "tools/desk/internal/gitcore/sharedreuse_test.go: follow-up forge-neutral/44"
  - "tools/desk/internal/gitcore/testdata/sharedreuse/: follow-up forge-neutral/44"
  - "docs/research/2026-10-14-scion-git-reuse/README.md: follow-up forge-neutral/44"
  - "docs/cellctl-maintenance.md: follow-up forge-neutral/44"
  - "changelog/scion-git-reuse-trial.md: follow-up forge-neutral/44"
  - "statusgen/evaluation/: out-of-scope (existing domain evaluation meaning preserved)"
  - "plugins/assay/skills/: out-of-scope (no caller wired to an unshipped service)"
  - "tools/desk/internal/gitcore/reviewreuse_test.go: follow-up forge-neutral/44"
files:
    - tools/desk/internal/gitcore/sharedreuse_test.go
    - tools/desk/internal/gitcore/testdata/sharedreuse/
    - docs/research/2026-10-14-scion-git-reuse/README.md
    - docs/cellctl-maintenance.md
    - changelog/scion-git-reuse-trial.md
    - tools/desk/internal/gitcore/reviewreuse_test.go
checks:
  - id: "1"
    class: ci
    tags: [flow, mutation]
    run: '(cd tools/desk && r=$(mktemp) && trap ''rm -f "$r"'' 0 && GOWORK=off go test -count=1 -v -run ''^TestSharedGitReuseExperiment$'' ./internal/gitcore/... > "$r" && grep -F -- ''--- PASS: TestSharedGitReuseExperiment '' "$r")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS. Run matched A–E arms (or justified bounded omissions), predeclared thresholds/sample plan and per-technique deltas against optimized B; include access-check and aggregate memory cost. Run the reproducible local-only experiment; exact-source answers match independent literals, raw metrics identify baseline/subject/seeds and no forge network requests occur. A deliberately wrong cached result fails correctness regardless of speed.
  - id: "2"
    class: ci
    tags: [flow, mutation]
    run: '(cd tools/desk && r=$(mktemp) && trap ''rm -f "$r"'' 0 && GOWORK=off go test -count=1 -v -run ''^TestSharedGitReuseLifecycle$'' ./internal/gitcore/... > "$r" && grep -F -- ''--- PASS: TestSharedGitReuseLifecycle '' "$r")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS. Canceled owner leaves admitted waiters usable; failed fills retry within bounds; corrupt/oversized/evicting entries preserve memory bounds and exact coverage. Concurrent disposable clients retain access after another workspace retires; interrupted fetch, removed alternate, maintenance overlap and disk pressure expose safe held/unavailable states. Required evidence survives.
  - id: "3"
    class: ci
    tags: [flow, mutation]
    run: '(cd tools/desk && r=$(mktemp) && trap ''rm -f "$r"'' 0 && GOWORK=off go test -count=1 -v -run ''^TestSharedGitReuseAuthorization$'' ./internal/gitcore/... > "$r" && grep -F -- ''--- PASS: TestSharedGitReuseAuthorization '' "$r")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS. Revocation during fill and denied/coalesced readers preserve credential and quarantine/private-alternate isolation. Shared bytes cannot disclose a private canary through another repo/admission. Query fixture bypasses the route and tests source membership, not only an upper UI filter.
  - id: "4"
    class: ci
    tags: [dereference]
    run: statusgen --root . --consumers --brief forge-neutral/44
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: implementation diff corroborates routing claims. Out-of-scope claims remain reviewer judgments, not gate-certified passes.
  - id: "5"
    class: ci
    tags: [flow, mutation]
    run: '(cd tools/desk && o=$(mktemp) && trap ''rm -f "$o"'' 0 && GOWORK=off go test -count=1 -v -run ''^TestReviewGitReuseTrial$'' ./internal/gitcore/... > "$o" && grep -F -- ''--- PASS: TestReviewGitReuseTrial '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS. A planted wrong baseline or omitted access/maintenance cost cannot justify adoption. Complete preparation cohort isolates context deduplication from optional Git reuse, preserves assigned-head oracle and includes failure/maintenance cost; a wrong cached object fails regardless of latency.
---

# Brief 44 — Shared Git object and fetch reuse qualification trial

## Context

files: `tools/desk/internal/gitcore/sharedreuse_test.go` (planned), `tools/desk/internal/gitcore/testdata/sharedreuse/` (planned), `docs/research/2026-10-14-scion-git-reuse/README.md` (planned), `docs/cellctl-maintenance.md`, `changelog/scion-git-reuse-trial.md` (planned), `tools/desk/internal/gitcore/reviewreuse_test.go` (planned) — Paths not present at the source pin are planned deliverables; existing files are amended only at the named seam. No user-home or out-of-repo configuration is edited.

facts:
- gitcore already has alternate readers and object-store helpers; worktree allocation/retirement and maintenance have existing owners.
- 42 supplies the source-query correctness and measurement boundary. This trial compares implementations at pinned revisions rather than inventing a version-control backend.
- Scion scale is not our measured workload. CPU/latency and object reuse for this fleet have not been established.

layering: existing gitcore and common Git-store maintenance/retirement owners. Pure typed requests and source facts stay independent of
transport/storage/custody; effectful composition remains inside the desk module and R2 store.
Task and served/negative Verify cases below enforce that split.

single-point-of-failure: performance evidence that silently skips retention or access behavior; independent exact-source comparison and denied-source/owner-loss cases constrain the trial.

design-fit:
  owner: existing gitcore and common Git-store maintenance/retirement owners
  contract: none — extend existing read/effect owners and register only the new transport or derived-index responsibility in the named docs
  retires: []
  weight: verbs 0; flags 0; refusals 0; rule-text +0; no production daemon
  why-add: Reuse existing mirror, effect, Git and custody boundaries instead of adding another authority. The named capability fills a concrete missing consumer seam; measure the implemented delta and do not widen it speculatively.

## Read first

Read [the bounded architecture amendment](https://github.com/medici-finance/assay/blob/b59a1dc90ce9f383ba350eca8398fe2f6d934152/docs/proposals/non-ci-architecture/21-forge-service-and-source-queries.md), the stream README's dated forge-service
section, and each dependency brief's current contract. All load-bearing requirements for this
brief are restated here. The architecture draft is not activation approval; refresh its revision,
source paths, active claims and existing decisions before dispatch. Missing required contracts
mean NEEDS_CONTEXT, not an invented substitute or a narrowed acceptance test.

Read the [git-ai research report](../../research/2026-10-22-git-ai-cache-and-source-control.md)
for pinned upstream code, concept mapping and limits. The requirements below are self-contained;
the reference does not authorize adopting Graft or adding a service.

## Human decision

Choose whether the measured common-store and fetch-reuse trial justifies a separately scoped production change. The valid outcomes are reuse the current path, author a bounded improvement, or retain uncertainty. No daemon or live fetch is activated by this experiment.

Options:
1. **Accept the demonstrated bounded design** — accept only the proven scope and failure behavior; keep live credential provisioning and activation as separate operator acts.
2. **Hold for correction** — identify the unproven boundary or budget and revise before acceptance.

Default if no answer: none — blocks until answered.

Acceptance remains pending. This implementation-evidence decision
does not prevent authoring or independent offline fixture work. Existing mirror retention and
webhook payload decisions are not answered by this section.

## Ground rules

- Isolate changes; never push main, merge, ready-flip, release, dispatch workflows or contact live infrastructure.
- Use synthetic data, disposable processes/repositories and explicit local database fixtures; no production tokens or data.
- Preserve role, candidate, unknown-outcome, required audit/budget and canonical acceptance meanings.
- Stop at implemented; independent verification and acceptance remain separate.
- Do not widen an unsupported provider capability or duplicate another store/evaluator to make a test pass.

## Task

1. Build a reproducible experiment using disposable local bare remotes and worktrees, frozen repository seeds and named baseline/subject revisions. Compare current per-operation reads, the existing common-store/isolated-worktree path and coalesced/serialized local-remote fetch. Use existing Git tools/readers; do not introduce a shipped daemon, new global configuration or live network fetch.

2. Vary cold/warm cache, repo size/history, ref/pack count, concurrent clients, sparse work and retained evidence. Exercise native Git and go-git alternate readers. Keep exact FileAt/Diff/MergeBase answers and permitted access identical; source permission and object membership precede reuse.

3. Test object-store owner exit, interrupted fetch, missing alternate, concurrent maintenance, disk pressure and required evidence retention. A disposable workspace retiring cannot invalidate another active reader or delete retained objects. Reuse the existing one-maintenance-owner contract; no age/prefix-based cleanup shortcuts.

4. Declare the experimental workload and decision threshold before sampling. Record p50/p95/p99 latency, fetched bytes, provider-equivalent request count, CPU, object opens, cache reuse, temporary/retained disk, failure recovery and maintenance work. Keep raw samples and platform/tool versions; do not infer a universal performance win from a warm trivial fixture.

5. Write the public report with correctness results and cost/operability tradeoffs. A no-go/current-path result completes the trial. If an improvement is warranted, propose its owner, migration, custody and acceptance budget for a separate brief; do not ship it under this investigation. Detached review heads remain under existing candidate/workspace authority.


### Approved workflow-efficiency amendment — 17 October 2026

Add measured review round/packet/workspace source workloads from desk-tools/37 to the existing
bounded Git reuse trial. Separate savings already obtained by one preparation context from optional
common-store/fetch reuse; keep baseline versions/cache state, concurrent clients, exact-source
correctness, maintenance/failure and retained-object costs. CPU, wall, provider-equivalent attempts
and actual/unknown points are separate. No-go remains successful completion of the experiment; it
grants no daemon/store/cache rollout or implicit adoption.

This is an amendment to unfinished implementation acceptance. Preserve every prior Task, Verify
obligation, risk decision and Evidence entry. All tests named here are planned deliverables; this
authoring change claims no implementation or operational adoption.

### Requested git-ai techniques amendment — 22 October 2026

Use git-ai as a pinned implementation reference, not a new backend. Run the following bounded
comparison through the existing local fixture harness and Git readers; no Graft installation,
network proxy, shipped daemon, live fetch, global config or new production service is required.
Keep existing dependency, effort, gate and ownership boundaries.

1. Freeze and document arms before sampling: A, current per-operation reads; B, existing optimized
   common-store/isolated-worktree readers with shared object cache, persistent alternate readers and
   one review preparation context; C, B plus bounded coalescing of simultaneous exact-source misses;
   D, B plus bounded batched reads/serialized fetch reuse; E, the justified C+D combination. Keep
   local object-read batching and local-remote fetch coalescing distinct in both setup and metrics.
   Attribute C/D/E deltas to B so existing optimizations are not counted as git-ai savings. Omit an
   inapplicable arm only with a recorded reason and coverage limit; do not require a Cartesian sweep.
2. Select representative small and history/pack-heavy seeds, shared and disjoint exact-source
   requests, serial and concurrent clients, cold/warm/evicting state, oversized blobs/listings and
   the existing review preparation cohort. Include authorization/admission on every arm and account
   for its hit-path latency and dependency failures. Declare which reuse is in-process versus across
   processes/hosts; do not extrapolate an in-process result to a distributed cache. Disk tiers and
   preseeded snapshots are deferred unless a bounded local variant fits this trial; any included
   variant pays for seed construction, verification, startup, eviction, restart and retained disk.
3. Before measurements, record repetitions/sample size, run ordering, warmup, absolute and relative
   improvement thresholds, resource ceilings and tolerated tail regressions for the declared target
   workload. Compare matched/interleaved runs; publish spread and insufficient-sample limits for
   p95/p99. Report end-to-end preparation/query latency as well as handler time, CPU, actual object/
   index opens, fetched bytes, coalesced waits, batch sizes, evictions, integrity failures, peak
   aggregate memory/in-flight buffers, temporary/retained disk and maintenance/recovery work.
   Separate real local-remote sends, simulated provider-equivalent requests and actual/unknown forge
   quota data using the existing perf-v3 boundary. A warm hit still pays required access checks.
4. Extend existing negative/lifecycle cases with canceled fill owner and surviving waiters, failed
   fill with bounded retries, access revocation during fill, denied/coalesced callers, wrong-repo/
   same-OID inputs, private quarantine/alternate objects, corrupt cache/seed, eviction and oversized
   request fallback. Check exact answers, completeness, current admission, bounded aggregate memory
   and retained evidence against independent literals/native Git. Faster wrong answers fail before
   performance selection; no sharing of credentials or required evidence deletion is permitted.
5. Produce a per-technique keep/reject/uncertain result against the predeclared thresholds, including
   no-win and negative workloads. A service is not justified by fewer subprocesses, higher hit ratio
   or git-ai's batched-landing benchmark. Prefer an improvement inside existing owners if it meets
   the target. A recommendation to author a separate service brief must show the measured residual
   cross-process/host need, expected incremental benefit over B/the best local arm, and latency,
   memory, storage, authorization, availability, retention, maintenance and recovery budgets. If that
   need was not measured, keep it uncertain. Neither a positive result nor acceptance activates a
   service; a no-go/current-path result successfully completes this trial.

Verify row 1 must produce the matched A–E samples, arm definitions, predeclared decision rule and
independent correctness comparison. Row 2 exercises cancellation, bounds, corruption, eviction and
existing owner-loss/retention cases; row 3 exercises coalesced admission/revocation and private views.
Row 5 compares the complete review preparation cohort and checks that a deliberately misattributed
baseline or omitted access/maintenance cost cannot support the report's adoption conclusion. Keep
all existing named selectors and Evidence. The report must link the resulting raw samples and
separate measured findings from deferred hypotheses in the [research reference](../../research/2026-10-22-git-ai-cache-and-source-control.md).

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


## Pre-mortem and detection

For each critical Verify case, retain the valid control and a deliberately wrong subject
variant: removed permission/generation check, unknown converted to success, wrong source key,
omitted invalidation or unsafe replay, as applicable. The independent expected result must
reject that variant; record the failing control with the restored production pass. Do not
satisfy a flow row with a route registry, a prose legend or zero selected tests. Test fixtures
qualify their named local boundary; provider permission inventories, deployment workload and
operator cutover remain explicit evidence/acceptance obligations.

## Performance reuse amendment — 2026-10-16

Separate transport/setup overhead from native-Git and go-git object/checkout costs in
the trial. Retain the existing no-daemon-by-default conclusion space. Use declared cold/warm
repositories, ref/worktree counts and source revisions; record fetch sharing, object/index
opens, CPU, bytes, external elapsed time and measurement coverage. Credential lookup inside
an existing role executor reuses /58–59 when that consumer is available; this trial does
not invent a broker or pass credentials into statusgen. Existing deskwt prune and cache
admission optimizations remain baseline features. A lower subprocess count alone does not
establish reduced provider requests, disk work or end-to-end time.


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

Keep local source-query/Git object/fetch observations distinct from client service calls and forge-provider HTTP/GraphQL cost. Compare equivalent correctness/freshness/coverage; absent remote quota data is unknown, not zero-cost source work. Reuse bounded origin/kind labels without adding a second profiler.

Extend this brief's existing production-flow Verify cases with these boundary/false-count
negative fixtures; all existing Tasks, exact selectors and Evidence remain obligations.
No service activation or extra dependency on a live collector is introduced.

## Evidence

<!-- Independent verifier records source/subject revision, environment, literal command,
exit, named result, positive and failing control, and date. No result is asserted at authoring. -->

## Review

Gate: human. Inspect actual dependency/import and credential reachability, private data and
count isolation, current authority and unknown outcomes. Tests cannot authorize provisioning
credentials, switching a managed writer, answering a human decision or changing a merge policy.
