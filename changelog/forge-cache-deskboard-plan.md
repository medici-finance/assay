### Changed
- `deskboard actions` reads each pull request's changed files with the review queue on GitHub, so a
  cold board no longer costs two requests per pull request. A pull request with a renamed or copied
  file, or with more than 100 files, is still read on its own.
- The open pull request queue is read several pages at a time. A pull request that opens or closes
  meanwhile never makes another one disappear from the board.
- `deskboard actions` takes the newest commits of the default branch from the same answer, and reads
  what changed since a review from a checkout on this machine that has both commits.
- `fanoutloop plan` and `deskboard dispatch` keep the list of a GitHub repository's pull requests on
  this machine and read only what was updated since the last run. The first run on a machine reads
  the whole list once, which takes longer.
- `verifyloop plan` reads waiting run records together, and reads source trees without starting a
  Git process for each path.

### Fixed
- `fanoutloop plan` no longer sends one search for each row whose pull request is older than the last
  500, so those rows are no longer left as could-not-check when the search limit is spent (#8377).
