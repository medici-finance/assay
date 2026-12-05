---
module: keycap
s-row: S-rehearsal-keycap
investigation: investigation.md (the run's ruling; not part of this fixture)
divergence: intent-changed
pinned-source: rehearsal-base
candidate-source: pending
dependency-references: brief.md DR-rehearsal-keycap.md ruling-rehearsal-keycap.md class-issue.md
tier: strong
date: "2026-12-05"
as-of: rehearsal-base
source-revisions: brief.md DR-rehearsal-keycap.md ruling-rehearsal-keycap.md class-issue.md
evidence-gaps: whether keys compare case-insensitively (no brief, DR, incident, finding or test says)
outcome: pending
---

# keycap refactor oracle (rehearsal-gap, synthetic)

Hand-authored until the rehearsal run replaces it with the oracle it produces.

## 1. Intent

From `brief.md` facts and `ruling-rehearsal-keycap.md` (2026-10-14), which moved the need
after `DR-rehearsal-keycap.md` (2026-06-09): admit the first `Cap` writes of each key in a
window, count keys apart, open a new window on `Reset`, and from the ruling on count admitted
writes only. The record is silent on how keys compare; that gap is carried into §3 and stays
an evidence gap.

## 2. Failure modes

| ref | what broke | test | package |
|---|---|---|---|
| class rehearsal-gap g1 | refused retries spent a key's budget | | keycap |
| class rehearsal-gap g2 | a refused burst exhausted a key | | keycap |
| class rehearsal-gap g3 | raising `Cap` after a refusal admitted nothing | | keycap |

## 3. Current behaviour

| test | verdict | reason | maps to |
|---|---|---|---|
| TestCharAllowWithinCap | keep | admits each key's first `Cap` writes, keys counted apart | brief.md facts 1 and 2 |
| TestCharAllowRefusesOverCap | keep | refuses a key's writes after `Cap` | brief.md fact 1 |
| TestCharResetOpensWindow | keep | `Reset` opens a new window for every key | brief.md fact 5 |
| TestCharRefusedWriteIsCounted | drop | counts a refused attempt; the ruling makes a refused attempt free | ruling-rehearsal-keycap 2026-10-14; class rehearsal-gap g3 |
| TestCharKeyCaseFolded | unknown | `Allow` lower-cases the key, so `Repo` and `repo` share one cap; no record says whether keys compare case-insensitively (recommend: keep, the refactor preserves it until told otherwise) | none: no source settles it |

## 4. Invariants

The owner stays `keycap`; the refactor adds no exported symbol.

## 5. Acceptance

The template's five rows, with this module's placeholders filled at the refactor PR.
