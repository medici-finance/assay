---
brief: assay:assay:desktools-v2:60
title: "Bound component activation discovery and reuse validated manifest snapshots"
why: "Each short desk command walks the checkout for component manifests before doing its own work. Reusing a validated discovery snapshot removes repeated startup scans while preserving additions, removals, local changes and inactive-component refusals."
wave: 1
depends: []
unblocks: ["desktools-v2/62"]
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
outcome: none
version: 3
id: b88b1948-7284-4281-b8a4-e7d128862840
authored: 2026-10-16 by performance brief authoring
sources:
  - "docs/performance-attribution-spec.md — requested perf-v3 amendment, 2026-10-19 @ 2e02111ed"
  - docs/streams/desktools-v2/README.md — Performance delivery priority, 2026-10-16
  - docs/library-first.md
  - docs/streams/desk-tools/brief-25-token-memo-and-cache-before-install-id.md
  - docs/proposals/non-ci-architecture/22-forge-service-and-source-queries.md
  - freshness-checked 2026-10-16 @ eba941721 (origin/main); installed reference e70f08e4
exec-tier: strong
exec-tier-why: Cross-consumer compatibility, concurrency and unavailable-state behavior require negative-path and flow proofs.
domain: complicated
consumers:
  - "tools/desk/internal/deskkit/activation.go: fixed-here (reference owner and shared routing)"
  - "tools/desk/internal/deskkit/activationindex.go: fixed-here (bounded validated slot)"
  - "tools/desk/internal/deskkit/activationindex_test.go: fixed-here (fresh reference and lower-boundary negative controls)"
  - "tools/desk/cmd/: out-of-scope (unchanged authority adapters inherit the shared runtime owner; README enumerates all 41 callers and the three named commands have compiled qualification)"
  - "tools/desk/internal/deskkit/activationstartup_test.go: fixed-here (actual compiled board/dispatch/token startup workloads)"
  - "tools/desk/cmd/deskboard help/version entrypoints: follow-up desktools-v2/20"
  - "tools/desk/cmd/deskdispatch help/version entrypoints: follow-up desktools-v2/21"
  - "tools/desk/cmd/desktoken help/version entrypoints: follow-up desktools-v2/33"
  - "statusgen/: out-of-scope (different stream/brief discovery semantics; reuse perfrec and investigate through statusgen/26, not an import of deskkit activation)"
  - "tools/desk/README.md: fixed-here (bounded discovery and measured costs)"
  - "docs/contracts.md: fixed-here (semantic owner)"
---

# Brief 60 — Bound component activation discovery and reuse validated manifest snapshots

## Context

files:
- `tools/desk/internal/deskkit/activation.go`
- `tools/desk/internal/deskkit/activation_test.go`
- `tools/desk/internal/deskkit/activationindex.go` (planned)
- `tools/desk/internal/deskkit/activationindex_test.go` (planned)
- `tools/desk/internal/deskkit/rosterfixture_test.go`
- `tools/desk/internal/deskkit/activationstartup_test.go`
- `tools/desk/internal/deskkit/testdata/activation_mutations.py`
- `tools/desk/internal/arch/arch_test.go`
- `tools/desk/internal/arch/markers.txt`
- `tools/desk/cmd/deskboard/main.go`
- `tools/desk/cmd/deskdispatch/main.go`
- `tools/desk/cmd/desktoken/main.go`
- `tools/desk/README.md`
- `docs/contracts.md`
- `changelog/activation-discovery.md` (planned)

facts (source and date in frontmatter):
- At eba941721, CheckVerbActivation invokes DiscoverManifests, a full WalkDir skipping .git and nested checkouts. It runs before PerfRun in the three named entrypoints.
- Six-repetition installed e70f08e4 synthetic-cache measurements on 2026-10-16 observed median help of 11 ms outside a checkout versus 92–101 ms in two checkouts. Cached lookup medians were 23 ms versus 357–503 ms. These warm host observations include other work and do not isolate all delay to discovery.
- Existing activation semantics include malformed/duplicate manifests, required-provider resolution, deterministic ordering and nested-checkout exclusion. They remain the reference; ignoring an untracked manifest silently would change the contract.
- Statusgen's future context resolver requires independent membership enumeration and cannot accept a previously read file list as proof no consumer was added.

layering: one canonical library owner; command/config/effect adapters preserve their existing authority.

single-point-of-failure: an incorrectly reused or incompletely observed input could appear current; independent fresh-reference comparisons and direct lower-boundary negative controls below expose it.

design-fit:
  owner: existing activation owner
  contract: source-bound discovery snapshot
  retires: [unqualified repeated discovery on validated hits]
  weight: verbs +0; flags +0; no new service, credential holder or online endpoint
  why-add: Reuse the existing semantic owner and retire duplicated work; proposed measurements are local, optional and bounded.

Risk derivation: these four no answers are scoped to behavior-preserving discovery or
measurement work. No credential, private payload or new identity is exposed, and no policy,
role grant or refusal may change. Direct reference/exit parity is required. Any proposed
authority or disclosure change is outside this brief and needs a separately derived gate.

## Read first

Read the existing implementations listed in Context, the source-pinned performance priority
section of the desktools-v2 README, and docs/library-first.md. Refresh current claims and the
source revision before implementation; dated measurements do not certify current deployment.

## Ground rules

Feature branch and draft PR only; no merge, release, workflow dispatch or live infrastructure
contact. Use isolated temporary homes, fake providers and synthetic repositories. Preserve
existing custody, stop, trust, audit, budget and unavailable-state semantics. Optional
measurement cannot change the operation result. Stop at implemented; independent verification
owns Evidence. All new paths and named tests below are implementation deliverables.

## Interface contract

Keep DiscoverManifests as the reference full enumerator and one owner for activation meaning.
A reusable manifest snapshot carries source/root identity, complete membership evidence, content
and derivation revisions. Recompute activation against the current admitted configuration; a
cached discovery result is never a cached grant. Missing/corrupt/unsupported or unverifiable
snapshot inputs fall back to the existing reference behavior. A root mtime, HEAD SHA alone or
list of previously read files cannot validate dirty/untracked membership. No TTL may hide a new
required provider. If a safe persistent fast path cannot be qualified, report that result and
deliver bounded in-process reuse rather than weaken the gate or claim a startup win.

## Task

1. Instrument discovery via a test seam counting visited directories, manifests parsed and full enumerations. Benchmark small and large synthetic trees, cold and warm, through the three actual installed-style entrypoints with isolated state.
2. Build a bounded source-snapshot discovery index at the existing manifest owner. Separate membership/content validation from activation evaluation. Choose and document a validation mechanism that can detect nested untracked additions, removals, ignored manifests that the reference sees, dirty edits, source/root swaps and provider/config changes; preserve exact reference semantics.
3. Reuse snapshots only on proven-valid hits; atomic bounded storage, corruption recovery and concurrent readers must preserve the result. No new service, background watcher requirement, broad repository exclusion or second activation algorithm. Count remaining validation work instead of calling a directory scan a cache hit.
4. Integrate the named entrypoints through the shared owner and measure external elapsed startup including pre-PerfRun work. Runtime inactive/stop/custody refusals stay reachable with upper CLI helpers bypassed. Help/version remain owned by the current Cobra migration briefs; their zero-config/no-scan tests must count this pre-main-operation work too.
5. Document the source-bound snapshot contract, invalidation/fallback and observed cold/warm costs; report p50/p95, input sizes, parse/scan counts and telemetry-off/on overhead. Acceptance requires a stable fixture to avoid repeated full discovery and every changed fixture to match a fresh enumeration; no arbitrary universal milliseconds target.

## Verify

Named tests are planned deliverables. Each command requires its exact PASS line; a missing
selector is failure. Negative controls must exercise the production owner with the stated
break planted, not a duplicate checker.

