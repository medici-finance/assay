### Fixed
- `statusgen --gate-telemetry` and `--flow` no longer read a gate fire with no `blockedDefect` verdict as "blocked nothing". Both views count such fires as `unknown`, keep the measured `blocked` count, and report the catch rate as could-not-check (exit 3) for that class. Fully measured windows are reported as before.
