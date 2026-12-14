### Fixed
- `deskpathguard` compares the whole Verify section at the base and head commits when brief edits lack section context, so an edit to only a Shell or Env cell still goes to review. Unreadable comparisons go to review, and each compared brief prints its outcome. A hunk in another file no longer supplies the brief's header.
