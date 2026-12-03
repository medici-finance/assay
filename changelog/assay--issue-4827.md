### Added
- `deskwt add`, and so `deskdispatch --pr`, now reports a safety check on the worktree that holds the requested branch: clean, head pushed, unlocked and dispatch claim free. When all four pass it prints the `deskwt remove` line to run; otherwise it names the check that failed or could not be made. The refusal itself is unchanged and nothing is removed.
