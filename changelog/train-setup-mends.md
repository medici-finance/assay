### Fixed
- No change that the release train makes, and nothing in a folder that it copies, has a name that Windows or macOS would read as git's folder or as `.gitmodules`, or a name with control characters or bytes that are no UTF-8. A copied folder holds only folders and regular files.
- The setup for GitLab says that `GITLAB_API_BASE` has to be the server's external URL, or the issues that a merge request closes count as unread, and `deskdispatch --pr` goes on although a standing order may hold one of them.
- The setup of the merging lane says more exactly what its App could change with the rights that it must never have: with Administration also which branches may use its key, with Environments write also the key itself.
