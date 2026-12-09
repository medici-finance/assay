---
brief: assay:assay:graph-execution:44
title: A named consumer starts from a receipt for the producer's landed delivery
why: >-
  A consumer that only needs a producer's landed interface still waits for the producer's full
  verification, and the board cannot say why. A receipt that binds the landed revision and the
  passing contract test to one named consumer lets that consumer start, and shows the exact hold
  and its owner when it cannot.
wave: 1
depends: ["graph-execution/01"]
unblocks: []
effort: L
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
version: 1
id: fc944259-9638-46c7-9b52-5712c2e983bf
authored: 2026-12-08 by assay-desk-app[bot]
exec-tier: strong
exec-tier-why: The rule changes a dependency satisfaction across the board, eligibility and pickup, and must stay exact under stale and mismatched subjects.
domain: complicated
outcome: none
sources:
  - docs/streams/graph-execution/brief-01-eligibility-evaluator.md
  - docs/streams/build-less-brittle/design-delivery-binding.md
  - docs/consumer-delivery-checks.md
  - docs/streams/desk-containers/brief-29-qualify-the-kubernetes-desk-cell-and-operator-recovery-end-to-end.md
  - freshness-checked 2026-12-08 @ a0163c29e9 (origin/main)
consumers:
  - "statusgen/evaluation/eligibility.go: fixed-here"
  - "statusgen/nextup.go: fixed-here"
  - "tools/desk/cmd/deskdispatch/pickup.go: fixed-here"
  - "spec/brief-v1.md: fixed-here"
  - "docs/lifecycle.md: fixed-here"
  - "tools/desk/cmd/deskboard/admission.go: out-of-scope (pickup holds there are milestone-support/10 design work; this brief adds its recheck at pickupAdmit only)"
  - "merge-time delivery bindings: out-of-scope (not implemented; the receipt derives the delivery itself and reads a binding once one exists)"
  - "desk-containers/29 qualification journey: follow-up desk-containers/29 (consumes the receipt, holds and pickup recheck on a real profile)"
---

# Brief 44 — A named consumer starts from a receipt for the producer's landed delivery

## Context

files: statusgen/evaluation/eligibility.go, statusgen/nextup.go, statusgen/briefdelivery.go, statusgen/consumerreceipt.go (planned), tools/desk/cmd/deskdispatch/pickup.go, spec/brief-v1.md, docs/lifecycle.md

facts:
- A `depends:` edge is satisfied only when its target is `done` or `verified`
  (docs/dependency-graph-design.md, "build-dep"; graph-execution/01 owns the evaluator).
  No edge can be satisfied at merge, so a consumer that only needs the producer's landed
  interface waits for the producer's whole Verify table.
- Held briefs are excluded from Next-up (docs/lifecycle.md). Their reasons appear only in
  `statusgen --eligibility`, and the hold record has no owner field. An operator cannot
  see from the board why a consumer waits or who acts next.
- `consumers:` routes readers of a shared value with a fixed-here, follow-up or
  out-of-scope disposition (spec/brief-v1.md). It names no contract test and no allowed
  use. `statusgen --consumers --delivery --base` pins a delivery commit and its first
  parent for a routing check. It is not producer identity (docs/consumer-delivery-checks.md).
- The delivering-PR resolver already exists for model auto-flip (statusgen/briefdelivery.go).
  The merge-time delivery binding in the build-less-brittle/14 design is not implemented.
  Its writer and store are ruled. Its approval semantics are still open. This brief does
  not depend on it: the receipt is derived on demand and stored nowhere.
- `deskdispatch` already runs a pickup assessment before claim (`pickupAdmit` in
  tools/desk/cmd/deskdispatch/pickup.go). milestone-support/10 has an open design for
  typed pickup holds. This brief adds its receipt recheck at that same boundary and
  routes its hold codes to that owner.
- A container pilot showed the gap end to end. Two separate roles took a draft through
  finding, repair and fresh review. After the human merge, a hand-issued receipt let one
  consumer's worker accept pickup. Nothing on the board explained the wait before it, and
  the run stopped at dispatch, so the consumer never ran a test against the delivery.

layering: statusgen owns the receipt and the satisfaction rule as one in-process function.
The board, `statusgen --eligibility` and `deskdispatch` pickup call it. No daemon, store,
queue or new forge permission is added.

design-fit:
  owner: "statusgen eligibility evaluator (graph-execution/01)"
  contract: S-eligibility
  retires: ["hand-issued consumer receipts", "reading pod or worker logs to learn why a dependent brief waits"]
  weight: "New binaries 0; new services 0; one frontmatter key, one read-only verb, one board section, five typed hold codes."
  why-add: "Satisfaction belongs in the eligibility owner. A separate controller or stored receipt would be a second owner of whether work may start. Waiting for full verification was considered, and it is what consumers do today."

