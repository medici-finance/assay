### Fixed

- The `deskdispatch` tests now name their fixture repository's forge themselves. Before, they took it from the checkout's `origin` remote, so they failed on a verifier host that has no `origin`. The test binary now stops git discovery at the package directory, so a test that leans on the enclosing checkout fails on every host.
- `deskdispatch` test helpers that capture stdout or stderr now restore the stream when the captured call stops early. A failed test can no longer leave a pipe in place that breaks a later test with `write |1: broken pipe`.
- `pr-monitor.sh` classified mode no longer exits with `unbound variable` under bash 3.2 (stock macOS) when the producer offers no feedback output.
- `TestBeaconStoreConcurrentProcessesPreserveFields` checks whether the temp file system can show a reader a missing file during a plain rename-over. Only where it can, a missing beacon is logged as could-not-check instead of failing. Truncated JSON, any other read error, and a missing file on a file system where the rename-over check passes still fail.
