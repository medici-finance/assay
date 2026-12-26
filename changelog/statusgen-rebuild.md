### Added
- Streams can keep typed records of deliveries, check runs and approvals. One gate decides each brief's state from them, and the board, the README tables and the reports are computed. `statusgen migrate records-v1` converts a repository; one that is not converted is still read.
- The checks of a brief become typed fields in its frontmatter, and `statusgen verifyrun` runs them in a sandbox. What could not be read or run is recorded as unknown, never as a pass.

### Changed
- `statusgen` is rebuilt, and the old code is removed. Most commands can still be written as flags. A dropped command says what replaces it and exits 2; among them are `context`, `coverage`, `telemetry`, `flow`, `requirements-rollup`, `export-evidence` and `export-audit-pack`.
- `patterns`, `instance` and `runtime-resource` are now commands of `assay-workflow`, with the same flags.
- `lint` looks for work on unfinished briefs that landed in a registered repository beside this one without being asked; `--sibling-merge` is not needed. It is a notice, and Next up leaves out such a brief while it is todo, and names the change.
- How a word such as `gate: human` or `rollback: none-accepted` is capitalised does not change what it asks for. A `gate` that is neither `model` nor `human` is left to a person, and lint names it.
- `deskread` answers several questions about many issues or pull requests in one request, with the new kinds `issue-record` and `change-record`. `statusgen` reads this way, so its jobs send far fewer requests to the forge.
- `deskdispatch` no longer takes context receipts.
- The jobs that `statusgen init` writes judge a change against its base (`--lint --base`), so a problem that the main branch already has no longer fails every pull request. They need a `.assay-versions` pin of this release or later. `init` leaves `FINDINGS.md` and `INTAKE.md` to the board job, and its example stream is parked.
