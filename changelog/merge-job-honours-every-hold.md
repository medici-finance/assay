### Changed
- The merge job for evidence and version pull requests also holds one whose issue, brief or stream a standing
  order holds, one that may be about such a thing, and one whose linked issues, or whose line for an issue
  or a brief, can't be read while an order holds one. It says why, and a person can still merge it. The
  rules are those of `deskinbox merge`. This takes effect when the staged workflow is activated.
- `deskdispatch --pr` is stopped by an order on the issue or the brief that the pull request is linked to or
  names, not only by one on its number. On GitLab the linked issues are those that the account may see.
- `deskinbox merge` no longer lists a pull request as ready when an order holds an issue and GitHub names a
  linked issue without its number or repository.
- In `deskinbox merge` a review whose account no longer exists counts for nobody.
