### Changed

- `deskinbox changes` reads the issues of a GitHub repository together instead of one by one. On a test queue of four repositories and about 600 issues, a run went from 1,891 requests to 30 with the same answers. `deskinbox html` reads its issues in the same way; the reads behind its Flow section are unchanged. The inbox views ask GitHub for the issues that carry an escalation label in one list, instead of reading every open issue and pull request. GitLab repositories are read as before.

### Fixed

- The desk tools no longer take the name of a repository for a used-up rate limit. In a repository called `rate-limiter`, for example, one lost issue or change was reported as "the forge's rate limit is used up", and the rest was not read.
- `deskread issue-record` and `change-record` read the time of the last edit again when a text that they had to read again has changed, so an edited text is not shown as never edited.
