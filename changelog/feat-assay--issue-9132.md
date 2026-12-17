### Fixed
- The cellctl parity and scrubbed-cell shell harnesses no longer inherit a setgid bit from the host's `/tmp`. On a runner whose `/tmp` is a group-owned volume, the shell oracle kept the bit and the Go binary cleared it, so the parity matrix reported 14 false divergences. Every 0700 mode check still compares the full mode.
- The desk test shard weights now use current CI timings. The three slowest packages now run on three different legs, where before they could share one and push each other toward `go test`'s 10-minute per-package deadline.
