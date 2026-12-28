---
brief: assay:assay:server-controls:01
title: Uniform-ruleset audit — define the target menu, read each repo's current ruleset state against it
why: >-
  A forge enforces custody through a fixed ruleset menu, and the only thing the operator
  controls is whether that menu is set the SAME on every repo. It is not: client tools like
  deskflip carry could-not-check paths precisely because some repos are on rulesets and some on
  classic protection, and the settings that ARE present differ repo to repo. Nobody has a single
  table of "what each repo enforces today vs the target menu," so the divergence the client tools
  compensate for is invisible and un-actionable. This brief produces that table — the read that
  turns "provision uniformly" from a slogan into a concrete list of settings a human must change.
wave: 0
depends: []
unblocks: ["server-controls/02", "server-controls/03"]
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: [1020, 997]
schema: brief-v2
authored: 2026-09-16 by server-controls authoring session
sources:
  - "docs/streams/server-controls/spec.md §0-1 — the three-primitive reframe and the live-read
    baseline this audit extends across repos"
  - "#1020 — deskflip cannot read classic branch protection; the repos it names as classic are
    the ones this audit must record a could-not-read-via-rulesets state for"
  - "#997 — the anti-collusion menu items (require_last_push_approval, the approver-count rule)
    are columns in the target menu this audit scores each repo against"
  - "freshness-checked 2026-09-16 @ e9fa19d3 (origin/main) — live read
    `gh api repos/medici-finance/assay/rulesets` and each per-ruleset detail endpoint returned
    protect-main (20301257), leak-sweep (20872509), protect-release-tags (20301270); protect-main's
    pull_request rule carries required_approving_review_count 1, dismiss_stale_reviews_on_push true,
    require_last_push_approval true, require_extra_approval_for_unattributed_changes true, and no
    bypass_actors key. No prior ruleset-audit doc exists under docs/streams/server-controls/ (the dir
    is created by this stream's authoring PR), so this deliverable is not already satisfied"
domain: complicated
version: 1
id: 3a5c1e9f-2d47-4b8a-9e16-7c0d5a2f4b81
files:
    - docs/streams/server-controls/ruleset-audit.md
    - docs/streams/server-controls/README.md
    - changelog/server-controls-01-ruleset-audit.md
checks:
  - id: 1a
    class: host
    tags: [dereference, risk-bearing]
    run: gh api repos/medici-finance/assay --jq .full_name > /dev/null || exit 3; gh api repos/medici-finance/assay/rulesets --jq '.[].name' && gh api repos/medici-finance/assay/rulesets/20301257 | jq -e -c '.rules[] | select(.type=="pull_request").parameters | {required_approving_review_count, require_last_push_approval, dismiss_stale_reviews_on_push}'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: protect-main}
      - {kind: lines, op: contains, value: leak-sweep}
      - {kind: lines, op: contains, value: protect-release-tags}
      - {kind: lines, op: contains, value: '{"required_approving_review_count":1,"require_last_push_approval":true,"dismiss_stale_reviews_on_push":true}'}
      - {kind: exit, op: unknown, value: "3"}
    needs: [forge]
    text: The three rulesets exist and protect-main has the three stated review settings.
  - id: 1b
    class: model
    tags: [dereference, risk-bearing]
    target: The medici-finance/assay row of docs/streams/server-controls/ruleset-audit.md says the same as that live read, cell by cell.
  - id: "2"
    class: host
    run: test -f docs/streams/server-controls/ruleset-audit.md && grep -q 'required signed commits' docs/streams/server-controls/ruleset-audit.md && grep -q 'block-force-push' docs/streams/server-controls/ruleset-audit.md
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the target-menu definition enumerates the menu items (presence of the definition section)
  - id: 3a
    class: host
    tags: [dereference, risk-bearing]
    run: 'gh api repos/medici-finance/assay --jq .full_name > /dev/null || exit 3; f=docs/streams/server-controls/ruleset-audit.md && gh api repos/medici-finance/assay/rulesets --jq ''.[].name'' > /dev/null && T=$(grep ''^|'' "$f") && L=$(printf ''%s\n'' "$T" | grep -oE ''medici-finance/[a-z0-9._-]*[a-z0-9_-]'' | sort -u) && test -n "$L" && bad=0 && for r in $L; do n=$(gh api "repos/$r/rulesets" --jq ''.[].name'' 2>/dev/null) || n=; if test -n "$n"; then echo "$r: $(echo $n)"; elif printf ''%s\n'' "$T" | grep -E -e "$r([^a-z0-9._-]|\$)" | grep -c -e ''classic'' -e ''could-not-read'' > /dev/null; then echo "$r: marked"; else echo "UNBACKED $r"; bad=1; fi; done; test "$bad" = 0'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^medici-finance/[a-z0-9._-]+: '}
      - {kind: stdout, op: excludes, value: UNBACKED}
      - {kind: exit, op: unknown, value: "3"}
    needs: [forge]
    text: Every real repository the audit names returns its ruleset names, or its row is marked classic or could-not-read. It needs a login that may read them.
  - id: 3b
    class: model
    tags: [dereference, risk-bearing]
    target: Each asserted cell agrees with that repository's live ruleset; a value with no read behind it fails.
  - id: "4"
    class: host
    run: grep -q 'Provisioning ask' docs/streams/server-controls/ruleset-audit.md && grep -q '→' docs/streams/server-controls/ruleset-audit.md
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the deliverable terminates in a concrete current→target delta list, the human provisioning ask this brief produces
  - id: "5"
    class: host
    run: f=docs/streams/server-controls/ruleset-audit.md; grep -Eiq -e 'recurrence' -e 're-audit' -e 're-run' $f && grep -Eiq 'repo is added' $f
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the recurrence trigger (re-run when a repo is added to the configured set) and its owner are stated, not left implicit
---

