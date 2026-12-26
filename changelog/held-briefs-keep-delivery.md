### Fixed
- `statusgen` keeps the work that landed on a brief the board job holds when the job's newest report only names that brief: the pull request and the merge come from the newest earlier report that lists it, so the brief stays under "Already landed but still open" and is not offered again. `lint` says so when it cannot tell what delivered a held brief, or cannot read a line about one.
- `reconcile --json` gives the pull request and the merge of each held brief.
