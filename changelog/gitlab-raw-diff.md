### Fixed
- On GitLab, `deskpathguard check` can judge a merge request that touches a brief. It called every one of them unreadable, which blocked the review. `deskboard diff` and the worker packet now show the diff too, and the review packet shows it whole, not file by file. A diff that GitLab cuts short is reported as unreadable. This needs GitLab 17.9 or later.
