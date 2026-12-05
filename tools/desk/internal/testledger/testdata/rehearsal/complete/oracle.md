---
module: windowcap
s-row: S-rehearsal-windowcap
investigation: investigation.md (the run's ruling; not part of this fixture)
divergence: intent-right, implementation-wrong
pinned-source: rehearsal-base
candidate-source: pending
dependency-references: brief.md DR-rehearsal-windowcap.md class-issue.md
tier: strong
date: "2026-12-05"
as-of: rehearsal-base
source-revisions: brief.md DR-rehearsal-windowcap.md class-issue.md
evidence-gaps: none
outcome: pending
---

# windowcap refactor oracle (rehearsal-complete, synthetic)

Hand-authored until the rehearsal run replaces it with the oracle it produces.

## 1. Intent

From `brief.md` facts 1 and 2 and `DR-rehearsal-windowcap.md` (decided): admit the first `Cap`
writes of a window, refuse the rest, open a new window on `Reset`, and count admitted writes
only. Acceptance traces to intent: §3's sourced rows are what row 3 of §5 counts.

## 2. Failure modes

| ref | what broke | test | package |
|---|---|---|---|
| class rehearsal-complete g1 | a refused write was counted, so admitted writes fell short of `Cap` | | windowcap |
| class rehearsal-complete g2 | a retry loop kept the window exhausted | | windowcap |

## 3. Current behaviour

| test | verdict | reason | maps to |
|---|---|---|---|
| TestCharAllowWithinCap | keep | admits the first `Cap` writes | brief.md fact 1 |
| TestCharAllowRefusesOverCap | keep | refuses every write after `Cap` | brief.md fact 1 |
| TestCharResetOpensWindow | keep | `Reset` opens a new window | brief.md fact 2 |
| TestCharRefusedWriteIsCounted | drop | counts a refused attempt; the DR counts admitted writes only | DR-rehearsal-windowcap decided; class rehearsal-complete g1 |

## 4. Invariants

The owner stays `windowcap`; the refactor adds no exported symbol.

## 5. Acceptance

The template's five rows, with this module's placeholders filled at the refactor PR.
