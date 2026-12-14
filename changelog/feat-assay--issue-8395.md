### Fixed

- `deskevidence` no longer reports a verifier credential that expires during its lint audits as new `PROBLEM` lines: a 401 on a human-approval read now exits could-not-check and names the credential, including when both the before and after audits were refused.
- `deskevidence` mints a fresh verifier credential, for the same role, when the cached one has less than 50 minutes left, so it can outlast the audits it runs under. If that mint fails, the landing stops instead of starting on the older one.
