### Fixed

- `cellctl` no longer wedges a cell after a Herdr restart drops its workspace owner tag. A live workspace with the saved ID but no owner tag is treated as not the cell's: `up` creates and tags a fresh workspace, and `down`/`reset` drop the receipt without closing a workspace they cannot prove they own. Each prints one stderr line naming the untagged workspace's ID and label so the operator can close it. A present owner tag that differs, empty included, still refuses control.
