### Changed
- `deskboard actions` reads each pull request's changed files with the review queue on GitHub, so a
  cold board no longer costs two requests per pull request. A pull request with a renamed or copied
  file, or with more than 100 files, is still read on its own.
- The open pull request queue is read several pages at a time. A pull request that opens or closes
  meanwhile never makes another one disappear from the board.
- `deskboard actions` takes the newest commits of the default branch from the same answer. When the
  forge could not read a check in it, the branch is read on its own as before.
- For a GitHub repository, `deskboard actions` reads what changed since a review from a checkout on
  this machine that has the commits. The limits are the forge's own: past 1,000 commits, or 3,000
  files in one commit, the pull request is still reviewed again, with a checkout or without.
- `fanoutloop plan` and `deskboard dispatch` keep the list of a GitHub repository's pull requests on
  this machine and read only what was updated since the last run. The first run on a machine reads
  the whole list once, which takes longer. The list has the text of every pull request, of private
  repositories too. Only your own user can read it, and it is deleted once it was not used for 7
  days, by the next run of any `deskboard` command, or of `fanoutloop plan` when it reads pull
  requests, whether that run succeeds or not. `fanoutloop plan` still reads
  the label history of each inbox issue on its own, so where all pull requests are among the last
  500 its number of requests is about the same as before.
- `verifyloop plan` reads waiting run records together, and reads source trees without starting a
  Git process for each path.

### Fixed
- `fanoutloop plan` no longer sends one search for each row whose pull request is older than the last
  500, so those rows are no longer left as could-not-check when the search limit is spent (#8377).
