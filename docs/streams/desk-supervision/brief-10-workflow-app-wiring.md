---
brief: assay:assay:desk-supervision:10
title: Confirm or repair the workflow App wiring — one identity holding workflows:write, installed and scope-proven
why: >-
  The whole workflow-only-PR model rests on ONE narrowly-scoped identity — the workflow App —
  actually existing, being installed on the repo, and holding exactly the scope it should and no
  more. Today workflow files are hand-landed because the desk Apps deliberately lack
  workflows:write; if the intended single-holder App is missing, mis-scoped, or wired only for a
  straight-to-default-branch promote job rather than to author a PR, the model cannot be turned
  on. This brief establishes the ground truth before any verb is built on top of it, and turns a
  missing or mis-scoped App into an explicit provisioning ask rather than a silent blocker.
wave: 0
depends: []
unblocks: ["desk-supervision/11"]
effort: M
gate: human
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}
gate-why: >-
  The subject is a credential's permission scope: an identity holding workflows:write can rewrite
  what every CI check asserts, a supply-chain surface. The human is confirming that exactly ONE
  identity holds that grant, that its scope is contents:write + workflows:write +
  pull_requests:write + metadata:read — the set the duty requires — with administration, actions,
  checks/statuses:write, members, and secrets/variables all withheld, and — if provisioning is
  needed — authorising the App install/permission act, which GitHub reserves for a signed-in
  human.
design: DR-workflow-app-landing
decision-trigger: creation
decision-issue: 1245
issues: [1185, 1187]
schema: brief-v2
version: 1
id: 6c314a91-7a46-40d0-babb-64122a8792f7
authored: 2026-09-16 by desk-supervision authoring session
exec-tier: strong
exec-tier-why: >-
  (b) — correctness is a cross-artifact argument: the App's GRANTED permission set (read from the
  forge) against its DECLARED duties against the fleet-wide invariant that no OTHER App holds
  workflows:write.
sources:
  - "[DR-workflow-app-landing](../decisions/DR-workflow-app-landing.md) — the design record this brief's human gate dereferences; it proposes the one-identity model and defers merge-authority to this gate."
  - "ci/staged-workflows/README.md — states plainly that no bot or App in this project holds workflow-push permission and that GitHub hard-rejects an App push to .github/workflows/*; the constraint this brief measures against."
  - "tools/ci-load/activation/README.md — the second staging area, same constraint; #1187 tracks three of its five copies gone stale."
  - "docs/adopting-assay.md — the App setup runbook the workflow App must be recorded in alongside the desk-role Apps."
  - "docs/streams/apps-installer/README.md and design.md — the app-scopes-vs-duties preflight (granted-vs-declared) that is the dereferencing check here, and the tier model the workflow App sits beside as a capability, not a tier."
  - "freshness-checked 2026-09-16 @ e9fa19d3"
consumers:
  - "docs/adopting-assay.md: fixed-here (the workflow App is recorded in the §2 App inventory)"
  - "the desk App-scopes-vs-duties preflight: out-of-scope (it reads the LIVE granted permission set from the forge, not this doc; Verify row 5 exercises it against the live App rather than this brief changing what it reads)"
files:
    - docs/adopting-assay.md
    - docs/streams/desk-supervision/workflow-app-scope.md
