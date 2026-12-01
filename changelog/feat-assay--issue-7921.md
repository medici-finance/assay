### Fixed
- `desksupervise status` (including `status --stops`) with no `--repo` now reads every repo the roster names, instead of failing with an empty repo slug. When the roster names no repo it refuses and names `--repo`. The claim-namespace reader refuses an empty slug for every caller.
