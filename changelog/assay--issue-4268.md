### Fixed
- The verify-runner cluster entrypoints start bash in privileged mode, so a startup file or exported function in the environment no longer runs before their own cleanup.
- `witness.sh` refuses to start over an existing witness file, and hands off a witness only when statusgen's last line of output reports writing it. A process a row leaves running can still change that file afterwards; the host's close-bracket check is what binds it.

### Changed
- `stage-cache.sh` refuses a `.` or `..` segment in `--repo`, a clone whose origin is another repository, and a directory replacement that leads to an unscreened `go.mod`.
- `stage-cache.sh` keeps every module under the repository owner off the public proxy. A clone that requires such a module by version, without a directory replacement, is now could-not-check on the cluster lane (this repository's `deskd` is one).
