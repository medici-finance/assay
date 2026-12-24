### Fixed
- `statusgen --lint` no longer blames a pull request for a delivered brief's
  Verify edit that landed on the base branch after the pull request was opened
  (#9756). The check now compares with the base branch as it is in the checkout:
  the first parent of the forge's merge commit, or the merge-base with
  `refs/remotes/origin/<base branch>`. An undeclared edit the pull request makes
  itself is still refused, also after it merged the base branch. The lint job must
  have that remote-tracking ref and full history (`fetch-depth: 0` gives both);
  without them the check fails closed.
