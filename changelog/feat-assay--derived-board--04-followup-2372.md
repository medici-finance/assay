### Fixed

- The GitHub workflow that `statusgen init` writes now records merged work. It runs every hour and starts `statusgen reconcile --apply --signed` before it renders the board, so a brief whose pull request merged no longer stays at `todo`. A workflow that `init` wrote earlier does not change by itself; `docs/adopting-assay.md` says what to take over (#2372).
