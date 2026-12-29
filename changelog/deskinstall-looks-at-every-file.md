### Changed
- `deskinstall --pinned` now looks at every file in the install directory when the pinned release is already there. If `MANIFEST.sha256` has another mode or owner than it was placed with, the release is installed again. A file that the release does not ship and that is not a plain file only root can change is refused, and if the release itself is whole, before any download.

### Fixed
- `deskinstall --pinned` on macOS no longer takes a plugin sync for clean that ended its own process group; it exits with 7.
