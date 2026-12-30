---
brief: assay:assay:server-controls:02
title: Standardize on rulesets and retire classic protection so controls are readable (#1020)
why: >-
  #1020 is a READ gap, not an enforcement gap. deskflip's checks-green gate reads the rulesets
  API for required status checks; on a repo using classic branch protection instead, that read
  returns zero required checks and the gate reports could-not-check, so every draft PR on that
  repo is wrongly handed to a human every cadence. The controls may be perfectly fine — they are
  just written in an API the App cannot read. Making every repo speak ONE readable API (rulesets),
  and retiring classic protection, closes the read gap without widening any grant; the alternative
  is granting administration:read so the classic API becomes readable, kept as the interim for a
  repo that cannot yet migrate. This brief is the plan and the readability contract, not the migration.
wave: 1
depends: ["server-controls/01"]
unblocks: ["server-controls/05"]
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: [1020]
schema: brief-v2
authored: 2026-09-16 by server-controls authoring session
sources:
  - "docs/streams/server-controls/spec.md §0 primitive 2 and §3.2 — the readability primitive
    and why standardizing on rulesets is the default over the administration:read grant"
  - "docs/streams/decisions/DR-server-controls.md — the #1020 options (grant vs
    standardize) and the chosen default, cited here as the design rationale (this brief is
    gate: model and needs no design gate itself, but implements that record's #1020 direction)"
  - "#1020 — the read gap, its named classic-protection repos, and its own note that the classic
    endpoint needs administration:read"
  - "freshness-checked 2026-09-16 @ e9fa19d3 (origin/main) — deskflip's checks-green read is the
    deskkit forge layer's rulesets reader (`tools/desk/internal/deskkit/forge_github.go`, with
    `forge_github_reqchecks_test.go` covering required-checks parsing); no classic-protection
    fallback and no standardization runbook exists in the tree today, so this deliverable is not
    already satisfied"
domain: complicated
consumers:
  - "docs/streams/server-controls/readable-standardization.md: fixed-here (this document, added by the implementation)"
  - "docs/streams/server-controls/README.md: fixed-here (brief-table row)"
  - "tools/desk/internal/deskkit/forge_github.go: follow-up server-controls/02 (this brief; the honest both-empty→could-not-check readability guard lands with the implementation and flips to fixed-here then)"
  - "the classic-protection repos' branch settings (repo admin): out-of-scope (migrating a repo from classic protection to an equivalent ruleset is a repo-admin act, human-performed, verified by a read-back — never done to green a client tool without confirming the equivalent ruleset is in place first)"
  - "the role App's administration:read grant: out-of-scope (a permission-grant decision, human-made; kept as the interim only for a repo that cannot yet migrate)"
version: 1
id: 6b2e8d17-4a9c-4f3e-8b51-2c7a0e9d1f64
files:
    - docs/streams/server-controls/readable-standardization.md
    - docs/streams/server-controls/README.md
    - changelog/server-controls-02-readable-standardization.md
