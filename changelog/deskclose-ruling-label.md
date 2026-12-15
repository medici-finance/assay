### Fixed
- `deskclose triage --disposition human-decided` now accepts a ruling whose first line is `Ruling: <offered id>.` followed by prose. Every other check on the human-decision gate is unchanged, and a conditional anywhere in such a ruling still refuses.
