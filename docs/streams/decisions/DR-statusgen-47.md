---
id: DR-statusgen-47
date: "2026-12-23"
title: "Hold the start of a gated brief whose design record or ruling is missing (statusgen/47): option C, check at both hand-out and merge; the driver's ruling does not name this record, so it is placeholder-unratified"
consequence: major
decided-by: "human:<name>"
alternatives:
  - "Option A — check at the pull request only. Not chosen: work would still be built before its design is approved."
  - "Option B — check at hand-out only. Not chosen: work started by hand, outside the dispatcher, would not be caught."
  - "Option D — change nothing. Not chosen: work would keep being built ahead of its design, and one delivery path would stay unchecked."
accepted:
  - "Proposed, not approved. Next-up and dispatch hold a risk-gated brief authored after the section 4.4 cutover when its design record is absent, missing, or not approved by a ruling that names the record."
  - "Proposed, not approved. Next-up also holds a `gate: human` brief whose decision issue is filed and has no recorded ruling; dispatch keeps its existing ruling check unchanged."
  - "Proposed, not approved. The pull-request lint judges every delivery path the reconcile credits, not only the `Brief:` trailer."
  - "Proposed, not approved. An unreadable register or ruling is could-not-check: the brief is shown with the reason and is not handed out. Briefs authored on or before the cutover are never held by this change, and no back-fill duty is added."
---

## State and provenance

**Approval state: placeholder-unratified. This is not an approved design record.** The driver chose
option C for `statusgen/47` on 2026-12-23, at brief version 1:

https://github.com/medici-finance/assay/issues/9613#issuecomment-7978608608

That comment names the brief and not this record. A `ruling:` link approves a design record only
when the comment names the record's id (`spec/registers-v1.md` §7.5, condition 5), so this record
carries no `ruling:` link, and the `decided-by` stamp above is the public placeholder and names
nobody. The record is approved once the driver posts an unedited comment on
[issue #9613](https://github.com/medici-finance/assay/issues/9613) that names `statusgen/47` and
`DR-statusgen-47`.

The brief's `design:` key is deliberately absent. The design-gate lint (`spec/lifecycle-v1.md` §4.4)
checks that a cited record exists, not that it is approved, so citing this record now would release
the hold early. The key is added in the same push that adds this record's `ruling:` link.

**Written before implementation.** No code for `statusgen/47` exists yet.

This record does not mint a decision. The options and the proposed behaviour are taken from the
brief. Nothing here adds rationale beyond what the brief records.

## The decision put to the driver

`docs/streams/statusgen/brief-47-hold-the-start-refuse-to-begin-a-gated-brief-whose-design-record-or-ruling-is-missing.md`
asks where a gated brief's start is held:

1. **A.** Check at the pull request only.
2. **B.** Check at hand-out only.
3. **C.** Both. The driver chose this option.
4. **D.** Change nothing.

## What this record does not decide

It does not record a verification result. It does not move the brief's board row. It does not
approve a design record for any other brief.