# Brief 01 — Uniform-ruleset audit

## Context

files:
- `docs/streams/server-controls/ruleset-audit.md` (planned) — the target-menu definition + the per-repo current-vs-target table this brief produces.
- `docs/streams/server-controls/README.md` — brief-table row (generated by statusgen regen).
- `changelog/server-controls-01-ruleset-audit.md` (new) — the highlight fragment for the implementation PR.

facts:
- The **target menu** is the coarse, forge-fixed set the audit scores against:
  required-approval-count, require-last-push-approval, dismiss-stale-on-push,
  restrict-who-can-push, restrict-who-can-dismiss, required signed commits, block-force-push
  (`non_fast_forward`), block-deletion (`deletion`), required status checks. (GitLab equivalents:
  the same, plus *prevent approval by author* and *prevent approval by committers*.)
- The concrete repo set is NOT hardcoded in the deliverable: it is read at run time from the
  operator's configured repo set (the same repo set the desk reads). The audit template uses
  generic placeholders (`example-app`, `example-service`, `example-console`) so the shipped doc
  names no repo the reader cannot resolve; the run fills real repos from config.
- Reading is this brief; **applying** any changed setting is a repo-admin act performed by a
  human. This brief ends in a provisioning ask (the list of settings that differ from target),
  not a change.
- The rulesets read is `GET repos/{owner}/{repo}/rulesets` + the per-ruleset detail endpoint.
  A repo on classic protection returns no ruleset naming those settings — that is a real state
  the table records (and the exact case #1020 is about), not a read failure to paper over.

## Ground rules
- NEVER git push / trigger workflows / run mutating kubectl. Leave commits per the task only.
- **Read-only against every live repo** — this brief issues GET calls only; it changes no
  ruleset anywhere. A setting that differs from target is RECORDED as a provisioning ask, never
  applied.
- Stop at `implemented` — you do not set verified/done.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. Write `docs/streams/server-controls/ruleset-audit.md` (planned) with a **target-menu definition**
   section: one row per menu item above, each with its rulesets API field name and the target
   value (or "operator-set, record actual").
2. Add a **current-vs-target table**: one row per repo in the operator's configured set (real
   repos filled at run time; the shipped template uses `example-*` placeholders), one column per
   menu item, each cell either the live value read from the rulesets API or `classic — not
   readable via rulesets (#1020)` where the repo is on classic protection, or `could-not-read
   (no access)` where the executor lacks read access. No cell asserts a value without a backing
   read.
3. Add a **provisioning ask** section: the concrete list of (repo, menu-item, current → target)
   deltas a human/admin must apply to make the menu uniform. This is the brief's terminal output.
4. Record `medici-finance/assay`'s row from the live read (it is the one repo authoring can fully
   dereference): protect-main enforces the approver/last-push/dismiss/force-push/deletion items;
   its required-status-checks are carried by the separate `leak-sweep` ruleset.
5. Add a **recurrence trigger** section to `ruleset-audit.md`: uniformity is an operational
   commitment, not a one-time read (DR-server-controls `accepted` entry 1) — a repo added to the
   operator's configured set after this audit runs defaults to no ruleset, silently reintroducing
   the divergence the audit exists to catch. State the trigger explicitly and event-driven (a repo
   is added to the configured set), not calendar-driven, and name the owner: whoever maintains that
   configured set re-runs this brief's Task steps 1-4 against the added repo (or the whole set)
   before treating the menu as uniform again. This is a re-read of the same brief, never a new one,
   and a stale frozen table is not evidence the menu is still uniform.

## Verify (executable — no prose-only DoD items)

Classes: `check` (runner-executed, network-bound reads), `+dereference` (resolves a claim
against live state rather than counting presence).


## Pre-mortem → detection map

| Failure mode of the work | Caught by |
|---|---|
| A repo row's cell is typed from memory, not read | row 3 — the dereference re-reads live and fails on a value with no backing read |
| The audit hardcodes real repo names into the shipped doc (leak surface / staleness) | Review — the shipped template must carry `example-*` placeholders; the real set is run-time config |
| The doc lists gaps but no actionable deltas, so nobody knows what to change | row 4 — a current→target provisioning ask must be present |
| `medici-finance/assay`'s row drifts from live state over time | row 1 — re-run the live read rather than trust the frozen numbers |
| Uniformity is read once and assumed to hold forever; a repo added later silently reintroduces the divergence the audit exists to catch, with nothing that says who re-checks it | row 5 — the recurrence trigger and its owner must be stated in the shipped doc |

## Evidence
<!-- appended at implementation time: one row per Verify item —
     (command, exit code, output line(s) or hash, date, runner).
     "verified" status requires this section filled by someone who did NOT implement. -->

## Review
Gate: model (from frontmatter). Reviewer records verdict + date in the stream README table.

No `+flow` Verify row: the deliverable is a documentation artifact (a doc under `docs/streams/server-controls/` plus a `changelog/` fragment) with no cross-component runtime path to exercise end to end — the cross-directory span the obligation detects is exactly that doc + fragment pairing, not a shared runtime surface.
