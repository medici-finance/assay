---
brief: "assay:assay:review-profiles:01"
title: "Freeze assessment contracts and the offline replay kit"
why: "A specialist review cannot be calibrated or replayed if its evidence, assumptions and cost are lost. Freeze one local contract before extending prompts or dispatch."
wave: 0
depends: []
unblocks: ["review-profiles/02", "review-profiles/03"]
effort: "M"
gate: "model"
risk: {"regulatory": "no", "customer": "no", "irreversible": "no", "sensitive-data": "no"}
issues: []
schema: "brief-v2"
version: 2
id: "2f4a3639-7582-4c7d-8c2e-a4a0f5946ded"
authored: "2026-10-15 by review profile authoring"
sources: ["docs/streams/review-profiles/spec.md", "freshness-checked 2026-10-15 @ 7d52be61b66cb81f5ad2ab7e1d250747a6f125de"]
exec-tier: "strong"
exec-tier-why: "Cross-profile evidence, algorithm and authority judgments require the applicable contracts and negative controls."
domain: "complicated"
outcome: "none"
consumers: ["spec/review-assessment-v1.md: follow-up review-profiles/01", "schemas/review-assessment-v1.json: follow-up review-profiles/01", "tools/desk/internal/reviewprofile/contract.go: follow-up review-profiles/01", "tools/desk/internal/reviewprofile/contract_test.go: follow-up review-profiles/01", "tools/desk/internal/reviewprofile/testdata/: follow-up review-profiles/01"]
---

# Brief 01 — Freeze assessment contracts and the offline replay kit

## Context

files: `spec/review-assessment-v1.md` (planned), `schemas/review-assessment-v1.json` (planned), `tools/desk/internal/reviewprofile/contract.go` (planned), `tools/desk/internal/reviewprofile/contract_test.go` (planned), `tools/desk/internal/reviewprofile/testdata/` (planned) — New profile, calibration and operations files are planned deliverables; existing desk owners remain controlling.

facts:
- At the pinned main there are four review lanes, existing advisory design-fit and architectural fitness tests; no calibrated performance/architecture routing policy exists.
- Review finding identity, scope and rounds retain their existing owner; required acceptance evidence and budget accounting do not depend on optional telemetry.
- This brief implements only its Task; the profile spec is the plan of record, and actual model/data use requires a permitted scoped budget.

layering: pure assessment contracts/evaluation in tools/desk/internal/reviewprofile; deskkit and existing commands adapt inputs/effects. No controller, credential store, general service or parallel finding ledger. Task and Verify exercise that boundary.

design-fit:
  owner: existing review/policy and continuing-operations meanings; reviewprofile owns only assessment validation/evaluation
  contract: none — register the bounded assessment extension in review-profiles/01 without cloning existing owners
  retires: []
  weight: verbs +0; flags +0 until concrete adapter design; refusals +0 authoritative policy; rule-text increases by the bounded profile definition
  why-add: Two requested assessment perspectives need explicit evidence and calibration; extend existing owners instead of adding standing services or unconditional lanes. Measure actual adapter weight at implementation.

## Read first

Read [the controlling spec](spec.md), [the plan](README.md), `tools/desk/internal/deskkit/reviewlanes.go`, `docs/streams/desk-supervision/review-finding-v1.md`, `docs/streams/desk-supervision/brief-20-review-scope-and-first-pass.md`, and the exact consumer paths above where already present. Refresh source/claims at pickup; planned paths are not existing capabilities.

## Ground rules

- Own isolated branch and draft PR; no main push, merge, workflow dispatch or live infrastructure contact.
- Use synthetic/public fixtures unless an explicit source/provider grant permits more. No live activation follows from this brief alone.
- Preserve correctness/security obligations and independent verification; stop at implemented.
- Missing information is explicit; do not convert unknown into zero or approval.

## Task

1. Define the versioned assessment envelope and context manifest described in the controlling spec. Keep exact base/head, contract and approved-architecture revisions, migration stage, source scope/freshness, applicability, profile/model/prompt/router/workload versions and finding references. Do not clone review-finding-v1 or run-record authority.

