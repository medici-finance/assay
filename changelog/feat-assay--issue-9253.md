### Fixed
- `deskboard throughput` prints a table after at most `--deadline` (default 2m, `0` for none) spent reading, and names what it could not read, where a slow read used to leave a time-limited caller with no table. It also stops reading default-branch health and policy drift, which it never printed.
