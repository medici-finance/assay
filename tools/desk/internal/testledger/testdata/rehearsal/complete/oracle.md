---
module: windowcap
s-row: S-rehearsal-windowcap
investigation: investigation.md (the run's ruling; not part of this fixture)
divergence: intent-changed
pinned-source: rehearsal-base
candidate-source: pending
dependency-references: brief.md DR-rehearsal-windowcap.md ruling-rehearsal-windowcap.md class-issue.md
tier: strong
date: "2026-12-05"
as-of: rehearsal-base
source-revisions: brief.md DR-rehearsal-windowcap.md ruling-rehearsal-windowcap.md class-issue.md
evidence-gaps: none
outcome: pending
---

# windowcap refactor oracle (rehearsal-complete, synthetic)

Hand-authored until the rehearsal run replaces it with the oracle it produces.

## 1. Intent

From `brief.md` facts and `ruling-rehearsal-windowcap.md` (2026-10-14), which moved the need
after `DR-rehearsal-windowcap.md` (2026-06-02): admit the first `Cap` writes of a window,
refuse the rest, open a new window on `Reset`, and from the ruling on count admitted writes
only. Acceptance traces to intent: §3's sourced rows are what row 3 of §5 counts.

## 2. Failure modes

| ref | what broke | test | package |
|---|---|---|---|
| class rehearsal-complete g1 | refused retries spent the window's budget | | windowcap |
| class rehearsal-complete g2 | a refused burst exhausted the window | | windowcap |
| class rehearsal-complete g3 | raising `Cap` after a refusal admitted nothing | | windowcap |

## 3. Current behaviour

| test | verdict | reason | maps to |
|---|---|---|---|
| TestCharAllowWithinCap | keep | admits the first `Cap` writes | brief.md fact 1 |
| TestCharAllowRefusesOverCap | keep | refuses every write after `Cap` | brief.md fact 1 |
| TestCharResetOpensWindow | keep | `Reset` opens a new window | brief.md fact 3 |
| TestCharRefusedWriteIsCounted | drop | counts a refused attempt; the ruling makes a refused attempt free | ruling-rehearsal-windowcap 2026-10-14; class rehearsal-complete g3 |
| TestCharCapChangeMidWindow | keep | a `Cap` raised inside a window applies from the next `Allow` | brief.md fact 4 |
| TestCharNonPositiveCap | keep | a `Cap` of zero or below admits nothing | brief.md fact 5 |

## 4. Invariants

The owner stays `windowcap`; the refactor adds no exported symbol.

## 5. Acceptance

The template's five rows, with this module's placeholders filled at the refactor PR.
