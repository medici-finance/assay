### Fixed

- `statusgen verifyrun` reads a row's required exit only from a leading clause (the Expect cell begins `exit N`) or a marked clause (a clause that is `exit N` and nothing else, such as `…; exit 1`). An `exit N` in the prose after it names a code the program under test returns, so a test row that passes is no longer recorded `fail exit=0`. `deskrebaseline` reads Expect cells the same way.
- A row whose Expect cell names a non-zero exit only in prose and decides nothing else (no leading or marked exit, output line, count floor or `contains` claim) is now `could-not-run`, never a pass on its exit status, and the note says how to re-author the cell. Such a row's pass witness is not credited at the human gate or by a protected closure, and it is outside the rule-51 clean-lint class. Before this, a self-reporting command (`; echo $?`) on such a row passed on exit 0 whatever it printed.

### Added

- `statusgen --lint` NOTICE `exit-in-prose` (advisory): lists each unquoted non-zero `exit N` in an Expect cell's prose, outside the leading or marked clause, so a cell that meant "the command exits N" can be re-authored to lead with it.
