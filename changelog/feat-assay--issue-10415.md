### Added

- `cellctl check` now shows a `FAULT` row when the last applied scratch sweep ended over its budget, or the disk holding the scratch root is below the free-space floor, and `deskboard` prints a `CELL-FAULT:` line for the same conditions inside a desk session. Nothing is deleted.
