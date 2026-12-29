### Changed
- The board and `statusgen lint` read the milestones that a brief waits for from their records (`docs/streams/<stream>/milestones/`, `spec/milestone-v1.md`), here and in the neighbouring repositories that are checked out next to this one. Milestones that wait for themselves, also across repositories, are a problem in the lint, and the board holds the briefs that wait for them. What can't be read is unknown and holds too. A `milestones:` list in a stream's README no longer counts, and still no milestone counts as reached.
### Fixed
- `statusgen lint`: a brief that depends on one with the same number in another repository isn't reported as waiting for itself.
- `statusgen --check` names the first page that is out of date, always the same one.
