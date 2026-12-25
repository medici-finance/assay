### Fixed
- 40 planted faults across 22 mutation specs can be planted again. 36 no longer compiled and 4 no longer matched the code, so none of them reached a test. Only the specs changed; every guard they cover was already in place.
- The `witnessv2-mutations.json` sweep starts again. Its `Witness` pattern had picked up seven newer tests that need `images/verify-runner/witness.sh`, which its copy of the module does not hold, so its baseline was red. The spec skips them, as it already skipped `TestWitnessKeyRefusals` from the same file; the ordinary suite still runs them.
- `LastEntry` now has a test for a malformed last audit line with an older segment behind it. The code already refused to answer from the older segment, but no test covered it.
