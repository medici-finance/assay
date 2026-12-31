### Fixed
- `deskwt` no longer loses an unpushed commit when a worktree's `.git` file or folder is missing. If the commit is on no branch, tag or remote, `deskwt` gives it a ref under `refs/assay/saved-worktrees/` before git drops the worktree's registration, and `prune` prints how to list, take up and delete such commits.
- `deskwt` no longer leaves a half-deleted worktree behind when a folder in it is read-only or belongs to another user. The removal now finishes, or the worktree stays whole and registered.
- `deskwt prune --reap-dead-sessions` and `--reclaim-stale-locks` no longer treat a session as dead because the roster of the current HOME has no entry for it. Such a worktree is kept as could-not-check. Pass `--lock-ttl` to judge its lock by age instead.
