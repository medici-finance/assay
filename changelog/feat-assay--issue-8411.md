### Fixed
- `skillslint`'s retired-name lint no longer goes red after a release clears `changelog/`. An unused allowlist entry under `changelog/` is expected, because each release aggregation empties that directory, and is not reported as stale. Every other allowlist entry that covers no match is still reported.
