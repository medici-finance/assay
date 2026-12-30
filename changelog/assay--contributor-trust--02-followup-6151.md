### Fixed

- Contributor trust tiers: the last ledger row for an identity now decides its tier, so a demotion recorded after a grant takes effect. Before, the first row won.
- Contributor trust tiers: a roster login resolves to `maintainer` only when the account number matches the number in the roster, as ledger rows already required. A roster entry with no number no longer resolves to `maintainer`.
