### Fixed
- Delivered Verify rows that read the review skill now read it at `plugins/assay/skills/review-desk/` instead of the retired `plugins/assay/skills/pr-review-desk/` path, which is now a short redirect stub. Only the Command cells change. Four rows also now return a non-zero exit when the count they check is wrong.
