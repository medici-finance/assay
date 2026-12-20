---
brief: assay:assay:statusgen:51
title: Qualify future evidence for the delivered read-through coordinator
why: >-
  The coordinator and its twelve checks landed together. No earlier table exists to compare
  against, so the verification desk cannot establish which results count. Give this delivery
  a way to earn credit from a newly reviewed definition and a fresh run while preserving the
  original record.
wave: 1
depends: []
unblocks: ["statusgen/53"]
effort: L
gate: human
risk: {regulatory: no, customer: yes, irreversible: no, sensitive-data: no}
gate-why: >-
  Adopters rely on the protected table to prevent self-certification. A false pass could
  qualify a coordinator that handles private data. The driver must confirm the single permitted
  delivery, the independent checks and the refusal cases. This change handles public history
  and synthetic fixtures only.
decision-trigger: creation
decision-issue: 9050
ruling: "https://github.com/medici-finance/assay/issues/9050#issuecomment-7742447448"
design: DR-fn51-adoption
issues: [8340, 8333, 9050]
schema: brief-v2
version: 1
authored: 2026-12-15 by worker-desk
sources:
  - "Implementation scope https://github.com/medici-finance/assay/issues/8340#issuecomment-7737385693"
  - "docs/proposals/forge-neutral-51-acceptance/README.md at a4c7049c53"
  - "Design review A1 and A2 https://github.com/medici-finance/assay/pull/8758#pullrequestreview-6343192537"
  - "docs/protected-paths.md and docs/contracts.md (R-original-table-closure, R-approval-origin-config)"
  - "freshness-checked 2026-12-15 @ 3ae0e959fc (origin/main)"
exec-tier: strong
exec-tier-why: >-
  Git history, independent authority, the admitted runner and every reader that grants
  credit must agree. An error at any boundary can turn a refusal into acceptance.
domain: complicated
outcome: none
consumers:
  - "statusgen/protectedclosure.go, statusgen/acceptancetransition.go and statusgen/acceptanceroutedefinition.go: follow-up statusgen/51 (one protected definition)"
  - "statusgen/verifyrun.go, statusgen/failfirst.go and statusgen/verifyclosure.go: follow-up statusgen/51 (admission, retained results and later credit)"
  - "statusgen/acceptanceadoption.go, statusgen/acceptanceadoption_test.go and statusgen/adoption-mutations.json: follow-up statusgen/51 (new resolver helper and controls)"
  - "docs/protected-paths.md and docs/contracts.md: follow-up statusgen/51 (record format and closure invariant)"
  - "Acceptance route, flip, reconciliation, lint, coverage and board generation: follow-up statusgen/51 (exercise through the shared reader, no separate policy)"
  - "forge-neutral/51 table, adoption record, workflow release pins and verification Evidence: out-of-scope (separate reviewed changes and independent authority required)"
---

# Brief 51 — Qualify future evidence for the delivered read-through coordinator

## Context

files: statusgen/protectedclosure.go, statusgen/acceptancetransition.go, statusgen/acceptanceroutedefinition.go, statusgen/verifyrun.go, statusgen/failfirst.go, statusgen/verifyclosure.go, statusgen/acceptanceadoption.go (new), statusgen/acceptanceadoption_test.go (new), statusgen/adoption-mutations.json (new), docs/protected-paths.md, docs/contracts.md, changelog/statusgen-coordinator-adoption.md

facts:
- At `3ae0e959fc` the only eligible path is `docs/streams/forge-neutral/brief-51-store-injected-mirror-read-through-coordinator-and-shared-refresh-gate-port.md` in `medici-finance/assay`. Read the [reviewed design](../../proposals/forge-neutral-51-acceptance/README.md) for immutable coordinates. Delivery `8d7308e4f8` has first parent and unique merge base `2f2fa9f4bf`. The path is absent there. The delivery contains version 10, blob `a9fc906c78`. Version 12 contains the pinned row 10 from `9799b72920`. Recheck with `git merge-base --all 8d7308e4f8^1 8d7308e4f8^2`, `git ls-tree` at each revision and the first-parent path log. Resolve full IDs from the design, never from a prefix supplied by a caller.
- `protectedAcceptanceFor` in `statusgen/protectedclosure.go` refuses a failed baseline read. `readAcceptanceDefinition` in `statusgen/acceptanceroutedefinition.go` uses this plan and requires an original object ID. Keep the distinction between a historical original and a later prospective definition throughout. No synthetic parent, fabricated original or user-selected fallback.
- `runFailFirstBase` in `statusgen/failfirst.go` can translate a failed command into red. At the real parent, the pinned routing audit refuses to look forward to a descendant and exits 2. That proves no defect. The original twelve rows remain author-added, including after a future successful run.
- On pickup and resume, compare the design, R-original-table-closure, verification domain and decision authority in docs/contracts.md, protected paths, reader inventory in docs/witness-readers.md and the runner against this snapshot. Record revisions, coverage and continue/adapt/hold. Coordinate overlapping acceptance-route and fail-first work before touching shared files. No release or live infrastructure is needed for fixture tests.

