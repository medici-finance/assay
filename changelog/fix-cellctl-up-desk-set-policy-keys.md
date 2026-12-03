### Fixed
- `cellctl up --set` and `cellctl desk --set` under a model policy refuse only a run that would persist `--model`, `--harness` or `--provider`. A `--set` with only `--kind`, `--cockpit`, `--cadence` or `--tick-budget` now persists those keys instead of being refused as ambiguous (#8173).
