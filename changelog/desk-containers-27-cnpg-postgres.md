### Added

- Ship an opt-in CloudNativePG Kustomize component with a database and role per cell, external credentials, scheduled backups, and an example disposable-cluster overlay. The PostgreSQL guide covers provisioning, recovery, and migration from the local server.
- Add `containers/postgres/kind-drill.sh`, a drill that migrates, backs up and recovers one cell in a throwaway kind cluster it creates and deletes, refusing any kube context it did not create.
