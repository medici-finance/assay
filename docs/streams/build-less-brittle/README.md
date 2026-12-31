---
stream: build-less-brittle
repo: medici-finance/assay
serves: assay
status: active
priority: P0
track: platform
issues: [1660]
board: generated
spec: docs/streams/build-less-brittle/spec.md
---

# build-less-brittle: change the processes that grow brittle code

The desk machinery grows symptom by symptom. Intake files "X refused Y", a worker fixes exactly
that, and review checks the fix is correct but not whether it is in the right place or should
exist. Nothing in the loop removes anything, so each fix can become the next bug: #1145 → #1274
→ #1631 → #1650 is one credential chain. This stream changes **intake, authoring, the worker and
review**, not the tools. It moves the unit of work from the symptom to the mechanism, and it
makes weight visible and approved.

The spec ([`spec.md`](spec.md)) is approved by the driver's merge of the pull request that lands
this stream, which also lands briefs 01–13 citing it, so its header reads `**Status:** routed`
(`spec/lifecycle-v1.md` §8.2, §8.4).

## End state

- Symptoms attach to `error-class` issues. A class that recurs gets a design brief, not a
  point fix.
- Every new brief carries `design-fit:` (owner, contract, retires, weight, why-add).
- A worker's second fix in a class becomes a design note. Every PR body reports measured
  `## Weight`.
- Any PR that adds weight or a rule passes a strong-tier design-fit stage first. `design-fit`
  is a scope basis and a finding class: advisory at landing, blocking by a later recorded
  decision (D-A), then calibrated by the existing reversal-rate rule.
- `go test` reports (advisory at landing) and, once promoted, fails when a ratcheted
  dimension grows past its ceiling without the driver's `grow` reply.
- `docs/contracts.md` names one owner per meaning and registers every rule. A monthly diet
  asks keep-or-retire in one reply and never deletes by itself.
- Every skill and kit this stream edits ends at or below its starting line count.
- A hotspot report from git history (churn × complexity, temporal coupling) nominates modules;
  class defect history confirms; a `brittle` mark lands in `docs/contracts.md` and on the
  board as a findings entry. Every mark binds to one strong-tier investigation that reads the
  original intent against what happened and recommends reconcile, redesign or accept.
- Three architectural fitness functions run as `go test`: dependency direction, the hub's
  import allow-list, and one declared implementation per registered meaning.
- Regression tests are a ratchet: every fix's test carries `// regression: #<N>`, a tagged
  test leaves only with a `Retires-test: <name> — <why>` trailer, and a `go test` report
  lists every departure without one for the reviewer to judge. It never blocks by itself.
