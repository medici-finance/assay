### Fixed
- `deskboot`'s binary-pin warning now says which side is behind. When the installed desk tools are
  newer than the repo's pin, it says to re-pin the repo and prints the `upgrade-assay` command,
  where it used to say to install the older pinned release. An install behind the pin keeps the
  existing line, and two tags that cannot be ordered get a neutral line naming both.
