### Fixed

- `deskevidence` lands on a large tree and a busy computer. The decision-gate check runs once, while the landing is prepared, and may take 5 minutes there; before, it was killed after 28 seconds. Just before the write, `deskevidence` compares what the check was judged on: the branch's board files, the forge's answers, the write itself, and the clones and boards beside the landing home. When something has changed the landing is refused, and when that cannot be told it is could-not-check. Run it again in both cases. A check that never ends is still killed and is could-not-check. This needs the `statusgen` of the same release.

### Added

- `statusgen decision-gate --inputs <file>` writes what a clean judgement rests on, and `statusgen gate-inputs --root <dir> --inputs <file>` says whether that is still so: exit 0 when nothing changed, 1 when something did, 2 when it cannot be told.
