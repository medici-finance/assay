### Added
- statusgen: `--write-and-record` and `--record` add a line to `docs/streams/.dora-timing.jsonl` for each pull request that was merged into `main` in the last 45 days and has none yet, in a repository that keeps this file. What can't be read is named and gets no line.
- `deskread`: `change` also gives when a change was opened (`createdAt`), and the commits of `change-commits` and `commit` when they were made (`authoredAt`).
