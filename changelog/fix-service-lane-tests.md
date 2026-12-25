### Fixed
- The two `statusgen` tests that start a real PostgreSQL server for a tagged Verify row now pass where they run. Their command held a bare pipe, which ended the table cell, and compared a boolean with `f` where PostgreSQL returns `false`. They were skipped wherever PostgreSQL is not installed.
