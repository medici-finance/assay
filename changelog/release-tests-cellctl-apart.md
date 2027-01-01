### Fixed
- The release no longer runs all tests of the desk tools on one machine. Since the one-command upgrade, the tests of `cellctl` take two to three times as long and slowed all others beside them, so the release ran into its time limit twice. Four machines share the packages now, and each package has 30 minutes.

### Changed
- CI splits the tests of the desk tools into five parts in place of three, by newly measured times.
