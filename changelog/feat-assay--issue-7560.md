### Fixed

- `deskdecision` now prints the whole reply for a decision issue, including the exact
  `Ruling-Subject:` line with the brief's version and, where the issue carries a typed card, its
  digest. The reply names the brief by its board id (`stream/NN`) in every cell. A brief with no
  explicit `version:` gets an issue that says why no ruling can be recorded yet. The ruling gate
  is unchanged.
