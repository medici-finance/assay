### Changed
- The nightly run of `main-rerun.yml` lists a check whose failed tests all need what a sandbox does not give (a sandbox of their own, a file of another user) under "Left out", and is no longer red for it. Such a check can pass only outside a sandbox, so its red would never go away.
