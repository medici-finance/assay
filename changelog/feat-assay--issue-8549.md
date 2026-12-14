### Fixed
- `deskevidence` asks the forge for a branch's changes by head branch name, so the merged-or-closed branch check reaches an answer however long the repository's change history is. Before, a change older than the 500-change recent window was not seen, the landing went ahead, and the run printed a could-not-check line. A branch read that cannot be finished now refuses the landing.