checks:
  - id: "1"
    class: host
    run: test -f docs/streams/desk-supervision/workflow-app-scope.md
    expect:
      - {kind: exit, op: ==, value: "0"}
  - id: 2a
    class: host
    run: 'grep -q -E ''workflows: write'' docs/streams/desk-supervision/workflow-app-scope.md'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: '>=', value: "3"}
    text: '(one dedicated pattern per invocation — `grep -c` counts matching LINES not matching patterns, so a single correctly-phrased scope sentence false-fails a `≥3` line-count threshold; #1228 review)'
  - id: 2b
    class: host
    run: 'grep -q -E ''contents: write'' docs/streams/desk-supervision/workflow-app-scope.md'
    expect:
      - {kind: exit, op: ==, value: "0"}
  - id: 2c
    class: host
    run: 'grep -q -E ''pull_requests: write'' docs/streams/desk-supervision/workflow-app-scope.md'
    expect:
      - {kind: exit, op: ==, value: "0"}
  - id: 2d
    class: host
    run: 'grep -q -E ''metadata: read'' docs/streams/desk-supervision/workflow-app-scope.md'
    expect:
      - {kind: exit, op: ==, value: "0"}
  - id: "3"
    class: host
    run: grep -n -i 'workflow App' docs/adopting-assay.md
    expect:
      - {kind: stdout, op: '>=', value: "1"}
    text: ≥ 1 match
  - id: "4"
    class: ci
    run: statusgen --consumers --root . --brief desk-supervision/10
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: (consumers routing corroborated against the diff)
  - id: "5"
    class: human
    tags: [dereference]
    expect:
      - {kind: exit, op: ==, value: "0"}
    target: '(under the workflow App''s JWT) `GET /app/installations/{installation_id}` for the App''s installation on this repository, e.g. `curl -fsS -H "Authorization: Bearer $APP_JWT" https://api.github.com/app/installations/$INSTALLATION_ID` — read `.permissions`, `.events` and `.repository_selection`. `$INSTALLATION_ID` comes from `GET /repos/{owner}/{repo}/installation` under the same JWT. GitHub has no `/installation/permissions` endpoint. The `permissions` object in the response to `POST /app/installations/{installation_id}/access_tokens` equals the grant only for an un-narrowed mint (a request with no `permissions` or `repositories` body): a narrowed mint returns just the requested subset, which can hide a widened grant. It also carries no `.events`, so this row uses the `GET`'
    text: '`.permissions` is exactly `contents=write`, `workflows=write`, `pull_requests=write`, `metadata=read` — the set the duty requires — AND none of `administration`, `actions`, `checks`/`statuses=write`, `members`, secrets/variables is present; `.events` is empty; `.repository_selection` (`selected` or `all`) is recorded as an open reading'
  - id: "6"
    class: human
    tags: [dereference]
    expect:
      - {kind: exit, op: ==, value: "0"}
    target: 'for every other App installed on this repository (each desk-role App, and any inbound-lane, loop or single-purpose App, third-party Apps included), read its granted set. Enumerate with `GET /orgs/{org}/installations`, which needs an org-owner read: each entry carries `.app_slug`, `.permissions`, `.events` and `.repository_selection`, so one call both lists and reads every installation in the organization; an entry holding `workflows` with `repository_selection: selected` counts against this row unless its repository list is shown to exclude this repository. Per App, `.permissions` from `GET /app/installations/{installation_id}` under that App''s JWT is equivalent. The `permissions` object of an installation-token creation response (`POST /app/installations/{installation_id}/access_tokens`) counts only from an un-narrowed mint (no `permissions` or `repositories` in the request body); a narrowed mint omits `workflows` even when the installation holds it. A set that cannot be enumerated is could-not-check, never a pass'
    text: 'NONE reports `workflows=write` — the workflow App is the sole holder of that one permission (the other three in row 5 are not sole-holder-checked; only `workflows: write` is)'
---

# Brief 10 — Confirm or repair the workflow App wiring

## Context

files:
- **edit** `docs/adopting-assay.md` — record the **workflow App** in the App inventory as a capability that stands beside the desk-role Apps (it is not one of the desk roles and not a tier): the single identity holding `workflows: write`, scoped to `contents: write` + `workflows: write` + `pull_requests: write` + `metadata: read`, subscribing to zero webhook events, with `administration`, `actions`, `checks`/`statuses: write`, `members`, and secrets/variables withheld.
- **create** `docs/streams/desk-supervision/workflow-app-scope.md` (planned) — a short scope-and-duties note: the exact permission set (granted AND withheld), the duties it discharges (author a workflow-only PR; optionally land it — see the DR's deferred merge-authority sub-decision), and the invariant that NO other App holds `workflows: write`.

facts:
- workflows-write-holders-should-be: exactly one (the workflow App). Every desk-role App: none.
- required-scope: `contents: write` + `workflows: write` + `pull_requests: write` +
  `metadata: read`, zero events; `pull_requests: write` is required because the App's duty is to
  open (and, only under identity-merges, merge) the workflow-only PR — a forge action
  `contents`/`workflows` do not cover. Withheld, and checked as absent: `administration`,
  `actions`, `checks`/`statuses: write`, `members`, secrets/variables.
- sole-holder-invariant: binds `workflows: write` ALONE — the scope is a four-permission granted
  set plus a named withheld set, not "nothing else" read literally (a `pull_requests`-less App
  could not discharge the duty this record assigns it).
- constraint: GitHub hard-rejects any App push that creates or updates a `.github/workflows/*`
  file unless the App holds `workflows: write` — established in `ci/staged-workflows/README.md`.
- ground-truth-unknown-at-authoring: whether such an App is installed on this repo with the
  PR-authoring capability is NOT verifiable from the brief; it is Verify row 5's job, and a
  missing/mis-scoped result is a provisioning ask, not a defect in this brief.
- single-point-of-failure: the App's permission GRANT itself — one mis-scope (too wide, or held
  by more than one App) defeats the concentration. Second layer: the app-scopes-vs-duties
  preflight (row 5) reads the live grant and refuses on drift, and row 6 proves the negative —
  no other App holds the scope — so a widening is caught in a different component (the forge grant)
  from where it is declared (the doc).

