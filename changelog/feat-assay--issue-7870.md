### Added
- `statusgen --lint` now refuses a pull request that edits a delivered brief's Verify table without a declared acceptance transition: a brief-v2 `version:` bump by one plus the `<!-- acceptance-transition: <brief path> -->` marker in the pull request body. A byte-identical return to the delivered table passes; an unreadable event or history fails closed.
