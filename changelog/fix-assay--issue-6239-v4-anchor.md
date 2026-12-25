### Fixed

- Four mutation cases in the milestone-support manifests could no longer be planted: three had stopped matching the source they mutate (`v4-milestone-gate-resolved`, `evidence-preflight`, `evidence-refusal-audit`) and one produced a mutant that did not compile (`audit-append-failure-visible`). All four run again, and the stale-anchor test in `tools/desk/cmd/muhar` now checks `cases` manifests as well as muhar specs.
