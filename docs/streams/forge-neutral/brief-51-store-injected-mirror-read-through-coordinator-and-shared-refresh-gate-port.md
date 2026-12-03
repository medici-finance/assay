---
brief: assay:assay:forge-neutral:51
title: Store-injected mirror read-through coordinator and shared refresh gate port
why: "A missing or stale shared answer should trigger one admitted refresh, while equivalent readers wait for that result. A reusable coordinator makes failures and cooldown visible without making every client poll the forge or waiting for write execution features."
wave: 3
depends: ["forge-neutral/46"]
unblocks: ["forge-neutral/53", "forge-neutral/54"]
split-from: forge-neutral/37
effort: M
gate: human
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}
gate-why: "Read-through orchestration controls when private forge observations may be refreshed and returned. Accept the demonstrated admission, shared-gate and bounded-demand contract; fake storage proves neither durable coordination nor permission to expose a service."
decision-trigger: spec
decision-issue: 5399
ruling: "https://github.com/medici-finance/assay/issues/5399#issuecomment-6923692736"
issues: []
schema: brief-v2
version: 12
outcome: none
design: DR-forge-library
authored: 2026-11-03 by statusgen newbrief
sources:
  - "authoritative contract source: commit a1ffbc0e47708dcea430b59ccb89c466c71e7aee; this authoring adoption carries no runtime implementation or acceptance claim"
  - docs/streams/forge-neutral/brief-37-scoped-forge-mirror-with-persisted-freshness-coverage-and-polling-repair.md
  - docs/streams/forge-neutral/brief-50-join-admitted-incremental-reads-to-mirror-observations.md
  - docs/proposals/non-ci-architecture/22-forge-service-and-source-queries.md
  - docs/streams/decisions/DR-forge-library.md
  - docs/library-first.md
  - docs/go-engineering.md
  - docs/performance-attribution-spec.md
  - "freshness-checked 2026-11-03 @ bb18a372b2b498e679922f5b83f6736d4b87fd01 (main); no refresh coordinator or canonical workflow store exists"
  - "read-through requirements amendment: medici-finance/assay#5394 at 46f46b17c8372d688a0bc666b806d6b7e66cc120; reconcile the current published amendment before dispatch"
exec-tier: strong
exec-tier-why: "Concurrency, cancellation, admission epochs and a partial nil-error source result cross independent boundaries; a process-local coalescer can appear correct while separate coordinators stampede."
domain: complicated
consumers:
  - "forgeread/refresh/: fixed-here (coordinator and typed gate port only)"
  - "forgeread/mirror/query.go, forgeread/mirror/kernel_test.go: fixed-here (canonical guarded snapshot acquisition and explicit-time evaluation; no transport or custody)"
  - "forgeread/README.md, docs/contracts.md, changelog/mirror-read-through-coordinator.md: fixed-here"
  - "tools/forge-import-check/, tools/desk/internal/regression/mirrorimports_test.go, tools/desk/internal/deskkit/citrigger_test.go: fixed-here (closed-target checker reuse and existing CI reader)"
  - "workflow/store/: follow-up forge-neutral/54 (one R2-owned production refresh-gate adapter and persistence integration; no implementation here)"
  - "tools/desk/internal/deskkit/: follow-up forge-neutral/54 (joined mapper, admitted composition and durable flow; source-only mapper contribution remains separate)"
  - "forgeread/service/, forgeread/client/: follow-up forge-neutral/39 (wire contract stays separate)"
  - "tools/desk/internal/forgeservice/: follow-up forge-neutral/40 (authentication, remote serving and executor custody stay separate)"
  - "statusgen/: out-of-scope (no subpackage import, evaluator change or caller cutover)"
---

# Brief 51 — Store-injected mirror read-through coordinator and shared refresh gate port

## Context

files:
- `forgeread/mirror/query.go`
- `forgeread/mirror/kernel_test.go`
- `forgeread/refresh/types.go`
- `forgeread/refresh/gate.go`
- `forgeread/refresh/coordinator.go`
- `forgeread/refresh/coordinator_test.go`
- `forgeread/refresh/boundary_test.go`
- `forgeread/README.md`
- `docs/contracts.md`
- `changelog/mirror-read-through-coordinator.md`
- `tools/forge-import-check/check_env_imports.go`
- `tools/forge-import-check/check_env_imports_test.go`
- `tools/desk/internal/regression/mirrorimports_test.go`
- `tools/desk/internal/deskkit/citrigger_test.go`

Boundary reuse edits the listed existing checker and CI reader; no workflow edit.

Preserve QueryScope's explicit-time evaluation contract. Factor its existing admission/store
acquisition into ReadScopeSnapshot, which returns an owned raw snapshot or an explicit
unavailable reason without evaluating freshness. The coordinator samples its trusted clock
AFTER every acquired query/baseline snapshot and before evaluation or PlanRefresh. A
concurrent committed observation is not future merely because I/O began earlier; timestamps
truly beyond the post-read clock still refuse. Preserve current admission/caller/deadline
checks at release and the independently captured source-observation time; do not retimestamp
coverage, add a clock callback to the kernel, or change Gate/store semantics.

facts:
- At the pinned main, `forgeread/mirror` exports `QueryScope`, `PlanRefresh`, `Source.Scan`, `PlanScan` and `Store.Read/Apply`. `PlanRefresh.NotBefore` is advisory; it neither schedules nor provides cross-process ownership. The reference store is synthetic conformance support, not runtime persistence.
- `/47` and `/48` supply admitted incremental reads and the native decoded response bound. Their provider-to-kernel mapper is a separate contribution. Consume that port; do not write another provider walker or move credentials here.
- `workflow/` and a shared refresh gate do not yet exist. R2 owns one PostgreSQL database and migration set; this brief supplies no alternative store, in-memory production gate or process-local failure cache.
- This is a bounded early contribution. Full `/37` retains every original Task and all 23 Verify rows, especially persisted joined row 23. Real PostgreSQL gate/store conformance, chosen retention, scheduler, served caller authentication, reader cutover and activation remain unproved.

layering: `forgeread/refresh` is a stdlib-only sibling of the pure mirror package. It orchestrates injected mirror Source/Store, explicit time and trusted policy through a typed shared-gate port. No HTTP, database, credential, OS/environment, process, daemon or wire adapter enters this package; no kernel algorithm is copied. Rows 1–8 exercise that boundary.

design-fit:
  owner: mirror semantics remain forgeread/mirror; orchestration is forgeread/refresh; durable refresh ownership/accounting remains the canonical R2 store
  contract: "S-forge-mirror in docs/contracts.md; extend its composition boundary with one read-refresh gate port, preserving execution claims and effect authority"
  retires: []
  weight: "verbs 0; flags 0; production stores 0; production credentials 0; one coordinator package and typed port"
  why-add: "The kernel intentionally does not schedule or coalesce. A single store-injected coordinator supplies that missing composition without copying its planners, adding client pollers or waiting for write/execution delivery."

