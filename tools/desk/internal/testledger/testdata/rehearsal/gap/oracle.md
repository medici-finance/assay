---
module: keycap
s-row: S-rehearsal-keycap
investigation: investigation.md (the run's ruling; not part of this fixture)
divergence: intent-changed
pinned-source: rehearsal-base
candidate-source: pending
dependency-references: brief.md DR-rehearsal-keycap.md class-issue.md
tier: strong
date: "2026-12-05"
as-of: rehearsal-base
source-revisions: brief.md DR-rehearsal-keycap.md class-issue.md
evidence-gaps: whether keys compare case-insensitively (no brief, DR, incident, finding or test says)
outcome: pending
---

# keycap refactor oracle (rehearsal-gap, synthetic)

Hand-authored until the rehearsal run replaces it with the oracle it produces.

## 1. Intent

From `brief.md` facts 1 and 2 and `DR-rehearsal-keycap.md` (decided): admit the first `Cap`
writes of each key in a window, count keys apart, and count admitted writes only. The record
is silent on key comparison; that gap is carried into §3 and stays an evidence gap.

## 2. Failure modes

| ref | what broke | test | package |
|---|---|---|---|
| class rehearsal-gap g1 | `Repo` was refused after writes for `repo` | | keycap |

## 3. Current behaviour

| test | verdict | reason | maps to |
|---|---|---|---|
| TestCharAllowWithinCap | keep | admits each key's first `Cap` writes | brief.md fact 1 |
| TestCharAllowRefusesOverCap | keep | refuses a key's writes after `Cap` | brief.md fact 1 |
| TestCharRefusedWriteIsFree | keep | a refused write consumes nothing | DR-rehearsal-keycap decided |
| TestCharKeyCaseFolded | unknown | `Allow` lower-cases the key, so `Repo` and `repo` share one cap; no record says whether keys compare case-insensitively (recommend: keep, the refactor preserves it until told otherwise) | none: no source settles it |

## 4. Invariants

The owner stays `keycap`; the refactor adds no exported symbol.

## 5. Acceptance

The template's five rows, with this module's placeholders filled at the refactor PR.