- Before any `redesign`, an oracle: intent (the investigation's reconciled reading), failure
  modes mapped to their tagged tests, characterization tests generated over the public
  surface and triaged keep / drop / unknown, the invariants, and an acceptance rule with the
  triage recorded in the PR body.
- On a threshold class, a brittle mark or a two-strikes stop, one strong-tier session runs
  the investigation, assembles the oracle and drafts the refactor PR itself, asking the
  driver exactly one typed decision, only for what the record does not settle.

## Investigation records without a new platform

The 2026-09-28 amendments to briefs 04, 09 and 13 make existing class attachments,
investigations and oracle handoffs traceable by scope, time and evidence reference. The
records keep missing evidence and unverified outcomes explicit. No new brief, gate,
service or dependency on a desk-tool redesign is introduced; later collectors can read
these artifacts without becoming another owner of their meaning.

## Structured inputs and revision-aware handoffs (2026-09-30)

The [spec clarification](spec.md#work-input-and-handoff-clarification--2026-09-30) refines
unfinished briefs 04, 09 and 12: preserve evidence/intent, carry the next action, and
revalidate conclusions whose inputs change. It uses existing records and line budgets.
Graph execution can consume them without becoming a blocker. Current gates, waves,
M1–M6/C1–C4 and implemented-brief status remain unchanged.

## Briefs

<!-- statusgen:briefs:begin -->
| # | Brief | Wave | Effort | Status | Verified | Reviewed |
|---|-------|------|--------|--------|----------|----------|
| 01 | [Semantic-owner index in docs/contracts.md — one meaning, one home](brief-01-semantic-owner-index.md) | 0 | M | done | 2026-09-25 assay-verifier-app[bot] @ 7aa3835d7f33 | 2026-09-30 assay-reviewer-app[bot] (approved PR #1671 @ d44d6ef3292216341ec8b82741cfc925e3e1c79c) |
| 02 | [design-fit: in every new brief — owner, contract, retires, weight, why-add](brief-02-design-fit-in-briefs.md) | 1 | M | done | 2026-10-04 claude-opus-5-5-verifier @ d6662bbc6b4f | 2026-11-02 assay-reviewer-app[bot] (approved PR #1842 @ 43c692117f860a2dcdcf15dff523251d5642e768) |
| 03 | [Weight counter and CI ratchet (a Go test, not a verb)](brief-03-weight-ratchet.md) | 0 | M | done | 2026-09-25 assay-verifier-app[bot] @ 7aa3835d7f33 | 2026-09-27 assay-reviewer-app[bot] (approved PR #1672 @ 0662681ce2588e4a156968be794de94595c53952) |
| 04 | [Intake files by error class; a recurring class triggers a design brief, not another point fix](brief-04-intake-by-error-class.md) | 2 | M | done | 2026-10-04 claude-opus-5-5-verifier @ d6662bbc6b4f | 2026-11-24 assay-reviewer-app[bot] (approved PR #1876 @ af83915e60e57f847700432263895a4f94d709ab) |
| 05 | [Worker two-strikes: the second fix in a class becomes a design note; PR bodies report measured weight](brief-05-worker-two-strikes-and-weight.md) | 3 | M | verified | 2026-12-28 assay-verifier-app[bot] @ 09b206ccb8dd (dispatched as claude-opus-5-6 by assay-desk-app[bot]) | — |
| 06 | [Design-fit review stage: right layer, should it exist, what does it replace — before correctness; advisory at landing, blocking by a later recorded decision](brief-06-design-fit-review-stage.md) | 2 | M | verified | 2026-12-31 assay-verifier-app[bot] @ 60a404efff0d (dispatched as claude-opus-5-6 by assay-desk-app[bot]) | — |
| 07 | [Rule register (owner, invariant, justifying issue, catch source) and the monthly rule diet](brief-07-rule-register-and-diet.md) | 1 | M | done | 2026-09-30 assay-verifier-app[bot] @ 35496323b8fc | 2026-09-30 assay-reviewer-app[bot] (approved PR #1846 @ adc753ecdf5f19417405408fc813ba4997270bdb) |
| 08 | [Hotspot metric (churn × complexity, temporal coupling) from git history, and the brittle mark](brief-08-hotspot-metric-and-brittle-mark.md) | 1 | M | done | 2026-09-30 assay-verifier-app[bot] @ 35496323b8fc | 2026-09-30 assay-reviewer-app[bot] (approved PR #1850 @ 47604cb9c363336ba0ee46717ae7120979b4a859) |
| 09 | [Brittle investigation: a strong-tier task template that reads the original intent and the issues found, and recommends reconcile, redesign or accept](brief-09-brittle-investigation.md) | 3 | M | verified | 2026-11-02 assay-verifier-app[bot] @ 2c6c21336a60 (claude-opus-5-5) | — |
| 10 | [Architectural fitness functions in CI: dependency direction, the hub's import allow-list, and one implementation per registered meaning](brief-10-fitness-functions.md) | 2 | M | done | 2026-12-31 assay-verifier-app[bot] @ 60a404efff0d (dispatched as claude-opus-5-6 by assay-desk-app[bot]) | 2026-11-02 assay-reviewer-app[bot] (approved PR #1930 @ d16e13702ba88e58abb3d3814ec7723904e7c9ef) |
| 11 | [Regression tests are a ratchet: every fix ships a tagged bug-reproducing test, a tagged test leaves only with a Retires-test: trailer, and a report lists what left untagged for review to judge](brief-11-regression-test-ratchet.md) | 4 | M | verified | 2026-11-02 assay-verifier-app[bot] @ 2c6c21336a60 (claude-opus-5-5) | — |
| 12 | [The refactor oracle: what a redesign is coded against — intent, failure modes, triaged characterization tests, invariants, and an acceptance rule](brief-12-refactor-oracle.md) | 5 | M | done | 2026-12-04 assay-verifier-app[bot] @ 76a42880d740 (claude-opus-5-5) | 2026-12-05 assay-reviewer-app[bot] (approved PR #3916 @ 15b2821d066fb1cbc352c4cf90755ff2f7512d35) |
| 13 | [Incident-time refactor by an agent, with one human residue: the strong-tier session runs the investigation, assembles the oracle, drafts the refactor PR, and asks the driver exactly one typed decision, only for what the record does not settle](brief-13-incident-refactor-by-agent.md) | 6 | L | in-progress | — | — |
| 14 | [Bind consumer acceptance obligations to immutable delivery provenance before post-merge dispatch](brief-14-bind-consumer-acceptance-obligations-to-immutable-delivery-provenance-before-post-merge-dispatch.md) | 0 | M | verified | 2026-11-02 assay-verifier-app[bot] @ 2c6c21336a60 (claude-opus-5-5) | — |
| 15 | [Witness inputs are recorded, not parsed](brief-15-witness-inputs-are-recorded-not-parsed.md) | 0 | L | withdrawn | — | — |
<!-- statusgen:briefs:end -->

## Critical path

```
01 semantic index ──► 02 design-fit in briefs ──► 04 intake by class ──► 05 worker two-strikes ──► 11 test ledger ──► 12 oracle ──► 13 agent refactor
        │                       │                        │                     ▲                   ▲                 ▲              ▲
        ├──► 07 rule register ──┴──► 06 design-fit review stage ───────────────┼───────────────────┘                 │              │
        │            │                                   │                     │                                     │              │
        │            └──► 10 fitness functions ──────────┼─────────────────────┼─────────────────────────────────────┘              │
        │                                                └──► 09 brittle investigation ──────────────────────────────┴──────────────┘
        └──► 08 hotspot metric + brittle mark ───────────────┘
03 weight ratchet ──────────────────► 06, 07 ──────────────────────────────────┘
14 delivery-binding design (implemented outside this stream: statusgen/36 ──► statusgen/37 I-1 to I-3 ──► statusgen/29 I-4; owners' holds below)
15 recorded witness inputs (independent of 01–14; gate: human — ruled option 1 on its decision issue; dispatchable once it merges)
```

**Longest chain:** `01 → 02 → 04 → 05 → 11 → 12 → 13` (seven briefs). Before the
third-pass amendment it was `01 → 02 → 04 → 05` and, of equal length, `01 → 02 → 04 → 09`.
An adopting project's go-live needs 02 and 04–07 merged, then a release that embeds the
amended kits; the three later briefs reach the installed binary at the release after that.

**Head: brief 01.** The spec approval rides the merge that lands this stream (spec §10 D-C);
after it, 01 and 03 dispatch at once.

**Tempting-but-unverified step: 04's parking.** The procedure parks design-owed symptoms with
the existing `blocked` status. Next-up does skip non-`todo` rows (`statusgen/nextup.go:408, 699`)
and `blocked` is a valid token (`statusgen/checks.go:16`). What is **not** verified is whether
the issue scanner preserves a hand-set status when it regenerates a placeholder. 04's Task
step 1 checks this first. If the scanner overwrites it, 04 stops with NEEDS_CONTEXT, and a
scanner fix becomes the real head of the 04 → 05 chain.

**Verified at authoring (2026-09-24 @ `f7bde6bfa`):**

- `ci.yml` runs `go test ./...` in `tools/desk` on push and pull_request, so 03 needs no
  workflow change.
- `deskfile attach` exists, refuses closed issues, and is unbudgeted. `deskfile new` is
  budgeted at 3 per 24h.
- `ScopeBases()` is pinned to the review kit's `reviewscope` block by
  `TestReviewScopeKitMatchesModel`, so 06 must change both together.
- `TestDefectClassClauseIsOneWordingAcrossImplementerKits` requires the token `ALLOW-LIST` in
  worker clause 14. The add-a-guard obligation is itself pinned by a test, so 05 retires the
  token with the obligation.
- An edge into another repository's stream reads as "unknown stream" to a single-root lint.
  A project that adopts this stream from its own tracker therefore depends on it through
  `facts:` preconditions only.

## Dependency waves

| Wave | Briefs | Starts when |
|---|---|---|
| 0 | 01, 03, 14, 15 | this stream merged (the spec approval); 14 is independent of 01–13 and its implementation is owned outside this stream (below); 15 is ruled and starts once it merges |
| 1 | 02, 07, 08 | 01 merged (07 also after 03) |
| 2 | 04, 06, 10 | 02 merged (06 also after 03 and 07; 10 after 01 and 07) |
| 3 | 05, 09 | 03 and 04 merged (09 after 04 and 08) |
| 4 | 11 | 05, 06 and 07 merged (it edits the same kits and register) |
| 5 | 12 | 09, 10 and 11 merged |
| 6 | 13 | 05, 09 and 12 merged; its rehearsal needs the driver's one `residue: default` reply |

**Delivery-binding implementation (2026-12-09).** The implementation table in
[the design record](design-delivery-binding.md#implementation-briefs) adds
no brief to this stream. The fixed-delivery planning amendment (#4579, merged 2026-11-05)
assigned I-1 (the binder), I-2 (`--delivery bound` in the checker) and I-3 (the staged CI job
and tag ruleset) to statusgen/37, and I-4 (authoring guidance) to statusgen/29. It introduced
no new brief ID. statusgen/37 waits on statusgen/36; statusgen/29 waits on statusgen/27 and
statusgen/37. The design record's three decisions (D1 to D3) are ruled, each option a:
[D1](https://github.com/medici-finance/assay/issues/4380#issuecomment-7559924424),
[D2](https://github.com/medici-finance/assay/issues/4381#issuecomment-6528600579) and
[D3](https://github.com/medici-finance/assay/issues/4380#issuecomment-7560992903).
Those rulings do not lift the owners' own holds. statusgen/37's Ground rules keep FDV-SUBJECT
pending until it is ruled under its own reply token, and statusgen/37 and statusgen/29 both hold
the fixed-subject, historical-subject and row-reuse policy for its own authority decisions
(FDV-SUBJECT, FDV-HISTORY and FDV-REUSE in
[the fixed-delivery proposal](../../proposals/fixed-delivery-verification/README.md#authority-and-decisions-before-implementation)).
Each owner's "Delivery-binding rulings — 2026-12-09" section says what D1 to D3 settle for it
and what they leave open.
A dry-run planner, `statusgen delivery-bind --dry-run` (#7877), already previews a binding
and writes no tag. I-1 extends it; it does not add a verb.

**Third-pass amendment (2026-09-24).** Briefs 11–13 were added, and two open decisions were
settled (spec §10): D-A, the ratchet and `design-fit` start advisory for a month and are
promoted by a later recorded decision keyed to the project's baseline measurements (03, 06
amended); D-B, two-strikes is a hard stop with `bleed` only for production-down or security
fixes (05 amended). The driver ratified both from their own account on #1660
([ratification comment](https://github.com/medici-finance/assay/issues/1660#issuecomment-5826448154), 2026-09-25). Approving the spec itself (D-C) is still the
driver's merge of the pull request that lands this stream. The three briefs answer "what do we refactor
against": briefs plus incidents are not sufficient; the answer is a tagged, ratcheted
regression suite (11), an oracle assembled before any redesign (12), and one strong-tier
session that runs the loop with one human residue (13).

**SOTA amendment (2026-09-24, second pass).** Briefs 08–10 were added after a survey of what
mature teams do about brittle code (spec §11, sources inline): a hotspot ranking
from git history rather than complexity alone, a mark that binds to an actionable
investigation, and executable architecture rules. The "no logic in main()" shape rule belongs
to a separate desk-tool redesign and is deliberately not here; the rule that is here is "one shared
meaning, one implementation".

## Batch re-witness

Named by build-less-brittle/15 (Task step 9). It has not been run; the verify desk runs it
after the implementation merges.

- **Who runs it.** The verify desk, as a non-implementing identity, with writing-form
  `verifyrun` under the read-set recorder on a Linux host (a container qualifies).
- **Which revision.** The first main commit that contains the merge of the implementation PR
  for build-less-brittle/15 (not the docs PR that authored the brief), the same commit for every
  row.
- **Per-brief trees.**
One fresh detached worktree per brief
  at that revision. Each brief's rows run in a tree that is clean apart from that brief's own
  Evidence and read-set files, so no witness is `+dirty` from another brief's edits. When its
  rows finish, the brief's Evidence rows and read-set files are committed together, in one
  commit, to a per-brief branch. Nothing is pushed to main or merged yet.
- **Bound.** The briefs at `verified` whose only hold is `wrong-revision`, as listed by
  `statusgen --coverage --json` at that revision before the run starts (133 at 5ddf5a317).
  Nothing is added mid-batch.
- **Pre-landing checks.**
Nothing lands until the pre-landing checks pass
  over the whole batch. They run after every brief's branch exists, over all of them merged
  into one batch tree: the dry-run release count with the batch's witnesses, recorded in the
  batch's Evidence PR; and a re-run at the main head of ten released claims whose rows are not
  go rows. That re-run is the one check behind non-go rows, which have no compile-input floor.
  Any re-run that disagrees with its released witness stops the batch: no brief lands, and the
  disagreement is filed as a finding.
- **Landing.** Only after both checks pass, through the ordinary Evidence-PR flow. Each brief's
  rows and read-set files keep their one-commit pairing.
- **Failures.** A row that fails takes the ordinary red path and is never re-run to green.
- **Exclusions.** History-reading rows and rows that run a prebuilt tool gain nothing from the
  re-witness: their read sets record a history entry or an untraceable exec, so their scope stays
  conservative either way.

## Shared conventions

- **Net ≤ 0 lines** for every skill or kit a brief edits. Each such brief carries a line-count
  row that compares the file at the brief's own change against the file just before it. The
  counts quoted in `facts:` are for scale only; main moves, so no row caps at a typed number.
- **Rows that compare against "before this brief" derive their base in the command, never
  `HEAD~1`.** On merged main, the change is the oldest first-parent commit carrying
  `Brief: build-less-brittle/NN` that touches anything outside `docs/streams/` and
  `changelog/` (the implementing squash-merge, not the authoring or Evidence commit), and the
  base is its parent. Before merge, the base is the merge-base with main and the tip is `HEAD`.
  An empty range fails the row instead of passing it.
- **Every brief carries its own `design-fit:` block.** The stream uses what it introduces.
- **No new verb, flag, status token or workflow.** Reuse `deskfile attach`, labels, the `blocked`
  status and `go test`.
- **Consolidate meaning; preserve independent enforcement.** A second owner is a finding. A
  second enforcement point at a different trust boundary is a layer.
- **Human gates are one typed reply:** `grow <PR#>`, `retire <ids>; keep rest`, `bleed`,
  `keep`/`revert`, `promote …`/`hold`, `residue: default` (or `residue: keep …; drop rest`).
  A reply counts only when its author, read from the forge, is the driver's own login (a
  project value). A reply from any other login is quarantined and never acted on (spec §4.7).
- **A test is tagged, and leaves with a reason.** `// regression: #<N>` above every fix's
  test; `Retires-test: <name> — <why>` on every deletion or rename; the ledger report is a
  rubric for the reviewer, never a gate.
- **Nothing is refactored against recollection.** A `redesign` has an oracle first, and the
  triage table lands in the PR body.
- **Independent of any desk-tool redesign.** Nothing here waits on or calls one. Couplings are optional and
  listed in spec §6.
- **Verify rows** run from the repository root. Go rows `cd tools/desk` or `cd statusgen`
  (no root `go.mod`).
- A changelog fragment ships with every PR.
