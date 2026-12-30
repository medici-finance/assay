---
brief: assay:assay:server-controls:03
title: The required-check enforcement pattern — a fine invariant as a required status check reported by a non-author-controllable runner
why: >-
  Anything finer than the fixed ruleset menu can only be enforced one way on the forge: as a
  required status check whose green the ruleset demands, where the check is our code enforcing the
  fine rule. This repo already runs one such check (leak-sweep). But a required check is only as
  trustworthy as the identity that reports it and the context it runs in — a check that runs in the
  PR branch's own pull_request workflow, or reports under an identity the author holds, or whose
  source the author can edit, degrades to self-attestation: a green lamp the policed party wired
  themselves. Every future fine-grained control this stream adds depends on getting this pattern
  right ONCE. This brief is that reusable pattern and its self-attestation caveat, stated as the
  design the cross-operator check (brief 05) and any later fine control are built on.
wave: 1
depends: ["server-controls/01"]
unblocks: ["server-controls/05"]
effort: M
gate: human
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}
design: DR-server-controls
decision-trigger: creation
issues: [997]
schema: brief-v2
authored: 2026-09-16 by server-controls authoring session
gate-why: >-
  This brief fixes the pattern every server-side fine-grained control in the fleet will be built
  from. Getting it subtly wrong is a security failure that reads as closed: a required check that
  can be satisfied by the party it polices (author-controllable execution context, author-held
  reporting identity, or an editable source) looks enforced on the ruleset while enforcing nothing.
  A human confirms the four trust conditions are necessary and sufficient as stated, and that the
  self-attestation failure mode is characterised correctly, before any check is built to this shape.
sources:
  - "docs/streams/server-controls/spec.md §0 primitive 3 and its self-attestation caveat"
  - "docs/streams/decisions/DR-server-controls.md — the pattern and its four conditions;
    this brief is the stream-side expression of that record's primitive-3 design"
  - "docs/streams/forge-neutral/brief-19-human-only-surfaces-server-side.md — the human-approved
    required-check proposal is a concrete INSTANCE of this pattern (a required check keyed on the
    approving identity); this brief generalises the shape it uses"
  - "#997 — the anti-collusion residual this pattern is the mechanism for closing (the reference
    application is brief 05)"
  - "freshness-checked 2026-09-16 @ e9fa19d3 (origin/main) — live read of the `leak-sweep` ruleset
    (id 20872509) confirms a `required_status_checks` rule naming context `leak-sweep`, i.e. a live
    in-production instance of this pattern; no required-check-pattern design doc exists under
    docs/streams/server-controls/ yet"
domain: complex
version: 1
id: 9d4f7a2c-1e83-4b6d-8a05-3f2c9e1d7b40
files:
    - docs/streams/server-controls/required-check-pattern.md
    - docs/streams/server-controls/README.md
    - changelog/server-controls-03-required-check-pattern.md
checks:
  - id: "1"
    class: host
    tags: [dereference, risk-bearing]
    run: gh api repos/medici-finance/assay/rulesets/20872509 --jq '.rules[]|select(.type=="required_status_checks").parameters.required_status_checks[].context'
    expect:
      - {kind: lines, op: contains, value: leak-sweep}
    needs: [forge]
    text: output is `leak-sweep` — the pattern doc's "this repo runs a live instance" claim dereferenced against the live ruleset, not asserted
  - id: "2"
    class: host
    run: f=docs/streams/server-controls/required-check-pattern.md; test -f $f && grep -iq 'non-author identity' $f && grep -iq 'base repositor' $f && grep -Eiq -e 'protected source' -e 'protected path' $f
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: trust conditions (a)-(c) are present in the pattern doc
  - id: "3"
    class: host
    run: grep -Eiq 'self-attestation' docs/streams/server-controls/required-check-pattern.md && grep -Eiq 'pull_request' docs/streams/server-controls/required-check-pattern.md
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the failure term and the head-run `pull_request` trap are named
  - id: "4"
    class: host
    run: grep -Eiq 'negative[- ]path' docs/streams/server-controls/required-check-pattern.md
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the negative-path Verify obligation every application inherits is stated
  - id: "5"
    class: host
    run: f=docs/streams/server-controls/required-check-pattern.md; grep -Eiq 'custod' $f && grep -Eiq -e 'roster' -e 'approver set' $f && grep -Eiq -e 'editable' -e 'policed party can edit' $f
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: condition (d), custodied evidence, is present, names the roster/approver-set case, and states the editable-input failure mode explicitly (not just the runner-side conditions)
---

