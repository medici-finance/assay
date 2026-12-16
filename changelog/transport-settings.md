### Changed
- Configure GitLab origins, role fetch CAs and proxies in the [operator transport settings](docs/desk-tools/transport-settings.md). Claims check the roster and instance before reading a token.
- Authenticated pushes run file-based guards before requesting credentials.
- `verifyloop verdict` now requires `--unsigned-out` and executes checks offline. For Go checks supply `--go-root` and a prefilled `--module-cache`. Run `deskverdict sign` on a separate host after the runner exits.
- Use fresh filenames for `deskverdict keygen` on Linux or macOS. Windows key generation is unavailable. The command checks the private output mode before writing and refuses to replace existing files.
