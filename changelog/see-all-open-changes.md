### Fixed
- The desk tools read every open pull request of a repository, up to 1000, on GitHub and GitLab. They stopped at the newest 100, so on a repository with more, `deskmonitor pr` reported no event at all and the boards missed the older ones.
- `deskmonitor pr` stays quick on a long queue. It lists every open pull request each cycle, and reads reviews, checks and merge state for 100 of them: first those that changed or whose checks still run, then those not read for longest.
- A repository that still has more than one read takes is reported as could-not-check. `deskboard --delta` no longer reports its unseen pull requests as removed and `deskboard actions` no longer looks for them among the merged ones. The other repositories are not affected.
