### Fixed
- `statusgen verifyrun` reads an Expect of ``output is `N` or more`` as a floor on the output count, the same as ``≥ `N` ``. Before, it read it as the exact line `N` and failed every row whose count was above the floor. The `deskrebaseline` probe mirrors the change. Exact ``output is `N` `` clauses are read as before.
