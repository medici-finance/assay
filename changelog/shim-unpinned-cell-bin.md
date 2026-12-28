### Fixed
- `cellctl` no longer links the cell's own `bin/deskd` and `bin/deskcli` into the cell's `shim/` directory, where `deskboot` refused them and started no desk of the cell. A link that an earlier launch made is not removed: `cellctl check`, and any launch but a Codex one, names it with the `rm` command to run once. What `deskboot` accepts is unchanged. (#9798)
