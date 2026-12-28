---
brief: assay:assay:forge-neutral:50
title: Join admitted incremental reads to mirror observations
why: "The delivered incremental readers and mirror kernel have no connecting source. A bounded mapper lets read-only ingestion qualify independently of the PostgreSQL store, execution and serving, while preserving incomplete data as unknown."
wave: 4
depends: ["forge-neutral/46", "forge-neutral/47", "forge-neutral/48"]
unblocks: ["forge-neutral/37", "forge-neutral/53"]
split-from: forge-neutral/37
effort: M
gate: human
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}
gate-why: "This adapter can carry private forge observations. Human acceptance covers the demonstrated admission, uncertainty and native-bound flow; no private ingestion, retention action, service or activation is authorized."
decision-trigger: spec
decision-issue: 5398
ruling: "https://github.com/medici-finance/assay/issues/5398#issuecomment-6621135023"
issues: []
schema: brief-v2
version: 4
id: 1a152bcf-dd69-451a-b02c-438e7ecc8e63
outcome: none
design: DR-forge-library
authored: 2026-11-03 by statusgen newbrief
sources:
  - "freshness-checked 2026-11-03 @ 438310c23194b20a5cb1ceba998fb6b42b30bf0f; F-mapper-owner routing repair from PR #5397 and implementation PR #5406"
  - docs/streams/forge-neutral/brief-37-scoped-forge-mirror-with-persisted-freshness-coverage-and-polling-repair.md
  - docs/streams/forge-neutral/brief-46-pure-read-only-mirror-kernel-and-conformance.md
  - docs/streams/forge-neutral/brief-47-admitted-incremental-forge-readers-for-mirror-ingestion.md
  - docs/streams/forge-neutral/brief-48-bound-native-mirror-response-allocation-before-decoding.md
  - docs/streams/decisions/DR-forge-library.md
  - docs/proposals/non-ci-architecture/22-forge-service-and-source-queries.md
  - docs/go-engineering.md
  - "freshness-checked 2026-11-03 against App-fetched main 863c43dbcd84d6f05ac86f9197c586e14a3a3828"
exec-tier: strong
exec-tier-why: "Two-provider provenance, optional-field presence and incomplete watermarks must remain correct through independent admission and actual composition."
domain: complicated
consumers:
  - "tools/desk/internal/deskkit/mirroringest.go and mirroringest_test.go: fixed-here"
  - "tools/desk/internal/deskkit/mirrorsource.go and tests: out-of-scope (reuse the existing enumerated reads unchanged)"
  - "forgeread/mirror/types.go, planner.go, scan.go and presence_test.go: fixed-here (one observation owner and synthetic joined proof)"
  - "forgeread/mirror/mirrortest/: out-of-scope (reuse the existing synthetic reference adapter unchanged)"
  - "docs/contracts.md and forgeread/README.md: fixed-here"
  - "workflow/store/ and persisted joined-watermark proof: follow-up forge-neutral/37"
  - "forgeclient/ composition relocation: out-of-scope (no forgeclient implementation exists here; desktools-v2/75 retains its later relocation contract)"
  - "statusgen/ and desk command callers: out-of-scope (no production consumer cutover or new online path)"
files:
    - tools/desk/internal/deskkit/mirroringest.go
    - tools/desk/internal/deskkit/mirroringest_test.go
    - tools/desk/internal/deskkit/mirrorsource.go
    - tools/desk/internal/deskkit/mirrorsource_test.go
    - forgeread/mirror/types.go
    - forgeread/mirror/planner.go
    - forgeread/mirror/scan.go
    - forgeread/mirror/presence_test.go
    - forgeread/mirror/mirrortest/
    - docs/contracts.md
    - forgeread/README.md
    - changelog/mirror-observation-source.md
