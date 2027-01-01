### Fixed
- The `cellctl` test of a peer window's ssh configuration now runs in the verify container, where the uid has no account entry and a user namespace is refused. It was skipped there, so check 10 of desk-containers/41 could not pass (#10725).
