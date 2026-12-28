### Added
- **`sudo /opt/desk-tools/bin/deskinstall --pinned <checkout>` installs the release that the checkout's origin pins on main**, from any folder and whatever branch the checkout is on (macOS and Linux). desk-tools, statusgen and qualgen must match the pinned sha256 and carry the release workflow's attestation, the new programs must start, and the complete directory is then exchanged in one step, so the installed tools are never a mix of two releases. An older release than the installed one needs `--allow-older`.
- **A running `cellctl` desk on macOS shows one notification for each release that main pins and the machine does not have**, with the command that installs it.

### Changed
- `deskinstall` waits up to 30 minutes for one download instead of two, which was too short for the desk-tools archive on a slow line.
