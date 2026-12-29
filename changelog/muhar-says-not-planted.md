### Changed
- `muhar` ends with the new exit code `3` when its harness was healthy but a mutation was not caught, or could not be planted or built. Until now it ended with `0`, so a caller that looked only at the exit code took such a run for clean. The full report is on stdout as before, and then once more on stderr, so that a script which captures stdout and stops at the exit code still shows it. `0` now means that every mutation of the run was caught; `1`, `2` and `130` keep their meaning. `actions/muhar` reads `3` as it read `0`: same result, same counts, and its inputs `fail-on-not-caught` and `fail-on-could-not-mutate` work as before. Upgrade note: a script that runs `muhar` under `set -e` and accepts open mutations has to accept `3`. The action builds `muhar` at its own commit, so the two always fit.

### Added
- A test on every pull request checks that each Go mutation of every list still compiles, not only that its text is found. One that doesn't compile tests nothing.
