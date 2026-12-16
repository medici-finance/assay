### Fixed

- The `cellctl` command-line parity test no longer depends on the runner's free disk. Its `cache-enabled` fixture pins the cache free-space floor and budget, as the cache package's own tests do, and a guard test fails if any golden case turns the managed cache on without that pin. Test-only change; `cache clean` still defers when a real cache filesystem is short of space.
