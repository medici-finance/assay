### Fixed
- `statusgen verifyrun` now refuses, with exit 2 and before any row runs, a command line with anything left over after the brief path. Before, a flag written after the path (`verifyrun <brief> --dry-run`, `verifyrun <brief> --rows 2`) was silently ignored, so the whole Verify table ran and its witness was written to the brief. Put flags before the path.
