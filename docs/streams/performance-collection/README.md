---
stream: performance-collection
repo: medici-finance/assay
serves: assay
status: active
priority: P2
track: platform
issues: []
board: generated
spec: docs/streams/performance-collection/README.md
---

# Optional performance collection

**Status:** approved — the driver's full-scope approval ruling of 21 October 2026: https://github.com/medici-finance/assay/pull/3381#issuecomment-6322683460

**Routes-to:** docs/streams/performance-collection/

Collection can start locally before any database, API or managed cell exists. This stream
owns delivery of optional collection/storage plumbing; it does not replace the semantic
owners of work, runner accounting, measurement definitions or continuing outcomes.
The driver asked on 18 October 2026 for this stream to be unparked, and the approval ruling
above admits the whole stream. Every brief is dispatchable once its `depends:` are met, the
remote-path briefs /03, /04, /05 and /06 included; no brief is held for a later ruling.
The `depends:` of /03 and /05 name only /01; those of /02 also name desktools-v2/63, /64 and /65.
The delivery priority is the local-first path /01 → /02 → /07 → /08. The remote path keeps its
separate scope and gates. Brief dependencies, verification and human gates stay in force. All
existing todo states stay todo. Activation does not enable collection, transmission, deployment
or a new permission.

## Direction and source boundary

The authoring request of 13 October 2026 selects local-first logging, a performance database
separate from cell information, and an API collector. It asks for the missing pieces too.
This design adds an independently deliverable uploader and a complete-path qualification.
TimescaleDB is the selected time-series candidate, subject to the database brief's pinned
Docker/CNPG compatibility, restore and licensing qualification. No live infrastructure is
needed to author or implement these briefs; deployment remains an operator act.