2. Implement pure validation and a local, offline fixture packet/replay format. Keep findings/evidence separate from optional resource observations. Design-opportunity, measured result, explicit-budget violation and unknown must be distinguishable; architecture direction is advances/preserves/moves-away/cannot-assess with reasons.

3. Freeze synthetic positive, negative and legitimate-transition fixtures, trusted benchmark definitions and independent expected results. Withhold labels and later repairs from reviewer packets. Add mutation cases for missing/wrong candidate, contract, scope, profile version and unsupported input.

4. Register the assessment meaning and adapter consumers in docs/contracts.md. Define explicit compatibility/refusal for unsupported required fields. No database, cell controller, model request or telemetry source is needed for local validation.

## Interface contract

Versioned, scoped inputs and exact source revisions → explained assessment with evidence, alternatives, coverage and resource provenance. Existing runtime, finding and acceptance owners retain authority. See Task for the exact producer/consumer seam this brief delivers.

## Verify

The named tests below are implementation deliverables, not claims that they exist today. Each must contain positive, negative and flow assertions described in Task; an empty test selection is not a pass.

| # | Class | Command | Expect |
|---|---|---|---|
| 1 | check:ci +flow | `(cd tools/desk && o=$(mktemp) && trap 'rm -f "$o"' 0 && go test -count=1 -v -run '^TestAssessmentContract$' ./internal/reviewprofile > "$o" && grep -F -- '--- PASS: TestAssessmentContract ' "$o")` | Wrong subject/contract and absent required evidence are rejected; unknown optional usage stays unknown; clean fixture round-trips offline. |
| 2 | check:ci | `cd tools/desk && go test -count=1 ./internal/arch ./internal/deskkit` | Existing ownership, dependency, scope and finding tests remain green; do not weaken controls to pass. |
| 3 | check:ci +dereference | `o=$(mktemp) && statusgen --root . --consumers --brief review-profiles/01 --delivery 8aab45ce2471ddf4d8962b01e356151a880a3876 --base bc9152af379ff17faf38c8b9869f9bb2f33661e4 > "$o" 2>&1; s=$?; tail -n 12 "$o"; test $s -eq 0 && grep -q -F -e ", 0 disproved," "$o"` | exit 0; no routing claim disproved over the delivered change. Claim, as first written: the brief's routing claims are corroborated against the implementation diff, including each changed consumer. |

## Acceptance amendment — 2026-12-25 (version 2)

Version 2 changes the cells named below. Row order, classes, shells and the Evidence record are
unchanged. Each new check passes on main and was seen to fail when what it covers is wrong.

- **Row 3 (Command+Expect).** The check compared against a moving base; it now names the delivered commit and its parent, so it proves this change carried the sites it claims.

## Definition of done

All Task cases are demonstrated through the Verify tests and a reproducible local record with source versions, actual cost/coverage and unresolved limits. Runtime claims require observed evidence. No profile promotion or cadence activation is inferred.

## Evidence

