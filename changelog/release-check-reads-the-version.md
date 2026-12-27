### Fixed

- The release's check of the `verify-runner` image expects `deskgit --version` to print the version without a roster, as the installed program does. A test now holds that check against the programs on every pull request, not first in the release.
