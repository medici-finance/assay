### Fixed
- The `desktoken` mutation spec's private-key-mode, owner-sidecar and two 404-invalidation entries now produce compiling mutants. Before, each one failed to build with a `declared and not used` error and was reported as could-not-mutate, so those four guards had no mutation coverage.
