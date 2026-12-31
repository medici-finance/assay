### Added
- `fleet/`: one service that runs Assay's agent fleet on Kubernetes. Each brief is built, reviewed and checked by separate throwaway workers. PostgreSQL holds all state, one stop reaches every worker, and only a commit whose checks passed can land. It is off by default: nothing uses it until a team installs it, and merging waits for a person unless they allow it.
