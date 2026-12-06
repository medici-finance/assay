### Fixed
- The verify-gate close commit now signs off as `human:<name>`, using the neutral name `ASSAY_HUMAN_LOGIN_MAP` maps the closer's login to, instead of writing the closer's account login into `main`'s history. A closer with no map entry gets `human sign-off`, with no name.
