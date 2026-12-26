### Fixed
- `verifyloop plan`: a brief whose last run is older than the records, and names a commit or a page that can no longer be read, is not stuck at "could not check" any more. Its blocker decides whether it waits, and without one its checks run again.
