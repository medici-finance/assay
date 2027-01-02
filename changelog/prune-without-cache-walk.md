### Changed
- `deskwt prune` no longer waits for the measurement of a cell's Go cache at the end of a sweep. A
  cache whose last measurement is only old is measured while the sweep goes through the worktrees.
  One that may be near its budget or short of free space is still measured after them, and waited
  for. No live sweep relies on a measurement older than five minutes.
- `deskwt prune --dry-run` does not measure such a cache again. It prints how long ago it was
  measured, and its size then.
- Measuring a managed Go cache, in `deskwt prune`, `cellctl cache`, launches and `deskdispatch`,
  asks the system for about a sixth as much and reads up to eight folders at a time. What it checks
  and refuses is the same.

### Fixed
- Two sweeps at once no longer report a cache as could-not-check because one of them was writing
  its report when the other looked for it.
