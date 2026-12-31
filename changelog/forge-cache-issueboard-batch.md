### Fixed
- An open issue no longer drops out of the open-issue list when another issue or pull request closes while the list is being read. The walk follows GitHub's own cursor. Where there is no cursor (GitLab, and any server that names pages by number alone), a list of more than one page is read again until nothing has left it in between, and is could-not-check when it never settles.

### Changed
- `issueboard` asks GitHub for label histories, trust data and comments of many issues at once instead of one issue at a time. A board of 1,603 open issues takes 36 requests instead of 1,493, with the same output. An issue that a shared answer cannot give whole is still read by itself, and GitLab is read as before.
