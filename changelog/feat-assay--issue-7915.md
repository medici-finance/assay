### Added
- `forgechange` reads issues on GitHub and GitLab (`Issue`, `IssuesUpdatedSince`, `IssueComments`) and posts an issue comment with `PublishIssueComment`, which is bound to a digest of the issue's title and body and refused when the issue was edited, closed or made confidential, or is a pull or merge request.

### Fixed
- `forgechange` `Comments` no longer returns GitLab internal notes on a merge request, which only project members can read.
