### Fixed
- Tests now hold `statusgen --lint` to the current base branch when it judges a
  pull request (#9756): a delivered check that main changed after the branch was
  cut is not reported as the pull request's edit, an undeclared edit of its own
  still is, and a merge ref whose parents are not in the clone is refused.
