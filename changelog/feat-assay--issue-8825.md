### Fixed

- Three implemented briefs had a repo-wide lint Verify row that brief rule 51 cannot credit: statusgen/46 row 7 and statusgen/44 row 6 built a binary and then linted with it, and graph-execution/07 row 9 wrapped the lint in shell status text. Each row now uses a command in the rule 51 class, and each brief's `version:` goes from 1 to 2 with a dated amendment note. The lint is still run and must still pass, and historical Evidence is unchanged.
