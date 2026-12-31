---
stream: derived-board
repo: medici-finance/assay
serves: assay
status: active
priority: P1
track: platform
board: generated
issues: []
---

# derived-board Stream

Make every lifecycle cell on a stream board — `todo` / `in-progress` / `implemented` /
`verified` / `done` — **derived by `statusgen` from things that already exist** (an open or
merged PR carrying a `Brief:` trailer, a `verifyrun` witness, an App approval at head, a
human ruling) and never hand-asserted again. The stream README's Briefs table becomes a
generated surface with exactly one writer, the same single-writer shape `STATUS.md` already
has. Brief frontmatter keeps only what cannot be derived: the authoring facts (`wave`,
`depends`, `effort`, `gate`, `risk`, …).

The change is a contract break for every adopter (a hand-edited surface becomes generated),
so it ships as **brief-v2 + statusgen/desk-tools `v1.0.0`**, with a `deskmigrate` migration
that `assay:upgrade-assay` applies, and a per-repo backfill that derives the historical
state from PR history and puts the drift in front of a human as a PR.

Why: the board lies in a specific, recurring way. A brief's deliverable merges and its row
still says `todo`, because the only thing that could flip it was a person remembering to
edit a prose table in a different file (measured 2026-08-22: `desk-containers/02` merged
with no README change; the class-1 sweep of 2026-08-21 hand-flipped dozens). Rule 30 of
`docs/brief-rules.md` already settled the principle for `verified`/`done` — a cell with a
machine-readable witness must not stay hand-asserted. This stream finishes the job for the
other three states, and removes the hand-edited table entirely. See [spec.md](spec.md).

