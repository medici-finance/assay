### Changed
- `deskclaim`, `deskpr`, `deskboard` and `deskevidence` start faster inside a
  checkout. The brief check at start-up keeps the answer "declares no reader
  requirement" by content, in the user's cache directory, and parses only briefs
  whose frontmatter changed. Refusals are unchanged and always come from a full read.
- `deskwt prune` no longer diffs the whole mainline history and every unmerged
  branch on each sweep. It keeps each commit's patch-id in the user's cache
  directory, for a week at most and only while git's settings, the gitattributes and
  .gitmodules stay the same, diffs only new commits, and deletes proven branches in one ref
  transaction. A branch is still deleted only on a proof made in that run, and a missing
  object is still reported as could-not-check. Nothing is kept where the attributes cannot
  be followed: while `attr.tree` or `GIT_ATTR_SOURCE` names a tree, with
  `core.attributesFile` as `~user/file`, or with another repository nested in the checkout.
  A landed branch can stay for up to a week after a change to the program behind a
  `textconv` setting, or to a `.gitattributes` inside a submodule or a worktree under
  `.claude/worktrees/`.
- `deskevidence` reads each board file the target branch changed once per run,
  not once before judging, once before writing, and again for every entry of a
  batch. Files the verifier home already holds are taken from there after their
  hash is checked against the forge's listing. Which commit the branch stands at
  is still asked in the write window, and again after an entry that is left out before
  any has joined the batch.
- `deskwt add` writes a new worktree's commit identity as one file instead of six
  `git config` runs, and leaves the shared checkout's config alone once
  `extensions.worktreeConfig` is set there. That setting is now read from the
  repository's own config, the only place git honours it.
