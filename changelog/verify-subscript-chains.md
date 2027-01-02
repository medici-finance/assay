### Fixed
- `statusgen` now reads the command from a Verify table cell without backticks when it contains chained subscripts, such as `d['a']['b']` or `x[0][1]`. Before, it treated them as link markup and found no command.
