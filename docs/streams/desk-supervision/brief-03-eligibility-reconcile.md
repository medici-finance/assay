---
brief: assay:assay:desk-supervision:03
title: Eligibility reconciliation — stop a run whose item became ineligible
why: >-
  "Merged or closed PR = done, stop, never push its branch again" is prose. A worker whose
  PR a human merged mid-run keeps working, and the recorded failures are re-pushes to merged
  branches and resumes of already-merged PRs read as drafts. Symphony refreshes tracker
  state for every running issue each tick and terminates the ineligible ones; the observer
  now has the tick and the stop primitive, so the rule can become a mechanical check that
  fires within one observer interval instead of a sentence a model has to remember.
wave: 2
depends: ["desk-supervision/01", "desk-supervision/02"]
unblocks: []
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
authored: 2026-09-02 by desk-supervision authoring session
sources:
  - "OpenAI Symphony SPEC.md §8.5 part B (tracker state refresh: terminal ⇒ terminate + clean; active-but-not-routable ⇒ terminate without cleanup; refresh failure ⇒ keep running, retry next tick) — https://github.com/openai/symphony/blob/main/SPEC.md"
  - "tools/desk/internal/loopengine/engine.go — measured 2026-09-02: no reconcile step; a running handle is only ever landed by its own result, the liveness timers, or the 120m StaleClaim backstop"
  - "tools/desk/internal/deskkit/prstate.go and disposition.go — the existing PR-state and disposition reads (merged / closed / SUPERSEDED / RESOLVED-ELSEWHERE) the check reuses"
  - "freshness-checked 2026-09-02 @ 30c9934"
exec-tier: strong
exec-tier-why: >-
  (b) and (c): the eligibility verdict joins forge PR state, the board row on origin/main
  and the claim record; a false "ineligible" stops live work and a false "eligible" is the
  status quo. Could-not-check must stay a no-op.
consumers:
  - "tools/desk/cmd/desksupervise/main.go tick: fixed-here (reconciliation is a step of the existing tick, not a second loop)"
  - "plugins/assay/skills/worker-desk/SKILL.md 'merged or closed PR = DONE' invariant: fixed-here (one sentence noting the mechanical backstop; the rule text itself stays)"
  - "tools/desk/cmd/deskwt (workspace cleanup on terminal items): out-of-scope (deskwt prune already removes fully-merged, clean worktrees on its own interval; reconciliation releases the claim and stops the run, it never deletes a worktree)"
version: 1
id: d7105cce-5ba1-40bf-bc43-2b66665654a5
files:
    - tools/desk/internal/loopengine/reconcile.go
    - tools/desk/internal/loopengine/reconcile_test.go
    - tools/desk/cmd/desksupervise/main.go
    - tools/desk/cmd/desksupervise/testdata/
