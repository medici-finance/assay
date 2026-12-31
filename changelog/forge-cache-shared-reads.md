### Added
- Every desk command that resolves a GitHub repository now reads through one shared layer on the
  host. It asks GitHub conditionally, keeps answers on disk under the user's own state directory,
  and joins identical reads: ten `deskboard actions` started together cost what one costs. Only
  read-only commands (`deskboard`, `deskread`, `issueboard`, `deskmonitor`, `deskinbox` except
  `merge`, and the `plan` verbs of the loops) take an answer another process fetched, and only one
  fetched after they started. Commands that write ask GitHub every time.
- A rate limit or an outage met by one process is passed on to those waiting for the same answer,
  so they no longer retry one by one.
- The performance record's `cacheLookup`, `cacheHit`, `cacheMiss`, `cacheRefresh` and `wait*`
  counters are measured; an answer that needed no request is not counted as a forge call.
- `deskread` performance rows name the read kind, and a run that could not read says why with a
  fixed word (`reason:no-role`, `reason:credential-refused`, `reason:not-found`, …).

### Changed
- Label history is read from GitHub's issue events instead of the timeline: the same events in a
  smaller answer that does not change when only something else did.
- `deskboard`'s private cache is gone; the shared layer keeps its directory.
