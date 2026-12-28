### Fixed
- `statusgen verifyrun` sees that a check reads a repository beside this one also when the command writes it as the default of a variable (`${X:-../name}`), sets or loops over a variable for it, or hands it to a shell. Such a check is held until its `repos:` names the repository. Before, it ran without the repository and counted as failed.
- The runner downloads Go modules at `mvdan.cc`, `cel.dev` and `gomodules.xyz`. Before, checks that need one could not run.

### Added
- The lint rule `check-neighbour-new`: a check that a change adds, or closes a brief on, names every repository beside this one that its command reads.
