### Added
- Streams can keep typed records of deliveries, check runs and approvals. One gate decides each brief's state from them, and the board, the README tables and the reports are computed. `statusgen migrate records-v1` converts a repository; one that is not converted is still read.
- The checks of a brief become typed fields in its frontmatter, and `statusgen verifyrun` runs them in a sandbox. What could not be read or run is recorded as unknown, never as a pass.

### Changed
- `statusgen` is rebuilt, and the old code is removed. Most commands can still be written as flags. A dropped command says what replaces it and exits 2; among them are `context`, `coverage`, `telemetry`, `flow`, `requirements-rollup`, `export-evidence` and `export-audit-pack`.
- `patterns`, `instance` and `runtime-resource` are now commands of `assay-workflow`, with the same flags.
- `deskdispatch` no longer takes context receipts.
