### Fixed

- desk-supervision/08 Verify row 2 now supplies what a clean lane lacks, so it reaches the prompt it
  checks: it names the repository (`--repo medici-finance/assay`), since the lane's checkout has no
  `origin` remote, and points `--claim-root` at an empty placeholder claim script, since the lane has
  no installed claim tool and a dry run takes no claim. The brief's version moves 1 -> 2; the row's
  expectation and class are unchanged.