Source inspection: public main `0cb90058470f9608f76b96e2055e7327d9c5c178`, 13 October 2026.
[PR 2853](https://github.com/medici-finance/assay/pull/2853) was open/draft at head
`5648afffd5db3ad76f6a9365679c3e9bd74e98b0`; its implementation is not main or a release.
The first local contract/logger can be built against existing runner interfaces and synthetic
fixtures now. Import of actual `perf-v1` files becomes useful as desk-tools/23 ships; it is
an optional source, not a dependency that holds the local logger or database work hostage.
No second implementation of desk-tools/23's timing hooks is authorized here.

Refresh, 15 October 2026 at public main d430e8f18: the perf-v1 hooks and deskperf
reader are now present on main; desk-tools/23 remains implemented pending independent
verification. The preceding 13 October account is historical. perfdata remains absent.

Read these controlling and proposed sources:

- [Telemetry promise](../../telemetry.md): existing `telemetry-v1` counts-only data,
  exact environment opt-in plus command-line opt-in for transmission, preview before send.
- [desk-tools/23](../desk-tools/brief-23-usage-and-timing-telemetry.md): separately scoped
  local `perf-v1` log and seven-day retention, currently implemented on PR 2853 only.
- [Future architecture](../../proposals/non-ci-architecture/11-target-architecture.md)
  and [storage/recovery](../../proposals/non-ci-architecture/14-storage-forge-graph.md).
- [Continuing operations measurement intent](../continuing-operations/spec.md#5-portable-measurements-before-methodology)
  and [O02/O04 outlines](../continuing-operations/proposed-briefs.md): metric meanings,
  units, sampling, attribution, quality and assessment remain there. These are proposals.
- [graph-execution/06](../graph-execution/brief-06-run-records-and-replay.md): canonical
  execution/run record; this stream copies bounded observations, not a second run authority.
- [graph-execution/26](../graph-execution/brief-26-shared-loop-admin.md): planned durable
  process journal in the cell store. It is not a prerequisite for a local optional sink.
- [Library-first boundaries](../../library-first.md): pure contracts and typed adapters;
  imports do not grant credentials or publication authority.

## What changes in the architecture

| Record class | Owner/home | Optional performance copy |
|---|---|---|
| Work, claims, leases, decisions, effect identities and required audit | Existing operational owners; future cell PostgreSQL database and canonical evidence/approval paths | Selected observations only; never drives admission or acceptance |
| Budget-enforcement usage | Runner/supervisor operational accounting | May be copied after consent; disabling performance collection never resets or disables budget accounting |
| Performance events and coverage | Local append-only segmented files first; dedicated performance PostgreSQL database later | This is the optional store, with independent lifecycle and retention |
| Metric definitions and outcome interpretations | Continuing-operations/quality owners and their versioned definitions | References and versioned derived results; no new AssayScore formula or acceptance predicate |
| Raw prompts, transcripts, credentials and canonical evidence payloads | Existing custody/evidence policies | Excluded from this collection |

A separate **database**, not merely another schema in the cell database, is required.
It may initially share a PostgreSQL server with a cell, with distinct roles, connection
budgets and resource limits; that is logical separation, not an independent failure domain.
No cross-database foreign keys, FDW/dblink bridge, trigger or synchronous dual write.
The collector has no cell-database credential. Cell operation does not depend on the
collector or performance database. Authorized analyses may join exported opaque references;
resolving them back to private work requires the original source's access control.

The new `perfdata/` module is a narrow collection owner: pure event/receipt validation,
local storage and aggregation, storage/transport adapters and thin commands. Its root
contract package and local writer cannot import PostgreSQL clients, HTTP, forge access or
credential custody. Database and server packages are separate imports in the same module.
No new general scheduler, workflow engine, mandatory sidecar or per-operation Git journal.
The new deployment process is justified by ingestion credential and database custody.

## Consent and information classes

Preserve `telemetry-v1`, `perf-v1` and `perf-v2` unchanged, including their switches and payload promises.
The collector does not silently activate statusgen's empty compiled endpoint.
New records use `performance-event-v1`, with explicit profile and collection-policy revision:

- `tool`: fixed-vocabulary measurements, build/platform profile and random source identity.
  Source identity makes records pseudonymous, not anonymous. No work/session references.
- `workflow`: an explicit additional collection profile for correlated work/attempt/evidence
  observations, usage, human-effort declarations and bounded imported outcomes. Use locally
  assigned random opaque aliases for qualified source identities; keep the private mapping
  locally under its own retention/access policy. Unkeyed hashes of repo names are not anonymity.
  Imported sources are read only within explicitly configured paths/scopes.

`ASSAY_TELEMETRY=1` arms local writing only when a new-schema collection profile is explicitly
selected; this does not turn an existing perf-v1 opt-in into consent to workflow collection.
No selected profile means no new-schema writes. Remote sending additionally requires the
explicit `perfdata send --upload` action and an operator-configured destination/auth profile.
Preview exactly the event payload before transmission; never print credentials. A dry run
opens no socket. Each batch rechecks consent. Removing either switch stops further sends;
a request already submitted may complete and its acknowledgment remains reconcilable.
Old local records are never uploaded automatically when upload is enabled: the operator
selects an explicit date/source window and payload profile. Collection-off retains existing
files until policy expiry or explicit deletion; it does not secretly erase them or upload them.

## Event and delivery contract to freeze in brief 01

Every event has schema, immutable event ID, source/epoch/sequence, profile and policy revision,
producer/build version, occurred-at and recorded-at UTC timestamps, kind, bounded payload,
measurement basis and coverage. Collector received-at is additional provenance, never a
replacement for source time. Monotonic elapsed durations are measured at the producer;
cross-host ordering uses causal IDs and reports clock uncertainty. No negative clamping into
an apparently valid interval. Missing and unavailable differ from measured zero.

Workflow events reuse aliased canonical work/candidate/contract/attempt/invocation identities,
parent/retry links and actor role. A session can serve several items: preserve unattributed
or shared overhead instead of fabricating a split. Source epoch changes after mapping loss
prevent false joins. Usage snapshots are cumulative or delta **explicitly**; repeated polls
must never add the same cumulative usage again. Preserve the actual model/profile from
`runner.Profile` and unknown (nil) token/cost values from `runner.Usage`; monetary estimates
carry source/currency/pricing revision.
Human decision latency, decision count and declared hands-on duration are distinct fields.
Measured or estimated duration records its method; no transcript mining to invent minutes.

Kinds cover tool completion, attempt lifecycle/usage, work-stage/hold transitions, review and
verification applicability, human effort, imported CI/outcome observations and collection
health. Only sources actually wired by brief 02 count as covered. Preserve canonical metric
references where available; elapsed stage dwell is not active service time. No source is
required to claim an event it cannot observe, and no scheduled polling job is added here.

Transport is a versioned batch of these same stored events, with bounded count/bytes,
authenticated source scope, and per-event acknowledged/conflicting/rejected results. An ACK
means committed to the configured performance database, not merely received in memory.
Retries retain event identity and payload. Identical duplicates succeed idempotently;
same identity with a different digest conflicts. Concurrent redelivery and lost ACKs are
normal cases. Delivery is at least once inside the retained replay window, not exactly once.
No task-launch, cell-administration or arbitrary-query route belongs to this API.

## Retention, loss and health

Initial local age cap is seven UTC days, matching the existing diagnostic window; add an
explicit bounded byte budget before activation. A full queue drops optional new data with
an attributable gap rather than blocking work or deleting required operational records.
Age expiry applies to unsent data too: record expired-unsent counts/windows where possible,
so no unbounded backlog is implied. Reader reports persisted losses and uncertain coverage;
a full disk or killed producer can lose the loss marker too, which must remain unknown.
Started without terminal observation means unfinished/unknown, not success or confirmed death.

Server retention and byte/ingestion budgets are operator-selected, published before upload,
and versioned. Qualification includes a 90-day analysis window to support existing baseline
use; that fixture is not a universal production retention default. Event deduplication,
accepted replay age and retention are coordinated: reject records outside the replay horizon
rather than resurrecting expired samples. Late arrivals inside the horizon refresh the affected
aggregates; corrected events retain the old record and a typed correction relationship.
Retain counts/sums and mergeable distributions where needed; never average daily percentiles.

Health reports include configured/enabled producer coverage, first/last observation, open
attempts, dropped/expired/unparseable counts, pending bytes/oldest pending event, last successful
ACK, ingest lag and source-history boundaries. A source with no records is unknown unless an
independent complete observation proves zero. Do not infer the denominator from received events.
Historical coverage survives normal restore; loss outside the recovery point is exposed.
Local cleanup, performance database deletion and cell recovery are independent operations.

## Bounded acceptance and remaining operator choices

Local-only acceptance requires a real producer/reader journey with no server/database and
zero network attempts, preserving the underlying operation on disk-full, queue-full and
invalid-record failures. Collection cost includes dropped observations and writer overhead.
Use the existing desk-tools/23 sub-millisecond median append target only for equivalent
small-record local append benchmarks; report p95/max, platform, payload size, concurrency and
collection-on/off end-to-end cost. A durable writer cannot promise zero blocking: use bounded
queueing/flush work, state crash loss, and do not synchronously fsync on the work path.
New end-to-end or fleet-scale budgets require an explicit workload/profile before activation.

Database qualification pins PostgreSQL, TimescaleDB, CNPG and image digest plus architectures;
checks available feature/license terms; proves schema migrations, role separation, restore,
retention and aggregate behavior on a disposable deployment. The served collector's authentication,
source scope, limits and duplicate handling must be exercised at its real HTTP boundary.
CNPG procedures are supplied for a separately authorized disposable cluster; sessions in this
repository never query a live cluster. A static manifest check is not a failover/restore pass.

Before remote activation, an operator must select destination, authenticated source mapping,
allowed profiles, raw/aggregate/dedup retention, byte/rate/query budgets, backup RPO/RTO and
resource separation. These values are not needed for local fixture implementation. Neither
this draft nor its human-gated implementation briefs grants a live endpoint or credentials.

## Existing work and consumer routing

| Existing owner | Disposition |
|---|---|
| desk-tools/23 / PR 2853 | Preserve active scope and all existing retention/privacy tests. Add a version-selected importer; no edits to its in-flight implementation in this authoring change. |
| statusgen/09, `statusgen/telemetry.go` | Counts-only client remains separate; no automatic endpoint activation or wider payload. |
| graph-execution/06 and /26 | Preserve run-record and operational accounting authority. Optional sinks copy observations; future runtime migration carries those sinks rather than creating another journal. |
| continuing-operations O02/O04 | Continue to own metric meanings and interpretation. The bounded transport schema is not `measurement-v1`; future adapters consume it with explicit basis/coverage and preserve canonical run references. |
| Architecture R1/R2/R3/R6/R7 | Brief 01 documents separate storage/consent contracts; 02 wires existing sources and names unavailable future sources; 03–06 qualify storage, serving, transport and migration. No R1–R8 runtime activation dependency for local logging. |
| qualgen, AssayScore, cockpit | Future consumers use a bounded offline export with version/coverage. The three operating reports below are included; full cockpit/score changes and causal improvement claims remain outside this delivery. |

Source-level gaps motivating this work are visible in `statusgen/flow.go` (historian dwell,
unimplemented check-run reader), `statusgen/assayscore.go` (decision-latency proxy), and
`loopadmin/runner/client.go` (in-memory state, future supervisor owns durable journal).
No fresh runtime capacity, churn or complexity baseline was collected. Proceed with bounded
adapters and preservation tests; do not use missing quality evidence to justify a tool rewrite.

## Briefs

<!-- statusgen:briefs:begin -->
| # | Brief | Wave | Effort | Status | Verified | Reviewed |
|---|-------|------|--------|--------|----------|----------|
| 01 | [Local performance event contract, spool and offline report](brief-01-local-performance-event-contract-spool-and-offline-report.md) | 0 | L | blocked | — | — |
| 02 | [Producer adapters for workflow, usage and local performance](brief-02-producer-adapters-for-workflow-usage-and-local-performance.md) | 4 | L | todo | — | — |
| 03 | [Separate TimescaleDB performance database and storage adapter](brief-03-separate-timescaledb-performance-database-and-storage-adapter.md) | 1 | L | todo | — | — |
| 04 | [Authenticated performance ingestion API](brief-04-authenticated-performance-ingestion-api.md) | 2 | L | todo | — | — |
| 05 | [Explicit resumable upload from the local spool](brief-05-explicit-resumable-upload-from-the-local-spool.md) | 1 | M | todo | — | — |
| 06 | [Collection replay, retention, recovery and release qualification](brief-06-collection-replay-retention-recovery-and-release-qualification.md) | 5 | M | todo | — | — |
| 07 | [On-demand three-report bundle and thin skill](brief-07-on-demand-operating-reports.md) | 5 | L | todo | — | — |
| 08 | [Daily report generation and report-pack qualification](brief-08-daily-report-generation.md) | 6 | M | todo | — | — |
| 09 | [Bounded performance issue and repair-PR loop](brief-09-bounded-performance-repair-loop.md) | 9 | L | todo | — | — |
<!-- statusgen:briefs:end -->

## Critical path and dependency waves

The first useful path is `01 local collection contract + desktools-v2/63–65 instrument/propagation/cost contracts → 02 real source adapters →
07 on-demand reports → 08 daily generation`. Collection is delivered and its coverage
checked before report integration. No database, hosted API, general journey schema or
full managed runtime is a prerequisite for local reporting.

- Wave 0: 01 — local contract, bounded spool, coverage and offline reader.
- Wave 1: implemented desktools-v2/61; 03 — separate database; 05 — explicit uploader.
- Wave 2: desktools-v2/63 — v3 local contract; 04 — authenticated ingestion.
- Wave 3: desktools-v2/64 and /65 — propagation and cost observers.
- Wave 4: 02 — version-selected real source adapters after /01 and /63–65.
- Wave 5: 07 — on-demand three-report bundle; 06 — remote-path qualification.
- Wave 6: 08 — daily generation through the same report entrypoint.
- Wave 9: 09 — bounded issue/repair proposal loop, held by its typed graph-execution
  prerequisites (graph-execution/14 is wave 6, /26 wave 8, /16 wave 5). Those external
  prerequisites can dominate delivery time.

The remote path remains `01 → 03 → 04 → 06`, with 02 and 05 also required by 06.
Remote qualification does not hold local 07/08 hostage. The real local head is qualifying
source coverage/retention, not deploying PostgreSQL. Existing perf-v1 import can start
now, but absent historical CPU/call samples cannot be backfilled from delivery activity.
Stream admission covers the whole stream; implementation acceptance and runtime/collection activation remain separate.

## Three operating reports — requested 15 October 2026

The same versioned snapshot and deterministic calculations serve a command, a thin skill,
a daily artifact and future API/cockpit consumers. Reporting reads saved facts only: it
must not mint forge credentials, launch collectors, or contact a provider. Collection is
an independently runnable bounded operation. A missing/stale source is an explicit gap;
a failed capture must not replace a previously good artifact with a zero-filled report.

| Report | Required content | Measurement boundary |
|---|---|---|
| Completed briefs | Daily unique real briefs first entering done, daily reopen/recompletion counts separately, seven-calendar-day rolling average, historical chart and table, per-repository/stream filters | Existing work/lifecycle completion predicate and stable identity. Initial sightings already done are opening balance, not new completions. Backfill observations carry precision and source revision. |
| Stream progress | Since-prior-cutoff stage movements, added/removed/renamed scope, completed/open counts, aging, stalled/paused/blocked work and last meaningful movement | Evidence-backed hold reason, owner and blocker reference/as-of; unknown reason is explicit. A versioned stage/priority aging policy nominates stalls; no universal invented timeout. Current metadata is not a historical explanation. |
| Tool performance | Per day/tool/verb/role/build/platform runs; total, arithmetic Avg and nearest-rank P95 invocation wall, child wall, own-process CPU and forge requests; historical charts/table; per-metric n and coverage | Milliseconds for durations; actual HTTP requests including retries where instrumented. Command count, GraphQL points and requests are distinct. Legacy child/forge counters are lower bounds; own CPU excludes descendants/provider CPU. |

The duplicated requested wall-clock column is resolved as invocation wall and child-process
wall. Child time can overlap and must not be added to parent time. Cross-tool totals are
recorded invocation cost, not elapsed brief duration. Show unknown per field, not zero;
small samples retain n. Tokens/input/output/cache usage and cost appear only where an
approved workflow-profile source supplies them, with actual model and accounting revision.
No synthetic tokens-per-brief allocation from shared session totals.

### Retention and reproducibility

Keep the existing perf-v1 seven-day raw policy unchanged. Before expiry, an explicitly
configured collector persists consented observations or sufficient mergeable distributions
and coverage into the optional local performance store. Support a 90-day fixture/report
window; production raw/distribution/aggregate retention and byte caps are configured,
not a silent extension of consent. Exact retained samples may supply exact nearest-rank
P95; a sketch must be mergeable, versioned and display its error/method. Counts/sums alone
cannot reconstruct P95. Never average daily percentiles or unweighted daily means.

Reports bind source cutoffs/frontiers, identity/cohort/metric versions, timezone, instrument
build/platform, sample counts, missing days, gaps, exclusions and stale inputs. Default UTC
calendar days; an explicit configured reporting timezone controls all panels consistently
and records DST boundaries. Rerunning the same snapshot/config produces equivalent JSON
and charts. A source with no complete observation is unknown, not a zero-work day.
Daily and on-demand generation can select the same snapshot; late data creates a new
version/correction with provenance rather than silently changing a published result.

### Ownership and transition

Work semantics remain with existing lifecycle/flow owners, tool distributions with perfdata,
and interpretation with continuing-operations. The report composes their typed results;
it does not implement a second acceptance predicate or a second work historian. Existing
statusgen flow output is a compatibility input; its current active-stage dwell stays a
labelled proxy. The new performance store never becomes the run/lease/budget authority.
Future R2/R4 process receipts feed the same adapters; R6 serves admitted source snapshots;
R7 consumes the same authorized report API/library. Remote credentials stay outside pure
reducers and the on-demand reader.

A temporary read-only perf-v1 triage reader may rank total tool wall/CPU/calls before 01–08
ship. It is not fleet coverage or a replacement collector. Retire it only after a released
local command reproduces its fixture results and documented coverage limits.

## Later bounded issue and repair-PR loop

07/08 produce observations, not effect permission. Brief 09 adds assessment and proposal
routing through existing intake, worker, review and verification owners; it is a bounded
performance profile of continuing-operations, not another outcomes store or scheduler.

Compare compatible build/platform/workload/cohort distributions under a versioned policy,
with minimum coverage, sample sufficiency, persistence/cooldown, and an explicit baseline.
A high aggregate alone is not a defect. A missing instrument may create a collection-health
finding; it cannot justify speculative product repair. Save no-change, investigate,
propose-change or escalate with evidence and uncertainty. A dry-run performs zero writes.

Use stable subject/rule/baseline/episode identity for one finding and its issue/PR linkage.
Repeated triggers, lost acknowledgments and restart reconcile the same logical effect.
Refresh authority/evidence at effect time. Bound investigations, tokens/cost, CPU/wall,
forge calls, concurrency and issues/PRs per occurrence; failed or unknown accounting holds.
Proposals cannot raise budgets, alter their policy, disable a check, or merge their own PR, and their repair PRs are never admitted to an automated merge lane: the lane-side consumer `deskkit.AdmitAutoLane` (`tools/desk/internal/deskkit/autolane.go`) gains a tripwire that fires on the `performance-repair` label or the `<!-- assay:performance-repair -->` body marker that brief 09's executor writes, or on any `performance-repair` application in the PR's label timeline so a later removal does not clear it. Brief 09 Verify row 3 proves the executor writes both markers and Verify row 6 proves the lane refuses with the executor bypassed. The executor posts as the existing worker App, so authorship is not a third signal.
The worker creates a candidate/draft PR with a reproducer, correctness floor and comparable
before/after measurement. Independent verification and human gates remain intact. A merged
repair is awaiting outcome verification until a comparable after-window demonstrates the
expected improvement or records inconclusive/adverse disposition and next owner.

Local report generation can use an existing authorized periodic host. Managed assessment
and effect execution reuse R2 schedules/leases/budgets, R3 supervision and R4 effect intent/
receipt reconciliation. No new cron daemon, direct forge-writing report command, or database
trigger launches workers. Shadow assessment, then deduplicated issues, then bounded draft-PR
proposals are separate rollout modes; activation requires the applicable recorded policy.

## Workflow-efficiency contract amendment — 17 October 2026

The stream was parked when this amendment was authored.
It is active under the full-scope approval ruling of 21 October 2026: https://github.com/medici-finance/assay/pull/3381#issuecomment-6322683460
/01, /02 and /07 receive bounded phase/correlation, producer and tool-panel acceptance from the approved workflow-efficiency spec. There is no new spool, profile activation or DB/API requirement for early local qualification. See the [delivery map](../../desk-workflow-efficiency-change-map.md#authored-delivery-routing). Existing Evidence and activation gates remain unchanged.

## Local instrument reuse — 2026-10-16

Fresh main already supplies perfrec and statusgen's local adapter. Desktools-v2/61 owns
their compatible boundary/schema evolution; /62 and statusgen/26 own producer phases.
Brief 01 preserves separate correlated collection semantics. Brief 02 consumes the
versioned fixture contract from /61 and therefore moves to wave 2; /06 remains wave 3.
The dependency is one-way: immediate local measurements and credential improvements do
not wait for this stream, a collector or a database. Import old/new timing bases and
availability explicitly; do not fabricate comparable zeroes or additive nested time.

## Perf-v3 source and reporting amendment — 19 October 2026

[The attributed local contract](../../performance-attribution-spec.md) supersedes v2-only
future instrument intent. Main 2e02111ed has perf-v2 (/61 implemented); no v3/perfdata is
claimed. The preceding dated reuse schedule is historical. This amendment does not change the stream's admission state.

/01 freezes collection meanings independently; /02 imports all three local instrument versions
after /63–65, using the existing source/epoch alias mapper. Local identifiable workflow v3 is
not an upload payload: qualified work/native harness locators cannot enter this spool,
preview or network. Agent/session/invocation/parent relationships, desk versus execution role,
request-duration distributions and measured/estimated/unknown point coverage survive the
bounded aliased contract through /03–06 storage/delivery and /07–09 reporting/assessment.
No historical work/agent/cost inference, recursive child charging or default-profile widening.

Current local reporting path: `/01 + /63 → /64 and /65 → /02 → /07 → /08`.
Waves 0,2,3,4,5,6 reflect that path; /09 remains wave 7 due to independent runtime inputs.
Separate DB/API work /03–05 still starts from /01 and does not block local v3 or reports.
Waves recalculated 2026-12-03 (#7811): /09 is wave 9, one after graph-execution/26 (wave 8).

### Query/cache versus provider reporting

Client service operations/attempts, server handler/cache/coalescing observations and actual
upstream direct/passthrough/refresh/poll/repair cost retain separate kinds and coverage under
the [v3 contract](../../performance-attribution-spec.md#querycache-service-and-passthrough-boundaries).
Shared upstream work is counted once, and missing server data is not a cache hit or zero
provider cost. /01–02 and /06–08 carry the same synthetic layered journey through local import,
retention/replay and on-demand/daily reports; no source-specific replacement collector.

## Proposed review-profile consumer — 15 October 2026

[Review profiles](../review-profiles/spec.md) add bounded assessment/cost consumers;
they do not change the collection or consent contract above. Adapter brief 02 must
preserve profile/run/attempt references, model/prompt/router/workload versions, observed
CPU versus unavailable CPU, token categories, forge/GH calls, packet/benchmark overhead,
failed/retry work and source coverage. No raw prompt, source packet or finding payload
is added to the optional transport. Workflow correlation still needs explicit consent.
Required CI benchmark evidence and budget accounting remain canonical elsewhere and
continue with collection off. Local imported-output calibration does not wait for this
collector. Continuing-operations owns interpretations; review-profiles owns assessment
validation, not metric formulas or an independent run ledger.
