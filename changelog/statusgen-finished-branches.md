### Changed
- statusgen: the branch of a merged or closed pull request no longer keeps its brief off the queue, unless a pull request from it is still open, something was pushed after that, it was merged into another branch than `main`, or the merge is not in this history. A pull request that was closed unmerged counts for this only when an account of the roster opened it. When this can't be read the branch still counts, and the board names the brief and the reason.
- `deskgit heads` also gives the commit that each branch points to.
- `deskread changes` also gives the commit that a merge made.
