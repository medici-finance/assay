---
brief: assay:assay:build-less-brittle:04
title: Intake files by error class; a recurring class triggers a design brief, not another point fix
why: >-
  The front door files one issue per symptom ("X refused Y"), and a worker fixes exactly that
  symptom. The same mechanism therefore gets patched where it surfaced, again and again: one
  credential chain went from a missing token to a shim, to a precedence bug, to a wrapper plus
  an identity probe. Filing symptoms against a class record, and switching the class to a
  design brief once it recurs, puts the unit of work at the mechanism instead of the symptom.
wave: 2
depends: ["build-less-brittle/02"]
unblocks: ["build-less-brittle/05", "build-less-brittle/09"]
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
version: 6
authored: "2026-09-24 by the build-less-brittle authoring session (read-only; author-brief format)"
sources:
  - "medici-finance/assay#2789; scratch-isolation amendment, freshness-checked 2026-10-13 @ 53c536312"
  - "docs/streams/build-less-brittle/spec.md — 2026-09-30 pending scope amendment"
  - "freshness-checked 2026-09-30 @ 8485778515c041fc87966902a14eb9d195492be3: amend unfinished scope; no implementation claim"
  - "docs/streams/build-less-brittle/spec.md §2 D1, §3 rows 1 and 8, §4.1"
  - "tools/desk/cmd/deskfile/deskfile.go (attach verb; new-issue budget)"
  - "statusgen/nextup.go (dispatch reads only `todo` rows) and statusgen/checks.go (`blocked` is a valid status)"
  - "freshness-checked 2026-09-24 @ f7bde6bfa: intake-desk SKILL.md has no class, attach-to-class or design trigger step; pr-review-desk's recurrence-promotion routes to a guardrail"
exec-tier: strong
exec-tier-why: "(b) one procedure spans three skills (intake, review, worker dispatch) and must reuse existing verbs, labels and status tokens without inventing any."
domain: complicated
consumers:
  - "plugins/assay/skills/intake-desk/SKILL.md: fixed-here"
  - "plugins/assay/skills/pr-review-desk/SKILL.md (Recurrence-promotion paragraph): fixed-here"
  - "plugins/assay/skills/worker-desk/SKILL.md (Un-briefed issues section): fixed-here"
  - "labels error-class, design-owed on each repo in scope: out-of-scope (per-repo provisioning, as the intake skill already requires for needs-decision)"
files:
    - plugins/assay/skills/intake-desk/SKILL.md
    - plugins/assay/skills/pr-review-desk/SKILL.md
    - plugins/assay/skills/worker-desk/SKILL.md
    - changelog/build-less-brittle-04.md
