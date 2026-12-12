### Changed
- Configure GitLab origins, role fetch CAs and proxies in the [operator transport settings](docs/desk-tools/transport-settings.md). Claims check the roster and instance before reading a token.
- Authenticated pushes run file-based guards before requesting credentials.
- `verifyloop verdict` now requires `--unsigned-out` and executes checks offline. Run `deskverdict sign` on a separate host after the runner exits.
