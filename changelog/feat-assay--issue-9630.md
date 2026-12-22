### Changed
- `statusgen` reads the full origin address wherever it is compared: `--corroborate`, `--decision-gate`, `--ruling-record`, acceptance records, the witness row and the delivery-timing report accept the repository's plain https or ssh address on the forge's own host. An SSH host alias or a non-default port is reported as undetermined. A message shows the address without its user part.
- `statusgen --scan-issues` says how to correct an origin push address that is not the scan target's: the address it read, the one it expected and the `git config` command.
