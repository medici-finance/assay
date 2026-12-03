### Fixed
- The verify-runner `witness.sh` entrypoint now starts the shells and rows it runs with an allow-listed environment under `env -i`. A `BASH_ENV`, `ENV` or exported function set by the caller no longer reaches them, and neither does any variable outside the list statusgen already passes to an admitted run's rows.
