### Fixed
- `statusgen --lint --diff-base` through a symlinked `--root` now demotes base-side problems the same way the resolved path does.
- Under `--diff-base`, a head or base lint that does not complete now stops the run as could-not-check, naming the tree, instead of being read as a tree with no problems (which could print `LINT: PASS`). A base statusgen cannot load, including one with no `docs/streams`, therefore stops the run; plain `--lint` still judges the head.
- `statusgen --lint-audit` reports a sample whose lint did not complete as could-not-check instead of counting it as no rule firings.
- A lint that stops before its checks now also prints `statusgen: stopped before the checks ran` on stderr, and `--diff-base` and `--lint-audit` go by that line. Before, a stream directory with no README.md and a line break plus a `PROBLEM:` line in its name could make an unread tree count as linted.
- The temporary worktree that `--diff-base` and `--lint-audit` create is now unregistered from the repository when the run is done with it.