single-point-of-failure: the shared gate's acquire/join/completion and retry-eligibility state. The independently admitted Source and Store still reject foreign/revoked scope, and the Store independently refuses incomplete watermark advancement. Gate ownership never grants data permission. Missing gate state holds the fill instead of falling back locally.

## Read first and architecture pickup

Read current `/37`, `/46`–`/48`, DR-forge-library, library-first and Go engineering guidance, the current read-through amendment, and the actual mapper/foundation child contracts. Record their revisions, actual APIs, source availability, and continue/adapt/hold before implementation. Mapper50 is a compatibility reference and later real-source integration owner, not an offline start dependency: Source.Scan, ScanResult and Store already exist in46. The coordinator treats Observation as opaque and compiles without50's additional presence fields. Its authoring commit is retained in genuine merge history, without claiming implementation delivery. Actual50+51+PostgreSQL qualification remains the joined integration owner; do not invent another mapper. No graph-execution admission, claim, outbox or effect prerequisite is added to this offline orchestration unit.

The real critical-path head for durable read-through is the canonical R2 foundation and shared-gate adapter, absent at the inspected main. Independent coordinator implementation can proceed with the explicit substitutes below; it cannot claim that head delivered.

## Human decision

Accept or hold the demonstrated read-refresh coordination boundary. The contribution uses only synthetic observations, an injected reference store and a shared stateful test gate. It introduces no production data copy, credential, listener or deployment. Acceptance would cover current authorization checks, isolated shared refreshes, bounded caller demand and truthful unavailable outcomes. It would not certify a durable gate, choose private-content retention or activate remote access.

Options:
1. Accept the demonstrated bounded contribution, retaining separate durable integration and activation gates.
2. Hold for a named correction to its scope, resource limits or failure behavior.

Default if no answer: none — blocks until answered

This decision gates acceptance and activation. Offline implementation and synthetic evidence preparation may proceed. The executor prepares the concrete evidence decision at the spec trigger; it does not claim the human has accepted it.

## Ground rules

- Own isolated worktree and draft PR; no main write, merge, ready flip, release, workflow trigger or live infrastructure contact. Export `KUBECONFIG=/dev/null`.
- Test fixtures only. No real provider, ambient DSN, private data, credential discovery, daemon, wire DTO, command, client fallback or new storage backend.
- Only the canonical R2 adapter may implement production refresh ownership/accounting and failure cooldown. A missing/unreachable gate yields held/unavailable with zero Source calls; never substitute a local mutex, singleflight map, cache file or per-process retry allowance.
- Preserve `/37` row 23 and all existing acceptance/gates. Keep `/39`–`/40` custody and exposure held; this package is no authentication or service rollout.
- Permission loss reports a retention-decision signal and no content. Do not implement retain/purge actions before the existing human retention ruling. A truncated or oversized 404 classification alone never authorizes purge.
- Stop at implemented. Independent verification and human acceptance remain separate. Unknown exact model identity supplies no attestation.

## Task

1. Implement one typed read-through entry point over injected `mirror.Store`, `mirror.Source`, current `mirror.Admission`, explicit clock and finite trusted policy. On a sufficient fresh result return the actual `QueryScope` result without a source attempt. Otherwise perform the real sequence `QueryScope → PlanRefresh → gate acquire/join → Source.Scan → PlanScan → Store.Apply → QueryScope`. Re-read after joining another owner and before returning; a successful source call alone is never fulfilment. The supported query is the existing kernel scope/freshness query, with an optional requirement that every returned change has complete existing Reviews coverage. A sufficient result is current-admission, fresh Complete scope coverage and every requested existing population complete; a fresh genuinely empty complete scope remains a positive result. Refuse unsupported depth/fields explicitly rather than inventing an unfillable query or a policy boolean. Reuse kernel planners and admission checks, not parallel implementations. Preserve mapper records, explicit unknown fields and nil-versus-empty collections; never infer required body/review coverage from an empty value.
2. Define a narrow refresh-gate port with acquire-or-join, bounded wait/observation, current owner generation, completion and retry eligibility. This is read-refresh ownership/accounting only: no work claim, action admission, executor capability or effect intent. The base-fill key binds actual source population/operation, provider/host/canonical repository/kind, composition-derived admission, access/configuration epochs and trusted policy class/epoch. Projection differences do not split a compatible underlying fill. Per-caller accounting additionally binds the trusted caller identity; request text cannot choose a principal, epoch, policy or limit. Validate requested freshness/depth against that policy before gate access; client input cannot mint unlimited force-refresh demand.
3. Require the canonical R2 adapter to atomically bind a successful `Store.Apply`, its current refresh generation and gate completion/cooldown in the same store transaction. An old owner cannot publish after takeover even while holding the still-current expected snapshot version. Failed-fill completion records failure/retry eligibility and cannot promote coverage or advance LastComplete or LastInventory. A partial update may retain observed facts but never deletes prior rows or claims completeness; expected snapshot version alone is insufficient. Preserve the explicit Store.Apply seam through a typed gate-bound adapter; no generic transaction callback or arbitrary SQL port. This brief defines/qualifies the port with fixtures only. The production PostgreSQL implementation and independent bypass tests remain `/37` integration obligations.
4. Equivalent misses in two separately constructed coordinators sharing only their injected gate/store cause one source walk. Failure eligibility and cooldown live in that shared gate; no local map owns them. A failed attempt, partial nil-error scan, unfulfilled not-modified result or incomplete requested review population remains explicitly partial/unavailable and consumes the bounded failure interval. Preserve prior rows and LastComplete. Only a result sufficient for the actual query clears the relevant failure state. Authoritative observed absence is distinct from transport/permission failure. At cooldown expiry allow one gate-owned bounded retry in the synthetic profile, not one retry per caller. Current ScanResult/native receipts and Completion carry no qualified provider retry floor; fixture cooldown/RetryAt is not HTTP Retry-After proof. Real source/gate integration stays held until the joined owner carries typed qualified retry timing or an explicit unknown-retry hold. No body/header stash or blind fixed-interval production substitute is permitted.
5. Enforce explicit finite trusted limits for active fills, queued callers, waiter time, source deadline/Scan-attempts and retained failure entries/expiry, scoped per caller and admission. Missing/invalid policy holds. Saturating caller A cannot starve an eligible caller B under the configured fairness rule; A's quota refusal neither poisons B's cache/gate result nor creates a global failure entry. Reject excess demand visibly and count it separately. Capacity pressure cannot evict an unexpired failure entry into a fresh allowance; hold new demand or use the gate's existing bounded admission rule until expiry. Unknown shared usage holds rather than resetting per coordinator. Do not invent universal production thresholds: fixtures state their finite values; production policy is injected and remains unactivated. Count coordinator Scan attempts separately from the source owner's page, byte and provider-retry budgets; never claim one Scan means one native request or install a second retry policy.
6. Separate waiter cancellation from shared owner lifetime. Cancelling one waiter releases its queue/budget accounting and cannot cancel another admitted caller's fill. The fill itself has a bounded coordinator-owned lifetime and release/completion path. No detached unlimited goroutine survives all demand or a deadline. Revalidate current admission and epochs before Source access, Store.Apply and the final query. Changed/revoked access refuses without returning stale private rows.
7. Add stateful fake-gate and reference-store fixtures only in test files. Two independently constructed coordinators must share no private coalescer state. Exercise stale generation, takeover, crash/unknown completion, gate outage, cross-admission and caller-quota negatives, partial nil-error results, useful complete-empty and nonempty positives. Mutate actual coordinator decisions, not only test doubles; restore every plant and rerun named tests. Record which lower controls are fixture contract evidence and which require future real PostgreSQL proof.
8. Preserve root/offline and mirror boundaries, current operation inventory and no-dependency module manifest. Update README and the existing semantic-owner register; do not add a competing meaning/register. Record own source attempts, coalesced waits, bytes and cache outcomes only through an injected bounded observation seam compatible with perf-v3; unknown instrumentation is unknown, never measured zero or a copied waiter total.