**Applied:** the reconcile step this repo's own board workflow needed is live as the
hourly `reconcile` job in
[`.github/workflows/assay-statusgen.yml`](../../../.github/workflows/assay-statusgen.yml)
(promoted by a human push, as workflow-file pushes are the human's). It folds each brief's
lifecycle cell back out of `Brief:`-trailer PR history, trailer-only (the historical
branch/body fallback is a `--backfill` flag the schedule does not pass), and carries the
result as one draft PR on `board/reconcile`. The earlier staged
`.github/assay-statusgen.reconcile.patch` targeted the push-time regen job instead and is
retired: applying it now would add a second, `--backfill` reconcile beside the scheduled one.

**Desk-side writer, no workflow change needed:** the `deskreconcile` verb
(`tools/desk/cmd/deskreconcile`, see [tools/desk/README.md](../../../tools/desk/README.md))
runs `statusgen reconcile --backfill --apply` directly, from a verb the desk/worker App can
run, and carries the result as one draft PR on `board/reconcile`. Unlike the scheduled job it
passes `--backfill`, so it also folds in the historical branch/body fallback.

## Briefs

<!-- statusgen:briefs:begin -->
| # | Brief | Wave | Effort | Status | Verified | Reviewed |
|---|-------|------|--------|--------|----------|----------|
| 01 | [brief-v2 spec — derived lifecycle cells, generated table, reserved graph keys; public re-stage of brief-rules + template](brief-01-brief-v2-spec.md) | 0 | M | done | 2026-08-26 opus-4.8[1m]-verifier | 2026-09-02 assay-reviewer-app[bot] (approved PR #156 @ 112b206fee74b470016be325dc7c2dfeff670931) |
| 02 | [`Brief:` trailer — the PR→brief link, required by deskpr create, linted on main](brief-02-brief-trailer.md) | 0 | M | done | 2026-08-26 opus-4.8[1m]-verifier | 2026-09-02 assay-reviewer-app[bot] (approved PR #156 @ 112b206fee74b470016be325dc7c2dfeff670931) |
| 03 | [`statusgen reconcile` — derive lifecycle state from PRs, witnesses, approvals and rulings; brief-v2 parser](brief-03-reconcile-derivation.md) | 1 | L | implemented | — | — |
| 04 | [generated Briefs table in every stream README + single-writer lint + scheduled reconcile PR](brief-04-generated-table.md) | 2 | M | implemented | — | — |
| 05 | [desk skills — reference the brief, never flip the cell (author-brief, worker-desk, pr-review-desk, verify-desk; public copies)](brief-05-skill-updates.md) | 1 | S | done | 2026-09-01 opus-4.8[1m]-verifier | 2026-09-02 assay-reviewer-app[bot] (approved PR #316 @ 7d9ab3f8a772155ef8e4347a16b5f25b421e23e6) |
| 06 | [v1.0.0 — deskmigrate statusgen-regen op, the v0.28.0→v1.0.0 migration, paired-versions bump, same-tag pin lint, brief-reading tools refuse v2 below v1](brief-06-v1-migration-and-cut.md) | 3 | M | implemented | — | — |
| 07 | [this repo's rollout — brief-v2 migration, scheduled reconcile, historical backfill as a drift-report PR; --backfill kept for the reconcile verb](brief-07-rollout-backfill.md) | 4 | L | in-progress | — | — |
| 08 | [witness ledger — the board writer records every merged-PR fact the fold reads, so a merged PR is read from the forge once, ever](brief-08-witness-ledger.md) | 2 | M | todo | — | — |
| 09 | [incremental reconcile — forge reads scale with open PRs plus PRs changed since the last regen, never with total PR history](brief-09-incremental-reconcile.md) | 3 | M | todo | — | — |
| 10 | [Complete candidate coverage for partial-delivery reconciliation](brief-10-complete-candidate-coverage-for-partial-delivery-reconciliation.md) | 0 | M | implemented | — | — |
| 11 | [Preserve incomplete delivery in the audited board cohort](brief-11-preserve-incomplete-delivery-in-the-audited-board-cohort.md) | 0 | M | verified | 2026-12-30 assay-verifier-app[bot] @ 50e4de9c2907 (dispatched as claude-opus-5-6 by assay-desk-app[bot]) | — |
| 12 | [A docs-only pull request is not delivery of a code brief](brief-12-a-docs-only-pull-request-is-not-delivery-of-a-code-brief.md) | 0 | M | done | 2026-12-05 assay-verifier-app[bot] @ 76a42880d740 (claude-opus-5-5) | 2026-12-05 assay-reviewer-app[bot] (approved PR #8357 @ 791999b832b0b8ff520266cd6a412030899b5050) |
<!-- statusgen:briefs:end -->

## Critical path

`derived-board/01` (the spec — what a cell may claim and from what) → `03` (the derivation
engine) → `04` (the generated table that replaces the hand-edited one) → `06` (the v1.0.0
migration and cut) → `07` (this repo's rollout + backfill; each consumer repo runs the same
sequence on its own board).

**The head was verified before authoring.** The tempting head is 03 (the engine) — it is the
biggest piece and the one people want to see working. It is not the head: without 01 the
engine has no contract for what "derived" means when the inputs disagree (a hand-asserted
`implemented` with no merged PR; a merged PR with no trailer; an offline run), and without 02
it has no reliable PR→brief edge to derive from and would fall back to guessing from branch
names — the class of "confident answer from an instrument that never looked" the house's
three-state invariant exists to forbid. Both 01 and 02 are unblocked at the base SHA: the
spec files exist in both repos (`docs/brief-template.md`, `docs/brief-rules.md`; the public
copies are 139 and 40 lines behind the private ones, which 01 also fixes), `deskpr create`
already owns the PR-body write, and `statusgen --lint` already parses `schema: brief-v1` on
416 of 422 briefs across the two repos. Smallest unblocking move: land 01 and 02 in parallel.

Tempting-but-wrong first step: "just add a `status:` field to the frontmatter and have the
tool keep it current". That relocates the hand-asserted cell from the README into the brief
file and still needs a second actor to write it — the exact shape that produced the phantom
rows. The cell is derived or it is not trustworthy; there is no third option.

## Dependency waves

- **Wave 0** — `derived-board/01`, `derived-board/02` (independent; parallelizable).
- **Wave 1** — `derived-board/03` (depends on 01 + 02), `derived-board/05` (depends on 01 + 02;
  small, parallel with 03).
- **Wave 2** — `derived-board/04` (depends on 03).
- **Wave 3** — `derived-board/06` (depends on 04; human gate — the release cut is irreversible
  under immutable releases).
- **Wave 4** — `derived-board/07` (depends on 05 + 06; scoped to this repo's rollout, its own
  scheduled reconcile having landed through the human-promoted workflow; consumer repos' rollouts
  are tracked on their own boards).

- **Wave 2 (forge-cost follow-on)** — `derived-board/08` (depends on 03): the witness ledger.
- **Wave 3 (forge-cost follow-on)** — `derived-board/09` (depends on 08): incremental reconcile.
  Both edit the staged workflow (`ci/staged-workflows/assay-statusgen.yml`) that a
  maintainer promotes, and 08 asks the maintainer to make `lint` a required check.

Path: `01 → 03 → 04 → 06 → 07`, with `02 → 03` joining at wave 1 and `05` running beside 03.
The forge-cost follow-on `03 → 08 → 09` is off that path: it changes what a regeneration
costs in rate-limited forge requests, not what a cell may claim. Its head is 08, because 09
has nothing to read until the ledger exists, and until the promoted workflow carries 08's edit every run is
today's full read.

## Shared conventions

- Every brief here is a toolkit brief: code under `statusgen/` and `tools/desk/`, docs under
  `docs/`, skills under `plugins/assay/skills/`. The private toolkit's copies of the skills
  and spec docs are consumers (`consumers:` lists them). The skills have one canonical home
  here and the overlay mirror is retired, so there is no re-stage step (brief 07, Task 3).
- Three-state instrument invariant (brief-rules §"Three-state instrument invariant") binds
  every derived cell: a cell is `todo`/`in-progress`/`implemented`/`verified`/`done` **only
  when the instrument looked**; when it could not (no network, API error, no trailer) the cell
  is `unknown` and the board says so. A derived negative is never a default.
- Feature branch + draft PR per brief; never commit `STATUS.md` on a branch; the PR body
  carries `Brief: derived-board/<NN>` from brief 02 onward (and should from day one — it is
  what the backfill in 07 will read).
- Public-tree content is self-contained: no private issue numbers, internal slugs, or
  withheld-doc paths in bodies, comments, or docs.

## Candidate-coverage proof (2026-10-20)

[derived-board/10](brief-10-complete-candidate-coverage-for-partial-delivery-reconciliation.md)
is a wave-0, bounded evidence-and-test follow-up for issue #2703. At c8c4020d1,
source fix c45ef4ec6 is merged through #3787: #735 is declared partial, while
the regression still enumerates five hardcoded candidates. The remaining work
independently establishes the candidate cohort and proves omission detection.
It does not reapply the source fix or wait for the optional witness ledger.

Its critical path is design review and human merge → cohort-proof implementation
→ independent review and human merge. Separately, the repaired source's downstream
chain remains legitimate board regeneration → fresh board trust admission,
independent reviews and human merge → independent graph-execution/28 verification
→ graph-execution/29. This proof neither supplies those receipts nor adds a new
runtime gate. Existing generated lifecycle cells remain producer-owned.

## Bounded partial-delivery repair — 20 October 2026

[Brief 11](brief-11-preserve-incomplete-delivery-in-the-audited-board-cohort.md)
authors the source-bound statusgen/26 repair and ten-row audit proof for issue #2703.
At main c8c4020d1, the existing declaration reader and admission/reconcile seams
already support it. **Wave 0**, independent of the proof-only derived-board/10
authored in merged [PR #3794](https://github.com/medici-finance/assay/pull/3794)
at fdc231b22 (merge da85bf699, 2026-10-20). The authoring is landed; its future helper is still unimplemented and is not a dependency.

Critical path: independent design review + human merge of brief 11 → source repair
and bounded regressions in a separate draft PR → reviewed human source merge →
normal producer regeneration → fresh board trust admission and independent reviews
→ human board merge → nonimplementer graph-execution/28 Verify → graph-execution/29.
The smallest unblocking move is the reviewed source declaration and meaningful
production-owner regression. A generated-cell edit would be overwritten and does
not repair the source. No workflow is triggered by this plan.

Both board reviews assessed the same ten changed rows: nine adequate scoped
deliveries and partial #3759. The correctness reconcile timeout remains
could-not-check; security separately reproduced the ten pairs while retaining
ten unknowns in its wider output. This bounded evidence does not clear all
historical candidates or reset the existing finding class. Tasks 3/4 and Verify 2
remain owned by statusgen/26. This plan delivers no Linux cellctl runtime,
Kubernetes deployment or independent verification; Windows is outside the outcome.
