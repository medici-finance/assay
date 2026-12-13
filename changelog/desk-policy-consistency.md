### Changed
- Scrubbed cells and native verifiers now require OS process isolation. On macOS, scrubbed Codex role windows also require nested sandbox support. Native verification runs offline with a minimal environment.
- Scrubbed roles cannot create child worktrees or delete branches. Worker-desk dispatches that need a separate worktree require a different cell kind.
- The write guard checks desk output paths and reserves the installed hooks configuration for operators.
- The scanner checks SOPS metadata field by field. It refuses opaque AWS KMS and Google Cloud KMS data keys and changes to existing encrypted files. Only complete documents and complete new-file hunks qualify for the SOPS exemption.
