### Changed
- The `complete` rehearsal fixture under `tools/desk/internal/testledger/testdata/rehearsal/` now carries the oracle the blind rehearsal run (#9130) produced in place of the hand-authored stand-in; `TestResidueFixtures` still reads zero residue for it. The `gap` fixture stays hand-authored until its run lands.
