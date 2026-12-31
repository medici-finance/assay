### Changed
- `deskboard actions` reads each pull request's changed files with the review queue on GitHub, so a
  cold board no longer costs two requests per pull request. A pull request with a renamed or copied
  file, or with more than 100 files, is still read on its own.
- The open pull request queue is read several pages at a time. A pull request that opens or closes
  meanwhile never makes another one disappear from the board.
- `deskboard actions` takes the newest commits of the default branch from the same answer, and reads
  what changed since a review from a checkout on this machine that has both commits.
