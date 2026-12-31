### Fixed
- `deskwt prune`, `deskwt remove` and `deskwt role-clean` no longer delete a worktree that still holds a file kept nowhere else. Any untracked file keeps the worktree, and so does any git-ignored file (a `.env`, a log) unless everything ignored is output that is built again, such as `node_modules`. The files are named, in a dry run too. A worktree that was removed before can now be kept: save what you need and delete the named files.

### Changed
- `deskwt prune` now also removes a merged worktree that sits exactly at main's tip and holds nothing but output that is built again, such as `node_modules`. Before, any ignored file kept such a worktree until main moved on.
- `deskwt prune`, `deskwt remove` and `deskwt role-clean` keep a worktree whose own `config.worktree` sets something that git could run a program for, such as a filter, and name the setting.