single-point-of-failure: a wrong receipt starts the wrong work. The pickup recheck, the claim and the consumer's own CI and review still refuse at their own boundaries.

## Read first

- spec/brief-v1.md (`depends:`, `gates:`, `consumers:`)
- docs/dependency-graph-design.md and docs/lifecycle.md (eligibility and Next-up)
- docs/consumer-delivery-checks.md (delivery and first-parent pins)
- docs/streams/build-less-brittle/design-delivery-binding.md ("Recommended design")
- tools/desk/cmd/deskdispatch/pickup.go

## Ground rules

- NEVER git push, trigger workflows or run mutating infrastructure commands. Commit only per
  the task instructions.
- Stop at `implemented`. A different, non-implementing identity sets verified and done.
- If anything is unclear or contradicts repository state, report NEEDS_CONTEXT. Do not guess.
- Never let a receipt satisfy anything except the one `depends:` edge it names.

## Roles

The worker builds, tests and repairs on its own PR. An independent reviewer judges the
current head against the recorded base, and a new head or base needs a fresh review. The
controller reads CI and review state. For an enrolled PR it asks the authorized worker
identity to mark the PR ready. The controller holds no worker credential and never marks
ready itself. The driver merges. This brief changes none of these roles. It adds the step
after the merge: a derived receipt that one named consumer's pickup checks.

## Task

1. **Producer declaration.** Add an optional `handoffs:` frontmatter key to spec/brief-v1.md.
   Each entry names one `consumer:` (a typed brief id), `needs:` (one line: what the consumer
   builds on) and `contract:` (the producer Verify row number that proves it). Lint refuses
   an entry whose consumer does not `depends:` on the producer, or whose contract row does not
   exist. A producer without `handoffs:` keeps today's semantics.
2. **Receipt.** Add a read-only `statusgen receipt --producer <id> --consumer <id> [--json]`
   (planned). It derives a `consumer-receipt-v1` record from the existing delivering-PR
   resolver. The record holds:
   - the producer id and `version:`, and the consumer id and `needs:`;
   - the delivering PR, the mainline first-parent landing commit and that commit's first parent;
   - the contract row and the identity and result of the check run at the landing commit;
   - the main head it was derived against, and a digest of the fields above.

   It writes nothing. When the build-less-brittle delivery binding exists, it reads the
   binding first and keeps the same output.
3. **Satisfaction.** In the eligibility evaluator, a `depends:` edge whose target declares a
   handoff to this consumer is satisfied by a valid receipt even before the target is
   `verified`. Otherwise the edge is held with exactly one code and owner:

   | Hold code | Owner |
   |---|---|
   | `awaiting-delivery` | the producer's worker |
   | `awaiting-contract-run` | main CI at the landing commit |
   | `contract-failed` | the producer's repair, through the existing verifier blocker route |
   | `receipt-stale` | the producer, after a version bump, revert or later delivery |
   | `receipt-wrong-consumer` | the producer's author, who corrects `handoffs:` |

   could-not-check never satisfies an edge.

   Every other `depends:` edge, every `gates:` entry, a `gate: human` decision, milestone
   holds and every release gate are evaluated exactly as before. A receipt never satisfies a
   release gate. A producer's pending release qualification does not hold the consumer.
4. **Pickup.** Before claim, `pickupAdmit` recomputes each receipt that admitted the consumer
   against current main. A receipt that is no longer the current one, or that names another
   consumer, holds pickup with its hold code and creates no claim. Admitted pickup prints the
   receipt digest, landing commit and contract result once, and records the digest in the
   dispatch record. The consumer's first test runs against the landing commit.
5. **Board.** Add a generated "Waiting on a delivery" section to STATUS.md and the same rows to
   `statusgen --eligibility`. It lists each consumer held or admitted by a handoff edge: the
   consumer, producer, receipt digest and landing commit or the hold code, the owner, and the
   next act. A consumer admitted by a receipt appears in Next-up with the receipt digest.
6. **Docs.** Update docs/lifecycle.md and docs/dependency-graph-design.md with the handoff
   edge. Show it as an extra satisfaction path for one edge, not a new lifecycle state.

## Stage assignment and failure classes

Each obligation runs at the earliest stage that can prove it. A failure before merge holds
only the PR. After merge, a failure holds a named consumer, belongs in daily system checks,
or holds release.