checks:
  - id: "1"
    class: host
    run: cd tools/desk && GOWORK=off go test ./internal/loopengine/ -run 'Eligib|Reconcile' -count=1
    expect:
      - {kind: stdout, op: contains, value: ok}
      - {kind: exit, op: ==, value: "0"}
    text: exit 0; output contains `ok`
  - id: "2"
    class: host
    run: cd tools/desk && GOWORK=off go build ./cmd/desksupervise && ./desksupervise tick --dry-run --now 2026-09-02T12:00:00Z --claims-fixture cmd/desksupervise/testdata/pr-merged.json --observations-fixture cmd/desksupervise/testdata/alive-worker-obs.json
    expect:
      - {kind: stdout, op: contains, value: INELIGIBLE(pr-merged)}
      - {kind: stdout, op: contains, value: action=STOP+RELEASE}
      - {kind: exit, op: ==, value: "0"}
    text: exit 0; output contains `INELIGIBLE(pr-merged)` and `action=STOP+RELEASE`
  - id: "3"
    class: host
    run: cd tools/desk && GOWORK=off go build ./cmd/desksupervise && ./desksupervise tick --dry-run --now 2026-09-02T12:00:00Z --claims-fixture cmd/desksupervise/testdata/pr-closed.json --observations-fixture cmd/desksupervise/testdata/alive-worker-obs.json
    expect:
      - {kind: stdout, op: contains, value: INELIGIBLE(pr-closed)}
      - {kind: exit, op: ==, value: '0'}
    text: exit 0; output contains `INELIGIBLE(pr-closed)`
  - id: "4"
    class: host
    run: cd tools/desk && GOWORK=off go build ./cmd/desksupervise && ./desksupervise tick --dry-run --now 2026-09-02T12:00:00Z --claims-fixture cmd/desksupervise/testdata/brief-flipped.json --observations-fixture cmd/desksupervise/testdata/alive-worker-obs.json
    expect:
      - {kind: stdout, op: contains, value: INELIGIBLE(board-row-}
      - {kind: exit, op: ==, value: '0'}
    text: exit 0; output contains `INELIGIBLE(board-row-`
  - id: "5"
    class: host
    run: |-
      cd tools/desk && GOWORK=off go build -o desksupervise ./cmd/desksupervise || exit 3
      ./desksupervise tick --dry-run --now 2026-09-02T12:00:00Z --claims-fixture cmd/desksupervise/testdata/needs-decision.json --observations-fixture cmd/desksupervise/testdata/alive-worker-obs.json 2>&1 | grep -v '^assay-config: '
    expect:
      - {kind: exit, op: ==, value: '0'}
      - {kind: output, op: contains, value: INELIGIBLE(needs-decision)}
      - {kind: output, op: contains, value: action=STOP}
      - {kind: output, op: excludes, value: RELEASE}
    text: exit 0; output contains `INELIGIBLE(needs-decision)` and `action=STOP`; output does not contain `RELEASE`
  - id: "6"
    class: host
    run: |-
      cd tools/desk && GOWORK=off go build -o desksupervise ./cmd/desksupervise || exit 3
      ./desksupervise tick --dry-run --now 2026-09-02T12:00:00Z --claims-fixture cmd/desksupervise/testdata/forge-unreachable.json --observations-fixture cmd/desksupervise/testdata/alive-worker-obs.json; echo rc=$?
    expect:
      - {kind: lines, op: contains, value: rc=6}
      - {kind: output, op: contains, value: BLIND(pr)}
      - {kind: output, op: excludes, value: INELIGIBLE}
      - {kind: output, op: excludes, value: STOP}
    text: output contains `BLIND(pr)` and `rc=6`; output does not contain `INELIGIBLE` and does not contain `STOP`
  - id: "7"
    class: host
    tags: [risk-bearing]
    run: |-
      cd tools/desk && GOWORK=off go build -o desksupervise ./cmd/desksupervise || exit 3
      tick() { ./desksupervise tick --dry-run --now 2026-09-02T12:00:00Z --claims-fixture "cmd/desksupervise/testdata/$1.json" --observations-fixture cmd/desksupervise/testdata/alive-worker-obs.json 2>&1; }
      echo "lines that stop a merged one: $(tick pr-merged | grep -cF 'INELIGIBLE(pr-merged)')"
      tick alive-worker
    expect:
      - {kind: exit, op: ==, value: '0'}
      - {kind: lines, op: contains, value: 'lines that stop a merged one: 1'}
      - {kind: output, op: contains, value: ALIVE}
      - {kind: output, op: excludes, value: INELIGIBLE}
    text: 'exit 0; output contains `ALIVE`; output does not contain `INELIGIBLE` (positive control: an eligible live run is untouched); the same program stops a run whose pull request is merged, so that this shows a difference'
  - id: "8"
    class: host
    run: grep -c 'desksupervise' plugins/assay/skills/worker-desk/SKILL.md
    expect:
      - {kind: stdout, op: '>=', value: "1"}
    text: output is `1` or more
  - id: "9"
    class: host
    run: statusgen --root . --consumers --brief desk-supervision/03 --delivery d12fd6fb1be9b41cd1ec803476a75bdb34c57323
    expect:
      - {kind: exit, op: ==, value: '0'}
      - {kind: exit, op: unknown, value: '2'}
      - {kind: lines, op: contains, value: 'summary: 2 corroborated, 0 disproved, 1 unchecked, 0 brief(s) claiming nothing'}
      - {kind: output, op: excludes, value: DISPROVED}
    text: 'exit 0; output does not contain `DISPROVED` (run on the implementing branch: corroborates the `consumers:` routing against the diff)'
    unmatched: [That the cleanup of worktrees by deskwt is rightly out of scope (reviewer).]
---

# Brief 03 — Eligibility reconciliation

## Context

files:
- `tools/desk/internal/loopengine/reconcile.go` (new) — `Eligibility(claim) (Verdict, error)` joining three reads; pure over injected readers so it tests offline.
- `tools/desk/internal/loopengine/reconcile_test.go` (new).
- `tools/desk/cmd/desksupervise/main.go` (planned) — `tick` runs reconciliation for every `state=dispatched` claim before the liveness evaluation; new output class `INELIGIBLE(<reason>)` with `action=STOP+RELEASE`.
- `tools/desk/cmd/desksupervise/testdata/` — fixtures: merged PR, closed PR, brief row no longer `in-progress`/`todo` on origin/main, claim released underneath, forge unreachable.

single-point-of-failure: the forge PR-state read — behind it, the board row read from
`origin/main` (a brief that flipped to `implemented`/`verified`/`done` is ineligible even
when the PR read fails) and the claim record itself (a claim someone released or stole is
ineligible for THIS holder regardless of the PR).

facts:
- Ineligible, terminal (stop + release + journal `SUPERSEDED`): the recorded PR is
  `MERGED` or `CLOSED`; the item's board row on `refs/remotes/origin/main` is not in an
  active status (`todo`, `in-progress`); the claim ref no longer names this holder.
- Ineligible, non-terminal (stop, do NOT release — a human or another desk owns the next
  move): the PR carries a disposition of `SUPERSEDED` / `RESOLVED-ELSEWHERE`, or a
  `question` / `needs-decision` label was added after dispatch.
- Could-not-check on ANY read ⇒ keep the run, log `BLIND(<source>)`, retry next tick —
  Symphony's "if state refresh fails, keep workers running" rule, which is also this
  house's three-state rule.
- The observer never deletes a worktree; cleanup stays with `deskwt prune`'s own rules
  (tracked-clean AND fully merged), which a merged PR's worktree satisfies on its next
  sweep.
- Stop and release use brief 02's `ArmRunStop` and brief 01's release path; this brief
  adds no new write primitive.

## Ground rules
- NEVER git push / trigger workflows / run mutating kubectl. Leave commits per the task
  instructions only.
- Stop at `implemented` — you do not set verified/done.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task

1. `reconcile.go`: `type EligibilityReaders struct { PR func(repo string, n int)
   (PRState, error); BoardRow func(root, item string) (Status, error); Claim func(key
   string) (ClaimRecord, error) }` and `Eligibility(c ClaimRecord, r EligibilityReaders)
   (EligibilityVerdict, error)` returning one of `Eligible`, `IneligibleTerminal(reason)`,
   `IneligibleHeld(reason)`, or an error for could-not-check. Order the reads cheapest
   first (claim, board row, PR) and short-circuit on the first ineligible reading.
2. `desksupervise tick`: reconciliation runs first; an `INELIGIBLE` claim is stopped and
   (terminal only) released, journalled as `SUPERSEDED reason=<...>`, and skipped by the
   liveness step. `--dry-run` prints without acting.
3. Fixtures + tests for each reason and for each could-not-check source.
4. Worker-desk skill: one sentence under the invariants noting the mechanical backstop.

## Verify (executable — no prose-only DoD items)

Pre-mortem → detection: "stops a live run because the forge blinked" → row 6; "releases a
claim on a human-held PR so a fresh worker re-dispatches into a needs-decision" → row 5;
"a brief flipped by the verifier is still worked" → row 4; "reconciliation runs but the
happy path regresses" → row 7. Review-only: the exact label set that counts as held.

## Evidence
<!-- appended at implementation time: one row per Verify item —
     (command, exit code, output line(s) or hash, date, runner).
     "verified" status in the stream README requires this section filled
     by someone who did NOT implement. -->
### Non-implementer verifier run — 2026-09-11 sonnet-5-verifier (verify-desk dispatch), offline — **VERIFY: PASS — first pass, one finding for reviewer judgment**

Pin: `medici-finance/assay` main `86c7d62c8081189147baf37424b602f907b139aa` (git rev-parse == gh api commits/main). Fresh clone. `gate: model`, `risk {all no}`, `irreversible: no`.


**Substance checks (traced code, not just names):**
1. Read order genuinely cheapest-first with short-circuit (claim → board row → PR), confirmed in `reconcile.go` and by `TestReconcile_ClaimCheckedFirst`/`TestReconcile_BoardCheckedBeforePR`.
2. Fail-open on could-not-check confirmed: all three readers wrap any error as `*BlindError` and return immediately, never a guessed verdict; `desksupervise`'s tick treats any `*BlindError` as keep-running + exit 6.
3. Terminal-vs-held routing confirmed correct per the brief's stated facts: released claim/merged-or-closed-PR/inactive-board-row → Terminal; reassigned claim/`blocked` board-row/`SUPERSEDED`-or-`RESOLVED-ELSEWHERE`/`needs-decision`-or-`question` label → Held.
4. **Finding, not a blocker — for the reviewer's explicit judgment.** Built an adversarial fixture where the board-row reader succeeds (no error) but returns an unrecognized status string (`"cancelled"`, not `todo`/`in-progress`/`blocked`/a known terminal value). Result: the code routes this to `IneligibleTerminal("board-row-cancelled")` — **STOP+RELEASE fires**, the highest-consequence action in the whole reconciliation path, triggered by a data-quality/parsing anomaly with NO error signal. This is arguably correct per the brief's literal facts ("board row not in an active status ⇒ ineligible, terminal") and the code's own documented rationale (a comment states an unclassifiable token reads as ineligible, not a pass-through), but it sits in tension with the three-state philosophy the brief invokes for every actual READ failure — a genuine read error is fail-open (BLIND), but an unrecognized-but-successfully-read status is fail-closed (terminal). No existing test exercises this specific path. **Filing budget on this repo was exhausted when I tried to open a separate tracking issue** (3/24h cap already spent by this session's fan-out) — recording the finding here and in the PR body instead, per the brief's own Review section inviting exactly this kind of reviewer judgment call ("the exact label set that counts as held" is explicitly review-only).

`RISK-VALUE: DERIVED` — STOP+RELEASE (merged/closed PR, inactive board row incl. unrecognized status, released claim), STOP-only (SUPERSEDED/RESOLVED-ELSEWHERE, needs-decision/question label, blocked board row, reassigned claim), and BLIND-keep-running (any reader error) are all traced to source and confirmed by passing tests, directly implementing the brief's stated facts and the cited Symphony SPEC §8.5 rule. The one sub-case not explicitly named in the brief's facts list (unrecognized-status → terminal) is a documented design choice in the code, not an unexplained gap — flagged above for reviewer sign-off.

**VERIFY: PASS.** All 8 executable rows pass; row 9 is the same tracked tool-wide gap as other briefs. Flip-eligible (`gate: model`, `risk: {all no}`, `irreversible: no`) — the one substantive finding is a review-note the brief's own Review section anticipates, not a defect blocking the flip.

## Review
Gate: model (from frontmatter). Reviewer records verdict + date in the stream README table.