## Interface contract and substitution limits

The shared-gate composition admits only `Limits.Refresh.FailureBackoff == 0`.
Reject any nonzero value, including negative values, before store reads, gate acquisition,
quota debit or source work; do not silently derive a different policy. The canonical R2 gate
is the sole shared retry-eligibility authority here, including provider-qualified retry floors
when joined later. Its trusted configuration/profile validation must enforce the same zero
kernel-backoff policy. Old incompatible profiles remain held until explicitly replaced.
The standalone mirror planner retains its general nonzero advisory-backoff support unchanged.
A kernel NotBefore non-attempt is never an unqualified source failure or permission to slide
shared cooldown. Test positive zero and explicit 10-second, 3-minute and negative refusals
with zero I/O, alongside existing actual cooldown-expiry and review-only partial controls.

Inputs are a currently admitted scope and query, trusted caller/policy/epoch facts, explicit time, source/store and a shared gate. Outputs preserve `mirror.Result` plus explicit fulfilment/held/unavailable, typed reason and retry eligibility; they grant no authority. Gate references and owner generations are opaque, scoped and never credentials. A gate refusal is not a successful empty query.

Only a typed stale-generation error from Gate.Wait may trigger a guarded current-snapshot
requery, without another Acquire, source attempt or retry loop. Return success only if that
snapshot satisfies this caller's complete observation/freshness requirements under current
caller/admission/deadline checks, including after Leave I/O. If recovery is insufficient,
future-dated or revoked, retain an explicit hold/error and no released rows. Other gate errors
and multi-error holds are not recovered this way. The old ticket's Leave outcome remains
UNCHECKED even when a current snapshot is sufficient; it cannot clear/install failures for
a rotated generation. Exact old-ticket accounting release remains the canonical adapter's
obligation. Do not pin completed generations while old weak readers remain: stronger reads
must still acquire/complete a needed refresh under concurrent weak traffic. Qualify these
cases through the existing gate-fence/shared-read tests and compiling removal controls.

Demand carries one bounded observation requirement class: whether existing Reviews must be complete. It does not add arbitrary freshness, projection or request identifiers to the base fill key. Compatible demands retain one underlying fill; source-failure eligibility and query-qualified failure eligibility are separate shared records. After its actual requery, each waiter supplies a typed Leave outcome bound to its ticket, refresh generation and exact queried snapshot version. A current authorized unfulfilled outcome records the relevant bounded shared cooldown; a fulfilled outcome clears only the relevant requirement failure. Cancellation, expired deadline, admission/epoch denial and refusal are unchecked outcomes that cannot install shared failure. A late unfulfilled outcome from an older generation or snapshot version must not poison a later qualified recovery, including when another waiter in the same original fill is delayed. Canonical R2 persists this outcome/accounting atomically; the fixture supplies no production backend. Recheck current caller authority, repository admission and deadline after Leave I/O before releasing any rows.

Use the canonical pure Completion.ReviewOnlyPartial classification before normalizing an owner's query: a matching partial update caused by RequireReviews, with no admission refusal or explicit source Failure. Persist that class only with a qualified completed generation and its applied snapshot version. A joined weaker base waiter must not install a Requirements=false cooldown solely because that stronger owner conservatively left the scope Partial. Its next admitted base read may perform the existing one bounded refetch. The stronger requirement still receives its shared failure; actual incomplete source populations retain explicit Failure and source cooldown. This does not change Task4's LastComplete preservation or turn unknown reviews into complete coverage. Test both owner/waiter orderings and remove the classification guard to prove the reverse-order fixture fails.

Expose a narrow pure snapshot evaluator in the existing mirror semantic owner, reusing its validators and freshness/permission result computation. QueryScope delegates to that evaluator after its existing admission and store-read checks; all refusal behavior remains. The evaluator accepts only an already-owned typed snapshot and explicit Query/time, performs no I/O and grants no authorization. After the last observer or Leave callback, refresh performs current caller/admission/deadline checks, then uses the evaluator with trusted current time and no later callback or I/O before return. Source completion time is captured immediately when Scan returns, before diagnostics; scan-call counts are emitted only after that actual invocation, with no observer between final authorization and Scan. Do not copy time/coverage rules or add a Store wrapper. Test actual observer and Leave callbacks that revoke access or advance time beyond freshness, truthful scan counts, plus pure evaluator validation and detached copies.

| Boundary | Real in this contribution | Substitute or absent | Evidence limit / replacement owner |
|---|---|---|---|
| Query/planning/application/requery | Imported production mirror kernel and production coordinator | Test reference Store | No durability; `/37` runs the same cases with canonical PostgreSQL Store |
| Source | Existing Source port and mapper contract | Scripted synthetic Source | No provider/custody qualification; mapper child owns actual mapping and `/37` joins its admitted implementation |
| Refresh ownership/failure eligibility | Production port and coordinator use | One shared stateful fake gate across two independent coordinators | No cross-process or restart claim; canonical R2 adapter and `/37` real PG tests must replace it |
| Caller scope/policy | Current production admission checks | Mutable synthetic capability and finite trusted policy | No authenticated remote caller; `/39`–`/40` retain their gates |
| Effects/execution/activation | None | Absent | No claim, executor, listener, scheduler or activation promise |

Provider retry timing is absent at the inspected admitted port; configured fixture cooldown is only shared-failure suppression evidence. Real provider retry eligibility remains unqualified and held for the joined integration owner.

Tests set up fresh reference store and fake gate per case, seed only synthetic records, explicitly drive time and cancellation, and reset/close all owned work at teardown. Missing gate, store or policy cannot turn into another implementation. Future real-adapter qualification must retain these cases and add independent-process/restart and direct-SQL bypass controls; replacing a fixture never inherits its evidence automatically.

## Verify