| Obligation | Earliest stage | A failure holds |
|---|---|---|
| This brief's rows 1 to 5 (receipt, holds, eligibility, pickup replay, board) | PR CI, offline fixtures | the PR |
| A producer's handoff `contract:` row at the landing commit | main CI on the landing commit | that named consumer only |
| Receipt still current at pickup | consumer pickup | that named consumer only |
| The consumer's first test against the landing commit | consumer worker, after pickup | that consumer's PR; a producer defect goes to the producer's repair route |
| This brief's row 6 and desk-containers/29 row 5 (consumer routing on the landed delivery) | main CI after merge | daily system check |
| desk-containers/12 row 11 (two separated roles, idle tick makes no model call) | PR CI; then rerun daily | the PR; afterwards daily system check |
| graph-execution/25 row 6 (fresh review on a new head or base) | PR CI | the PR |
| desk-containers/29 row W1 (offline worker-to-reviewer-to-consumer journey) | PR CI; then each release candidate | the PR; afterwards release |
| desk-containers/29 row 4 (the same journey on the authorized profile) | release qualification | release, never a consumer |
| Credential, fixture or profile drift in the container roles | daily system check | neither, until it fails a stage above |

## Interface contract

`consumer-receipt-v1` is JSON with the fields in Task 2 and a `digest`. Hold codes are the
five in Task 3. Both are additive: a tree without `handoffs:` renders and evaluates
byte-identically to today.

## Verify

| # | Class | Command | Expect |
|---|---|---|---|
| 1 | check:ci +flow +mutation | `(cd statusgen && o=$(mktemp) && trap 'rm -f "$o"' 0 && GOWORK=off go test -count=1 -v -run '^TestConsumerReceiptDerive$' ./... > "$o" && grep -q -- '--- PASS: TestConsumerReceiptDerive' "$o")` | exit 0. A fixture repository with a merge commit yields one receipt naming the landing commit, its first parent, the delivering PR and the passing contract check. Comparing the landing commit without its first parent makes the test fail. |
| 2 | check:ci +flow +mutation | `(cd statusgen && o=$(mktemp) && trap 'rm -f "$o"' 0 && GOWORK=off go test -count=1 -v -run '^TestConsumerReceiptHolds$' ./... > "$o" && grep -q -- '--- PASS: TestConsumerReceiptHolds' "$o")` | exit 0. Each case yields one hold code and its owner: no delivery, contract not run, contract failed, producer version bumped, delivery reverted, later delivery, other consumer, unreadable forge (could-not-check). An unrelated pending release check on the producer leaves the consumer admitted. Accepting any consumer id makes the test fail. |
| 3 | check:ci +flow +mutation | `(cd statusgen && o=$(mktemp) && trap 'rm -f "$o"' 0 && GOWORK=off go test -count=1 -v -run '^TestEligibilityHandoffEdge$' ./... > "$o" && grep -q -- '--- PASS: TestEligibilityHandoffEdge' "$o")` | exit 0. An edge without a handoff still waits for verified. An edge with a valid receipt is satisfied. A second unsatisfied edge, a `gates:` entry or an undecided human gate still hold the consumer. Letting a receipt satisfy a release gate makes the test fail. |
| 4 | check:ci +flow +mutation | `(cd tools/desk && o=$(mktemp) && trap 'rm -f "$o"' 0 && GOWORK=off go test -count=1 -v -run '^TestPickupRechecksReceipt$' ./cmd/deskdispatch/ > "$o" && grep -q -- '--- PASS: TestPickupRechecksReceipt' "$o")` | exit 0. A replay runs in order: waiting, receipt, pickup, first consumer test against the landing commit. A receipt made stale between snapshot and pickup, or one naming another consumer, holds pickup with no claim. Skipping the recheck makes the test fail. |
| 5 | check:ci +flow +dereference | `(cd statusgen && o=$(mktemp) && trap 'rm -f "$o"' 0 && GOWORK=off go test -count=1 -v -run '^TestBoardDeliveryWaits$' ./... > "$o" && grep -q -- '--- PASS: TestBoardDeliveryWaits' "$o")` | exit 0. The golden STATUS.md shows each waiting consumer with either the receipt digest and landing commit or the hold code and owner. A tree without `handoffs:` renders byte-identically to the pre-change golden. |
| 6 | check:ci +flow | `statusgen --root . --consumers --brief graph-execution/44 --delivery "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA"` | exit 0; every fixed-here entry is touched by the delivery and every follow-up names an existing brief |

## Pre-mortem and dispatch check

- A receipt is trusted beyond its edge: row 3 pins that it satisfies one `depends:` edge only.
- The board says ready while pickup refuses: both call the same function, and row 4 replays the
  divergence.
- Work starts on a reverted delivery: row 2 covers the revert and later-delivery cases.

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

## Review
Gate: model (from frontmatter — all four risk answers no). Reviewer records verdict + date in the stream README table.
