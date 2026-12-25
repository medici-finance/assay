### Fixed

- `cellctl` names what to fix when a container cell has no usable launcher again: the refusals from `desk`, `up`, `show` and `set` name `CELL_CONTAINER_LAUNCHER`, and `new` names `--launcher`.
- `cellctl up --cockpit herdr` prints the `herdr workspace create` command it tried and herdr's own error when that command fails, not only the exit status.
- Five `cellctl` shell suites (`cell-set`, `herdr-orca-launch`, `house-cell`, `model-override`, `root-drift`) now run under `go test` against both the shell oracle and the Go binary.
