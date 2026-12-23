### Fixed

- `cellctl` cache: the recorded report no longer outgrows the 64 KiB its readers accept. Each list in `report.json` keeps its first 8 entries and `omitted` counts the rest; `tmp_sweep` adds `held_count` and `held_bytes`. The output a command prints still lists everything. (#9577)
- `TestCacheMaintenanceRealWidth` writes its 225,000 files outside `GOTMPDIR`, so a killed run leaves nothing in a shared cell cache's `tmp/`. (#9577)
