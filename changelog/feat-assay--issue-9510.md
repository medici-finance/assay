### Fixed
- `statusgen --lint --diff-base` through a symlinked `--root` now demotes base-side problems the same way the resolved path does.
- Under `--diff-base`, a head or base lint that does not complete now stops the run as could-not-check, naming the tree, instead of being read as a tree with no problems (which could print `LINT: PASS`). A base statusgen cannot load, including one with no `docs/streams`, therefore stops the run; plain `--lint` still judges the head.
- `statusgen --lint-audit` reports a sample whose lint did not complete as could-not-check instead of counting it as no rule firings.
