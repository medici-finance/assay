### Fixed
- The desk tools read a pull request's comments to the end, or say that they could not. On GitHub they stopped at the first 100 without a word, so on a long thread `deskreply --workpad`, `deskboard stalled`, `deskdispatch`, `deskprovenance` and `deskautolane` missed the newest ones. On GitLab the same happened past 2500.
