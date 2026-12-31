### Fixed

- **Each dispatched run has its own scratch folder.** `deskdispatch` makes one folder per claim
  inside the session's `TMPDIR` and names it in the prompt. `deskpr`, `deskreply` and `deskfile`,
  run from a dispatched worktree, refuse a body or decision file outside it, so one run can no
  longer post a file another run wrote.
