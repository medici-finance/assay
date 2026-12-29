### Fixed
- A commit that the release train builds takes no name that Windows or macOS would read as one of git's own files, no `.gitmodules`, and no name with control characters.
- The setup for GitLab says that `GITLAB_API_BASE` has to be the server's external URL, or the issues that a merge request closes count as unread.
- The setup of the merging lane names one more reason why its App must never have the right to write Environments.
