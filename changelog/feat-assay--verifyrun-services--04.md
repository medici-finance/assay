### Added
- An acceptance transition can now change a delivered row's Env cell alone. The v2 approval names it as `rows=<id>:Env`, and an Env link may add the `Env` column to a table that has none, leaving unnamed rows empty. v1 and legacy approvals refuse any Env change, and an Env change cannot share a link with another column.
