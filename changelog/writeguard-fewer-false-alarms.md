### Changed
- `writeguard` no longer refuses many of a desk session's searches, notes, small written-out programs and role-token `gh` commands only because they say "token", "auth" or "status", or because `env` or `now` stands beside a `gh` filter. It clears such a call only when it can read all of it and has checked the files, checkouts, mints and token files it depends on; anything else is refused as before. `docs/write-policy.md` lists the shapes and what they cannot show.

### Fixed
- Every `writeguard` block now leaves one audit row and a performance row marked `refused` under its rule's name. Blocks used to be recorded as `ok`.
- A `writeguard` block does not hide the audit row that says the kill switch was cleared.
