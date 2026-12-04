### Fixed
- On a CI runner (`CI=true`/`1` or `GITHUB_ACTIONS=true`) the `assay-config:` effective-config echo of the desk tools and of `statusgen --lint` now prints its masked form: every key and line stays, each configured value becomes an entry count, and each quoted entry in a `REFUSED`/`NOTICE` line or a roster-refusal error reads `"masked in CI"`, so a public CI log no longer carries configured logins, maps, slugs or repo sets.
- In CI, the other refusal, notice and check messages that could print a roster entry, a mapped login or the roster path now mask it too.
