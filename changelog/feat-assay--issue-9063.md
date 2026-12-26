### Fixed
- statusgen/50 Verify rows 1 and 3-8 and statusgen/55 rows 1-5 now print the `--- PASS:` line their Expect names. They ended in `grep -q`, so a passing test was graded `fail` on empty output.
