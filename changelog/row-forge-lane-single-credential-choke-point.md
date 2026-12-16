### Changed
- `statusgen verifyrun`: one decider, `admittedRowForgeLane`, now gates both the row-read socket and the run credential hand-off for admitted rows, and the row-read broker reads only with the run's read-only credential. `deskread` no longer runs inside an admitted run.
- A Verify row that uses `statusgen rowread` must declare `host:forge-read` in its Env cell. An undeclared row gets no socket, and `rowread` inside it exits could-not-check (6).
- A row served by the forge lane carries a `forge-read:` witness line with the credential class, repository, grant, a digest prefix and the read counts, never the value. A run credential whose grant names `actions` is refused for the lane.
