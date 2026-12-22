### Fixed
- Delivered Verify rows in six briefs that read the review skill now read it at `plugins/assay/skills/review-desk/` instead of the retired `plugins/assay/skills/pr-review-desk/` path, which is now a short redirect stub. Only the Command cells and the brief versions change. One row also now returns a non-zero exit when the count it checks is wrong.