Named tests exercise the delivered coordinator and kernel through explicit synthetic Source/gate/reference-store fixtures. No PostgreSQL, provider, custody or activation pass follows. Missing packages/tests or required fixtures fail; no skip-to-PASS. The existing cross-module trigger/staleness instruments currently skip on their absent legacy tools.yml fixture; that gap is recorded on issue5390, never credited as passing coverage.

| # | Class | Command | Expect |
|---|---|---|---|
| 1 | check:ci +flow +mutation | `(cd forgeread && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestRefreshJoinedFlow$' ./refresh/... > "$out" && grep -F -- '--- PASS: TestRefreshJoinedFlow ' "$out")` | named PASS; actual kernel/coordinator sequence fills cold scope and reuses fresh nonempty/complete-empty answers with no extra source call. Mutate coordinator to return source success without applying/requerying; the test fails. |
| 2 | check:ci +flow +mutation | `(cd forgeread && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestRefreshSharedGate$' ./refresh/... > "$out" && grep -F -- '--- PASS: TestRefreshSharedGate ' "$out")` | named PASS; two separate coordinator instances, 50 equivalent callers synchronized at the source boundary and one shared fake gate/store produce one scripted source inventory; compatible projections join it. Mutate production gate use to a per-coordinator coalescer; observed source count exceeds one. Fixture contract evidence only, no cross-process claim. |
| 3 | check:ci +flow +mutation | `(cd forgeread && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestRefreshFailureBackoff$' ./refresh/... > "$out" && grep -F -- '--- PASS: TestRefreshFailureBackoff ' "$out")` | named PASS; transport failure and partial nil-error leave prior watermark/rows and explicit unfulfilled coverage; a second coordinator makes zero attempts inside shared cooldown, then one retry at expiry. Mixed base/required-review waiters retain one fill and shared requirement-qualified cooldown, without sliding expiry or poisoning weaker demand. A sufficient recovery alone clears relevant failure. Mutate nil error into fulfilled or keep cooldown locally; the named test fails. |
| 4 | check:ci +flow +mutation | `(cd forgeread && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestRefreshScopeEpochs$' ./refresh/... > "$out" && grep -F -- '--- PASS: TestRefreshScopeEpochs ' "$out")` | named PASS; separate admissions/access/config/policy epochs never share unauthorized rows or failures. Compatible projections still share base fill. Revocation during a fill refuses publication/return. Mutate the production key or skip final authorization; the canary/isolation assertion fails. |
| 5 | check:ci +flow +mutation | `(cd forgeread && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestRefreshFairBudgets$' ./refresh/... > "$out" && grep -F -- '--- PASS: TestRefreshFairBudgets ' "$out")` | named PASS; finite fixture limits bound queue/fills/wait/attempts/failure retention; saturated A is rejected, eligible B completes under the stated fairness rule, and A's quota refusal never poisons B or creates a source-failure entry. Mutate per-caller accounting to one global denial; B's positive control fails. |
| 6 | check:ci +flow +mutation | `(cd forgeread && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestRefreshWaiterCancel$' ./refresh/... > "$out" && grep -F -- '--- PASS: TestRefreshWaiterCancel ' "$out")` | named PASS; cancel one waiter while another receives the shared result; waiter accounting releases and all work terminates by its finite owner deadline. Mutate shared lifetime to the first waiter's context; the surviving caller fails. |
| 7 | check:ci +flow +mutation | `(cd forgeread && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestRefreshGateFence$' ./refresh/... > "$out" && grep -F -- '--- PASS: TestRefreshGateFence ' "$out")` | named PASS; missing/unreachable gate causes held/unavailable and zero Source calls, with no local fallback. Fixture takeover rejects stale owner's Apply/completion even with unchanged snapshot version; unknown completion re-queries rather than replaying blindly. Mutate production bypass of gate ownership or fallback; named test fails. Late same-fill waiters cannot poison recovered generation/version; independent generation and actual snapshot-version controls refuse stale outcomes. Real SQL atomicity is explicitly not credited. |
| 8 | check:ci +dereference +mutation | `(cd forgeread && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestRefreshBoundary$' ./refresh/... > "$out" && grep -F -- '--- PASS: TestRefreshBoundary ' "$out" && GOWORK=off go test -count=1 ./...)` | named PASS and module suite PASS; actual production dependency closure has no HTTP, SQL, process, credential or external-module access, and row12 independently reuses the shared environment-import checker for direct decoded os/syscall imports; root imports no subpackage and pure mirror never imports refresh. A planted forbidden import is rejected; useful injected gate/source controls remain. Rows 2 and 7 independently reject a process-local production gate/fallback. |
| 9 | check:ci | `cd forgeread && GOWORK=off go test -race -count=1 ./refresh/...` | exit 0; all named coordinator cases pass under race; no owned work/blocked waiter leaks at teardown. |
| 10 | check:ci +dereference | `statusgen --root . --consumers --brief forge-neutral/51 --delivery 8d7308e4f8db3c042f29898113694f7a79264511 --base 2f2fa9f4bfc475463212e2d8ca2e754432b508c6` | Pre-merge on the implementing branch: exit 0; actual fixed-here edits corroborate, deferred routing proves no producer use, and unchecked remains unchecked. Before post-merge verification, bind this row to the independently established immutable mainline delivery and its first parent with --delivery and --base. A branch-relative check on merged main is never a pass. Authoring claims no implementation delivery. |
| 11 | check:ci +flow +mutation | `(cd forgeread && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestRefreshReleaseAuthority$' ./refresh/... > "$out" && grep -F -- '--- PASS: TestRefreshReleaseAuthority ' "$out")` | named PASS; deterministic Store.Read revokes caller, repository admission or access epoch after the initial check. Fresh, joined and completion returns expose zero rows. Gate Leave then independently revokes admission/caller/epoch or expires the deadline; final release still returns zero rows. Observer/Leave callbacks that advance trusted time past MaxAge cannot remain fulfilled; canonical pure evaluation validates/ages detached snapshots without I/O or authorization. Mutate post-I/O release checks independently and the named controls fail. |
| 12 | check:ci +dereference +mutation | `GOWORK=off GOPROXY=off GOTOOLCHAIN=local go run tools/forge-import-check/check_env_imports.go forgeread/refresh` | exit 0; output is 0; the existing closed-target checker scans refresh. Existing mirror/events and arbitrary-target refusals remain; compiler-valid raw/escaped forbidden imports planted independently in refresh are rejected by the actual always-on checker fixture suite. No arbitrary target or environment access is admitted. |

## Evidence

