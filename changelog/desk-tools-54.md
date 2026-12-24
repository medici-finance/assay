### Added
- `plugins/assay/scripts/claim-sweep.sh` answers "is this claim still anywhere?" the same way for everyone: it finds a phrase in tracked files, and in a saved PR body, however it was wrapped, indented, commented or quoted. It exits 0 for no match, 1 for a match and 2 for could-not-check, and prints a `rerun:` line that another person can paste.

### Changed
- A review verdict that says a claim is gone from the tree must now paste the `claim-sweep.sh` command and its result, run from a hash-checked copy that the PR cannot edit. Without them the verdict is could-not-check. Workers run the same sweep before they reply that a false claim is fixed.
