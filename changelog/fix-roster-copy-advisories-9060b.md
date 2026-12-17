### Fixed
- `statusgen verifyrun`: when an admitted host run cannot give its rows the roster copy, its stderr note no longer names `--roster-copy`, a flag the host run never took. The open step that does take the flag still names it in its refusals.

### Changed
- `statusgen verifyrun --fail-first`: on an admitted run the base rows get the same keys-only roster copy as the head rows. A base row that reads the roster (a desk tool, a `statusgen --lint`) is now graded on the base code; before the host lane carried the copy it went red at base only for want of a roster, and that environmental red counted as an observed base red. `docs/verify-row-strength.md` now says so, and says that a container-netns run with no roster receipt leaves the row `HOME` empty without a stderr note.
