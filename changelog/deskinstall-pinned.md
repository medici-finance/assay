### Added
- **`sudo /opt/desk-tools/bin/deskinstall --pinned <checkout>` installs the release that the checkout's origin pins on main**, from any folder and whatever branch the checkout is on (macOS and Linux). desk-tools, statusgen and qualgen must match the pinned sha256 and carry the release workflow's attestation, the new programs must start, and the complete directory is then exchanged in one step, so the programs a release ships change together. One install runs at a time, and a release of which a program is missing or differs is installed again. A program the release does not ship stays as it is and is named. An older release than the installed one, or one whose order is unknown, needs `--allow-older`. `--claude-config-dirs` and `--cells-root` name the folders for the plugin sync that runs last, and exit code 7 says that only this sync failed.
- **A running `cellctl` desk on macOS shows one notification for each release that main pins and the machine does not have**, with the command that installs it.

### Changed
- `deskinstall` waits up to 30 minutes for one download instead of two, which was too short for the desk-tools archive on a slow line.
