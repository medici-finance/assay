### Changed
- `statusgen verifyrun`: where a check prints a granted value, or the path of a folder that the operator opened, the digest in the record is that of the output with `[redacted]` in its place, as the output is shown. For all other checks the digest stays what it was.
- `statusgen verifyrun --grant`: a granted value, and a password in it, has one line and at least 4 bytes. Host and database names (`DEVENV_PGHOST` and the like) and numbers may be shorter, but not where the name of the variable speaks of a login or a user.
