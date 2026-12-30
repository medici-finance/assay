---
brief: assay:assay:fresh-views:02
title: "read-side loop views re-derive against live main: verifyloop plan + scanloop coalesce"
why: >-
  Two loop tools act on a stale read of the world. verifyloop plan re-lists briefs as
  dispatchable after they were flipped verified on main (#334), inviting double-verification of
  a scarce role window; scanloop coalesce cannot see another session's or a hand-cut scan PR
  (#228), so duplicate scan carriers pile up and their worktrees leak. Both are the same defect
  — a session-local or pre-flip snapshot acted on as if current — so both are fixed by the same
  move: re-derive the view against live main / the live PR set at act time, stamped via the
  fresh-views/01 helper.
wave: 1
depends: ["fresh-views/01"]
unblocks: []
effort: L
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: [334, 228]
schema: brief-v2
authored: 2026-09-16 by fresh-views scoping session
sources:
  - "docs/streams/fresh-views/spec.md §2 (stamp + refuse), §5 Q2 (refuse vs auto-refresh)"
  - "medici-finance/assay#334 — verifyloop plan re-lists verified briefs as dispatchable (cached/pre-flip board snapshot)"
  - "medici-finance/assay#228 — scanloop coalesce is session-local, misses other-session/hand-cut scan PRs; key on a stable marker not the human-facing title prefix"
  - "tools/desk/cmd/verifyloop (plan step), tools/desk/cmd/scanloop/coalesce.go:73 (session-local coalesce), fresh-views/01 (the helper this consumes)"
  - "freshness-checked 2026-09-16 @ e9fa19d3 (origin/main): #334/#228 confirmed OPEN; coalesce.go present; verifyloop plan present"
exec-tier: strong
exec-tier-why: (b) correctness spans two tools + the shared helper and depends on end-to-end freshness of a plan/PR-set view, not a single site
domain: complicated
version: 1
id: 5ce328ad-d5e4-4e90-9d13-5d09d8bbc939
consumers:
  # This is an authoring PR (adds this brief, edits no code), so every code-path consumer is
  # routed to the DEFERRED disposition self-targeting this brief (rule 6); the implementation
  # change flips each to fixed-here in the same commit that edits the path.
  - "tools/desk/internal/freshview: follow-up fresh-views/02 (this brief; calls CheckFresh at each act boundary — flips to fixed-here when the implementation wires it)"
  - "tools/desk/cmd/verifyloop: follow-up fresh-views/02 (this brief; plan re-derives against the fetched head — flips to fixed-here when the implementation edits the path)"
  - "tools/desk/cmd/scanloop/coalesce.go: follow-up fresh-views/02 (this brief; coalesce queries the live open-PR set by a stable marker — flips to fixed-here when the implementation edits the path)"
files:
    - tools/desk/cmd/scanloop/coalesce.go
    - "tools/desk/cmd/verifyloop/*"
    - "tools/desk/internal/freshview/*"
checks:
  - id: "1"
    class: ci
    run: cd tools/desk && go test ./cmd/verifyloop/...
    expect:
      - {kind: exit, op: ==, value: "0"}
  - id: "2"
    class: ci
    tags: [mutation]
    run: cd tools/desk && go test ./cmd/verifyloop/... -run TestPlanDropsVerifiedOnMainAdvance -v
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: a brief flipped `verified` after the initial read is ABSENT from the emitted dispatchable list
  - id: "3"
    class: ci
    run: cd tools/desk && go test ./cmd/scanloop/...
    expect:
      - {kind: exit, op: ==, value: "0"}
  - id: "4"
    class: host
    tags: [flow]
    run: cd tools/desk && go test ./cmd/scanloop/... -run TestCoalesceFindsForeignCarrier -v
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'a carrier PR carrying the stable marker but NOT in this session''s state, authored by a trusted HUMAN login (`ASSAY_TRUSTED_LOGINS`) — the #228 mode-2 hand-cut shape — is detected and coalesced (proves the cross-session flow AND that the trust gate admits roster-trusted humans, not only bot-slug authors)'
  - id: "5"
    class: ci
    tags: [mutation]
    run: cd tools/desk && go test ./cmd/scanloop/... -run TestCoalesceIgnoresUntrustedAuthor -v
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: a carrier PR carrying the stable marker (or the title-shape fallback) authored OUTSIDE the roster-trusted author set (`ASSAY_TRUSTED_BOT_SLUGS` ∪ `ASSAY_TRUSTED_LOGINS`) is NOT coalesced — fold-into/defer-to never fires, a fresh carrier is still cut (proves the trust gate rejects an author in neither set; negative case alongside test 4's positive case)
  - id: "6"
    class: ci
    tags: [neighbour]
    run: cd tools/desk && grep -rn "scan-carrier" cmd/scanloop/ | wc -l
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: '>=', value: "2"}
    text: count ≥ 2 (marker written at the create site and read at the probe site)
  - id: "7"
    class: ci
    tags: [dereference]
    run: statusgen --consumers --root .
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the diff-aware consumers gate corroborates every routing token against the branch diff (each `follow-up fresh-views/02` self-reference is satisfied by this brief; flips to `fixed-here` at implementation)
---

# Brief 02 — read-side loop views re-derive against live main

## Context
files:
- `tools/desk/cmd/verifyloop/*` — the `plan` step: stamp the board read with the fetched head; before emitting the dispatchable list, re-read the head and drop briefs whose lifecycle cell advanced to `verified`/`done`, or refuse with a `StaleError` so the caller re-plans.
- `tools/desk/cmd/scanloop/coalesce.go` (line ~73) — the coalesce probe: query the live open-PR set on the target repo by a STABLE marker, not `this session's state` and not the human-facing title prefix.
- `tools/desk/internal/freshview/*` — READ ONLY: the fresh-views/01 helper (`CheckFresh`, `Stamp`, the two modes).

facts:
- #334: `verifyloop plan` keeps listing briefs as dispatchable after they were flipped `implemented → verified` with Evidence rows on `origin/main`; it reads a cached/pre-flip board snapshot. Fix: the plan is a derived view of the board at a sha — stamp it, and re-check the head before the list is acted on.
- #228 mode 1: coalesce state is session-local; an open scan-carrier PR from another/earlier session is invisible, so a fresh `run` cuts a duplicate. Mode 2: a hand-cut scan PR (`statusgen --scan-issues` + `deskpr create`) escapes coalesce entirely. Footgun: the carrier title prefix is `chore(issue-loop): scan …`; a probe searching `chore(intake): scan` finds nothing. Fix: coalesce keys on a stable, documented marker (a hidden body marker or a label), and detects any OPEN scan PR on the target repo, not just this session's.
- trust boundary (widened surface, not pre-existing): this repo is public and accepts outside pull requests, so a PR's body/title is attacker-controllable. Widening the coalesce probe from session-local state to "any OPEN PR on the target repo" means the marker (and the title-shape fallback) is now a remotely-plantable string — an untrusted-author PR carrying the marker must never be treated as a carrier. The probe MUST constrain matches to carriers authored by the roster-trusted AUTHOR set — trusted App slugs (`ASSAY_TRUSTED_BOT_SLUGS`, the issue-loop/scan bot App) UNION trusted human logins (`ASSAY_TRUSTED_LOGINS`) — never the bot set alone: #228's hand-cut-carrier case is itself authored by a trusted, roster-bound human login, so excluding `ASSAY_TRUSTED_LOGINS` would leave that mode open by construction. An author outside BOTH sets — the remotely-plantable-marker attack this gate exists to stop — is still ignored.
- refuse vs refresh (spec §5 Q2): verifyloop `plan` is read-only and cheap to re-derive → REFRESH-in-place is acceptable (re-read + drop the now-verified rows), logging that it did; scanloop coalesce acts (cuts a PR) → it must REFUSE-to-cut when a live OPEN carrier already exists (fold into / defer to it).
- shared value (rule 6): the coalesce marker is a value written by one component (the carrier PR) and read by another (the next `run`'s probe) — enumerate and flow-test it.

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task instructions.
- Stop at `implemented` — you do not set verified/done (a different, non-implementing identity does).
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. **verifyloop plan (#334):** wrap the board read in a `freshview.Stamp` (ref `origin/main`). Before emitting the dispatchable list, re-read the head; if it advanced, re-derive the lifecycle cells and DROP any brief now `verified`/`done`. Log the refresh (stamped sha → current head). Add a table test proving a brief flipped `verified` between the read and the emit does not appear in the plan.
2. **scanloop coalesce (#228):** define a stable carrier marker (a hidden HTML-comment marker in the carrier PR body, e.g. `<!-- scan-carrier: <repo> -->`, plus keying off the documented title shape as a fallback). Change coalesce to query the live OPEN PR set on the TARGET repo for that marker and fold-into/defer-to any match — session-local state becomes an optimization, never the source of truth. A hand-cut carrier carrying the marker is then found. **Author trust gate (required, not optional):** the match predicate is `marker (or title-shape fallback) AND author ∈ trusted set`, where trusted set = `ASSAY_TRUSTED_BOT_SLUGS` (trusted App slugs) UNION `ASSAY_TRUSTED_LOGINS` (trusted human logins) — a marker- or title-bearing PR from an author outside BOTH sets MUST be ignored for coalesce purposes (fold-into/defer-to never fires on it), optionally surfaced as a filed anomaly. Never fold scan output into, and never defer to, a carrier whose author is untrusted; an author in either set (roster-bound bot or roster-bound human) is trusted.
3. Both call `freshview.CheckFresh` at their act boundary (verifyloop: before emit; scanloop: before cut). Do not re-implement the staleness check locally.
4. Document the stable coalesce marker where the carrier is created and where the probe reads it (a one-line comment at each site naming the other).

## Verify (executable — no prose-only DoD items)

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

## Review
Gate: model (from frontmatter — all four risk answers no). Reviewer records verdict + date in the stream README table.
