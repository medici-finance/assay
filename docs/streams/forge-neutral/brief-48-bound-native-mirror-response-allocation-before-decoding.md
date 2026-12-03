---
brief: assay:assay:forge-neutral:48
title: Bound native mirror response allocation before decoding
why: "One native response can allocate before the existing aggregate 8 MiB guard runs. Bound admitted mirror responses before buffering or SDK decoding, once for both providers."
wave: 3
depends: ["forge-neutral/47"]
unblocks: ["forge-neutral/37", "forge-neutral/50", "forge-neutral/53"]
split-from: forge-neutral/37
effort: M
gate: human
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}
gate-why: "Admitted private forge reads cross this native response boundary. Human acceptance must demonstrate early bounds preserve scope, credential custody, redirects and uncertainty on both success and SDK error paths."
decision-trigger: spec
decision-issue: 5384
ruling: "https://github.com/medici-finance/assay/issues/5384#issuecomment-6923691729"
design: DR-forge-neutral-48
issues: []
schema: brief-v2
version: 3
outcome: none
id: 894ac034-2261-4f1c-945e-7d18d83ff68b
authored: 2026-11-03 by statusgen newbrief
sources:
  - "freshness-checked 2026-11-03 @ 438310c23194b20a5cb1ceba998fb6b42b30bf0f; F-mapper-owner routing repair from PR #5397 and implementation PR #5406"
  - docs/streams/forge-neutral/brief-37-scoped-forge-mirror-with-persisted-freshness-coverage-and-polling-repair.md
  - docs/streams/forge-neutral/brief-47-admitted-incremental-forge-readers-for-mirror-ingestion.md
  - docs/streams/decisions/DR-forge-library.md
  - docs/go-engineering.md
  - "freshness-checked 2026-11-03 against App-fetched main 678d7ea5feccd434daddc65741aec34f7d258679"
exec-tier: strong
exec-tier-why: "SDK success and error decoding may allocate before an apparent caller guard; only native-path evidence with aggregate accounting bypassed distinguishes the two."
domain: complicated
consumers:
  - "tools/desk/internal/deskkit/forge_response_bounds.go, forge_response_bounds_test.go: fixed-here (shared early native bound and both provider controls)"
  - "tools/desk/internal/deskkit/mirrorsource.go: fixed-here (exactly two enumerated operations consume private bounded native access)"
  - "tools/desk/internal/deskkit/forge_github.go, forge_gitlab.go, sharedread.go: out-of-scope (reuse existing SDK page readers and lower scope checks unchanged; bound their private upstream transports)"
  - "forgeread/README.md: fixed-here"
  - "docs/contracts.md: fixed-here (register the native response bound and its weight)"
  - "tools/desk/internal/deskkit/mirroringest.go and source-only native-bound failure mapping: follow-up forge-neutral/50"
  - "workflow/store/ and persisted joined-watermark failure flow: follow-up forge-neutral/37 (consume /50 mapper and this native bound; retain joined PostgreSQL proof)"
  - "forgeclient/: follow-up desktools-v2/75 (relocate this implementation if present)"
  - "statusgen/: out-of-scope (no reader cutover or import change)"
---

# Brief 48 — Bound native mirror response allocation before decoding

## Context
files:
- `tools/desk/internal/deskkit/forge_response_bounds.go`
- `tools/desk/internal/deskkit/forge_response_bounds_test.go`
- `tools/desk/internal/deskkit/forge_github.go`
- `tools/desk/internal/deskkit/forge_gitlab.go`
- `tools/desk/internal/deskkit/sharedread.go`
- `tools/desk/internal/deskkit/mirrorsource.go`
- `tools/desk/internal/deskkit/mirrorsource_test.go`
- `forgeread/README.md`
- `docs/contracts.md`
- `changelog/native-mirror-response-bound.md`

facts:
- At main 678d7ea5, /47's admitted incremental readers exist; their aggregate 8 MiB payload budget runs after native response allocation.
- GitHub sharedAccess uses doJSONHeader; GitLab uses SDK response decoding. Both success and error paths need the bound.
- WithForgeReadContext privately copies backends and preserves request accounting. Reuse that pattern without changing unrelated operations.
- workflow/store and the joined mapper are absent. These transport tests cannot qualify persisted coverage, coalescing or cutover.

