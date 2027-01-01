### Added
- `statusgen --lint` gives a notice, `one-sided`, when only one of two open briefs names a
  dependency: one lists the other in `depends` but is missing from its `unblocks`, or the other way
  round. The board counts such a dependency towards the critical tier only when both briefs name it.
  The notice never fails the lint.
