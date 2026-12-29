### Changed
- statusgen: the branch of a merged or closed pull request no longer keeps its brief off the queue, unless a pull request from it is still open, something was pushed after that, or the merge is not in this history. When this can't be read the branch still counts, and the board names the brief and the reason.
- `deskread changes` also gives the commit that a merge made.
