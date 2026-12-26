---
brief: assay:assay:desk-tools:02
title: Generalize — batch-fanout as the second drain-engine consumer (contract validation)
wave: 1
depends: []
unblocks: []
effort: M
gate: human
gate-why: >-
  Cutover of the standing fanout window to an engine-driven pool that dispatches worker agents
  autonomously is a human's call; implementation dispatches normally, and the gate binds the
  cutover plus sign-off, not the implementation.
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
authored: 2026-07-19 by Fable design session; re-homed to the desk-tools board 2026-08-26
sources:
  - "The drain-engine architecture and its batch irreducibles — the six-hook contract this brief validates against a second consumer."
  - "The worker-desk role: a standing pool-of-8, refill-on-completion, orphan-resume priority, and the claims protocol the pool obeys."
exec-tier: any
exec-tier-why: the contract and reference consumer exist already; this is an adapter implementation against a frozen interface.
why: >-
  A contract with one consumer is an implementation detail. batch-fanout is the second and
  hardest-fitting drain consumer — Land() is a near-no-op (the worker's draft PR is the
  artifact), the pool is a standing N=8 with orphan-resume priority, and dispatch tiering is
  effort × exec-tier instead of a flat floor. If the engine contract survives this consumer
  unchanged, it is real; if it needs a new hook, that is a design finding to file, not a hook
  to add.
version: 1
id: edc0d376-9699-4fa4-aa64-d10c8006f318
files:
    - tools/desk/cmd/fanoutloop/
    - tools/desk/internal/loopengine/
holds:
    - id: Q1
      ask: Is four hours the right age for calling work orphaned? No source says why, and the code does not enforce it yet.
      why: 'orphan age threshold = >4h @ tools/desk/cmd/fanoutloop/adapter.go:50 (and board.go:129) — OPEN QUESTION for the gate: the value exists only in comments and in the brief''s facts; the code does not enforce it, because the orphan source returns nil in the offline reference build (adapter.go:481, "wired at cutover"). No source says why 4 hours is right, and there is no literal in code to derive against until the cutover wires the orphan sweep.'
      state: open
      on-card: true
checks:
  - id: "1"
    class: host
    run: cd tools/desk && GOWORK=off go test ./... -count=1
    expect:
      - {kind: exit, op: ==, value: "0"}
  - id: "2"
    class: host
    run: cd tools/desk && GOWORK=off go test ./cmd/fanoutloop/... -run Pool -count=1 -v
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)--- PASS: .*refill'}
      - {kind: stdout, op: regex, value: '(?m)--- PASS: .*resume-priority'}
    text: ≥2 (standing-pool + orphan-priority both exercised)
  - id: "3"
    class: host
    run: cd tools/desk && GOWORK=off go test ./cmd/fanoutloop/... -run 'Serial' -count=1
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: (out-of-repo second-in-flight refused)
  - id: "5"
    class: host
    run: cd tools/desk && GOWORK=off go test ./cmd/fanoutloop/... -run 'DispatchPrompt_CarriesSkill' -count=1
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: (the dispatch template carries the batch worker essentials and the gate:human cutover stop-point; the staged batch-fanout skill repoint diff is the human cutover's input, read at the gate, not by this row)
  - id: "6"
    class: host
    run: cd statusgen && go run . --root .. --lint
    expect:
      - {kind: exit, op: ==, value: "0"}
---

# Brief 02 — batch-fanout as second engine consumer

## Dependencies
The drain engine and its reference consumer this originally depended on have landed outside
this stream (done + reviewed), so no typed `depends:` edge remains. The engine contract is
FROZEN for this brief: any needed engine change is a STOP + design finding, never a hook added
here.

## Context
files: `tools/desk/cmd/fanoutloop/` (new adapter), `tools/desk/internal/loopengine/` — (consume only — contract changes are out of scope), plus the batch-fanout skill (staged repoint, cutover human).

facts:
- SelectQueue = the Next-up board regenerated in the loop's own worktree (fresh `origin/main`
  fetch each cycle); excludes dep-incomplete briefs and issue-loop placeholder rows; the
  4-per-stream cap and staleness exclusion are already applied upstream — the adapter consumes,
  never re-implements.
- Pool = standing N=8, refill on completion, orphan-resume takes priority over fresh dispatch:
  the orphan sweep (open PRs owing worker action >4h, no live claim) is part of OnIdle AND the
  per-cycle scan.
