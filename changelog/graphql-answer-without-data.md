### Fixed
- The desk tools no longer take an answer of GitHub that holds no data for an empty one. GitHub can refuse a GraphQL query with HTTP 200 and only a message, for example over its secondary rate limit. `deskboard actions` then showed an empty review queue, with exit code 0, and told a desk to drop its open pull requests from its list. Now it says could-not-check, with GitHub's own words, and exits with code 6.
- A comment edit, a flip to ready and a return to draft that GitHub answers in this way are reported as failed. They were reported as done before.
- On GitLab, a trust read that gets an answer without data no longer says that the issue or merge request does not exist.
- `deskinbox merge` gives GitHub's reason when it refuses a query in this way. It said before that the login cannot see the repository.
