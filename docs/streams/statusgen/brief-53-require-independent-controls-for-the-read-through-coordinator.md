---
brief: assay:assay:statusgen:53
title: Require independent controls for the read-through coordinator
why: >-
  The read-through coordinator first appeared with its own tests. Eleven obligations have
  no executable comparison on the previous revision. Measure each delivered test against
  an independent fault and keep the historical record intact.
wave: 2
depends: ["statusgen/51"]
unblocks: []
effort: L
gate: human
risk: {regulatory: no, customer: yes, irreversible: no, sensitive-data: no}
gate-why: >-
  A mistaken decision could qualify a shared cache that handles private data. Confirm
  the eleven-row rule, the genuine parent check and independent controls for one delivery.
  Implementation uses public history and synthetic inputs only.
decision-trigger: creation
decision-issue: 9188
ruling: "https://github.com/medici-finance/assay/issues/9188#issuecomment-7847345690"
design: DR-fn51-controls
issues: [8340, 8333, 9188]
schema: brief-v2
version: 1
authored: 2026-12-17 by worker-desk
sources:
  - "docs/proposals/forge-neutral-51-acceptance/independent-controls.md at 532798230c4fbb630057b659d11dd52041000900"
  - "Design review https://github.com/medici-finance/assay/pull/9115#pullrequestreview-6380330489"
  - "statusgen/51 and docs/protected-paths.md at v1.0.104"
  - "freshness-checked 2026-12-17 @ 796b690b4e (origin/main)"
exec-tier: strong
exec-tier-why: >-
  Git provenance, typed proof, authority and independent runs cross the protected
  acceptance boundary. Every reader must agree on each refusal and historical result.
domain: complicated
outcome: none
consumers:
  - "statusgen/acceptanceadoption.go, statusgen/acceptancecontrols.go and statusgen/controlpairs.go: follow-up statusgen/53 (versioned definition and sensitivity facts)"
  - "statusgen/protectedclosure.go, statusgen/acceptancetransition.go, statusgen/acceptanceroutedefinition.go: follow-up statusgen/53 (one protected evaluator)"
  - "statusgen/containerbracket.go, statusgen/verifyrun.go, statusgen/failfirst.go, statusgen/verifyclosure.go: follow-up statusgen/53 (open, execution, close and independent credit)"
  - "Acceptance route, witness audit, adjudication, flip, reconciliation, lint, coverage and board: follow-up statusgen/53 (exercise through shared reader)"
  - "docs/protected-paths.md, docs/contracts.md and docs/witness-readers.md: follow-up statusgen/53 (contract and reader inventory)"
  - "Real control manifest, adoption record, forge-neutral/51, independent Evidence, release pins and deployment: out-of-scope (separate reviews, approvals and activation)"
---

# Brief 53 — Require independent controls for the read-through coordinator

## Context

files: statusgen/acceptanceadoption.go, statusgen/acceptancecontrols.go (new), statusgen/acceptancecontrols_test.go (new), statusgen/acceptancecontrols_e2e_test.go (new), statusgen/controlpairs.go (new), statusgen/controlpairs_test.go (new), statusgen/adoption-controls-mutations.json (new), statusgen/protectedclosure.go, statusgen/acceptancetransition.go, statusgen/acceptanceroutedefinition.go, statusgen/containerbracket.go, statusgen/verifyrun.go, statusgen/failfirst.go, statusgen/verifyclosure.go, statusgen/witnessgate.go, docs/protected-paths.md, docs/contracts.md, docs/witness-readers.md, changelog/statusgen-adoption-controls.md (new)

