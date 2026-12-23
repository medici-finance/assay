### Changed
- `gitcore` and `statusgen` share one rule for the part of a `scheme://` origin address before its path, applied before any part is removed.
- The protected stage compares the origin address git resolves, with every configuration scope and url rewrite applied, as well as the recorded one.
