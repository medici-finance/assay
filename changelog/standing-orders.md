### Added
- **Standing orders.** The driver no longer pastes instructions into the windows of his desks. An
  order is a small file in `docs/orders/` that he merges: `hold` (leave these briefs, pull requests
  or the next release out), `first`, `limit` or `job`, each with its reason and its end (a merged pull
  request, a closed issue, an installed version or a day). `deskdispatch`, `fanoutloop plan`,
  `deskboard dispatch` and `verifyloop plan` follow them, `deskroster width` and the planners' numbers follow a limit,
  `deskboot` prints them, and the new `deskboard orders` shows what is in force and what has ended.
  A hold ends when its `until` comes, whoever brings that about, or when the driver merges a change of
  the folder without it. Work whose orders cannot be read does not start. That includes a shallow
  checkout, a folder in `DESK_ROOTS` without a repository, and work of a repository that is no
  configured root, also when there is no order at all. A hold on a release is only shown until a maintainer has activated the
  release train. The train asks the orders before it starts a release and again after its approval.
- `statusgen --lint` has a new rule, `order-reads`: an order reads, and names work that exists.

### Fixed
- A folder of a commit that the desk tools could not load was taken for the end of the list. Lists of
  files, diffs, history packs and pinned checkouts were then too short, without an error. They now fail,
  and so does the question whether a checkout has changes. `deskpushguard` still checks the
  changed files that it can compare, refuses a push for what it finds there, and says so when it could
  not read the rest; it now says that for ids that two branches claim, too.