# Brief 03 — The required-check enforcement pattern

## Context

files:
- `docs/streams/server-controls/required-check-pattern.md` (planned) — the reusable pattern + the four trust conditions + the self-attestation caveat.
- `docs/streams/server-controls/README.md` — brief-table row (generated by statusgen regen).
- `changelog/server-controls-03-required-check-pattern.md` (new) — highlight fragment.

single-point-of-failure: the ONE control a fine-grained rule depends on under this pattern is the
required status check itself. The pattern's whole job is to ensure that single control is NOT
also controllable by the party it polices — so the design deliberately builds the check's trust
from four INDEPENDENT properties (who reports it, where it runs, whether its source is
protected, and — where the rule's input includes data beyond the triggering event itself —
whether that input data is under the same non-author-controllable custody), each failing for a
different reason in a different place. A check that satisfies only some of the four is the
single-point-of-failure this brief exists to forbid; there is no "second convention" behind it,
because a second convention shares the first's failure mode (see the DR). The layers are the four
conditions, not a duplicated assertion.

facts:
- The forge enforces "check X is green"; check X is operator code enforcing the fine rule. This
  is the only mechanism for a rule finer than the ruleset menu.
- `medici-finance/assay` runs a live instance: the `leak-sweep` ruleset (id 20872509) names a
  required status check `leak-sweep`, reported by a base-repo (house-side) runner the PR author
  does not control — the pattern in production.
- The four trust conditions, each independent: (a) **non-author identity** — the author cannot
  post the check's status; (b) **base-repo execution** — the check runs from the base repository,
  never the PR branch's own `pull_request` workflow (whose code the head author controls); (c)
  **protected source** — the check's own workflow/action/ruleset entry lives on a protected path,
  with the caveat that "protected" is not independent of the policed party where that party is
  also the merging party (the common case for an in-repo control) — an application relying on (c)
  alone in that shape must name an explicit mitigation (CODEOWNERS on the path, a separate
  ruleset covering it, or hosting the definition out-of-repo); (d) **custodied evidence** — where
  the rule reads input data beyond the triggering event (a roster, an identity map, an
  independent-approver set), that data sits under the same non-author-controllable custody as the
  runner, with its location and its owner named. A rule that reads such data from something the
  policed party can edit (an inline workflow list, a repo variable, a roster file in the repo
  itself) is self-attestation arriving through the input rather than through the runner — a check
  can satisfy (a)-(c) perfectly and still be defeated this way.
- Violating any one degrades the check to **self-attestation**. A check missing (b) is the most
  common trap: `pull_request`-triggered jobs execute head code, so the author edits the check. A
  check missing (d) is the quieter trap: the runner and its reporting identity are sound, but the
  rule's own input data is not, so the check still enforces nothing against the party who can edit
  that data.

## Human decision
A pattern is being set for how every server-side rule finer than the forge's fixed protection menu
is enforced: as a required status check the merge gate demands, produced by our own code. The
decision is whether the four conditions that make such a check trustworthy are the right ones and
are stated strongly enough, because a check that misses any of them looks enforced while enforcing
nothing — the party the rule polices can quietly make it pass.

