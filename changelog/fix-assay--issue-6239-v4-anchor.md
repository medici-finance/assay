### Fixed

- Three mutation cases in the milestone-support manifests had stopped matching the source they mutate (`v4-milestone-gate-resolved`, `evidence-preflight`, `evidence-refusal-audit`), so their runners refused to plant them. They are re-anchored, and the stale-anchor test in `tools/desk/cmd/muhar` now checks `cases` manifests as well as muhar specs.
