### Fixed
- statusgen/55 checks 1-5 now print the `--- PASS:` line that their `expect` asks for. They ended in `grep -q`, so a passing test was graded `fail` on empty output.