facts:
- Delivery: [#5408](https://github.com/medici-finance/assay/pull/5408) introduced the coordinator, tests and all twelve obligations together. The first parent has neither the brief nor the refresh package. The [reviewed controls](../../proposals/forge-neutral-51-acceptance/independent-controls.md) fix the seven delivery blobs and each expected failure.
- Current rule: [statusgen/51](brief-51-prospective-acceptance-for-the-read-through-coordinator.md) Task 4 requires a substantive first-parent failure for every row. The v1.0.104 reader in statusgen/acceptanceadoption.go enforces it in adoptPair. A missing package or the ordinary absent-test result cannot qualify this delivery.
- Existing owner: protectedAcceptanceFor in statusgen/protectedclosure.go admits one prospective definition. adoptionPlan checks its history and live human authority. adoptExecution and adoptWitness bind execution and credit. Keep one decision across those readers.
- Existing review: [#9115](https://github.com/medici-finance/assay/pull/9115#pullrequestreview-6380330489) covers a proposal. The [prior ruling](https://github.com/medici-finance/assay/issues/9050#issuecomment-7742447448) covers the original implementation alone. All prior Evidence and classifications stay intact.

design-fit:
  owner: statusgen/protectedclosure.go and statusgen/acceptanceadoption.go
  contract: R-original-table-closure, docs/protected-paths.md and docs/witness-readers.md
  retires: ["the impossible parent-failure condition on eleven rows only when the complete successor proof exists"]
  weight: "zero new verbs or flags, one versioned definition and manifest, distinct control and historical results"
  why-add: "An absent test cannot establish whether that test catches a plausible defect. A controlled change to the delivered package can."
layering: Reuse Git, forge and sandbox adapters. Pass authenticated inputs to one typed evaluator in statusgen. Keep the authority checks on the host and the deterministic source changes inside the offline runner.

## Human decision

The shared cache and its tests were delivered together. Running those tests on the older code fails to find the package. That tells us nothing about whether the tests catch a real defect. Should two independent verifiers be allowed to qualify this one delivery by showing that each test detects a specific fault, then confirming that the current code passes all twelve checks?

Options:
1. **Allow independent controls for this delivery only.** Require all eighteen fault comparisons covering eleven checks. Keep the original first-parent comparison for the remaining check. Keep the eleven historical results unproven. Require four separate adoption decisions and two complete independent runs with different models, including at least one strong model. This is the recommendation because it preserves the historical record while measuring what each test detects.
2. **Retain the current hold.** Define the tests before a new delivery. This leaves the existing coordinator without acceptance credit and requires a separate decision to switch downstream callers.

Default if no answer: none — blocks until answered

This decision covers implementation scope only. It grants no acceptance, merge, release, activation or operational authority.

## Ground rules

- Before pickup require this brief on main, a fresh decision bound to this revision, and its own approved design record. Recheck the first-parent chain, contracts, [Go guidance](../../go-engineering.md), [protected paths](../../protected-paths.md), [reader inventory](../../witness-readers.md) and the two proposals on pickup and resume. Record revisions, coverage and continue, adapt or hold. Coordinate overlapping protected baseline work before touching shared files.
- Use isolated offline fixtures, temporary synthetic Git repositories and stubbed forge replies. A production build must refuse fixture coordinates. No live control execution, new role, claim, scheduler, deployment or release change. Keep the real adoption record, fault manifest, head mapping, row 10 edit, approval payloads and Evidence outside this implementation. Do not pin a pre-successor image into an immutable adoption record.
- Stop at implemented. Independent desks own review, readiness, fresh execution and Evidence. Do not change another brief's table, approval or state.

## Task

1. Add an explicit, versioned successor to the coordinator definition in the [protected contract](../../protected-paths.md). Retain exact v1 behavior. Only the authenticated same-repository path and full delivery, first parent and blob in [the reviewed proposal](../../proposals/forge-neutral-51-acceptance/independent-controls.md#immutable-coordinates) qualify. Recompute all first-parent edits, including reverts, and preserve Evidence byte for byte as a prefix. Follow briefSectionsOf. Normalize CRLF to LF and join the lines strictly between the Verify heading and the next level-two heading with LF. Preserve empty lines. Do not trim or append a newline. Check delivered SHA-256 `a7029c3a77d2a677242c3937f54a8f56476b5191f4e2ce38630c7fafab748a4a` and pinned SHA-256 `fc2cdb672636dc68b48f7d30d16b4d9907e3e55688c4872f3567c4e5a50f998d`. Permit only the two governed row 10 Command changes. Bind every other field exactly.
2. Specify a canonical record, fault manifest and four cumulative human payloads in docs/protected-paths.md. Retain the original three ordered approvals of definition, row 10 pin and independently reviewed declaration control. Require a distinct fourth unedited marked same-repository human ruling after them. Bind the three predecessor IDs and body digests, reviewed and merged successor contract, exact manifest bytes and independent review, immutable delivery and base, approved head and test mapping, final Verify digest, release and runner digests, reader versions and the precise eleven-row rule. Require actual reviewed two-parent merges and equal reviewed and merged blobs. Resolve all four through existing mapped-human readers on open, close and every credit read. Reject duplicate, skipped, stale, edited, bot, wrong-repo or withdrawn authority. Preserve the ordinary decision origin and roster checks.
3. Extend the existing admitted offline execution plan. Derive all eighteen allowed variants from [the exact obligations](../../proposals/forge-neutral-51-acceptance/independent-controls.md#row-obligations) in order. Use one per row 1–9, five on row 11 and four on row 12. No arbitrary commands or caller-supplied patches. Check unique paths, blobs and mutations against the closed mapping. Require deterministic changes at the delivery only. Use fresh isolated copies for the clean and changed sides with the same bound offline inputs. Reject any further change, reused copy or skipped step. Keep the original table and tests immutable. Bind each pair to its manifest, delivery, head, admission, model, attempt, row, variant, side, tree, release, command, exit, raw logs and digests. Never execute a command read from an evidence log.
4. Recompute the precise expected assertion sites and allowed related failures for each variant from authenticated complete output. Require clean delivery success and the matching defect signal. A surviving fault fails sensitivity. Missing tests, partial logs, panics, timeout, unrelated failures, failed compilation, tool errors and unsupported instrumentation remain inconclusive. Reject retries selected for a desired result. Row 9 requires the specific race report and both sites, a successful ordinary faulted build and test, clean teardown and bounded completion. Row 11 requires all five separate post-I/O cases. Row 12 requires four separately decoded imports, direct checker and wrapper exits, exact locations and the clean fixture suite. Never credit one row using another row's result.
5. Keep the eleven historical parent results unproven and the twelve historical classifications author-added. Preserve row 10's unique requirement for a readable true parent, confirmed absent declarations, exit 42 and empty output. Require both declarations and the pinned consumer audit at the approved head with full history. A lookup error or exit 2 cannot satisfy it. Run all twelve checks cleanly on that head with the reviewed assertion mapping. Do not apply delivery patches to the head. Use two independently admitted runs after the fourth ruling, each complete and sealed, with distinct models and at least one strong. Reject mixed, replayed, incomplete, stale and same-model runs. Do not relax v1's strong-tier requirement.
6. Retain separate typed facts for historical base, clean delivery, detected fault, clean head and independent verifier. Never serialize detection as historical red, absent, or a pass on the parent. Recompute authority and evidence with the same evaluator at planning, execution, close, witness audit, adjudication, flip, reconciliation, lint, coverage and board reads. Unsupported readers and unavailable inputs withhold credit. Exercise forged direct reader input even when planning was skipped. Update R-original-table-closure, the verification contract, reader inventory and changelog. Keep ordinary and cross-repository verdicts unchanged.

## Threat model

| Failure | Detection rows |
|---|---|
| A different delivery, altered table or edited approval acquires authority | 1, 2, 9 |
| A missing variant, arbitrary patch or unrelated failure counts as sensitivity | 3, 4, 5, 9 |
| A synthetic parent, missing audit or replayed run satisfies credit | 6, 7, 9 |
| A later reader bypasses the plan or credits old history | 7, 8, 9, 10 |

## Verify

Use a warm offline Go cache, synthetic histories and synthetic authority only. Each named test must run and report its own PASS line. Exercise production planning and credit readers. No actual coordinator verification belongs to these tests. For the implementation delivery use the admitted full-history coordinates. Missing tools, fixtures, prerequisites or binding data cannot prove a substantive failure.

| # | Class | Command | Expect |
|---|-------|---------|--------|
| 1 | check:ci +dereference +mutation | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' EXIT && GOWORK=off GOPROXY=off go test -count=1 -v -run '^TestAdoptControlsDefinition$' . > "$out" 2>&1 && grep -F -- '--- PASS: TestAdoptControlsDefinition ' "$out")` | exit 0, output contains "--- PASS: TestAdoptControlsDefinition" for exact twelve-row definition, section byte boundaries and five historical edits, plus unrelated delivery, path, blob, revert and malformed history refusals |
| 2 | check:ci +mutation | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' EXIT && GOWORK=off GOPROXY=off go test -count=1 -v -run '^TestAdoptControlsAuthority$' . > "$out" 2>&1 && grep -F -- '--- PASS: TestAdoptControlsAuthority ' "$out")` | exit 0, output contains "--- PASS: TestAdoptControlsAuthority" for four ordered human decisions and exact reviews, with each removed, edited, duplicated, reordered, withdrawn, stale and bound to an incorrect image in turn |
| 3 | check:ci +dereference +mutation | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' EXIT && GOWORK=off GOPROXY=off go test -count=1 -v -run '^TestAdoptControlsManifest$' . > "$out" 2>&1 && grep -F -- '--- PASS: TestAdoptControlsManifest ' "$out")` | exit 0, output contains "--- PASS: TestAdoptControlsManifest" for all eighteen variants on seven exact preimages, independently dropping and duplicating each variant and rejecting any extra source change |
| 4 | check:ci +flow +mutation | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' EXIT && GOWORK=off GOPROXY=off go test -count=1 -v -run '^TestAdoptControlsSignals$' . > "$out" 2>&1 && grep -F -- '--- PASS: TestAdoptControlsSignals ' "$out")` | exit 0, output contains "--- PASS: TestAdoptControlsSignals" for each clean side and matching defect signal, with swapped logs, a surviving mutation, unrelated failure, tool failure, replay and truncation each withheld |
| 5 | check:ci +mutation | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' EXIT && GOWORK=off GOPROXY=off go test -count=1 -v -run '^TestAdoptControlsSpecialCases$' . > "$out" 2>&1 && grep -F -- '--- PASS: TestAdoptControlsSpecialCases ' "$out")` | exit 0, output contains "--- PASS: TestAdoptControlsSpecialCases" for race sites and ordinary behavior, all five authority variants, all four decoder variants and their negative siblings tested separately |
| 6 | check:ci +flow +mutation | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' EXIT && GOWORK=off GOPROXY=off go test -count=1 -v -run '^TestAdoptControlsParent$' . > "$out" 2>&1 && grep -F -- '--- PASS: TestAdoptControlsParent ' "$out")` | exit 0, output contains "--- PASS: TestAdoptControlsParent" for only row 10 uses exit 42, with missing head declaration, unreadable parent, failed audit and exit 2 separately refused and eleven bases still unproven |
| 7 | check:ci +flow +mutation | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' EXIT && GOWORK=off GOPROXY=off go test -count=1 -v -run '^TestAdoptControlsRuns$' . > "$out" 2>&1 && grep -F -- '--- PASS: TestAdoptControlsRuns ' "$out")` | exit 0, output contains "--- PASS: TestAdoptControlsRuns" for two complete independently sealed runs qualify, while one missing pair in either run, same model, both weak, mixed source, replay or stale binding withholds credit |
| 8 | check:ci +flow +mutation | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' EXIT && GOWORK=off GOPROXY=off go test -count=1 -v -run '^TestAdoptControlsReaders$' . > "$out" 2>&1 && grep -F -- '--- PASS: TestAdoptControlsReaders ' "$out")` | exit 0, output contains "--- PASS: TestAdoptControlsReaders" for complete synthetic proof and direct forged inputs reach every reader in Task 6, no historical credit, ordinary, v1 and cross-repository verdicts unchanged |
| 9 | check +mutation | `d=$(mktemp -d) && trap 'rm -rf "$d"' EXIT && (cd tools/desk && GOWORK=off GOPROXY=off go build -o "$d/muhar" ./cmd/muhar) && (cd statusgen && GOPROXY=off "$d/muhar" -spec adoption-controls-mutations.json -j 2 > "$d/out" 2>&1) && grep -F 'Totals: 8 caught, 0 NOT CAUGHT, 0 could-not-mutate' "$d/out"` | exit 0, output contains "Totals: 8 caught, 0 NOT CAUGHT, 0 could-not-mutate" for production bypasses of history, fourth approval, variant completeness, log matching, row 10 audit, distinct models, historical separation and credit recheck |
| 10 | check +flow | `test -n "$ASSAY_DELIVERY_SHA" && test -n "$ASSAY_DELIVERY_BASE_SHA" && test -f statusgen/acceptancecontrols.go && statusgen --root . --consumers --brief statusgen/53 --delivery "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA"` | post-merge exit 0, actual implementation readers corroborated and zero disproved. Record all unchecked consumers individually. A refused audit supplies no pass. |

## Evidence

<!-- Reserved for independent verification after implementation. -->

## Review

Gate: human. Independent correctness and security review are required. The implementation decision grants none of the four adoption rulings. This brief cannot satisfy the coordinator's separate acceptance gate.
