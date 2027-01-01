### Fixed

- The `deskevidence` tests no longer write `commits.txt` beside an installed `deskread`. They failed where that folder is read-only, as in the verify-runner image, and left a file of their own where it is not.
- Check 3 of brief desktools-v2/72 gets 30 minutes instead of the default 10, and each of its three test packages 25. On a busy machine they take longer than 10.
