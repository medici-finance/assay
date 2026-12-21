### Fixed
- `deskevidence` mints the verifier credential again before and after the lint and at the write window, so a landing whose lint outlasts the first credential re-checks and writes on a fresh one instead of refusing with exit 6.
