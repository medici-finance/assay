### Fixed
- The verify-gate close commit now signs off as `human:<name>`, the neutral name the roster maps the closer's login to, instead of writing the closer's account login into `main`'s history. A closer with no mapping gets `human sign-off`, with no name.

### Added
- `statusgen human-name --login <login>` prints the roster's neutral name for a login, read through the same reader as every other `human:<name>` stamp (exit 0 mapped, 1 unmapped, 6 could-not-check). Workflows resolve names with it instead of parsing `ASSAY_HUMAN_LOGIN_MAP` in shell, and a test refuses any workflow that parses the map itself.
