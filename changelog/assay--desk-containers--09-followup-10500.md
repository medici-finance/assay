### Fixed
- A scrubbed cell no longer takes `CELL_HARNESS` from the shell that runs
  `cellctl`. When its `cell.env` had no `CELL_HARNESS` line, an exported value
  chose the harness, and with it a directory on the composed `PATH` and the
  config home. `cellctl new` writes that line, so only a cell without it changes:
  it now uses `defaults.env`, or `claude`. To choose another harness, set
  `CELL_HARNESS` in `cell.env` or pass `--harness`. `cellctl set` judges which
  model pins are read by the same harness. Other cell kinds are unchanged.
