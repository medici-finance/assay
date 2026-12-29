### Fixed
- The board no longer shows a brief whose last run failed as could-not-check. Where nothing says what blocks it, the brief is under implementer rework and the next act names the failed checks; `deskboard throughput` no longer calls the verify depth a lower bound because of it, and `verifyloop plan` holds it for the implementer in the same way. (#9947)
- A run in which a check failed counts as failed everywhere, also when the run calls itself held or a pass. A sign-off from before stands, and the board shows the run beside it.

### Changed
- `could-not-check` on the board now means that a brief's page or records cannot be read, and the next act names the file. Such a brief was shown before as if it had never run.
