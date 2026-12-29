---
id: DR-fn51-controls
date: "2026-12-18"
title: "Require independent fault comparisons for the delivered read-through coordinator"
consequence: major
decided-by: "human:<name>"
ruling: "https://github.com/medici-finance/assay/issues/9188#issuecomment-7851134914"
alternatives:
  - "Keep the existing hold and qualify a new delivery against tests written in advance. That would leave the existing coordinator unqualified and require a separate decision for its callers."
accepted:
  - "Only the coordinator delivered in #5408 is eligible. Preserve the historical Evidence and author-added classifications. Rows 1–9, 11 and 12 remain historically unproven."
  - "Require all eighteen clean and faulted comparisons from the reviewed proposal, the original first-parent control for row 10 and twelve passes at the admitted head."
  - "Every reader must require all four adoption rulings and two complete independent runs by different models, including at least one strong model."
---

## Basis

The [coordinator](https://github.com/medici-finance/assay/pull/5408) and its
tests arrived together. The package is absent at the first parent. That absence
cannot show which defects a test detects. [The controls](../../proposals/forge-neutral-51-acceptance/independent-controls.md)
measure that separately on the delivered code. A missing test, a broken build
or an unrelated failure cannot supply the required signal.

[Statusgen/53](../statusgen/brief-53-require-independent-controls-for-the-read-through-coordinator.md)
defines the successor for delivery `8d7308e4f8db3c042f29898113694f7a79264511`
and parent `2f2fa9f4bfc475463212e2d8ca2e754432b508c6`.
The [scope decision](https://github.com/medici-finance/assay/issues/9188#issuecomment-7847345690)
leaves the [original design](DR-fn51-adoption.md) in place for the existing
reader. This record grants no adoption ruling, verification credit or release.

## Change of 2026-12-26

[A later decision](https://github.com/medici-finance/assay/issues/9188#issuecomment-8081562284) changes one point. The sign-off card of forge-neutral/51 asks
about the four adoption rulings and the two complete runs, in place of a check by every reader,
and the brief is finished only with the answer there. The conditions themselves stay.
