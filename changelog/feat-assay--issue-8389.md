### Fixed

- `statusgen verifyrun` reads a row's required exit only from a leading clause (the Expect cell begins `exit N`) or a marked clause (a clause that is `exit N` and nothing else, such as `…; exit 1`). An `exit N` in the prose after it names a code the program under test returns, so a test row that passes is no longer recorded `fail exit=0`. `deskrebaseline` reads Expect cells the same way.

### Added

- `statusgen --lint` NOTICE `exit-in-prose` (advisory): lists each unquoted non-zero `exit N` in an Expect cell's prose, outside the leading or marked clause, so a cell that meant "the command exits N" can be re-authored to lead with it.