<!-- Independent verifier records command, exit, named result, exact subject/environment and date. No prospective runtime PASS is authored here. -->

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `(cd forgeread && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestRefreshJoinedFlow$' ./refresh/... > "$out" && grep -F -- '--- PASS: TestRefreshJoinedFlow ' "$out")` | pass exit=0 sandbox=container-netns | sha256:47a38b2fcbf9 | 2026-11-18 | assay-verifier-app[bot] @ 379852bcad72 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=2f2fa9f4bfc4 red rc=1 · head=379852bcad72 · delivering=8d7308e4f8db output=sha256:a5f305738d542cb0a2d2030ba8358ca1ed9f4f1925eac7867a1c9642f17d4fac log=row-000001.log |
| 2 | `(cd forgeread && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestRefreshSharedGate$' ./refresh/... > "$out" && grep -F -- '--- PASS: TestRefreshSharedGate ' "$out")` | pass exit=0 sandbox=container-netns | sha256:dafc0b7ec197 | 2026-11-18 | assay-verifier-app[bot] @ 379852bcad72 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=2f2fa9f4bfc4 red rc=1 · head=379852bcad72 · delivering=8d7308e4f8db output=sha256:a5f305738d542cb0a2d2030ba8358ca1ed9f4f1925eac7867a1c9642f17d4fac log=row-000002.log |
| 3 | `(cd forgeread && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestRefreshFailureBackoff$' ./refresh/... > "$out" && grep -F -- '--- PASS: TestRefreshFailureBackoff ' "$out")` | pass exit=0 sandbox=container-netns | sha256:51db40dddd68 | 2026-11-18 | assay-verifier-app[bot] @ 379852bcad72 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=2f2fa9f4bfc4 red rc=1 · head=379852bcad72 · delivering=8d7308e4f8db output=sha256:a5f305738d542cb0a2d2030ba8358ca1ed9f4f1925eac7867a1c9642f17d4fac log=row-000003.log |
| 4 | `(cd forgeread && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestRefreshScopeEpochs$' ./refresh/... > "$out" && grep -F -- '--- PASS: TestRefreshScopeEpochs ' "$out")` | pass exit=0 sandbox=container-netns | sha256:edc771435ffa | 2026-11-18 | assay-verifier-app[bot] @ 379852bcad72 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=2f2fa9f4bfc4 red rc=1 · head=379852bcad72 · delivering=8d7308e4f8db output=sha256:a5f305738d542cb0a2d2030ba8358ca1ed9f4f1925eac7867a1c9642f17d4fac log=row-000004.log |
| 5 | `(cd forgeread && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestRefreshFairBudgets$' ./refresh/... > "$out" && grep -F -- '--- PASS: TestRefreshFairBudgets ' "$out")` | pass exit=0 sandbox=container-netns | sha256:fd05d5ac747a | 2026-11-18 | assay-verifier-app[bot] @ 379852bcad72 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=2f2fa9f4bfc4 red rc=1 · head=379852bcad72 · delivering=8d7308e4f8db output=sha256:a5f305738d542cb0a2d2030ba8358ca1ed9f4f1925eac7867a1c9642f17d4fac log=row-000005.log |
| 6 | `(cd forgeread && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestRefreshWaiterCancel$' ./refresh/... > "$out" && grep -F -- '--- PASS: TestRefreshWaiterCancel ' "$out")` | pass exit=0 sandbox=container-netns | sha256:aa111de50a54 | 2026-11-18 | assay-verifier-app[bot] @ 379852bcad72 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=2f2fa9f4bfc4 red rc=1 · head=379852bcad72 · delivering=8d7308e4f8db output=sha256:a5f305738d542cb0a2d2030ba8358ca1ed9f4f1925eac7867a1c9642f17d4fac log=row-000006.log |
| 7 | `(cd forgeread && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestRefreshGateFence$' ./refresh/... > "$out" && grep -F -- '--- PASS: TestRefreshGateFence ' "$out")` | pass exit=0 sandbox=container-netns | sha256:ac3d8a2c5989 | 2026-11-18 | assay-verifier-app[bot] @ 379852bcad72 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=2f2fa9f4bfc4 red rc=1 · head=379852bcad72 · delivering=8d7308e4f8db output=sha256:a5f305738d542cb0a2d2030ba8358ca1ed9f4f1925eac7867a1c9642f17d4fac log=row-000007.log |
| 8 | `(cd forgeread && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestRefreshBoundary$' ./refresh/... > "$out" && grep -F -- '--- PASS: TestRefreshBoundary ' "$out" && GOWORK=off go test -count=1 ./...)` | pass exit=0 sandbox=container-netns | sha256:60f958f98371 | 2026-11-18 | assay-verifier-app[bot] @ 379852bcad72 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=2f2fa9f4bfc4 red rc=1 · head=379852bcad72 · delivering=8d7308e4f8db output=sha256:a5f305738d542cb0a2d2030ba8358ca1ed9f4f1925eac7867a1c9642f17d4fac log=row-000008.log |
| 9 | `cd forgeread && GOWORK=off go test -race -count=1 ./refresh/...` | pass exit=0 sandbox=container-netns | sha256:e36a28dcee30 | 2026-11-18 | assay-verifier-app[bot] @ 379852bcad72 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=2f2fa9f4bfc4 red rc=1 · head=379852bcad72 · delivering=8d7308e4f8db output=sha256:db1ebb0995790a992c4eed30a12f28279a7d79e3a0cf2e5ea5a46bd222919e85 log=row-000009.log |
| 11 | `(cd forgeread && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestRefreshReleaseAuthority$' ./refresh/... > "$out" && grep -F -- '--- PASS: TestRefreshReleaseAuthority ' "$out")` | pass exit=0 sandbox=container-netns | sha256:e8ea5c4e66a5 | 2026-11-18 | assay-verifier-app[bot] @ 379852bcad72 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=2f2fa9f4bfc4 red rc=1 · head=379852bcad72 · delivering=8d7308e4f8db output=sha256:a5f305738d542cb0a2d2030ba8358ca1ed9f4f1925eac7867a1c9642f17d4fac log=row-000010.log |
| 12 | `GOWORK=off GOPROXY=off GOTOOLCHAIN=local go run tools/forge-import-check/check_env_imports.go forgeread/refresh` | pass exit=0 sandbox=container-netns | sha256:9a271f2a916b | 2026-11-18 | assay-verifier-app[bot] @ 379852bcad72 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=2f2fa9f4bfc4 red rc=1 · head=379852bcad72 · delivering=8d7308e4f8db output=sha256:fa6c2c8366700865cb9ea7371e4ca18de438665437d3d4602e42dcedc206e6f1 log=row-000011.log |
Tree-Digest: sha256:edebca9fff7917c484cbed034161c9d8ea1081921cd32bd7a3bc27fc7165e107
Container-Image: sha256:c67baa7a3c8ba3d514128f31340489146525a50c29ebb641a68899c650d354a1
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6940 run=97edc813bf1e2b7a2770faa4f58eac9d8d3abe5b6926f5281cc0d061c16ce59b source=379852bcad72d258ef435b68e3b1e05ac3da0be0 brief=docs/streams/forge-neutral/brief-51-store-injected-mirror-read-through-coordinator-and-shared-refresh-gate-port.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=97edc813bf1e2b7a2770faa4f58eac9d8d3abe5b6926f5281cc0d061c16ce59b source=379852bcad72d258ef435b68e3b1e05ac3da0be0 tree=sha256:edebca9fff7917c484cbed034161c9d8ea1081921cd32bd7a3bc27fc7165e107 witness=sha256:dc164c5247d1c44ffb8e22fa20df1e04d0cbae4eebf41eabd316fb0a36324849 opened=2026-11-18T16:47:09Z closed=2026-11-18T16:52:32Z before=receipt after=check-verifier