Read first: /37's full current Task and Verify, /47, docs/go-engineering.md, docs/library-first.md and DR-forge-library. Follow implementation-pickup before effects; record source, contracts and continue/adapt/hold on the PR.

## Human decision
Accept the demonstrated mirror-only native response boundary, or hold it for a named correction. Evidence covers both providers, decoded size, error bodies, scope and neighboring operations. Acceptance grants no private-data ingestion, persistent store, listener, credential or activation.

Default if no answer: none — blocks until answered

This gate covers acceptance and activation. Offline implementation and synthetic evidence preparation may proceed before acceptance; no private data is ingested or served.

## Ground rules
- Own isolated worktree and draft PR. No main push, merge, release, workflow dispatch or live infrastructure contact. Fake provider transports and synthetic data only.
- Reuse admitted native clients. No new credential owner, generic request/URL/token interface, environment discovery, CLI, flag, retry loop or network default.
- Keep all 23 /37 Verify Class/Command pairs and obligations. /37 row 23 still requires the joined mapper and persisted-watermark failure path.
- Stop at `implemented` — you do not set verified/done (a different, non-implementing identity does).
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. Enforce at most 8 MiB of JSON bytes per native mirror-page response before full-body buffering or SDK decoding, using one shared implementation for GitHub and GitLab. Count bytes after supported content decoding. Read at most limit plus one detection byte from the decoded body. Content-Length alone is insufficient; include oversized non-2xx/error bodies.
2. Apply only to enumerated mirror page reads, including later conditional variants. Preserve unrelated logs, archives, ordinary reads and writes. Reuse private backend copies, cancellation, scope, no-redirect custody and request accounting.
3. Oversize produces a typed limit/could-not-check result: no successful population, no nonzero ObservedUpTo, no valid truncated prefix and no complete-empty success. Preserve /47's independent aggregate budget.
4. Through both actual native provider paths test below-limit and exact-limit valid populations; oversized valid JSON with known, absent or false lengths, chunking, supported compression expansion and error bodies. Count consumed bytes, close the body and prove cancellation. Direct native-access tests bypass aggregate accounting.
5. Plant and restore a production-path bypass independently for each provider; the named test must fail. Preserve admitted scope, readonly and frozen-surface controls and neighboring non-mirror behavior. Register the guard and its weight in docs/contracts.md; update the README and fragment. Retain the joined row-23 obligation and shared-library relocation owner.

design-fit:
  owner: trusted deskkit native mirror response composition
  contract: "8 MiB decoded JSON bytes per native mirror page before buffering/SDK decoding"
  retires: []
  weight: "verbs 0; flags 0; stores 0; one shared response-bound implementation"
  why-add: "Aggregate accounting cannot prevent one response allocating before its check."

single-point-of-failure: the native body wrapper. Behind it /47 independently refuses aggregate overflow and clears incomplete ObservedUpTo, while /37's future mapper and Store refuse watermark advance on failed scans. These later protections do not substitute for the native bound; test it with aggregate accounting bypassed.

## Verify (executable — no prose-only DoD items)
| # | Class | Command | Expect |
|---|---|---|---|
| 1 | check:ci +flow +mutation | `(cd tools/desk && o=$(mktemp) && trap 'rm -f "$o"' 0 && GOWORK=off go test -count=1 -v -run '^TestMirrorNativeResponseBounds$' ./internal/deskkit/ > "$o" && grep -F -- '--- PASS: TestMirrorNativeResponseBounds ' "$o")` | Both actual native providers cover Task 4 before decode, including errors and compression. Exact-limit valid data succeeds. Oversize has typed limit failure, zero population/ObservedUpTo, at most limit+one decoded bytes consumed and closed body. Independently bypassing either provider's production bound fails. |
| 2 | check:ci +flow +mutation | `(cd tools/desk && o=$(mktemp) && trap 'rm -f "$o"' 0 && GOWORK=off go test -count=1 -v -run '^TestMirrorResponseBoundIsolation$' ./internal/deskkit/ > "$o" && grep -F -- '--- PASS: TestMirrorResponseBoundIsolation ' "$o")` | Direct native access with aggregate accounting bypassed refuses oversized data. Scope refusal makes zero requests, readonly/redirect custody remains, cancellation terminates, attempts count once and neighboring non-mirror operations retain behavior. Removing mirror-only selection fails the neighbor control. |
| 3 | check:ci +flow | `(cd tools/desk && o=$(mktemp) && trap 'rm -f "$o"' 0 && GOWORK=off go test -count=1 -v -run '^TestForgeSurfaceUnchangedByDeskread$' ./internal/deskkit/ > "$o" && grep -F -- '--- PASS: TestForgeSurfaceUnchangedByDeskread ' "$o" && GOWORK=off go test -count=1 -v -run '^TestForgeGitlabCoverage$' ./internal/deskkit/ > "$o" && grep -F -- '--- PASS: TestForgeGitlabCoverage ' "$o")` | Frozen operation set and GitLab inventory remain unchanged. |
| 4 | check:ci | `(cd forgeread && GOWORK=off go test -count=1 ./...)` | Existing offline root, adapters and pure kernel suites pass without new module dependencies. |
| 5 | check +dereference | `statusgen --root . --consumers --brief forge-neutral/48 --base "$(git merge-base refs/remotes/origin/main HEAD)"` | Pre-merge, on the implementing branch: actual fixed-here edits corroborate; follow-ups prove routing only, out-of-scope judgments remain unchecked, could-not-check is never pass. Before post-merge verification, bind this row to the independently established immutable mainline delivery and its first parent using --delivery and --base; do not treat running the branch-relative command on merged main as a pass. This routing check never establishes producer identity by itself. |
## Pre-mortem and detection

