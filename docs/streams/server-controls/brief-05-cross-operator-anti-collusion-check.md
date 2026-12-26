---
brief: assay:assay:server-controls:05
title: Reference cross-operator / independent-approver check — the residual after require_last_push_approval, as a required status check
why: >-
  On this repo author≠approver is ALREADY enforced server-side (require_last_push_approval +
  require_extra_approval_for_unattributed_changes), so #997's original premise is partly stale. The
  genuine residual the ruleset menu cannot reach is finer: an independent/second approver, and
  cross-operator collusion where one role App pushes and a DIFFERENT role App approves — two
  distinct GitHub Apps the forge is satisfied by, unable to see they may be driven by one operator,
  because "same operator" is not a property the platform models. Only a required check reported by a
  runner neither App controls can close it. This brief is the reference design for that check —
  applying the pattern (brief 03) with the runner identity the credential decisions (brief 04) gate.
wave: 2
depends: ["server-controls/02", "server-controls/03", "server-controls/04"]
unblocks: []
effort: M
gate: human
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}
design: DR-server-controls
decision-trigger: creation
issues: [997]
schema: brief-v2
authored: 2026-09-16 by server-controls authoring session
gate-why: >-
  This designs the server-side control that closes a real, currently-unenforced collusion residual
  on this repo's own protected main (cross-operator approve-then-merge). Getting the approver rule
  or the runner's trust properties subtly wrong yields a check that reads as closed while a colluding
  pair still merges — the exact incident it exists to prevent. A human confirms both the
  characterisation of the residual (given require_last_push_approval is already on, is the remaining
  gap correctly scoped?) and that the reference check's approver rule, runner identity and fixture
  negative-path actually close it rather than trade it for a narrower hole.
sources:
  - "docs/streams/server-controls/spec.md §1 — the honest anti-collusion reality (author≠approver
    enforced; the finer residual open)"
  - "docs/streams/decisions/DR-server-controls.md — the #997 residual and the primitive-3
    direction; this brief is its reference application"
  - "docs/streams/server-controls/required-check-pattern.md (server-controls/03) — the four trust
    conditions and the inherited negative-path obligation this check is built to"
  - "docs/streams/server-controls/credential-identity-dependencies.md (server-controls/04) — the
    #900/#903/#942 rulings the runner's identity and token wait on"
  - "docs/streams/forge-neutral/brief-19-human-only-surfaces-server-side.md — the human-approved
    check (approver-is-a-trusted-human) is the sibling instance; this check is the approver-independence
    instance, both to the same pattern"
  - "#997 — the residual this closes"
  - "freshness-checked 2026-09-16 @ e9fa19d3 (origin/main) — live read of protect-main (id 20301257):
    pull_request rule carries required_approving_review_count 1, require_last_push_approval true,
    require_extra_approval_for_unattributed_changes true, dismissal_restriction.enabled false, no
    bypass_actors key; so author≠approver is enforced and the residual is genuinely the finer case.
    No cross-operator-check spec exists under docs/streams/server-controls/ yet"
domain: complex
consumers:
  - "docs/streams/server-controls/cross-operator-check.md: fixed-here (this document, added by the implementation)"
  - "docs/streams/server-controls/README.md: fixed-here (brief-table row)"
  - ".github/workflows/cross-operator-approval-gate.yml (new): out-of-scope (the workflow file implementing the reference check is authored and landed by a follow-on, gated the same way any change to .github/workflows/ is — a human review; its trigger, approver rule and base-repo reporting identity are specified in this brief)"
  - "the protect-main ruleset required-status-checks list (repo settings, id 20301257): out-of-scope (adding the check's context to the ruleset is a repo-admin act, human-performed once the workflow exists)"
version: 1
id: 5c1d9e4a-8f27-4b03-9a6e-2d7f0c3b1e58
files:
    - docs/streams/server-controls/cross-operator-check.md
    - docs/streams/server-controls/README.md
    - changelog/server-controls-05-cross-operator-check.md
