### Fixed

- harness-portability/17 Verify row 11 reads the check runs of the verified source commit instead of
  the moving `main` head, and passes only when every `skillslint` run on it has completed with
  `success`; a missing or unfinished run is `could-not-check` (#4156).
