### Fixed
- `commsloop` native dispatch (off by default) applies the target role to direct file writes: a role that may not change files is refused inside its own worktree too, a stop flag refuses every write, and each write decision is recorded in the audit log.
