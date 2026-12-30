### Fixed

- Check 4 of desk-tools/40 compiles only the package that holds its test, as checks 1 and 2 do, instead of all of `tools/desk`, which can take longer than the 10 minutes a check has. The test and the condition are the same.