- SDK errors allocate before success wrapping: row 1 error-body cases.
- False lengths or compressed wire size evade the bound: row 1 length and expansion cases.
- Aggregate accounting masks an absent native wrapper: row 2 bypass and row 1 provider mutations.
- Global capping changes unrelated operations or duplicates attempts: row 2 neighbor and accounting controls.
- Transport fixtures get called persistent ingestion: review-only boundary; /37 retains its joined row 23 unchanged.

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 5 | `statusgen --root . --consumers --brief forge-neutral/48 --base "$(git merge-base refs/remotes/origin/main HEAD)"` | fail exit=2 | sha256:94dac5291133 | 2026-12-03 | assay-verifier-app[bot] @ 9c64e5c4b4b3 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=9ec2680d0d24 red rc=2 · head=9c64e5c4b4b3 · delivering=6bceac0fa40e |
Verification-Attestation: medici-finance/assay#8155 run=269f4acb89c32142ce2f65601a6e945fdb83f0c367b58a159eb6b097cc921082 source=9c64e5c4b4b37b7293997973b3f1f1504bca91ad brief=docs/streams/forge-neutral/brief-48-bound-native-mirror-response-allocation-before-decoding.md model=claude-opus-5-5 tier=strong

The host row above ran with fail-first bound to the delivery merge 6bceac0fa40e (PR #5387), whose first parent is 9ec2680d0d24. Row 5 exits 2 at head as well as at the base. On merged main the authored command's merge-base is HEAD itself, and statusgen reports "COULD-NOT-CHECK: assay:assay:forge-neutral:48 is not in the diff against 9c64e5c4b4b3, so this run carries no evidence about its claims". The row's own Expect says that branch-relative run on merged main is never a pass and asks for a --delivery/--base binding, which the row does not carry yet. Row 5 is held as could-not-run (check-definition). The rebinding is a Verify-row amendment for the brief's owner, and a pinned row then meets the fail-first limit tracked in #7516 (case 2).

Rows 1 to 4 ran in the container-netns admission bracket on verify-runner v1.0.97, pinned by digest (sha256:06f160b2470a), with fail-first bound to the same delivery and the baseline history imported from the bracket's history pack. The bracket opened at 03:07:00Z and closed at 03:17:01Z on 2026-12-03, and the bracket digest check reports verdict=match. All four rows pass at head (exit 0). At the base, rows 1 to 3 are unproven: the head-bound module cache cannot build the base, because tools/desk/go.mod at the base pins other module versions (for example go-winio v0.6.2 and logr v1.4.3) and the container runs with GOPROXY=off. That lane limit is #7036. Row 4 runs at the base and is green there (rc=0), so it is non-discriminating. The delivery touched no file under forgeread/ other than its README, so the row passes with or without the change. The brief answers risk sensitive-data: yes, which makes every row risk-bearing, so a non-discriminating row 4 is a row-strength check-definition FAIL. An earlier container run without fail-first (opened 03:04:18Z, closed 03:05:34Z, verdict=match, all four rows pass) is superseded by this one and is not landed.

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `(cd tools/desk && o=$(mktemp) && trap 'rm -f "$o"' 0 && GOWORK=off go test -count=1 -v -run '^TestMirrorNativeResponseBounds$' ./internal/deskkit/ > "$o" && grep -F -- '--- PASS: TestMirrorNativeResponseBounds ' "$o")` | pass exit=0 sandbox=container-netns | sha256:79827fa9bfee | 2026-12-03 | assay-verifier-app[bot] @ 9c64e5c4b4b3 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=9ec2680d0d24 unproven · head=9c64e5c4b4b3 |
| 2 | `(cd tools/desk && o=$(mktemp) && trap 'rm -f "$o"' 0 && GOWORK=off go test -count=1 -v -run '^TestMirrorResponseBoundIsolation$' ./internal/deskkit/ > "$o" && grep -F -- '--- PASS: TestMirrorResponseBoundIsolation ' "$o")` | pass exit=0 sandbox=container-netns | sha256:9642db363b64 | 2026-12-03 | assay-verifier-app[bot] @ 9c64e5c4b4b3 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=9ec2680d0d24 unproven · head=9c64e5c4b4b3 |
| 3 | `(cd tools/desk && o=$(mktemp) && trap 'rm -f "$o"' 0 && GOWORK=off go test -count=1 -v -run '^TestForgeSurfaceUnchangedByDeskread$' ./internal/deskkit/ > "$o" && grep -F -- '--- PASS: TestForgeSurfaceUnchangedByDeskread ' "$o" && GOWORK=off go test -count=1 -v -run '^TestForgeGitlabCoverage$' ./internal/deskkit/ > "$o" && grep -F -- '--- PASS: TestForgeGitlabCoverage ' "$o")` | pass exit=0 sandbox=container-netns | sha256:4236598a2bf6 | 2026-12-03 | assay-verifier-app[bot] @ 9c64e5c4b4b3 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=9ec2680d0d24 unproven · head=9c64e5c4b4b3 |
| 4 | `(cd forgeread && GOWORK=off go test -count=1 ./...)` | pass exit=0 sandbox=container-netns | sha256:846cd3fea429 | 2026-12-03 | assay-verifier-app[bot] @ 9c64e5c4b4b3 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=9ec2680d0d24 green rc=0 · head=9c64e5c4b4b3 · delivering=6bceac0fa40e |
Tree-Digest: sha256:61cc16f3194b7503564a30d0f8c8b32dbac0c6176fc5a2dfeddd1e03cdd18113
Container-Image: sha256:06f160b2470ab383e8844c3ab6e4a3851e4970ed0d13319b74d1f351f1f2cc7e
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#8155 run=269f4acb89c32142ce2f65601a6e945fdb83f0c367b58a159eb6b097cc921082 source=9c64e5c4b4b37b7293997973b3f1f1504bca91ad brief=docs/streams/forge-neutral/brief-48-bound-native-mirror-response-allocation-before-decoding.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=269f4acb89c32142ce2f65601a6e945fdb83f0c367b58a159eb6b097cc921082 source=9c64e5c4b4b37b7293997973b3f1f1504bca91ad tree=sha256:61cc16f3194b7503564a30d0f8c8b32dbac0c6176fc5a2dfeddd1e03cdd18113 witness=sha256:f0068790709b37728bb184f63174fedb8d7bdd56f26277ff2ed6f8306c10c6ca opened=2026-12-03T03:07:00Z closed=2026-12-03T03:17:01Z before=receipt after=check-verifier

| # | Command | Expected | Observed | Date | Runner |
|---|---------|----------|----------|------|--------|
| 5 | `statusgen --root . --consumers --brief forge-neutral/48 --base "$(git merge-base refs/remotes/origin/main HEAD)"` | Bind to the mainline delivery and its first parent with --delivery and --base before post-merge verification; a branch-relative check on merged main is never a pass | could-not-run (check-definition). The authored command is branch-relative; on merged main it exits 2 with COULD-NOT-CHECK, at head and at the base. It needs a --delivery/--base Verify-row amendment, then a fresh admitted run | 2026-12-03 | assay-verifier-app[bot] @ 9c64e5c4b4b3 (claude-opus-5-5) (on-behalf-of human:ian) |

Supplemental observations below get no acceptance credit. They were run by hand on the host, or in the same pinned runner image with the network off on scratch copies of the source outside the home, and they discharge no Verify row.

| Probe | Command | Observed | Date | Runner |
|-------|---------|----------|------|--------|
| probe-A (row 5 diagnosis) | statusgen --root . --consumers --brief forge-neutral/48 --delivery <merge 6bceac0fa40e, full id> --base <its first parent 9ec2680d0d24, full id> | exit 0. "summary: 6 corroborated, 0 disproved, 2 unchecked" (the out-of-scope forge adapter judgments and statusgen/ stay unchecked). It also printed "PRODUCER-DELIVERY: COULD-NOT-CHECK" | 2026-12-03 | assay-verifier-app[bot] @ 9c64e5c4b4b3 (claude-opus-5-5) (on-behalf-of human:ian) |
| probe-B (mutation, GitHub mirror bound bypassed) | In the GitHub mirrorAccess, drop the mirror response client; run the row 1 and row 2 tests | Both fail (exit 1). Row 1 GitHub subtests report "overflow lacks typed limit refusal"; row 2 reports that native overflow escaped the bound. Unmodified copy: both pass | 2026-12-03 | assay-verifier-app[bot] @ 9c64e5c4b4b3 (claude-opus-5-5) (on-behalf-of human:ian) |
| probe-C (mutation, GitLab mirror bound bypassed) | The same bypass in the GitLab mirrorAccess | Both fail (exit 1) on the GitLab subtests. Unmodified copy: both pass | 2026-12-03 | assay-verifier-app[bot] @ 9c64e5c4b4b3 (claude-opus-5-5) (on-behalf-of human:ian) |
| probe-D (mutation, cap made global, GitHub) | Wrap the shared GitHub client with the mirror response client instead of the mirror-only copy | Row 1 test still passes; row 2 test fails (exit 1) with "mirror cap changed ordinary native reads" | 2026-12-03 | assay-verifier-app[bot] @ 9c64e5c4b4b3 (claude-opus-5-5) (on-behalf-of human:ian) |
| probe-E (mutation, cap made global, GitLab) | The same global wrap on the GitLab client | Row 1 test still passes; row 2 test fails (exit 1) with "mirror cap changed ordinary native reads" | 2026-12-03 | assay-verifier-app[bot] @ 9c64e5c4b4b3 (claude-opus-5-5) (on-behalf-of human:ian) |

Risk-bearing literals in the delivered bound, ranked by how hard a wrong value is to undo. None of them moves money, a credential or data outside the process. The worst failure is an unbounded native response body buffered before decoding, or a valid page refused.

RISK-VALUE: DERIVED — MaxUpdateBytes = 8 << 20 @ forgeread/adapters/updated.go:11, used as the per-response bound. It is the /47 aggregate walk budget, so a single response larger than it could never fit the aggregate. Bounding there admits every response the aggregate could accept and buffers nothing larger. Probes B and C show the bound is load-bearing.

RISK-VALUE: DERIVED — limit = adapters.MaxUpdateBytes + 1 @ tools/desk/internal/deskkit/forge_response_bounds.go:169, refused when consumed >= limit at line 177. The one detection byte separates an exact-limit body (accepted) from an overflow (refused) while reading at most limit plus one decoded bytes, which is the Task 4 contract that row 1 asserts.

Lower-ranked literals, named without a derivation: the metadata-only remaining-budget limit at line 173 (added by a later change; at the boundary it refuses an exact-remaining body, the conservative direction), the test constant nativeTestLimit = 8 << 20, and the accepted content encodings (gzip and identity) at lines 156 and 163.

**VERIFY: FAIL** — row 4 is non-discriminating: green at base 9ec2680d0d24 and pass at head, under risk sensitive-data: yes, so it is a row-strength check-definition FAIL. Rows 1 to 3 pass at head but are unproven at the base (head-only module cache, #7036). Row 5 could-not-run (check-definition): it needs a --delivery/--base amendment. Rows 1 to 4 pass at head, but none carries a discriminating fail-first proof, so 0 of 5 rows are credited. Status not flipped; gate is human.

## Review
Gate: human. Record the formal review on the PR. Independent Evidence and lifecycle updates use the supported verifier tools; main CI owns generated board rows. Confirm the shared native boundary is early and limited to mirror pages. Persistence, selected retention, SQL constraints, scheduling, coalescing and tool cutover remain /37 and downstream owners.
