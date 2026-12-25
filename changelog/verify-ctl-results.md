### Added

- `verifyctl`: results leave the cluster. Signed records are pushed to a separate records repository by one writer that never forces a push and stops when a published record is changed or missing. One Check Run per commit shows the outcomes and links to the records, within an hourly write budget. Each run fetches its sources with its own short-lived, read-only, single-repository App tokens (this replaces `-source-secret`), and a new admission policy limits who may mount the signing key, the App key and those tokens.