checks:
  - id: "1"
    class: host
    tags: [dereference]
    run: grep -rln 'rulesets' tools/desk/internal/deskkit/forge_github.go && test -f tools/desk/internal/deskkit/forge_github_reqchecks_test.go
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the runbook's claim "deskflip reads required checks from the rulesets API via the deskkit forge layer" is dereferenced against the actual source, not asserted from memory
  - id: "2"
    class: host
    tags: [dereference, risk-bearing]
    run: gh api repos/medici-finance/assay/rulesets --jq '[.[]|select(.target=="branch")]|length'
    expect:
      - {kind: stdout, op: '>=', value: "1"}
    needs: [forge]
    text: ≥ 1 — confirms `medici-finance/assay` is ruleset-based (the runbook's "readable exemplar" classification is true against live state; a repo returning 0 branch rulesets would be the classic case the runbook migrates)
  - id: "3"
    class: host
    run: |-
      f=docs/streams/server-controls/readable-standardization.md
      grep -F -e 'administration: read' "$f" && echo 'the interim grant is there' || exit 1
      grep -E -e 'add ruleset.*verify.*remove' "$f" && echo 'the safe order is there'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: the interim grant is there}
      - {kind: lines, op: contains, value: the safe order is there}
    text: the runbook enumerates the interim grant and the safe migration order (presence of both)
  - id: "4"
    class: host
    run: grep -Eiq -e 'both.*empty' -e 'every readable source' docs/streams/server-controls/readable-standardization.md
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the honest could-not-check boundary (#1020's real fix) is stated
---

# Brief 02 — Standardize on rulesets, retire classic protection

## Context

files:
- `docs/streams/server-controls/readable-standardization.md` (planned) — the migration runbook + the deskflip readability contract this brief produces.
- `docs/streams/server-controls/README.md` — brief-table row (generated by statusgen regen).
- `changelog/server-controls-02-readable-standardization.md` (new) — highlight fragment.

facts:
- deskflip's checks-green gate reads required status checks from the rulesets API through the
  deskkit forge layer. On a classic-protection repo the rulesets read names no checks, so the
  gate reports could-not-check — the #1020 symptom.
- Two closures (DR-server-controls records the choice): (a) **standardize on rulesets**
  — migrate each classic repo to an equivalent ruleset, so one readable API covers every repo
  (chosen default, no widened grant); (b) grant the App **administration: read** and read the
  classic endpoint (`GET repos/{owner}/{repo}/branches/{branch}/protection/...`) as a fallback —
  kept only for a repo that cannot yet migrate.
- The **honest readability rule**: could-not-check is correct ONLY when BOTH sources (rulesets
  AND, where the grant exists, classic protection) are empty. A repo with a ruleset that names
  checks is readable and must not report could-not-check.
- The migration itself and the grant are repo-admin / permission acts; this brief writes the
  runbook and the readability contract, it applies neither.

## Ground rules
- NEVER git push / trigger workflows / run mutating kubectl. No admin acts — no ruleset created
  or edited, no permission granted. Leave commits per the task only.
- Stop at `implemented` — you do not set verified/done.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. Write `docs/streams/server-controls/readable-standardization.md` (planned): a **migration runbook** —
   for a classic-protection repo, the equivalent ruleset that reproduces its enforced settings
   (mapping each classic setting to its rulesets field), the read-back that proves the migration,
   and the order (add ruleset → verify equivalence → remove classic protection, never the reverse).
2. State the **deskflip readability contract**: it reads rulesets; could-not-check is emitted ONLY
   when every readable source is empty; a repo naming checks in a ruleset is readable. Specify the
   code boundary in `forge_github.go` (implementation is follow-up server-controls/02).
3. Document the **administration: read interim**: the classic endpoint, the grant it needs, and
   that this path is the fallback for a not-yet-migrated repo, not the default.
4. Cross-reference brief-01's audit as the input (which repos are classic) and DR-server-controls
   as the design rationale.

## Verify (executable — no prose-only DoD items)

Classes: `check`, `+dereference`.


## Pre-mortem → detection map

| Failure mode of the work | Caught by |
|---|---|
| The runbook claims deskflip reads an API it doesn't | row 1 — dereferenced against source |
| The migration order is stated backwards (remove classic before the ruleset is verified), opening a protection gap | row 3 — the add→verify→remove order must be present; Review checks it reads in that order |
| The could-not-check boundary is left vague, so the #1020 symptom recurs | row 4 |
| assay is mis-classified as classic | row 2 — live read proves it is ruleset-based |

## Evidence
<!-- appended at implementation time: one row per Verify item —
     (command, exit code, output line(s) or hash, date, runner).
     "verified" status requires this section filled by someone who did NOT implement. -->

## Review
Gate: model (from frontmatter). Reviewer records verdict + date in the stream README table.

No `+flow` Verify row: the deliverable is a documentation artifact (a doc under `docs/streams/server-controls/` plus a `changelog/` fragment) with no cross-component runtime path to exercise end to end — the cross-directory span the obligation detects is exactly that doc + fragment pairing, not a shared runtime surface.
