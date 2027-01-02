### Fixed
- Check 9 of `verifyrun-services/02` can pass again. It replays the lint of the delivered branch, and it looked for a summary line that the rebuilt `statusgen` no longer prints. It now looks for `LINT: PASS`, which `statusgen` prints only when the change brings no new problem.
