### Changed
- `statusgen verifyrun` now prints the bounded, redacted, control-escaped output tail on the console for every row that fails its Expect, not only for rows exiting 2 or higher. A failure seen only inside an admitted lane, where nobody can re-run the row by hand, now names its cause. The tail is still never written into the Evidence row, and a passing row still prints none.

### Fixed
- The `cellctl` test helper that waits for a stopped orphan to exit now treats a zombie as gone, as `cellstop` and `deskkit.ProcessStart` already do. Under a PID 1 that does not reap, a stopped orphan stays a zombie, and `kill(pid, 0)` alone kept reporting it as still running.