checks:
  - id: "1"
    class: host
    tags: [dereference, risk-bearing]
    run: gh api repos/medici-finance/assay/rulesets/20301257 --jq '.rules[]|select(.type=="pull_request").parameters|{c:.required_approving_review_count,lp:.require_last_push_approval,ux:.require_extra_approval_for_unattributed_changes}'
    expect:
      - {kind: stdout, op: contains, value: 'c:1, lp:true, ux:true'}
    needs: [forge]
    text: dereferences the spec's premise that author≠approver is already enforced and the residual is the finer case, against live state (if lp were false the spec's scoping would be wrong and this row fails)
  - id: "2"
    class: host
    run: test -f docs/streams/server-controls/cross-operator-check.md && grep -Eiq 'independent.*approver' docs/streams/server-controls/cross-operator-check.md && grep -Eiq 'cross-operator' docs/streams/server-controls/cross-operator-check.md && grep -Eiq 'pull_request_review' docs/streams/server-controls/cross-operator-check.md
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the residual (both halves) and the check trigger are specified
  - id: "3"
    class: host
    run: grep -Eiq 'negative[- ]path' docs/streams/server-controls/cross-operator-check.md && grep -Eiq 'fixture' docs/streams/server-controls/cross-operator-check.md && grep -Eiq 'positive control' docs/streams/server-controls/cross-operator-check.md
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the inherited negative-path obligation (colluding-pair fixture reddens) and its positive control are carried into the reference check's Verify design
  - id: "4"
    class: host
    run: f=docs/streams/server-controls/cross-operator-check.md; grep -Eiq -e 'out-of-scope' -e 'repo-admin' $f && grep -Eiq -e 'follow-on' -e 'follow-up' $f
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the workflow file, the approver-set file, and the ruleset edit are routed as human/admin follow-ups, not applied here
  - id: "5"
    class: host
    run: f=docs/streams/server-controls/cross-operator-check.md; grep -Eiq -e 'mandatory' $f && grep -Eiq 'custod' $f && grep -Eiq -e 'platform-attested' -e 'attested actor' $f && ! grep -Eiq -e 'if the operator wants' -e 'optional independent-approver' $f
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the independent-approver set is stated as MANDATORY (not optional) and custodied, the rule binds to platform-attested actors rather than self-declared commit fields, and the old optional-set phrasing is gone
  - id: "6"
    class: host
    run: grep -Eiq -e 'CODEOWNERS' -e 'separate ruleset' -e 'out-of-repo' docs/streams/server-controls/cross-operator-check.md
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: a concrete self-protection mitigation is named for the check's own source and the approver-set file, not left to read as independent by default
---

# Brief 05 — Reference cross-operator / independent-approver check

## Context

files:
- `docs/streams/server-controls/cross-operator-check.md` (planned) — the reference check design.
- `docs/streams/server-controls/README.md` — brief-table row (generated by statusgen regen).
- `changelog/server-controls-05-cross-operator-check.md` (new) — highlight fragment.

single-point-of-failure: the ONE control this design places between the collusion fault and a
merge is the required status check itself. For the **author-self-approve** case that check sits
behind a genuinely independent layer: the platform's own `require_last_push_approval` trips on a
platform-tracked push event, a different signal than the check's posted review state. For the
**cross-operator** case — the residual this brief actually exists to close — the two layers are
NOT independent as originally framed: a colluding pair of distinct role Apps already satisfies
`require_last_push_approval` (they are different logins), and a check whose only rule is
"approver login differs from pusher login" is satisfied by exactly the same pair for exactly the
same reason. Two labels on one signal is not two layers. Genuine independence for the
cross-operator case requires the check's approver rule to read a SECOND, non-forge-visible signal
that login-distinctness cannot see: brief 03's condition (d), a **custodied independent-approver
set** the policed party cannot edit. That is why the design below makes that set MANDATORY rather
than an optional extra — without it, this brief's "two layers" claim does not hold for the case it
is written to close.

facts:
- Live state (freshness fact): `require_last_push_approval: true` and
  `require_extra_approval_for_unattributed_changes: true` on protect-main, so the head-pusher
  cannot supply the single approval. The base collusion case (one App pushes AND approves) is
  already blocked server-side.
