### Fixed
- The provisioning mutation script refuses a primary checkout again, including one with a separate Git directory, and any Git layout it cannot verify, before writing a fault. A linked worktree on a branch or detached (the post-merge verifier home) is still accepted, and the pinned source, path-scoped cleanliness, explicit fixture and exact byte restore checks are unchanged.
