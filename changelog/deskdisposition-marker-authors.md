### Fixed
- `deskdisposition read` and `set` now use the latest visible marker from a roster-matched account. The preflight for `set` requires the same session-role App access as `read`. Writes still use the caller’s GitHub CLI identity.
