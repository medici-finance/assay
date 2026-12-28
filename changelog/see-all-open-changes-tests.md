### Fixed
- The desk tools read a pull request's comments to the end, or say that they could not. On GitHub they stopped at the first 100 without a word, so on a long thread `deskreply --workpad`, `deskboard stalled`, `deskdispatch`, `deskprovenance` and `deskautolane` missed the newest ones. On GitLab the same happened past 2500.
- The deskd shortlist scans up to 1000 open pull requests of a repository, where it stopped at 250. When there are more, the page says so and for how many repositories.
