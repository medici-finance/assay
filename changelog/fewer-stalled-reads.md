### Changed
- `deskboard stalled` asks GitHub for the head commits, comments and distances to main of many pull
  requests together, and only for those that need them. It no longer reads the file list of each
  head commit, which took up to 30 requests for a head that merges main. On a stand-in board like
  this repository's, with 104 open pull requests, one run went from 415 requests to 25, with the
  same output. Other forges are read as before.

### Fixed
- `deskboard stalled` no longer lists a pull request as `unassessable` because a shared answer about
  its comments failed or lacked it. It reads that pull request by itself first.
- When GitHub tells `deskboard stalled` to wait (a secondary limit), the run sends nothing more, for no
  repository; the pull requests that were not read say so. An hourly limit that is used up for GraphQL
  queries alone leaves the REST reads to go on.
- A head commit's push date is read with one request in `deskboard actions` too, where it is needed.
