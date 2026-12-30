### Fixed
- On GitLab, `deskpathguard check` can judge a merge request that touches a brief. It called every one of them unreadable, which blocked the review. `deskboard diff` and the review and worker packets now show the diff too. This needs GitLab 17.9 or later.
