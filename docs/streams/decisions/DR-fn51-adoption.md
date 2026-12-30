---
id: DR-fn51-adoption
date: "2026-12-15"
title: "Restrict prospective acceptance to the delivered read-through coordinator"
consequence: major
decided-by: "human:<name>"
ruling: "https://github.com/medici-finance/assay/issues/9050#issuecomment-7742447448"
alternatives:
  - "Hold this delivery and establish a new baseline before a distinct implementation. This leaves the existing coordinator without a way to qualify and would force downstream consumers to decide on a successor."
accepted:
  - "Only the reviewed coordinator delivery is eligible. Recompute the twelve obligations from immutable history and retain their original author-added classification."
  - "Require separate human rulings for the exact definition, existing row 10 amendment and new control. Only fresh independent results after approval can count."
  - "A confirmed absence in the readable parent tree proves the declarations were missing. It cannot prove that the routing audit would have caught a defect. An ancestry refusal or failed lookup earns no credit."
---

## Basis

The [implementation decision](https://github.com/medici-finance/assay/issues/8340#issuecomment-7737385693)
limits the mechanism to the [reviewed design](../../proposals/forge-neutral-51-acceptance/README.md).
[Implementation brief](../statusgen/brief-51-prospective-acceptance-for-the-read-through-coordinator.md).
The three prospective acceptance rulings remain separate.

## Change of 2026-12-26

[A later decision](https://github.com/medici-finance/assay/issues/9050#issuecomment-8081554770) changes one point. The sign-off card of forge-neutral/51 asks
about the adoption rulings, in place of a check by the program, and the brief is finished only
with the answer there. The conditions themselves stay.
