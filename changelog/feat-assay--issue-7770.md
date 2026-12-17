### Fixed
- windows-port/15 Verify row 9 (version 2) now pins the consumers summary the checker prints since #4560, `2 corroborated, 0 disproved, 1 unchecked`. It requires the single UNCHECKED entry to be the untouched `assay-inbox.sh` oracle self-route, and it proves with `git diff --quiet` that the delivery left that oracle unchanged, so all three routing claims are still checked.