- The **residual** the menu cannot express: (a) an **independent/second approver** requirement,
  and (b) **cross-operator collusion** — App A pushes, App B (a different role App) approves; the
  forge sees two legitimate Apps and is satisfied. Neither half is closed by evaluating the
  approver rule over login identity alone: two colluding Apps are, by construction, distinct
  logins, so a rule that only checks login-distinctness returns `success` on exactly the
  collusion it is meant to catch.
- The **reference check**: a base-repo workflow triggered on `pull_request_review`, reporting a
  `success`/`failure` commit status under a base-repo identity neither role App holds, that
  evaluates the approver rule at the PR head SHA. The rule has two MANDATORY parts, not one:
  (i) the approving identity is drawn from a **custodied independent-approver set** (brief 03
  condition (d)) — a roster held under the same non-author-controllable custody as the check's
  runner, with its location and its owner named, so the policed party cannot add a second
  identity of its own to the set; and (ii) the approving identity is distinct from every
  **platform-attested** actor in the PR's history — the push event actor and the review
  submitter as the platform records them, never the self-declared commit `author`/`committer`
  string alone, which the pushing party can shape freely. Condition (i) is what actually closes
  the cross-operator case; condition (ii) is the belt-and-suspenders check against a same-identity
  resubmission. Any other case (approver not in the custodied set, stale `commit_id`, bot-only
  approval, an identity attested only by a self-declared field) posts `failure` or nothing
  (absent ≠ pass).
- The check is built to brief 03's four conditions and inherits its **negative-path obligation**:
  its own Verify table must simulate a colluding pair on a throwaway fixture and prove the gate
  reddens — never run against real protected main. Condition (c)'s self-protection circularity
  applies directly here: a colluding pair able to merge into this repo is able to merge a change
  to the check's own workflow, or to the independent-approver-set file, unless that path carries
  its own mitigation (CODEOWNERS, a separate ruleset, or an out-of-repo definition) — the
  reference design must name one, not leave (c) reading as independent when for this application
  it is not by default.

## Human decision
A server-side check is being designed to close a specific gap on this repository's protected main:
today the platform stops the person who pushed a change from being the one approval that lets it
merge, but it does NOT stop two different automated identities — one pushing, a different one
approving — from satisfying the gate together, because the forge cannot tell whether one operator
drives both. Login-distinctness alone does not close that gap either: two colluding Apps are
already distinct logins, so a rule that stops there returns `success` on the exact case it exists
to catch. The decision is whether the proposed check closes the gap correctly: it would run under
a base-repository identity that neither of those automated identities holds, and require that the
approving identity be BOTH (a) drawn from a custodied independent-approver set the policed party
cannot edit, and (b) distinct from the platform-attested actors in the change's own history,
refusing the merge otherwise.

What needs a human: is that the right rule (approver drawn from a mandatory custodied
independent-approver set AND distinct from the platform-attested push/commit actors, not
login-distinctness alone); is the independent-approver set's custody (where it lives, who may
change it) specified concretely enough to rely on; and are the check's other trust properties —
who reports it, where it runs, that a colluding pair is proven to redden it on a test repository,
and that the check's own source and the approver-set file are protected from the same colluding
pair that could otherwise edit either — sufficient to rely on it?

Options:
1. **Approve the reference design as the closure for the #997 residual** — a follow-on authors the
   base-repo workflow and the custodied approver-set file, and a human adds the check's context to
   the ruleset; the negative-path fixture proof is a merge condition on that follow-on.
2. **Approve with changes** — state the change to the approver rule, the approver-set custody, or
   the trust properties; the reference design is re-authored before any workflow is built.
3. **Reject / accept the residual** — record that author≠approver is deemed sufficient and the
   finer residual is accepted; the check is not built.

Default if no answer: none — blocks until answered; the residual stays open and tracked meanwhile.

## Ground rules
- NEVER git push / trigger workflows / run mutating kubectl. NO workflow file is authored and NO
  ruleset is edited here — this brief writes the reference design doc only. Leave commits per the task.
- Any fixture demonstration the design specifies is FIXTURE-REPO ONLY; a collusion simulation must
  never be pointed at `medici-finance/assay` itself.