- Land() ≈ no-op by design: the worker's draft PR is the durable artifact; Land only clears the
  claim once branch-as-claim takes over (the worker's first push) and records the handle in the
  dispatch log.
- TierPolicy = effort × exec-tier (S session-tier, M/L cheap-tier; `exec-tier: strong` →
  session-tier only, prompt carries the cheap-pickup STOP text). gate:human briefs dispatch
  normally (the gate binds approval, not implementation).
- Out-of-repo serialization: a brief whose Context declares `out-of-repo files:` is
  engine-serialized — max ONE in flight across all streams; the engine checks in-flight
  claims/PRs for overlapping declarations (a typed check, not prose).
- Worker-prompt essentials stay per-loop prose in the dispatch template (merge-never-rebase,
  one brief = one branch = one PR, Monitor-own-PR, no-shared-paths).

## Ground rules
- NEVER git push to main / trigger workflows / run mutating kubectl. Branch + draft PR only.
- Stop at `implemented`; cutover of the standing fanout window is the human's act — stage the
  skill diff, report the cutover stop-point.
- Contract freeze binds hardest here: any needed engine change → STOP, file the design issue,
  report NEEDS_CONTEXT.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. `cmd/fanoutloop` adapter implementing the six hooks per facts; dispatch prompt template
   carrying the batch worker essentials verbatim from the current skill.
2. Fixture drill: pool fills to 8, refills on completion, orphan-resume preempts fresh dispatch,
   issue-loop placeholder rows skipped, out-of-repo serialization refuses a second in-flight
   declaration.
3. Negative tests: claim collision with a concurrent (fixture) issue-loop claimant via the
   shared claims dir; cap-starved pool fills remaining slots with orphan resumes before idling
   a slot.
4. Stage the batch-fanout skill repoint diff (irreducibles stay) in the PR body.

## Verify (executable — no prose-only DoD items)

## Evidence
<!-- appended at verification time by a NON-implementer: one row per Verify item. -->

### Verification — 2026-09-25 (assay-verifier-app[bot] @ 893cd6114b03 (claude-opus-5-5[1m]) (on-behalf-of human:ian))

VERIFY: BLOCKED — 4/6 pass, 1 could-not-check (environment), 1 could-not-check (check-definition), 0 implementation fail.

Correction 2026-09-27: row 4's pass is vacuous on merged main. `git diff --stat origin/main` compares main against itself, and the witness output hash `e3b0c44298fc` is the empty-output hash. Row 4 is therefore held as could-not-check (check-definition, #1657 class), and the witness-proven count is 3/6.
Non-implementer run from a worktree cut detached at merged main 893cd6114b0382a1f71e6ef763c6601a5e19d270,
darwin/arm64, offline (KUBECONFIG=/dev/null). Execution witness below is the verbatim output of
`statusgen verifyrun --brief` (statusgen built from this tree); the hand-written table after it records the
direct runs and the reading of each row. gate: human — Evidence only; the status stays `implemented` and the
sign-off belongs to the human gate.


Hand-written rows (direct, non-hermetic runs at the same tree):


Risk-bearing values (enumerated over the fanoutloop adapter: adapter.go, tier.go, board.go, plus the worker-desk width policy it reads; risk metadata: irreversible no, all flags no — every entry below is a reversible operational knob, fixable by an edit and a redeploy):

- RISK-VALUE: DERIVED — out-of-repo in-flight cap = 1 (any other in-flight out-of-repo id makes the item taken) @ tools/desk/cmd/fanoutloop/adapter.go:454-455 — the brief's facts pin "max ONE in flight across all streams"; the loop returns taken on the first other id, which is exactly a cap of one. Wrong-value effect: concurrent writers to the same out-of-repo files; reversible.
- RISK-VALUE: DERIVED — TierPolicy effort S = TierSession @ tools/desk/cmd/fanoutloop/tier.go:42-43; effort M/L/unspecified = TierCheap @ tier.go:44-45; exec-tier strong = TierSession @ tier.go:35-36 — the brief's facts pin "S session-tier, M/L cheap-tier; exec-tier strong session-tier only". Unspecified-to-cheap is the adapter's own fail-safe (never silently promote unknown work). Wrong-value effect: cost leak or under-powered pickup; reversible.
- RISK-VALUE: DERIVED — orphan resume = TierCheap @ tools/desk/cmd/fanoutloop/tier.go:38-39 — not in the brief's facts; the adapter's stated reason is that a resume is bounded rework against stated findings. Reversible.
- RISK-VALUE: DERIVED — worker-desk Default width = 8 @ tools/desk/internal/deskkit/width.go:211 — the brief's facts pin "Pool = standing N=8"; the width policy now lives in the roster table (moved there after this brief), bounded by the per-PR write budget. Related entries not introduced by this brief: DeclaredMax = 12 @ width.go:212 and DefaultReserve resume = 2 @ width.go:217 (added by a later brief). Reversible.
- RISK-VALUE: NAMED, NOT DERIVED — orphan age threshold = >4h @ tools/desk/cmd/fanoutloop/adapter.go:50 (and board.go:129) — OPEN QUESTION for the gate: the value exists only in comments and in the brief's facts; the code does not enforce it, because the orphan source returns nil in the offline reference build (adapter.go:481, "wired at cutover"). No source says why 4 hours is right, and there is no literal in code to derive against until the cutover wires the orphan sweep.

## Review
Gate: human (cutover of a standing desk window). Reviewer confirms (a) the engine contract is
byte-identical to the reference consumer's (Verify row 4 — a changed contract means this brief
failed its purpose and files the design issue instead), (b) upstream-applied policy (caps,
staleness) is consumed, never re-implemented, (c) orphan-resume priority and out-of-repo
serialization are typed checks with negative tests, (d) gate:human briefs dispatch normally with
the cutover stop-point protocol in the prompt template.

## Withdrawn checks

Nobody has to do these any more, and none of them holds the brief up. What they last answered stays in its records.

- **Check 4:** Withdrawn by the owner on 25 December 2026. The check was to show that the work left the shared engine alone. The work arrived on 18 August in one import that also changed the engine, so no range of commits can show it; today the check compares main with itself.