checks:
  - id: "1"
    class: host
    run: grep -cE 'error-class' plugins/assay/skills/intake-desk/SKILL.md
    expect:
      - {kind: stdout, op: '>=', value: "2"}
  - id: "2"
    class: host
    run: grep -c -e 'confirmed-defect.*false-positive' -e 'incident-group' plugins/assay/skills/intake-desk/SKILL.md
    expect:
      - {kind: stdout, op: '>=', value: "2"}
  - id: "3"
    class: host
    run: grep -c -e '2nd merged fix' -e 'second merged fix' plugins/assay/skills/intake-desk/SKILL.md
    expect:
      - {kind: stdout, op: '>=', value: "1"}
  - id: "4"
    class: host
    run: s=$(sed -n '/Recurrence-promotion/,/^$/p' plugins/assay/skills/pr-review-desk/SKILL.md); echo "$s" | grep -q 'error-class' && ! echo "$s" | grep -qi 'guardrail-promotion' && echo REDIRECTED
    expect:
      - {kind: stdout, op: contains, value: REDIRECTED}
    text: (the paragraph routes to a class issue and no longer to a guardrail)
  - id: "5"
    class: host
    run: grep -c '^func cmdAttach' tools/desk/cmd/deskfile/deskfile.go
    expect:
      - {kind: stdout, op: ==, value: "1"}
    text: (the verb the skill names exists)
  - id: "6"
    class: host
    run: grep -cE -- '^[[:space:]]*validBriefStatus[[:space:]]*=.*"blocked":[[:space:]]*true' statusgen/checks.go
    expect:
      - {kind: stdout, op: ==, value: "1"}
    text: (the status token the skill uses is valid)
  - id: "7"
    class: host
    run: 'impl=$(git log --first-parent --format=%H --grep=''^Brief: build-less-brittle/04$'' refs/remotes/origin/main -- . '':!docs/streams'' '':!changelog'' | tail -1); base=${impl:+$impl~1}; base=${base:-$(git merge-base refs/remotes/origin/main HEAD)}; tip=${impl:-HEAD}; test "$(git rev-parse "$base")" != "$(git rev-parse "$tip")" && test "$(git show "$tip:plugins/assay/skills/intake-desk/SKILL.md" | wc -l)" -le "$(git show "$base:plugins/assay/skills/intake-desk/SKILL.md" | wc -l)" && echo NET-OK'
    expect:
      - {kind: stdout, op: contains, value: NET-OK}
  - id: "8"
    class: host
    run: 'impl=$(git log --first-parent --format=%H --grep=''^Brief: build-less-brittle/04$'' refs/remotes/origin/main -- . '':!docs/streams'' '':!changelog'' | tail -1); base=${impl:+$impl~1}; base=${base:-$(git merge-base refs/remotes/origin/main HEAD)}; tip=${impl:-HEAD}; test "$(git rev-parse "$base")" != "$(git rev-parse "$tip")" && test "$(git show "$tip:plugins/assay/skills/pr-review-desk/SKILL.md" | wc -l)" -le "$(git show "$base:plugins/assay/skills/pr-review-desk/SKILL.md" | wc -l)" && echo NET-OK'
    expect:
      - {kind: stdout, op: contains, value: NET-OK}
  - id: "9"
    class: host
    run: 'impl=$(git log --first-parent --format=%H --grep=''^Brief: build-less-brittle/04$'' refs/remotes/origin/main -- . '':!docs/streams'' '':!changelog'' | tail -1); base=${impl:+$impl~1}; base=${base:-$(git merge-base refs/remotes/origin/main HEAD)}; tip=${impl:-HEAD}; test "$(git rev-parse "$base")" != "$(git rev-parse "$tip")" && test "$(git show "$tip:plugins/assay/skills/worker-desk/SKILL.md" | wc -l)" -le "$(git show "$base:plugins/assay/skills/worker-desk/SKILL.md" | wc -l)" && echo NET-OK'
    expect:
      - {kind: stdout, op: contains, value: NET-OK}
  - id: "10"
    class: host
    run: d=$(mktemp -d "${TMPDIR:-/tmp}/bl04-consumers.XXXXXX") && git clone -q --shared --no-checkout . "$d" && git -C "$d" checkout -q --detach 23ebf3fc7bf0 && statusgen --consumers --root "$d" --brief build-less-brittle/04 --base 23ebf3fc7bf0~1; s=$?; rm -rf "$d"; exit $s
    expect:
      - {kind: lines, op: contains, value: 'summary: 3 corroborated, 0 disproved, 1 unchecked, 0 brief(s) claiming nothing'}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output is `summary: 3 corroborated, 0 disproved, 1 unchecked, 0 brief(s) claiming nothing` (the check runs in a throwaway shared clone, made in owned scratch outside the checkout and removed afterwards, checked out at 23ebf3fc7bf0, the squash that delivered this brief in #1876, with the base pinned to its parent, so the diff it reads is exactly the delivering change: never main''s later commits, never the runner''s own working tree. The three `fixed-here` skill entries are corroborated by that diff; the one UNCHECKED entry is the `out-of-scope` labels line, which names no path in this repo and stays the reviewer''s call per brief-rule 9, never a pass. The later work-input amendment (#1943) edits the intake skill only, a path this row already corroborates, and adds no `consumers:` claim)'
  - id: "11"
    class: host
    run: grep -c -e 'module:' plugins/assay/skills/intake-desk/SKILL.md && grep -c -e 'brittle' plugins/assay/skills/intake-desk/SKILL.md
    expect:
      - {kind: stdout, op: '>=', value: "1"}
    text: 'two counts, each ≥ `1` (the hotspot wiring: instances name their module, and a marked module lowers the trigger to the first instance)'
  - id: "12"
    class: host
    run: grep -c -e 'production-down' plugins/assay/skills/intake-desk/SKILL.md && grep -c -e 'bleed' plugins/assay/skills/intake-desk/SKILL.md
    expect:
      - {kind: stdout, op: '>=', value: "1"}
    text: 'two counts, each ≥ `1` (the parking carve-out: a production-down or security symptom is never parked, and the driver''s `bleed` reply un-parks one)'
  - id: "13"
    class: host
    run: f=plugins/assay/skills/intake-desk/SKILL.md; for key in mechanism known-scope source-revisions unresolved-questions next-action source-origin trust-disposition; do grep -qF "$key:" "$f" || exit 1; done; grep -q '^### Work-input triage example$' "$f" && echo WORK-INPUT-FIELDS
    expect:
      - {kind: stdout, op: contains, value: WORK-INPUT-FIELDS}
    text: (presence only; the worked-triage review below checks meaning, retained source trust and recurrence counting)
---

# Brief 04 — Intake files by error class

## Context

files:
- `plugins/assay/skills/intake-desk/SKILL.md`: §"The judgment half", step 1 (CREATE-PLACEHOLDER triage).
- `plugins/assay/skills/pr-review-desk/SKILL.md`: the "Recurrence-promotion" paragraph.
- `plugins/assay/skills/worker-desk/SKILL.md`: §"Un-briefed issues".
- `changelog/build-less-brittle-04.md` (planned)

facts:
- `deskfile attach -R <repo> --to <N> --body-file <f>` exists (`cmdAttach`, deskfile.go:926 at
  f7bde6bfa). It refuses a CLOSED issue (exit 5) and is **not** counted against the new-issue
  budget (deskfile.go:224–226). `deskfile new` is budgeted (default 3 per 24h, deskfile.go:253),
  so creating a class issue is the scarce act and attaching is the cheap one.
- Next-up dispatches only `todo` rows (statusgen/nextup.go:408, 699), and `blocked` is a valid
  status token (statusgen/checks.go:16). A placeholder set to `blocked` therefore leaves the
  dispatch queue without new machinery. Step 1 of the Task verifies that the scanner does not
  overwrite a hand-set status.
- The intake desk already runs at strong tier and already records an impact/risk/effort triple.
  The class decision is added to that same judgement, not a new pass.
- The class issue schema, trigger and kinds are in spec §4.1. Only `confirmed-defect` and
  `false-positive` count, deduped by `incident-group`. That keeps mirrored reports, intended
  refusals and feature requests from triggering design work.
- Line counts at f7bde6bfa (for scale; the net ≤ 0 rows derive their own base): intake-desk 534, pr-review-desk 968, worker-desk 868.
- **Hotspot wiring (build-less-brittle/08, added by the SOTA amendment).** Each attached instance
  also records `module: <S- owner path or cmd/<verb>>`, so the monthly brittle pass can join
  class history to the hotspot ranking without a second read. A class whose module carries a
  `brittle` mark is `design-owed` at its **first** counted instance (the mark already
  supplies the defect history the 3-instance rule waits for), and its deliverable is the
  investigation (09) before any design brief. One line in the trigger text; no new label
  logic — the intake desk reads the mark table in `docs/contracts.md`.

design-fit:
  owner: plugins/assay/skills/intake-desk/SKILL.md (the front door owns triage)
  contract: none — triage procedure has no semantic-owner row
  retires: ["pr-review-desk recurrence-promotion → guardrail route"]
  weight: verbs 0, flags 0, refusals 0, rule-text lines ≤ 0 across the three skills
  why-add: n/a

## Ground rules
- NEVER git push / trigger workflows / run mutating kubectl. Leave commits per the task instructions only.
- Stop at `implemented` — you do not set verified/done.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.
- No new verb, flag, label-reading code or status token. Reuse `deskfile attach`, labels, and
  the `blocked` status.
- Each skill edit is net ≤ 0 lines. Offset with incident narrative moved to a findings link, or
  with restatements of the adoption guide.

## Record compatibility amendment — 2026-09-28

Use spec §4.1's evidence-reference fields in the existing class attachment block.
Keep the instance table and existing incident-group deduplication as the sole record.
Include a worked case in the edited procedure: two mirrored reports of one failure, a
later success on another revision, then a same-scope recovery check. Only the last
establishes recovery; the counted incident remains one. Legacy attachments remain readable
with unknown fields. Preserve this brief's net-zero skill-line and no-new-tool constraints.

## Work-input amendment — 2026-09-30

Within the existing class attachment/placeholder, carry the mechanism, known scope,
source revisions/evidence references, unresolved questions and next actionable step. Reuse
those fields in the downstream brief instead of requiring the next desk to rediscover the
class. Coalesce repeated reports through the existing incident-group rule; a new observation
can enrich the record without becoming another counted incident or another agent request.
Carry source origin and the existing trust-gate disposition/restrictions with reused text;
quarantined reporter content never becomes downstream instructions by being copied. In the
intake procedure use the labels `mechanism:`, `known-scope:`, `source-revisions:`,
`unresolved-questions:`, `next-action:`, `source-origin:` and `trust-disposition:` within the
existing attachment block. Label the worked case `### Work-input triage example`.

This is a procedure/record refinement within the existing line offsets, not new schema,
scheduler or runtime deduplication code. Execution-attempt coalescing belongs to graph 14
and is not a dependency. Review the worked triage with duplicate versus genuinely new
incidents; both retain evidence and only the latter advances the recurrence count.

## Task

1. **Verify the parking mechanism first.** Hand-set a scan placeholder's status to `blocked` in a
   scratch copy. Run `scanloop plan --offline` against a captured inbound fixture and confirm the
   status survives regeneration. If the scanner rewrites it, STOP and report NEEDS_CONTEXT with
   the overwriting code path. Do not add scanner code in this brief.
2. **Intake step 1 gains a class decision** (≤ 12 lines). Is the symptom an instance of an open
   `error-class` issue? Yes: `deskfile attach` a block carrying `kind`, `incident-group`,
   optional `introduced-by: <ref> (<same-symptom|shared-mechanism|introduced-by-commit|unconfirmed>)`,
   and a one-line evidence summary. No, and it is a machinery defect: record a `class:` line
   in the triage comment. Open a class issue only when a **second** symptom shares that
   mechanism. That keeps issue volume down: the budget makes `new` the scarce act.
3. **The trigger** (≤ 8 lines). The class becomes `design-owed` at 3 counted instances or its 2nd
   merged fix, whichever comes first. Label it `design-owed`. Set every symptom placeholder in
   the class to `blocked` with the class issue number in its Notes, except a symptom with
   production-down or security impact: that one stays `todo`, so the worker's two-strikes
   check and the `bleed` reply (spec §10 D-B) still reach it. A `bleed` reply by the driver's
   own login (spec §4.7) naming a parked symptom sets it back to `todo`. The design PR's
   `Closes` line closes the symptoms. `intended-control` instances route to the refusal-text owner as a
   UX/wording fix, never as design work. Every instance carries `module:`; a class in a
   `brittle`-marked module is design-owed at its first counted instance and its deliverable
   is the investigation (build-less-brittle/09) first.
4. **Review recurrence** (replace, don't add). A finding raised three or more times across PRs
   is attached to (or opens) an `error-class` issue instead of being filed as a guardrail-
   promotion candidate.
5. **Worker dispatch** (≤ 3 lines). An un-briefed `design-owed` class issue dispatches at strong
   tier, and its deliverable is a brief per `author-brief`, not code.
6. Offset lines, and write the changelog fragment.

## Verify (executable — no prose-only DoD items)

Run consumer checks with `TMPDIR` pointing at owned scratch outside the admitted source checkout.
This scratch-location amendment (#2789) preserves the revision selection and assertions;
historical Evidence does not verify the revised row, which needs fresh verifier admission.

Rows run from the root of `medici-finance/assay`. The skill text is prose: rows 1–4 and 12
gate presence, rows 5–6 dereference the mechanisms the text names, and rows 7–9 are the net ≤ 0
weight rows. Whether the procedure is followed is measured by the project's close-out (spec §5.4), not here.
Row 10 corroborates the `consumers:` claims against the delivering change itself, pinned so it
still has that diff to read after merge (re-authored in version 4, #1977).


## Evidence
<!-- appended at implementation time: one row per Verify item — (command, exit code,
     output line(s) or hash, date, runner). "verified" requires a NON-implementer. Task step 1's
     scanner finding is recorded here as a row of its own. -->


The reviewer also walks the amendment's worked case through the existing deliverables and
records the source links, gap handling and outcome interpretation in the review. These are
semantic acceptance checks; presence of field names alone does not satisfy them.
### Verification — 2026-09-30 (assay-verifier-app[bot] @ b0088804294b (claude-opus-5-5) (on-behalf-of human:ian)) — 2026-09-30 claude-opus-5-5-verifier

Non-implementer verification on merged main b0088804294b8b68ad8d06f341e6f0fd9dd2637d, gate: model, all four risk answers no. First table: the `statusgen verifyrun` execution witness, landed verbatim; it ran on the darwin host (no row needs a Linux-only facility), statusgen built from a `--no-hardlinks` clone pinned to this SHA. Second table: the hand run.



RISK-VALUE: DERIVED — counted-instance threshold = 3 @ plugins/assay/skills/intake-desk/SKILL.md:291 — matches the stream's own constraint, docs/streams/build-less-brittle/spec.md:113 (design-owed at 3 counted instances, distinct incident groups of kind confirmed-defect or false-positive) and brief Task step 3; reversible prose knob.
RISK-VALUE: DERIVED — merged-fix threshold = 2nd @ plugins/assay/skills/intake-desk/SKILL.md:292 — matches spec.md:113-114 (or at its 2nd merged fix, whichever comes first) and brief Task step 3; reversible prose knob.
RISK-VALUE: DERIVED — brittle-module threshold = first counted instance @ plugins/assay/skills/intake-desk/SKILL.md:292 — matches the brief's hotspot-wiring fact (the brittle mark already supplies the defect history the 3-instance rule waits for); reversible prose knob.

Notes:
- FAIL on row 13 (substance): none of the seven work-input labels (`mechanism:` through `trust-disposition:`) and no `### Work-input triage example` heading are in the intake-desk skill, and nothing there carries source origin or trust disposition. The amendment landed in the brief (#1877, #1891) shortly before the implementation (#1876) merged; the implementer's Evidence has no row 13. Bug: #1935. Rows 1-9, 11 and 12 pass by hand and in the witness. Row 10 is also a check-definition failure (exit 2 COULD-NOT-CHECK on merged main; by hand at the implementation commit with its parent as base, 3 corroborated, 0 disproved), tracked with the other row re-authors at #1927. All three RISK-VALUE lines are DERIVED.
- Witness platform: darwin. No row is check:ci and none needs Linux-only facilities, so the OrbStack recipe was not used.
- Grounding: the expectation was written from the brief text and main before reading the implementation diff. Everything from Task steps 2 to 6 and the 2026-09-28 record compatibility amendment is present on main; the 2026-09-30 work-input amendment is not.
- Row 13, FAIL on substance as well as on presence. The work-input amendment asks the attachment block to carry the labels mechanism:, known-scope:, source-revisions:, unresolved-questions:, next-action:, source-origin: and trust-disposition:, and for a worked case headed "### Work-input triage example". Merged main has none of the seven labels and no such heading. The implementation carries related but differently named fields (class: <mechanism> in the title, scope, source-ref, open-questions, next-step), so part of the intent is there. Nothing in the step-1 text carries source origin or the trust-gate disposition with reused text, and nothing says quarantined reporter content must never become downstream instructions. That is a missing deliverable, not a naming difference. Timeline: the amendment landed in the brief via #1877 (17:55) and #1891 (19:00); implementation #1876 squash-merged at 19:02 the same day without it, and the implementer's Evidence has no row 13. It needs a rework follow-up on intake-desk step 1 within the net-zero line budget.
- Row 10, check-definition failure. Run as written on merged main it returns exit=2 COULD-NOT-CHECK, because the Expect is scoped "at the PR head". By hand, at the squash commit with --base set to its parent, it corroborates 3 entries, disproves 0 and exits 0. The witness also reads the Expect cell's "Exit 1 names the disproved claim" as the expected exit code ("exit 0, expected 1"). The row needs a merged-main form, such as the base/tip derivation that rows 7 to 9 use, and an Expect that the witness parses as exit 0. On its own this row would end BLOCKED; row 13's FAIL is the governing verdict.
- statusgen brief --check-verified on a throwaway --no-hardlinks clone with README row 04 flipped to verified: exit 1 (rows 1 to 13 have no execution witness). After appending the verifyrun witness in the same throwaway clone: exit 1, naming "row 10: fail" and "row 13: fail".
- 2026-09-28 record compatibility amendment, semantic walk: the step-1 text has evidence-reference fields (observed-at, source-ref, scope, state, checked-at, recovery-ref). Its worked case covers two mirrored reports under one incident-group as one counted instance, a later success on another revision as another scope rather than recovery, and only a same-scope re-check appending state: recovered, with the count unchanged. A separate occurrence gets a new incident-group and counts. Older blocks with missing fields read as unknown. This part passes.
- Task step 1 scanner probe is the implementer's T1 row, not a Verify row, and this pass did not repeat it. T1 records that scanloop plan has no --offline flag and that the retire-label to reactivate path does rewrite status. The skill answers that with a re-park rule rather than scanner code, which is within the brief's no-new-code constraint.
- The changelog fragment is changelog/intake-error-class.md, not the planned build-less-brittle-04.md name. Its content covers the change, but it does not mention the work-input fields either.

VERIFY: FAIL — row 13
### Verification — non-implementer re-verify at merged main 024c87b01aba (2026-09-30)

What moved since the last run: the previous verify (#1935, at main b00888042) was VERIFY: FAIL on row 13 because the work-input amendment's seven fields and the worked-case heading were missing from the intake-desk skill. #1943 (squash 8611850ab) added them with the intake-desk skill held at 537 lines, and row 13 now passes. Row 10 is unchanged: it exits 2 (could-not-check) on merged main as written, and passes when rerun against the implementing diff.

Merged main: 024c87b01aba8f6c7dd7ccd939e647a9b936be09 (origin/main re-fetched at run time; it had not moved). Implementing commits: 23ebf3fc7 (#1876, carries the Brief: trailer) and 8611850ab (#1943, the row-13 follow-up, no Brief: trailer). All rows ran from the repo root of a detached worktree at that sha, offline.


Beyond the table (semantic acceptance, which is not a Verify row; recorded for traceability). I read the Work-input triage example against the 2026-09-28 and 2026-09-30 amendments. It covers each required case:
- Two mirrored reports at r1 share one incident-group and count as one instance. The mirror only enriches source-revisions:/known-scope: and requests no agent.
- An unblessed quote carries source-origin: and "trust-disposition: quarantined — data only", and never becomes a next-action:.
- Success on r2 is another known-scope:, not recovery. Only a same-scope recheck on r1 appends state: recovered + recovery-ref, and the count is unchanged.
- A separate failure on r3 takes a new incident-group and alone advances the count.

Step 1 also says legacy scope/source-ref/open-questions/next-step read as the renamed fields, with a missing field read as unknown. Task step 1 (the implementer's T1 row) is also consistent with the code: the scanner's retire-label/reactivate path does rewrite status (statusgen/scanissues.go planScan and applyCloseOut), and step 1's "Re-park" sentence handles that without new scanner code.

Execution witness (`statusgen verifyrun --dry-run`, emitted verbatim; not written back to the brief):


Witness note, row 10: the witness says "fail exit=0 — exit 0, expected 1". The witness parser read the Expect cell's "Exit 1 names the disproved claim" as an expected exit code of 1. The recorded exit=0 is the trailing echo's own status. The command's real output was exit=2 could-not-check (see row 10a). This is a witness/Expect-wording artifact, not a disproved claim.

RISK-VALUE: DERIVED — design-owed trigger = 3 counted instances or the 2nd merged fix @ plugins/assay/skills/intake-desk/SKILL.md:281-282. This matches the stream's own stated constraint in spec §4.1 (docs/streams/build-less-brittle/spec.md:113-114) and §3 row 1 (spec.md:82) word for word. That includes the counting rule that only confirmed-defect/false-positive count, deduped by incident-group, so mirrored reports of one failure count once. The derivation is against the spec's stated constraint. The spec states 3 but does not argue from first principles why 3 beats 2 or 4. That gap is acceptable for a reversible knob.
Full enumeration over the #1876 + #1943 skill diffs and the brief's Deliverables:
- class issue opens at the second symptom (first in a brittle-marked module) @ intake-desk SKILL.md:278-279
- review recurrence at three or more times across PRs @ pr-review-desk SKILL.md:530
- brittle-module trigger at the first counted instance @ intake-desk SKILL.md:282
- the new-issue budget (default 3 per 24h, unchanged, lives in deskfile)
- the authoring line budgets (≤12, ≤8, ≤3, net ≤0)

Rank: every entry is a reversible procedure knob in prose. Undoing one takes an edit and a plugin re-release, and none moves funds, identity or published state. The risk metadata is present and all "no", and irreversible: no. The fail-safe trigger does not fire. The entry above is listed as the top-ranked one for completeness.

rows_passed=13 rows_total=13

VERIFY: PASS


### Verification — non-implementer re-witness of the amended Verify table at merged main 2a6460e85c78 (2026-10-02)

- Target SHA: 2a6460e85c78 (detached worktree at merged main; clean before the run).
- Runner identity: assay-verifier-app[bot] (on-behalf-of human:ian), non-implementer. Host: darwin. statusgen v1.0.30 as installed on the runner's PATH (not built from the target SHA).
- Gate: model. Risk answers: regulatory no, customer no, irreversible no, sensitive-data no.
- What moved since the last run: #2030 re-authored Verify row 10 (brief version 4) so that it reads the delivering diff from a throwaway shared clone pinned at 23ebf3fc7bf0 with the base pinned to its parent. The earlier form exited 2 (could-not-check) on merged main. Rows 1–9 and 11–13 are unchanged.
- `statusgen verifyrun --dry-run`: tool exit 0, 13 of 13 rows stamped pass. `statusgen verifyrun` (writing form): tool exit 0, 13 of 13 rows stamped pass, witness table appended to the brief's Evidence section in the worktree (left uncommitted). Witness runner cell: assay-verifier-app[bot] @ 2a6460e85c78 (on-behalf-of human:ian) (forge-identity).
- Every row was then re-run by hand, each in a fresh `bash -c` at the worktree root, offline. The table below is the hand run.


Cross-check of the tool's stamps against real output. The witness marks rows 4–9 and 13 "expect: exit-status only". For each of those the hand run printed the exact Expect token (REDIRECTED, 1, 1, NET-OK three times, WORK-INPUT-FIELDS), and the witness hashes equal the sha256 prefix of that token plus newline (8cfcff694556, 4355a46b19d3, 458c4e39effe, efb852f8dd4e). Rows 1 and 11 hashes (53c234e5e847, 7b90b6c82d45) likewise equal the hash of `2` and of `2`/`4`. No row passes on exit status with output that misses its Expect. No row ends in a trailing echo of its own status, so no recorded exit is the echo's. No row uses a shell-specific path-modifier expansion. No row is marked check:ci and none needs a Linux-only or network-off facility; all thirteen ran on this host. Row 10 is no longer vacuous on merged main: it has the delivering diff to read and its exit is the consumers tool's own.

RISK-VALUE: DERIVED — design-owed trigger = 3 counted instances or the 2nd merged fix @ plugins/assay/skills/intake-desk/SKILL.md:281-282 — matches the stream's stated constraint, docs/streams/build-less-brittle/spec.md:113-114, including the counting rule (only confirmed-defect and false-positive, deduped by incident-group). The spec states 3 without a first-principles argument for 3 over 2 or 4; acceptable for a reversible prose knob.

Enumeration over the #1876 and #1943 skill diffs and the brief's Deliverables: first-counted-instance trigger for a brittle-marked module (intake-desk skill line 282); review recurrence at three or more times across separate PRs (pr-review-desk skill line 531); the new-issue budget (default 3 per 24h, unchanged, lives in deskfile); the authoring line budgets (≤ 12, ≤ 8, ≤ 3, net ≤ 0). All are reversible procedure knobs in prose: an edit and a plugin re-release undoes any of them, and none moves funds, identity or published state. Risk metadata is present and all four answers are no, so the fail-safe trigger does not fire.

VERIFY: PASS

Reasoning: all thirteen rows of the amended table exit 0 on merged main 2a6460e85c78 and each row's real output meets its Expect, both in the `statusgen verifyrun` witness (13 of 13 pass, tool exit 0 in the dry and the writing form) and in an independent hand run. Row 10, the row #2030 re-authored and the one that could not give a verdict on merged main before, now exits 0 with exactly the summary line its Expect names. This is a model verdict on a gate: model brief with no risk flag; the verifier records Evidence and does not set the status.

Row defects and notes (none changes the verdict):
- Rows 7–9 measure only the delivering commit 23ebf3fc7bf0 against its parent. The follow-up #1943 carries no Brief trailer, so the rows do not select it. Checked by hand: the intake-desk skill is 537 lines on merged main as well, so the net ≤ 0 constraint still holds through #1943. The pr-review-desk skill is 1027 lines on merged main against 1023 at the delivering commit; that growth is from other changes, which the rows exclude by design (per the brief's Review section).
- Rows 7–9 resolve the delivering commit through the checkout's remote-tracking main ref, not through HEAD. In this run that ref was at 1f41825862a8, one commit ahead of the target (a board regeneration touching only STATUS.md), and 23ebf3fc7bf0 is an ancestor of both, so the result is the same at the target SHA.
- Row 10 depends on a statusgen binary on the runner's PATH. The witness used the installed v1.0.30, not one built from the target SHA.
- Row 10's one UNCHECKED entry (labels provisioned per repo, out-of-scope) is not evidence either way. Whether those labels exist on each repo in scope was not checked in this pass.
- The witness tool treats rows 4–9 and 13 as exit-status only, because their Expect cells hold no machine-decidable comparison. The hand run closes that gap for this pass; a later witness alone would not.

Could not check: label provisioning on the forge (offline envelope; outside the Verify table). Task step 1's scanner probe (the implementer's T1 row) is not a Verify row and was not repeated. The semantic walk of the worked triage example was done in the 2026-09-30 re-verify and was not repeated here; the intake-desk skill is unchanged in line count since then, but its content was not diffed against that run.

### Non-implementer verifier run — VERIFY: PASS — 2026-10-04 claude-opus-5-5-verifier

- Target: merged main d6662bbc6b4fc64be615baf14a010da126aef16a, in a detached worktree of the repo (the verifier's home worktree), offline (KUBECONFIG=/dev/null). Host: darwin. statusgen v1.0.31 as installed on the runner's PATH (not built from the target SHA).
- Brief frontmatter: gate: model; risk: regulatory no, customer no, irreversible no, sensitive-data no. No Verify row is risk-bearing (all four risk answers are no and no row touches a risk-classed path), so the per-row isolation rule for four or more risk-bearing rows does not apply.
- Grounding: the expected deliverables were written down from the brief text and main before any diff was read: the intake-desk step 1 class decision (attach, kind, incident-group, module:, only confirmed-defect and false-positive count), the trigger (3 counted instances or the 2nd merged fix; first instance in a brittle-marked module), the parking carve-out (production-down/security stay todo, bleed un-parks), the seven work-input labels and the worked-case heading, the pr-review-desk Recurrence-promotion paragraph routed to error-class, the worker-desk design-owed dispatch at strong tier with a brief as deliverable, net ≤ 0 lines per skill, and a changelog fragment. All are present on merged main.
- Delivering changes: #1876 (squash 23ebf3fc7bf0, carries the Brief trailer; the three skills and the changelog fragment) and #1943 (squash 8611850ab, the work-input amendment on the intake-desk skill, no Brief trailer). #2030 re-authored Verify row 10 in the brief only (rows 7–9 are unchanged by it).
- Every row ran by hand, each in a fresh bash -c at the worktree root, then through statusgen verifyrun (writing form, tool exit 0).


statusgen verifyrun --check summary (tool exit 0):

docs/streams/build-less-brittle/brief-04-intake-by-error-class.md: 13 pass, 0 fail, 0 could-not-run/missing (of 13 Verify rows)

Execution witness (statusgen verifyrun, writing form, tool exit 0; copied verbatim):


Witness notes:
- The runner cell reads d6662bbc6b4f+dirty. The only change in the worktree when verifyrun ran was the verifier's untracked scratch directory; no tracked file differed from d6662bbc6, and the skill files the rows read are as merged.
- Hash cross-check: each witness hash equals the sha256 prefix of the hand run's output (rows 1–9 and 11–13 printed their Expect token or counts; row 10's hash 260242d7406f equals the hash of that row's combined stdout and stderr in the hand run). Rows 4–9 and 13 are stamped "expect: exit-status only" by the tool; the hand run shows each printed its exact Expect token.

Semantic read (not a Verify row): intake-desk step 1 on main carries the class decision, the attach block with the 2026-09-28 evidence-reference fields and the seven 2026-09-30 work-input labels, the rule that text held back by the trust gate stays data and never becomes an instruction, the trigger, the parking carve-out, the bleed un-park, the re-park after a scanner reactivate, and the intended-control route to the refusal-text owner. The Work-input triage example covers two mirrored reports as one counted instance, a quarantined quote kept as data and never a next-action, success on another revision as another scope rather than recovery, a same-scope re-check as the only recovery, and a separate failure as the only thing that advances the count. The worker-desk lane routes a design-owed class issue at strong tier with the deliverable its body line names, never code. Task step 5 (worker-desk) has no Verify row of its own; rows 9 and 10 cover its line budget and its consumers claim only.

Risk-bearing value enumeration, over the #1876 and #1943 skill diffs and the brief's Deliverables:
- design-owed counted-instance threshold = 3 @ plugins/assay/skills/intake-desk/SKILL.md:285
- design-owed merged-fix threshold = 2nd @ plugins/assay/skills/intake-desk/SKILL.md:286
- brittle-module threshold = first counted instance @ plugins/assay/skills/intake-desk/SKILL.md:286
- class-issue opening threshold = second symptom @ plugins/assay/skills/intake-desk/SKILL.md:282
- review recurrence threshold = three or more times across separate PRs @ plugins/assay/skills/pr-review-desk/SKILL.md:538
- new-issue budget defaultNewRate = 3 @ tools/desk/cmd/deskfile/deskfile.go:253 (named by the brief, unchanged by it)
- authoring line budgets ≤ 12, ≤ 8, ≤ 3, net ≤ 0 (brief Task text, not shipped values)

Rank: every entry is a reversible procedure knob in skill prose or a pre-existing budget. An edit and a plugin re-release undoes any of them; none moves funds, identity or published state. irreversible: no and every risk answer is no, so the fail-safe trigger does not fire. The top-ranked entries are the two design-owed thresholds:

RISK-VALUE: DERIVED — design-owed counted-instance threshold = 3 @ plugins/assay/skills/intake-desk/SKILL.md:285 — matches the stream's stated constraint, docs/streams/build-less-brittle/spec.md:113–114 (design-owed at 3 counted instances, distinct incident groups of kind confirmed-defect or false-positive) and brief Task step 3. The spec gives no first-principles case for 3 over 2 or 4; acceptable for a reversible prose knob.
RISK-VALUE: DERIVED — design-owed merged-fix threshold = 2nd @ plugins/assay/skills/intake-desk/SKILL.md:286 — matches spec.md:113–114 ("or at its 2nd merged fix, whichever comes first") and brief Task step 3.

rows_passed=13 rows_total=13

VERIFY: PASS

Could not check: label provisioning (error-class, design-owed) on each repo in scope, which is out of scope per the brief's consumers line and needs a live forge read (offline envelope). Task step 1's scanner probe (the implementer's T1 row) is not a Verify row and was not repeated. This is a model verdict on a gate: model brief with no risk flag; the verifier records Evidence and, on this PASS, flips the README row implemented → verified; the verified → done flip stays with main CI.

### Non-implementer verifier re-run — VERIFY: FAIL — 2026-11-19 claude-opus-5-5-verifier

Merged main dec9c4dba7d8 (detached home, darwin host, offline, statusgen v1.0.88 as installed), all 13 rows fresh through statusgen verifyrun; witness below, verbatim.

Verification-Attestation: medici-finance/assay#7216 run=05838426e1a38665469bf3e1f8d40f83bfa2f96490305035d71efb5ba5745f14 source=dec9c4dba7d8b4fe2c00d81179f424829ef1d45a brief=docs/streams/build-less-brittle/brief-04-intake-by-error-class.md model=claude-opus-5-5 tier=strong

Expect check of each witness hash (the tool stamps rows 4–9 and 13 exit-status only): rows 1, 2, 3, 5, 11, 12 printed 2, 6, 1, 1, "2 then 4", "1 then 1"; rows 4, 7–9, 13 printed their Expect token; row 10's hash equals a same-command probe whose output ends "summary: 3 corroborated, 0 disproved, 1 unchecked, 0 brief(s) claiming nothing" (exit 0).

Row 6 fails its Expect: the command exits 0 and prints 2 (hash 53c234e5e847, the hash of "2"), Expect is exactly 1. statusgen/checks.go now carries the token at line 16 (validBriefStatus) and line 19 (validPlaceholderStatus), the second added by f4f2a920900a (medici-finance/assay#3407, 2026-10-18). The token the skill uses is still valid in both maps, so the row's literal count looks like a stale check definition; that is routed separately and does not change this result.

RISK-VALUE: DERIVED — design-owed counted-instance threshold = 3 @ plugins/assay/skills/intake-desk/SKILL.md:353 — the stream spec's trigger (docs/streams/build-less-brittle/spec.md:113–114) and Task step 3; reversible prose knob, all risk answers no.
RISK-VALUE: DERIVED — design-owed merged-fix threshold = 2nd @ plugins/assay/skills/intake-desk/SKILL.md:354 — same spec lines ("or at its 2nd merged fix, whichever comes first").
Also enumerated, reversible and ranked lower: class-issue opening = second symptom @ intake-desk SKILL.md:350; brittle-module trigger = first counted instance @ :354; review recurrence = three or more times @ pr-review-desk SKILL.md:701; defaultNewRate = 3 @ tools/desk/cmd/deskfile/deskfile.go:456 (named by the brief, unchanged by it).

rows_passed=12 rows_failed=1 rows_total=13

**VERIFY: FAIL** — row 6: printed 2, Expect 1.

### Non-implementer verifier re-run — VERIFY: FAIL — 2026-11-24 claude-opus-5-5-verifier

Merged main 769e2a8b3860 (detached home, darwin host, offline, declared verifier Git environment, TMPDIR in owned task scratch outside the home, statusgen v1.0.92 as installed), all 13 rows fresh through statusgen verifyrun; witness below, verbatim.

Verification-Attestation: medici-finance/assay#7544 run=fd5fa9d96171d8cfd79c86fa9c32f65955bf9449762b48bb9495d348247e732c source=769e2a8b3860f66445772dc066a9cac7a1d9ef08 brief=docs/streams/build-less-brittle/brief-04-intake-by-error-class.md model=claude-opus-5-5 tier=strong

Expect check of each witness hash (the tool stamps rows 4–9 and 13 exit-status only), read from a same-command readable pass a few seconds earlier in the same environment (supplemental, no acceptance credit): rows 1, 2, 3, 5, 11, 12 printed 2, 6, 1, 1, "2 then 4", "1 then 1"; rows 4, 7–9, 13 printed their Expect token; rows 7–9 resolved impl to 23ebf3fc7bf0 (squash of #1876) with line counts 537 → 537, 1023 → 1023 and 882 → 882; row 10 exited 0 and ended "summary: 3 corroborated, 0 disproved, 1 unchecked, 0 brief(s) claiming nothing", with the one UNCHECKED entry being the out-of-scope labels line as the Expect cell states. Every witness hash is byte-identical to the 2026-11-19 run at dec9c4dba7d8.

Row 6 fails its Expect: the command exits 0 and prints 2 (hash 53c234e5e847, the same hash as row 1, which printed 2); Expect is exactly 1. statusgen/checks.go carries the token at line 16 (validBriefStatus) and line 19 (validPlaceholderStatus), the second added by f4f2a920900a (medici-finance/assay#3407). The `blocked` token the skill uses is valid in both maps, so the deliverable's intent holds; the literal count is a stale check definition (blocker class check-definition) needing a reviewed Expect repair (for example ≥ 1) and fresh admission after it lands. Unchanged since the 2026-11-19 FAIL.

RISK-VALUE: DERIVED — design-owed counted-instance threshold = 3 @ plugins/assay/skills/intake-desk/SKILL.md:353 — the stream spec's trigger (docs/streams/build-less-brittle/spec.md:113–114) and Task step 3; reversible prose knob, all risk answers no.
RISK-VALUE: DERIVED — design-owed merged-fix threshold = 2nd @ plugins/assay/skills/intake-desk/SKILL.md:354 — same spec lines ("or at its 2nd merged fix, whichever comes first").
Also enumerated, reversible and ranked lower: class-issue opening = second symptom @ intake-desk SKILL.md:350; brittle-module trigger = first counted instance @ :354; review recurrence = three or more times @ pr-review-desk SKILL.md:701; defaultNewRate = 3 @ tools/desk/cmd/deskfile/deskfile.go:456 (named by the brief, unchanged by it).

rows_passed=12 rows_failed=1 rows_total=13

**VERIFY: FAIL** — row 6: printed 2, Expect 1 (stale check definition; deliverable token valid).

## Review
Gate: model (from frontmatter). Rows 7–9 compare each skill at this brief's own change against
the same file just before it (the base is derived in the row; see the README's shared
conventions), so growth or shrinkage by other PRs on main never moves the bar.
