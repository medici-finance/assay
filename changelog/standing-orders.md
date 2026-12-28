### Added
- **Standing orders.** The driver no longer pastes instructions into the windows of his desks. An
  order is a small file in `docs/orders/` that he merges: `hold` (leave these briefs, pull requests
  or the next release out), `first`, `limit` or `job`, each with its reason and its end (a merged pull
  request, a closed issue, an installed version or a day). `deskdispatch`, `fanoutloop plan`,
  `deskboard dispatch` and `verifyloop plan` follow them, `deskroster width` applies a limit,
  `deskboot` prints them, and the new `deskboard orders` shows what is in force and what has ended.
  Only the driver's own merge can free anything; what cannot be read stops new work. A repository
  that never had the folder sees no change.
- `statusgen --lint` has a new rule, `order-reads`: an order reads, and names work that exists.
