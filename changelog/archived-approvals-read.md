### Fixed
- `statusgen --lint --forge`, `--decision-gate` and `--corroborate` read the approvals of an archived brief that a change touches. They reported before that its comments were not read, although the approval was there. An archived brief that a change leaves alone is still not asked about.