design-fit:
  owner: statusgen/protectedclosure.go (protectedAcceptanceFor), shared by planning and credit
  contract: R-original-table-closure in docs/contracts.md, preserving the existing decision resolver and verification domain
  retires: ["the unconditional no-baseline hold for this single delivery once all independent conditions hold"]
  weight: "verbs 0, flags 0, one versioned adoption record, explicit refusal reasons for provenance, authority and witness drift"
  why-add: "A new baseline would require a distinct future delivery. The approved mechanism preserves the actual history and keeps the existing plan as the sole source of credit."
layering: Keep Git and forge reads in the existing adapters. Pass typed facts to one in-package evaluator. The runner consumes its plan and the audit recomputes it from bound inputs. No second evaluator or new authority in the board, worker or client.

## Human decision

The shared cache's read-through coordinator and all twelve checks landed together. Counting the old runs would let the author define success after the fact.
The driver chose the first option for implementation. Record that choice against DR-fn51-adoption and revision 1 of this work item before pickup.
The original results remain uncredited. Before a fresh run can count, the driver must separately approve the exact table, its existing routing amendment and the new declaration check.
The new check can establish that a feature was absent in the original source. It cannot establish that the routing audit would have caught a defect there. A refusal to run proves nothing.

Options:
1. **Limit adoption to the delivered coordinator.** Require three independent human decisions before a new run can count. Keep every past result as recorded.
2. **Keep this delivery held.** Establish an independent baseline first and qualify a distinct future implementation. Downstream users would need a separate decision to switch.

Default if no answer: none — blocks until answered

## Ground rules

- Land this brief before implementation. Keep the real adoption record, row changes, live approvals, reruns, Evidence, release pins and deployment outside the implementation PR. Use synthetic authority and temporary Git repositories in offline tests. Keep fixture identities and commit substitutions behind test-only helpers. Exercise the production entry point with wrong coordinates and prove it cannot select the fixture.
- Stop at implemented. Independent desks own review, verification and readiness. Never rewrite the historical Evidence prefix or change the status of another brief.

## Task

1. Extend the protected plan with an explicit prospective definition. Enter this path only after positive proof that the exact path is absent in the readable, authenticated base tree of the exact delivery. Missing objects, shallow history, ambiguous ancestry, wrong origin, a lookalike delivery or a real baseline cannot use it. Preserve ordinary baseline and transition verdicts. Reuse the existing Git provenance and ruling checks.
2. Define one versioned, reviewed record and its exact canonical approval payload in docs/protected-paths.md. Bind repository, path, delivery, actual base, delivered blob, digest of the delivered Verify section with LF and all other whitespace preserved, and independent review of that exact definition. Recompute all twelve ordered IDs, commands, expectations, environments, classes, shells and obligations from Git. Reject duplicates, unsupported versions, ambiguous encodings, missing review or authority. A comment, flag or Evidence line alone cannot activate it.
3. Corroborate three distinct, ordered, unedited rulings through the existing read-only mapped-human resolver on marked same-repository issues. First bind the record and original digest. Then bind only the pinned row 10 Command at the existing amendment to the record and resulting digest. Finally require independent review and separate approval of the new row 10 control bound to the predecessor, landed amendment and final digest. Derive every intervening change from first-parent history, preserving all other fields and historical Evidence. Refuse gaps, replay, substitutions, unavailable authority or later drift. Hold credit after zero, one or two rulings.
4. Bind a fresh admitted run to that definition, source, release, bracket and verifier after the last approval. Require substantive red at the true parent and green at head for each of the twelve obligations. Retain per-step evidence. For row 10, inspect the confirmed base tree for the production declarations in the design. A missing file in that tree can witness absence. A failed lookup, unreadable object, missing log or the audit's exit 2 is unproven even if a witness says red. Declaration absence establishes only that the feature was missing. At head require both declarations and the unchanged network-off pinned audit with full Git history. Record which step supplied each result.
5. Recompute the binding on every credit read. Append a separate bound run only through the existing verifier path. Preserve historical classifications and bytes. Reject a mixed run, stale approval, changed source, missing row or unsupported reader even when the planning check was bypassed. Exercise the real audit, adjudication, closure, flip, reconciliation, lint, coverage and board entry points. If any needs a new interface outside this scope, hold that change for an explicit amendment. Document the reader and release checks required before actual adoption. Removing prospective authority must withhold credit without erasing history.
6. Update R-original-table-closure and the changelog. Add the tests below with offline repository and forge fixtures exercising production paths. Keep fixture substitution out of production. Include an unmodified positive control and six production mutations, one for each bypass in row 8. Retain existing tests and refusal coverage.

## Threat model

The single point of failure is the plan that supplies both execution and credit. Feed forged run data directly to the later reader as well as testing the planner.

