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
  the whole list, which takes longer, one request for every 50 pull requests, and so does the
  first run 12 hours after that. The list has the text of every pull request, of private
  repositories too. Only your own user can read it. It is kept with the lists of `deskread`, in
  `kept-lists` of the desk state directory, and by the same rules: for one caller and one
  repository by its id, looking back 20 minutes for updates that GitHub serves late, never used
  when the file is damaged, and deleted when GitHub refuses access to the repository or after 7
  days without use, by the next run of a command that reads a repository or of any `deskboard`
  command. When the list does not agree with GitHub's counts twice in one run, the command says on
  stderr that it leaves the list alone for 24 hours, and reads the last 500 pull requests and
  searches as before. `fanoutloop plan` still reads the label history of each inbox issue on its
  own, so where all pull requests are among the last 500 its number of requests is about the same
  as before.
- `verifyloop plan` reads waiting run records together, and reads source trees without starting a
  Git process for each path.

### Fixed
- `fanoutloop plan` no longer sends one search for each row whose pull request is older than the last
  500, so those rows are no longer left as could-not-check when the search limit is spent (#8377).
