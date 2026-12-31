### Changed
- `deskclaim`, `deskpr`, `deskboard` and `deskevidence` start faster inside a
  checkout. The brief check at start-up keeps the answer "declares no reader
  requirement" by content, in the user's cache directory, and parses only briefs
  whose frontmatter changed. Refusals are unchanged and always come from a full read.
- `deskwt prune` no longer diffs the whole mainline history and every unmerged
  branch on each sweep. It keeps each commit's patch-id in the user's cache
  directory, diffs only new commits, and deletes proven branches in one ref
  transaction. A branch is still deleted only on a proof made in that run.
- `deskevidence` reads each board file the target branch changed once per run,
  not once before judging, once before writing, and again for every entry of a
  batch. Files the verifier home already holds are taken from there after their
  hash is checked against the forge's listing. Which commit the branch stands at
  is still asked in the write window.
