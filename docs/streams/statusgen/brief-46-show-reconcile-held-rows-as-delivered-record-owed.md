---
brief: assay:assay:statusgen:46
title: Show reconcile-held rows as delivered, record owed
why: "The scheduled reconcile holds a delivered row when writing it to implemented would add a lint PROBLEM: a risk-gated brief with no design record (spec/lifecycle-v1.md section 4.4) or a gate: human brief with no decision issue or no recorded ruling (section 4.5). The held row then reads as plain todo, Next-up offers it as fresh work, and nobody is told which record is missing or who owes it. This brief names each held row on the board as delivered, record owed, with its delivery PR, the missing item and the next act with its owner. It reports and routes only; it writes no row and changes no gate."
wave: 1
depends: []
unblocks: []
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: [8008]
schema: brief-v2
version: 1
authored: 2026-12-01 by statusgen newbrief
sources:
  - "medici-finance/assay#8008, ask 1: make the reconcile hold visible and owned on the board"
  - "medici-finance/assay#5145, option A: design records are back-filled only for held briefs that block other work"
  - "spec/lifecycle-v1.md sections 4.4 and 4.5; spec/registers-v1.md section 7.5, condition 5"
  - "statusgen/reconcilehold.go, statusgen/reconcileapply.go, statusgen/boardhonesty.go and statusgen/nextup.go at c08f450727"
  - "the 2026-11-25 scheduled reconcile commit on main: wrote 1 row, held 15"
  - freshness-checked 2026-12-01 @ c08f450727 (origin/main)
exec-tier: strong
exec-tier-why: "The change reads the reconcile's own decision path and three board surfaces (Next-up, STATUS.md sections, dispatch); a wrong reading would either hide work or route a gate's act to the wrong owner."
domain: complicated
outcome: none
consumers:
  - "STATUS.md Next-up, the new Delivered, record owed section and Incomplete briefs: fixed-here"
  - "statusgen --next-up and --roadmap (dispatch reads eligibleBase): fixed-here"
  - "the reconcile's write path and the section 4.4 and 4.5 lint rules: out-of-scope (unchanged; this brief only reads them)"
---

# Brief 46 — Show reconcile-held rows as delivered, record owed

## Context

files: `statusgen/recordowed.go` (planned), `statusgen/recordowed_test.go` (planned), `statusgen/boardhonesty.go`, `statusgen/nextup.go`, `statusgen/emit.go`, `statusgen/model.go`, `changelog/desk-reconcile-held-visible-8008.md` (planned).

facts (c08f450727, 1 December 2026):
- `statusgen reconcile --apply` stages each witnessed todo or in-progress to implemented move
  and re-runs the Status-keyed lint rules (`reconcilehold.go`). A move that would add a PROBLEM
  is held: not written, and listed in the job's output under
  `reconcile --apply: held N row(s)`. The scheduled job commits that output as the body of its
  `chore(board): reconcile <date>` commit. The newest one on main (2026-11-25) held 15 rows.
- The board-honesty walk (`boardhonesty.go`) already asks the reconcile's own decision path
  (`reconcileFlipVerdicts`) about a todo row whose merge carries a `Brief:` trailer. It reads
  only the newest 400 first-parent commits (`mergedPRLimit`). Every one of the 15 held rows
  merged earlier than that, so none is caught, and Next-up offers several of them as fresh work.
- The awaiting and verify buckets (`awaiting_bucket.go`) read implemented and verified rows
  only. A held row is todo or in-progress, so it never reaches the verify lane.
- A design record's `ruling:` link corroborates only when the ruling comment names the record's
  `DR-<slug>` id (spec/registers-v1.md section 7.5, condition 5). A ruling that names only the
  brief does not let the desk land the record alone.
- The ruling on medici-finance/assay#5145 (option A): a design record is written and ruled only
  for a held brief that blocks other work. The other rows stay held.

layering: no new component. One new file in statusgen reads the reconcile's existing decision
path and sets one new field on the board row. The board renders it.

design-fit:
  owner: statusgen
  contract: STATUS.md gains a section and a Next-up line only when a held row exists; a board with none is byte-identical
  retires: []
  weight: "verbs 0, flags 0, refusals 0, rule-text lines 0"
  why-add: "the held rows are invisible today, and no existing surface names their owner"

## Read first

- `statusgen/reconcileapply.go` (`planReconcileWrites`) and `statusgen/reconcilehold.go`.
- `statusgen/boardhonesty.go` lines 300 to 700: flip verdicts and `applyPhantomHolds`.
- `statusgen/nextup.go` `eligibleBase` and the Next-up attribution block.
- spec/lifecycle-v1.md sections 4.4 and 4.5; spec/registers-v1.md section 7.5.