Independent verifier appends evidence after implementation; none is claimed by authoring.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `(cd tools/desk && o=$(mktemp) && trap 'rm -f "$o"' 0 && go test -count=1 -v -run '^TestAssessmentContract$' ./internal/reviewprofile > "$o" && grep -F -- '--- PASS: TestAssessmentContract ' "$o")` | pass exit=0 sandbox=container-netns | sha256:b7d0e8e2bcba | 2026-12-16 | assay-verifier-app[bot] @ 265acf69f983 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test -count=1 ./internal/arch ./internal/deskkit` | fail exit=1 sandbox=container-netns | sha256:5516099a30f5 | 2026-12-16 | assay-verifier-app[bot] @ 265acf69f983 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `statusgen --root . --consumers --brief review-profiles/01` | pass exit=0 sandbox=container-netns | sha256:c1bf75dce9f5 | 2026-12-16 | assay-verifier-app[bot] @ 265acf69f983 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:9ef74242b4736fe75fe315aea6cc8ab7afe78b51a5fd0b4d31b5b65188aedc25
Container-Image: sha256:76763eba817411284ea7a54d2b773d67753743150ef38a212cc4e6fd1347e88c
Module-Cache: sha256:3c2a7f823efd8df887d5141dbbccf5a698b4f70a6e36342f82bb8cd7269fb1ed
Verification-Attestation: medici-finance/assay#9092 run=663e4cb632d123df1d7d6c2a3237dfd50d4846fe70d0fd1652e9618b9feba7b6 source=265acf69f9833ab5f4b928da149cbdfbf8a604f3 brief=docs/streams/review-profiles/brief-01-freeze-assessment-contracts-and-the-offline-replay-kit.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=663e4cb632d123df1d7d6c2a3237dfd50d4846fe70d0fd1652e9618b9feba7b6 source=265acf69f9833ab5f4b928da149cbdfbf8a604f3 tree=sha256:9ef74242b4736fe75fe315aea6cc8ab7afe78b51a5fd0b4d31b5b65188aedc25 witness=sha256:69cf16a62cfbcb2429c8194da8af1fdaa405d121d0b1f676c6f3a27b98f306e5 opened=2026-12-16T04:48:18Z closed=2026-12-16T05:02:20Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Envelope: merged main 265acf69f9833ab5f4b928da149cbdfbf8a604f3, detached admitted home, clean before and after. Host: darwin arm64 with OrbStack, installed statusgen and desk-tools v1.0.102, KUBECONFIG=/dev/null, the declared verifier Git environment. Admission (deskdispatch --check-verifier) exit 0 before the first row and again after the Evidence edit. All three rows are check:ci and this host has no unshare sandbox, so they ran in one rule-45 admission bracket: host open with a fresh module cache for the listed Go roots, a roster copy and an admitted git-history directory; then docker run --network none --read-only --cap-drop ALL with no-new-privileges and the default seccomp, the home mounted read-only, a writable GOCACHE outside the home, GOPROXY=off and GOTOOLCHAIN=local, image ghcr.io/medici-finance/verify-runner:v1.0.102@sha256:76763eba8174 (the digest in tools/verify-runner/image.lock at the source); then host close. bracket-digest: verdict=match, span-lines=tree-digest:1,container-image:1,attestation:1. No cluster and no network was reached.

Row 1 passed: TestAssessmentContract ran its offline kit replay against the independent expected results (positive, negative and transition classes), the assessment refusal table (wrong subject revisions, contract source off the contract revision, observation without evidence, unknown usage written as zero, unsupported profile and schema versions), the replay binding refusals (missing or wrong candidate, wrong contract revision, wrong source scope, wrong profile version, unsupported packet and kit schemas), the packet-withholding check, the unknown-usage round trip and the schema-to-reader match. Row 3 passed: the consumers check exited 0 on the delivered routing claims. With no --base or --delivery given, the tool took its delivery from history (merge 8aab45ce2471, pinned to first parent bc9152af379f). It judged all five declared consumer routes against that fixed snapshot, so the lint notice about the default base did not apply to this run (S3). The tool itself states that it judges only consumer routing; row 1 covers the contract implementation.

Row 2 is could-not-run in an admissible lane. In the bracket it exited 1. internal/arch passed, and in internal/deskkit every test passed except TestSharedReadLowerScope, which stopped at its fixture setup: it could not resolve which forge serves the synthetic repository, because no roster ASSAY_REPO_FORGES entry names it and the checkout has no origin remote. The admitted git-history directory is built without remotes by design, so this lane cannot give that test the origin remote it reads. Neither this test nor its subject changed in this brief's delivery. On the host, where the home's origin remote names github.com, the same test passes. The host has no unshare sandbox, so a host run of a check:ci row earns no acceptance credit. Row 2 needs a container lane that supplies the forge mapping, or a test that does not read the ambient origin remote.

Supplemental diagnostics, no acceptance credit:

| # | Command | Expected | Observed | Date | Runner |
|---|---------|----------|----------|------|--------|
| S1 | row 2 command run again in the same pinned image, mounts and network-off flags, with an explicit -timeout 15m, output kept outside the home | locate the failing test | exit 1; internal/arch ok; internal/deskkit FAIL with only TestSharedReadLowerScope failing, at sharedread_test.go line 94 (no forge for the synthetic repository: no ASSAY_REPO_FORGES entry and no origin remote) | 2026-12-16 | assay-verifier-app[bot] @ 265acf69f983 (on-behalf-of human:ian) |
| S2 | go test -count=1 -timeout 5m -v -run '^TestSharedReadLowerScope$' ./internal/deskkit, on the host in tools/desk, GOPROXY=off, with the fresh module cache | isolate the environment dependency | exit 0; --- PASS: TestSharedReadLowerScope | 2026-12-16 | assay-verifier-app[bot] @ 265acf69f983 (on-behalf-of human:ian) |
| S3 | row 3 command run again on the host in the declared verifier Git environment, output kept outside the home | read the routing result behind the witness hash | exit 0; delivery derived from history, base bc9152af379f..8aab45ce2471 (immutable delivered snapshot); CORROBORATED for spec/review-assessment-v1.md, schemas/review-assessment-v1.json, contract.go, contract_test.go and testdata/ (10 paths); summary: 5 corroborated, 0 disproved, 0 unchecked | 2026-12-16 | assay-verifier-app[bot] @ 265acf69f983 (on-behalf-of human:ian) |

Risk-bearing values (gate model; the risk frontmatter is present with every key no, irreversible no). Enumerated over the delivered contract.go, replay.go and the schema:

- RISK-VALUE: DERIVED — hexRevision = ^[0-9a-f]{40}([0-9a-f]{24})?$ @ tools/desk/internal/reviewprofile/contract.go:292 — a full git object name is 40 hex (SHA-1) or 64 hex (SHA-256, 40+24). The spec subject row and the schema revision pattern carry the same bound.
- RISK-VALUE: DERIVED — digestForm = ^sha256:[0-9a-f]{64}$ @ tools/desk/internal/reviewprofile/contract.go:294 — SHA-256 output is 32 bytes, so 64 lowercase hex. The schema manifestDigest pattern matches it.
- RISK-VALUE: DERIVED — localID = ^[a-z0-9][a-z0-9._-]{0,63}$ @ tools/desk/internal/reviewprofile/contract.go:293 — 1 + 63 = 64 characters, matching the spec's "at most 64 characters" and the schema localId pattern. The bound is reversible by a version edit.
- RISK-VALUE: DERIVED — b.Samples < 1 refused @ tools/desk/internal/reviewprofile/contract.go:417 — a benchmark with zero samples measures nothing. The spec reads samples ≥ 1 and the schema has minimum 1.
- RISK-VALUE: DERIVED — *m.Value < 0 refused @ tools/desk/internal/reviewprofile/contract.go:838 — a resource count cannot be negative. The spec requires a non-negative integer and the schema has minimum 0. Unknown stays a separate state and is never zero.
- RISK-VALUE: DERIVED — AuthorityAdvisory = "advisory" @ tools/desk/internal/reviewprofile/contract.go:47 — the spec makes every v1 assessment advisory. Any other value is refused, so an assessment can never act as a blocking verdict.

Attempts: attempt 1, the bracket over rows 1 to 3, from 2026-12-16T04:48:18Z to 2026-12-16T05:02:20Z. Credit could not be checked before landing because the witness file sits outside a work tree. Probes S1 to S3 ran after the bracket closed. They are diagnostics and earn no credit.

**VERIFY: BLOCKED** — rows 1 and 3 pass; row 2 is could-not-run in an admissible lane. TestSharedReadLowerScope needs an origin remote or a roster forge mapping, and the admitted container git history carries neither. The host run of that test passes, which gives no credit.

## Review

Apply the frontmatter gate and existing review scope. Acceptance remains independent of implementation.
