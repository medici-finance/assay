### Added
- statusgen: `--write-and-record` and `--record` add a line to `docs/streams/.dora-timing.jsonl` for each pull request that was merged into `main` and has none yet, in a repository that keeps this file. They look back 14 days, or to the newest line if that is older, at most 45 days. What can't be read is named and gets no line. Times to restore are not recorded.
- `deskread`: `change` also gives when a change was opened (`createdAt`), and the commits of `change-commits` and `commit` when they were made (`authoredAt`).
