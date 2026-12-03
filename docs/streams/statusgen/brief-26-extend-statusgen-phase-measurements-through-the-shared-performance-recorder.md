---
brief: assay:assay:statusgen:26
title: "Extend statusgen phase measurements through the shared performance recorder"
why: "Statusgen already shares the local recorder but aggregate duration cannot explain discovery, parsing, evaluation, rendering or deskread overhead. Reusing the improved contract makes its costs comparable and identifies safe parse reuse without importing credential or desk internals."
wave: 4
depends: ["desktools-v2/63", "desktools-v2/64"]
unblocks: []
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
outcome: none
version: 5
delivery:
  - {in: "assay#3759", covers: partial, note: "sub-split (a); snapshot reuse, workloads and Verify 2 remain owed"}
id: 34374f41-67cd-492a-9bb3-5d3353cf0559
authored: 2026-10-16 by performance brief authoring
sources:
  - "docs/performance-attribution-spec.md — requested perf-v3 amendment, 2026-10-19 @ 2e02111ed"
  - "assay:assay:desktools-v2:62 — matched desk workload; this brief supplies the statusgen consumer using the same recorder"
  - docs/streams/desktools-v2/README.md — Performance delivery priority, 2026-10-16
  - docs/library-first.md
  - docs/streams/desk-tools/brief-25-token-memo-and-cache-before-install-id.md
  - docs/proposals/non-ci-architecture/22-forge-service-and-source-queries.md
  - freshness-checked 2026-10-16 @ eba941721 (origin/main); installed reference e70f08e4
exec-tier: strong
exec-tier-why: Cross-consumer compatibility, concurrency and unavailable-state behavior require negative-path and flow proofs.
domain: complicated
consumers:
  - "statusgen/perfrecord.go, main.go, load.go, parse.go and forgeread.go: follow-up statusgen/26"
  - "statusgen/go.mod and go.sum: follow-up statusgen/26"
  - "perfrec/: follow-up desktools-v2/61 (one shared recorder implementation)"
  - "tools/desk/cmd/deskperf/: follow-up statusgen/26 (read actual statusgen records)"
  - "tools/desk/cmd/deskread: out-of-scope (existing online credential boundary is retained; child benefits from desktools-v2/58 and /59)"
  - "statusgen/contexthandoff/: out-of-scope (resolver shipped in assay#3839; preserves independent source enumeration; no context index reuse API is added here)"
  - "qualgen/: out-of-scope (documented consumer candidate; no measured hotpath or new wrapper claimed)"
  - "docs/telemetry.md: fixed-here (documents reuse and workload boundaries)"
  - "statusgen/readmemo.go: fixed-here (split existing disk attempts into file and directory counts)"
  - "statusgen/perfsnapshot_test.go: fixed-here (Verify 2 parity and production-owner mutations)"
  - "statusgen/perfworkload_test.go: fixed-here (synthetic fresh-reference workload driver)"
  - "statusgen/bench/: fixed-here (repeatable entrypoint, inventory and measured report)"
  - "statusgen/testdata/perfworkload/: fixed-here (declared synthetic corpus)"
  - "docs/streams/desktools-v2/cli-migration.json: fixed-here (exact owned test route for the workload launcher)"
  - "tools/desk/internal/clicontract/perfworkload_test.go: fixed-here (owner, neighbor, removed-route and shipping controls)"
---

# Brief 26 — Extend statusgen phase measurements through the shared performance recorder

## Context

files:
- `statusgen/perfrecord.go`
- `statusgen/perfrecord_test.go`
- `statusgen/main.go`
- `statusgen/load.go`
- `statusgen/parse.go`
- `statusgen/forgeread.go`
- `statusgen/go.mod`
- `statusgen/go.sum`
- `statusgen/bench/perfworkload.sh` (planned)
- `statusgen/testdata/perfworkload/` (planned)
- `docs/telemetry.md`
- `changelog/statusgen-performance-phases.md` (planned)

facts (source and date in frontmatter):
- At fresh main eba941721, statusgen/perfrecord.go already calls perfrec.New/Append and CPUMillis; every main exit passes exitProcess. Preserve that coverage and its off-by-default local-only contract.
- docs/library-first.md allows only offline/frozen in-process fact readers; statusgen may not import tools/desk, deskkit, authenticated forgeread adapters or a credential provider.
- Existing telemetry.go has separate counts-only network consent. Local phase measurements do not widen that payload, enable an endpoint or add upload.
- Statusgen has distinct lint, regen, gate-scores, next-up and forge-read modes. A new file/consumer outside a previous read set invalidates completeness; HEAD equality alone does not make a dirty working-tree parse immutable.

layering: one canonical library owner; command/config/effect adapters preserve their existing authority.

single-point-of-failure: an incorrectly reused or incompletely observed input could appear current; independent fresh-reference comparisons and direct lower-boundary negative controls below expose it.

design-fit:
  owner: perfrec and existing domain producers
  contract: versioned local performance record
  retires: [incompatible timing boundaries and unclassified measured paths]
  weight: verbs +0; flags +0; no new service, credential holder or online endpoint
  why-add: Reuse the existing semantic owner and retire duplicated work; proposed measurements are local, optional and bounded.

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

Use perf-v3 from /63 and the shared context contract from /64 directly, with statusgen-owned fixed mode/phase rosters and the same
wall/CPU baseline semantics. Observe source discovery, read/parse, evaluation, rendering and
existing deskread child time. Online work remains behind the existing verb with no credentials
in statusgen. Input reuse is limited to an invocation-local explicit snapshot and versioned
parser/evaluator result; no persistent semantic cache or second parser is introduced here.
If a required source is unavailable, preserve the existing incomplete/held result.

## Task

1. Adopt the perf-v3 shared recorder API and explicitly selected profile at the current exitProcess boundary, preserving all exits, opt-out behavior and legacy mode mapping. Account for package-init versus Go-entrypoint timing explicitly; do not change historical perf-v1 semantics.
2. Add phases through existing owners for discovery/load, parse, eligibility/coverage evaluation and rendering. Observe actual deskread child starts/elapsed time without opening a forge client in statusgen; the child owns provider/credential counters. Do not sum child and parent inclusive time as elapsed savings.
3. Inventory repeated reads/parses within one invocation in lint, regen, gate-scores and next-up. Reuse the same validated source snapshot/results where those owners already support it; keep the parser/evaluation implementations canonical. A changed membership or file revision between declared snapshots must trigger fresh input, never a stale empty result. Report no-op reuse when the reference workload shows none.
4. Add credential-free synthetic small/large stream workloads for all four offline modes plus a fake deskread process. Record cold/warm p50/p95, CPU, file reads/parses and child counts with sample and source revisions. Compare output/exit/coverage byte-for-byte against the fresh reference evaluator; numerical targets require a declared workload.
5. Prove statusgen keeps zero imports of tools/desk/custody, no new network endpoint and no telemetry files when off. Document how deskperf reads statusgen records and how future context resolver 20 consumes explicit immutable snapshots without weakening independent membership enumeration. Keep module resolution working with GOWORK=off.

## Verify

Named tests are planned deliverables. Each command requires its exact PASS line; a missing
selector is failure. Negative controls must exercise the production owner with the stated
break planted, not a duplicate checker.

