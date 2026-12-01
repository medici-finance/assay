---
brief: assay:assay:desk-tools:55
title: Adopt parity-checked prune mutation selection
why: "Coverage selection and isolated workers already exist, but the prune lane runs every selected test serially for every mutation. A parity-gated selected lane can remove that repeated work while desk-tools/26 row 11's standing classic sweep of this manifest preserves broad mutation coverage."
wave: 1
depends: []
unblocks: []
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
version: 2
authored: 2026-10-24 by maintainer-directed mutation review
sources:
  - medici-finance/assay#4359
  - tools/desk/cmd/muhar/selection.go
  - freshness-checked 2026-10-24 @ 61eb62a4a (origin/main)
  - https://github.com/medici-finance/assay/issues/7874#issuecomment-7296879463
exec-tier: strong
exec-tier-why: "Selection changes test execution semantics and requires host-portability and per-mutant parity reasoning."
domain: complex
consumers:
  - "tools/desk/cmd/deskwt/prune-mutations.json: fixed-here (Task 3 only: an empty, inert `select.always`; the selected lane is not adopted and classic stays this manifest's lane, ruled at https://github.com/medici-finance/assay/issues/7874#issuecomment-7296879463)"
  - "docs/streams/desk-tools/brief-26-deskwt-prune-one-walk-and-a-lock.md: out-of-scope (the selected lane is not adopted, so row 11 keeps its classic invocation unchanged and gains no selected pre-check, ruled at https://github.com/medici-finance/assay/issues/7874#issuecomment-7296879463)"
---

# Brief 55 — Adopt parity-checked prune mutation selection

> **Re-scoped 2026-12-01: the selected lane is not adopted.** Ruling: https://github.com/medici-finance/assay/issues/7874#issuecomment-7296879463
>
> The driver chose option A. This brief keeps the `-skip` support (Task 2), the path-spelling
> fix (Task 1), the manifest's empty `select.always` (Task 3) and the dated parity record
> (Tasks 5 and 6). It drops Task 4, Verify row 5 and the requirement that both consumer
> entries flip to `fixed-here`. Classic stays the lane for this manifest, and desk-tools/26
> row 11 is unchanged. Verify row 4 now checks the re-scoped routing instead of the flip.
>
> Why: at revision `05b554492543` both lanes gave identical per-mutant verdicts and 55 caught.
> But 5 mutants sit outside any function body and run the full command by design, which
> row 5 forbade, and the selected lane took about as long as classic (33 minutes against 32).
> The `retires:` claim below is withdrawn for the same reason.

