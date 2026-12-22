### Fixed
- The `statusgen` service-lane test fixture no longer reads a zombie process as alive. Under a PID 1 that does not reap orphans, such as `statusgen verifyrun` in the verifier container, its fake servers stayed zombies and the teardown tests timed out with no confirmed teardown. Both fixture probes now treat a zombie as dead, as the witness script and the lane itself already do.
