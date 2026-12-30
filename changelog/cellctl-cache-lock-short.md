### Fixed

- `cellctl cache` no longer holds the cell's cache lock while it looks through
  and removes leftover build and test directories under the managed `GOTMPDIR`.
  With gigabytes of leftovers it held the lock for minutes, even for `status`,
  and every launch in that time was refused as busy. It now walks and removes
  without the lock and takes it only to decide, and one pass spends at most 30
  seconds on them; the report says when some were not reached.
- `cellctl cache <cell> wipe` with no live consumer also empties the managed
  `GOTMPDIR`, which nothing did before for leftovers younger than the trim age.
