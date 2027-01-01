### Fixed
- A scrubbed cell no longer takes `CELL_PATH`, `DESK_TOOLS_BIN`, `CELL_ROOTS`,
  `CELL_DB_DSN` or `CELL_DB_PASSFILE` from the shell that runs `cellctl`. An
  exported value used to reach the composed `PATH`, `DESK_ROOTS` and database
  pointer. If you export `DESK_TOOLS_BIN` or `CELL_PATH` for a scrubbed cell, set
  it in that cell's `cell.env` or in `defaults.env`; set the other three in
  `cell.env`. Other cell kinds are unchanged.