## Ground rules

- Reporting and routing only. Write no README row, and change neither the section 4.4 nor the
  section 4.5 rule, nor the reconcile's hold.
- A row is named only when the reconcile's own decision path holds it against the current
  tree. A clean or could-not-check verdict names nothing.
- Isolated branch and draft PR. Stop at `implemented`; a different identity verifies.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, do not guess.

## Task

1. Collect held candidates from two witnesses: rows the board-honesty walk already reads as
   flip-held, and the held list in the newest `chore(board): reconcile <date>` commit body
   reachable from HEAD. No `.git`, or no such commit, names nothing from that witness.
2. Re-judge every candidate with `reconcileFlipVerdicts` (the reconcile's own path). Only a
   row it holds now is named, so a stale or forged commit body cannot show an admitted row.
3. For each named row record the delivery PR, what is missing (design record, decision issue,
   ruling on decision issue N) and the next act with its owner:
   - not blocking (no live brief depends on it and no live `unblocks:` target): named, not
     routed, next act `held: not blocking (per #5145)`;
   - delivery PR changed only docs or changelog files: the brief owner confirms the PR
     delivered the brief;
   - no decision issue: the desk files it and records it in `decision-issue:`;
   - unruled decision issue: the driver rules, naming the brief (and the `DR-<slug>` when a
     design record is also missing);
   - design record only, ruling present: the driver posts a comment on the decision issue
     naming the `DR-<slug>`; the desk then lands `design:` and `ruling:` in one push.
4. Exclude a named row from dispatch (`eligibleBase`), name it once on the Next-up board,
   render a `## Delivered, record owed (N)` table, and show it in Incomplete briefs as
   `delivered, record owed (row: <status>)`, never plain todo.
5. Add the changelog fragment.

## Deliverables

- `statusgen/recordowed.go` and `statusgen/recordowed_test.go`.
- The wiring in `boardhonesty.go`, `nextup.go`, `emit.go` and `model.go`.
- `changelog/desk-reconcile-held-visible-8008.md`.

## Verify

Commands run from this repository root. Each row greps the exact PASS line, so a selector that
matches nothing fails the row.

| # | Class | Command | Expect |
|---|-------|---------|--------|
| 1 | check:ci | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -timeout 900s -v -run '^TestRecordOwedClassify$' . > "$out" && grep -F -- "--- PASS: TestRecordOwedClassify " "$out")` | exit 0; PASS line printed. The design-record-only, ruling-only, both, no-decision-issue, docs-only-witness and not-blocking cases each get the owner and next act Task 3 names |
| 2 | check:ci +flow | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -timeout 900s -v -run '^TestRecordOwed(DesignRecordRow\|RulingRow\|BothMissingRow)$' . > "$out" && grep -c -F -e "--- PASS: TestRecordOwedDesignRecordRow " -e "--- PASS: TestRecordOwedRulingRow " -e "--- PASS: TestRecordOwedBothMissingRow " "$out" \| grep -qx 3)` | exit 0. A row held for a missing design record, one held for a missing ruling and one held for both are each named through `applyPhantomHolds`, kept out of Next-up, and their README rows are unchanged |
| 3 | check:ci +mutation | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -timeout 900s -v -run '^TestRecordOwedAdmittedRowNotNamed$' . > "$out" && grep -F -- "--- PASS: TestRecordOwedAdmittedRowNotNamed " "$out")` | exit 0; PASS line printed. A row in the held list that the reconcile would admit today is not named |
| 4 | check:ci | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -timeout 900s -v -run '^TestRecordOwedBoardRender$' . > "$out" && grep -F -- "--- PASS: TestRecordOwedBoardRender " "$out")` | exit 0; PASS line printed. The board shows the row as delivered, record owed, never plain todo, names it once in Next-up, and the awaiting count is 0 |
| 5 | check:ci +neighbour | `(cd statusgen && GOWORK=off go test -count=1 -timeout 900s -run 'TestPlannerFlipHeld\|Phantom\|NextUp\|Awaiting\|Reconcile' .)` | exit 0; the flip-held planner, board-honesty, Next-up, awaiting and reconcile tests still pass |
| 6 | check | `(cd statusgen && GOWORK=off go build -o "${TMPDIR:-/tmp}/sg-46" .) && "${TMPDIR:-/tmp}/sg-46" --root . --lint` | exit 0; output contains "LINT: PASS" |

## DoD

- Every Verify row passes on the merged head.
- On this repository's own board, each row the newest scheduled reconcile held and the
  reconcile still holds appears in `## Delivered, record owed` and not in the Next-up picks.

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

## Review
Gate: model (from frontmatter — all four risk answers no). Reviewer records verdict + date in the stream README table.
