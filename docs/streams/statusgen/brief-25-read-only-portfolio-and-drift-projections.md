---
brief: assay:assay:statusgen:25
title: Read-only portfolio and drift projections
why: "Users need one trustworthy view of product, work and investment drift instead of separate dashboards calculating conflicting answers."
wave: 4
depends: ["statusgen/23", "statusgen/24", "continuing-operations/02"]
unblocks: []
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
version: 1
authored: 2026-10-13 by statusgen newbrief
sources:
  - docs/proposals/non-ci-architecture/26-product-intent-and-portfolio.md
  - docs/proposals/non-ci-architecture/11-target-architecture.md
  - freshness-checked 2026-10-13 @ d484dd5df24f2aa8d557dafce41687b38173f227
exec-tier: strong
exec-tier-why: Cross-contract identity, compatibility and evidence semantics require design and consumer reasoning.
domain: complicated
outcome: none
id: 5cec2f6f-26ad-4cd1-aee2-56133468a7b1
consumers:
  - "statusgen/portfolio.go, statusgen/main.go, schemas/portfolio-view-v1.json: follow-up statusgen/25"
  - "public API and cockpit: out-of-scope (R7's `cell-api` owner stream is named in the amendment manifest; its scaffolding and serving brief are still owed; consume this API without recomputation)"
  - "adopter live trial: out-of-scope (owner must select area, burden bound and activation independently)"
files:
    - statusgen/portfolio/
    - statusgen/portfolio.go
    - statusgen/main.go
    - schemas/portfolio-view-v1.json
    - docs/portfolio-views.md
    - statusgen/testdata/portfolio/
    - docs/contracts.md
    - changelog/statusgen-25-portfolio.md
checks:
  - id: "1"
    class: ci
    tags: [flow, mutation]
    run: '(cd statusgen && check_output=$(mktemp) && trap ''rm -f "$check_output"'' 0 && GOWORK=off go test -count=1 -v -run "^TestPortfolioProjectionJourney$" . > "$check_output" && grep -F -- "--- PASS: TestPortfolioProjectionJourney " "$check_output")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS; actual CLI composes target change, compatible disposition, 5/2 allocation divergence and due observation without changing dispatch or completion; mutation: renderer recomputes a target'
  - id: "2"
    class: ci
    tags: [flow, mutation]
    run: '(cd statusgen && check_output=$(mktemp) && trap ''rm -f "$check_output"'' 0 && GOWORK=off go test -count=1 -v -run "^TestPortfolioProjectionVisibility$" ./portfolio/ > "$check_output" && grep -F -- "--- PASS: TestPortfolioProjectionVisibility " "$check_output")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS; source filtering precedes counts and shared-subject joins; unauthorized input leaks no hidden total; mutation: filter only final rows'
  - id: "3"
    class: ci
    tags: [flow, mutation]
    run: '(cd statusgen && check_output=$(mktemp) && trap ''rm -f "$check_output"'' 0 && GOWORK=off go test -count=1 -v -run "^TestPortfolioProjectionWireParity$" . > "$check_output" && grep -F -- "--- PASS: TestPortfolioProjectionWireParity " "$check_output")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS; pure result, actual CLI JSON and schema agree on revisions/unknowns, including missing producer; mutation: flatten unknown to zero'
  - id: "4"
    class: ci
    tags: [flow, mutation]
    run: '(cd statusgen && check_output=$(mktemp) && trap ''rm -f "$check_output"'' 0 && GOWORK=off go test -count=1 -v -run "^TestPortfolioProjectionNoEffects$" ./portfolio/ > "$check_output" && grep -F -- "--- PASS: TestPortfolioProjectionNoEffects " "$check_output")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS; hostile effect adapter remains unused for every projection path and input/output snapshots remain unchanged; mutation: publish a proposed policy'
  - id: F2
    class: model
    target: 'Do checks 1, 2, 3 and 4 catch the faults that their words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check 1: mutation: renderer recomputes a target. Check 2: mutation: filter only final rows. Check 3: mutation: flatten unknown to zero. Check 4: mutation: publish a proposed policy. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
---

# Brief 25 — Read-only portfolio and drift projections

## Context