The four conditions proposed: the check reports under an identity the policed party does not hold;
the check runs from the base repository, never from the pull request branch's own build (whose code
that party controls); the check's own source sits behind the same protection, with a named
mitigation where the policed party is also the merging party; and any input data the rule reads
beyond the triggering event — a roster, an approver set — is held under that same
non-author-controllable custody, named and never left as an unspecified, editable extra. A check
that meets only some of these is to be treated as advisory, never relied on as a real control.

Options:
1. **Approve the pattern and its four conditions as the fleet standard** — every future
   fine-grained control is built to this shape and reviewed against it; the cross-operator check is
   the first application.
2. **Approve with changes** — state which condition to strengthen, relax, or add; the pattern is
   re-authored before anything is built to it.
3. **Reject** — the pattern is parked and no fine-grained required check is standardised until a
   different design is agreed.

Default if no answer: none — blocks until answered, since briefs that build on the pattern
cannot safely start without it.

## Ground rules
- NEVER git push / trigger workflows / run mutating kubectl. No check is built or wired here — this
  brief writes the pattern doc only. Leave commits per the task.
- Stop at `implemented` — you do not set verified/done.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. Write `docs/streams/server-controls/required-check-pattern.md` (planned): the pattern (required check as
   the mechanism for a rule finer than the menu), the four trust conditions (a)/(b)/(c)/(d) with the
   independence of each spelled out, and the self-attestation failure term.
2. Record the `leak-sweep` check as the live exemplar (base-repo runner, non-author identity),
   citing its ruleset entry (context `leak-sweep`, id 20872509) as the dereferenceable proof the
   pattern is real and not aspirational. Note that `leak-sweep`'s rule reads its input data — a
   private, withheld-token map — from custody held outside the policed party's reach (evaluated by
   a separate, privately-run process outside this repo's own runner, per this repo's own committed
   `leaksweep-pattern.yml` workflow header), so it exercises all four conditions (a)-(d); it is the
   live exemplar for (d), not a gap needing one.
3. State the **negative-path obligation** every application of this pattern inherits: its Verify
   table must carry a row that VIOLATES one condition (e.g. an author-posted status, a head-run
   workflow, or an edit to the check's own input data by the policed party) and proves the gate
   reddens — a check verified only on the happy path has verified nothing about its own trust.
4. For condition (d): require every application that reads input data beyond the triggering event
   to name, in its own design doc, where that data lives and who may change it — not defer it to
   an "operator's chosen rule" left unspecified.

## Verify (executable — no prose-only DoD items)

Classes: `check`, `+dereference`.


## Pre-mortem → detection map

| Failure mode of the work | Caught by |
|---|---|
| The doc asserts a live instance that doesn't exist | row 1 — dereferenced against the live leak-sweep ruleset |
| One of the four conditions is dropped, so applications can miss it | row 2 + row 5 — all four must be present |
| The self-attestation trap (head-run workflow) is not named, so applications repeat it | row 3 |
| Applications get built with happy-path-only Verify, hiding a broken check | row 4 + the human gate — the negative-path obligation is inherited, not optional |
| A check satisfies (a)-(c) but reads its rule's input data from something the policed party can edit (an inline list, a repo variable, an in-repo roster), so it still enforces nothing | row 5 — condition (d) and the editable-input failure mode must be named |

## Evidence
<!-- appended at implementation time: one row per Verify item —
     (command, exit code, output line(s) or hash, date, runner).
     "verified" status requires this section filled by someone who did NOT implement. -->

## Review
Gate: human (from frontmatter) — MANDATORY: a risk answer is yes (sensitive-data). Reviewer records
verdict + date in the stream README table; the human gate is the design sign-off on the pattern.

No `+flow` Verify row: the deliverable is a documentation artifact (a doc under `docs/streams/server-controls/` plus a `changelog/` fragment) with no cross-component runtime path to exercise end to end — the cross-directory span the obligation detects is exactly that doc + fragment pairing, not a shared runtime surface.
