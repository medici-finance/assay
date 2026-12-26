### Fixed

- Code comments on `ASSAY_REPO_ALIASES` and `ASSAY_REPO_FORGES` no longer say a malformed value refuses the whole roster. It empties that one key and deactivates only the components that require it, which is what the desk tools already did. No behaviour change.
