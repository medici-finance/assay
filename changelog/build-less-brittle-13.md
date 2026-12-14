### Added
- `docs/incident-refactor-run.md`: the runbook one strong-tier session follows when a `design-owed` class reaches redesign: read the record, rule, assemble the oracle, draft the refactor, and ask the driver at most one typed `residue:` decision.
- `docs/refactor-oracle-template.md` §6 Residue: the decision body shape and the `residue: default` / `residue: keep <test…>; drop rest` reply grammar.
- `testledger`: `Residue`, `DecisionBody`, `ResidueAsk` and `ResidueReply` (pure functions; `ResidueAsk` renders the whole decision body `deskfile new` files, and a `residue:` reply counts only from the driver's own forge login), with synthetic rehearsal records under `testdata/rehearsal/`.
- `docs/incident-refactor-rehearsal.md`: how a blind rehearsal runner runs the runbook over a synthetic record.
- The test ledger report takes `-under=<path>` to walk one subtree, `testdata/` included, so a retirement in a module kept under `testdata/` shows as a `retired-trailed` line. The whole-tree walk is unchanged.

### Changed
- `worker-desk` §Un-briefed issues: a `design-owed` class dispatches the incident-refactor run (no net line growth).
