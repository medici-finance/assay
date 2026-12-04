### Added

- `cellctl new --kind peer` scaffolds a cell that runs the house mechanics (every role, cadence, status, down, reset, reconcile, per-session verify roots) under its own GitHub Apps: a real config home, gh config and `.gitconfig` inside the cell, never links to the operator's (#5877).
- Every peer role window strips the launching shell's identity variables (except the harness keep-list `CLAUDE_CODE_OAUTH_TOKEN` and `ANTHROPIC_AUTH_TOKEN`) and its git, ssh and netrc variables, and pins git, ssh and gh to the cell's own configuration.
- The marker `ASSAY_CELL_IDENTITY_HOME`: with it set, the deskkit roster, `apps.env`, App-key and token-cache resolvers, writeguard, the model-policy hook and `cellctl deskd` custody refuse a config home that is not the cell's own.
- `cellctl check` on a peer cell prints custody rows; `up` and `desk` refuse a peer cell that fails one, before any window opens.
- `cellctl set --kind peer` from `k8s` or `scrubbed` succeeds only when the cell passes every custody row; `house` to `peer` and any change out of `peer` are refused, and a refusal writes nothing.
- A per-run `--kind` other than `peer` on a peer cell is refused at load, and a custody row checks that every generated desk-verb shim, or link to one, is the peer form.
- A custody row refuses a credential helper, extra HTTP header, cookie file, askpass program or URL userinfo in the repository or worktree config of `CELL_REPO` or any `CELL_ROOTS` checkout, naming key shapes only.
- The helpers a peer cell starts (`deskwt`, `gc`, `deskd`) are composed as its window is, without the launching shell's git, ssh or netrc variables.
- `deskapps init` and `deskfleet provision` refuse, with the marker set, a config home that is not the cell's own, before anything is written.
- The peer boundary is accidental use of the operator's credentials. The window still runs as the operator's OS user, so it does not isolate a hostile process.
