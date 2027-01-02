### Changed
- `deskwt prune` checks a worktree for changed tracked files much faster, which was most of the
  time of a sweep over hundreds of worktrees. It compares only the folders in which something is
  staged, looks at each tracked file once, lists each folder with a tracked file once, and reads a
  file only when its size and times do not settle whether it changed. The check for files that are
  kept nowhere else no longer goes through the same files again: it asks git only about what stands
  beside the tracked ones. Before a worktree is deleted everything is checked anew, and a third
  time after a `before_remove` hook. A dry run and a live run hold the same worktrees for the same
  reasons, but for one case that the README of the desk tools names.
- What keeps a worktree is as before, with these differences; no file is lost by any of them. An
  untracked folder that holds no file no longer keeps a worktree when its name is unusual, such as
  `con` or one with a line break: that was a worktree that could not be checked. One with a
  folder that cannot be listed is still kept, but the reason can read differently: a changed file
  is named first, and an untracked folder is reported by the check for files that are kept nowhere
  else. A clean worktree, or the registration of one that is gone, is now kept when its index
  has a wrong checksum: git does not look at that checksum, and the index may be damaged.
- The checks that ask about tracked files only in `cellctl`, `deskpr` and `deskevidence` get the same
  answers the same way.
- `deskwt prune` opens each pack file of the repository once per sweep and keeps one copy of its
  index in memory, not one for each worktree.
- `gitcore.Repo.StagedPaths()` lists what is staged by comparing the entries of the index with
  HEAD. git status can miss it, as the next entry says.

### Fixed
- A file that another program staged can no longer be deleted unseen. GitPython stages a file and
  leaves git's notes in the index, by which git tells whether anything is staged, as they were. So
  `git status` calls the worktree clean. The removal of a finished review checkout rested on
  git's word alone, and so did the last check before each delete in `deskwt prune`, `remove` and
  `role-clean`, the removal of a scan worktree in `scanloop`, and the choice which locks
  `deskwt prune --reclaim-stale-locks` may clear of worktrees that are gone. They now also compare the entries
  themselves, and keep such a worktree or its registration.
