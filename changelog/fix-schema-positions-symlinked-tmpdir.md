### Fixed
- muhar: `TestSchemaPositionsMatchClassic` now starts its go command through `startIn`, so it passes on linux under a symlinked `TMPDIR` (the go command no longer names the fixture by its physical path and misses the overlay). Every command the muhar tests start now gets its working directory the same way, and a guard test fails on any other `.Dir` assignment in the package.
