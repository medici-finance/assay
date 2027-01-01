### Changed
- The checks of `forge-neutral/07` ask for the runner that `statusgen verifyrun` records today: the account of the forge token, on GitHub and on GitLab, and `unknown` without one. New tests cover GitLab, and show at the gate that a run by nobody verifies nothing.