checks:
  - id: "1"
    class: ci
    tags: [flow, mutation]
    run: '(cd tools/desk && o=$(mktemp) && trap ''rm -f "$o"'' 0 && GOWORK=off go test -count=1 -v -run ''^TestMirrorSourceFlow$'' ./internal/deskkit/ > "$o" && grep -E -- ''^ *--- PASS: TestMirrorSourceFlow[ /]'' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestMirrorSourceFlow \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorSourceFlow/github/issue \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorSourceFlow/github/change \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorSourceFlow/gitlab/issue \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorSourceFlow/gitlab/change \('}
    text: Both providers use actual native reads, mapper, planner, reference Store and query. Positive full/incremental/complete-empty controls and request counts pass; removing real delegation fails. No PostgreSQL or production caller claim.
    unmatched:
      - 'What each case asserts is in the test''s code; its PASS line shows only that the case ran and passed: the full, incremental and complete-empty controls and request counts on both providers.'
      - 'Not run by this command: removing the real delegation.'
  - id: "2"
    class: ci
    tags: [flow, mutation]
    run: '(cd tools/desk && o=$(mktemp) && trap ''rm -f "$o"'' 0 && GOWORK=off go test -count=1 -v -run ''^TestMirrorSourceScope$'' ./internal/deskkit/ > "$o" && grep -E -- ''^ *--- PASS: TestMirrorSourceScope[ /]'' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestMirrorSourceScope \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorSourceScope/github \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorSourceScope/gitlab \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorSourceScope/github/revoked \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorSourceScope/github/admission-changed \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorSourceScope/gitlab/revoked \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorSourceScope/gitlab/admission-changed \('}
    text: Wrong admission/provider/host/repository/kind/plan and canceled input refuse before zero requests; a second otherwise-valid Admission plus a matching relabelled scope also refuses. In-flight revocation or admission-identity change drops all observations without Permission failure/retention authority; valid source passes. With mapper checks bypassed, native A-only scope independently refuses B. Removing either actual boundary fails its own control. GitLab unqualified case aliases refuse.
    unmatched:
      - 'What each case asserts is in the test''s code; its PASS line shows only that the case ran and passed: zero requests for each wrong scope, and in-flight revocation drops everything.'
      - 'Not run by this command: removing either boundary.'
  - id: "3"
    class: ci
    tags: [flow, mutation]
    run: '(cd tools/desk && o=$(mktemp) && trap ''rm -f "$o"'' 0 && GOWORK=off go test -count=1 -v -run ''^TestMirrorSourceUncertainty$'' ./internal/deskkit/ > "$o" && grep -E -- ''^ *--- PASS: TestMirrorSourceUncertainty[ /]'' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestMirrorSourceUncertainty \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorSourceUncertainty/github/page-limit \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorSourceUncertainty/github/aggregate \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorSourceUncertainty/github/native \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorSourceUncertainty/github/malformed \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorSourceUncertainty/github/403 \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorSourceUncertainty/github/404 \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorSourceUncertainty/github/oversized403 \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorSourceUncertainty/github/oversized404 \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorSourceUncertainty/github/transport \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorSourceUncertainty/gitlab/page-limit \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorSourceUncertainty/gitlab/aggregate \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorSourceUncertainty/gitlab/native \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorSourceUncertainty/gitlab/malformed \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorSourceUncertainty/gitlab/403 \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorSourceUncertainty/gitlab/404 \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorSourceUncertainty/gitlab/oversized403 \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorSourceUncertainty/gitlab/oversized404 \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorSourceUncertainty/gitlab/transport \('}
    text: Partial/malformed/limited/canceled/failed responses cannot advance complete watermark or yield complete-empty; LastComplete survives. Status-only/oversized/truncated 403/404 preserves cause and private canary, without permission-loss/purge authority. Native8 MiB and aggregate8 MiB limits remain effective; actual incomplete-as-complete mutation fails.
    unmatched:
      - 'What each case asserts is in the test''s code; its PASS line shows only that the case ran and passed: the kept watermark, and no permission or purge authority from a failure.'
      - 'Not run by this command: reading incomplete as complete.'
  - id: "4"
    class: ci
    tags: [flow, mutation]
    run: '(cd forgeread && o=$(mktemp) && trap ''rm -f "$o"'' 0 && GOWORK=off go test -count=1 -v -run ''^TestMirrorFieldPresence$'' ./mirror/... > "$o" && grep -F -- ''--- PASS: TestMirrorFieldPresence '' "$o" && GOWORK=off go test -count=1 ./...)'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestMirrorFieldPresence \('}
      - {kind: stdout, op: regex, value: '(?m)^ok\s+\S*/forgeread\s'}
      - {kind: stdout, op: regex, value: '(?m)^ok\s+\S*/forgeread/mirror\s'}
    text: Unknown versus known-empty body/collections survive canonical observation inputs, PlanScan and detached Store/query clones; unrequested review populations remain unknown. Dropping BodyKnown or normalizing empty collections to nil fails. Frozen root and pure-kernel suites pass.
    unmatched:
      - 'Only inside the test, not in its output: unknown and known-empty kept apart through the store and query.'
      - 'Not run by this command: dropping BodyKnown, or normalising empty collections to nil.'
  - id: "5"
    class: ci
    tags: [flow]
    run: (cd tools/desk && GOWORK=off go test -count=1 -v -run '^(TestMirrorNativeResponseBounds|TestMirrorResponseBoundIsolation|TestReadOnlyForgeRefusesEveryWriteMethod|TestForgeSurfaceUnchangedByDeskread|TestForgeGitlabCoverage|TestAmbientTokenGuardCoversForgeread)$' ./internal/deskkit/)
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestMirrorNativeResponseBounds \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestMirrorResponseBoundIsolation \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestReadOnlyForgeRefusesEveryWriteMethod \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestForgeSurfaceUnchangedByDeskread \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestForgeGitlabCoverage \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestAmbientTokenGuardCoversForgeread \('}
    text: Existing native, neighboring operation, write refusal, frozen surface, inventory and ambient-token guard controls still run/pass; no new Forge method or credential surface.
  - id: "6"
    class: host
    tags: [dereference]
    run: statusgen --root . --consumers --brief forge-neutral/50 --delivery 05c3378fb22286d4236dd5e2da3da4c16faa76bb --base b4badb920569f5f3d83504ab21181a6e803d42cd
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^summary: [1-9][0-9]* corroborated, 0 disproved, '}
      - {kind: exit, op: unknown, value: "2"}
    text: Pre-merge implementing-branch routing corroborates actual edits; unchecked exclusions remain reviewer obligations. Before post-merge verification bind independently established mainline delivery and first parent with --delivery/--base; routing alone is not producer identity or acceptance.
    unmatched:
      - Routes the tool prints as unchecked stay for the reviewer; this proves path routing only.
      - That this pair (the merge of pull request 5406) is the real delivery was read from the history, not established by the check.
  - id: "7"
    class: ci
    tags: [flow, mutation]
    run: '(cd forgeread && o=$(mktemp) && trap ''rm -f "$o"'' 0 && GOWORK=off go test -count=1 -v -run ''^TestMirrorPlanBaseline$'' ./mirror/... > "$o" && grep -F -- ''--- PASS: TestMirrorPlanBaseline '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestMirrorPlanBaseline \('}
    text: 'Canonical plan carries the exact prior observed bound with scope/version. Future, forged, cleared or regressed baseline and stale expected version refuse independently before an update; existing raw scan-watermark regression controls stay unchanged. Actual plan-baseline check removal fails its mutation. Row 1 joins a legitimate full source inventory whose former newest record disappeared: complete coverage advances, the retained observed maximum never regresses and unqualified absence never becomes closed. Incomplete scans still have zero source ObservedUpTo and preserve prior LastComplete.'
    unmatched:
      - 'Only inside the test, not in its output: each bad baseline refused before an update.'
      - 'Not run by this command: removing the plan-baseline check.'
  - id: F1
    class: model
    target: 'Do checks 1, 2, 3, 4 and 7 catch the faults that their words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check 1: removing real delegation fails. Check 2: Removing either actual boundary fails its own control. Check 3: actual incomplete-as-complete mutation fails. Check 4: Dropping BodyKnown or normalizing empty collections to nil fails. Check 7: Actual plan-baseline check removal fails its mutation. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
---

# Brief 50 — Join admitted incremental reads to mirror observations

## Context

files:
- `tools/desk/internal/deskkit/mirroringest.go` (planned)
- `tools/desk/internal/deskkit/mirroringest_test.go` (planned)
- `tools/desk/internal/deskkit/mirrorsource.go`
- `tools/desk/internal/deskkit/mirrorsource_test.go`
- `forgeread/mirror/types.go`
- `forgeread/mirror/planner.go`
- `forgeread/mirror/scan.go`
- `forgeread/mirror/presence_test.go` (planned)
- `forgeread/mirror/mirrortest/`
- `docs/contracts.md`
- `forgeread/README.md`
- `changelog/mirror-observation-source.md` (planned)

facts:
- Inspected main 863c43db contains /46, /47 and /48; no workflow module, mirror.Source implementation or populated production mirror caller exists.
- MirrorReadSource.Read already binds admitted native backends to two enumerated operations, validates provenance and retains endpoint coverage; reuse it without another page walker or credential resolver.
- adapters.IssueUpdate has BodyKnown and nil-versus-empty collections. mirror.Observation lacks BodyKnown and cloneRecords currently collapses known-empty slices to nil. Preserve presence at the canonical observation boundary before claiming mapped completeness.
- mirror.PlanRefresh, PlanScan and QueryScope own planning/query semantics. This adapter supplies observations, never scheduling or ownership.

layering: trusted deskkit composition implements the existing mirror.Source interface over MirrorReadSource. The pure mirror package owns only additive observation/presence semantics and detached copies; no transport, clock discovery, credential or scheduler moves into it. Tests call the real native adapter, mapper, planner and reference Store.

design-fit:
  owner: forgeread/mirror observation semantics; trusted deskkit source composition
  contract: S-forge-mirror
  retires: []
  weight: "verbs 0; flags 0; stores 0; one adapter implementing the existing Source port"
  why-add: "Existing source and observation owners are disconnected. Reuse both; a second walker, store or source kernel would duplicate their meaning."

## Read first and architecture pickup

Read the full current /37 Task and Verify, /46–48, DR-forge-library, docs/library-first.md and docs/go-engineering.md. Follow implementation-pickup; bind inspected source and contracts on the PR, recording continue/adapt/hold. These are legacy brief-v2 references because negotiated milestone-reader support is unqualified. No new milestone schema or acceptance authority is introduced.

## Human decision

Accept the demonstrated read-only observation adapter, or hold for a named correction. Evidence covers independent scope admission, private-data isolation, incomplete/unknown observations and both native providers. Acceptance grants no credential, private-data ingestion, retention action, database, service exposure or deployment.

Default if no answer: none — blocks until answered

This gate covers acceptance and activation. Offline implementation and synthetic fixture preparation may proceed before acceptance; no private population is ingested or served.

## Ground rules

- Existing architecture/import and cross-module CI registries must include actual new inputs when required; do not weaken their assertions.

- Own isolated worktree and draft PR. Synthetic transports/data only; no live infrastructure, default DSN, credential discovery, new endpoint, command, flag, daemon, serving, polling loop or client fallback.
- Preserve all parent /37's 23 original Verify Class/Command pairs, remaining Tasks, retention/human gates and persisted row 23. This source-only proof cannot qualify PostgreSQL, shared coalescing or full /37 acceptance.
- Reuse /47 paging and /48 native bounds. Preserve existing root forgeread API/envelope and pure-kernel dependency boundary. An additive observation field is versioned under its existing owning contract; do not expand the frozen root surface.
- Stop at implemented; never edit historical Evidence, lifecycle or verifier markers.
- Missing mandatory context holds only affected work; no substitute store, permission inference or authority may fill a gap.

## Task

1. Add ScanPlan.PriorObservedUpTo, populated only from the selected Snapshot by canonical PlanRefresh. PlanScan independently requires that baseline to equal its own snapshot watermark and still checks exact scope/version, temporal regressions, admission and completeness. This retained maximum is not fresh coverage or permission. Source composition rejects a future baseline and only a qualified complete walk may report max(prior baseline, actual returned update maximum); incomplete, truncated and failed scans report zero. Do not infer the prior bound from Since plus an assumed overlap. Implement mirror.Source.Scan in trusted deskkit composition, constructed from the existing admitted MirrorReadSource, a trusted bound source-admission ID and an explicit trusted observation clock. Derive that ID alongside the source from the canonical credential owner, never from a request. Match Scope.AdmissionID and the current Admission.ID to that bound ID before and after the read; recheck current authorization before observations escape. This checks consistency of the supplied binding, not independent proof that composition selected the right credential installation; the real credential-owner/source/store join remains /37. Each call independently validates current Admission, exact admission id/provider/host/repository/kind and ScanPlan scope/window before transport. Do not accept caller-selected endpoints, credentials or a source route different from the constructor's bound identity. Keep native lower admission as a separate check.
2. Delegate to exactly the existing issues/changes operation and its bounded paging. Preserve record ids, provider-specific change kind, state/reason, title/body presence, author, labels, requested individual reviewers, head revision and timestamps. GitHub repository case is canonicalized by trusted composition; GitLab project identity is not silently case-folded. Unqualified case aliases refuse. Reviews/checks/comments/teams not fetched remain unknown.
3. Add BodyKnown to the canonical mirror observation and preserve non-nil empty versus nil slices through mapping, planner and cloned snapshots, with detached mutable collections. Unknown bodies cannot become known-empty; valid empty bodies must remain known-empty. Update S-forge-mirror and README, retaining root API/envelope compatibility.
4. Map only complete qualified endpoint walks to Complete. Incomplete/limited results have zero ObservedUpTo and no conditional validator/304 claim; filtered-empty complete reads cannot fabricate or regress a source stamp. Preserve original errors and typed limit/status causes; failed scans expose no successful population. Status-only 403/404, including oversized or truncated bodies, never becomes confirmed permission loss, authoritative absence or retention authority. Return conservative unavailable/unknown without selecting or running purge policy.
5. Exercise both providers through real native reads → MirrorReadSource → mapper → PlanScan → reference Store → QueryScope with synthetic data and explicit time. Include full then overlapping incremental scans, newest-record removal leaving older nonempty rows, complete-empty and filtered-empty inventories, unknown fields, duplicate/foreign records, partial pagination, native and aggregate limits, transport/refusal/cancellation and later success. Incomplete or failed scans preserve prior LastComplete/inventory and make no closure/purge claim. This fixture uses a reference Store, never claims persistence or global fill ownership.
6. Run independent source-layer and lower native scope bypass controls and actual production-path mutations for delegation, source binding, field presence and incomplete-watermark handling. Include exact restored passing evidence and the existing native-bound/read-only/pure-kernel suites. Record implementation/consumer routing and a fragment. Preserve the explicit /37 persisted joined proof.

## Interface contract

Use mirror.Source.Scan unchanged. ScanPlan carries the trusted prior watermark with its existing expected version and admission-bound scope; PlanScan rejects a forged or regressed baseline against the selected snapshot before any update. Composition holds the already-admitted source and its trusted bound admission ID. A different otherwise-valid Admission with a matching relabelled Scope cannot reuse that source; current admission and bound identity are checked before and after the native read. These consistency checks do not qualify actual credential-installation selection, which remains the joined /37 composition obligation. ObservedAt comes from the trusted explicit clock, not request data. ScanResult completeness describes the endpoint inventory only, not unrequested fields. No new public network/query/wire API or refresh gate is introduced.

## Verify

All rows use offline synthetic fixtures. Named PASS output is mandatory; no test selector match or skipped test is not a pass.


## Pre-mortem and detection

- Source and planner tests pass without joined native mapping: row 1's actual request/result oracle and delegation mutation.
- An omitted body or collection becomes authoritatively empty: rows 1 and 4, presence mutations.
- Partial or error status advances coverage or purges a private canary: row 3 failure flow and actual complete-flag mutation.
- Outer admission masks a bypassable native boundary: row 2 independent lower-scope control.
- Fixture evidence is called persistent/shared ingestion: explicit review-only limitation; /37's full joined persisted row remains owed.

## Evidence

<!-- Independent verifier records exact source/brief and actual fail-first controls. Authoring supplies no implementation or acceptance evidence. -->

Container-netns admission bracket, rows 1, 2, 3, 4, 5 and 7, fail-first against the delivering merge commit (closed witness, verbatim):

Tree-Digest: sha256:19179b2cba9b5a822c9cfdb867bd8fcbf7ae470db462e893cb8805b79cbe1453
Container-Image: sha256:c67baa7a3c8ba3d514128f31340489146525a50c29ebb641a68899c650d354a1
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6927 run=c2220da7b48ba839bacc2235fa8dbd2d15dd5011c778bc9bc7d3e189b1c9b895 source=1a259b85f7b59b39d2d6663c7965a9cc0b1c5e6c brief=docs/streams/forge-neutral/brief-50-join-admitted-incremental-reads-to-mirror-observations.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=c2220da7b48ba839bacc2235fa8dbd2d15dd5011c778bc9bc7d3e189b1c9b895 source=1a259b85f7b59b39d2d6663c7965a9cc0b1c5e6c tree=sha256:19179b2cba9b5a822c9cfdb867bd8fcbf7ae470db462e893cb8805b79cbe1453 witness=sha256:798a26b7fdc197ef92ad571fde27c058e82856f9a88317569e7906a033546239 opened=2026-11-18T16:28:07Z closed=2026-11-18T16:35:58Z before=receipt after=check-verifier

Row 6 (class `check`, git history, host-only) was not run. The host lane `statusgen verifyrun --rows 6 --fail-first --delivering-commit 05c3378fb222` under the verifier Git environment (`GIT_CONFIG_COUNT=0`) refused before any row (exit 2):

> --fail-first: --delivering-commit "05c3378fb22286d4236dd5e2da3da4c16faa76bb" is refused: it cannot be read through the library read path (native discovery/config/shallow environment profile): GIT_CONFIG_COUNT is set in the environment, which selects a native Git profile the library does not qualify; unset it (with any GIT_CONFIG_KEY_<n>/GIT_CONFIG_VALUE_<n> it carries) and re-run

The declared row environment was not altered to get past this refusal (#6851). Row 6 is could-not-run, with no witness.

The container run reports base `unproven` for every selected row. The open bracket provisions the module cache from the head tree only (`Module-Cache:` above). Under `GOPROXY=off`, the base tree's `tools/desk` requirements that differ from head are absent. The runner's module-gap reclassification then treats every non-zero base exit with no captured output as could-not-run. Rows 1–4 and 7 redirect `go test` output to a temporary file, so a red base run is silent by design and is reclassified as well. That includes the `forgeread` rows, whose module has no requirements. No base result in this lane is red or green, so no row holds a fail-first witness.

Supplemental, no credit: the row commands, run verbatim by hand on the host against an export of base `b4badb920569` with network module resolution, gave rows 1, 2, 3, 4 and 7 exit 1 (the named test is absent at base, so the `grep -F` for its PASS line fails) and row 5 exit 0. Row 5 re-runs pre-existing controls, so a witnessed fail-first run is expected to find it green at base and head, which makes it non-discriminating on a brief with `sensitive-data: yes`. Its definition needs review.

Risk-bearing value (`sensitive-data: yes`). Enumerated over the non-test Go in the delivering diff (`forgeread/mirror/{planner,scan,types}.go`, `tools/desk/internal/deskkit/mirroringest.go`) plus the limit row 3's Expect names. Ranked: the failure class at `mirroringest.go:115`; the incomplete watermark at `:209`; the admission binding at `:33,85,126`; the record kinds at `:188,193,195`; reversible bounds `v.Number <= 0` at `:158`, `MaxUpdateBytes int64 = 8 << 20` at `forgeread/adapters/updated.go:11` (pre-existing) and `FormatInt(a.ID, 10)` at `:221`.

RISK-VALUE: DERIVED — failure-class = mirror.Transport ("transport") @ tools/desk/internal/deskkit/mirroringest.go:115 — under the Store contract (`forgeread/mirror/types.go:285-287`), a persisted Permission hold gates retention. A bare 403/404, body cap or transport error cannot tell lost access from an absent or transiently hidden record, so it must not carry that authority. Only an explicit `mirror.ErrPermission` (line 110) may, and the non-authoritative class is the right one.
RISK-VALUE: DERIVED — incomplete watermark = time.Time{} @ tools/desk/internal/deskkit/mirroringest.go:209 — an incomplete walk proves nothing about unseen records. The zero time is the kernel's "no observed bound": it forces a full inventory (`forgeread/mirror/planner.go:17`), and Store must refuse incomplete advancement (`forgeread/mirror/types.go:283-284`). Zero is the only value that advances nothing.
RISK-VALUE: DERIVED — admission binding = exact equality to the non-empty, untrimmed bound admissionID @ tools/desk/internal/deskkit/mirroringest.go:33,85,126 — one admission is bound at construction. Any other ID is refused before the read (85) and again after it (126), so in-flight revocation drops the observations. An empty ID would match an unbound scope.
RISK-VALUE: DERIVED — record kinds = "issue"/"pull-request"/"merge-request" @ tools/desk/internal/deskkit/mirroringest.go:188,193,195 — these must equal the vocabulary the kernel validates per provider and scope (`forgeread/mirror/types.go:24,350`). The kernel refuses any other value.

**VERIFY: BLOCKED** — rows 1, 2, 3, 4, 5 and 7 pass at head under the closed container-netns bracket (named PASS lines, bracket-digest match). No row holds a fail-first witness: every container base result is `unproven` (the head-only module cache under `GOPROXY=off`), and row 6's host lane is refused under the verifier Git environment (#6851). No delivered behaviour was observed failing. The supplemental base probe (no credit) shows row 5 non-discriminating, so its definition needs review before closure.

## Review

Gate human. Review actual scope and field-presence flow; maintain the original parent acceptance and activation gates. The pure mapper may be qualified before any SQL, execution or serving capability exists.
