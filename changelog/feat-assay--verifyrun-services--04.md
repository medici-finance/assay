### Added
- An acceptance transition can now change a delivered row's Env cell alone. The v2 approval names it as `rows=<id>:Env`, and an Env link may add the `Env` column to a table that has none, leaving unnamed rows empty. v1 and legacy approvals refuse any Env change, and an Env change cannot share a link with another column.

### Changed
- A legacy or v1 approval whose amendment changes a Command and also drifts an Env cell used to be admitted with the drift ignored. It now refuses.
- An Env change the approval does not name now refuses with "human approval omits a changed Env: row N".