| # | Class | Command | Expect |
|---|---|---|---|
| 1 | check:ci +flow +mutation +dereference | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotMatchesFreshDiscovery$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotMatchesFreshDiscovery ' "$out")` | exit 0; named PASS; warm unchanged fixture avoids a second full enumeration; nested untracked/ignored additions, removals, dirty edits and duplicates match the reference; HEAD-only validation fails |
| 2 | check:ci +flow +mutation | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotIsNotAuthority$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotIsNotAuthority ' "$out")` | exit 0; named PASS; changing config/provider requirements or root identity recomputes activation and inactive refuses through the direct lower API; cached boolean acceptance fails |
| 3 | check:ci +flow +mutation | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotCorruptionAndBounds$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotCorruptionAndBounds ' "$out")` | exit 0; named PASS; corrupt or oversized indexes, concurrent writers and nested checkout changes preserve documented fallback and bounded storage; accepting a corrupt index fails |
| 4 | check:ci +flow +mutation | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestCompiledStartupDiscoveryWorkload$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestCompiledStartupDiscoveryWorkload ' "$out")` | exit 0; named PASS; compiled board/dispatch/token fixture runs retain behavior and report external cold/warm time plus scan counts; planted pre-timer full scan is visible |
| 5 | check +dereference | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && statusgen --root . --consumers --brief desktools-v2/60 --delivery 74f50d985cc1224c252a348c65d3639fe2a08aa2 --base 8121208a6a4fb011ed1b0e7a00bd983a5aa4feeb > "$o" && cat "$o" && grep -Fx -- 'summary: 9 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing' "$o")` | Exit 0 and exactly 9 corroborated, 0 disproved, 2 unchecked. The two out-of-scope judgments remain reviewer-owned. Unavailable is not a pass. |

## Pre-mortem and detection

- Row 1: warm unchanged fixture avoids a second full enumeration; nested untracked/ignored additions, removals, dirty edits and duplicates match the reference; HEAD-only validation fails.
- Row 2: changing config/provider requirements or root identity recomputes activation and inactive refuses through the direct lower API; cached boolean acceptance fails.
- Row 3: corrupt or oversized indexes, concurrent writers and nested checkout changes preserve documented fallback and bounded storage; accepting a corrupt index fails.
- Row 4: compiled board/dispatch/token fixture runs retain behavior and report external cold/warm time plus scan counts; planted pre-timer full scan is visible.

Scope sufficiency and workload representativeness remain review judgments; publish the
measured environment and limitations. No fixture success is a live permission or fleet speed claim.

## Perf-v3 consumer routing — 19 October 2026

[The attributed performance contract](../../performance-attribution-spec.md) governs future
local measurement. Preserve this brief's existing behavior, tests and legacy v1/v2 privacy;
new qualified work/agent linkage requires the selected v3 workflow profile. /63 owns the
schema/resolver/readers, /64 the shared CLI/env and launch propagation, /65 own-request
cost/timing, /62 desk producer qualification and statusgen/26 standalone phase integration.
Reuse those seams when available and record missing coverage otherwise; no duplicate
writer/parser, speculative ID inference or additional measurement request. Existing credential,
cache/discovery and CLI work remains independently deliverable and is not held for v3.

## Implementation choice within the declared fallback

The bounded fallback is process-local reuse of parsed discovery candidates, with one slot and
1 MiB source/payload limits. Cold discovery retains only the exact parsed observation,
with no second traversal; any failed read prevents candidate retention. Every reused
return, including the first attempted reuse, still requires complete membership and
content-validation traversal; the warm benefit is avoiding YAML parsing and derived
sorting/deduplication, not eliminating filesystem scans. Persistent startup reuse is
not qualified. The three compiled synthetic workloads measure external elapsed
inactive-provider refusals with fresh/reused isolated homes and telemetry off/on;
these do not qualify successful hotpath or recorder-write overhead (/62). Current
board/dispatch help is scan-free; token's pre-parser activation remains owned by /33.
See `tools/desk/README.md` for measured costs and limitations. Existing Verify rows
and independent Evidence ownership are unchanged.

## Evidence

<!-- Independent verifier records actual subject revision, environment, command, exit, named result and date. No implementation is claimed by this authoring change. -->

### Superseded runs, 2026-10-21 (diagnostic history, no acceptance credit)

The two earlier verifier runs on this brief are kept below as history; later runs append and never overwrite. Neither earlier run is current acceptance. Two changes were made to their text, and nothing else: each run's closing verdict line was rewritten in plain words so that only the newest run carries a bold verdict, and the second run's verdict line no longer counts rows 1-4 as passed acceptance, because no admitted execution witness existed for them (they were direct test observations, with acceptance unproven). The first run's row 5 witness entry records exit 0, but its output read 0 corroborated, 0 disproved and 11 unchecked, so it is non-accepting. The 2026-10-25 row 5 witness below supersedes it. The original wording of both runs is in this pull request's commit history.

#### First run, 2026-10-21, at merged source 3cea6aa621ec0364fb7a6cbd1196141829ba6c4c

Verification-Table: delivery=74f50d985cc1224c252a348c65d3639fe2a08aa2 base=08d807836774857e8b735e1e4ef0563f6d553d01 original=08d807836774857e8b735e1e4ef0563f6d553d01

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotMatchesFreshDiscovery$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotMatchesFreshDiscovery ' "$out")` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-21 | assay-verifier-app[bot] @ 3cea6aa621ec+dirty (on-behalf-of human:ian) (forge-identity) |
| 2 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotIsNotAuthority$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotIsNotAuthority ' "$out")` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-21 | assay-verifier-app[bot] @ 3cea6aa621ec+dirty (on-behalf-of human:ian) (forge-identity) |
| 3 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotCorruptionAndBounds$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotCorruptionAndBounds ' "$out")` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-21 | assay-verifier-app[bot] @ 3cea6aa621ec+dirty (on-behalf-of human:ian) (forge-identity) |
| 4 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestCompiledStartupDiscoveryWorkload$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestCompiledStartupDiscoveryWorkload ' "$out")` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-21 | assay-verifier-app[bot] @ 3cea6aa621ec+dirty (on-behalf-of human:ian) (forge-identity) |
| 5 | `statusgen --root . --consumers --brief desktools-v2/60` | pass exit=0 | sha256:ddedb228a8f2 | 2026-10-21 | assay-verifier-app[bot] @ 3cea6aa621ec+dirty (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#3845 run=74b38ec930152fc8e963d53ee4fc341554f35573863d93fe4b889d77e7e49d4c source=3cea6aa621ec0364fb7a6cbd1196141829ba6c4c brief=docs/streams/desktools-v2/brief-60-bound-component-activation-discovery-and-reuse-validated-manifest-snapshots.md model=claude-opus-5-5 tier=strong

Independent verifier pass, 2026-10-21, at merged source 3cea6aa621ec0364fb7a6cbd1196141829ba6c4c (darwin/arm64, go1.27.2, statusgen v1.0.54). Admission (deskdispatch --check-verifier) returned exit 0 before any row ran. The delivery is merge 74f50d985cc1224c252a348c65d3639fe2a08aa2 (medici-finance/assay#3811) on the first-parent chain. Its base is the unique merge-base 08d807836774857e8b735e1e4ef0563f6d553d01, and the parsed Verify table there is byte-identical to the one at the source and at main's first parent. deskpathguard rederive reported 5 rows from base and 0 added by the author.

| # | Result at the mandatory witness | Supplemental diagnostic (no acceptance credit) | Date | Runner |
|---|---|---|---|---|
| 1 | could-not-run: the check:ci row needs the unshare network-off sandbox, which is Linux-only, and this host is darwin | host run of the exact command: exit 0, named PASS line for TestActivationSnapshotMatchesFreshDiscovery (0.04s); mutants "membership shortcut" (HEAD-only equivalent) and "content bytes not hashed" both killed | 2026-10-21 | assay-verifier-app[bot] @ 3cea6aa621ec0364fb7a6cbd1196141829ba6c4c (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 2 | could-not-run: the check:ci row needs the unshare network-off sandbox, which is Linux-only, and this host is darwin | host run of the exact command: exit 0, named PASS line for TestActivationSnapshotIsNotAuthority (0.01s); mutant "cached acceptance" (ComputeActivation with nil ext and trust forced true) killed | 2026-10-21 | assay-verifier-app[bot] @ 3cea6aa621ec0364fb7a6cbd1196141829ba6c4c (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 3 | could-not-run: the check:ci row needs the unshare network-off sandbox, which is Linux-only, and this host is darwin | host run of the exact command: exit 0, named PASS line for TestActivationSnapshotCorruptionAndBounds (0.04s); mutant "corrupt index accepted" (checksum compare forced true) killed | 2026-10-21 | assay-verifier-app[bot] @ 3cea6aa621ec0364fb7a6cbd1196141829ba6c4c (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 4 | could-not-run: the check:ci row needs the unshare network-off sandbox, which is Linux-only, and this host is darwin | host run of the exact command: exit 0, named PASS line for TestCompiledStartupDiscoveryWorkload (12.36s); mutant "pre-parser startup scan" (planted in deskboard main) killed | 2026-10-21 | assay-verifier-app[bot] @ 3cea6aa621ec0364fb7a6cbd1196141829ba6c4c (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 5 | pass exit=0, but the captured output read 0 corroborated, 0 disproved, 11 unchecked: the Evidence-only working-tree edit made the brief selectable and supplied no implementation diff. Before that edit the same command exited 2 with COULD-NOT-CHECK (delivery not derivable) | with the explicit delivery 74f50d985cc1 and its first parent 8121208a6a4f: exit 0, 9 corroborated, 0 disproved, 2 unchecked (tools/desk/cmd/ and statusgen/ out-of-scope, both review judgments) | 2026-10-21 | assay-verifier-app[bot] @ 3cea6aa621ec0364fb7a6cbd1196141829ba6c4c (claude-opus-5-5 verifier) (on-behalf-of human:ian) |

The mutation diagnostic is the brief's own production-owner mutation script (testdata activation_mutations.py). I ran it on an extracted copy of the source outside the admitted home: exit 0. All 10 discriminators passed their baseline on unmodified source, and all 12 planted mutants were killed. Log sha256: b7648b935d2429231430cfb4c72c52736805569a1559396745e0a46415c1b6c2. These diagnostics ran on the host, not inside the required network-off sandbox. They discharge no original row.

Out-of-scope review for row 5: the delivery diff changes no path under tools/desk/cmd/ or statusgen/. The only refusal call site that changed is VerbActivationRefusal, which now routes through the shared owner. The independent full membership and content walk still runs on every reused return.

Risk-value enumeration covers the delivery diff in activationindex.go and activation.go: two runtime literals were introduced. Both are reversible, process-local values with no persistent state.

RISK-VALUE: DERIVED — manifestLimit = 1 << 20 @ tools/desk/internal/deskkit/activationindex.go:18 — this is the brief's declared bounded fallback ("one slot and 1 MiB source/payload limits"). Exceeding it marks the source invalid, refuses validation, or skips retention, and every one of those paths returns the reference DiscoverManifests result. Correctness therefore never depends on the value; it caps memory at one 1 MiB slot.
RISK-VALUE: DERIVED — manifestRevision = "activation-discovery/1" @ tools/desk/internal/deskkit/activationindex.go:17 — this is the derivation-revision tag that the snapshot contract requires. It is hashed into the source digest and checked on decode, so a mismatch falls back to fresh discovery. The slot is in-process only, so no stale cross-binary snapshot can carry over.

Lint notices observed at this source: (a) the changed deskkit paths match the repo's security-path trigger, while the brief answers all four risk questions "no". The literal enumeration above found no credential, grant or refusal change: activation is still recomputed from the current configuration on every call, and the "cached acceptance" mutant was killed. (b) Row 5's command pins no --delivery or --base, so after merge it cannot corroborate on its own. That is a check-definition gap, routed for a reviewed amendment. It is not an implementation failure.

Verdict recorded by this run, in plain words: blocked — rows 1-4 (check:ci) are could-not-run, because the mandatory unshare network-off witness is unavailable on this darwin host. Row 5's routing obligation is met only through the supplemental explicit-delivery probe and the review above, not by the command as written. No acceptance obligation was observed to fail. Next actor: a Linux runner (or an approved container-netns runner) re-runs statusgen verifyrun under this admission.

#### Second run, 2026-10-21, at merged source 116a2f1494fca6c97209f10883861467f729216d

Verification-Attestation: medici-finance/assay#3925 run=a706b3ea71ce9147314396e7c52cf08d356dd10f084354c18e1b374c8da8f791 source=116a2f1494fca6c97209f10883861467f729216d brief=docs/streams/desktools-v2/brief-60-bound-component-activation-discovery-and-reuse-validated-manifest-snapshots.md model=claude-opus-5-5 tier=strong

Subject: merged main 116a2f1494fca6c97209f10883861467f729216d (delivery merge 74f50d985cc1224c252a348c65d3639fe2a08aa2, PR #3811). Environment: rows 1-4 (check:ci) ran byte-for-byte in a local Linux container started with `docker run --network none` (only loopback and an inert tunl0 present; DNS lookup failed, so the network was down), image assay-verify:go1.27-py (image id sha256:9951b77a257f, linux/arm64, go1.27.2, git 2.47.3; local image with NO pinned repo digest, so this is not the qualified runner). The worktree and Go module cache were mounted read-only, with GOCACHE in container tmp, GOPROXY=off and GOTOOLCHAIN=local. Row 5 ran on the host: darwin/arm64, statusgen v1.0.54, KUBECONFIG=/dev/null. Original table re-derived with deskpathguard rederive: 5 rows, 0 author-added, all from-base.

| # | Command | Expect | Observed | Date | Runner |
|---|---|---|---|---|---|
| 1 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotMatchesFreshDiscovery$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotMatchesFreshDiscovery ' "$out")` | exit 0; named PASS | exit 0 in the network-none container (assay-verify:go1.27-py, no pinned digest); --- PASS: TestActivationSnapshotMatchesFreshDiscovery (0.01s) | 2026-10-21 | assay-verifier-app[bot] @ 116a2f1494fca6c97209f10883861467f729216d (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 2 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotIsNotAuthority$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotIsNotAuthority ' "$out")` | exit 0; named PASS | exit 0 in the network-none container (assay-verify:go1.27-py, no pinned digest); --- PASS: TestActivationSnapshotIsNotAuthority (0.00s) | 2026-10-21 | assay-verifier-app[bot] @ 116a2f1494fca6c97209f10883861467f729216d (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 3 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotCorruptionAndBounds$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotCorruptionAndBounds ' "$out")` | exit 0; named PASS | exit 0 in the network-none container (assay-verify:go1.27-py, no pinned digest); --- PASS: TestActivationSnapshotCorruptionAndBounds (0.05s) | 2026-10-21 | assay-verifier-app[bot] @ 116a2f1494fca6c97209f10883861467f729216d (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 4 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestCompiledStartupDiscoveryWorkload$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestCompiledStartupDiscoveryWorkload ' "$out")` | exit 0; named PASS | exit 0 in the network-none container (assay-verify:go1.27-py, no pinned digest); --- PASS: TestCompiledStartupDiscoveryWorkload (18.25s) | 2026-10-21 | assay-verifier-app[bot] @ 116a2f1494fca6c97209f10883861467f729216d (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 5 | `statusgen --root . --consumers --brief desktools-v2/60` | exit 0; implementation diff corroborates declared routing | exit 2; could-not-check: "statusgen: --consumers: COULD-NOT-CHECK: assay:assay:desktools-v2:60 is not in the diff against 116a2f149..., and the brief's delivery could not be derived: the committed Evidence has no Verification-Table marker naming the delivery. No routing claim was corroborated and none was disproved." | 2026-10-21 | assay-verifier-app[bot] @ 116a2f1494fca6c97209f10883861467f729216d (claude-opus-5-5 verifier) (on-behalf-of human:ian) |

Supplemental diagnostic, no row credit: rows 1-4 were also run on the plain host (darwin, network not isolated). All four exited 0 with named PASS (0.05s, 0.02s, 0.09s, 26.81s). A host run does not qualify a check:ci row.

Witness could-not-check: `statusgen verifyrun --sandbox container-netns --dry-run --brief docs/streams/desktools-v2/brief-60-bound-component-activation-discovery-and-reuse-validated-manifest-snapshots.md`, run inside the same network-none container with statusgen built from this source, exited 2. The worktree's linked git directory did not resolve inside the container ("fatal: not a git repository"), so no git identity was found ("could-not-attribute — no executing identity is available"), and no witness row was produced.

Supplemental diagnostic, no row credit: `statusgen --root . --consumers --brief desktools-v2/60 --delivery 74f50d985cc1224c252a348c65d3639fe2a08aa2 --base 8121208a6a4fb011ed1b0e7a00bd983a5aa4feeb` exit 0; "summary: 9 corroborated, 0 disproved, 2 unchecked" (the two out-of-scope entries, tools/desk/cmd/ and statusgen/, are reviewer judgement). This suggests row 5 would corroborate once its command names the delivery, but row 5 as admitted did not run to a result.

Risk-bearing values (enumeration over the delivery diff 8121208a6..74f50d985, activationindex.go and activation.go): `manifestLimit = 1 << 20` @ tools/desk/internal/deskkit/activationindex.go:18; `manifestRevision = "activation-discovery/1"` @ tools/desk/internal/deskkit/activationindex.go:17; one-slot bound (single `slot *manifestSnapshot` field in `activationIndex`) @ tools/desk/internal/deskkit/activationindex.go:125-128. All are reversible process-local knobs (the item is irreversible: no). The highest-ranked is the 1 MiB bound.

RISK-VALUE: DERIVED — manifestLimit = 1 << 20 @ tools/desk/internal/deskkit/activationindex.go:18 — the brief's declared fallback fixes "one slot and 1 MiB source/payload limits". The bound only decides whether a candidate is retained or reused: going over it sets source.valid=false or refuses the payload, which falls back to fresh DiscoverManifests. So no value of it can change an activation result, only whether reuse happens, and an edit plus a redeploy undoes it.

Verdict recorded by this run, in plain words: blocked — rows 1-4 had successful direct test observations network-off in an unpinned local container (not the qualified runner), with acceptance unproven because the execution witness refused and produced no rows; row 5 (statusgen --consumers as written) exited 2 COULD-NOT-CHECK because the delivery cannot be derived without a Verification-Table marker or an explicit --delivery. No obligation was observed to fail.

### Third run, 2026-10-25, at merged source 61eb62a4a61bce0f2e0c69b98f1906de80400316

Independent verifier pass at merged main 61eb62a4a61bce0f2e0c69b98f1906de80400316. Admission (deskdispatch --check-verifier) returned exit 0 before any row ran, with the attestation named on the witness below. The delivery is still merge 74f50d985cc1224c252a348c65d3639fe2a08aa2 (#3811). The Verify section and the activation sources are unchanged since the second run's source, except for a three-line change to the startup test file. Host: darwin/arm64, statusgen v1.0.59, git 2.56.0, KUBECONFIG=/dev/null.

Rows 1-4 are check:ci rows. This host has no unshare network sandbox, so they went to the container admission bracket. The host open step succeeded and recorded tree sha256:e24b2cf936ec7be8af97daf9fb0cc0cc29fc93e9f3d69d4d4954ed564d950de9. The container step ran in a --network none container with the engine's default seccomp: image golang@sha256:55395706e9703db746cc507abfc4eb2aea75918f8a8024e4848e2cb81004f5ad (linux/amd64, go1.27.2, git 2.39.5), with the released statusgen v1.0.59 linux/amd64 binary, its sha256 checked against the release checksums. Only loopback and an inert tunl0 interface were present. The container step refused before any row ran, exit 2:

"statusgen verifyrun: container admission refused; no Verify rows executed: the mounted root [the admitted home] digests to sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855, not the sha256:e24b2cf936ec7be8af97daf9fb0cc0cc29fc93e9f3d69d4d4954ed564d950de9 the host recorded at the open step. The container is not running the admitted home"

The home is a linked worktree, and git inside the container reported "fatal: not a git repository" for it. The tree digest came out empty (the sha256 of no input), so admission refused. This is the documented limit for linked worktrees in container mode. The refusal was not retried in another form, and no close step ran, because no witness existed to close. Rows 1-4 therefore have no admitted witness in this run.

| # | Command | Expected | Observed | Date | Runner |
|---|---------|----------|----------|------|--------|
| 1 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotMatchesFreshDiscovery$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotMatchesFreshDiscovery ' "$out")` | exit 0; named PASS | could-not-run: the container admission step refused before any row executed (the mounted linked worktree digested empty), so no network-off witness exists | 2026-10-25 | assay-verifier-app[bot] @ 61eb62a4a61b (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 2 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotIsNotAuthority$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotIsNotAuthority ' "$out")` | exit 0; named PASS | could-not-run: the container admission step refused before any row executed (the mounted linked worktree digested empty), so no network-off witness exists | 2026-10-25 | assay-verifier-app[bot] @ 61eb62a4a61b (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 3 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotCorruptionAndBounds$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotCorruptionAndBounds ' "$out")` | exit 0; named PASS | could-not-run: the container admission step refused before any row executed (the mounted linked worktree digested empty), so no network-off witness exists | 2026-10-25 | assay-verifier-app[bot] @ 61eb62a4a61b (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 4 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestCompiledStartupDiscoveryWorkload$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestCompiledStartupDiscoveryWorkload ' "$out")` | exit 0; named PASS | could-not-run: the container admission step refused before any row executed (the mounted linked worktree digested empty), so no network-off witness exists | 2026-10-25 | assay-verifier-app[bot] @ 61eb62a4a61b (claude-opus-5-5 verifier) (on-behalf-of human:ian) |

Row 5 is a host row (check, not check:ci). Its witness is below, written by statusgen verifyrun --rows 5 on the unedited home.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 5 | `statusgen --root . --consumers --brief desktools-v2/60` | fail exit=2 | sha256:a22a2dbd0e7f | 2026-10-25 | assay-verifier-app[bot] @ 61eb62a4a61b (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#4377 run=91a2a72c0bf68f61bb7eb987dcf4772fd15f86fbf4057c4d9d767ee92d668e5b source=61eb62a4a61bce0f2e0c69b98f1906de80400316 brief=docs/streams/desktools-v2/brief-60-bound-component-activation-discovery-and-reuse-validated-manifest-snapshots.md model=claude-opus-5-5 tier=strong

Row 5 output (its sha256 prefix a22a2dbd0e7f matches the witness): "statusgen: --consumers: COULD-NOT-CHECK: assay:assay:desktools-v2:60 is not in the diff against 61eb62a4a61bce0f2e0c69b98f1906de80400316, and the brief's delivery could not be derived: the committed Evidence has no Verification-Table marker naming the delivery. No routing claim was corroborated and none was disproved." The exit 2 is the instrument reporting that it could not check, not a disproved routing claim. Row 5 as written stays could-not-check until its command names the delivery, which is the check-definition class already tracked in #1927.

Supplemental diagnostics, no acceptance credit for any row. They ran in a separate detached checkout of the same source, outside the admitted home.
- Rows 1-4: each exact command on the plain darwin host, without network isolation, exited 0 with its named PASS line (0.31s, 0.10s, 0.16s and 46.67s). These are successful test observations with acceptance unproven. They are not witnesses and do not discharge a check:ci row.
- Row 5: the explicit-delivery form, statusgen --root . --consumers --brief desktools-v2/60 --delivery 74f50d985cc1224c252a348c65d3639fe2a08aa2 --base (its first parent), exited 0 with "summary: 9 corroborated, 0 disproved, 2 unchecked". The two unchecked entries (tools/desk/cmd/ and statusgen/, both out of scope) are review judgments. This different invocation gives row 5 no credit.

Risk-bearing values. The enumeration covers the delivery diff in activationindex.go and activation.go and the brief's Deliverables. It found these literals, and none of them changed since the earlier runs:
- manifestRevision = "activation-discovery/1" @ tools/desk/internal/deskkit/activationindex.go:17
- manifestLimit = 1 << 20 @ tools/desk/internal/deskkit/activationindex.go:18
- the one-slot bound, slot *manifestSnapshot (a single field) @ tools/desk/internal/deskkit/activationindex.go:127

All three are reversible process-local knobs; the item is marked irreversible: no. Ranked by what breaks if wrong, manifestLimit comes first. Each value only decides whether a parsed snapshot is retained or reused. Every refusal path returns the reference DiscoverManifests result, and activation is recomputed from current configuration on every call.

RISK-VALUE: DERIVED — manifestLimit = 1 << 20 @ tools/desk/internal/deskkit/activationindex.go:18 — the brief's declared fallback fixes "one slot and 1 MiB source/payload limits". Going over the bound marks the source invalid, refuses the payload or skips retention, and each of those falls back to fresh discovery. So the value bounds memory to one 1 MiB slot and cannot change an activation result.
RISK-VALUE: DERIVED — manifestRevision = "activation-discovery/1" @ tools/desk/internal/deskkit/activationindex.go:17 — this is the derivation-revision tag the snapshot contract requires. It is hashed into the source digest and checked on decode, so a mismatch falls back to fresh discovery. The slot is in-process only, so no snapshot can carry over across binaries.

**VERIFY: BLOCKED** — 0 of 5 rows have admitted acceptance evidence. Rows 1-4 (check:ci) are could-not-run because the container admission step refused (linked-worktree tree digest empty), and no host unshare sandbox exists. Row 5 as written is could-not-check (exit 2, delivery not derivable). No acceptance obligation was observed to fail. Next actor: a verifier run whose home is not a linked worktree (or whose git directory resolves inside the container), on a network-off runner, re-runs rows 1-4 under fresh admission; row 5 needs its reviewed check-definition repair (#1927).

Routing note, 2026-10-25 (appended after review; the verdict line above is unchanged). This branch restores the first run's `Verification-Table:` marker above. Once it merges, row 5 has a table to read: in a simulated merge with current main, row 5 as written exits 0 with 9 corroborated, 0 disproved and 2 unchecked. So row 5's next action is an as-written re-run on merged main. The check-definition repair (#1927) named in the third run's next-actor sentence does not gate row 5. Two corrections to the third run's prose: (1) the delivery diff also changed `tools/desk/internal/deskkit/rosterfixture_test.go` (+2/-1), alongside `activationstartup_test.go`; (2) the same empty-tree digest (sha256:e3b0c442…) also appears when the container bind mount does not expose the home. The next container run should confirm the home's files are visible inside the container before it opens the bracket.
### Fourth run, 2026-10-28, at merged source ee2b42102c5f57e7737379bc88dc5902f0624f83

Verification-Table: delivery=74f50d985cc1224c252a348c65d3639fe2a08aa2 base=08d807836774857e8b735e1e4ef0563f6d553d01 original=08d807836774857e8b735e1e4ef0563f6d553d01

This run's provenance marker above names the delivery merge, the unique merge base of its two parents (8121208a6a4f and f23d5828a7f2) as the base, and the same commit as the original acceptance-definition revision; git rev-parse and git merge-base re-derived all three on the home at this source.

Independent verifier pass (claude-opus-5-5, strong tier) at merged main ee2b42102c5f57e7737379bc88dc5902f0624f83. Admission (deskdispatch --check-verifier) returned exit 0 before any row ran, and the attestation it bound is named on both witnesses below. The delivery is merge 74f50d985cc1224c252a348c65d3639fe2a08aa2 (#3811). The forge reports that pull request merged with that merge commit, and its first parent is 8121208a6a4fb011ed1b0e7a00bd983a5aa4feeb. deskpathguard rederive reported 5 rows, all from base, 0 author-added. Since the delivery, the activation sources changed only by a 3-line edit to the startup test file. Host: darwin/arm64, statusgen v1.0.64, KUBECONFIG=/dev/null.

Fail-first: no row is risk-bearing. The brief-wide risk block answers no to all four questions, and no Verify row carries a risk-bearing, live, mutating or end-to-end tag. No row therefore needs a fail-first witness, and none was taken.

Rows 1-4 are check:ci rows. This host has no unshare network sandbox, so they ran in the container admission bracket: host open, container run, host close, in that order, with no edit to the home between the steps. The container ran the release-pinned runner image ghcr.io/medici-finance/verify-runner:v1.0.64@sha256:a00e65af51fd8d6d7ddcfd71627486f08d70c7a9bd6bd136f944d1ff526957a0. The image pin file's sha256 matches the v1.0.64 release checksums. The image runs linux/amd64 (emulated on this host) with go1.27.3, git 2.56.0 and statusgen v1.0.64. It was started with --network none, and only loopback and an inert tunl0 interface were present. The home and the Go module cache were mounted read-only, with GOPROXY=off and GOTOOLCHAIN=local. The Go build cache was a container volume.

Two preflight probes ran in the same image, network-off, before the bracket opened. Neither one is a witness, and neither touched the home. The first was a go list of the deskkit test dependencies and of the three entrypoints' dependencies. The second was a go build of deskboard, deskdispatch and desktoken that warmed the build cache. The startup test builds those three under a 60-second limit each, and the emulated cold build took about 55 seconds for all three together. No Verify row was attempted outside the bracket, and no attempt was discarded.

The container step admitted the home (its tree digest equalled the one the host recorded at the open step), and all four rows passed. The close step appended the Admission-Bracket line. statusgen verifyrun --bracket-digest on the witness file then reported verdict=match with span-lines=tree-digest:1,container-image:1,attestation:1. The block below is that file's bytes, unchanged.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotMatchesFreshDiscovery$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotMatchesFreshDiscovery ' "$out")` | pass exit=0 sandbox=container-netns | sha256:a5221e982c6c | 2026-10-28 | assay-verifier-app[bot] @ ee2b42102c5f (on-behalf-of human:ian) (forge-identity) |
| 2 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotIsNotAuthority$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotIsNotAuthority ' "$out")` | pass exit=0 sandbox=container-netns | sha256:e59ff0676a47 | 2026-10-28 | assay-verifier-app[bot] @ ee2b42102c5f (on-behalf-of human:ian) (forge-identity) |
| 3 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotCorruptionAndBounds$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotCorruptionAndBounds ' "$out")` | pass exit=0 sandbox=container-netns | sha256:70cbe697e507 | 2026-10-28 | assay-verifier-app[bot] @ ee2b42102c5f (on-behalf-of human:ian) (forge-identity) |
| 4 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestCompiledStartupDiscoveryWorkload$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestCompiledStartupDiscoveryWorkload ' "$out")` | pass exit=0 sandbox=container-netns | sha256:265cf588a5ac | 2026-10-28 | assay-verifier-app[bot] @ ee2b42102c5f (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:563d31b7929c73754403bfdfba20b60c82324f2842fcf655a828a13b04cabdfc
Container-Image: sha256:a00e65af51fd8d6d7ddcfd71627486f08d70c7a9bd6bd136f944d1ff526957a0
Verification-Attestation: medici-finance/assay#4734 run=5e391522616528c76fd9cac1bbd4569462eb8881e03ebff3b9f87476f76424f6 source=ee2b42102c5f57e7737379bc88dc5902f0624f83 brief=docs/streams/desktools-v2/brief-60-bound-component-activation-discovery-and-reuse-validated-manifest-snapshots.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=5e391522616528c76fd9cac1bbd4569462eb8881e03ebff3b9f87476f76424f6 source=ee2b42102c5f57e7737379bc88dc5902f0624f83 tree=sha256:563d31b7929c73754403bfdfba20b60c82324f2842fcf655a828a13b04cabdfc witness=sha256:eb73621bc2f5719bf421eb9ef5cc4934d545014a47b170fe1466d79cb5ed7151 opened=2026-10-28T01:30:40Z closed=2026-10-28T01:32:19Z before=receipt after=check-verifier

Row 5 is a host row (check, not check:ci). It ran on the unedited home with statusgen verifyrun --rows 5. The witness below is that run's own table and attestation line, unchanged. It was taken with --dry-run because the landing step appends this fragment to the brief, so the run itself writes nothing into the home. The command's output read "consumers corroboration — base 8121208a6a4fb011ed1b0e7a00bd983a5aa4feeb..74f50d985cc1224c252a348c65d3639fe2a08aa2 (immutable delivered snapshot)" and "summary: 9 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing". The restored Verification-Table marker above lets the command as written find the delivery. The two unchecked entries are the out-of-scope claims for tools/desk/cmd/ and statusgen/. Review: the delivery diff 8121208a6a4f..74f50d985cc1 changes no path under either directory, so both claims hold as stated.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 5 | `statusgen --root . --consumers --brief desktools-v2/60` | pass exit=0 | sha256:ff7f01899d45 | 2026-10-28 | assay-verifier-app[bot] @ ee2b42102c5f (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#4734 run=5e391522616528c76fd9cac1bbd4569462eb8881e03ebff3b9f87476f76424f6 source=ee2b42102c5f57e7737379bc88dc5902f0624f83 brief=docs/streams/desktools-v2/brief-60-bound-component-activation-discovery-and-reuse-validated-manifest-snapshots.md model=claude-opus-5-5 tier=strong

Observed result per row:
- Row 1: pass exit=0 sandbox=container-netns, output sha256:a5221e982c6c. The row's grep found the named PASS line for TestActivationSnapshotMatchesFreshDiscovery.
- Row 2: pass exit=0 sandbox=container-netns, output sha256:e59ff0676a47. The row's grep found the named PASS line for TestActivationSnapshotIsNotAuthority.
- Row 3: pass exit=0 sandbox=container-netns, output sha256:70cbe697e507. The row's grep found the named PASS line for TestActivationSnapshotCorruptionAndBounds.
- Row 4: pass exit=0 sandbox=container-netns, output sha256:265cf588a5ac. The row's grep found the named PASS line for TestCompiledStartupDiscoveryWorkload.
- Row 5: pass exit=0, output sha256:ff7f01899d45. 9 corroborated, 0 disproved, 2 out-of-scope entries left to review (reviewed above).

Risk-bearing values. The enumeration covers the delivery diff of activationindex.go and activation.go and the brief's Deliverables. activation.go adds no literal. activationindex.go introduces these, unchanged since the earlier runs:
- manifestRevision = "activation-discovery/1" @ tools/desk/internal/deskkit/activationindex.go:17
- manifestLimit = 1 << 20 @ tools/desk/internal/deskkit/activationindex.go:18
- the one-slot bound, a single slot *manifestSnapshot field @ tools/desk/internal/deskkit/activationindex.go:127

All three are reversible, process-local values, and the item is marked irreversible: no. Ranked by what breaks if wrong, manifestLimit comes first, then manifestRevision, then the slot count. Each one only decides whether a parsed snapshot is retained or reused. Every refusal path returns the reference DiscoverManifests result, and activation is recomputed from the current configuration on every call.

RISK-VALUE: DERIVED — manifestLimit = 1 << 20 @ tools/desk/internal/deskkit/activationindex.go:18 — the brief's declared fallback fixes "one slot and 1 MiB source/payload limits", and 1 << 20 bytes is exactly 1 MiB. It is applied at lines 72, 89, 97, 139 and 167. Each over-limit path marks the source invalid, returns a validation error or declines retention, and each of those returns fresh reference discovery. The value bounds memory to one 1 MiB slot and cannot change an activation result.
RISK-VALUE: DERIVED — manifestRevision = "activation-discovery/1" @ tools/desk/internal/deskkit/activationindex.go:17 — this is the derivation-revision tag the snapshot contract requires. It is hashed first into every source digest (line 65) and compared on decode (line 182), so a mismatch falls back to fresh discovery. The slot is process-local, so no snapshot carries over between binaries.

**VERIFY: PASS** — 5 of 5 rows pass with admitted witnesses at merged source ee2b42102c5f. Rows 1-4 passed network-off inside a closed admission bracket (verdict=match), and row 5 passed on the host as written. No row is risk-bearing, so no fail-first witness is required. The gate is model, and all risk answers are no.
### Fifth run, 2026-10-30, at merged source 40925e8233c8a63d70682e77ca333e665f1f955e

Verification-Table: delivery=74f50d985cc1224c252a348c65d3639fe2a08aa2 base=08d807836774857e8b735e1e4ef0563f6d553d01 original=08d807836774857e8b735e1e4ef0563f6d553d01

This run's provenance marker above names the delivery merge, the unique merge base of its two parents as the base, and the same commit as the original acceptance-definition revision, as in the fourth run.

Independent verifier pass (claude-opus-5-5, strong tier) at merged main 40925e8233c8a63d70682e77ca333e665f1f955e. Admission (deskdispatch --check-verifier) returned exit 0 before any row ran, and the attestation it bound is named on both witnesses below. The delivery is still merge 74f50d985cc1224c252a348c65d3639fe2a08aa2 (#3811), an ancestor of this source. Its parents are 8121208a6a4f and f23d5828a7f2, and their unique merge base is 08d807836774, as the fourth run's Verification-Table marker records; git rev-parse and git merge-base re-derived all three on the home at this source. deskpathguard rederive reported 5 rows, all from base, 0 author-added. Since the fourth run's source, the activation sources changed in three files: activation.go now imports the lifted gitcore package and makes verb activation refuse with could-not-check when a present .git is not a usable repository, activation_test.go gained tests for that refusal, and the startup test now builds its fixture roots as stub git repositories. No snapshot or index code changed (activationindex.go is byte-identical to the fourth run's source). Host: darwin/arm64, statusgen v1.0.66, desk-tools v1.0.66, git 2.56.0, KUBECONFIG=/dev/null, with no GH_TOKEN in the run environment.

Fail-first: no row is risk-bearing. The brief-wide risk block answers no to all four questions, and no Verify row carries a risk-bearing, live, mutating or end-to-end tag. No row therefore needs a fail-first witness, and none was taken.

Rows 1-4 are check:ci rows. This host has no unshare network sandbox, so they ran in the container admission bracket, selected with --rows 1,2,3,4: host open, container run, host close, in that order, with no edit to the home between the steps. The container ran the release-pinned runner image ghcr.io/medici-finance/verify-runner:v1.0.66@sha256:29494cbeca300a29295a2eeed7398500675cb63c7911d660a08c899e8584d175. The image pin file's sha256 (72d81fb4e67d) matches the v1.0.66 release checksums. The image runs linux/amd64 (emulated on this host) with go1.27.3, git 2.56.0 and statusgen v1.0.66. It was started with --network none, and only loopback and an inert tunl0 interface were present. The home, its git directory and the Go module cache were mounted read-only, with GOPROXY=off and GOTOOLCHAIN=local. The Go build cache was a container volume.

One preflight probe ran in the same image, network-off, before the bracket opened. It is not a witness and wrote nothing to the home: a go list of the deskkit test dependencies, a go build of deskboard, deskdispatch and desktoken, and a compile-only go test -c of the deskkit package, which together warmed the build cache. No Verify row was attempted outside the bracket, and no attempt was discarded.

The container step admitted the home (its tree digest equalled the one the host recorded at the open step), and all four rows passed. The close step appended the Admission-Bracket line. statusgen verifyrun --bracket-digest on the witness file then reported verdict=match with span-lines=tree-digest:1,container-image:1,attestation:1. The block below is that file's bytes, unchanged.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotMatchesFreshDiscovery$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotMatchesFreshDiscovery ' "$out")` | pass exit=0 sandbox=container-netns | sha256:a5221e982c6c | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 2 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotIsNotAuthority$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotIsNotAuthority ' "$out")` | pass exit=0 sandbox=container-netns | sha256:eb7a2a0d8f66 | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 3 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotCorruptionAndBounds$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotCorruptionAndBounds ' "$out")` | pass exit=0 sandbox=container-netns | sha256:6828f81f90ae | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 4 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestCompiledStartupDiscoveryWorkload$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestCompiledStartupDiscoveryWorkload ' "$out")` | pass exit=0 sandbox=container-netns | sha256:86f524209e42 | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:a661369244ed8355ed5de43fd37a5f06b998c2d984bad8d9609bf6f80f234465
Container-Image: sha256:29494cbeca300a29295a2eeed7398500675cb63c7911d660a08c899e8584d175
Verification-Attestation: medici-finance/assay#4962 run=1d43904cf8a848cae7810f5584585d04d6b417eece07d1902c85bfa32e7d95fe source=40925e8233c8a63d70682e77ca333e665f1f955e brief=docs/streams/desktools-v2/brief-60-bound-component-activation-discovery-and-reuse-validated-manifest-snapshots.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=1d43904cf8a848cae7810f5584585d04d6b417eece07d1902c85bfa32e7d95fe source=40925e8233c8a63d70682e77ca333e665f1f955e tree=sha256:a661369244ed8355ed5de43fd37a5f06b998c2d984bad8d9609bf6f80f234465 witness=sha256:9ab388fe4419a8ad84c982ab1daa0cc0d4a7289dc89c702ee1c8ed4c8078c6e4 opened=2026-10-30T02:39:13Z closed=2026-10-30T02:40:04Z before=receipt after=check-verifier

Row 5 is a host row (check, not check:ci). It ran on the home after the bracket closed and before any other Evidence edit, with statusgen verifyrun --rows 5, which wrote the table and attestation line below. The command's output read "consumers corroboration — base 8121208a6a4fb011ed1b0e7a00bd983a5aa4feeb..74f50d985cc1224c252a348c65d3639fe2a08aa2 (immutable delivered snapshot)" and "summary: 9 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing". A separate capture of the same command on the unedited home just before exited 0 and hashed to the same sha256:a1f148981d7f prefix. The two unchecked entries are the out-of-scope claims for tools/desk/cmd/ and statusgen/. Review: the delivery diff 8121208a6a4f..74f50d985cc1 changes no path under either directory, so both claims hold as stated.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 5 | `statusgen --root . --consumers --brief desktools-v2/60` | pass exit=0 | sha256:a1f148981d7f | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#4962 run=1d43904cf8a848cae7810f5584585d04d6b417eece07d1902c85bfa32e7d95fe source=40925e8233c8a63d70682e77ca333e665f1f955e brief=docs/streams/desktools-v2/brief-60-bound-component-activation-discovery-and-reuse-validated-manifest-snapshots.md model=claude-opus-5-5 tier=strong

Observed result per row:
- Row 1: pass exit=0 sandbox=container-netns, output sha256:a5221e982c6c. The command ends in grep -F for the named PASS line, so exit 0 means the line for TestActivationSnapshotMatchesFreshDiscovery was present.
- Row 2: pass exit=0 sandbox=container-netns, output sha256:eb7a2a0d8f66. Exit 0 of the trailing grep means the named PASS line for TestActivationSnapshotIsNotAuthority was present.
- Row 3: pass exit=0 sandbox=container-netns, output sha256:6828f81f90ae. Exit 0 of the trailing grep means the named PASS line for TestActivationSnapshotCorruptionAndBounds was present.
- Row 4: pass exit=0 sandbox=container-netns, output sha256:86f524209e42. Exit 0 of the trailing grep means the named PASS line for TestCompiledStartupDiscoveryWorkload was present.
- Row 5: pass exit=0, output sha256:a1f148981d7f. 9 corroborated, 0 disproved, and 2 out-of-scope entries left to review (reviewed above).

Risk-bearing values. The enumeration covers the delivery diff (activationindex.go, activation.go and the delivered deskkit test files), the later changes to activation.go and the startup test, and the brief's Deliverables. The delivery adds no literal to activation.go, and the later change there adds only a refusal message. These literals were introduced:
- manifestRevision = "activation-discovery/1" @ tools/desk/internal/deskkit/activationindex.go:17
- manifestLimit = 1 << 20 @ tools/desk/internal/deskkit/activationindex.go:18
- the one-slot bound, a single slot *manifestSnapshot field @ tools/desk/internal/deskkit/activationindex.go:127
- test build limit 60*time.Second @ tools/desk/internal/deskkit/activationstartup_test.go:67 and test run limit 10*time.Second @ tools/desk/internal/deskkit/activationstartup_test.go:85
- fixture tree sizes []int{4, 256} @ tools/desk/internal/deskkit/activationstartup_test.go:110 and tools/desk/internal/deskkit/activationbench_test.go:16

All of them are reversible, and the item is marked irreversible: no. Ranked by what breaks if wrong, manifestLimit comes first, then manifestRevision, then the slot count. The test limits and fixture sizes are test-only knobs and rank last. The three runtime values only decide whether a parsed snapshot is retained or reused. Every refusal path returns the reference DiscoverManifests result, and activation is recomputed from the current configuration on every call.

RISK-VALUE: DERIVED — manifestLimit = 1 << 20 @ tools/desk/internal/deskkit/activationindex.go:18 — the brief's declared fallback fixes "one slot and 1 MiB source/payload limits", and 1 << 20 bytes is exactly 1 MiB. It is applied at lines 72, 89, 97, 139 and 167. Each over-limit path marks the source invalid, returns a validation error or declines retention, and each of those returns fresh reference discovery. The value bounds memory to one 1 MiB slot and cannot change an activation result.
RISK-VALUE: DERIVED — manifestRevision = "activation-discovery/1" @ tools/desk/internal/deskkit/activationindex.go:17 — this is the derivation-revision tag the snapshot contract requires. It is hashed first into every source digest (line 65) and compared on decode (line 182), so a mismatch falls back to fresh discovery. The slot is process-local, so no snapshot carries over between binaries.

Risk-path note. statusgen --lint on this home reports a risk-files-crossread notice for this brief: it declares a path under tools/desk/internal/deskkit/, which is a security-path trigger, while answering no to all four risk questions. The enumeration above ran anyway. Its scope is the delivery diff and the later activation change. Neither changes a credential, role grant or trust decision. Activation is recomputed from the current configuration on every call, and the later change only adds a refusal when a present .git is unusable. The no answers stand for this delivery. The same lint run's one PROBLEM concerns a different brief (desktools-v2/65), not this one.

**VERIFY: PASS** — 5 of 5 rows pass with admitted witnesses at merged source 40925e8233c8. Rows 1-4 passed network-off inside a closed admission bracket (verdict=match), and row 5 passed on the host as written. No row is risk-bearing, so no fail-first witness is required. The gate is model, and all risk answers are no.
### Sixth run, 2026-11-01, at merged source 1bfcf9a4dcb5689ed5c9172e35abf95fc2241a88

Verification-Table: delivery=74f50d985cc1224c252a348c65d3639fe2a08aa2 base=08d807836774857e8b735e1e4ef0563f6d553d01 original=08d807836774857e8b735e1e4ef0563f6d553d01

Independent verifier pass (claude-opus-5-5, strong tier, not the implementer) at merged main 1bfcf9a4dcb5689ed5c9172e35abf95fc2241a88, run fresh and independently of the earlier blocks above. Admission (deskdispatch --check-verifier) returned exit 0 before any row ran; the attestation it bound (medici-finance/assay#5185) is named on both witnesses below. Re-derived on the home at this source: the delivery is merge 74f50d985cc1224c252a348c65d3639fe2a08aa2 (#3811), on HEAD's first-parent chain; its parents 8121208a6a4f and f23d5828a7f2 have the single merge base 08d807836774. The Verify table at 08d807836774, at both parents, at the delivery and at this source is byte-identical, so the marker above names the merge base as both base and original and no acceptance transition is involved. deskpathguard rederive reported 5 rows, 0 author-added. No file named activation* under tools/desk/internal/deskkit/ changed between the fifth run's source 40925e8233c8 and this source, and tools/desk/go.mod and go.sum are unchanged since the v1.0.67 tag. Host: darwin/arm64, statusgen v1.0.67, git 2.56.0, KUBECONFIG=/dev/null, no forge token in the run environment.

Fail-first: no row is risk-bearing. The brief-wide risk block answers no to all four questions, and no Verify row carries a risk-bearing, live, mutating or end-to-end tag, so no fail-first witness is required and none was taken.

Rows 1-4 are check:ci rows. This host has no unshare network sandbox, so they ran in the container admission bracket, selected with --rows 1,2,3,4: host open, container run, host close, with no edit to the home between the steps. The container ran the release-pinned runner image ghcr.io/medici-finance/verify-runner:v1.0.67@sha256:f073d208c69e1e2f5ce5b680ad536d7a3cef3c80756823b9643cab4f7d1068aa; the v1.0.67 release's verify-runner-image.txt names that exact reference and its sha256 (3d56c89c5cb8) matches the release checksums. The image runs linux/amd64 (emulated on this host) with go1.27.3, git 2.56.0 and statusgen v1.0.67, started with --network none. The home and its git directory were mounted read-only, with GOPROXY=off, GOTOOLCHAIN=local and the image's baked module cache; the Go build cache was a container volume.

One preflight probe ran in the same image, network-off, before the bracket opened. It is not a witness and wrote nothing to the home: a compile-only go test -c of the deskkit package and go builds of deskboard, deskdispatch and desktoken, which warmed the build-cache volume. No Verify row was attempted outside the bracket, and no attempt was discarded.

The container step admitted the home (its tree digest equalled the one recorded at the open step) and all four rows passed. The close step appended the Admission-Bracket line. statusgen verifyrun --bracket-digest on the witness then reported verdict=match with span-lines=tree-digest:1,container-image:1,attestation:1. The block below is that file's bytes, unchanged.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotMatchesFreshDiscovery$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotMatchesFreshDiscovery ' "$out")` | pass exit=0 sandbox=container-netns | sha256:27647695b5fc | 2026-11-01 | assay-verifier-app[bot] @ 1bfcf9a4dcb5 (on-behalf-of human:ian) (forge-identity) |
| 2 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotIsNotAuthority$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotIsNotAuthority ' "$out")` | pass exit=0 sandbox=container-netns | sha256:e59ff0676a47 | 2026-11-01 | assay-verifier-app[bot] @ 1bfcf9a4dcb5 (on-behalf-of human:ian) (forge-identity) |
| 3 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotCorruptionAndBounds$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotCorruptionAndBounds ' "$out")` | pass exit=0 sandbox=container-netns | sha256:ebb8cac93848 | 2026-11-01 | assay-verifier-app[bot] @ 1bfcf9a4dcb5 (on-behalf-of human:ian) (forge-identity) |
| 4 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestCompiledStartupDiscoveryWorkload$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestCompiledStartupDiscoveryWorkload ' "$out")` | pass exit=0 sandbox=container-netns | sha256:eb1377cc2003 | 2026-11-01 | assay-verifier-app[bot] @ 1bfcf9a4dcb5 (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:93796457ee1c2fb9b349ec6bbef3bfdc96fa55c7877b4c2ac9082ed859095fb0
Container-Image: sha256:f073d208c69e1e2f5ce5b680ad536d7a3cef3c80756823b9643cab4f7d1068aa
Verification-Attestation: medici-finance/assay#5185 run=5aa2466e0ffb08e576b5b6748c5ec2a4213aced649dc97b3d45b48843530fabb source=1bfcf9a4dcb5689ed5c9172e35abf95fc2241a88 brief=docs/streams/desktools-v2/brief-60-bound-component-activation-discovery-and-reuse-validated-manifest-snapshots.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=5aa2466e0ffb08e576b5b6748c5ec2a4213aced649dc97b3d45b48843530fabb source=1bfcf9a4dcb5689ed5c9172e35abf95fc2241a88 tree=sha256:93796457ee1c2fb9b349ec6bbef3bfdc96fa55c7877b4c2ac9082ed859095fb0 witness=sha256:7f913d397b66a4002e8a0bd6811aaaa8c8f23a9d516b22197423d2d435400220 opened=2026-11-01T21:06:13Z closed=2026-11-01T21:09:18Z before=receipt after=check-verifier

Row 5 is a host row (check, not check:ci). It ran on the unedited home after the bracket closed, with statusgen verifyrun --rows 5 --dry-run, which printed the table and attestation line below (reproduced unchanged; nothing was written to the home). Its output read "consumers corroboration — base 8121208a6a4fb011ed1b0e7a00bd983a5aa4feeb..74f50d985cc1224c252a348c65d3639fe2a08aa2 (immutable delivered snapshot)" and "summary: 9 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing". A separate hand capture of the same command on the home just before exited 0 and hashed to the same sha256:a70574ea4c8a prefix. The two unchecked entries are the out-of-scope claims for tools/desk/cmd/ and statusgen/. Review: the delivery diff 8121208a6a4f..74f50d985cc1 touches 13 paths and none is under either directory, so both claims hold as stated.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 5 | `statusgen --root . --consumers --brief desktools-v2/60` | pass exit=0 | sha256:a70574ea4c8a | 2026-11-01 | assay-verifier-app[bot] @ 1bfcf9a4dcb5 (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#5185 run=5aa2466e0ffb08e576b5b6748c5ec2a4213aced649dc97b3d45b48843530fabb source=1bfcf9a4dcb5689ed5c9172e35abf95fc2241a88 brief=docs/streams/desktools-v2/brief-60-bound-component-activation-discovery-and-reuse-validated-manifest-snapshots.md model=claude-opus-5-5 tier=strong

Observed result per row:
- Row 1: pass exit=0 sandbox=container-netns, output sha256:27647695b5fc. The command ends in grep -F for the named PASS line, so exit 0 means the line for TestActivationSnapshotMatchesFreshDiscovery was present.
- Row 2: pass exit=0 sandbox=container-netns, output sha256:e59ff0676a47. Exit 0 of the trailing grep means the named PASS line for TestActivationSnapshotIsNotAuthority was present.
- Row 3: pass exit=0 sandbox=container-netns, output sha256:ebb8cac93848. Exit 0 of the trailing grep means the named PASS line for TestActivationSnapshotCorruptionAndBounds was present.
- Row 4: pass exit=0 sandbox=container-netns, output sha256:eb1377cc2003. Exit 0 of the trailing grep means the named PASS line for TestCompiledStartupDiscoveryWorkload was present.
- Row 5: pass exit=0, output sha256:a70574ea4c8a. 9 corroborated, 0 disproved, and 2 out-of-scope entries left to review (reviewed above).

Risk-bearing values. The enumeration covers the delivery diff (activationindex.go, activation.go and the delivered deskkit test files) and the brief's Deliverables; the activation sources are unchanged since the fifth run's source. Literals introduced (lines re-read at this source):
- manifestRevision = "activation-discovery/1" @ tools/desk/internal/deskkit/activationindex.go:17
- manifestLimit = 1 << 20 @ tools/desk/internal/deskkit/activationindex.go:18
- the one-slot bound, a single slot *manifestSnapshot field @ tools/desk/internal/deskkit/activationindex.go:127
- test build limit 60*time.Second @ tools/desk/internal/deskkit/activationstartup_test.go:67 and test run limit 10*time.Second @ tools/desk/internal/deskkit/activationstartup_test.go:85
- fixture tree sizes []int{4, 256} @ tools/desk/internal/deskkit/activationstartup_test.go:110 and tools/desk/internal/deskkit/activationbench_test.go:16

All are reversible, and the item is marked irreversible: no. Ranked by what breaks if wrong: manifestLimit, then manifestRevision, then the slot count; the test limits and fixture sizes are test-only knobs and rank last. The runtime values only decide whether a parsed snapshot is retained or reused. Every refusal path returns the reference DiscoverManifests result, and activation is recomputed from the current configuration on every call.

RISK-VALUE: DERIVED — manifestLimit = 1 << 20 @ tools/desk/internal/deskkit/activationindex.go:18 — the brief's declared fallback fixes "one slot and 1 MiB source/payload limits", and 1 << 20 bytes is exactly 1 MiB. It is applied at lines 72 (source size marks invalid), 89 and 97 (per-manifest read capped at limit+1 then refused), 139 (cached payload re-checked) and 167 (oversized payload never retained). Each over-limit path falls back to fresh reference discovery, so the value bounds memory to one 1 MiB slot and cannot change an activation result.
RISK-VALUE: DERIVED — manifestRevision = "activation-discovery/1" @ tools/desk/internal/deskkit/activationindex.go:17 — the derivation-revision tag the snapshot contract requires. It is hashed first into every source digest (line 65) and compared on decode (line 182), so a mismatch falls back to fresh discovery; the slot is process-local, so no snapshot carries across binaries.

**VERIFY: PASS** — 5 of 5 rows pass with admitted witnesses at merged source 1bfcf9a4dcb5. Rows 1-4 passed network-off inside a closed admission bracket (verdict=match), and row 5 passed on the host as written. No row is risk-bearing, so no fail-first witness is required. The gate is model, and all risk answers are no.
### Re-verification, 2026-11-08, at merged source 2e1ddcbd72c2dbe2674821bd7eac6c16c6189e0f

Verification-Table: delivery=74f50d985cc1224c252a348c65d3639fe2a08aa2 base=08d807836774857e8b735e1e4ef0563f6d553d01 original=08d807836774857e8b735e1e4ef0563f6d553d01

Independent verifier pass (claude-opus-5-5, strong tier, not the implementer) at merged main 2e1ddcbd72c2dbe2674821bd7eac6c16c6189e0f under desk tools v1.0.78, woken by a change to the item's inputs. Admission (deskdispatch --check-verifier) returned exit 0 before any row ran; the attestation it bound (medici-finance/assay#5801) is named on the witness below. Re-derived on the home at this source: the delivery is still merge 74f50d985cc1224c252a348c65d3639fe2a08aa2 (#3811), on HEAD's first-parent chain; its parents 8121208a6a4f and f23d5828a7f2 have the single merge base 08d807836774. The Verify section at that base, at both parents, at the delivery and at this source hashes identically, so the marker above names the merge base as both base and original. deskpathguard rederive reported 5 rows, 0 author-added. No activation source or test under tools/desk/internal/deskkit/ changed between the sixth run's source 1bfcf9a4dcb5 and this source. tools/desk/go.mod and go.sum did change since then: new module requirements include github.com/jackc/pgx/v5 v5.12.0, github.com/pressly/goose/v3 v3.29.0 and a new replaced workflow module, and several existing requirements moved versions. Host: darwin/arm64, statusgen v1.0.78, git 2.56.0, KUBECONFIG=/dev/null, no GitHub access variable in the run environment.

Fail-first: no row is risk-bearing. The brief-wide risk block answers no to all four questions, and no Verify row carries a risk-bearing, live, mutating or end-to-end tag, so no fail-first witness is required and none was taken.

Rows 1-4 (check:ci) not run. This host has no unshare network sandbox, so these rows can only be credited through the container admission bracket. The pinned runner image is ghcr.io/medici-finance/verify-runner:v1.0.75 at index digest sha256:732786a33ebfa6dc1d80d396781df1f31c5331f67a8c0bd97518785f5a72b173; its linux/arm64 manifest is sha256:576cb2e49407447769b79a32af370a23e1c108d62842b8f1772a809d1d3b7617. A preflight probe in that arm64 image (not a witness, nothing written to the home), started with --network none, the home mounted read-only, GOPROXY=off and GOWORK=off, ran go list -deps -test ./internal/deskkit/ in tools/desk. It exited non-zero: the image's module cache has no github.com/jackc tree, and go reported "can't load test package: /work/workflow/internal/pgtest/fixture.go:19:2: module lookup disabled by GOPROXY=off". The deskkit test package therefore cannot build from the pinned image's module cache at this source. This is the known runner-image gap medici-finance/assay#4683, so the bracket was not opened and none of rows 1-4 ran in a container. They are not counted as failed. The single host verifyrun over the whole table recorded rows 1-4 could-not-run because the unshare sandbox is a Linux facility; the image gap above is the reason no container bracket replaced it.

Row 5 (check) ran on the unedited home in the same verifyrun invocation, before any Evidence prose was added, and passed with exit 0 (output sha256:e86a30b1c98c). The two out-of-scope consumer claims (tools/desk/cmd/ and statusgen/) remain review items: the delivery diff 8121208a6a4f..74f50d985cc1 touches 13 paths and none is under either directory, so both claims hold as stated.

Risk-bearing values. The enumeration covers the delivery diff (activationindex.go, activation.go and the delivered deskkit test files) and the brief's Deliverables; the activation sources are unchanged since the sixth run's source, and the lines below were re-read at this source:
- manifestRevision = "activation-discovery/1" @ tools/desk/internal/deskkit/activationindex.go:17
- manifestLimit = 1 << 20 @ tools/desk/internal/deskkit/activationindex.go:18
- the one-slot bound, a single slot *manifestSnapshot field @ tools/desk/internal/deskkit/activationindex.go:127
- test limits and fixture sizes in activationstartup_test.go and activationbench_test.go (test-only knobs, ranked last)

All are reversible, and the item is marked irreversible: no. Ranked by what breaks if wrong: manifestLimit, then manifestRevision, then the slot count.

RISK-VALUE: DERIVED — manifestLimit = 1 << 20 @ tools/desk/internal/deskkit/activationindex.go:18 — the brief's declared fallback fixes "one slot and 1 MiB source/payload limits", and 1 << 20 bytes is exactly 1 MiB; every over-limit path falls back to fresh reference discovery, so the value bounds memory and cannot change an activation result.
RISK-VALUE: DERIVED — manifestRevision = "activation-discovery/1" @ tools/desk/internal/deskkit/activationindex.go:17 — the derivation-revision tag the snapshot contract requires; it is hashed into every source digest and compared on decode, so a mismatch falls back to fresh discovery, and the slot is process-local.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotMatchesFreshDiscovery$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotMatchesFreshDiscovery ' "$out")` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-11-08 | assay-verifier-app[bot] @ 2e1ddcbd72c2 (on-behalf-of human:ian) (forge-identity) |
| 2 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotIsNotAuthority$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotIsNotAuthority ' "$out")` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-11-08 | assay-verifier-app[bot] @ 2e1ddcbd72c2 (on-behalf-of human:ian) (forge-identity) |
| 3 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotCorruptionAndBounds$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotCorruptionAndBounds ' "$out")` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-11-08 | assay-verifier-app[bot] @ 2e1ddcbd72c2 (on-behalf-of human:ian) (forge-identity) |
| 4 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestCompiledStartupDiscoveryWorkload$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestCompiledStartupDiscoveryWorkload ' "$out")` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-11-08 | assay-verifier-app[bot] @ 2e1ddcbd72c2 (on-behalf-of human:ian) (forge-identity) |
| 5 | `statusgen --root . --consumers --brief desktools-v2/60` | pass exit=0 | sha256:e86a30b1c98c | 2026-11-08 | assay-verifier-app[bot] @ 2e1ddcbd72c2 (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#5801 run=53005313c678eec3fb94c978976e0ada14428e9c672d103c8b6ca650d95c208d source=2e1ddcbd72c2dbe2674821bd7eac6c16c6189e0f brief=docs/streams/desktools-v2/brief-60-bound-component-activation-discovery-and-reuse-validated-manifest-snapshots.md model=claude-opus-5-5 tier=strong

**VERIFY: BLOCKED** — at merged source 2e1ddcbd72c2, row 5 passed on the host; rows 1-4 (check:ci) were not run because the pinned verify-runner v1.0.75 image's module cache lacks modules this source's tools/desk/go.mod now requires (medici-finance/assay#4683). No obligation failed. The gate is model, and all risk answers are no.

### Re-verification, 2026-11-10, at merged source a3741ab4571829f9ff70f32ce800fabe0351f5b5

Verification-Table: delivery=74f50d985cc1224c252a348c65d3639fe2a08aa2 base=08d807836774857e8b735e1e4ef0563f6d553d01 original=08d807836774857e8b735e1e4ef0563f6d553d01

Independent verifier pass (claude-opus-5-5, strong tier, not the implementer) at merged main a3741ab4571829f9ff70f32ce800fabe0351f5b5 under desk tools v1.0.81. Admission (deskdispatch --check-verifier) returned exit 0 before any row ran; the attestation it bound (medici-finance/assay#5937) is named on both witnesses below. Re-derived on the home at this source: the delivery is still merge 74f50d985cc1224c252a348c65d3639fe2a08aa2 (#3811), on HEAD's first-parent chain; its parents 8121208a6a4f and f23d5828a7f2 have the single merge base 08d807836774. The Verify section at that base, at the first parent, at the delivery and at this source hashes identically, so the marker above names the merge base as both base and original. deskpathguard rederive reported 5 rows, 0 author-added. No activation source or test under tools/desk/internal/deskkit/ changed since source b1f0161efb61; tools/desk/go.mod gained 3 lines in that span. Host: darwin/arm64, statusgen v1.0.81, git 2.56.0, KUBECONFIG=/dev/null, no GitHub access variable in the run environment.

Fail-first: no row is risk-bearing. The brief-wide risk block answers no to all four questions, and no Verify row carries a risk-bearing, live, mutating or end-to-end tag, so no fail-first witness is required and none was taken.

Rows 1-4 are check:ci rows. This host has no unshare network sandbox, so they ran in the container admission bracket, selected with --rows 1,2,3,4: host open, container run, host close, with no edit to the home between the steps. The open step used --module-cache with a new empty directory outside the home; it downloaded the 14 listed module roots against their go.sum and recorded Module-Cache sha256:7f8fa9800956. The container ran the release-pinned runner image ghcr.io/medici-finance/verify-runner:v1.0.81@sha256:03a2949dfe483f2645e14b85369c1923f1fb4710c7e5ea37a9b915d0073dde59; the v1.0.81 release's verify-runner-image.txt names that exact reference and its sha256 (bf09d07939b5) matches the release checksums. Its native linux/arm64 entry carries go1.27.3, git 2.56.0 and statusgen v1.0.81, and it was started with the flags the open step printed: --network none, --read-only, the module cache mounted read-only, GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly. The home and its git directory were mounted read-only, the receipt read-only, the Go build cache was a container volume and HOME was a throwaway directory on a tmpfs. Before the bracket opened, one version probe in the same image (statusgen, git and go versions only, network-off, home not mounted) ran; it is not a witness. No Verify row was attempted outside the bracket, and no attempt was discarded.

The container step admitted the home (its tree digest equalled the one recorded at the open step) and all four rows passed. The close step appended the Admission-Bracket line. statusgen verifyrun --bracket-digest on the witness then reported verdict=match with span-lines=tree-digest:1,container-image:1,attestation:1. The block below is that file's bytes, unchanged.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotMatchesFreshDiscovery$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotMatchesFreshDiscovery ' "$out")` | pass exit=0 sandbox=container-netns | sha256:5db2c8e3b956 | 2026-11-10 | assay-verifier-app[bot] @ a3741ab45718 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotIsNotAuthority$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotIsNotAuthority ' "$out")` | pass exit=0 sandbox=container-netns | sha256:4c7e121da6a7 | 2026-11-10 | assay-verifier-app[bot] @ a3741ab45718 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotCorruptionAndBounds$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotCorruptionAndBounds ' "$out")` | pass exit=0 sandbox=container-netns | sha256:a62143b2c17b | 2026-11-10 | assay-verifier-app[bot] @ a3741ab45718 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestCompiledStartupDiscoveryWorkload$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestCompiledStartupDiscoveryWorkload ' "$out")` | pass exit=0 sandbox=container-netns | sha256:be234febbd80 | 2026-11-10 | assay-verifier-app[bot] @ a3741ab45718 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:7f8c648af2bdaaec92804cfa0f7a6812cc044fea8bd251465c1fb8857e4d5c86
Container-Image: sha256:03a2949dfe483f2645e14b85369c1923f1fb4710c7e5ea37a9b915d0073dde59
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#5937 run=cc9fc03d2c10b1792d0e34f59c2b732200737b4875d77ebfa871db7206517522 source=a3741ab4571829f9ff70f32ce800fabe0351f5b5 brief=docs/streams/desktools-v2/brief-60-bound-component-activation-discovery-and-reuse-validated-manifest-snapshots.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=cc9fc03d2c10b1792d0e34f59c2b732200737b4875d77ebfa871db7206517522 source=a3741ab4571829f9ff70f32ce800fabe0351f5b5 tree=sha256:7f8c648af2bdaaec92804cfa0f7a6812cc044fea8bd251465c1fb8857e4d5c86 witness=sha256:227b7ddefb9f31e9f2ecd8770fd14354aa66b03594e78edefb087de9f542736e opened=2026-11-10T03:33:00Z closed=2026-11-10T03:34:10Z before=receipt after=check-verifier

Row 5 is a host row (check, not check:ci). It ran on the unedited home after the bracket closed, with statusgen verifyrun --rows 5 --dry-run, which printed the table and attestation line below (reproduced unchanged; nothing was written to the home). Its output read "consumers corroboration — base 8121208a6a4fb011ed1b0e7a00bd983a5aa4feeb..74f50d985cc1224c252a348c65d3639fe2a08aa2 (immutable delivered snapshot)" and "summary: 9 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing". A separate hand capture of the same command on the home exited 0 and hashed to the same sha256:e86a30b1c98c prefix. The two unchecked entries are the out-of-scope claims for tools/desk/cmd/ and statusgen/. Review: the delivery diff 8121208a6a4f..74f50d985cc1 touches 13 paths and none is under either directory, so both claims hold as stated.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 5 | `statusgen --root . --consumers --brief desktools-v2/60` | pass exit=0 | sha256:e86a30b1c98c | 2026-11-10 | assay-verifier-app[bot] @ a3741ab45718 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#5937 run=cc9fc03d2c10b1792d0e34f59c2b732200737b4875d77ebfa871db7206517522 source=a3741ab4571829f9ff70f32ce800fabe0351f5b5 brief=docs/streams/desktools-v2/brief-60-bound-component-activation-discovery-and-reuse-validated-manifest-snapshots.md model=claude-opus-5-5 tier=strong

Observed result per row:
- Row 1: pass exit=0 sandbox=container-netns, output sha256:5db2c8e3b956. The command ends in grep -F for the named PASS line, so exit 0 means the line for TestActivationSnapshotMatchesFreshDiscovery was present.
- Row 2: pass exit=0 sandbox=container-netns, output sha256:4c7e121da6a7. Exit 0 of the trailing grep means the named PASS line for TestActivationSnapshotIsNotAuthority was present.
- Row 3: pass exit=0 sandbox=container-netns, output sha256:a62143b2c17b. Exit 0 of the trailing grep means the named PASS line for TestActivationSnapshotCorruptionAndBounds was present.
- Row 4: pass exit=0 sandbox=container-netns, output sha256:be234febbd80. Exit 0 of the trailing grep means the named PASS line for TestCompiledStartupDiscoveryWorkload was present.
- Row 5: pass exit=0, output sha256:e86a30b1c98c. 9 corroborated, 0 disproved, and 2 out-of-scope entries left to review (reviewed above).

Risk-bearing values. The enumeration covers the delivery diff (activationindex.go, activation.go and the delivered deskkit test files) and the brief's Deliverables; the activation sources are unchanged since source b1f0161efb61, and the lines below were re-read at this source:
- manifestRevision = "activation-discovery/1" @ tools/desk/internal/deskkit/activationindex.go:17
- manifestLimit = 1 << 20 @ tools/desk/internal/deskkit/activationindex.go:18
- the one-slot bound, a single slot *manifestSnapshot field @ tools/desk/internal/deskkit/activationindex.go:127
- test build limit 60*time.Second @ tools/desk/internal/deskkit/activationstartup_test.go:67 and test run limit 10*time.Second @ tools/desk/internal/deskkit/activationstartup_test.go:85
- fixture tree sizes []int{4, 256} @ tools/desk/internal/deskkit/activationstartup_test.go:110 and tools/desk/internal/deskkit/activationbench_test.go:16

All are reversible, and the item is marked irreversible: no. Ranked by what breaks if wrong: manifestLimit, then manifestRevision, then the slot count; the test limits and fixture sizes are test-only knobs and rank last.

RISK-VALUE: DERIVED — manifestLimit = 1 << 20 @ tools/desk/internal/deskkit/activationindex.go:18 — the brief's declared fallback fixes "one slot and 1 MiB source/payload limits", and 1 << 20 bytes is exactly 1 MiB. It is applied at lines 72, 89, 97, 139 and 167, and every over-limit path falls back to fresh reference discovery, so the value bounds memory to one 1 MiB slot and cannot change an activation result.
RISK-VALUE: DERIVED — manifestRevision = "activation-discovery/1" @ tools/desk/internal/deskkit/activationindex.go:17 — the derivation-revision tag the snapshot contract requires. It is hashed into every source digest (line 65) and compared on decode (line 182), so a mismatch falls back to fresh discovery; the slot is process-local, so no snapshot carries across binaries.

**VERIFY: PASS** — 5 of 5 rows pass with admitted witnesses at merged source a3741ab45718. Rows 1-4 passed network-off inside a closed admission bracket (verdict=match), and row 5 passed on the host as written. No row is risk-bearing, so no fail-first witness is required. The gate is model, and all risk answers are no.
### Re-verification, 2026-11-13, at merged source 4b7942836f5d809de264179926543417401fdc06

Verification-Table: delivery=74f50d985cc1224c252a348c65d3639fe2a08aa2 base=08d807836774857e8b735e1e4ef0563f6d553d01 original=08d807836774857e8b735e1e4ef0563f6d553d01

Independent verifier pass (claude-opus-5-5, strong tier, not the implementer) at merged main 4b7942836f5d809de264179926543417401fdc06 under desk tools v1.0.83. Admission (deskdispatch --check-verifier) returned exit 0 before any row ran; the attestation it bound (medici-finance/assay#6359) is named on both witnesses below. Re-derived on the home at this source: the delivery is still merge 74f50d985cc1224c252a348c65d3639fe2a08aa2 (#3811), on HEAD's first-parent chain; its parents 8121208a6a4f and f23d5828a7f2 have the single merge base 08d807836774. The Verify section at that base, at the first parent, at the delivery and at this source hashes identically, so the marker above names the merge base as both base and original. deskpathguard rederive reported 5 rows, 0 author-added. No activation source or test under tools/desk/internal/deskkit/ (activation*, rosterfixture_test.go, testdata/activation_mutations.py) and neither tools/desk/go.mod nor go.sum changed between the previous pass's source a3741ab45718 and this source. Host: darwin/arm64, statusgen v1.0.83, git 2.56.1, KUBECONFIG=/dev/null, no GitHub access variable in the run environment.

Fail-first: no row is risk-bearing. The brief-wide risk block answers no to all four questions, and no Verify row carries a risk-bearing, live, mutating or end-to-end tag, so no fail-first witness is required and none was taken.

Rows 1-4 are check:ci rows. This host has no unshare network sandbox, so they ran in the container admission bracket, selected with --rows 1,2,3,4: host open, container run, host close, with no edit to the home between the steps. The open step used --module-cache with a new empty directory outside the home; it downloaded the 14 listed module roots against their go.sum and recorded Module-Cache sha256:7f8fa9800956. The container ran the release-pinned runner image ghcr.io/medici-finance/verify-runner:v1.0.83@sha256:472a3fce50e18c742c36ac54d6898331ea7edad409c2499dc2d8855e8dac71b4; the v1.0.83 release's verify-runner-image.txt names that exact reference and its sha256 (6afb69312ed4) matches the release checksums. Its native linux/arm64 entry carries go1.27.3, git 2.56.0 and statusgen v1.0.83, and it was started with the flags the open step printed: --network none, --read-only, the module cache mounted read-only, GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly. The home and its git directory were mounted read-only, the receipt read-only, the Go build cache and HOME lived on a tmpfs. No Verify row was attempted outside the bracket, and no attempt was discarded.

The container step admitted the home (its tree digest equalled the one recorded at the open step) and all four rows passed. The close step appended the Admission-Bracket line. statusgen verifyrun --bracket-digest on the witness then reported verdict=match with span-lines=tree-digest:1,container-image:1,attestation:1. The block below is that file's bytes, unchanged.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotMatchesFreshDiscovery$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotMatchesFreshDiscovery ' "$out")` | pass exit=0 sandbox=container-netns | sha256:5db2c8e3b956 | 2026-11-13 | assay-verifier-app[bot] @ 4b7942836f5d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotIsNotAuthority$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotIsNotAuthority ' "$out")` | pass exit=0 sandbox=container-netns | sha256:4c7e121da6a7 | 2026-11-13 | assay-verifier-app[bot] @ 4b7942836f5d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotCorruptionAndBounds$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotCorruptionAndBounds ' "$out")` | pass exit=0 sandbox=container-netns | sha256:a62143b2c17b | 2026-11-13 | assay-verifier-app[bot] @ 4b7942836f5d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestCompiledStartupDiscoveryWorkload$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestCompiledStartupDiscoveryWorkload ' "$out")` | pass exit=0 sandbox=container-netns | sha256:8fd944c5ba6d | 2026-11-13 | assay-verifier-app[bot] @ 4b7942836f5d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:25e3722044ba1d021c97840158a052db5772d8480f65ff4c6c31f8efc00bd5b7
Container-Image: sha256:472a3fce50e18c742c36ac54d6898331ea7edad409c2499dc2d8855e8dac71b4
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6359 run=b6af828f873fbba329e81d3ead6479b561d88d3049823ccce61acbdb079336d0 source=4b7942836f5d809de264179926543417401fdc06 brief=docs/streams/desktools-v2/brief-60-bound-component-activation-discovery-and-reuse-validated-manifest-snapshots.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=b6af828f873fbba329e81d3ead6479b561d88d3049823ccce61acbdb079336d0 source=4b7942836f5d809de264179926543417401fdc06 tree=sha256:25e3722044ba1d021c97840158a052db5772d8480f65ff4c6c31f8efc00bd5b7 witness=sha256:8c7b979068ae074a3def25395c3d5ed52e27d976c6215edb6986aa2279abf6b9 opened=2026-11-13T03:05:26Z closed=2026-11-13T03:06:45Z before=receipt after=check-verifier

Row 5 is a host row (check, not check:ci). It ran on the unedited home after the bracket closed, with statusgen verifyrun --rows 5 --dry-run, which printed the table and attestation line below (reproduced unchanged; nothing was written to the home). Its output read "consumers corroboration — base 8121208a6a4fb011ed1b0e7a00bd983a5aa4feeb..74f50d985cc1224c252a348c65d3639fe2a08aa2 (immutable delivered snapshot)" and "summary: 9 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing". A separate hand capture of the same command on the home exited 0 and hashed to the same sha256:e86a30b1c98c prefix. The two unchecked entries are the out-of-scope claims for tools/desk/cmd/ and statusgen/. Review: the delivery diff 8121208a6a4f..74f50d985cc1 touches 13 paths and none is under either directory, so both claims hold as stated.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 5 | `statusgen --root . --consumers --brief desktools-v2/60` | pass exit=0 | sha256:e86a30b1c98c | 2026-11-13 | assay-verifier-app[bot] @ 4b7942836f5d (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#6359 run=b6af828f873fbba329e81d3ead6479b561d88d3049823ccce61acbdb079336d0 source=4b7942836f5d809de264179926543417401fdc06 brief=docs/streams/desktools-v2/brief-60-bound-component-activation-discovery-and-reuse-validated-manifest-snapshots.md model=claude-opus-5-5 tier=strong

Observed result per row:
- Row 1: pass exit=0 sandbox=container-netns, output sha256:5db2c8e3b956. The command ends in grep -F for the named PASS line, so exit 0 means the line for TestActivationSnapshotMatchesFreshDiscovery was present.
- Row 2: pass exit=0 sandbox=container-netns, output sha256:4c7e121da6a7. Exit 0 of the trailing grep means the named PASS line for TestActivationSnapshotIsNotAuthority was present.
- Row 3: pass exit=0 sandbox=container-netns, output sha256:a62143b2c17b. Exit 0 of the trailing grep means the named PASS line for TestActivationSnapshotCorruptionAndBounds was present.
- Row 4: pass exit=0 sandbox=container-netns, output sha256:8fd944c5ba6d. Exit 0 of the trailing grep means the named PASS line for TestCompiledStartupDiscoveryWorkload was present.
- Row 5: pass exit=0, output sha256:e86a30b1c98c. 9 corroborated, 0 disproved, and 2 out-of-scope entries left to review (reviewed above).

Attempts: one attempt in this dispatch, 2026-11-13T03:05:10Z to 2026-11-13T03:06:59Z, all 5 rows, credited.

Risk-bearing values. The enumeration covers the delivery diff (activationindex.go, activation.go and the delivered deskkit test files) and the brief's Deliverables; the activation sources are unchanged since source a3741ab45718, and the lines below were re-read at this source:
- manifestRevision = "activation-discovery/1" @ tools/desk/internal/deskkit/activationindex.go:17
- manifestLimit = 1 << 20 @ tools/desk/internal/deskkit/activationindex.go:18
- the one-slot bound, a single slot *manifestSnapshot field @ tools/desk/internal/deskkit/activationindex.go:127
- test build limit 60*time.Second @ tools/desk/internal/deskkit/activationstartup_test.go:67 and test run limit 10*time.Second @ tools/desk/internal/deskkit/activationstartup_test.go:85
- fixture tree sizes []int{4, 256} @ tools/desk/internal/deskkit/activationstartup_test.go:110 and tools/desk/internal/deskkit/activationbench_test.go:16

All are reversible, and the item is marked irreversible: no. Ranked by what breaks if wrong: manifestLimit, then manifestRevision, then the slot count; the test limits and fixture sizes are test-only knobs and rank last.

RISK-VALUE: DERIVED — manifestLimit = 1 << 20 @ tools/desk/internal/deskkit/activationindex.go:18 — the brief's declared fallback fixes "one slot and 1 MiB source/payload limits", and 1 << 20 bytes is exactly 1 MiB. It is applied at lines 72, 89, 97, 139 and 167, and every over-limit path falls back to fresh reference discovery, so the value bounds memory to one 1 MiB slot and cannot change an activation result.
RISK-VALUE: DERIVED — manifestRevision = "activation-discovery/1" @ tools/desk/internal/deskkit/activationindex.go:17 — the derivation-revision tag the snapshot contract requires. It is hashed into every source digest (line 65) and compared on decode (line 182), so a mismatch falls back to fresh discovery; the slot is process-local, so no snapshot carries across binaries.

**VERIFY: PASS** — 5 of 5 rows pass with admitted witnesses at merged source 4b7942836f5d. Rows 1-4 passed network-off inside a closed admission bracket (verdict=match), and row 5 passed on the host as written. No row is risk-bearing, so no fail-first witness is required. The gate is model, and all risk answers are no.

### Re-verification, 2026-11-19, at merged source 44a02f3dc7ab850eec2143981f060769ca9b492c

Verification-Table: delivery=74f50d985cc1224c252a348c65d3639fe2a08aa2 base=08d807836774857e8b735e1e4ef0563f6d553d01 original=08d807836774857e8b735e1e4ef0563f6d553d01

Independent verifier pass (claude-opus-5-5, strong tier, not the implementer) at merged main 44a02f3dc7ab850eec2143981f060769ca9b492c under desk tools v1.0.88. Admission (deskdispatch --check-verifier) returned exit 0 before any row ran; the attestation it bound (medici-finance/assay#7184) is named on both witnesses below. Re-derived on the home at this source: the delivery is still merge 74f50d985cc1224c252a348c65d3639fe2a08aa2 (#3811), on HEAD's first-parent chain; its parents 8121208a6a4f and f23d5828a7f2 have the single merge base 08d807836774. The Verify section at that base, at the first parent, at the delivery and at this source hashes identically, so the marker above names the merge base as both base and original. deskpathguard rederive reported 5 rows, 0 author-added. Between the previous pass's source 4b7942836f5d and this source no activation source or test under tools/desk/internal/deskkit/ (activation*, rosterfixture_test.go, testdata/activation_mutations.py) changed, nor tools/desk/go.sum; tools/desk/go.mod gained a toolchain go1.27.4 line and a workspace module requirement with its replace. Host: darwin/arm64, statusgen v1.0.88, git 2.56.1, KUBECONFIG=/dev/null, no GitHub access variable in the run environment.

Fail-first: no row is risk-bearing. The brief-wide risk block answers no to all four questions, and no Verify row carries a risk-bearing, live, mutating or end-to-end tag, so no fail-first witness is required and none was taken.

Row 5 is a host row (check, not check:ci). It ran first, on the unedited home, with statusgen verifyrun --rows 5, which wrote the table and attestation line below. Its output read "consumers corroboration — base 8121208a6a4fb011ed1b0e7a00bd983a5aa4feeb..74f50d985cc1224c252a348c65d3639fe2a08aa2 (immutable delivered snapshot)" and "summary: 9 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing". A separate hand capture of the same command on the unedited home exited 0 and hashed to the same sha256:e86a30b1c98c prefix. The two unchecked entries are the out-of-scope claims for tools/desk/cmd/ and statusgen/. Review: the delivery diff 8121208a6a4f..74f50d985cc1 touches 13 paths and none is under either directory, so both claims hold as stated. An earlier row 5 run in this dispatch was discarded: it ran while the home carried this run's uncommitted Evidence heading, so statusgen judged the working-tree diff instead of the delivered snapshot (0 corroborated, 11 unchecked, non-accepting); its witness was removed from the home and the row re-run on the unedited home.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 5 | `statusgen --root . --consumers --brief desktools-v2/60` | pass exit=0 | sha256:e86a30b1c98c | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#7184 run=b2baa917033dcd06ac1187f4d8f271a2f1f263aca99ddcc85fb0d24dd48c4331 source=44a02f3dc7ab850eec2143981f060769ca9b492c brief=docs/streams/desktools-v2/brief-60-bound-component-activation-discovery-and-reuse-validated-manifest-snapshots.md model=claude-opus-5-5 tier=strong

Rows 1-4 are check:ci rows. This host has no unshare network sandbox, so they ran after row 5 in the container admission bracket, selected with --rows 1,2,3,4: host open, container run, host close, with no edit to the home between the steps. The open step used --module-cache with a new empty directory outside the home; it downloaded the 14 listed module roots against their go.sum and recorded Module-Cache sha256:7f8fa9800956. The container ran the release-pinned runner image ghcr.io/medici-finance/verify-runner:v1.0.88@sha256:dd758003b77fc718ec5b9b3e3a34529a422eb87316a605207bdad2560ca169bc; the v1.0.88 release's verify-runner-image.txt names that exact reference and its sha256 (4444de035a57) matches the release checksums. Inside it reported go1.27.4 linux/arm64, git 2.56.1 and statusgen v1.0.88, and it was started with the flags the open step printed: --network none, --read-only, the module cache mounted read-only, GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly. The home and its git directory were mounted read-only, the receipt read-only, and the Go build cache, HOME and TMPDIR lived on a tmpfs.

The container step admitted the home (its tree digest equalled the one recorded at the open step) and all four rows passed. The close step appended the Admission-Bracket line. statusgen verifyrun --bracket-digest on the witness then reported verdict=match with span-lines=tree-digest:1,container-image:1,attestation:1. The block below is that file's bytes, unchanged.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotMatchesFreshDiscovery$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotMatchesFreshDiscovery ' "$out")` | pass exit=0 sandbox=container-netns | sha256:2e73709737b8 | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotIsNotAuthority$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotIsNotAuthority ' "$out")` | pass exit=0 sandbox=container-netns | sha256:4c7e121da6a7 | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotCorruptionAndBounds$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotCorruptionAndBounds ' "$out")` | pass exit=0 sandbox=container-netns | sha256:85fda837fc1d | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestCompiledStartupDiscoveryWorkload$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestCompiledStartupDiscoveryWorkload ' "$out")` | pass exit=0 sandbox=container-netns | sha256:6322e3a720f0 | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:8d93400cee830c70ba3a5266f21fea868ad09fed497b7ffc6015256eecfa1854
Container-Image: sha256:dd758003b77fc718ec5b9b3e3a34529a422eb87316a605207bdad2560ca169bc
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7184 run=b2baa917033dcd06ac1187f4d8f271a2f1f263aca99ddcc85fb0d24dd48c4331 source=44a02f3dc7ab850eec2143981f060769ca9b492c brief=docs/streams/desktools-v2/brief-60-bound-component-activation-discovery-and-reuse-validated-manifest-snapshots.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=b2baa917033dcd06ac1187f4d8f271a2f1f263aca99ddcc85fb0d24dd48c4331 source=44a02f3dc7ab850eec2143981f060769ca9b492c tree=sha256:8d93400cee830c70ba3a5266f21fea868ad09fed497b7ffc6015256eecfa1854 witness=sha256:6f3083ad939a8d451ee1b0c5f0e98af4ccb45fa121c31f8ed94d0540d67fcc02 opened=2026-11-19T06:58:40Z closed=2026-11-19T07:00:12Z before=receipt after=check-verifier

Observed result per row:
- Row 1: pass exit=0 sandbox=container-netns, output sha256:2e73709737b8. The command ends in grep -F for the named PASS line, so exit 0 means the line for TestActivationSnapshotMatchesFreshDiscovery was present.
- Row 2: pass exit=0 sandbox=container-netns, output sha256:4c7e121da6a7. Exit 0 of the trailing grep means the named PASS line for TestActivationSnapshotIsNotAuthority was present.
- Row 3: pass exit=0 sandbox=container-netns, output sha256:85fda837fc1d. Exit 0 of the trailing grep means the named PASS line for TestActivationSnapshotCorruptionAndBounds was present.
- Row 4: pass exit=0 sandbox=container-netns, output sha256:6322e3a720f0. Exit 0 of the trailing grep means the named PASS line for TestCompiledStartupDiscoveryWorkload was present.
- Row 5: pass exit=0, output sha256:e86a30b1c98c. 9 corroborated, 0 disproved, and 2 out-of-scope entries left to review (reviewed above).

Attempts, in order: (1) 2026-11-19T06:56:20Z to 06:56:26Z, row 5 on the host, discarded as superseded (the home carried an uncommitted Evidence edit, so the output was non-accepting); (2) 06:57:41Z to 06:57:56Z, row 5 on the host, uncredited (credit unchecked); (3) 06:58:14Z to 07:00:12Z, rows 1-4 in the container bracket, credited.

Risk-bearing values. The enumeration covers the delivery diff (activationindex.go, activation.go and the delivered deskkit test files) and the brief's Deliverables; the activation sources are unchanged since source 4b7942836f5d, and the lines below were re-read at this source:
- manifestRevision = "activation-discovery/1" @ tools/desk/internal/deskkit/activationindex.go:17
- manifestLimit = 1 << 20 @ tools/desk/internal/deskkit/activationindex.go:18
- the one-slot bound, a single slot *manifestSnapshot field @ tools/desk/internal/deskkit/activationindex.go:127
- test build limit 60*time.Second @ tools/desk/internal/deskkit/activationstartup_test.go:67 and test run limit 10*time.Second @ tools/desk/internal/deskkit/activationstartup_test.go:85
- fixture tree sizes []int{4, 256} @ tools/desk/internal/deskkit/activationstartup_test.go:110 and tools/desk/internal/deskkit/activationbench_test.go:16

All are reversible, and the item is marked irreversible: no. Ranked by what breaks if wrong: manifestLimit, then manifestRevision, then the slot count; the test limits and fixture sizes are test-only knobs and rank last.

RISK-VALUE: DERIVED — manifestLimit = 1 << 20 @ tools/desk/internal/deskkit/activationindex.go:18 — the brief's declared fallback fixes "one slot and 1 MiB source/payload limits", and 1 << 20 bytes is exactly 1 MiB. It is applied at lines 72, 89, 97, 139 and 167, and every over-limit path falls back to fresh reference discovery, so the value bounds memory to one 1 MiB slot and cannot change an activation result.
RISK-VALUE: DERIVED — manifestRevision = "activation-discovery/1" @ tools/desk/internal/deskkit/activationindex.go:17 — the derivation-revision tag the snapshot contract requires. It is hashed into every source digest (line 65) and compared on decode (line 182), so a mismatch falls back to fresh discovery; the slot is process-local, so no snapshot carries across binaries.

Row 5 disclosure: row 5 exits 0 on the host as written, but its consumers command pins no `--delivery` and no first-parent `--base`. `deskevidence --outcome-record` refuses to close the brief on it ("consumer command has no explicit --base (the default becomes HEAD on merged main)"): an unpinned post-merge consumers row cannot be the basis of a new closure. That is the open check-definition class medici-finance/assay#1927. Row 5 is therefore recorded as deferred, with no acceptance credit.

**VERIFY: BLOCKED** — 4 of 5 rows pass with admitted witnesses at merged source 44a02f3dc7ab. Rows 1-4 passed network-off inside a closed admission bracket (verdict=match, credit=credited). Row 5 (consumers, unpinned) → deferred, check-definition (medici-finance/assay#1927). No obligation was observed to fail. No row is risk-bearing, so no fail-first witness is required. The gate is model, and all risk answers are no.

### Re-verification, 2026-11-25, at merged source 77ff0f2222a28df926c38ad30fea4a368173712e

Verification-Table: delivery=74f50d985cc1224c252a348c65d3639fe2a08aa2 base=08d807836774857e8b735e1e4ef0563f6d553d01 original=08d807836774857e8b735e1e4ef0563f6d553d01

Independent verifier pass (claude-opus-5-5, strong tier, not the implementer) at merged main 77ff0f2222a28df926c38ad30fea4a368173712e under desk tools v1.0.94. Admission (deskdispatch --check-verifier) returned exit 0 before any row ran; the attestation it bound (medici-finance/assay#7702) is named on both witnesses below. Re-derived on the home at this source: the delivery is still merge 74f50d985cc1224c252a348c65d3639fe2a08aa2 (#3811), on HEAD's first-parent chain; its parents 8121208a6a4f and f23d5828a7f2 have the single merge base 08d807836774. The Verify section at that base, at the first parent, at the delivery and at this source hashes identically, so the marker above names the merge base as both base and original. deskpathguard rederive reported 5 rows, 0 author-added. Between the previous pass's source 44a02f3dc7ab and this source, no activation source under tools/desk/internal/deskkit/ (activation.go, activationindex.go) and neither tools/desk/go.mod nor go.sum changed. Two test files changed: commits 0b0c0e030ca5 and a4ad67bca430 moved the compiled-fixture Go build environment in activationstartup_test.go into a shared offlineFixtureGo helper in rosterfixture_test.go, with the same GOWORK, GOPROXY, GOENV, GOTOOLCHAIN, cache and passthrough variables as before. Host: darwin/arm64, statusgen v1.0.94, git 2.56.1, KUBECONFIG=/dev/null, no GitHub access variable in the run environment.

Fail-first: no row is risk-bearing. The brief-wide risk block answers no to all four questions, and no Verify row carries a risk-bearing, live, mutating or end-to-end tag, so no fail-first witness is required and none was taken.

Row 5 is a host row (check, not check:ci). It ran first, on the unedited home, with statusgen verifyrun --rows 5 --dry-run, which printed the table and attestation line below (reproduced unchanged; nothing was written to the home). Its output read "consumers corroboration — base 8121208a6a4fb011ed1b0e7a00bd983a5aa4feeb..74f50d985cc1224c252a348c65d3639fe2a08aa2 (immutable delivered snapshot)" and "summary: 9 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing". A separate hand capture of the same command on the unedited home exited 0 and hashed to the same sha256:a7eb856982b7 prefix. The output prefix differs from earlier passes because this statusgen also prints a PRODUCER-DELIVERY could-not-check notice ahead of the corroboration list. The two unchecked entries are the out-of-scope claims for tools/desk/cmd/ and statusgen/. Review: the delivery diff 8121208a6a4f..74f50d985cc1 touches 13 paths and none is under either directory, so both claims hold as stated.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 5 | `statusgen --root . --consumers --brief desktools-v2/60` | pass exit=0 | sha256:a7eb856982b7 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#7702 run=90c932beebb1276c9ef0d1b9772293a4169f516e79558de1f96c65442adf1890 source=77ff0f2222a28df926c38ad30fea4a368173712e brief=docs/streams/desktools-v2/brief-60-bound-component-activation-discovery-and-reuse-validated-manifest-snapshots.md model=claude-opus-5-5 tier=strong

Rows 1-4 are check:ci rows. This host has no unshare network sandbox, so they ran after row 5 in the container admission bracket, selected with --rows 1,2,3,4: host open, container run, host close, with no edit to the home between the steps. The open step used --module-cache with a new empty directory outside the home; it downloaded the 14 listed module roots against their go.sum and recorded Module-Cache sha256:7f8fa9800956. The container ran the release-pinned runner image by digest only, ghcr.io/medici-finance/verify-runner@sha256:79e23ec185b1d5afe40cd92a25d9f7b18fd824f5678bf6c945443753ee6f509a, with no platform override; the v1.0.94 release's verify-runner-image.txt names that exact digest and its sha256 (b84a53134653) matches the release checksums. A version probe in the same image (network-off, home not mounted, not a witness) reported statusgen v1.0.94, git 2.56.1 and go1.27.4 linux/arm64. The container was started with the flags the open step printed: --network none, --read-only, the module cache mounted read-only, GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly. The home and its git directory were mounted read-only, the receipt read-only, and the Go build cache, HOME and TMPDIR lived on a tmpfs.

The container step admitted the home (its tree digest equalled the one recorded at the open step) and all four rows passed. The close step appended the Admission-Bracket line. statusgen verifyrun --bracket-digest on the witness then reported verdict=match with span-lines=tree-digest:1,container-image:1,attestation:1. The block below is that file's bytes, unchanged.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotMatchesFreshDiscovery$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotMatchesFreshDiscovery ' "$out")` | pass exit=0 sandbox=container-netns | sha256:5db2c8e3b956 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotIsNotAuthority$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotIsNotAuthority ' "$out")` | pass exit=0 sandbox=container-netns | sha256:4c7e121da6a7 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotCorruptionAndBounds$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotCorruptionAndBounds ' "$out")` | pass exit=0 sandbox=container-netns | sha256:a24e1f14645b | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestCompiledStartupDiscoveryWorkload$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestCompiledStartupDiscoveryWorkload ' "$out")` | pass exit=0 sandbox=container-netns | sha256:d1c27e886f36 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:9f9dc8e41b551f84bcb466458b62ba7a4d70436974ad0e17cc8ba433bcd1ccc6
Container-Image: sha256:79e23ec185b1d5afe40cd92a25d9f7b18fd824f5678bf6c945443753ee6f509a
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7702 run=90c932beebb1276c9ef0d1b9772293a4169f516e79558de1f96c65442adf1890 source=77ff0f2222a28df926c38ad30fea4a368173712e brief=docs/streams/desktools-v2/brief-60-bound-component-activation-discovery-and-reuse-validated-manifest-snapshots.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=90c932beebb1276c9ef0d1b9772293a4169f516e79558de1f96c65442adf1890 source=77ff0f2222a28df926c38ad30fea4a368173712e tree=sha256:9f9dc8e41b551f84bcb466458b62ba7a4d70436974ad0e17cc8ba433bcd1ccc6 witness=sha256:46afb183a74ccb32a7c2bba37ea50cafacb7297f95cef95d77161241a0b61613 opened=2026-11-25T04:58:37Z closed=2026-11-25T05:00:01Z before=receipt after=check-verifier

Observed result per row:
- Row 1: pass exit=0 sandbox=container-netns, output sha256:5db2c8e3b956. The command ends in grep -F for the named PASS line, so exit 0 means the line for TestActivationSnapshotMatchesFreshDiscovery was present.
- Row 2: pass exit=0 sandbox=container-netns, output sha256:4c7e121da6a7. Exit 0 of the trailing grep means the named PASS line for TestActivationSnapshotIsNotAuthority was present.
- Row 3: pass exit=0 sandbox=container-netns, output sha256:a24e1f14645b. Exit 0 of the trailing grep means the named PASS line for TestActivationSnapshotCorruptionAndBounds was present.
- Row 4: pass exit=0 sandbox=container-netns, output sha256:d1c27e886f36. Exit 0 of the trailing grep means the named PASS line for TestCompiledStartupDiscoveryWorkload was present.
- Row 5: exit 0, output sha256:a7eb856982b7. 9 corroborated, 0 disproved, and 2 out-of-scope entries left to review (reviewed above). Deferred with no acceptance credit; see the row 5 disclosure below.

Attempts, in order: (1) 2026-11-25T04:58:06Z to 04:58:16Z, row 5 on the host, uncredited (credit unchecked); (2) 04:58:25Z to 05:00:01Z, rows 1-4 in the container bracket, credited. Before landing, statusgen verifyrun --bracket-digest --credit could not confirm credit: on the witness file outside a work tree it printed credit=could-not-check, and on this Evidence block in the home it printed credit=not-credited with the reason "an uncommitted line has no author". Both bracket digests printed verdict=match.

Risk-bearing values. The enumeration covers the delivery diff (activationindex.go, activation.go and the delivered deskkit test files) and the brief's Deliverables; the activation sources are unchanged since source 44a02f3dc7ab, and the lines below were re-read at this source (the test-only lines moved with the helper refactor):
- manifestRevision = "activation-discovery/1" @ tools/desk/internal/deskkit/activationindex.go:17
- manifestLimit = 1 << 20 @ tools/desk/internal/deskkit/activationindex.go:18
- the one-slot bound, a single slot *manifestSnapshot field @ tools/desk/internal/deskkit/activationindex.go:127
- test build limit 60*time.Second @ tools/desk/internal/deskkit/activationstartup_test.go:62 and test run limit 10*time.Second @ tools/desk/internal/deskkit/activationstartup_test.go:73
- fixture tree sizes []int{4, 256} @ tools/desk/internal/deskkit/activationstartup_test.go:98 and tools/desk/internal/deskkit/activationbench_test.go:16

All are reversible, and the item is marked irreversible: no. Ranked by what breaks if wrong: manifestLimit, then manifestRevision, then the slot count; the test limits and fixture sizes are test-only knobs and rank last.

RISK-VALUE: DERIVED — manifestLimit = 1 << 20 @ tools/desk/internal/deskkit/activationindex.go:18 — the brief's declared fallback fixes "one slot and 1 MiB source/payload limits", and 1 << 20 bytes is exactly 1 MiB. It is applied at lines 72, 89, 97, 139 and 167, and every over-limit path falls back to fresh reference discovery, so the value bounds memory to one 1 MiB slot and cannot change an activation result.
RISK-VALUE: DERIVED — manifestRevision = "activation-discovery/1" @ tools/desk/internal/deskkit/activationindex.go:17 — the derivation-revision tag the snapshot contract requires. It is hashed into every source digest (line 65) and compared on decode (line 182), so a mismatch falls back to fresh discovery; the slot is process-local, so no snapshot carries across binaries.

Row 5 disclosure: row 5 exits 0 on the host as written, but its consumers command pins no `--delivery` and no first-parent `--base`. At this source the closure audit in statusgen still refuses such a row ("consumer command has no explicit --base (the default becomes HEAD on merged main)"), so an unpinned post-merge consumers row cannot be the basis of a new closure. That is the open check-definition class medici-finance/assay#1927, which already carries this brief's row 5. Row 5 is therefore recorded as deferred, with no acceptance credit.

**VERIFY: BLOCKED** — 4 of 5 rows pass with admitted witnesses at merged source 77ff0f2222a2. Rows 1-4 passed network-off inside a closed admission bracket (verdict=match). Row 5 (consumers, unpinned) → deferred, check-definition (medici-finance/assay#1927). No obligation was observed to fail. No row is risk-bearing, so no fail-first witness is required. The gate is model, and all risk answers are no.

### Re-verification, 2026-12-05, at merged source 9354d68a5d0cb8e26811f9d399d1569fce5c2370

Independent verifier pass (claude-opus-5-5, strong tier, not the implementer) at merged main 9354d68a5d0cb8e26811f9d399d1569fce5c2370 under desk tools v1.0.98. Admission (deskdispatch --check-verifier) returned exit 0 before any row ran; the attestation it bound (medici-finance/assay#8471) is named on both witnesses below. Re-derived on the home at this source: the delivery is still merge 74f50d985cc1 (#3811) on the first-parent chain, with first parent 8121208a6a4f and merge base 08d807836774. The delivery diff names 13 paths, none under tools/desk/cmd/ or statusgen/, so both out-of-scope claims in row 5 still hold. No activation source or test file, and neither go.mod nor go.sum of the desk tools module, changed between source 77ff0f2222a2 and this source.

The Verify table changed after delivery. Commit dd00cdc5b25e (#7786, merged 2026-11-25 as 2e231c5fab) rewrote row 5's Command and its Expect together, pinning the consumers check to the delivery range with explicit delivery and base revisions, and bumped the brief version from 2 to 3. The Verify section at the delivery and at its base hashes the same; the section now on main does not. The brief carries no acceptance-transition marker and a search of this repository found no approved transition for it, so this run records no Verification-Table marker: the closure audit requires the current Verify section to equal the delivered one, and here it does not. Rows 1-4 are unchanged since delivery. Row 5 is held as human-action on medici-finance/assay#7869, which already tracks delivered briefs with post-delivery Verify edits; this brief was added to it.

Fail-first: no row is risk-bearing. The open step took a history pack, and the container ran with --fail-first and delivering commit 74f50d985cc1224c252a348c65d3639fe2a08aa2. It reported that no selected row was risk-bearing and recorded every row not-selected at base. That is unproven at base, not red.

Lint at this source reports 6 problems, all on other briefs (medici-finance/assay#4823). For this brief it prints one NOTICE, risk-files-crossread: the brief answers all four risk questions no while declaring a path under the deskkit security-path trigger. The notice questions the hand-written risk answers, not the gate derivation. A verifier does not rewrite risk answers; the risk-value enumeration below was run fail-safe because of it, and row 2 (the snapshot is never authority) passes.

Row 5 is a host row (check, not check:ci). It ran first, on the unedited home, with statusgen verifyrun --rows 5 --dry-run, which printed the table and attestation line below (reproduced unchanged; nothing was written to the home). A separate capture of the same command exited 0 and printed "consumers corroboration — base 8121208a6a4f..74f50d985cc1 (immutable delivered snapshot)", nine CORROBORATED entries, UNCHECKED for tools/desk/cmd/ and statusgen/ (both out-of-scope, with the reasons the brief states), and "summary: 9 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing". That output matches the amended Expect, but the row cannot be credited until the amendment is approved.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 5 | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && statusgen --root . --consumers --brief desktools-v2/60 --delivery 74f50d985cc1224c252a348c65d3639fe2a08aa2 --base 8121208a6a4fb011ed1b0e7a00bd983a5aa4feeb > "$o" && cat "$o" && grep -Fx -- 'summary: 9 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing' "$o")` | pass exit=0 | sha256:f0d435829db9 | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#8471 run=93590ae8a0a808d461d408171a948f09eace9673ca31b9c79652494be27a78ab source=9354d68a5d0cb8e26811f9d399d1569fce5c2370 brief=docs/streams/desktools-v2/brief-60-bound-component-activation-discovery-and-reuse-validated-manifest-snapshots.md model=claude-opus-5-5 tier=strong

Rows 1-4 are check:ci rows. This host has no unshare network sandbox, so they ran after row 5 in the container admission bracket, selected with --rows 1,2,3,4: host open, container run in the pinned verify-runner image with --network none, host close, with no edit to the home between the steps. The open step used --module-cache with a new empty directory outside the home; it downloaded the 14 listed module roots against their go.sum and recorded the Module-Cache digest below. The container ran with a writable tmpfs scratch mount for the Go build cache (medici-finance/assay#8422).

The container step admitted the home (its tree digest equalled the one recorded at the open step) and all four rows passed. The close step appended the Admission-Bracket line. statusgen verifyrun --bracket-digest on the witness then reported verdict=match with span-lines=tree-digest:1,container-image:1,attestation:1. The block below is that file's bytes, unchanged.

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotMatchesFreshDiscovery$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotMatchesFreshDiscovery ' "$out")` | pass exit=0 sandbox=container-netns | sha256:2e73709737b8 | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 2 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotIsNotAuthority$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotIsNotAuthority ' "$out")` | pass exit=0 sandbox=container-netns | sha256:4c7e121da6a7 | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 3 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotCorruptionAndBounds$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotCorruptionAndBounds ' "$out")` | pass exit=0 sandbox=container-netns | sha256:a62143b2c17b | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 4 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestCompiledStartupDiscoveryWorkload$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestCompiledStartupDiscoveryWorkload ' "$out")` | pass exit=0 sandbox=container-netns | sha256:e0552d4b6a8f | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
Tree-Digest: sha256:3ec1ad2776cbab2990fffeb026c2475f3855e315d525104eaf9d81e85b21858e
Container-Image: sha256:0355cf391177868757f3fbc408ff97e6e52af8329d53b5f0e2efa6c40becd503
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#8471 run=93590ae8a0a808d461d408171a948f09eace9673ca31b9c79652494be27a78ab source=9354d68a5d0cb8e26811f9d399d1569fce5c2370 brief=docs/streams/desktools-v2/brief-60-bound-component-activation-discovery-and-reuse-validated-manifest-snapshots.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=93590ae8a0a808d461d408171a948f09eace9673ca31b9c79652494be27a78ab source=9354d68a5d0cb8e26811f9d399d1569fce5c2370 tree=sha256:3ec1ad2776cbab2990fffeb026c2475f3855e315d525104eaf9d81e85b21858e witness=sha256:65762b42d9ea7107622380fe36e6597b5bf8c02847574e9c96202589721e5d7d opened=2026-12-05T03:36:20Z closed=2026-12-05T03:42:47Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Observed result per row:
- Row 1: pass exit=0 sandbox=container-netns, output sha256:2e73709737b8, base not-selected. The command ends in grep -F for the named PASS line, so exit 0 means the line for TestActivationSnapshotMatchesFreshDiscovery was present.
- Row 2: pass exit=0 sandbox=container-netns, output sha256:4c7e121da6a7, base not-selected. Exit 0 of the trailing grep means the named PASS line for TestActivationSnapshotIsNotAuthority was present.
- Row 3: pass exit=0 sandbox=container-netns, output sha256:a62143b2c17b, base not-selected. Exit 0 of the trailing grep means the named PASS line for TestActivationSnapshotCorruptionAndBounds was present.
- Row 4: pass exit=0 sandbox=container-netns, output sha256:e0552d4b6a8f, base not-selected. Exit 0 of the trailing grep means the named PASS line for TestCompiledStartupDiscoveryWorkload was present.
- Row 5: exit 0 on the host, output sha256:f0d435829db9; the amended Expect line was present. Deferred, human-action (medici-finance/assay#7869): the row's Command and Expect were rewritten on main after delivery with no approved acceptance transition.

Attempts, in order: (1) 2026-12-05T03:35:22Z to 03:35:28Z, row 5 on the host, uncredited (credit unchecked); (2) 03:36:07Z to 03:42:47Z, rows 1-4 in the container bracket, uncredited (credit unchecked). Before landing, statusgen verifyrun --bracket-digest --credit on the witness file outside a work tree printed credit=could-not-check; credit is confirmed only after the desk lands this block.

Risk-bearing values. The enumeration covers the delivery diff (activationindex.go, activation.go and the delivered deskkit test files) and the brief's Deliverables. The activation sources are unchanged since source 77ff0f2222a2, and the lines below were re-read at this source:
- manifestRevision = "activation-discovery/1" @ tools/desk/internal/deskkit/activationindex.go:17
- manifestLimit = 1 << 20 @ tools/desk/internal/deskkit/activationindex.go:18
- the one-slot bound, a single slot *manifestSnapshot field @ tools/desk/internal/deskkit/activationindex.go:127
- test build limit 60*time.Second @ tools/desk/internal/deskkit/activationstartup_test.go:62 and test run limit 10*time.Second @ tools/desk/internal/deskkit/activationstartup_test.go:73
- fixture tree sizes []int{4, 256} @ tools/desk/internal/deskkit/activationstartup_test.go:98 and tools/desk/internal/deskkit/activationbench_test.go:16

All are reversible, and the item is marked irreversible: no. Ranked by what breaks if wrong: manifestLimit, then manifestRevision, then the slot count; the test limits and fixture sizes are test-only knobs and rank last.

RISK-VALUE: DERIVED — manifestLimit = 1 << 20 @ tools/desk/internal/deskkit/activationindex.go:18 — the brief's declared fallback fixes "one slot and 1 MiB source/payload limits", and 1 << 20 bytes is exactly 1 MiB. It is applied at lines 72, 89, 97, 139 and 167, and every over-limit path falls back to fresh reference discovery, so the value bounds memory to one 1 MiB slot and cannot change an activation result.
RISK-VALUE: DERIVED — manifestRevision = "activation-discovery/1" @ tools/desk/internal/deskkit/activationindex.go:17 — the derivation-revision tag the snapshot contract requires. It is hashed into every source digest (line 65) and compared on decode (line 182), so a mismatch falls back to fresh discovery; the slot is process-local, so no snapshot carries across binaries.

Prior credit: the 2026-11-25 run credited rows 1-4 in a closed bracket. This run passes the same four rows, so nothing regresses.

**VERIFY: BLOCKED** — 4 of 5 rows pass with admitted witnesses at merged source 9354d68a5d0c. Rows 1-4 passed network-off inside a closed admission bracket (verdict=match); base not-selected, no row is risk-bearing. Row 5 exits 0 and matches its amended Expect, but its Command and Expect were rewritten on main after delivery (#7786) with no approved acceptance transition → deferred, human-action (medici-finance/assay#7869). No obligation was observed to fail.

### Re-verification, 2026-12-19, at merged source 1fa6514602d127f9acf4dd001a25ab3c4de98765

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotMatchesFreshDiscovery$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotMatchesFreshDiscovery ' "$out")` | pass exit=0 sandbox=container-netns | sha256:5db2c8e3b956 | 2026-12-19 | assay-verifier-app[bot] @ 1fa6514602d1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotIsNotAuthority$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotIsNotAuthority ' "$out")` | pass exit=0 sandbox=container-netns | sha256:4c7e121da6a7 | 2026-12-19 | assay-verifier-app[bot] @ 1fa6514602d1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestActivationSnapshotCorruptionAndBounds$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestActivationSnapshotCorruptionAndBounds ' "$out")` | pass exit=0 sandbox=container-netns | sha256:a24e1f14645b | 2026-12-19 | assay-verifier-app[bot] @ 1fa6514602d1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestCompiledStartupDiscoveryWorkload$' ./internal/deskkit/ > "$out" && grep -F -- '--- PASS: TestCompiledStartupDiscoveryWorkload ' "$out")` | pass exit=0 sandbox=container-netns | sha256:0c4d2f14a850 | 2026-12-19 | assay-verifier-app[bot] @ 1fa6514602d1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:96d3f72ec0316c65a0ce3c7e2bf113d4a6e7c4678b3711ca7a606ef6d1b0ed5e
Container-Image: sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5
Module-Cache: sha256:fa061f93bab3c7bbb108068bea51d4d8e3eb51221990e012a2593ed34fe6c7ff
Verification-Attestation: medici-finance/assay#9352 run=40d06efd01b67eb722e97e8baa6af0a6a6e7bdbe046207ad9fa2767fde71a437 source=1fa6514602d127f9acf4dd001a25ab3c4de98765 brief=docs/streams/desktools-v2/brief-60-bound-component-activation-discovery-and-reuse-validated-manifest-snapshots.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=40d06efd01b67eb722e97e8baa6af0a6a6e7bdbe046207ad9fa2767fde71a437 source=1fa6514602d127f9acf4dd001a25ab3c4de98765 tree=sha256:96d3f72ec0316c65a0ce3c7e2bf113d4a6e7c4678b3711ca7a606ef6d1b0ed5e witness=sha256:a1612d57a9dc4a45d1b2b1cd79166e6321ff8289287e28245dfad9faf23f97ef opened=2026-12-19T05:37:45Z closed=2026-12-19T05:50:20Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Independent verifier pass (claude-opus-5-5, strong tier, not the implementer) at merged main 1fa6514602d127f9acf4dd001a25ab3c4de98765 under desk tools v1.0.104. Admission (deskdispatch --check-verifier) returned exit 0 before any row ran, and the attestation it bound (medici-finance/assay#9352) is named on both witnesses in this entry. Re-derived on the home at this source: the delivery is still merge 74f50d985cc1 (medici-finance/assay#3811), an ancestor of this source, with first parent 8121208a6a4f, second parent f23d5828a7f2 and merge base 08d807836774. The delivery diff names 13 paths, none under tools/desk/cmd/ or statusgen/, so both out-of-scope claims in row 5 still hold as stated. Between source 9354d68a5d0c (the 2026-12-05 run) and this source, no activation source or test file changed. The desk tools module's go.mod and go.sum did change, in the go-git dependency bump ed7b23cb9f, so the module cache for this run was downloaded fresh at the open step. deskpathguard rederive reported 5 rows, 0 author-added.

The Verify table still differs from the delivered one. Commit dd00cdc5b25e (medici-finance/assay#7786, merged 2026-11-25) rewrote row 5's Command and its Expect together and bumped the brief version from 2 to 3. The brief at this source carries no Acceptance-Transition marker. The driver's rulings on medici-finance/assay#7869 decide this class: a post-delivery edit made in one version step needs one v2 approval per brief, batched as each brief comes up for verification (https://github.com/medici-finance/assay/issues/7869#issuecomment-7450466206 and https://github.com/medici-finance/assay/issues/7869#issuecomment-7702857318), and no verifier may credit an unmarked current-table run in the meantime (https://github.com/medici-finance/assay/issues/7869#issuecomment-7703899104). No such approval exists for this brief, so this run records no Verification-Table marker and row 5 stays deferred, human-action, on medici-finance/assay#7869. Rows 1-4 are unchanged since delivery.

Fail-first: all four risk answers are no and no row is risk-bearing, so no base run was required, and none was made.

Rows 1-4 are check:ci rows. This darwin host has no unshare network sandbox, so they ran in the container admission bracket, selected with --rows 1,2,3,4: host open, container run, host close, with no edit to the home between the steps. The open step took a new empty module cache outside the home (17 module roots downloaded against their go.sum; digest on the Module-Cache line above) and a git history copy of the admitted source. The container ran from the pinned verify-runner image by digest, with --pull never, --network none and --read-only, every flag the open step printed (module cache and history mounted read-only, GOPROXY=off, GOTOOLCHAIN=local, --user 501:20), the home mounted read-only, and a writable tmpfs for /tmp with HOME and GOCACHE under it. The container step admitted the home (its tree digest equalled the one recorded at the open step) and all four rows passed. The close step appended the Admission-Bracket line, and statusgen verifyrun --bracket-digest on the witness then reported verdict=match with span-lines=tree-digest:1,container-image:1,attestation:1. The block at the top of this entry is that file's bytes, unchanged.

Row 5 is a host row (check, not check:ci). It ran after the bracket closed, on the unedited home, in a shell with the declared verifier Git environment, using statusgen verifyrun --rows 5 --dry-run. That printed the table and attestation line below, reproduced unchanged; nothing was written to the home. A separate capture of the same command exited 0 and printed "consumers corroboration — base 8121208a6a4f..74f50d985cc1 (immutable delivered snapshot)", nine CORROBORATED entries, UNCHECKED for tools/desk/cmd/ and statusgen/ (both out-of-scope, with the reasons the brief states), and "summary: 9 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing". The capture's sha256 prefix is f0d435829db9, the same as the witness Output cell. That output matches the amended Expect, but the row cannot be credited until the amendment is approved.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 5 | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && statusgen --root . --consumers --brief desktools-v2/60 --delivery 74f50d985cc1224c252a348c65d3639fe2a08aa2 --base 8121208a6a4fb011ed1b0e7a00bd983a5aa4feeb > "$o" && cat "$o" && grep -Fx -- 'summary: 9 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing' "$o")` | pass exit=0 | sha256:f0d435829db9 | 2026-12-19 | assay-verifier-app[bot] @ 1fa6514602d1 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#9352 run=40d06efd01b67eb722e97e8baa6af0a6a6e7bdbe046207ad9fa2767fde71a437 source=1fa6514602d127f9acf4dd001a25ab3c4de98765 brief=docs/streams/desktools-v2/brief-60-bound-component-activation-discovery-and-reuse-validated-manifest-snapshots.md model=claude-opus-5-5 tier=strong

Observed result per row:
- Row 1: pass exit=0 sandbox=container-netns, output sha256:5db2c8e3b956. The command ends in grep -F for the named PASS line, so exit 0 means the line for TestActivationSnapshotMatchesFreshDiscovery was present.
- Row 2: pass exit=0 sandbox=container-netns, output sha256:4c7e121da6a7. Exit 0 of the trailing grep means the named PASS line for TestActivationSnapshotIsNotAuthority was present.
- Row 3: pass exit=0 sandbox=container-netns, output sha256:a24e1f14645b. Exit 0 of the trailing grep means the named PASS line for TestActivationSnapshotCorruptionAndBounds was present.
- Row 4: pass exit=0 sandbox=container-netns, output sha256:0c4d2f14a850. Exit 0 of the trailing grep means the named PASS line for TestCompiledStartupDiscoveryWorkload was present.
- Row 5: pass exit=0 on the host, output sha256:f0d435829db9; the amended Expect line was present. Deferred, human-action (medici-finance/assay#7869): the row's Command and Expect were rewritten on main after delivery with no approved acceptance transition.

Attempts, in order: (1) 2026-12-19T05:46:18Z to 05:50:20Z, rows 1-4 in the container bracket (opened 05:37:45Z), uncredited (credit unchecked); (2) 05:50:24Z to 05:50:28Z, row 5 on the host, uncredited (credit unchecked). Before landing, statusgen verifyrun --bracket-digest --credit on the witness file outside a work tree printed credit=could-not-check; credit is confirmed only after the desk lands this block.

Risk-bearing values. The enumeration covers the delivery diff (activationindex.go, activation.go and the delivered deskkit test files) and the brief's Deliverables. The activation sources are unchanged since source 9354d68a5d0c, and the lines below were re-read at this source:
- manifestRevision = "activation-discovery/1" @ tools/desk/internal/deskkit/activationindex.go:17
- manifestLimit = 1 << 20 @ tools/desk/internal/deskkit/activationindex.go:18
- the one-slot bound, a single slot *manifestSnapshot field @ tools/desk/internal/deskkit/activationindex.go:127
- test build limit 60*time.Second @ tools/desk/internal/deskkit/activationstartup_test.go:62 and test run limit 10*time.Second @ tools/desk/internal/deskkit/activationstartup_test.go:73
- fixture tree sizes []int{4, 256} @ tools/desk/internal/deskkit/activationstartup_test.go:98 and tools/desk/internal/deskkit/activationbench_test.go:16

All are reversible, and the item is marked irreversible: no. Ranked by what breaks if wrong: manifestLimit, then manifestRevision, then the slot count; the test limits and fixture sizes are test-only knobs and rank last.

RISK-VALUE: DERIVED — manifestLimit = 1 << 20 @ tools/desk/internal/deskkit/activationindex.go:18 — the brief's declared fallback fixes "one slot and 1 MiB source/payload limits", and 1 << 20 bytes is exactly 1 MiB. It is applied at lines 72, 89, 97, 139 and 167, and every over-limit path falls back to fresh reference discovery, so the value bounds memory to one 1 MiB slot and cannot change an activation result.
RISK-VALUE: DERIVED — manifestRevision = "activation-discovery/1" @ tools/desk/internal/deskkit/activationindex.go:17 — the derivation-revision tag the snapshot contract requires. It is hashed into every source digest (line 65) and compared on decode (line 182), so a mismatch falls back to fresh discovery; the slot is process-local, so no snapshot carries across binaries.

Prior credit: the 2026-12-05 run passed rows 1-4 in a closed bracket. This run passes the same four rows at a later source, so nothing regresses.

**VERIFY: BLOCKED** — 4 of 5 rows pass with admitted witnesses at merged source 1fa6514602d1. Rows 1-4 passed network-off inside a closed admission bracket (verdict=match); no row is risk-bearing. Row 5 exits 0 and matches its amended Expect, but its Command and Expect were rewritten on main after delivery (medici-finance/assay#7786) with no approved acceptance transition → deferred, human-action (medici-finance/assay#7869). No obligation was observed to fail.

## Review

Gate: model; all risk answers are no. Reject false-zero, stale-hit, silently changed legacy semantics or unmeasured savings claims.
