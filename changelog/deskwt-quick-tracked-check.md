### Changed
- `deskwt prune` checks a worktree for changed tracked files much faster, which was most of the
  time of a sweep over hundreds of worktrees. It compares only the folders in which something may
  be staged, lists each folder with a tracked file once, and reads a file only when its size and
  times do not settle whether it changed. The check for files that are kept nowhere else no longer
  goes through the same files again: it asks git only about what stands beside the tracked ones,
  and not at all where there is nothing. The last check before a worktree is deleted still takes
  everything anew. Which worktrees are kept, and why, is unchanged. The checks that ask about
  tracked files only in `cellctl`, `deskpr` and `deskevidence` get the same answers the same way.
- `deskwt prune` opens each pack file of the repository once per sweep and keeps one copy of its
  index in memory, not one for each worktree.
