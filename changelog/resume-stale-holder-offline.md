### Fixed
- The `deskdispatch` test for a resume that meets a stale holder worktree no longer reads the real forge. Its claim listing now comes from a local fixture repository, so the `deskdispatch` package tests pass with the network off. No tool behaviour changes.
