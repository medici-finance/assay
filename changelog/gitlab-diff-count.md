### Fixed

- On GitLab, a diff is reported as unreadable when GitLab's list of changed files is shorter than its own count, as it can be on a very large change. `deskboard diff` and the worker packet could show such a diff as if it were whole.
