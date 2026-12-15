---
id: DR-milestone-support-12
date: "2026-12-15"
title: "Approve the bounded milestone history and export design"
consequence: major
decided-by: "human:ian"
ruling: "https://github.com/medici-finance/assay/issues/8346#issuecomment-7751068468"
alternatives:
  - "Option 1b: main's regen CI appends membership to a new log. Not chosen: it adds a stateful store and a second single writer, which the brief excludes."
  - "Request corrections: hold implementation for a revised fact-id derivation, a line-level instead of whole-import refusal, or a separate export schema instead of v2. The driver accepted the design as written."
  - "Hold: leave /12 at todo pending further evidence. The driver authorized the implementation draft PR."
accepted:
  - "Implement the bounded design in https://github.com/medici-finance/assay/issues/8346#issuecomment-7721786474: membership is read from the first-parent git history of milestone records, with no new store or writer."
  - "Q1: membership is timed by the first-parent commit time on the protected default branch, at commit precision."
  - "Q2: number-spelling variants (padding, suffix case) stay binding-only; no normalization heuristic."
  - "Exports with no milestone data stay byte-identical brief-flow-export/v1; exports with milestone data are brief-flow-export/v2 and declare their required reader semantics."
---

The unedited ruling by the configured human driver says:

> milestone-support/12: Option 1 — accept the bounded implementation as designed (issuecomment-7721786474). Q1: yes, first-parent commit time on the protected default branch, commit precision. Q2: yes, number-spelling variants stay binding-only. This authorizes the implementation draft PR only; review, verification, merge, status and release stay gated.
> Record: DR-milestone-support-12
> Ruling-Subject: assay:assay:milestone-support:b-12@1 card=none

The ruling's creation and update timestamps are both `2026-12-15T21:53:15Z`.
This transcription uses the implementing worker's pickup observation of the
ruling and the reviewed design. It creates no new approval.

Consequences: `statusgen/milestonehistory.go` owns the identity projection,
the membership record kind, historical counts and the v2 export. Historian
rows resolve to the brief's frontmatter uuid through a reviewed binding or an
alias span. A reference with neither is refused and counted, never given a
minted identity. Fact ids are derived from the compatibility alias the
historian already writes, so no existing fact id changes. Membership and
acceptance pointers are new append-only observations; an accepted receipt is
never re-derived, extended or invalidated by later scope.

The history code is pure and grants nothing: no claim, dispatch,
verification, status move, acceptance or capability advertisement. Register
gates are unchanged, and no reader capability is advertised. This record
supplies no independent verification or lifecycle completion.
