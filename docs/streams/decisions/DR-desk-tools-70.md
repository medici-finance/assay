---
id: DR-desk-tools-70
date: "2026-12-22"
title: "deskboot binary-pin warning tells an install ahead of the pin from one behind (desk-tools/70): option 1, approve as briefed, is the proposed design; no driver ruling is recorded, so this record is placeholder-unratified"
consequence: major
decided-by: "human:<name>"
alternatives:
  - "Option 2 — approve with changes; option 3 — hold or reject (decision issue #9611). Not ruled out: no driver ruling chooses between the options."
accepted:
  - "Proposed, not ruled. `deskkit.CompareReleaseTags` orders bare `vX.Y.Z` release tags, ignoring one `<artifact>/` prefix, and refuses every other tag instead of ordering it (#9615)."
  - "Proposed, not ruled. An install ahead of the pin is told to re-pin the repo and never to install the older release; one behind it keeps the existing line; tags with no order get a neutral line (#9615)."
  - "Proposed, not ruled. The step stays a warning and never blocks boot, and the hotfix refusal and the shared hotfix-reader verdicts do not change (#9615)."
---

## State and provenance

**Approval state: placeholder-unratified. This is not an approved design record.** No recorded
driver ruling exists for desk-tools/70. Its decision issue,
[issue #9611](https://github.com/medici-finance/assay/issues/9611), is open and carries no
driver comment choosing an option.

The `decided-by` stamp above is the public placeholder and names nobody
(`spec/registers-v1.md` §7.5). This record carries no `ruling:` link, because there is no driver
comment to link. A local `statusgen --corroborate` run is expected to report it
`placeholder-unratified` until the driver posts an unedited comment on #9611, from the driver's
own account, naming `desk-tools/70` and `DR-desk-tools-70` with the chosen option. The `ruling:`
key is added by a later push, only after that comment exists.

The brief's `design:` key is deliberately absent. The design-gate lint
(`spec/lifecycle-v1.md` §4.4) checks only that a cited record exists, never that it is approved,
so citing this record now would release the hold before the record is ratified. The `design:` key
is added in the same push that adds this record's `ruling:` link.

**Written after implementation, before merge.** The implementation is in
[#9615](https://github.com/medici-finance/assay/pull/9615), an open draft that was written before
this record. The lint on that pull request stays red until the driver rules.

This record does not mint a decision. The options are taken from #9611, and the proposed
behaviour from the brief and #9615. Nothing here adds rationale beyond what those record.

## The decision put to the driver

`docs/streams/desk-tools/brief-70-deskboot-binary-pin-warning-tells-an-install-ahead-of-the-pin-from-one-behind.md`
asks a human to confirm that the order rejects every non-release tag and that the shared
hotfix-reader verdicts do not change. The options are:

1. **Approve as briefed.**
2. **Approve with changes**, stated as a comment on #9611.
3. **Hold or reject**, with the reason as a comment on #9611.

Default if no answer: none. The brief blocks until answered.

## What this record does not decide

It does not choose an option. It does not record a verification result. It does not move the
brief's board row. It does not decide desk-tools/71, which builds on the same order.
