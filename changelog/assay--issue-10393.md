### Fixed

- `deskpathguard check` judges a pull request with more than 300 files. GitHub refuses the whole diff of such a change, so the check reads the patch of each brief from the list of changed files. A brief that is listed without a patch is still could-not-check, and the message names it and the forge's reason.
