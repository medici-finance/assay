### Fixed
- The release changelog aggregation suite (`tools/changelog/aggregate_test.sh`) now runs in the pull-request build, and a guard fails when a test script is added under `tools/changelog/` that neither a listed Go test names in its own body nor `reconcile_test.sh` invokes on a line of its own. A commented-out or merely mentioned call does not count.
