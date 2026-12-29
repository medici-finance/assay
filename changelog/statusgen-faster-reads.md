### Changed
- `statusgen` reads a repository's history and pages once and works on every core. In a repository of the size of assay, `statusgen queue` takes about 3 seconds instead of 9 on four cores.
