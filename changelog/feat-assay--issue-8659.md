### Fixed
- The `tools/release` test suite fits the 4-minute budget `TestReleaseGoCache` runs it under again (476s down to 89s at the same load). The image fixtures now run their fake `docker` program in process instead of starting an interpreter for each of the ~144 calls a publish makes, and a new parity test holds that in-process seam to the real process call for call.
