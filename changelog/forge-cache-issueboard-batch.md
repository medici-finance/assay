### Fixed
- An open issue no longer drops out of the open-issue list when another issue or pull request closes while the list is being read. The walk follows GitHub's own cursor. Where there is no cursor (GitLab, and any server that names pages by number alone), a list of more than one page is read again until nothing has left it in between, and is could-not-check when it never settles.
