### Fixed
- `deskevidence` mints the verifier credential again around the lint, before each statusgen audit it runs with `--acceptance-forge`, and at the write window, so a landing whose lint outlasts the first credential re-checks and writes on a fresh one instead of refusing with exit 6.
