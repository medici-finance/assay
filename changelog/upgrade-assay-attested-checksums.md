### Changed
- `upgrade-assay --fetch` accepts a fetched `checksums.txt` only when the release workflow's attestation on it verifies and it is bound to the requested tag. Anything else refuses with the new exit code 11, and nothing is written. There is no flag to skip the check.
- A repository pinned at a release older than v1.0.62, which publishes no attestation, saves that release's `checksums.txt` as `releases/<tag>.checksums.txt` before it runs `upgrade-assay --fetch`. Materialised files are read as before.