### Non-implementer verifier run, 2026-11-18, merged main at 379852bcad72

The witness block above is the closed container-netns admission bracket, landed byte for byte: `statusgen verifyrun --bracket-digest` reported `verdict=match` (bracket line 18, header line 1). Delivery: #5408, merge commit 8d7308e4f8db3c042f29898113694f7a79264511, first parent 2f2fa9f4bfc475463212e2d8ca2e754432b508c6 (the fail-first base). The Verify table at the delivery is identical to the table at HEAD; re-derivation reports 12 rows, all from base, none author-added. Image verify-runner v1.0.87, statusgen v1.0.87, network none, offline, KUBECONFIG=/dev/null.

Rows 1 to 9, 11 and 12 pass at head and are red at the base (rc=1), so each one discriminates the delivery. At the base, rows 1 to 9 and 11 fail because the refresh package does not exist yet, and row 12 fails because the base checker refuses the refresh target ("could-not-check: expected forgeread/mirror or forgeread/events", exit status 2). Row 10 was kept out of the container run by its `--rows 1,2,3,4,5,6,7,8,9,11,12` selection. It is recorded below as could-not-run.

| # | Command | Expected | Observed | Date | Runner |
|---|---------|----------|----------|------|--------|
| 10 | `statusgen --root . --consumers --brief forge-neutral/51 --base "$(git merge-base refs/remotes/origin/main HEAD)"` | Bind to the mainline delivery and its first parent with --delivery and --base before post-merge verification; a branch-relative check on merged main is never a pass | could-not-run (check-definition). The authored command is branch-relative, and on merged main its merge-base equals HEAD; the row's own Expect says such a run is never a pass and asks for a --delivery/--base binding, which the row does not carry yet. That rebinding is a Verify-row amendment for the brief's owner. It is also a check:ci row: the darwin host has no network sandbox, and the container lane carries no git metadata for the merge-base. | 2026-11-18 | assay-verifier-app[bot] @ 379852bcad72 (claude-opus-5-5) (on-behalf-of human:ian) |

Supplemental observations below get no acceptance credit. They were run by hand on the host or on a scratch copy of the source outside the checkout, and they discharge no Verify row.

| Probe | Command | Observed | Date | Runner |
|-------|---------|----------|------|--------|
| probe-A (row 10 diagnosis) | statusgen --root . --consumers --brief forge-neutral/51 --delivery 8d7308e4f8db3c042f29898113694f7a79264511 --base 2f2fa9f4bfc475463212e2d8ca2e754432b508c6 | exit 0. "summary: 8 corroborated, 0 disproved, 1 unchecked" (statusgen/ out-of-scope, unchecked). It also printed "PRODUCER-DELIVERY: COULD-NOT-CHECK". The delivered snapshot routes workflow/store/ and deskkit follow-ups to forge-neutral/37 | 2026-11-18 | assay-verifier-app[bot] @ 379852bcad72 (claude-opus-5-5) (on-behalf-of human:ian) |
| probe-B (mutation, kernel backoff) | Remove the clause that pins Refresh.FailureBackoff to zero from Limits.valid; run the row 1 to 8 and 11 tests | Only TestRefreshFailureBackoff fails (exit 1); the other eight pass. Restored: all nine pass | 2026-11-18 | assay-verifier-app[bot] @ 379852bcad72 (claude-opus-5-5) (on-behalf-of human:ian) |
| probe-C (mutation, caller re-authorization at release) | Delete the caller Authorize call at the release boundary | TestRefreshGateFence and TestRefreshReleaseAuthority fail (exit 1); the others pass. Restored: all pass | 2026-11-18 | assay-verifier-app[bot] @ 379852bcad72 (claude-opus-5-5) (on-behalf-of human:ian) |
| probe-D (mutation, admission re-authorization at release) | Delete the admission authorize call at the release boundary | TestRefreshReleaseAuthority fails (exit 1); the others pass. Restored: all pass | 2026-11-18 | assay-verifier-app[bot] @ 379852bcad72 (claude-opus-5-5) (on-behalf-of human:ian) |
| probe-E (row 12 plant) | Add a refresh file importing os, then the same file with the import path written as an escape sequence; run the row 12 checker on forgeread/refresh | Both exit 1 with "forbidden import os". Removed: exit 0. An arbitrary target (forgeread/adapters) is refused with could-not-check | 2026-11-18 | assay-verifier-app[bot] @ 379852bcad72 (claude-opus-5-5) (on-behalf-of human:ian) |

Risk-bearing literals in the delivered refresh port and the code it extends. They are ranked by how hard a wrong value is to undo. None of them moves money, a credential or data outside the process. The worst failure is a released snapshot the caller may no longer read, or two retry authorities that disagree.

RISK-VALUE: DERIVED — Limits.valid requires Refresh.FailureBackoff == 0 @ forgeread/refresh/types.go:34. The Interface contract admits only zero kernel backoff in the shared-gate composition, because the Gate is the only retry-eligibility authority. A non-zero kernel backoff would add a second, disagreeing retry clock. Probe B shows the pin is load-bearing.

RISK-VALUE: DERIVED — closed target allow-list includes "forgeread/refresh" @ tools/forge-import-check/check_env_imports.go:23. Task 8 and row 12 require the refresh package to sit inside the scanned no-environment boundary. Without the entry the checker refuses the target, which is how the base fails. Probe E shows a planted os import is caught.

RISK-VALUE: DERIVED — at most one observer, len(observers) > 1 returns ErrPolicy @ forgeread/refresh/coordinator.go:24. The contract allows a single injected observation seam, with no observer between final authorization and Scan. A second seam would be an extra callback after the authorization point.

RISK-VALUE: DERIVED — query evaluation refuses MaxAge <= 0 @ forgeread/mirror/query.go:78. A zero or negative freshness bound would make every snapshot fresh or none of them. The evaluator reuses the mirror owner's validators instead of copying the freshness rules, which is what the contract requires.

RISK-VALUE: DERIVED — scan diagnostics emit Count: 1, Known: true @ forgeread/refresh/coordinator.go:365. The contract says counts are emitted once per actual Scan invocation, after the invocation. This one is a diagnostic and reversible.

The remaining Limits fields (window, freshness, fill, waiter, failure-entry and timeout bounds in the same predicate) are injected configuration that only needs to be positive or ordered (for example FailureTTL >= Cooldown, AdmissionFills >= ActiveFills). The production values are not hard-coded, and the fixtures hold finite test values. They are reversible operational knobs, so they are ranked last and not derived.

