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
schema: brief-v3
withdrawn-date: "2026-12-25"
superseded-by: []
withdrawn-reason: "The special route that gave forge-neutral/51 credit for later evidence does not exist in the rebuilt statusgen (medici-finance/assay#9769); the conditions of DR-fn51-adoption and DR-fn51-controls stand and are carried as an open question on forge-neutral/51 itself."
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

> **Withdrawn 2026-12-25.** The special route that gave forge-neutral/51 credit for later evidence
> does not exist in the rebuilt statusgen (medici-finance/assay#9769); the conditions of
> DR-fn51-adoption and DR-fn51-controls stand and are carried as an open question on
> forge-neutral/51 itself. Not executable.
>
> The question to the driver was: may the briefs whose subject the rebuilt statusgen no longer has
> be withdrawn? The driver's merge of the change that adds this note is the decision. Evidence and
> stamps below stay as they are.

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

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' EXIT && GOWORK=off GOPROXY=off go test -count=1 -v -run '^TestAdoptHistory$' . > "$out" 2>&1 && grep -F -- '--- PASS: TestAdoptHistory ' "$out")` | pass exit=0 sandbox=container-netns | sha256:689d5b4927e7 | 2026-12-18 | assay-verifier-app[bot] @ 5e66e739c452 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=b1b77cfb7e09 red rc=1 · head=5e66e739c452 · delivering=5e3870445ef9 output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000001.log |
| 2 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' EXIT && GOWORK=off GOPROXY=off go test -count=1 -v -run '^TestAdoptAuthority$' . > "$out" 2>&1 && grep -F -- '--- PASS: TestAdoptAuthority ' "$out")` | pass exit=0 sandbox=container-netns | sha256:b43cbd795b0b | 2026-12-18 | assay-verifier-app[bot] @ 5e66e739c452 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=b1b77cfb7e09 red rc=1 · head=5e66e739c452 · delivering=5e3870445ef9 output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000002.log |
| 3 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' EXIT && GOWORK=off GOPROXY=off go test -count=1 -v -run '^TestAdoptSequence$' . > "$out" 2>&1 && grep -F -- '--- PASS: TestAdoptSequence ' "$out")` | pass exit=0 sandbox=container-netns | sha256:4ac24c0bd2c3 | 2026-12-18 | assay-verifier-app[bot] @ 5e66e739c452 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=b1b77cfb7e09 red rc=1 · head=5e66e739c452 · delivering=5e3870445ef9 output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000003.log |
| 4 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' EXIT && GOWORK=off GOPROXY=off go test -count=1 -v -run '^TestAdoptControl$' . > "$out" 2>&1 && grep -F -- '--- PASS: TestAdoptControl ' "$out")` | pass exit=0 sandbox=container-netns | sha256:caa99746f640 | 2026-12-18 | assay-verifier-app[bot] @ 5e66e739c452 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=b1b77cfb7e09 red rc=1 · head=5e66e739c452 · delivering=5e3870445ef9 output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000004.log |
| 5 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' EXIT && GOWORK=off GOPROXY=off go test -count=1 -v -run '^TestAdoptWitness$' . > "$out" 2>&1 && grep -F -- '--- PASS: TestAdoptWitness ' "$out")` | pass exit=0 sandbox=container-netns | sha256:3606f2d875af | 2026-12-18 | assay-verifier-app[bot] @ 5e66e739c452 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=b1b77cfb7e09 red rc=1 · head=5e66e739c452 · delivering=5e3870445ef9 output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000005.log |
| 6 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' EXIT && GOWORK=off GOPROXY=off go test -count=1 -v -run '^TestAdoptReaders$' . > "$out" 2>&1 && grep -F -- '--- PASS: TestAdoptReaders ' "$out")` | pass exit=0 sandbox=container-netns | sha256:4775634db3c2 | 2026-12-18 | assay-verifier-app[bot] @ 5e66e739c452 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=b1b77cfb7e09 red rc=1 · head=5e66e739c452 · delivering=5e3870445ef9 output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000006.log |
| 7 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' EXIT && GOWORK=off GOPROXY=off go test -count=1 -v -run '^TestAdoptPreservation$' . > "$out" 2>&1 && grep -F -- '--- PASS: TestAdoptPreservation ' "$out")` | pass exit=0 sandbox=container-netns | sha256:2ab01ee9e7c7 | 2026-12-18 | assay-verifier-app[bot] @ 5e66e739c452 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=b1b77cfb7e09 red rc=1 · head=5e66e739c452 · delivering=5e3870445ef9 output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000007.log |
| 8 | `d=$(mktemp -d) && trap 'rm -rf "$d"' EXIT && (cd tools/desk && GOWORK=off GOPROXY=off go build -o "$d/muhar" ./cmd/muhar) && (cd statusgen && GOPROXY=off "$d/muhar" -spec adoption-mutations.json -j 2 > "$d/out" 2>&1) && grep -F 'Totals: 6 caught, 0 NOT CAUGHT, 0 could-not-mutate' "$d/out"` | pass exit=0 sandbox=container-netns | sha256:5baa9bebce9d | 2026-12-18 | assay-verifier-app[bot] @ 5e66e739c452 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=b1b77cfb7e09 red rc=1 · head=5e66e739c452 · delivering=5e3870445ef9 output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000008.log |
| 9 | `test -n "$ASSAY_DELIVERY_SHA" && test -n "$ASSAY_DELIVERY_BASE_SHA" && test -f statusgen/acceptanceadoption.go && statusgen --root . --consumers --brief statusgen/51 --delivery "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA"` | pass exit=0 sandbox=container-netns | sha256:5bd181f6278e | 2026-12-18 | assay-verifier-app[bot] @ 5e66e739c452 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=b1b77cfb7e09 red rc=1 · head=5e66e739c452 · delivering=5e3870445ef9 output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000009.log |
Tree-Digest: sha256:c86405f14682fddcec9ef84c4283ebf000140365719e30120c89b0d92e9f648d
Container-Image: sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5
Module-Cache: sha256:fa061f93bab3c7bbb108068bea51d4d8e3eb51221990e012a2593ed34fe6c7ff
Verification-Attestation: medici-finance/assay#9244 run=8aae644ab5ec50fcf8932e07dc8e6c2fd3b60c5e0b2ec7f536f1c3198a49ccb5 source=5e66e739c4529dd7bf911333ccdf8ea378fd5810 brief=docs/streams/statusgen/brief-51-prospective-acceptance-for-the-read-through-coordinator.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=8aae644ab5ec50fcf8932e07dc8e6c2fd3b60c5e0b2ec7f536f1c3198a49ccb5 source=5e66e739c4529dd7bf911333ccdf8ea378fd5810 tree=sha256:c86405f14682fddcec9ef84c4283ebf000140365719e30120c89b0d92e9f648d witness=sha256:17264f743373ce106df820d990f98f77e7f96b2df58c6f2bd92b784d0e8598e9 opened=2026-12-18T20:03:31Z closed=2026-12-18T20:34:58Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Verifier: claude-opus-5-5, tier strong, non-implementer; attestation medici-finance/assay#9244. Subject: merged main 5e66e739c4529dd7bf911333ccdf8ea378fd5810, which includes medici-finance/assay#9190 (that merge changed only this brief's unblocks line, the stream index and a new brief 53; no Verify row and no deliverable file). Delivery: medici-finance/assay#9116, merge 5e3870445ef9 (first parent b1b77cfb7e09), an ancestor of the source. Some deliverable files changed after that merge, so the rows ran against code that differs from the delivered snapshot: medici-finance/assay#8887 changed statusgen/protectedclosure.go, statusgen/acceptancetransition.go and docs/protected-paths.md; medici-finance/assay#9164 changed statusgen/verifyrun.go; a changelog aggregation commit removed changelog/statusgen-coordinator-adoption.md. statusgen/acceptanceadoption.go, statusgen/acceptanceadoption_test.go, statusgen/failfirst.go and statusgen/adoption-mutations.json are byte-identical between the delivery merge and the source. deskdispatch --check-verifier (tool v1.0.104, darwin-arm64) exited 0 before any row and again after this Evidence edit; the bracket's open and close steps re-ran the same check. deskpathguard rederive reports 9 rows from base, 0 author-added.

Container witness (rows 1-9, one closed admission bracket opened 20:03:31Z and closed 20:34:58Z; container run 20:25:18Z to 20:33:12Z): verify-runner v1.0.104 by digest sha256:41fdda8a038c, native linux/arm64, --pull never, --network none, --read-only, --tmpfs /tmp:exec, HOME and GOCACHE under /tmp, run as the host user. The home, git history directory, history pack, roster copy, module cache (sha256:fa061f93bab3, head and fail-first base) and receipt were mounted read-only. Run flags: --fail-first --delivering-commit 5e3870445ef9 --history-pack --base-log --timeout 30m. bracket-digest verdict=match, span-lines tree-digest:1, container-image:1, attestation:1. statusgen verifyrun --check on the edited brief: 9 pass, 0 fail, 0 could-not-run.

Per-row accounting (the witness table above is the execution record):

- Rows 1-7, pass: each named test printed its PASS line at head (exit 0). At base b1b77cfb7e09 each row is red rc=1 with an empty retained output; no base Go file in statusgen declares any of the seven TestAdopt functions, so the grep finds no PASS line.
- Row 8, pass: muhar on adoption-mutations.json printed "Totals: 6 caught, 0 NOT CAUGHT, 0 could-not-mutate" at head (exit 0). At base the row is red rc=1 with empty output; adoption-mutations.json does not exist there.
- Row 9, pass: exit 0 at head with full git history. At base the row is red rc=1 with empty output; statusgen/acceptanceadoption.go does not exist there. The witness keeps only the output digest. Supplemental re-run for the counts, no acceptance credit (same pinned image, offline, home read-only, delivery 5e3870445ef9, base b1b77cfb7e09, exit 0): 4 corroborated, 0 disproved, 2 unchecked, 0 briefs claiming nothing; PRODUCER-DELIVERY: COULD-NOT-CHECK. The four corroborated entries are self-routes carried by the delivery diff. Unchecked obligation 1: acceptance route, flip, reconciliation, lint, coverage and board generation through the shared reader; the consumer line names components in prose, so the diff cannot show it. Unchecked obligation 2: the forge-neutral/51 table, adoption record, workflow release pins and verification Evidence, declared out of scope. The row's Expect leaves both to the reviewer.

Fail-first note for the human reviewer. Risk customer is yes, so every row ran fail-first. All nine are red at base and green at head, so the witness grades none of them non-discriminating. Every base red comes from the deliverable being absent at base: tests that do not exist (rows 1-7), a spec file that does not exist (row 8), a resolver file that does not exist (row 9). This brief's Verify preamble says a missing test or a missing input supplies no substantive failure. The witness grade stands as recorded. The strongest discrimination at head is row 8, where all six production mutations are caught. Whether absence-at-base reds meet this brief's own fail-first standard is for the gate: human reviewer.

Checked by reading git history at the source, no acceptance credit: 8d7308e4f8db has parents 2f2fa9f4bfc4 and e1d87f5963cf; merge-base --all of those parents is exactly 2f2fa9f4bfc4; the forge-neutral/51 brief path is absent at 2f2fa9f4bfc4 and is blob a9fc906c787d at 8d7308e4f8db, with 12 Verify rows; 9799b7292046 is on the first-parent chain of the source and descends from 8d7308e4f8db. DR-fn51-adoption carries no Status line and no later commit changed it; its accepted entries do not conflict with this brief's Expect clauses.

Risk-bearing values. Frontmatter risk: customer yes, irreversible no. The enumeration covered the delivered diff b1b77cfb7e09 to 5e3870445ef9 in statusgen/acceptanceadoption.go, statusgen/failfirst.go and statusgen/adoption-mutations.json, all unchanged at the source, so the line numbers below hold at the source. Ranked by consequence: the adoption coordinates first, because a wrong one lets another delivery adopt the table; then the counts and the absence sentinel; then the record format literals.

- RISK-VALUE: DERIVED — adoptRepo = "medici-finance/assay" @ statusgen/acceptanceadoption.go:25 — the repository that holds the forge-neutral/51 brief and its delivery; Task step 1 and the design name it.
- RISK-VALUE: DERIVED — adoptPath = "docs/streams/forge-neutral/brief-51-store-injected-mirror-read-through-coordinator-and-shared-refresh-gate-port.md" @ statusgen/acceptanceadoption.go:26 — git ls-tree shows it absent at adoptParent and present at adoptDelivery, which is the eligibility condition of Task step 1.
- RISK-VALUE: DERIVED — adoptDelivery = "8d7308e4f8db3c042f29898113694f7a79264511" @ statusgen/acceptanceadoption.go:34 — the merge that introduced that path; row 1 checks the exact delivery and row 8 catches the "accept another delivery" mutation.
- RISK-VALUE: DERIVED — adoptParent = "2f2fa9f4bfc475463212e2d8ca2e754432b508c6" @ statusgen/acceptanceadoption.go:35 — first parent and sole merge-base of adoptDelivery, and the path is absent there.
- RISK-VALUE: DERIVED — adoptBlob = "a9fc906c787d12b9f5d8f3c4d0819481a8300702" @ statusgen/acceptanceadoption.go:36 — the blob of that path at adoptDelivery, which Task step 2 binds.
- RISK-VALUE: DERIVED — adoptPin = "9799b72920467e655bffa481b4b09cead435e604" @ statusgen/acceptanceadoption.go:37 — the first-parent commit on main carrying the pinned row 10 amendment (Task step 3), a descendant of adoptDelivery.
- RISK-VALUE: DERIVED — len(rows) != 12 @ statusgen/acceptanceadoption.go:110, 258 and 604, and len(ff) != 12 @ statusgen/failfirst.go:747 — Task steps 2 and 4 name twelve ordered obligations, and the delivered table has 12 Verify rows; row 5 omits one pair at a time.
- RISK-VALUE: DERIVED — approvals [3]string @ statusgen/acceptanceadoption.go:207 — the Human decision option 1 and Task step 3 require three distinct ordered rulings; rows 2 and 3 cover them.
- RISK-VALUE: DERIVED — absence sentinel exit 42 @ statusgen/acceptanceadoption.go:47 and :561, and f.Exit == 42 @ statusgen/failfirst.go:725 — Task step 4 separates confirmed absence from a lookup failure and from the audit's exit 2, and 42 collides with neither; row 4 keeps them distinct and row 8 catches the "count audit refusal as absence" mutation.
- RISK-VALUE: DERIVED — review.State "APPROVED" @ statusgen/acceptanceadoption.go:454 — Task step 2 requires independent review of the exact definition; row 8 catches the "ignore withdrawn review" mutation.
- RISK-VALUE: NAMED, NOT DERIVED — adoptMarker = "Verification-Table: adoption-v1" @ statusgen/acceptanceadoption.go:201, adoptRecordPath = "docs/acceptance/forge-neutral-51-v1.txt" @ :202, adoptReviewRE @ :214, len(fields) != 10 @ :219 — record format literals that Task step 2 asks this delivery to define in docs/protected-paths.md, so no independent source exists to derive them from. They gate the record's format, not its authority.

Earlier pass: the Evidence from attestation medici-finance/assay#9168 at source 88010b489dc5 sits unmerged in medici-finance/assay#9179. This pass is a fresh admitted run at a later source and does not depend on it.

**VERIFY: PASS** — 9/9 rows pass at 5e66e739c452 in one closed container-netns bracket (verdict=match), each red at base b1b77cfb7e09 through the deliverable's absence (see the fail-first note); row 8 catches 6 of 6 production mutations. gate: human, so the status stays implemented until the human signs off (decision medici-finance/assay#9050).

## Review

Gate: human. Require independent correctness and security review of the implementation. The design binding allows work to start. Each of the three acceptance rulings and the independent verdict for the coordinator remains outstanding.
