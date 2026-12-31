### Changed

- `deskinbox changes` reads the issues of a GitHub repository together instead of one by one. On a test queue of four repositories and about 600 issues, a run went from 1,891 requests to 30 with the same answers. `deskinbox html` reads its issues in the same way; the reads behind its Flow section are unchanged. The inbox views ask GitHub for the issues that carry an escalation label in one list, instead of reading every open issue and pull request. GitLab repositories are read as before.