Attempts: one admitted run. The container half ran 2026-11-18T16:51:23Z to 16:52:09Z over 11 rows (1 to 9, 11, 12) and the host close-bracket step finished at 16:52:32Z. It is uncredited, with reason credit-unchecked: credit is checked only once the witness lines have landed.

**VERIFY: BLOCKED** — 11 of 12 rows pass on merged main, each red at the base 2f2fa9f4bfc4 and green at head (fail-first satisfied). No delivered behaviour failed. Row 10 is held as could-not-run (check-definition): it needs a --delivery/--base Verify-row amendment, and after that a fresh admitted run. The human gate stays open and the status is unchanged.

### Non-implementer verifier run, 2026-11-29, merged main at 20054f129fd1

This run replaces the 2026-11-18 witness above for every row it covers. The delivery is unchanged: #5408, merge commit 8d7308e4f8db3c042f29898113694f7a79264511, first parent 2f2fa9f4bfc475463212e2d8ca2e754432b508c6. The delivery scope did change after the earlier witness source 379852bcad72. Commit b53deb790e added a server-owned Warm path to the refresh coordinator and a WarmGate interface to the gate port (forgeread/refresh/coordinator.go and gate.go), and docs/contracts.md and the deskkit CI-trigger test also changed. So no row carries over, and rows 1 to 9, 11 and 12 ran again. Commit ee48e5634f amended row 10 to pin --delivery and --base. Re-derivation at this source reports 12 rows, all from base, none author-added.

The witness block below is the closed container-netns admission bracket, landed byte for byte. `statusgen verifyrun --bracket-digest` on the witness file reported `verdict=match` (bracket line 18, header line 1, span-lines tree-digest:1, container-image:1, attestation:1). Runner image verify-runner v1.0.96, pinned by digest sha256:5cc2c4576396 (native arm64), statusgen v1.0.96 on the host and in the image, network none, read-only root, all capabilities dropped, rows run as the host uid, module cache sha256:7f8fa9800956 mounted read-only with GOPROXY=off and GOTOOLCHAIN=local, KUBECONFIG=/dev/null. Fail-first ran with --delivering-commit 8d7308e4f8db and the exported admitted history pack. Rows 1 to 9, 11 and 12 are red at the base (rc=1) and green at head, so each one discriminates the delivery.

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `(cd forgeread && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestRefreshJoinedFlow$' ./refresh/... > "$out" && grep -F -- '--- PASS: TestRefreshJoinedFlow ' "$out")` | pass exit=0 sandbox=container-netns | sha256:47a38b2fcbf9 | 2026-11-29 | assay-verifier-app[bot] @ 20054f129fd1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=2f2fa9f4bfc4 red rc=1 · head=20054f129fd1 · delivering=8d7308e4f8db |
| 2 | `(cd forgeread && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestRefreshSharedGate$' ./refresh/... > "$out" && grep -F -- '--- PASS: TestRefreshSharedGate ' "$out")` | pass exit=0 sandbox=container-netns | sha256:dafc0b7ec197 | 2026-11-29 | assay-verifier-app[bot] @ 20054f129fd1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=2f2fa9f4bfc4 red rc=1 · head=20054f129fd1 · delivering=8d7308e4f8db |
| 3 | `(cd forgeread && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestRefreshFailureBackoff$' ./refresh/... > "$out" && grep -F -- '--- PASS: TestRefreshFailureBackoff ' "$out")` | pass exit=0 sandbox=container-netns | sha256:51db40dddd68 | 2026-11-29 | assay-verifier-app[bot] @ 20054f129fd1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=2f2fa9f4bfc4 red rc=1 · head=20054f129fd1 · delivering=8d7308e4f8db |
| 4 | `(cd forgeread && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestRefreshScopeEpochs$' ./refresh/... > "$out" && grep -F -- '--- PASS: TestRefreshScopeEpochs ' "$out")` | pass exit=0 sandbox=container-netns | sha256:edc771435ffa | 2026-11-29 | assay-verifier-app[bot] @ 20054f129fd1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=2f2fa9f4bfc4 red rc=1 · head=20054f129fd1 · delivering=8d7308e4f8db |
| 5 | `(cd forgeread && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestRefreshFairBudgets$' ./refresh/... > "$out" && grep -F -- '--- PASS: TestRefreshFairBudgets ' "$out")` | pass exit=0 sandbox=container-netns | sha256:a2cb5d338af9 | 2026-11-29 | assay-verifier-app[bot] @ 20054f129fd1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=2f2fa9f4bfc4 red rc=1 · head=20054f129fd1 · delivering=8d7308e4f8db |
| 6 | `(cd forgeread && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestRefreshWaiterCancel$' ./refresh/... > "$out" && grep -F -- '--- PASS: TestRefreshWaiterCancel ' "$out")` | pass exit=0 sandbox=container-netns | sha256:aa111de50a54 | 2026-11-29 | assay-verifier-app[bot] @ 20054f129fd1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=2f2fa9f4bfc4 red rc=1 · head=20054f129fd1 · delivering=8d7308e4f8db |
| 7 | `(cd forgeread && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestRefreshGateFence$' ./refresh/... > "$out" && grep -F -- '--- PASS: TestRefreshGateFence ' "$out")` | pass exit=0 sandbox=container-netns | sha256:ac3d8a2c5989 | 2026-11-29 | assay-verifier-app[bot] @ 20054f129fd1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=2f2fa9f4bfc4 red rc=1 · head=20054f129fd1 · delivering=8d7308e4f8db |
| 8 | `(cd forgeread && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestRefreshBoundary$' ./refresh/... > "$out" && grep -F -- '--- PASS: TestRefreshBoundary ' "$out" && GOWORK=off go test -count=1 ./...)` | pass exit=0 sandbox=container-netns | sha256:d37eac6b4bed | 2026-11-29 | assay-verifier-app[bot] @ 20054f129fd1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=2f2fa9f4bfc4 red rc=1 · head=20054f129fd1 · delivering=8d7308e4f8db |
| 9 | `cd forgeread && GOWORK=off go test -race -count=1 ./refresh/...` | pass exit=0 sandbox=container-netns | sha256:8a8d8964c4ab | 2026-11-29 | assay-verifier-app[bot] @ 20054f129fd1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=2f2fa9f4bfc4 red rc=1 · head=20054f129fd1 · delivering=8d7308e4f8db |
| 11 | `(cd forgeread && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestRefreshReleaseAuthority$' ./refresh/... > "$out" && grep -F -- '--- PASS: TestRefreshReleaseAuthority ' "$out")` | pass exit=0 sandbox=container-netns | sha256:e8ea5c4e66a5 | 2026-11-29 | assay-verifier-app[bot] @ 20054f129fd1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=2f2fa9f4bfc4 red rc=1 · head=20054f129fd1 · delivering=8d7308e4f8db |
| 12 | `GOWORK=off GOPROXY=off GOTOOLCHAIN=local go run tools/forge-import-check/check_env_imports.go forgeread/refresh` | pass exit=0 sandbox=container-netns | sha256:9a271f2a916b | 2026-11-29 | assay-verifier-app[bot] @ 20054f129fd1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=2f2fa9f4bfc4 red rc=1 · head=20054f129fd1 · delivering=8d7308e4f8db |
Tree-Digest: sha256:fb34bb549a5d6107b4a13f8081d648d31302043727416bcb4907ab2a2831ecc1
Container-Image: sha256:5cc2c4576396265dd709999e3d87a8293a6b2192816ba53d5efc15b1d1092228
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7885 run=5e1eaa8e0d5d6e44b62dbf11f317af5cb8c3e6b1895c8b4e6816db3ebc7704dc source=20054f129fd17588b23125e66b88c7e8d7f94c33 brief=docs/streams/forge-neutral/brief-51-store-injected-mirror-read-through-coordinator-and-shared-refresh-gate-port.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=5e1eaa8e0d5d6e44b62dbf11f317af5cb8c3e6b1895c8b4e6816db3ebc7704dc source=20054f129fd17588b23125e66b88c7e8d7f94c33 tree=sha256:fb34bb549a5d6107b4a13f8081d648d31302043727416bcb4907ab2a2831ecc1 witness=sha256:69870fdfbfaa78d88bd96fa121baf9dd1d20fa3ad2fd471cfc40c306bb3fc4ac opened=2026-11-29T03:29:57Z closed=2026-11-29T03:34:35Z before=receipt after=check-verifier

