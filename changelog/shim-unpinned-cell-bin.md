### Fixed
- `cellctl` no longer links the cell's own `bin/deskd` and `bin/deskcli` into the cell's `shim/` directory, where `deskboot` refused them and started no desk of the cell. A link that an earlier launch made is not removed: the launch and `cellctl check` name it with the `rm` command to run once. What `deskboot` accepts is unchanged. (#9798)