| # | Class | Command | Expect |
|---|---|---|---|
| 1 | check:ci +flow +mutation +dereference | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestSharedPhaseRecorderFlow$' ./... > "$out" && grep -F -- '--- PASS: TestSharedPhaseRecorderFlow ' "$out")` | exit 0; named PASS; compiled offline lint/regen/gate-scores/next-up and fake deskread retain output/exit, produce correct shared records and deskperf can read them; copied writer fails parity |
| 2 | check:ci +flow +mutation | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestInvocationSnapshotReuseParity$' ./... > "$out" && grep -F -- '--- PASS: TestInvocationSnapshotReuseParity ' "$out")` | exit 0; named PASS; same snapshot shares parsing, while new/deleted/untracked consumers and changed contents match fresh reference results; HEAD-only or prior-readset reuse fails |
| 3 | check:ci +flow +mutation | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestPerformanceKeepsCredentialBoundary$' ./... > "$out" && grep -F -- '--- PASS: TestPerformanceKeepsCredentialBoundary ' "$out")` | exit 0; named PASS; dependency closure contains no desk/custody/authenticated adapter imports, off creates no files and fake deskread stays the sole online route; planted direct credential getter fails |
| 4 | check +dereference | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && statusgen --root . --consumers --brief statusgen/26 --delivery 5a4a3edda5c801b72e4e40bd17d68bfc6f946550 --base 4264d1027198b8f257a95e1630f07cac358fcd6f > "$o" && cat "$o" && grep -Fx -- 'summary: 10 corroborated, 0 disproved, 5 unchecked, 0 brief(s) claiming nothing' "$o")` | Exit 0 and exactly 10 corroborated, 0 disproved, 5 unchecked. The module pin and deskperf self-routes were not changed by this delivery. They and the other three unchecked routes remain separate review obligations. |

## Pre-mortem and detection

- Row 1: compiled offline lint/regen/gate-scores/next-up and fake deskread retain output/exit, produce correct shared records and deskperf can read them; copied writer fails parity.
- Row 2: same snapshot shares parsing, while new/deleted/untracked consumers and changed contents match fresh reference results; HEAD-only or prior-readset reuse fails.
- Row 3: dependency closure contains no desk/custody/authenticated adapter imports, off creates no files and fake deskread stays the sole online route; planted direct credential getter fails.

Scope sufficiency and workload representativeness remain review judgments; publish the
measured environment and limitations. No fixture success is a live permission or fleet speed claim.

## Perf-v3 delivery amendment — 19 October 2026

Consume the [perf-v3 contract](../../performance-attribution-spec.md) directly from perfrec; do not import desk internals or authenticated
adapters. Bind the shared --perf-* / explicit env sources through statusgen's real parser;
keep help/version offline, prior opt-in/schema defaults and no-profile behavior. Current
phase/snapshot work stays in scope. A statusgen invocation has fresh identity, receives
work/session/agent/desk and assigned role through the selected workflow profile, and supplies
its invocation as the deskread child's parent. The child reports its own forge attempts,
timing and points; missing child instrumentation is a coverage gap, never parent zero-cost.

Extend TestSharedPhaseRecorderFlow (row 1) with two qualified work references, override/clear,
child causal links and mixed v1/v2/v3 records. Extend TestPerformanceKeepsCredentialBoundary
(row 3) to prove inherited workflow fields cannot appear in tool profile and malformed optional
context cannot change normal output/exit. Old privacy defaults remain binding outside v3.

## Evidence

<!-- Independent verifier records actual subject revision, environment, command, exit, named result and date. No implementation is claimed by this authoring change. -->
Post-merge verification of statusgen/26 at merged main 7b0fa99b57c3866c6d12d1cb2cebe0247e12ff09 by a non-implementer verifier: runner assay-verifier-app[bot], model claude-opus-5-5, strong tier, admitted by pre-work attestation medici-finance/assay#4925. Deliveries checked: PR #3759 (merge 44829891e8f7) and its follow-up PR #4541 (merge 5a4a3edda5c8). Installed statusgen v1.0.66 throughout; no locally built binary.

Rows 1-3 (check:ci) ran network-off inside the closed admission bracket: host open-bracket, then statusgen verifyrun --sandbox=container-netns in the v1.0.66 verify-runner image (digest on the Container-Image line) started with --network none, read-only source mounts and no forge credential, then host close-bracket. statusgen verifyrun --bracket-digest on the closed witness reported verdict=match. The closed witness bytes follow unedited.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestSharedPhaseRecorderFlow$' ./... > "$out" && grep -F -- '--- PASS: TestSharedPhaseRecorderFlow ' "$out")` | pass exit=0 sandbox=container-netns | sha256:b9cf22a002bb | 2026-10-30 | assay-verifier-app[bot] @ 7b0fa99b57c3 (on-behalf-of human:ian) (forge-identity) |
| 2 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestInvocationSnapshotReuseParity$' ./... > "$out" && grep -F -- '--- PASS: TestInvocationSnapshotReuseParity ' "$out")` | pass exit=0 sandbox=container-netns | sha256:0058b1f42b83 | 2026-10-30 | assay-verifier-app[bot] @ 7b0fa99b57c3 (on-behalf-of human:ian) (forge-identity) |
| 3 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestPerformanceKeepsCredentialBoundary$' ./... > "$out" && grep -F -- '--- PASS: TestPerformanceKeepsCredentialBoundary ' "$out")` | pass exit=0 sandbox=container-netns | sha256:b93ca06372ef | 2026-10-30 | assay-verifier-app[bot] @ 7b0fa99b57c3 (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:8a4ed420c7b398b85b7db0f4180194627b6e1f6af13556ea76863e4d1edf28e8
Container-Image: sha256:29494cbeca300a29295a2eeed7398500675cb63c7911d660a08c899e8584d175
Verification-Attestation: medici-finance/assay#4925 run=455cd3e05088a0908863bb859d8ddc1d5b90d4096b10483e39493602cd3e58dc source=7b0fa99b57c3866c6d12d1cb2cebe0247e12ff09 brief=docs/streams/statusgen/brief-26-extend-statusgen-phase-measurements-through-the-shared-performance-recorder.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=455cd3e05088a0908863bb859d8ddc1d5b90d4096b10483e39493602cd3e58dc source=7b0fa99b57c3866c6d12d1cb2cebe0247e12ff09 tree=sha256:8a4ed420c7b398b85b7db0f4180194627b6e1f6af13556ea76863e4d1edf28e8 witness=sha256:3f90f2fab37387245bb455638c58083e790a6da83d7623f41526f208fc5d5503 opened=2026-10-30T00:40:11Z closed=2026-10-30T00:47:57Z before=receipt after=check-verifier

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 4 | `statusgen --root . --consumers --brief statusgen/26` | fail exit=2 | sha256:a25a511b904d | 2026-10-30 | assay-verifier-app[bot] @ 7b0fa99b57c3 (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#4925 run=455cd3e05088a0908863bb859d8ddc1d5b90d4096b10483e39493602cd3e58dc source=7b0fa99b57c3866c6d12d1cb2cebe0247e12ff09 brief=docs/streams/statusgen/brief-26-extend-statusgen-phase-measurements-through-the-shared-performance-recorder.md model=claude-opus-5-5 tier=strong

Row 4 (check) ran on the host through statusgen verifyrun --rows 4 with no forge token in its environment; the witness above is its own output. The selections are disjoint: rows 1-3 in the container bracket, row 4 on the host.

Row 4 observed result: exit 2, which is statusgen's could-not-check exit for --consumers, not an observed routing failure. Reproduced on a clean tree at the same commit with the base at HEAD, the command prints: "statusgen: --consumers: COULD-NOT-CHECK: assay:assay:statusgen:26 is not in the diff against 7b0fa99b57c3866c6d12d1cb2cebe0247e12ff09, and the brief's delivery could not be derived: the committed Evidence has no Verification-Table marker naming the delivery. No routing claim was corroborated and none was disproved." The installed lint flags the same row: "Verify row 4 [consumer-delivery-range] consumer command has no explicit --base (the default becomes HEAD on merged main); post-merge consumer checks must name --brief and pin both --delivery and its first-parent --base." The row as authored cannot discharge its obligation after merge. This is a check-definition defect of the class tracked in #4560. Needed: a reviewed amendment of row 4 that keeps --brief and the corroboration obligation and pins --delivery plus its first-parent --base, then a fresh verifier dispatch. Next actor: the brief author.

Supplemental host probes. They earn no acceptance credit, discharge no Verify row, and are recorded only to locate the blocker:

- S1, observed 2026-10-30 by assay-verifier-app[bot] on the host: `statusgen --root . --consumers --brief statusgen/26 --delivery 5a4a3edda5c801b72e4e40bd17d68bfc6f946550 --base 4264d1027198b8f257a95e1630f07cac358fcd6f` exited 0 with summary 12 corroborated, 0 disproved; the 3 remaining entries are the brief's declared out-of-scope claims, left to review.
- S2, observed 2026-10-30 by assay-verifier-app[bot] on the host: `statusgen --root . --consumers --brief statusgen/26 --delivery 44829891e8f74b1520b64f4180910d96e17be96a --base 205c8b46a6b467f4693fc1d5e1152cf2690d9ab5` exited 0 with summary 6 corroborated, 0 disproved; 2 out-of-scope entries left to review.

Risk-bearing values. Brief risk metadata is present and every field is no; the item is not irreversible. Enumerated anyway over the literals the delivery introduces in statusgen/perfrecord.go and statusgen/bench/perfworkload.sh. The highest-ranked is the phase roster, because records written under a wrong roster stay wrong for deskperf readers. It is still reversible by an edit and a release. The timeouts and sample count are reversible operational knobs, ranked last, with no derivation needed.

RISK-VALUE: DERIVED — perfV3Phases = {"discover","parse","evaluate","render","write","deskread"} @ statusgen/perfrecord.go:257 — matches the brief's Interface contract (discovery/load, parse, evaluation, rendering, and the deskread child) and the "Phase roster" in docs/telemetry.md line 341 element for element.
RISK-VALUE: DERIVED — perfToolName = "statusgen" @ statusgen/perfrecord.go:51 — the record's tool field, a constant rather than argv[0] (comment at statusgen/perfrecord.go:50), so a renamed or wrapped binary still emits records under the tool name the brief names.
RISK-VALUE: NAMED, NOT DERIVED — deskread probe timeout = 15*time.Second @ statusgen/perfrecord.go:432, cmd.WaitDelay = time.Second @ statusgen/perfrecord.go:436, bench SAMPLES default 20 @ statusgen/bench/perfworkload.sh:13, go test -timeout=240s @ statusgen/bench/perfworkload.sh:16 — reversible operational knobs; ranked last and out of scope for derivation by design.

Accounting: 4 rows total. 3 passed (rows 1, 2, 3). 0 failed obligations. 1 could-not-check (row 4: exit 2, COULD-NOT-CHECK, check-definition, #4560). No could-not-check result is counted as a pass.

**VERIFY: BLOCKED** — rows 1-3 pass in the admitted container bracket; row 4 exit 2 is could-not-check (consumers row lacks a --delivery/--base pin on merged main; check-definition, #4560). No acceptance obligation was observed to fail.

Re-verification of statusgen/26 at merged main 2a3b4be189484335a8592a80d619011d350a74c7 by a non-implementer verifier: runner assay-verifier-app[bot], model claude-opus-5-5, strong tier, admitted by pre-work attestation medici-finance/assay#5099. Installed statusgen v1.0.67 throughout; no locally built binary.

Rows 1-3 (check:ci) ran network-off inside the closed admission bracket: host open-bracket, then statusgen verifyrun --sandbox=container-netns in the v1.0.67 verify-runner image (release reference checked against checksums.txt; digest on the Container-Image line) started with --network none, a read-only source mount and no forge credential, then host close-bracket. statusgen verifyrun --bracket-digest on the closed witness reported verdict=match. The closed witness bytes follow unedited.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestSharedPhaseRecorderFlow$' ./... > "$out" && grep -F -- '--- PASS: TestSharedPhaseRecorderFlow ' "$out")` | pass exit=0 sandbox=container-netns | sha256:5f1dafdba11d | 2026-10-31 | assay-verifier-app[bot] @ 2a3b4be18948 (on-behalf-of human:ian) (forge-identity) |
| 2 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestInvocationSnapshotReuseParity$' ./... > "$out" && grep -F -- '--- PASS: TestInvocationSnapshotReuseParity ' "$out")` | pass exit=0 sandbox=container-netns | sha256:e6c07eafcb3f | 2026-10-31 | assay-verifier-app[bot] @ 2a3b4be18948 (on-behalf-of human:ian) (forge-identity) |
| 3 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestPerformanceKeepsCredentialBoundary$' ./... > "$out" && grep -F -- '--- PASS: TestPerformanceKeepsCredentialBoundary ' "$out")` | pass exit=0 sandbox=container-netns | sha256:adcd754edba1 | 2026-10-31 | assay-verifier-app[bot] @ 2a3b4be18948 (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:c09fa1c5ee2cb408a1192399fb9f6dd4c108843f9a2400453ef776287339bae5
Container-Image: sha256:f073d208c69e1e2f5ce5b680ad536d7a3cef3c80756823b9643cab4f7d1068aa
Verification-Attestation: medici-finance/assay#5099 run=f692700c5286303453331846bd8a695651b6c4f3be520e3f226d57e9cb96856f source=2a3b4be189484335a8592a80d619011d350a74c7 brief=docs/streams/statusgen/brief-26-extend-statusgen-phase-measurements-through-the-shared-performance-recorder.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=f692700c5286303453331846bd8a695651b6c4f3be520e3f226d57e9cb96856f source=2a3b4be189484335a8592a80d619011d350a74c7 tree=sha256:c09fa1c5ee2cb408a1192399fb9f6dd4c108843f9a2400453ef776287339bae5 witness=sha256:267ff3b7590d068040c2f3610c86273fac48371f4f82861fdfb1f90b8e497e68 opened=2026-10-31T22:45:38Z closed=2026-10-31T22:51:27Z before=receipt after=check-verifier

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 4 | `statusgen --root . --consumers --brief statusgen/26` | fail exit=2 | sha256:5bd3fafe3496 | 2026-10-31 | assay-verifier-app[bot] @ 2a3b4be18948 (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#5099 run=f692700c5286303453331846bd8a695651b6c4f3be520e3f226d57e9cb96856f source=2a3b4be189484335a8592a80d619011d350a74c7 brief=docs/streams/statusgen/brief-26-extend-statusgen-phase-measurements-through-the-shared-performance-recorder.md model=claude-opus-5-5 tier=strong

Row 4 (check) ran on the host through statusgen verifyrun --rows 4 with no forge token in its environment, on a clean home at the attested source; the witness above is its own output. The selections are disjoint: rows 1-3 in the container bracket, row 4 on the host.

Row 4 observed result: exit 2, which is statusgen's could-not-check exit for --consumers, not an observed routing failure. The command prints: "statusgen: --consumers: COULD-NOT-CHECK: assay:assay:statusgen:26 is not in the diff against 2a3b4be189484335a8592a80d619011d350a74c7, and the brief's delivery could not be derived: the committed Evidence has no Verification-Table marker naming the delivery. No routing claim was corroborated and none was disproved." The installed lint flags the same row: "Verify row 4 [consumer-delivery-range] consumer command has no explicit --base (the default becomes HEAD on merged main); post-merge consumer checks must name --brief and pin both". The row is unchanged since the earlier verification above, so the same check-definition defect stands (class tracked in #4560). Needed: a reviewed amendment of row 4 that keeps --brief and the corroboration obligation and pins --delivery plus its first-parent --base, then a fresh verifier dispatch. Next actor: the brief author.

Discarded attempt, disclosed. An earlier host run of row 4 in this same dispatch reported exit 0, witness sha256:2a66cfa49e5a, and it is discarded with no acceptance credit. It ran with this run's uncommitted Evidence edit in the home, which put the brief itself in the working-tree diff. A plain re-run in that dirty state printed "summary: 0 corroborated, 0 disproved, 15 unchecked", so the zero exit corroborated nothing and did not meet the row's Expect. The home was restored to the attested source and row 4 re-run clean, giving the witness above. The defect this exposes: an Evidence edit alone can turn this row's exit 2 into exit 0 with nothing corroborated, so any witness of this row taken after the Evidence edit reads as a pass. Rows 1-3 ran before that edit and the bracket closed before it.

Supplemental host probes. They earn no acceptance credit, discharge no Verify row, and are recorded only to locate the blocker:

- S1, observed 2026-10-31 by assay-verifier-app[bot] on the host, clean home: `statusgen --root . --consumers --brief statusgen/26 --delivery 5a4a3edda5c801b72e4e40bd17d68bfc6f946550 --base 4264d1027198b8f257a95e1630f07cac358fcd6f` exited 0 with summary 12 corroborated, 0 disproved, 3 unchecked.
- S2, observed 2026-10-31 by assay-verifier-app[bot] on the host, clean home: `statusgen --root . --consumers --brief statusgen/26 --delivery 44829891e8f74b1520b64f4180910d96e17be96a --base 205c8b46a6b467f4693fc1d5e1152cf2690d9ab5` exited 0 with summary 6 corroborated, 0 disproved, 2 unchecked.

Risk-bearing values. Brief risk metadata is present and every field is no; the item is not irreversible. Enumerated anyway over the literals the delivery introduces in statusgen/perfrecord.go and statusgen/bench/perfworkload.sh. Those two files have not changed since the earlier verification above. The highest-ranked is the phase roster, because records written under a wrong roster stay wrong for deskperf readers; it is still reversible by an edit and a release. The timeouts and sample count are reversible operational knobs, ranked last, with no derivation needed.

RISK-VALUE: DERIVED — perfV3Phases = {"discover","parse","evaluate","render","write","deskread"} @ statusgen/perfrecord.go:257 — covers the brief's Interface contract (discovery/load, parse, evaluation, rendering, and the deskread child), plus the write phase, and is the roster docs/telemetry.md documents.
RISK-VALUE: DERIVED — perfToolName = "statusgen" @ statusgen/perfrecord.go:51 — the record's tool field, a constant rather than argv[0], so a renamed or wrapped binary still emits records under the tool name the brief names.
RISK-VALUE: NAMED, NOT DERIVED — deskread probe timeout = 15*time.Second @ statusgen/perfrecord.go:432, cmd.WaitDelay = time.Second @ statusgen/perfrecord.go:436, bench SAMPLES default 20 @ statusgen/bench/perfworkload.sh:13, go test -timeout=240s @ statusgen/bench/perfworkload.sh:16 — reversible operational knobs; ranked last and out of scope for derivation by design.

Accounting: 4 rows total. 3 passed (rows 1, 2, 3). 0 failed obligations. 1 could-not-check (row 4: exit 2, COULD-NOT-CHECK, check-definition, #4560). No could-not-check result is counted as a pass.

**VERIFY: BLOCKED** — rows 1-3 pass in the admitted container bracket at 2a3b4be18948; row 4 exit 2 is could-not-check (consumers row lacks a --delivery/--base pin on merged main; check-definition, #4560). No acceptance obligation was observed to fail.
Re-verification of statusgen/26 at merged main 612750a12406f19a96a83e6ea7687d794f772f9f by a non-implementer verifier: runner assay-verifier-app[bot], model claude-opus-5-5, strong tier, admitted by pre-work attestation medici-finance/assay#6042. Installed statusgen v1.0.81 throughout; no locally built binary. Row 4 now carries its pinned --delivery 5a4a3edda5c8 and first-parent --base 4264d1027198 (amended by de939dc59), so the check-definition blocker recorded above no longer applies.

Rows 1-3 (check:ci) ran network-off inside the closed admission bracket: host open-bracket with a fresh module cache, then statusgen verifyrun --sandbox=container-netns in the v1.0.81 verify-runner image (release reference checked against checksums.txt; digest on the Container-Image line; linux/arm64) started with --network none, a read-only root, read-only source and module-cache mounts, GOPROXY=off and no forge credential, then host close-bracket. statusgen verifyrun --bracket-digest on the closed witness reported verdict=match. The closed witness bytes follow unedited.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestSharedPhaseRecorderFlow$' ./... > "$out" && grep -F -- '--- PASS: TestSharedPhaseRecorderFlow ' "$out")` | pass exit=0 sandbox=container-netns | sha256:0cd4eb4d2d19 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestInvocationSnapshotReuseParity$' ./... > "$out" && grep -F -- '--- PASS: TestInvocationSnapshotReuseParity ' "$out")` | pass exit=0 sandbox=container-netns | sha256:790e1c7bc071 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestPerformanceKeepsCredentialBoundary$' ./... > "$out" && grep -F -- '--- PASS: TestPerformanceKeepsCredentialBoundary ' "$out")` | pass exit=0 sandbox=container-netns | sha256:1e7807540db2 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:bbf58e1999a2879bff899fd22c5d41834fbc884451654c5085000f4eedc075b6
Container-Image: sha256:03a2949dfe483f2645e14b85369c1923f1fb4710c7e5ea37a9b915d0073dde59
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6042 run=c6ed2e2a7f86a8b730301f65bf34d0347560b9819a48259c21f5660053bdc023 source=612750a12406f19a96a83e6ea7687d794f772f9f brief=docs/streams/statusgen/brief-26-extend-statusgen-phase-measurements-through-the-shared-performance-recorder.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=c6ed2e2a7f86a8b730301f65bf34d0347560b9819a48259c21f5660053bdc023 source=612750a12406f19a96a83e6ea7687d794f772f9f tree=sha256:bbf58e1999a2879bff899fd22c5d41834fbc884451654c5085000f4eedc075b6 witness=sha256:17f3e25076236f64112bc1fa97f7648b737b7c708c70b0d33ebf7b81b37f9a5d opened=2026-11-10T11:08:48Z closed=2026-11-10T11:11:37Z before=receipt after=check-verifier

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 4 | `(out=$(mktemp) && trap 'rm -f "$out"' 0 && statusgen --root . --consumers --brief statusgen/26 --delivery 5a4a3edda5c801b72e4e40bd17d68bfc6f946550 --base 4264d1027198b8f257a95e1630f07cac358fcd6f > "$out" && grep -F -- 'summary: 12 corroborated, 0 disproved, 3 unchecked,' "$out")` | pass exit=0 | sha256:30d75ac63742 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#6042 run=c6ed2e2a7f86a8b730301f65bf34d0347560b9819a48259c21f5660053bdc023 source=612750a12406f19a96a83e6ea7687d794f772f9f brief=docs/streams/statusgen/brief-26-extend-statusgen-phase-measurements-through-the-shared-performance-recorder.md model=claude-opus-5-5 tier=strong


Row 4 (check) ran on the host through statusgen verifyrun --rows 4 on a clean home at the attested source, after the container bracket closed; the witness above is its own output, copied byte for byte from the tool's append. The selections are disjoint: rows 1-3 in the container bracket, row 4 on the host. Its grep for the exact summary line discriminates: the Evidence-edit false zero recorded above printed 0 corroborated and would not match.

Supplemental host probe. It earns no acceptance credit and discharges no Verify row:

- S1, observed 2026-11-10 by assay-verifier-app[bot] on the host, clean home: the row 4 statusgen command without the grep exited 0 and printed "summary: 12 corroborated, 0 disproved, 3 unchecked, 0 brief(s) claiming nothing". The 3 unchecked entries are the brief's declared out-of-scope claims (tools/desk/cmd/deskread, statusgen/contexthandoff/, qualgen/), left to review as the row's Expect states. 4264d1027198 is the first parent of the delivery merge 5a4a3edda5c8, and the delivery is an ancestor of the verified head.

Negative controls. Read at the verified head, the three named tests exercise the production owners with the stated breaks planted: the copied-writer parity control in TestSharedPhaseRecorderFlow, the head-only (brieffile.go) and prior-readset (readmemo.go) overlay mutants in TestInvocationSnapshotReuseParity, which fail the parent unless each mutant fails, and the planted adapter import plus planted GH_TOKEN getter in TestPerformanceKeepsCredentialBoundary.

Risk-bearing values. Brief risk metadata is present and every field is no; the item is not irreversible. Enumerated over the literals the deliveries introduce in statusgen/perfrecord.go, statusgen/readmemo.go, statusgen/bench/perfworkload.sh and statusgen/testdata/perfworkload/sizes.json. Since the earlier verification, statusgen/perfrecord.go changed only by adding evidenceverdict to the subcommand list (d1c25adcd); the literals below sit at the same lines. readmemo.go adds counters with no literal bound. The highest-ranked is the phase roster, because records written under a wrong roster stay wrong for deskperf readers; it is still reversible by an edit and a release.

RISK-VALUE: DERIVED — perfV3Phases = {"discover","parse","evaluate","render","write","deskread"} @ statusgen/perfrecord.go:257 — covers the brief's Interface contract (discovery/load, parse, evaluation, rendering, and the deskread child), plus the write phase, and matches the phase roster docs/telemetry.md line 345 documents element for element.
RISK-VALUE: DERIVED — perfToolName = "statusgen" @ statusgen/perfrecord.go:51 — the record's tool field, a constant rather than argv[0], so a renamed or wrapped binary still emits records under the tool name the brief names.
RISK-VALUE: NAMED, NOT DERIVED — deskread probe timeout = 15*time.Second @ statusgen/perfrecord.go:432, cmd.WaitDelay = time.Second @ statusgen/perfrecord.go:436, bench SAMPLES default 20 @ statusgen/bench/perfworkload.sh:13, go test -timeout=240s @ statusgen/bench/perfworkload.sh:16, workload sizes small 2x4 and large 12x20 @ statusgen/testdata/perfworkload/sizes.json:1 — reversible operational knobs and fixture sizes; ranked last and out of scope for derivation by design.

Accounting: 4 rows total. 4 passed (rows 1, 2, 3 in the container bracket; row 4 on the host). 0 failed obligations. 0 could-not-run.

**VERIFY: PASS** — 4/4 rows pass at 612750a12406: rows 1-3 in the admitted container bracket (verdict=match), row 4 on the host with its pinned delivery range.
### Non-implementer verifier run — 2026-11-13 — claude-opus-5-5 (strong), source f9c836b11e51

Re-verification of statusgen/26 at merged main f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e in the dispatched detached home (attestation medici-finance/assay#6390, claude-opus-5-5, tier strong). The runner is not the implementer. Deliveries: PR #3759 (merge 44829891e8f7) and its follow-up PR #4541 (merge 5a4a3edda5c8, first parent 4264d1027198). Brief frontmatter: gate model, every risk answer no, not irreversible. Since the 2026-11-10 pass at 612750a12406, statusgen/perfrecord.go changed only to name the release tag on a release build's record (perf-v5, perfrec.WithRelease, PR #6149 (fixes #6141)); the phase roster and tool name are unchanged and moved four lines down the file. Installed statusgen v1.0.83 throughout; no locally built binary.

One attempt under one admission (run fd9e547d4e9642e3), in two lanes whose `--rows` selections are disjoint and together cover all 4 rows:

- Rows 1-3 (check:ci) ran in the released verify-runner v1.0.83 image (linux/arm64, native; statusgen v1.0.83, go1.27.3, git 2.56.0), pinned by digest, inside an admission bracket opened and closed on the host (05:24:44Z to 05:25:41Z), with `--timeout 45m` and every row's command unchanged. The open step filled a new, empty module cache outside the home. The container ran with network none, a read-only root, all capabilities dropped, no-new-privileges and a non-root uid. The home, its repository's git directory, the module cache and the receipt were mounted read-only, with GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly. `statusgen verifyrun --bracket-digest` on the closed witness reported verdict=match. The witness below is reproduced byte for byte.
- Row 4 (class check) reads git history, so it ran on the darwin-arm64 host from 05:25:49Z to 05:25:53Z, after the bracket closed. It used the installed statusgen v1.0.83 as `statusgen verifyrun --rows 4 --dry-run`, under a minimal PATH (the desk tools, git, go and jq only), offline (GOPROXY=off, GOTOOLCHAIN=local), with KUBECONFIG pointed at the null device and no forge credential in the environment. The table and attestation line below are reproduced unchanged, and nothing was written to the home.

#### Container-lane witness (rows 1-3)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestSharedPhaseRecorderFlow$' ./... > "$out" && grep -F -- '--- PASS: TestSharedPhaseRecorderFlow ' "$out")` | pass exit=0 sandbox=container-netns | sha256:c3add94d94ad | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestInvocationSnapshotReuseParity$' ./... > "$out" && grep -F -- '--- PASS: TestInvocationSnapshotReuseParity ' "$out")` | pass exit=0 sandbox=container-netns | sha256:4d39d46ef2af | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestPerformanceKeepsCredentialBoundary$' ./... > "$out" && grep -F -- '--- PASS: TestPerformanceKeepsCredentialBoundary ' "$out")` | pass exit=0 sandbox=container-netns | sha256:583a0fd89775 | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:ddf3f991f55d0a522bcbc08983a0f8ff908262ab3891e6b58cb7c43f76d46bfa
Container-Image: sha256:472a3fce50e18c742c36ac54d6898331ea7edad409c2499dc2d8855e8dac71b4
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6390 run=fd9e547d4e9642e32c33e0d450aedf270b7e17e71c990d0ea93c3b35b3e392d7 source=f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e brief=docs/streams/statusgen/brief-26-extend-statusgen-phase-measurements-through-the-shared-performance-recorder.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=fd9e547d4e9642e32c33e0d450aedf270b7e17e71c990d0ea93c3b35b3e392d7 source=f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e tree=sha256:ddf3f991f55d0a522bcbc08983a0f8ff908262ab3891e6b58cb7c43f76d46bfa witness=sha256:d6b4aee9703f848d49662ed1a1e3e4d2019587b46e8b55224c96ba65227743ee opened=2026-11-13T05:24:58Z closed=2026-11-13T05:25:41Z before=receipt after=check-verifier

#### Host lane (row 4, class check)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 4 | `(out=$(mktemp) && trap 'rm -f "$out"' 0 && statusgen --root . --consumers --brief statusgen/26 --delivery 5a4a3edda5c801b72e4e40bd17d68bfc6f946550 --base 4264d1027198b8f257a95e1630f07cac358fcd6f > "$out" && grep -F -- 'summary: 12 corroborated, 0 disproved, 3 unchecked,' "$out")` | pass exit=0 | sha256:30d75ac63742 | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#6390 run=fd9e547d4e9642e32c33e0d450aedf270b7e17e71c990d0ea93c3b35b3e392d7 source=f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e brief=docs/streams/statusgen/brief-26-extend-statusgen-phase-measurements-through-the-shared-performance-recorder.md model=claude-opus-5-5 tier=strong

#### Row accounting

- Rows 1, 2 and 3 pass inside the container bracket, and row 4 passes in the host lane: 4 of 4 required rows, none unrun.
- Each of rows 1-3 greps its own named PASS line, so a missing selector would have failed the row.
- Row 4's grep for the exact summary line discriminates: it passes only on "12 corroborated, 0 disproved, 3 unchecked".
- The admission check (`deskdispatch --check-verifier`) returned rc=0 before any row ran, and the home was clean after both lanes.

#### Supplemental observations — no acceptance credit

These were recorded on 2026-11-13 by the same verifier session, assay-verifier-app[bot] (claude-opus-5-5), at the same source. They discharge no row.

- S1 (05:26:13Z, darwin-arm64 host, clean home, minimal PATH, GOPROXY=off): the row 4 statusgen command without the grep exited 0 and printed "summary: 12 corroborated, 0 disproved, 3 unchecked, 0 brief(s) claiming nothing". The 3 unchecked entries are the brief's declared out-of-scope claims (tools/desk/cmd/deskread, statusgen/contexthandoff/ and qualgen/), left to review as the row's Expect states.
- Negative controls, read at this source: the three named tests exercise the production owners with the stated breaks planted. TestSharedPhaseRecorderFlow has the copied-writer parity control (statusgen/perfrecord_test.go:1101-1135). TestInvocationSnapshotReuseParity plants the head-only mutant in brieffile.go and the prior-readset mutant in readmemo.go (statusgen/perfsnapshot_test.go:213 and :218). TestPerformanceKeepsCredentialBoundary plants an adapter import through a build overlay and a direct credential getter (statusgen/perfrecord_test.go, the "no credential getter" subtest), each of which must be seen.

#### Risk-bearing values

Brief risk metadata is present and every field is no; the item is not irreversible. Enumerated over the literals the deliveries introduce in statusgen/perfrecord.go, statusgen/readmemo.go, statusgen/bench/perfworkload.sh and statusgen/testdata/perfworkload/sizes.json, re-read at this source. The highest-ranked is the phase roster, because records written under a wrong roster stay wrong for deskperf readers; it is still reversible by an edit and a release.

RISK-VALUE: DERIVED — perfV3Phases = {"discover","parse","evaluate","render","write","deskread"} @ statusgen/perfrecord.go:261 — covers the brief's Interface contract (discovery/load, parse, evaluation, rendering, and the deskread child), plus the write phase, and matches the phase roster docs/telemetry.md line 370 documents element for element.
RISK-VALUE: DERIVED — perfToolName = "statusgen" @ statusgen/perfrecord.go:51 — the record's tool field, a constant rather than argv[0], so a renamed or wrapped binary still emits records under the tool name the brief names.
RISK-VALUE: NAMED, NOT DERIVED — deskread probe timeout = 15*time.Second @ statusgen/perfrecord.go:436, cmd.WaitDelay = time.Second @ statusgen/perfrecord.go:440, bench SAMPLES default 20 @ statusgen/bench/perfworkload.sh:13, go test -timeout=240s @ statusgen/bench/perfworkload.sh:16, workload sizes small 2x4 and large 12x20 @ statusgen/testdata/perfworkload/sizes.json:1 — reversible operational knobs; ranked last and out of scope for derivation by design.

**VERIFY: PASS** — 4 of 4 rows pass at source f9c836b11e51 (rows 1-3 in the closed container bracket, verdict=match; row 4 in the host lane with its pinned delivery range). Gate model, every risk answer no. The verified flip is held by medici-finance/assay#4823, and the outcome record is blocked on it.

### Non-implementer verifier run — 2026-11-14 — claude-opus-5-5 (strong), source 876ca4bca37c

Fresh re-verification of statusgen/26 at merged main 876ca4bca37c465d80158bc8c11a5f9346736ef0 in a new dispatched detached home (attestation medici-finance/assay#6472, claude-opus-5-5, tier strong). The runner is not the implementer. This block is a new run under a new admission. It changes nothing in the 2026-11-13 block above, whose rows and prose stay as landed. Deliveries: PR #3759 (merge 44829891e8f7) and its follow-up PR #4541 (merge 5a4a3edda5c8, first parent 4264d1027198, an ancestor of the verified head). Brief frontmatter: gate model, every risk answer no, not irreversible. Installed statusgen and deskdispatch v1.0.84 throughout; no locally built binary.

Changes since the earlier passes, from `git diff --stat` over the brief's Context files and its consumers entries (statusgen/perfrecord.go, perfrecord_test.go, main.go, load.go, parse.go, forgeread.go, readmemo.go, perfsnapshot_test.go, perfworkload_test.go, go.mod, go.sum, statusgen/bench/, statusgen/testdata/perfworkload/, perfrec/, tools/desk/cmd/deskperf/, docs/telemetry.md, docs/streams/desktools-v2/cli-migration.json and tools/desk/internal/clicontract/perfworkload_test.go):

- Since the 2026-11-13 pass at f9c836b11e51: no file in that scope changed. The same holds over the whole of statusgen/, perfrec/ and tools/desk/cmd/deskperf/.
- Since the 2026-11-10 pass at 612750a12406: 14 files changed, 807 insertions and 22 deletions. They are docs/streams/desktools-v2/cli-migration.json, docs/telemetry.md, perfrec/README.md, perfrec/perfrec.go, perfrec/release_test.go, perfrec/schema.go, statusgen/forgeread.go, statusgen/main.go, statusgen/perfrecord.go, statusgen/perfrecord_test.go, tools/desk/cmd/deskperf/forgetag-mutations.json, tools/desk/cmd/deskperf/forgetag_test.go, tools/desk/cmd/deskperf/main.go and tools/desk/cmd/deskperf/report.go. The 2026-11-13 block above says only statusgen/perfrecord.go changed; this list is the complete set for that scope.

Correction to the 2026-11-13 block above, which this block leaves as landed: its prose gives 05:24:44Z as the bracket open. 05:24:44Z is when the host open step started. Its witness's Admission-Bracket line records opened=2026-11-13T05:24:58Z and closed=2026-11-13T05:25:41Z.

One attempt under one admission (run a424d6e1cd13194c), in two lanes whose `--rows` selections are disjoint and together cover all 4 rows. Before it, a first host open step started at 02:21:38Z and was refused at 02:36:44Z with no receipt written: `go mod download` for tools/desk hit a proxy stream error on golang.org/x/text@v0.43.0. No container started and no row ran, so it is not an attempt. The open step was then repeated with a new, empty module cache.

- Rows 1-3 (check:ci) ran in the released verify-runner v1.0.84 image (ghcr.io/medici-finance/verify-runner:v1.0.84, linux/arm64, native; statusgen v1.0.84, go1.27.3, git 2.56.1), pinned by digest sha256:a0d6bbd15f1e1891bca9429673015f8e8ce85fc63cd561fe9cf7303f2ef3f279, with `--timeout 45m` and every row's command unchanged. The witness's Admission-Bracket line records the bracket as opened=2026-11-14T02:54:02Z and closed=2026-11-14T02:54:48Z; those are the bracket's open and close times. The host open step started at 02:37:55Z and spent the time before the recorded open filling the module cache outside the home. The container ran with network none, a read-only root, all capabilities dropped, no-new-privileges and a non-root uid. The home, its repository's git directory, the module cache and the receipt were mounted read-only, with GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly. The witness below is reproduced byte for byte.
- Row 4 (class check) reads git history, so it ran on the darwin-arm64 host from 02:55:55Z to 02:56:10Z, after the bracket closed. It used the installed statusgen v1.0.84 as `statusgen verifyrun --rows 4 --dry-run`, under a minimal PATH (the desk tools, git, go and jq only), offline (GOPROXY=off, GOTOOLCHAIN=local), with KUBECONFIG pointed at the null device and no forge credential in the environment. The table and attestation line below are reproduced unchanged, and nothing was written to the home.

#### Container-lane witness (rows 1-3)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestSharedPhaseRecorderFlow$' ./... > "$out" && grep -F -- '--- PASS: TestSharedPhaseRecorderFlow ' "$out")` | pass exit=0 sandbox=container-netns | sha256:480481a8bf4d | 2026-11-14 | assay-verifier-app[bot] @ 876ca4bca37c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestInvocationSnapshotReuseParity$' ./... > "$out" && grep -F -- '--- PASS: TestInvocationSnapshotReuseParity ' "$out")` | pass exit=0 sandbox=container-netns | sha256:f510179cf6d2 | 2026-11-14 | assay-verifier-app[bot] @ 876ca4bca37c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestPerformanceKeepsCredentialBoundary$' ./... > "$out" && grep -F -- '--- PASS: TestPerformanceKeepsCredentialBoundary ' "$out")` | pass exit=0 sandbox=container-netns | sha256:583a0fd89775 | 2026-11-14 | assay-verifier-app[bot] @ 876ca4bca37c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:91378ff254042b32cbaed37048db853565b9dee9fb49afd6a4997d4cbfa7a8b0
Container-Image: sha256:a0d6bbd15f1e1891bca9429673015f8e8ce85fc63cd561fe9cf7303f2ef3f279
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6472 run=a424d6e1cd13194ce0f9dfbe5fca92814b008c115e6e0ffe2b0526f0ff8cc559 source=876ca4bca37c465d80158bc8c11a5f9346736ef0 brief=docs/streams/statusgen/brief-26-extend-statusgen-phase-measurements-through-the-shared-performance-recorder.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=a424d6e1cd13194ce0f9dfbe5fca92814b008c115e6e0ffe2b0526f0ff8cc559 source=876ca4bca37c465d80158bc8c11a5f9346736ef0 tree=sha256:91378ff254042b32cbaed37048db853565b9dee9fb49afd6a4997d4cbfa7a8b0 witness=sha256:024c674da110a160e0bca8607dfb19406c43b3752f42959dae4b188ae71ded74 opened=2026-11-14T02:54:02Z closed=2026-11-14T02:54:48Z before=receipt after=check-verifier

#### Host lane (row 4, class check)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 4 | `(out=$(mktemp) && trap 'rm -f "$out"' 0 && statusgen --root . --consumers --brief statusgen/26 --delivery 5a4a3edda5c801b72e4e40bd17d68bfc6f946550 --base 4264d1027198b8f257a95e1630f07cac358fcd6f > "$out" && grep -F -- 'summary: 12 corroborated, 0 disproved, 3 unchecked,' "$out")` | pass exit=0 | sha256:30d75ac63742 | 2026-11-14 | assay-verifier-app[bot] @ 876ca4bca37c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#6472 run=a424d6e1cd13194ce0f9dfbe5fca92814b008c115e6e0ffe2b0526f0ff8cc559 source=876ca4bca37c465d80158bc8c11a5f9346736ef0 brief=docs/streams/statusgen/brief-26-extend-statusgen-phase-measurements-through-the-shared-performance-recorder.md model=claude-opus-5-5 tier=strong

#### Row accounting

- Rows 1, 2 and 3 pass inside the container bracket, and row 4 passes in the host lane: 4 of 4 required rows, none unrun.
- Each of rows 1-3 greps its own named PASS line, so a missing selector would have failed the row.
- Row 4's grep for the exact summary line discriminates: it passes only on "12 corroborated, 0 disproved, 3 unchecked".
- The admission check (`deskdispatch --check-verifier`) returned rc=0 before any row ran and again before this block was written, and the home was clean after both lanes.
- `statusgen verifyrun --bracket-digest` on the closed witness (02:54:48Z, run from inside the home) reported witness=sha256:024c674da110a160e0bca8607dfb19406c43b3752f42959dae4b188ae71ded74 recorded=sha256:024c674da110a160e0bca8607dfb19406c43b3752f42959dae4b188ae71ded74 verdict=match span-lines=tree-digest:1,container-image:1,attestation:1. Its `--credit` reading needs the witness lines committed, so it is taken after this block lands and is reported in the outcome record.

#### Supplemental observations — no acceptance credit

These were recorded on 2026-11-14 by the same verifier session, assay-verifier-app[bot] (claude-opus-5-5), at the same source. They discharge no row.

- S1 (02:56:25Z, darwin-arm64 host, clean home, minimal PATH, GOPROXY=off): the row 4 statusgen command without the grep exited 0 and printed "summary: 12 corroborated, 0 disproved, 3 unchecked, 0 brief(s) claiming nothing". The 3 unchecked entries are the brief's declared out-of-scope claims (tools/desk/cmd/deskread, statusgen/contexthandoff/ and qualgen/), left to review as the row's Expect states.
- Negative controls, read at this source: the three named tests exercise the production owners with the stated breaks planted. TestSharedPhaseRecorderFlow has the copied-writer parity control (statusgen/perfrecord_test.go:1101-1135). TestInvocationSnapshotReuseParity plants the head-only mutant in brieffile.go and the prior-readset mutant in readmemo.go (statusgen/perfsnapshot_test.go:213 and :218). TestPerformanceKeepsCredentialBoundary plants a direct credential getter (statusgen/perfrecord_test.go:1383-1393, the "no credential getter" subtest), which must be seen.

#### Risk-bearing values

Brief risk metadata is present and every field is no; the item is not irreversible. Enumerated over the literals the deliveries introduce in statusgen/perfrecord.go, statusgen/readmemo.go, statusgen/bench/perfworkload.sh and statusgen/testdata/perfworkload/sizes.json, re-read at this source. None of those four files changed since the 2026-11-13 pass, so every literal sits at the line the block above names. The highest-ranked is the phase roster, because records written under a wrong roster stay wrong for deskperf readers; it is still reversible by an edit and a release.

RISK-VALUE: DERIVED — perfV3Phases = {"discover","parse","evaluate","render","write","deskread"} @ statusgen/perfrecord.go:261 — covers the brief's Interface contract (discovery/load, parse, evaluation, rendering, and the deskread child), plus the write phase, and matches the phase roster docs/telemetry.md line 370 documents element for element.
RISK-VALUE: DERIVED — perfToolName = "statusgen" @ statusgen/perfrecord.go:51 — the record's tool field, a constant rather than argv[0], so a renamed or wrapped binary still emits records under the tool name the brief names.
RISK-VALUE: NAMED, NOT DERIVED — deskread probe timeout = 15*time.Second @ statusgen/perfrecord.go:436, cmd.WaitDelay = time.Second @ statusgen/perfrecord.go:440, bench SAMPLES default 20 @ statusgen/bench/perfworkload.sh:13, go test -timeout=240s @ statusgen/bench/perfworkload.sh:16, workload sizes small 2x4 and large 12x20 @ statusgen/testdata/perfworkload/sizes.json:1 — reversible operational knobs; ranked last and out of scope for derivation by design.

**VERIFY: PASS** — 4 of 4 rows pass at source 876ca4bca37c (rows 1-3 in the closed container bracket, verdict=match; row 4 in the host lane with its pinned delivery range). Gate model, every risk answer no. The verified flip is held by medici-finance/assay#4823, and the outcome record is blocked on it.

### Non-implementer verifier run — 2026-11-25 — claude-opus-5-5 (strong), source 77ff0f2222a2

Fresh re-verification of statusgen/26 at merged main 77ff0f2222a28df926c38ad30fea4a368173712e in a new dispatched detached home (attestation medici-finance/assay#7729, claude-opus-5-5, tier strong). The runner is not the implementer. This block is a new run under a new admission and changes nothing in the blocks above. Deliveries: PR #3759 (merge 44829891e8f7, first parent 205c8b46a6b4) and its follow-up PR #4541 (merge 5a4a3edda5c8, first parent 4264d1027198, an ancestor of the verified head). Brief frontmatter: gate model, every risk answer no, not irreversible. Installed statusgen and deskdispatch v1.0.94 throughout; no locally built binary. `deskdispatch --check-verifier` returned rc=0 before any row ran. `deskpathguard rederive` reported 4 rows, 0 author-added, all from-base.

Changes since the 2026-11-14 pass: `git diff --stat 876ca4bca37c 77ff0f2222a2` over the brief's Context files and consumers entries (the same scope the 2026-11-14 block lists) shows 13 files changed, +406/-50: statusgen/forgeread.go, readmemo.go, main.go, load.go, go.mod, perfrecord.go, perfworkload_test.go and testdata/perfworkload/sizes.json; the statusgen/bench docs README.md, hydration-profile.md and workload-results.md; perfrec/go.mod; and docs/streams/desktools-v2/cli-migration.json. The installed statusgen also changed: v1.0.94 carries d9083c3a28 (merged in PR #7208, issue #4560), under which a consumers self-route corroborates only when the delivery diff touches its site. This changes row 4's result below.

Two attempts under one admission (run 59871218b15fb7e5), in lanes whose `--rows` selections are disjoint and together cover all 4 rows. The host lane ran first and the container bracket last:

- Attempt 1, row 4 (class check): this row reads git history, so it ran on the darwin-arm64 host from 06:38:58Z to 06:39:04Z as `statusgen verifyrun --rows 4 --dry-run`, in the declared verifier Git environment, offline, with KUBECONFIG pointed at the null device and no forge credential in the environment. The table and attestation line below are reproduced unchanged, and nothing was written to the home.
- Attempt 2, rows 1-3 (check:ci): these ran in the released verify-runner v1.0.94 image (linux/arm64, native; statusgen v1.0.94, go1.27.4, git 2.56.1), launched by digest only (the Container-Image line), with `--timeout 45m` and every row's command unchanged, inside an admission bracket opened and closed on the host from the same working directory. The open step started at 06:40:58Z and filled a new, empty module cache outside the home. The container ran with network none, a read-only root, all capabilities dropped, no-new-privileges and a non-root uid. The home, its repository's git directory, the module cache and the receipt were mounted read-only, with GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly. The witness below is reproduced byte for byte.

#### Host lane (row 4, class check)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 4 | `(out=$(mktemp) && trap 'rm -f "$out"' 0 && statusgen --root . --consumers --brief statusgen/26 --delivery 5a4a3edda5c801b72e4e40bd17d68bfc6f946550 --base 4264d1027198b8f257a95e1630f07cac358fcd6f > "$out" && grep -F -- 'summary: 12 corroborated, 0 disproved, 3 unchecked,' "$out")` | fail exit=1 | sha256:df3b2eceae35 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#7729 run=59871218b15fb7e5dbe48d0ae0abd8a6a42d9336fd9bb2891a5ff69ff3f5060b source=77ff0f2222a28df926c38ad30fea4a368173712e brief=docs/streams/statusgen/brief-26-extend-statusgen-phase-measurements-through-the-shared-performance-recorder.md model=claude-opus-5-5 tier=strong

#### Container-lane witness (rows 1-3)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestSharedPhaseRecorderFlow$' ./... > "$out" && grep -F -- '--- PASS: TestSharedPhaseRecorderFlow ' "$out")` | pass exit=0 sandbox=container-netns | sha256:be3bcb9e5b4a | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestInvocationSnapshotReuseParity$' ./... > "$out" && grep -F -- '--- PASS: TestInvocationSnapshotReuseParity ' "$out")` | pass exit=0 sandbox=container-netns | sha256:52450ccc7bde | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestPerformanceKeepsCredentialBoundary$' ./... > "$out" && grep -F -- '--- PASS: TestPerformanceKeepsCredentialBoundary ' "$out")` | pass exit=0 sandbox=container-netns | sha256:73916e1256c3 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:9f9dc8e41b551f84bcb466458b62ba7a4d70436974ad0e17cc8ba433bcd1ccc6
Container-Image: sha256:79e23ec185b1d5afe40cd92a25d9f7b18fd824f5678bf6c945443753ee6f509a
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7729 run=59871218b15fb7e5dbe48d0ae0abd8a6a42d9336fd9bb2891a5ff69ff3f5060b source=77ff0f2222a28df926c38ad30fea4a368173712e brief=docs/streams/statusgen/brief-26-extend-statusgen-phase-measurements-through-the-shared-performance-recorder.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=59871218b15fb7e5dbe48d0ae0abd8a6a42d9336fd9bb2891a5ff69ff3f5060b source=77ff0f2222a28df926c38ad30fea4a368173712e tree=sha256:9f9dc8e41b551f84bcb466458b62ba7a4d70436974ad0e17cc8ba433bcd1ccc6 witness=sha256:f06b03c5d48c4413e31f6acc2216f6dce95c59ad0dfdcf997937964590e4d35f opened=2026-11-25T06:41:09Z closed=2026-11-25T06:41:59Z before=receipt after=check-verifier

#### Row 4 result

Row 4 exited 1: its grep for the exact line "summary: 12 corroborated, 0 disproved, 3 unchecked," found no match. Supplemental probe S1 below shows the consumers check itself exited 0 and printed "summary: 10 corroborated, 0 disproved, 5 unchecked, 0 brief(s) claiming nothing". Two self-routes that earlier statusgen releases counted as corroborated are now UNCHECKED: "statusgen/go.mod and go.sum: follow-up statusgen/26" and "tools/desk/cmd/deskperf/: follow-up statusgen/26 (read actual statusgen records)". For each, the tool says the diff "touches none of" the site, "so nothing shows this delivery carried the site". `git diff` confirms that neither delivery range (205c8b46a6b4..44829891e8f7 nor 4264d1027198..5a4a3edda5c8) touches statusgen/go.mod, statusgen/go.sum or tools/desk/cmd/deskperf/. No entry is DISPROVED. Under d9083c3a28 such a self-route reads UNCHECKED and never DISPROVED.

The row's pinned summary was computed under the earlier self-route rule, which the #4560 fix replaced. Whether these two self-route claims hold (for example, whether deskperf reads statusgen records with no change of its own) is a judgment the instrument now declines to make. It is not an observed routing failure. This is a check-definition defect of the class tracked in #4560, which is open. Needed: a reviewed amendment of row 4, either of its Expect summary or of the two consumers entries, that keeps --brief, the pinned --delivery and --base and the corroboration obligation, then a fresh verifier dispatch. Next actor: the brief author.

#### Row accounting

- Rows 1, 2 and 3 pass inside the container bracket. Each greps its own named PASS line, so a missing selector would have failed the row.
- Row 4 ran in the host lane and exited 1. It is recorded as could-not-check (check-definition, #4560), not as a pass and not as an observed failed obligation.
- 4 rows total: 3 passed, 0 failed obligations, 1 could-not-check (row 4). No could-not-check result is counted as a pass.
- `statusgen verifyrun --bracket-digest` on the closed witness (06:41:59Z, run from inside the home) reported witness=sha256:f06b03c5d48c4413e31f6acc2216f6dce95c59ad0dfdcf997937964590e4d35f recorded=sha256:f06b03c5d48c4413e31f6acc2216f6dce95c59ad0dfdcf997937964590e4d35f verdict=match span-lines=tree-digest:1,container-image:1,attestation:1. Its `--credit` reading, taken on the landed brief at branch head 0f998e62e6 with `--source 77ff0f2222a28df926c38ad30fea4a368173712e`, reports `credit=credited` for this bracket (L412).
- The home was clean (no tracked, untracked or ignored change) before and after both lanes.

#### Supplemental observations — no acceptance credit

These were recorded on 2026-11-25 by the same verifier session (claude-opus-5-5) at the same source. They discharge no row.

- S1 (06:39:19Z to 06:39:21Z, darwin-arm64 host, clean home, declared verifier Git environment, no forge credential): the row 4 statusgen command without the grep exited 0 and printed "summary: 10 corroborated, 0 disproved, 5 unchecked, 0 brief(s) claiming nothing". The 5 unchecked entries are the two self-routes named above and the brief's three declared out-of-scope claims (tools/desk/cmd/deskread, statusgen/contexthandoff/ and qualgen/), left to review as the row's Expect states.
- Negative controls, read at this source: the three named tests exercise the production owners with the stated breaks planted. TestSharedPhaseRecorderFlow has the copied-writer parity control (statusgen/perfrecord_test.go:1101-1135). TestInvocationSnapshotReuseParity plants the head-only mutant in brieffile.go and the prior-readset mutant in readmemo.go (statusgen/perfsnapshot_test.go:213 and :218). TestPerformanceKeepsCredentialBoundary plants a direct credential getter (statusgen/perfrecord_test.go:1383, the "no credential getter" subtest), which must be seen.

#### Risk-bearing values

Brief risk metadata is present and every field is no; the item is not irreversible. Enumerated over the literals the deliveries introduce in statusgen/perfrecord.go, statusgen/readmemo.go, statusgen/bench/perfworkload.sh and statusgen/testdata/perfworkload/sizes.json, re-read at this source. Since the 2026-11-14 pass, perfrecord.go (one perfModeFlags entry at line 68, no line shift), readmemo.go and sizes.json changed, and perfworkload.sh did not. The re-read at this source finds every literal at the line that block names. sizes.json also carries a real-shape workload (4x8, 24 merges) that the 2026-11-14 block did not list; it is listed below. readmemo.go adds counters with no literal bound. The highest-ranked is the phase roster, because records written under a wrong roster stay wrong for deskperf readers; it is still reversible by an edit and a release.

RISK-VALUE: DERIVED — perfV3Phases = {"discover","parse","evaluate","render","write","deskread"} @ statusgen/perfrecord.go:261 — covers the brief's Interface contract (discovery/load, parse, evaluation, rendering, and the deskread child), plus the write phase, and matches the phase roster docs/telemetry.md line 370 documents element for element.
RISK-VALUE: DERIVED — perfToolName = "statusgen" @ statusgen/perfrecord.go:51 — the record's tool field, a constant rather than argv[0], so a renamed or wrapped binary still emits records under the tool name the brief names.
RISK-VALUE: NAMED, NOT DERIVED — deskread probe timeout = 15*time.Second @ statusgen/perfrecord.go:436, cmd.WaitDelay = time.Second @ statusgen/perfrecord.go:440, bench SAMPLES default 20 @ statusgen/bench/perfworkload.sh:13, go test -timeout=240s @ statusgen/bench/perfworkload.sh:16, workload sizes small 2x4, large 12x20 and real-shape 4x8 with 24 merges @ statusgen/testdata/perfworkload/sizes.json:1 — reversible operational knobs and fixture sizes; ranked last and out of scope for derivation by design.

**VERIFY: BLOCKED** — rows 1-3 pass at source 77ff0f2222a2 in the closed container bracket (verdict=match); row 4 exits 1 because its pinned 12/0/3 summary predates the #4560 self-route fix shipped in v1.0.94, which now prints 10 corroborated, 0 disproved, 5 unchecked (check-definition, #4560). No acceptance obligation was observed to fail.

### Non-implementer verifier run — 2026-12-03 — claude-opus-5-5 (strong), source 3cc6967ba3da

Fresh re-verification of statusgen/26 at merged main 3cc6967ba3daa2abefce10f94aa99440555a42cb in a new dispatched detached home (attestation medici-finance/assay#8239, claude-opus-5-5, tier strong). The runner is not the implementer. This block is a new run under a new admission and changes nothing in the blocks above. Deliveries: PR #3759 (merge 44829891e8f7) and its follow-up PR #4541 (merge 5a4a3edda5c8, first parent 4264d1027198, an ancestor of the verified head). Brief frontmatter: gate model, every risk answer no, not irreversible. Installed statusgen and deskdispatch v1.0.97 throughout; no locally built binary. `deskdispatch --check-verifier` returned rc=0 before any row ran.

Changes since the 2026-11-25 pass: over the brief's Context files and consumers entries, `git diff --stat 77ff0f2222a2 3cc6967ba3da` shows 2 files changed, +26/-5: statusgen/main.go (an internal --record-base lint flag, a --coverage-replay-at flag and its usage guard, and a reworded --brief help string) and docs/streams/desktools-v2/cli-migration.json. Row 4's Expect now pins the 10 corroborated, 0 disproved, 5 unchecked summary, so the check-definition blocker recorded in the 2026-11-25 block no longer applies.

Two attempts under one admission (run 41ac81c827774492), in lanes whose `--rows` selections are disjoint and together cover all 4 rows. The host lane ran first and the container bracket last:

- Attempt 1, row 4 (class check): this row reads git history, so it ran on the darwin-arm64 host from 09:10:38Z to 09:10:46Z as `statusgen verifyrun --rows 4 --dry-run`, in the declared verifier Git environment (git 2.56.1), offline, with KUBECONFIG pointed at the null device, the forge CLI pointed at an empty config directory and no forge credential in the environment. The table and attestation line below are reproduced unchanged, and nothing was written to the home.
- Attempt 2, rows 1-3 (check:ci): these ran in the released verify-runner v1.0.97 image (linux/arm64, native; statusgen v1.0.97, go1.27.4, git 2.56.1), launched by digest only (the Container-Image line), with `--timeout 45m` and every row's command unchanged, inside an admission bracket opened and closed on the host. The open step (opened 09:11:28Z) filled a new, empty module cache outside the home and wrote a roster copy outside the home. The container ran from 09:11:54Z to 09:12:59Z with network none, a read-only root, all capabilities dropped, no-new-privileges and a non-root uid. The home, its repository's git directory, the module cache, the roster copy and the receipt were mounted read-only, with GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly; HOME and GOCACHE pointed at a container-private tmpfs. The witness below is reproduced byte for byte.

#### Host lane (row 4, class check)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 4 | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && statusgen --root . --consumers --brief statusgen/26 --delivery 5a4a3edda5c801b72e4e40bd17d68bfc6f946550 --base 4264d1027198b8f257a95e1630f07cac358fcd6f > "$o" && cat "$o" && grep -Fx -- 'summary: 10 corroborated, 0 disproved, 5 unchecked, 0 brief(s) claiming nothing' "$o")` | pass exit=0 | sha256:c5daac7694d1 | 2026-12-03 | assay-verifier-app[bot] @ 3cc6967ba3da (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#8239 run=41ac81c8277744927ab5c32f1b4c6feef55eb87008652109574b5f923b851f94 source=3cc6967ba3daa2abefce10f94aa99440555a42cb brief=docs/streams/statusgen/brief-26-extend-statusgen-phase-measurements-through-the-shared-performance-recorder.md model=claude-opus-5-5 tier=strong

#### Container-lane witness (rows 1-3)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestSharedPhaseRecorderFlow$' ./... > "$out" && grep -F -- '--- PASS: TestSharedPhaseRecorderFlow ' "$out")` | pass exit=0 sandbox=container-netns | sha256:02f6aae3cbf8 | 2026-12-03 | assay-verifier-app[bot] @ 3cc6967ba3da (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestInvocationSnapshotReuseParity$' ./... > "$out" && grep -F -- '--- PASS: TestInvocationSnapshotReuseParity ' "$out")` | pass exit=0 sandbox=container-netns | sha256:28c2cf895dcd | 2026-12-03 | assay-verifier-app[bot] @ 3cc6967ba3da (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestPerformanceKeepsCredentialBoundary$' ./... > "$out" && grep -F -- '--- PASS: TestPerformanceKeepsCredentialBoundary ' "$out")` | pass exit=0 sandbox=container-netns | sha256:9d19f252406b | 2026-12-03 | assay-verifier-app[bot] @ 3cc6967ba3da (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:314960a6e7c2a78f836a91bef9fe64ffef16b80593a3d12c0962af06b19a812c
Container-Image: sha256:06f160b2470ab383e8844c3ab6e4a3851e4970ed0d13319b74d1f351f1f2cc7e
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#8239 run=41ac81c8277744927ab5c32f1b4c6feef55eb87008652109574b5f923b851f94 source=3cc6967ba3daa2abefce10f94aa99440555a42cb brief=docs/streams/statusgen/brief-26-extend-statusgen-phase-measurements-through-the-shared-performance-recorder.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=41ac81c8277744927ab5c32f1b4c6feef55eb87008652109574b5f923b851f94 source=3cc6967ba3daa2abefce10f94aa99440555a42cb tree=sha256:314960a6e7c2a78f836a91bef9fe64ffef16b80593a3d12c0962af06b19a812c witness=sha256:bd5d1147c32a362f03364222c20e4ebad444684dadd42033b7adb4b2bf9c07db opened=2026-12-03T09:11:28Z closed=2026-12-03T09:13:09Z before=receipt after=check-verifier

#### Row accounting

- Rows 1, 2 and 3 pass inside the container bracket. Each greps its own named PASS line, so a missing selector would have failed the row.
- Row 4 passes in the host lane: exit 0, and its exact-line grep matched "summary: 10 corroborated, 0 disproved, 5 unchecked, 0 brief(s) claiming nothing".
- 4 rows total: 4 passed, 0 failed, 0 could-not-check.
- `statusgen verifyrun --bracket-digest` on the closed witness reported witness=sha256:bd5d1147c32a362f03364222c20e4ebad444684dadd42033b7adb4b2bf9c07db recorded=sha256:bd5d1147c32a362f03364222c20e4ebad444684dadd42033b7adb4b2bf9c07db verdict=match span-lines=tree-digest:1,container-image:1,attestation:1 (exit 0).
- The home was clean (no tracked, untracked or ignored change) before and after both lanes.

#### Supplemental observations — no acceptance credit

These were recorded on 2026-12-03 by the same verifier session (claude-opus-5-5) at the same source. They discharge no row.

- S1 (09:10:53Z to 09:10:55Z, darwin-arm64 host, clean home, declared verifier Git environment, no forge credential): the row 4 statusgen command without the grep exited 0 and printed the same summary line. The 5 unchecked entries are the two self-routes "statusgen/go.mod and go.sum: follow-up statusgen/26" and "tools/desk/cmd/deskperf/: follow-up statusgen/26 (read actual statusgen records)", and the brief's three declared out-of-scope claims (tools/desk/cmd/deskread, statusgen/contexthandoff/ and qualgen/), left to review as the row's Expect states.
- Negative controls: statusgen/perfrecord_test.go and statusgen/perfsnapshot_test.go are unchanged since the 2026-11-25 pass, so the planted-break controls that block cites (copied-writer parity, head-only and prior-readset mutants, direct credential getter) are the ones these rows exercised.

#### Risk-bearing values

Brief risk metadata is present and every field is no; the item is not irreversible. Enumerated over the literals the deliveries introduce in statusgen/perfrecord.go, statusgen/readmemo.go, statusgen/bench/perfworkload.sh and statusgen/testdata/perfworkload/sizes.json, re-read at this source. None of those four files changed since the 2026-11-25 pass, and every literal sits at the line that block names. The statusgen/main.go change since then adds flags and a usage guard with no new performance literal. The highest-ranked is the phase roster, because records written under a wrong roster stay wrong for deskperf readers; it is still reversible by an edit and a release.

RISK-VALUE: DERIVED — perfV3Phases = {"discover","parse","evaluate","render","write","deskread"} @ statusgen/perfrecord.go:261 — covers the brief's Interface contract (discovery/load, parse, evaluation, rendering, and the deskread child), plus the write phase, and matches the phase roster docs/telemetry.md line 370 documents element for element.
RISK-VALUE: DERIVED — perfToolName = "statusgen" @ statusgen/perfrecord.go:51 — the record's tool field, a constant rather than argv[0], so a renamed or wrapped binary still emits records under the tool name the brief names.
RISK-VALUE: NAMED, NOT DERIVED — deskread probe timeout = 15*time.Second @ statusgen/perfrecord.go:436, cmd.WaitDelay = time.Second @ statusgen/perfrecord.go:440, bench SAMPLES default 20 @ statusgen/bench/perfworkload.sh:13, go test -timeout=240s @ statusgen/bench/perfworkload.sh:16, workload sizes small 2x4, large 12x20 and real-shape 4x8 with 24 merges @ statusgen/testdata/perfworkload/sizes.json:1 — reversible operational knobs and fixture sizes; ranked last and out of scope for derivation by design.

**VERIFY: PASS** — 4 of 4 rows pass at source 3cc6967ba3da (rows 1-3 in the closed container bracket, verdict=match; row 4 in the host lane with its pinned delivery range and amended 10/0/5 summary). Gate model, every risk answer no.

## Review

Gate: model; all risk answers are no. Reject false-zero, stale-hit, silently changed legacy semantics or unmeasured savings claims.