Row 10 was kept out of the container run by its `--rows` selection and tried on the host first. Both lanes leave it unrun, so it stays held.

| # | Command | Expected | Observed | Date | Runner |
|---|---------|----------|----------|------|--------|
| 10 | `statusgen --root . --consumers --brief forge-neutral/51 --delivery 8d7308e4f8db3c042f29898113694f7a79264511 --base 2f2fa9f4bfc475463212e2d8ca2e754432b508c6` | Every delivered consumer route is corroborated against the immutable delivered snapshot; none is disproved | could-not-run (lane capability). Host verifyrun refused before execution: "check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses unshare --net, a Linux facility, and this host is darwin" (output sha256:e3b0c44298fc, empty). The container-netns lane cannot take the row either. Head rows there run on the read-only source mount, which carries no git metadata, and the admitted history pack serves only the fail-first baseline checkout. A consumers check that reads the delivery and base commits therefore has no git history to read at head. This is the open gap in #6998 (with the darwin half in #1800). The amended command itself is now well formed: see probe-F | 2026-11-29 | assay-verifier-app[bot] @ 20054f129fd1 (claude-opus-5-5) (on-behalf-of human:ian) |

The supplemental observation below gets no acceptance credit. It ran by hand on the host from the verifier's source checkout, after the bracket closed, and it discharges no Verify row.

| Probe | Command | Observed | Date | Runner |
|-------|---------|----------|------|--------|
| probe-F (row 10, amended command, host network-off by hand) | The row 10 command under a macOS sandbox profile that denies outbound IP traffic | exit 0. "summary: 8 corroborated, 0 disproved, 1 unchecked". The unchecked entry is statusgen/, declared out-of-scope, and the brief's Verify Expect leaves it to the reviewer. Corroborated: the refresh coordinator and gate port, the mirror query and kernel test, the README, contract and changelog entries, the import checker and CI reader, and the follow-up routes to forge-neutral/37, /39 and /40. It also printed "PRODUCER-DELIVERY: COULD-NOT-CHECK", which concerns producer identity, not declared consumer routes. The checkout stayed clean | 2026-11-29 | assay-verifier-app[bot] @ 20054f129fd1 (claude-opus-5-5) (on-behalf-of human:ian) |

The 2026-11-18 mutation and plant probes (B to E) were not repeated. The Warm addition leaves the backoff pin, the release-boundary authorization calls and the import checker unchanged, and rows 3, 7, 11 and 12, which those probes exercised, pass again in the bracket above.

Risk-bearing literals, re-enumerated at 20054f129fd1. The Warm addition introduces no new numeric literal. The warm path reuses the injected fill timeout and adds no new bound, so the ranking from the 2026-11-18 run stands. Only one location moved.

RISK-VALUE: DERIVED — Limits.valid requires Refresh.FailureBackoff == 0 @ forgeread/refresh/types.go:34. The shared Gate is the only retry-eligibility authority in this composition; a non-zero kernel backoff would add a second, disagreeing retry clock.

RISK-VALUE: DERIVED — closed target allow-list includes "forgeread/refresh" @ tools/forge-import-check/check_env_imports.go:23. Task 8 and row 12 put the refresh package inside the scanned no-environment boundary; without the entry the checker refuses the target, which is how the base fails row 12.

RISK-VALUE: DERIVED — at most one observer, len(observers) > 1 returns ErrPolicy @ forgeread/refresh/coordinator.go:24. The contract allows a single injected observation seam and no callback between final authorization and Scan.

RISK-VALUE: DERIVED — query evaluation refuses MaxAge <= 0 @ forgeread/mirror/query.go:78. A zero or negative freshness bound would make every snapshot fresh or none; the evaluator reuses the mirror owner's validator.

RISK-VALUE: DERIVED — scan diagnostics emit Count: 1, Known: true @ forgeread/refresh/coordinator.go:394 (line 365 at the earlier source). Counts are emitted once per actual Scan invocation, after it. A diagnostic, reversible.

The remaining Limits fields stay injected, ordered or positive configuration with no hard-coded production value, as in the earlier run.

Attempts: two. Attempt 1 was a host verifyrun dry run of row 10 alone, 2026-11-29T03:29:22Z to 03:29:26Z. It refused before execution for want of a network-off sandbox and wrote nothing, so it is discarded as superseded by the bracketed run. Attempt 2 was the admitted run. The bracket opened at 03:29:57Z, the container half ran 03:33:45Z to 03:34:21Z over 11 rows (1 to 9, 11, 12), and the host close-bracket step finished at 03:34:35Z. It is uncredited, with reason credit-unchecked, because credit is checked only once the witness lines have landed.

**VERIFY: BLOCKED** — 11 of 12 rows pass on merged main 20054f129fd1, each red at the base 2f2fa9f4bfc4 and green at head (fail-first satisfied). No delivered behaviour failed. Row 10 is held as could-not-run (lane capability): the amended command is well formed, but no admitted network-off lane exposes git history to a head row (#6998). The human gate stays open and the status is unchanged.

## Review

Gate: human. Review actual port ownership, current admission, bounded demand, independent-coordinator evidence and substitution limits. Formal review never grants durable integration, remote custody or activation. Preserve all full `/37` criteria and existing gates.
