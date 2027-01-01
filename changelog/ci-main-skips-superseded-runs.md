### Changed
- After several merges in a row, the newest commit of `main` no longer waits for a `ci` run of every merge before it. A run on `main` that has started is finished; of those that wait, only the newest is kept and the others are cancelled. A commit in the middle then has no result of its own, and the newest one covers its change.
