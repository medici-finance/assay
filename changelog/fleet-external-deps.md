### Added
- `fleet/deploy` can run on a database and Secrets that something else provides: the bundled PostgreSQL is now a component that `install.sh` adds, and `overlays/gitops` is an example to copy that starts with no controller and no room for a worker.
- The fleet's GitHub tokens are limited to the repository it works for, also when the App is installed on more. `WORKER_RUNTIME_CLASS`, `WORKER_NODE_SELECTOR` and `WORKER_CPU_LIMIT` say where workers run and how much they may use.
