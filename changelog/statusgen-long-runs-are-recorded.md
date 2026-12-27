### Fixed
- `statusgen verifyrun` records a run that takes longer than 10 minutes. What a command writes is now judged by the time at which it writes, and no longer by the time at which it read the board. An event that is dated more than 10 minutes ahead is refused as before.
