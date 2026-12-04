### Fixed

- Finished review checkouts can retire while their pull request is open. The desk acknowledges reviewer exit after saving the evidence. `deskwt` removes eligible checkouts, retries held ones during pruning, and reports the backlog count, size and oldest age. A checkout whose per-worktree Git configuration sets a key other than the commit identity or `assay.*` is held, so retirement never runs a program that configuration names.
