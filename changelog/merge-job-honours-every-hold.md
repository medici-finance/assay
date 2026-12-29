### Changed
- The merge job for evidence and version pull requests also holds one whose issue, brief or stream a standing
  order holds, one that may be about such a thing, and one that names an issue or a brief in a way that can't
  be read while an order holds one. It says why, and a person can still merge it. The rules are those of
  `deskinbox merge`. This takes effect when the staged workflow is activated.
- `deskdispatch --pr` is stopped by an order on the issue or the brief that the pull request is linked to or
  names, not only by one on its number.
