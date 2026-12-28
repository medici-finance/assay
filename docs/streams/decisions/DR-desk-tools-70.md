---
id: DR-desk-tools-70
date: "2026-12-23"
title: "deskboot binary-pin warning tells an install ahead of the pin from one behind (desk-tools/70): option 1, approve as briefed"
consequence: major
decided-by: "human:ian"
ruling: "https://github.com/medici-finance/assay/issues/9611#issuecomment-7973159606"
alternatives:
  - "Option 2 — approve with changes; option 3 — hold or reject (decision issue #9611). Not chosen: the driver chose option 1."
accepted:
  - "`deskkit.CompareReleaseTags` orders bare `vX.Y.Z` release tags, ignoring one `<artifact>/` prefix, and refuses every other tag instead of ordering it (#9615)."
  - "An install ahead of the pin is told to re-pin the repo and never to install the older release; one behind it keeps the existing line; tags with no order get a neutral line (#9615)."
  - "The step stays a warning and never blocks boot, and the hotfix refusal and the shared hotfix-reader verdicts do not change (#9615)."
---

## State and provenance

**Approval state: approved.** On 2026-12-23 the driver chose option 1, approve as briefed, and named
this record, in a comment on the brief's decision issue:

https://github.com/medici-finance/assay/issues/9611#issuecomment-7973159606

The approval binds `desk-tools/70` at brief version 3. The brief's `ruling:` and `design:` keys were
added in the same commit as this record's `ruling:` link.

**Written after implementation, before merge.** The implementation is in
[#9615](https://github.com/medici-finance/assay/pull/9615), a draft that was written before this
record.

This record does not mint a decision. The options are taken from #9611, and the accepted
behaviour from the brief and #9615. Nothing here adds rationale beyond what those record.

## The decision put to the driver

`docs/streams/desk-tools/brief-70-deskboot-binary-pin-warning-tells-an-install-ahead-of-the-pin-from-one-behind.md`
asked a human to confirm that the order rejects every non-release tag and that the shared
hotfix-reader verdicts do not change. The options were:

1. **Approve as briefed.**
2. **Approve with changes**, stated as a comment on #9611.
3. **Hold or reject**, with the reason as a comment on #9611.

The driver chose option 1.

## What this record does not decide

It does not record a verification result. It does not move the brief's board row. It does not decide desk-tools/71, which builds on the same order.
