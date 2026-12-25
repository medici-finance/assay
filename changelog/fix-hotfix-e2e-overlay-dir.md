### Fixed

- `hotfix-e2e.sh` asks the overlay `deskboard` for its version inside the repository it sets up. It used the caller's folder before, whose pin differs, so the rehearsal always stopped at step 1.
