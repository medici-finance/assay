### Fixed

- desk-tools/53 Verify rows 5, 8 and 13 can now fail on the tree before the rename and pass after it merged. Row 5 first checks that the bash oracle folds the retired role name, so the parent reads red rather than could-not-run. Row 8 also requires the retired-name gate's `PASS` line, so a gate that no longer runs fails the row. Row 13 pins the delivery merge and its first parent in place of a checkout of the pull request head. The brief moves from version 1 to 2, and the amended rows need a human acceptance-transition approval after merge before a verifier can credit them.