| Failure mode | Caught by |
|---|---|
| Wrong repository, fake history, missing object or an ordinary table enters adoption | 1, 2, 8 |
| A bot, edited approval, skipped link, stale review or changed column grants authority | 2, 3, 8 |
| A tool error supplies red, or the command skips the audit at head | 4, 8 |
| An old witness, partial run or unsupported reader silently counts | 5, 6, 8 |
| The adoption path changes ordinary verdicts or drops prior Evidence | 1, 6, 7 |
| A reader bypasses the plan or an implementation claim names untouched code | 6, 8, 9 |

## Verify

Run from the repository root with a warm offline Go cache. Tests use isolated Git history and stubbed forge responses. Every named case must actually pass. The mutation harness must catch all six changes against production code. For row 9 use the admitted runner with the actual implementation delivery and first parent in full Git history. First confirm the new resolver file is present in the checkout, then run the pinned consumer check. Record each step separately. Missing inputs, a missing test or a history lookup error supplies no substantive failure.

| # | Class | Command | Expect |
|---|-------|---------|--------|
| 1 | check:ci +dereference | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' EXIT && GOWORK=off GOPROXY=off go test -count=1 -v -run '^TestAdoptHistory$' . > "$out" 2>&1 && grep -F -- '--- PASS: TestAdoptHistory ' "$out")` | exit 0, output contains "--- PASS: TestAdoptHistory" for exact delivery, readable parent, unchanged ordinary baseline and honest historical classification |
| 2 | check:ci +mutation | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' EXIT && GOWORK=off GOPROXY=off go test -count=1 -v -run '^TestAdoptAuthority$' . > "$out" 2>&1 && grep -F -- '--- PASS: TestAdoptAuthority ' "$out")` | exit 0, output contains "--- PASS: TestAdoptAuthority" for wrong origin, missing tree, invalid review, bot, edit and issue mismatch each refuse |
| 3 | check:ci +mutation | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' EXIT && GOWORK=off GOPROXY=off go test -count=1 -v -run '^TestAdoptSequence$' . > "$out" 2>&1 && grep -F -- '--- PASS: TestAdoptSequence ' "$out")` | exit 0, output contains "--- PASS: TestAdoptSequence" for only the complete ordered chain selects the exact definition, with skipped and drifting variants held |
| 4 | check:ci +mutation | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' EXIT && GOWORK=off GOPROXY=off go test -count=1 -v -run '^TestAdoptControl$' . > "$out" 2>&1 && grep -F -- '--- PASS: TestAdoptControl ' "$out")` | exit 0, output contains "--- PASS: TestAdoptControl" for confirmed absence, lookup error and exit 2 remain distinct, and both declarations plus the audit are required at head |
| 5 | check:ci +mutation | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' EXIT && GOWORK=off GOPROXY=off go test -count=1 -v -run '^TestAdoptWitness$' . > "$out" 2>&1 && grep -F -- '--- PASS: TestAdoptWitness ' "$out")` | exit 0, output contains "--- PASS: TestAdoptWitness" for all twelve fresh pairs required, with one pair at a time omitted or rebound to another source, release or run |
| 6 | check:ci +flow +mutation | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' EXIT && GOWORK=off GOPROXY=off go test -count=1 -v -run '^TestAdoptReaders$' . > "$out" 2>&1 && grep -F -- '--- PASS: TestAdoptReaders ' "$out")` | exit 0, output contains "--- PASS: TestAdoptReaders" for a complete run and a forged run reach every named reader with consistent credit and refusal respectively |
| 7 | check:ci +flow | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' EXIT && GOWORK=off GOPROXY=off go test -count=1 -v -run '^TestAdoptPreservation$' . > "$out" 2>&1 && grep -F -- '--- PASS: TestAdoptPreservation ' "$out")` | exit 0, output contains "--- PASS: TestAdoptPreservation" for append-only Evidence, authority withdrawal and ordinary legacy cases keep their historical results |
| 8 | check +mutation | `d=$(mktemp -d) && trap 'rm -rf "$d"' EXIT && (cd tools/desk && GOWORK=off GOPROXY=off go build -o "$d/muhar" ./cmd/muhar) && (cd statusgen && GOPROXY=off "$d/muhar" -spec adoption-mutations.json -j 2 > "$d/out" 2>&1) && grep -F 'Totals: 6 caught, 0 NOT CAUGHT, 0 could-not-mutate' "$d/out"` | exit 0, output contains "Totals: 6 caught, 0 NOT CAUGHT, 0 could-not-mutate" for bypassing the delivery check, independent review, predecessor digest, refusal classification, witness freshness and credit recheck |
| 9 | check +flow | `test -n "$ASSAY_DELIVERY_SHA" && test -n "$ASSAY_DELIVERY_BASE_SHA" && test -f statusgen/acceptanceadoption.go && statusgen --root . --consumers --brief statusgen/51 --delivery "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA"` | post-merge exit 0, actual implementation routes corroborated, zero disproved. Record exact counts and every unchecked obligation. No credit for a refused audit. |

## Evidence

<!-- Reserved for independent verification after implementation. -->

## Review

Gate: human. Require independent correctness and security review of the implementation. The design binding allows work to start. Each of the three acceptance rulings and the independent verdict for the coordinator remains outstanding.