## Human decision
<!-- decision-trigger: creation — options enumerable now; filed as the brief lands. Self-contained. -->
A workflow change today is hand-landed: an author who cannot write `.github/workflows/*` stages a
copy of the file, and a human copies it into place in a separate commit. That step stalls (a
change sat over a week waiting for it) and drifts (staged copies go stale and, landed verbatim,
silently revert intervening fixes). The proposed fix rests on ONE narrowly-scoped identity — a
workflow App — holding the only permission to write workflow files, so a workflow change can ride
its own reviewable pull request instead of a hand copy. Before anything is built on it, a human
must confirm that identity's ground truth and authorise any provisioning.

What is being decided:

1. Whether the workflow App exists, is installed on this repository, and holds exactly
   `contents: write` + `workflows: write` + `pull_requests: write` + `metadata: read` — the set
   its duty (open, and optionally merge, the workflow-only PR) actually requires — with
   `administration`, `actions`, `checks`/`statuses: write`, `members`, and secrets/variables all
   withheld, and no other identity holding `workflows: write`.
2. If it does not — whether to provision it now (create or adjust the App, set that exact scope,
   install it), which is an act only a signed-in human can perform.
3. The merge-authority posture to carry into the next brief: may the workflow App also merge its
   own workflow-only pull request, or does a human merge it as with every other pull request.

Options:
1. **Confirm as-is** — the App exists and is correctly scoped; record it and proceed. Next: the
   contract-and-verb brief builds on a confirmed identity.
2. **Provision, then confirm** — the App is missing or mis-scoped; a human creates/adjusts and
   installs it to the exact scope, then this brief's checks are re-run. Next: same as option 1
   once green.
3. **Hold** — the one-identity model is not accepted; the staged-copy hand-landing continues.
   Next: this stream's briefs 11 and 12 do not proceed.

Recommendation: **option 1 or 2** (whichever the ground truth requires) with merge-authority set
to **human-merges** for the first cutover, revisiting once the path is proven.

Default if no answer: none — blocks until answered. Mechanically, this brief's README row (and
briefs 11/12's) stays at status `blocked` (`lifecycle-v1.md` §2.0 — excluded from Next-up) while
this record is `proposed`; the design-approval gate alone does not hold a `todo` row out of
Next-up, so `blocked` is the control this brief and its siblings actually rely on until a ruling
flips them back to `todo`.

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only the docs this
  brief specifies.
- Stop at `implemented` — you do not set verified/done.
- Do NOT create, install, or re-scope any App yourself: provisioning is a human act. If the App is
  missing or mis-scoped, report it as `NEEDS_CONTEXT` / a provisioning ask and stop.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. Add the workflow App to the App inventory in `docs/adopting-assay.md`: its exact scope, that it
   is the SINGLE holder of `workflows: write`, and that it is a capability beside the desk roles,
   not a desk role or a tier.
2. Write `docs/streams/desk-supervision/workflow-app-scope.md` (planned): the permission set, the duties, and
   the no-other-holder invariant, cross-linking the DR.
3. Record the ground-truth result of Verify rows 5 and 6 (confirmed / provisioning-required) in the
   Evidence section, and if provisioning is required, name it as the ask to the driver.

## Verify (executable — no prose-only DoD items)

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). Rows 5 and 6 record the
     ground-truth outcome: confirmed, or provisioning-required (a could-not-check that names the
     human provisioning ask). -->

## Review
Gate: human (from frontmatter — sensitive-data is yes). Human gate is MANDATORY: the reviewer
confirms the scope is exactly as stated and no wider, and that exactly one identity holds it.
Reviewer records verdict + date in the stream README table.
