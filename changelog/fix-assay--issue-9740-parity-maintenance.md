### Fixed

- The cellctl shell suites create their fixture repositories with git's automatic maintenance turned off, so a detached maintenance run can no longer remove a lock file while a suite copies or deletes the tree (the `cannot stat ... maintenance.lock` failure of the parity matrix). A new line-level test flags a `git init` or `git clone` in `tools/cellctl/tests/` that lacks the setting.
