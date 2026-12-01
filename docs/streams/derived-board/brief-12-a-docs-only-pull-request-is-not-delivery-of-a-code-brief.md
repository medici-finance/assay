---
brief: assay:assay:derived-board:12
title: A docs-only pull request is not delivery of a code brief
why: "The reconcile credits a merged pull request that names a brief as that brief's delivery. Two rules already set aside a pull request that only authored or only revised the brief, but a pull request that rewrites several briefs, a stream board, a design record or another planning document passes both and is credited as delivery of a brief whose code was never built. On 2026-11-25 two of the fifteen held rows were witnessed this way. This brief adds the missing rule: for a brief whose deliverables include code, a pull request that changed only documentation is not its delivery."
wave: 0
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
  - "medici-finance/assay#8008, ask 3: tighten the delivery witness"
  - "statusgen/briefauthoring.go at c08f450727: briefAuthoringOnly, briefRevisionOnly (medici-finance/assay#6091) and the nonDelivery seam both reconcile readers take"
  - "the 2026-11-25 scheduled reconcile commit on main: graph-execution/27 held on PR #3370 and desktools-v2/30 held on PR #4410"
  - "git diff --name-only of the two merges on main (207e928 for #3370, 1095a3a for #4410), read 2026-12-01"
  - freshness-checked 2026-12-01 @ c08f450727 (origin/main)
exec-tier: any
exec-tier-why: "One more classifier beside two existing ones, behind the same seam, with recorded fixtures."
domain: clear
outcome: none
consumers:
  - "statusgen/briefauthoring.go (nonDelivery, read by the reconcile Brief: trailer fold and the --backfill match): follow-up derived-board/12"
  - "the Delivered, record owed section (statusgen/46), which flags a docs-only witness for the brief owner: out-of-scope (unchanged; it sees fewer such rows)"
  - "deskdispatch's BriefAuthoringOnly and the shared brief_authoring_vectors.json: out-of-scope (unchanged; this rule is reconcile-only, like the revision rule)"
---

# Brief 12 — A docs-only pull request is not delivery of a code brief

## Context

files: `statusgen/briefauthoring.go`, `statusgen/briefauthoring_test.go` (planned), `statusgen/testdata/docs_only_witness/` (planned), `changelog/derived-board-docs-only-witness.md` (planned).

