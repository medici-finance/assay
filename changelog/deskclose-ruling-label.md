### Fixed
- `deskclose triage --disposition human-decided` now accepts a ruling whose first line is `Ruling: <offered id>.` followed by prose. Every other check on the human-decision gate is unchanged, and such a ruling still refuses if it carries one of the listed conditional words (`if`, `once`, `when`, `until`, `after`, `as long as`, `contingent` and the others in the decision spec).
