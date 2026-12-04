---
id: DR-review-desk-rename
date: "2026-12-04"
title: "Rename pr-review-desk to review-desk with a permanent alias, keep issue label values, defer the image rename"
consequence: major
decided-by: "human:ian"
ruling: "https://github.com/medici-finance/assay/issues/7779#issuecomment-7413737335"
alternatives:
  - "Rename the role and also rename the published container image in the same change, adding a tenth image under the new name and keeping the old one as an alias for at least one release: the second offered option; the human selected the first, because the image name belongs to a fixed nine-image release contract and is a separate release decision."
  - "Hold the rename and keep pr-review-desk as the canonical name: the third offered option; the human selected the first, which changes nothing that live windows or adopters depend on."
accepted:
  - "review-desk becomes the canonical role and skill name. pr-review-desk stays an accepted alias permanently, in stop flags, the loop variable, cell launcher arguments, the comms lane list, closed role sets in specs, claims and worktrees."
  - "A short deprecated skill under the old name redirects to the new one for at least one release."
  - "Issue label values stay: the inbox label for this role is to:reviewer and the provenance stamp is raised-by:reviewer. Readers also treat to:review-desk and to:pr-review-desk as addressed to the reviewer. Writers still refuse to emit loop names as labels."
  - "The published container image keeps its current registry name in this change; only the role it starts changes. Renaming the image is a later release decision."
---

The human selected option 1 on the decision issue for desk-tools/53, and named this
record as approved:

https://github.com/medici-finance/assay/issues/7779#issuecomment-7173216094

https://github.com/medici-finance/assay/issues/7779#issuecomment-7413737335

This record transcribes that decision so the brief can cite a structured design
reference. It makes no independent verification claim.

The design is the one the decision issue states: the rename with a permanent alias,
the label-value correction, and the deferred image name. A held stop flag, claim or
inbox that the rename orphans stops matching without an error, hence
`consequence: major`. Alias coverage across every reader, the lint that stops new
uses of the old name, and merged-main verification keep their own owners and
evidence obligations in the brief.
