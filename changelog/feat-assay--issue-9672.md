### Fixed

- `deskd` no longer drops escalations from a repository's stored list when only part of that list changed: an unchanged label or page now keeps its issues. A poll that could not hand back the whole set is read again on the next one instead of being reported clean from "not modified".