facts (c08f450727, 1 December 2026):
- `nonDelivery` (briefauthoring.go) is the one seam both reconcile readers take. It sets aside a
  declared partial delivery, an authoring-only pull request (it adds the brief's file and
  touches only boards, briefs and changelog fragments), a revision-only pull request (it touches
  only the brief's own file, its own board and changelog fragments) and an Evidence-only one.
  Anything else stays a witness. An unreadable file list derives unknown and refuses `--apply`.
- PR #3370 (merged 207e928, 2026-10-19) is credited as delivery of graph-execution/27. Its nine
  changed paths are a changelog fragment, the graph-execution board, briefs 22, 26 and 27 in that stream,
  three desk-tools briefs and `docs/streams/graph-execution/task-workflow-program.md`. The brief
  plans a loop-admin Go file under tools/desk/internal/loopengine, which does not exist on main.
- PR #4410 (merged 1095a3a, 2026-10-25) is credited as delivery of desktools-v2/30. Its two
  changed paths are `docs/streams/decisions/DR-gitlab-fleet.md` (added) and the brief's own file. The
  brief's deliverables are a Go command under `tools/desk/cmd/deskgitlab`.
- Neither pull request is authoring-only or revision-only: #3370 touches other briefs and a
  planning document, #4410 adds a design record.
- A re-homing pull request moves brief files and board rows between streams. It too touches
  only files under `docs/`.

layering: no new component. One more rule behind the existing `nonDelivery` seam.

design-fit:
  owner: statusgen (reconcile witness readers)
  contract: "a pull request is set aside only when the brief is a code brief and every file the pull request touched is documentation; everything else keeps today's answer"
  retires: []
  weight: "verbs 0, flags 0, refusals 0, rule-text lines about 6"
  why-add: "the two existing rules key on the brief's own file and miss a wider documentation change"

## Read first

- `statusgen/briefauthoring.go` (header comment, `briefRevisionOnly`, `nonDelivery`,
  `notImplementation`) and `statusgen/reconcilebackfill.go` `applyReconcileBackfillWith`.
- `statusgen/testdata/brief_authoring_vectors.json`: the shared vector this rule must not change.

## Ground rules

- The rule can only remove a witness. It never makes a pull request a witness that is not one
  today, and it never writes a README row.
- Reconcile-only, like the revision rule. Do not change deskkit's `BriefAuthoringOnly` or the
  shared vector file.
- Three-state: an unreadable pull-request file list stays unknown, as today. A brief file that
  cannot be read or parsed is not classified as a code brief, so the pull request keeps today's
  answer.
- Isolated branch and draft PR. Stop at `implemented`; a different identity verifies.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, do not guess.

## Task

1. **Classify the brief.** A brief is a code brief when its Context `files:` line or its
   `## Deliverables` section names at least one path outside documentation. A documentation path
   is one under `docs/` or `changelog/`, or any path ending `.md`. A brief that names no path,
   or names only documentation paths, is not a code brief.
2. **Classify the pull request.** A pull request is documentation-only when its file list is
   non-empty and every path, including both halves of a rename, is a documentation path.
3. **Set it aside.** In `notImplementation`, after the existing rules, report non-delivery for a
   documentation-only pull request of a code brief, with a reconcile NOTICE naming the pull
   request, the brief and the rule, in the style of the existing notices.
4. **Fixtures.** Record the two file lists from Context in `testdata/docs_only_witness/`, each
   with the brief's `files:` line as of c08f450727, and assert both are set aside. Add two
   counter-fixtures that must stay witnesses: a documentation brief delivered by a
   documentation-only pull request, and a code brief delivered by a pull request that also
   changes one Go file.
5. Add the changelog fragment.

## Deliverables

- The rule and its NOTICE in `statusgen/briefauthoring.go`.
- Tests in `statusgen/briefauthoring_test.go` (planned) and fixtures in `statusgen/testdata/docs_only_witness/`.
- `changelog/derived-board-docs-only-witness.md` (planned).

## Verify

Commands run from this repository root. Each row greps the exact PASS line, so a selector that
matches nothing fails the row.

| # | Class | Command | Expect |
|---|-------|---------|--------|
| 1 | check:ci +dereference | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -timeout 900s -v -run '^TestDocsOnlyWitnessFixtures$' . > "$out" && grep -F -- "--- PASS: TestDocsOnlyWitnessFixtures " "$out")` | exit 0; PASS line printed. The #3370 file list against graph-execution/27 and the #4410 file list against desktools-v2/30 are each reported as non-delivery with the NOTICE |
| 2 | check:ci +neighbour | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -timeout 900s -v -run '^TestDocsOnlyWitnessKeepsRealDelivery$' . > "$out" && grep -F -- "--- PASS: TestDocsOnlyWitnessKeepsRealDelivery " "$out")` | exit 0; PASS line printed. A documentation brief delivered by a documentation-only pull request, a code brief delivered by a pull request with one Go file, an unreadable brief file and an empty file list each keep today's answer |
| 3 | check:ci +mutation | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -timeout 900s -v -run '^TestDocsOnlyWitnessMutation$' . > "$out" && grep -F -- "--- PASS: TestDocsOnlyWitnessMutation " "$out")` | exit 0; PASS line printed. With the new rule switched off through its test seam, the #3370 fixture is a witness again, and the test asserts that it is |
| 4 | check:ci +flow | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -timeout 900s -v -run '^TestDocsOnlyWitnessBackfill$' . > "$out" && grep -F -- "--- PASS: TestDocsOnlyWitnessBackfill " "$out")` | exit 0; PASS line printed. Through `applyReconcileBackfillWith`, a documentation-only match for a code brief leaves the row at todo, and the trailer fold gives the same answer |
| 5 | check:ci +neighbour | `(cd statusgen && GOWORK=off go test -count=1 -timeout 900s -run 'Authoring\|Revision\|Backfill\|Reconcile' .)` | exit 0; the authoring, revision, backfill and reconcile tests still pass, including the shared-vector coupling test |
| 6 | check | `(cd statusgen && GOWORK=off go build -o "${TMPDIR:-/tmp}/sg-db12" .) && "${TMPDIR:-/tmp}/sg-db12" --root . --lint` | exit 0; output contains "LINT: PASS" |
| 7 | check | `statusgen --root . --consumers --brief assay:assay:derived-board:12 --base c08f45072754e77a6979a59113904b16a7c31cd1` | pre-merge, on the authoring branch: exit 0; summary 0 corroborated, 0 disproved, 3 unchecked. The delivery PR re-routes each `follow-up derived-board/12` entry to `fixed-here` and pins this row to `--delivery` (its merge commit) and `--base` (that commit's first parent); it then expects every code path named here to be corroborated, none disproved |

## DoD

- Every Verify row passes on the merged head.
- A dry-run reconcile on main no longer credits PR #3370 to graph-execution/27 or PR #4410 to
  desktools-v2/30.

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

## Review
Gate: model (from frontmatter — all four risk answers no). Reviewer records verdict + date in the stream README table.