## Context
files: tools/desk/cmd/muhar/selection.go, tools/desk/cmd/muhar/selection_test.go, tools/desk/cmd/deskwt/prune-mutations.json, docs/streams/desk-tools/brief-26-deskwt-prune-one-walk-and-a-lock.md, tools/desk/cmd/muhar/README.md, changelog/muhar-prune-selection.md
facts:
- The existing `-select` implementation narrows to tests that execute the mutated function and proves each distinct selected set green on pristine source.
- Selection documents a residual false-CAUGHT risk from shared test state and changed ordering; adoption therefore requires per-mutant parity, not merely a green selected run.
- On 2026-10-24 the untouched base's selection tests failed on macOS with zero mutated files instrumented; do not enable selection until those tests pass on the host lane.
- The desk-tools/59 brief (medici-finance/assay#4362, open) may add a `-skip` flag to this manifest. Selection must preserve that flag if present; pickup reconciles whether that change has landed rather than duplicating it.
- `.github/workflows/truth-suite.yml`'s spec matrix does not include `cmd/deskwt/prune-mutations.json`, and no other CI lane runs this manifest (checked 2026-10-25). The only classic sweep of these 55 mutations is desk-tools/26 row 11 itself, so adoption keeps that classic invocation standing and adds the selected lane beside it, never in its place.

design-fit:
  owner: muhar coverage selection and the prune verification command
  contract: none — this extends the existing selector; no new semantic owner
  retires: []
  weight: "No new CLI verb or flag; carry the manifest's `-skip` semantics (added by the desk-tools/59 brief, medici-finance/assay#4362) into selection."
  why-add: "The existing selector is the right owner; a second selection mechanism was rejected."

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task instructions.
- Stop at `implemented` — you do not set verified/done (a different, non-implementing identity does).
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.
- Never treat a selected CAUGHT as sufficient without the classic parity required below. Do not remove or replace row 11's classic invocation of this manifest, and do not shorten timeout policy to obtain parity.

## Task
1. Diagnose and fix the current host-side selection failures, including temporary-module path handling and coverage attribution. Add regressions that fail on the untouched base and pass after the fix; do not silence the tests or accept zero instrumented files.
2. Teach selection to carry `go test -skip` with the same subset-preserving semantics as `-run`. Add `TestSelectCarriesSkip` proving skipped performance tests stay excluded and unknown flags remain loud refusals.
3. Configure the prune manifest's `select.always` list only for tests that can catch a mutation without executing the mutated function. Leave it empty when no such test exists; do not use it to re-add the broad suite.
4. Dropped by the 2026-12-01 re-scope (see the note at the top): desk-tools/26 row 11 gains no selected pre-check and keeps its classic invocation unchanged. Keep `.github/workflows/truth-suite.yml` unchanged.
5. On one immutable revision, run classic and selected sweeps and diff every per-mutant verdict. Require identical verdicts and exactly 55 caught in both, and record the result. The selected lane is not adopted whatever the result (see the note at the top).
6. Document the parity and re-parity triggers in `tools/desk/cmd/muhar/README.md`. The selected lane is not adopted, so route the consumers to match: the manifest is `fixed-here` for Task 3's empty `select.always` only, and desk-tools/26 is `out-of-scope`.

## Verify (executable — no prose-only DoD items)
| # | Command | Expect | Class |
|---|---------|--------|-------|
| 1 | `cd tools/desk && L=$(mktemp "${TMPDIR:-/tmp}/dt55-cover.XXXXXX") && go test ./cmd/muhar -run '^TestCoverSelector' -count=1 -v > "$L" 2>&1 && grep -F -- '--- PASS: TestCoverSelectorEndToEnd ' "$L"` | exit 0; named PASS and mutated files are instrumented on the host | check:ci +mutation |
| 2 | `cd tools/desk && L=$(mktemp "${TMPDIR:-/tmp}/dt55-select.XXXXXX") && go test ./cmd/muhar -run '^TestSelect' -count=1 -v > "$L" 2>&1 && grep -F -- '--- PASS: TestSelectCarriesSkip ' "$L" && grep -F -- '--- PASS: TestSelectSubsetRedOnPristine ' "$L"` | exit 0; skip preservation and pristine-set refusal both pass | check:ci +mutation |
| 3 | `cd tools/desk && D=$(mktemp -d "${TMPDIR:-/tmp}/dt55.XXXXXX") && go run ./cmd/muhar -j 2 -spec cmd/deskwt/prune-mutations.json > "$D/classic.out" && go run ./cmd/muhar -j 2 -select -spec cmd/deskwt/prune-mutations.json > "$D/selected.out" && grep '^  [A-Z]' "$D/classic.out" \| sed -E 's/  \([^)]*\)$//' > "$D/classic.verdicts" && grep '^  [A-Z]' "$D/selected.out" \| sed -E 's/  \([^)]*\)$//' > "$D/selected.verdicts" && diff -u "$D/classic.verdicts" "$D/selected.verdicts" && grep -F 'Totals: 55 caught, 0 NOT CAUGHT, 0 could-not-mutate.' "$D/classic.out" && grep -F 'Totals: 55 caught, 0 NOT CAUGHT, 0 could-not-mutate.' "$D/selected.out"` | exit 0; byte-identical per-mutant verdict sequences (Result and mutation name, timeout and error suffixes stripped before the diff) and exact totals in both lanes | check +mutation +flow +dereference |
| 4 | `test -n "${DELIVERY_HEAD:-}" && test -n "${DELIVERY_BASE:-}" && test "$(git rev-parse HEAD)" = "$DELIVERY_HEAD" && git merge-base --is-ancestor "$DELIVERY_BASE" "$DELIVERY_HEAD" && ! grep -q -e '[:] follow-up ' docs/streams/desk-tools/brief-55-adopt-parity-checked-prune-mutation-selection.md && o=$(mktemp) && trap 'rm -f "$o"' 0 && statusgen --root . --consumers --brief desk-tools/55 --base "$DELIVERY_BASE" > "$o" 2>&1 && grep -F -e 'summary: 1 corroborated, 0 disproved, 1 unchecked' "$o"` | exit 0; no consumer is still routed to this brief; the manifest's empty `select` block is in the delivery diff and corroborates, and the desk-tools/26 exclusion is the one UNCHECKED entry, weighed by the reviewer | check +flow +dereference |

## Evidence
<!-- Independent verifier appends exact commands, outputs, source/run identity, date and runner. This authoring PR claims no future implementation test executed. -->

## Failure map
- Selection silently instruments nothing: row 1 fails, because `TestCoverSelectorRootSpellings` and `TestCoverSelectorEndToEnd` require the mutated files to be instrumented rather than falling back to a deceptively green full run. The former row 5, which required every mutant of this manifest to narrow, is dropped by the re-scope: 5 mutants outside any function body run the full command by design.
- The skip flag disappears during narrowing: row 2 fails.
- Shared state or ordering changes a verdict: row 3's per-mutant diff fails; totals alone are insufficient.
- A consumer is left routed to this brief, or a routing contradicts the delivery diff: row 4 fails.
- A speed improvement removes the independent broad control: review rejects any change that removes or replaces row 11's classic invocation of this manifest. The selected lane is not adopted for this manifest; classic stays its lane.

## Review
Gate: model. Review the portability fix and every parity result; a faster selected run is not evidence by itself.
