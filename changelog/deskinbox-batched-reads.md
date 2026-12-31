### Changed

- `deskinbox changes` and `deskinbox html` read the issues of a GitHub repository together instead of one by one. On a test queue of four repositories and about 600 issues, a `changes` run went from 1,884 requests to 35 with the same answers. The other inbox views list a repository with many open issues by label, so they need fewer requests too. GitLab repositories are read as before.
