### Fixed
- An open issue no longer drops out of the open-issue list when another issue or pull request closes while the list is being read. The walk follows GitHub's own cursor. Where there is no cursor (GitLab, and any server that names pages by number alone), each page is asked for so that it overlaps the one before, and counts only if it does. That costs about one request in seven more. A list whose pages never join on to each other is could-not-check.

### Changed
- `issueboard` asks GitHub for label histories, trust data and comments of many issues at once instead of one issue at a time. A board of 1,603 open issues takes 36 requests instead of 1,493, with the same output. An issue that a shared answer cannot give whole is still read by itself, and GitLab is read as before. When GitHub says to wait, the board stops there and is could-not-check, as before.
