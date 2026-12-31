### Added
- Every desk command that resolves a GitHub repository now reads through one shared layer on the
  host. It asks GitHub conditionally, keeps answers on disk under the user's own state directory,
  and joins identical reads. In a test with a copy of 148 open changes, ten `deskboard actions`
  started together sent 405 requests, 367 of them charged; one sent 372, also 367 of them charged.
  Over ten repositories ten sent 440 where one sends about 408, and about as many when the token was
  replaced while they ran. Runs that start at different times share less.
- Only read-only commands (`deskboard`, `deskread`, `issueboard`, `deskmonitor`, `deskinbox` except
  `merge`, and the `plan` verbs of the loops) take an answer another process fetched, and only one
  fetched after they started. Commands that write ask GitHub every time.
- **What `deskboard` promised before changes:** a result it shows, an approval or a green check
  included, may be one that another command's read confirmed, if that read began after `deskboard`
  itself did. Before, only its own request could confirm it. Reads keep their order: an answer from
  before the end of one the command already holds, of the same change or of the repository's list, is
  never taken.
- **Private answers on disk:** every command that reads GitHub now keeps answers for up to 7 unused
  days, as `deskboard` did, readable by the user alone.
- A rate limit or an outage met by one process is passed on to those already waiting for the same
  answer, so they no longer retry one by one. Every other read still asks GitHub.
- The performance record's `cacheLookup`, `cacheHit`, `cacheMiss`, `cacheRefresh` and `wait*`
  counters are measured; an answer that needed no request is not counted as a forge call.
- `deskread` performance rows name the read kind, and a run that could not read says why with a
  fixed word (`reason:no-role`, `reason:credential-refused`, `reason:not-found`, …).

### Changed
- Label history is read from GitHub's issue events instead of the timeline: the same events in a
  smaller answer that does not change when only something else did.
- `deskboard`'s private cache is gone; the shared layer keeps its directory.