- Stop at `implemented` — you do not set verified/done.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. Write `docs/streams/server-controls/cross-operator-check.md` (planned): the residual (a)/(b) precisely, and
   the reference check — trigger, approver rule (approver drawn from a MANDATORY custodied
   independent-approver set, and distinct from the head's platform-attested authorship — never
   "optional" or "if the operator wants one"), head-SHA binding, base-repo reporting identity, and
   the three-state discipline (success / failure / absent≠pass).
2. Apply brief 03's four trust conditions explicitly, including (d): name the independent-approver
   set's custody concretely — where it lives (e.g. a file on a protected path in a base-repo-only
   location, or an out-of-repo store) and who may change it — as part of this brief's own design,
   not left to a future implementer to invent. Cite brief 03's `leak-sweep` exemplar (its rule's
   input data — a private, withheld-token map — held outside the policed party's reach, evaluated
   by a separate, privately-run process outside this repo's own runner) as the precedent for this
   custody shape, rather than specifying one from scratch. Bind the rule's "distinct from history" half to
   platform-attested actors (the push event actor, the review submitter) explicitly, and exclude
   self-declared commit `author`/`committer` strings as rule inputs. Carry the inherited
   negative-path obligation into the reference check's own (specified) Verify table: a
   colluding-pair fixture that reddens, plus a positive control (a legitimate independent approval
   clears the check).
3. Cite brief 04's mapped decisions as the gate on the runner's identity/token; route the workflow
   file, the approver-set file, and the ruleset edit as human/admin follow-ups (do not author
   them). Name the self-protection mitigation (condition (c)) for both the check's own workflow
   path and the approver-set file's path — CODEOWNERS, a separate ruleset, or an out-of-repo
   definition — so the design does not rely on "protected source" alone where the policed party is
   also the merging party.

## Verify (executable — no prose-only DoD items)

Classes: `check`, `+dereference`.


## Pre-mortem → detection map

| Failure mode of the work | Caught by |
|---|---|
| The spec scopes the residual wrongly (treats author-self-approve as the gap, which is already closed) | row 1 — live read proves require_last_push_approval is on, so the spec must scope the FINER case |
| The reference check is specified with only happy-path Verify, hiding a check a colluding pair clears | row 3 + human gate — the negative-path fixture proof is inherited and mandatory |
| The brief quietly authors the workflow/ruleset edit (an admin act) instead of specifying it | row 4 + Review — those must be routed as human/admin follow-ups |
| The approver rule is evaluated over login-distinctness alone, so a colluding pair of distinct Apps satisfies it by construction — the detector cannot detect the fault it is meant to catch | row 5 — the custodied independent-approver set must be MANDATORY, not an optional parenthetical the reviewer could mistake for the real control |
| The rule diffs against self-declared commit author/committer strings, which the pushing party can shape to exclude the intended approver | row 5 — platform-attested actors only; self-declared fields excluded as rule inputs |
| The SPOF framing claims two independent layers when, for the cross-operator case, both read the same login-distinctness signal | Context §single-point-of-failure, corrected above — the human gate confirms the custodied set is the genuinely second signal, not a restated login check |
| A colluding pair able to merge is also able to edit the check's own workflow or the approver-set file (self-protection circularity) | row 6 — a concrete mitigation (CODEOWNERS / separate ruleset / out-of-repo definition) must be named for both paths |

## Evidence
<!-- appended at implementation time: one row per Verify item —
     (command, exit code, output line(s) or hash, date, runner).
     "verified" status requires this section filled by someone who did NOT implement. -->

## Review
Gate: human (from frontmatter) — MANDATORY: a risk answer is yes (sensitive-data). Reviewer records
verdict + date in the stream README table; the human gate is the sign-off on the residual scoping
and the reference check's trust properties.

No `+flow` Verify row: the deliverable is a documentation artifact (a doc under `docs/streams/server-controls/` plus a `changelog/` fragment) with no cross-component runtime path to exercise end to end — the cross-directory span the obligation detects is exactly that doc + fragment pairing, not a shared runtime surface.
