### Fixed
- A merged change that delivered an issue by editing briefs counts as its delivery again when its
  changelog fragment is named for the issue, such as `changelog/assay--issue-8834.md`. The fragment was
  taken for the file that puts the issue on the board, so `fanoutloop`, `deskboard` and `deskdispatch`
  could offer a finished issue to a worker once more.
