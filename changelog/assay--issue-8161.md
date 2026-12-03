### Added
- `statusgen/test-sharded.sh` runs statusgen's test suite with the root package split into separate `go test` processes over a checked disjoint split of its top-level tests, so each process keeps the default 10-minute package timeout with room to spare. The CI change that adopts it is staged in `ci/staged-patches/statusgen-test-shards.patch` for a maintainer to apply.
