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
files:
    - tools/desk/internal/deskkit/forge_response_bounds.go
    - tools/desk/internal/deskkit/forge_response_bounds_test.go
    - tools/desk/internal/deskkit/forge_github.go
    - tools/desk/internal/deskkit/forge_gitlab.go
    - tools/desk/internal/deskkit/sharedread.go
    - tools/desk/internal/deskkit/mirrorsource.go
    - tools/desk/internal/deskkit/mirrorsource_test.go
    - forgeread/README.md
    - docs/contracts.md
    - changelog/native-mirror-response-bound.md
checks:
  - id: "1"
    class: ci
    tags: [flow, mutation]
    run: '(cd tools/desk && o=$(mktemp) && trap ''rm -f "$o"'' 0 && GOWORK=off go test -count=1 -v -run ''^TestMirrorNativeResponseBounds$'' ./internal/deskkit/ > "$o" && grep -E -- ''^ *--- PASS: TestMirrorNativeResponseBounds[ /]'' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestMirrorNativeResponseBounds \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorNativeResponseBounds/github/issues/exact \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorNativeResponseBounds/github/issues/gzip-exact \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorNativeResponseBounds/github/issues/chunked \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorNativeResponseBounds/github/issues/gzip \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorNativeResponseBounds/github/issues/error \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorNativeResponseBounds/github/issues/error-gzip \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorNativeResponseBounds/github/changes/exact \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorNativeResponseBounds/github/changes/gzip-exact \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorNativeResponseBounds/github/changes/chunked \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorNativeResponseBounds/github/changes/gzip \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorNativeResponseBounds/github/changes/error \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorNativeResponseBounds/github/changes/error-gzip \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorNativeResponseBounds/gitlab/issues/exact \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorNativeResponseBounds/gitlab/issues/gzip-exact \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorNativeResponseBounds/gitlab/issues/chunked \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorNativeResponseBounds/gitlab/issues/gzip \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorNativeResponseBounds/gitlab/issues/error \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorNativeResponseBounds/gitlab/issues/error-gzip \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorNativeResponseBounds/gitlab/changes/exact \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorNativeResponseBounds/gitlab/changes/gzip-exact \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorNativeResponseBounds/gitlab/changes/chunked \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorNativeResponseBounds/gitlab/changes/gzip \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorNativeResponseBounds/gitlab/changes/error \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorNativeResponseBounds/gitlab/changes/error-gzip \('}
    text: Both actual native providers cover Task 4 before decode, including errors and compression. Exact-limit valid data succeeds. Oversize has typed limit failure, zero population/ObservedUpTo, at most limit+one decoded bytes consumed and closed body. Independently bypassing either provider's production bound fails.
    unmatched:
      - 'What each case asserts is in the test''s code; its PASS line shows only that the case ran and passed: the bound before decoding on both providers, and the limit-plus-one read.'
      - 'Not run by this command: bypassing either provider''s bound.'
  - id: "2"
    class: ci
    tags: [flow, mutation]
    run: '(cd tools/desk && o=$(mktemp) && trap ''rm -f "$o"'' 0 && GOWORK=off go test -count=1 -v -run ''^TestMirrorResponseBoundIsolation$'' ./internal/deskkit/ > "$o" && grep -E -- ''^ *--- PASS: TestMirrorResponseBoundIsolation[ /]'' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestMirrorResponseBoundIsolation \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorResponseBoundIsolation/github \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorResponseBoundIsolation/gitlab \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMirrorResponseBoundIsolation/gitlab-redirect \('}
    text: Direct native access with aggregate accounting bypassed refuses oversized data. Scope refusal makes zero requests, readonly/redirect custody remains, cancellation terminates, attempts count once and neighboring non-mirror operations retain behavior. Removing mirror-only selection fails the neighbor control.
    unmatched:
      - 'What each case asserts is in the test''s code; its PASS line shows only that the case ran and passed: the direct-access refusal, zero requests on a scope refusal, neighbours unchanged.'
      - 'Not run by this command: removing the mirror-only selection.'
  - id: "3"
    class: ci
    tags: [flow]
    run: '(cd tools/desk && o=$(mktemp) && trap ''rm -f "$o"'' 0 && GOWORK=off go test -count=1 -v -run ''^TestForgeSurfaceUnchangedByDeskread$'' ./internal/deskkit/ > "$o" && grep -F -- ''--- PASS: TestForgeSurfaceUnchangedByDeskread '' "$o" && GOWORK=off go test -count=1 -v -run ''^TestForgeGitlabCoverage$'' ./internal/deskkit/ > "$o" && grep -F -- ''--- PASS: TestForgeGitlabCoverage '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestForgeSurfaceUnchangedByDeskread \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestForgeGitlabCoverage \('}
    text: Frozen operation set and GitLab inventory remain unchanged.
    unmatched:
      - 'Only inside the test, not in its output: the unchanged operation set and inventory.'
  - id: "4"
    class: ci
    run: (cd forgeread && GOWORK=off go test -count=1 ./...)
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^ok\s+\S*/forgeread\s'}
      - {kind: stdout, op: regex, value: '(?m)^ok\s+\S*/forgeread/adapters\s'}
      - {kind: stdout, op: regex, value: '(?m)^ok\s+\S*/forgeread/mirror\s'}
    text: Existing offline root, adapters and pure kernel suites pass without new module dependencies.
    unmatched:
      - 'No new module dependency: compare forgeread/go.mod with the base.'
  - id: "5"
    class: host
    tags: [dereference]
    run: statusgen --root . --consumers --brief forge-neutral/48 --delivery 6bceac0fa40eb78b30e1d69c31050da4691727a0 --base 9ec2680d0d242abd0fc13584feddb1459ddbd634
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^summary: [1-9][0-9]* corroborated, 0 disproved, '}
      - {kind: exit, op: unknown, value: "2"}
    text: 'Pre-merge, on the implementing branch: actual fixed-here edits corroborate; follow-ups prove routing only, out-of-scope judgments remain unchecked, could-not-check is never pass. Before post-merge verification, bind this row to the independently established immutable mainline delivery and its first parent using --delivery and --base; do not treat running the branch-relative command on merged main as a pass. This routing check never establishes producer identity by itself.'
    unmatched:
      - Routes the tool prints as unchecked stay for the reviewer; this proves path routing only.
      - That the merge of pull request 5387 is the delivery was read from the history (it adds the brief's own tests), not established by the check.
  - id: F1
    class: model
    target: 'Do checks 1 and 2 catch the faults that their words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check 1: Independently bypassing either provider''s production bound fails. Check 2: Removing mirror-only selection fails the neighbor control. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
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
## Pre-mortem and detection

- SDK errors allocate before success wrapping: row 1 error-body cases.
- False lengths or compressed wire size evade the bound: row 1 length and expansion cases.
- Aggregate accounting masks an absent native wrapper: row 2 bypass and row 1 provider mutations.
- Global capping changes unrelated operations or duplicates attempts: row 2 neighbor and accounting controls.
- Transport fixtures get called persistent ingestion: review-only boundary; /37 retains its joined row 23 unchanged.

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

Tree-Digest: sha256:887e5bb3632bfb4e748c75a116d9350f1772a9d2d26e9b72e1f6e2c638433e3a
Container-Image: sha256:0355cf391177868757f3fbc408ff97e6e52af8329d53b5f0e2efa6c40becd503
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#8403 run=c7bc32a88bf7a23163b3b7df75b6366a9d58e10ea9d264e0219f08fe14623782 source=76a42880d7402753e595157fde2d17fc79b3b292 brief=docs/streams/forge-neutral/brief-48-bound-native-mirror-response-allocation-before-decoding.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=c7bc32a88bf7a23163b3b7df75b6366a9d58e10ea9d264e0219f08fe14623782 source=76a42880d7402753e595157fde2d17fc79b3b292 tree=sha256:887e5bb3632bfb4e748c75a116d9350f1772a9d2d26e9b72e1f6e2c638433e3a witness=sha256:337de26a664128c0c0e08bcff31ce7f95fdb9487ebd18294aa4682b8493bdff3 opened=2026-12-04T22:20:52Z closed=2026-12-04T22:30:18Z before=receipt after=check-verifier

Verification-Attestation: medici-finance/assay#8403 run=c7bc32a88bf7a23163b3b7df75b6366a9d58e10ea9d264e0219f08fe14623782 source=76a42880d7402753e595157fde2d17fc79b3b292 brief=docs/streams/forge-neutral/brief-48-bound-native-mirror-response-allocation-before-decoding.md model=claude-opus-5-5 tier=strong

**VERIFY: FAIL** — row 4 is non-discriminating: forgeread passes green rc=0 at base 9ec2680d0d24 and at head, and the brief is sensitive-data: yes, so the row is risk-bearing. Rows 1-3 pass at head but are unproven at base. Row 5 exits 2 on merged main. Routed as medici-finance/assay#8409 for check-definition repair. Gate is human; this records Evidence only.

Verifier accounting, one row per original Verify row. Re-derivation found 5 rows from base and 0 author-added. Main 76a42880d740, delivering commit 6bceac0fa40e, first parent 9ec2680d0d24. Rows 1-4 ran inside the closed container-netns admission bracket above (bracket digest verdict=match). Row 5 ran on the host.


Supplemental probes, separately labelled, no acceptance credit (2026-12-04, same runner):

- Row 5, delivery-bound diagnostic: statusgen --root . --consumers --brief forge-neutral/48 --delivery 6bceac0fa40eb78b30e1d69c31050da4691727a0 --base 9ec2680d0d242abd0fc13584feddb1459ddbd634 returned rc=0 with 6 corroborated, 0 disproved and 2 unchecked (both out of scope). PRODUCER-DELIVERY was could-not-check, as the row's Expect anticipates.
- Rows 1-2, planted bypass mutants: two copies of the source were made outside the home. In one, the mirror response client wrapper was removed from the GitHub mirror access path; in the other, from the GitLab path. Both were run in the pinned image with network none and offline modules. Each mutant made rows 1 and 2 fail with exit 1 and "overflow lacks typed limit refusal". The delivered bound is therefore load-bearing on both providers.
- The tests for rows 1-2 do not exist in the base tree; git grep at 9ec2680d0d24 found no match.

Risk-bearing values. The enumeration covered the delivered diff for the native response bound and its tests, plus the bound named in the Deliverables:

- RISK-VALUE: DERIVED — adapters.MaxUpdateBytes = 8 << 20 @ forgeread/adapters/updated.go:11 — this is the per-response decoded JSON cap Task 1 pins at 8 MiB. It reuses the 8 MiB aggregate update budget set by brief /47, so one admitted response can never exceed the aggregate guard behind it. The value is reversible by edit and redeploy.
- RISK-VALUE: DERIVED — limit = adapters.MaxUpdateBytes + 1 @ tools/desk/internal/deskkit/forge_response_bounds.go:169 — the read allows the cap plus one detection byte, so an exact-limit body succeeds and any larger body is refused, with at most limit+1 decoded bytes consumed, as rows 1 and 2 require.
- RISK-VALUE: DERIVED — nativeTestLimit = 8 << 20 @ tools/desk/internal/deskkit/forge_response_bounds_test.go:20 — the test fixture equals the production cap, so the exact-limit and limit+1 cases exercise the shipped boundary.
- Ranked last, reversible, with no derivation needed: the success status window of 200 to 299 at forge_response_bounds.go:103, the gzip and identity encoding allowlist, and the 1024-byte fixture step at forge_response_bounds_test.go:306. Irreversible: no.

Attempts, in order:

1. Container run without a row selector, stopped before any row finished: 0 rows, discarded as superseded.
2. Container rows 1-4: discarded as superseded and re-run to retain base logs.
3. Container rows 1-4 in the closed bracket recorded above.
4. Host row 5, a usage refusal on the base-log path, corrected: 0 rows, discarded as superseded.
5. Host row 5, recorded above.

## Review
Gate: human. Record the formal review on the PR. Independent Evidence and lifecycle updates use the supported verifier tools; main CI owns generated board rows. Confirm the shared native boundary is early and limited to mirror pages. Persistence, selected retention, SQL constraints, scheduling, coalescing and tool cutover remain /37 and downstream owners.
