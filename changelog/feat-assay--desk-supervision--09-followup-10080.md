### Fixed
- The staged copies of `ci.yml` and `evidence-automerge.yml` in `tools/ci-load/activation/` are gone. The staged `ci.yml` would have kept the required check `build-test` from reporting on a pull request that changes only documentation.
- `tools/ci-load/pathsemantics.py` now fails when a staged workflow puts a required check behind a filter on pull requests, and when it cannot read how the file is written.