files: `statusgen/portfolio/`, `statusgen/portfolio.go` (planned), `statusgen/main.go`, `schemas/portfolio-view-v1.json` (planned), `docs/portfolio-views.md` (planned), `statusgen/testdata/portfolio/`, `docs/contracts.md`; `changelog/statusgen-25-portfolio.md` (planned).

facts (d484dd5df, 13 October 2026; the R7 line refreshed against main after PR #2890):
- operations/02 supplies obligations. The code of /23 (product binding) and /24 (capacity) left with the
  statusgen rebuild on 25 December 2026; their formats stay (`schemas/product-intent-v1.json`,
  `spec/portfolio-measurement-v1.md`). This brief builds both evaluators, to those formats.
- R7 public serving/cockpit ownership is the `cell-api` stream (named in the amendment manifest; ratified with PR #2890, merged); its scaffolding and serving brief are still owed. This slice supplies the pure consumer API.
- The operations prerequisites remain parked until explicitly admitted; a dashboard is not the first unblocking move.

layering: pure typed records/evaluators in `statusgen/portfolio`; filesystem and CLI adapters remain outside the package. No network, credentials, scheduler or runtime database. The flow and boundary fixtures below enforce this separation.

single-point-of-failure: an incorrect record interpretation could create a false alignment or completion claim; schema/record validation and independently supplied source/approval/coverage fixtures exercise different failure inputs, while existing admission and publication controls remain outside this read-only capability.

design-fit:
  owner: statusgen/portfolio
  contract: portfolio-view-v1 (planned extension; register its semantic owner in docs/contracts.md)
  retires: []
  weight: "one bounded contract/evaluation capability; no new service, scheduler or dispatch authority"
  why-add: "Existing records do not carry this meaning; extend their owning contracts rather than adding an independent product-state system."

## Read first

- `docs/proposals/non-ci-architecture/26-product-intent-and-portfolio.md` — exact record semantics, boundaries and owner mapping.
- `spec/registers-v1.md`, `spec/brief-v1.md` and the declared dependency briefs.
- `docs/streams/continuing-operations/spec.md` for operational identity and impact ownership.

## Ground rules

- CLI built on the desktools-v2 Cobra/Viper foundation (desktools-v2 cli-contract.md §7): every new command, verb or launcher this brief adds uses that shared foundation (added 2026-10-18).
- Isolated branch and draft PR; no merge, release or activation.
- Synthetic offline inputs only; no collection from real transcripts or production systems.
- Preserve existing records and populated Evidence; stop at implemented for independent verification.
- Named tests and planned interfaces below must be delivered; they are not current commands claimed to pass.

## Task

1. Compose separate views for product condition, architecture conformance references, product binding mismatch, allocation divergence and observation expiry. Include subject/revision, policy/window, provenance, coverage and responsible owner; missing architecture evidence stays unknown. Write one evaluator for product binding and one for capacity in `statusgen/portfolio`; take obligations from operations/02. No view repeats their arithmetic or takes over their authority.
2. Expose a pure BuildView-style API and thin offline statusgen portfolio --snapshot DIR --as-of TIME --json adapter with a versioned wire schema. Filter source visibility before joins/counts and scope cache/digest identity to the admitted source set; no provider reads, effects or live policy changes.
3. Add a synthetic end-to-end journey and CLI/schema parity fixtures, plus consumer documentation for future R7/adopter clients. Report a missing supported producer as unavailable; never implement a fallback in a renderer. Include a manual shadow exercise and stop criteria for burden and missing obligations, without selecting an adopter pilot or activating a recurring process.

## Interface contract

Input: approved/observed snapshots from prerequisite contracts, authorized source scope and explicit as-of. Output: portable portfolio-view-v1 with five separate drift dimensions and coverage. Offline CLI and future service share the same evaluator; no new dispatch path.

## Verify

Run from the repository root after implementation. Each named test asserts the stated
behavior and includes the specified failing mutation. A missing test/package or absent
named PASS fails the row; do not substitute a skipped or zero-test run.


## Evidence

<!-- Independent verifier records subject revision, command, exit, named result and environment. No implementation or execution evidence is asserted here. -->

## Review

Gate: model; all risk answers no because this slice processes synthetic/explicit offline
snapshots and makes no live policy, publication or deployment change. Review semantic
compatibility and the real consumer flow; later live integration derives its own risk gate.
