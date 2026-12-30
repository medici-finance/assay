### Fixed

- Code comments on `ASSAY_REPO_ALIASES` and `ASSAY_REPO_FORGES`, and the GitLab adoption guide, no longer say a malformed value refuses the whole roster. It empties that one key and deactivates only the components that require it, which is what the desk tools already did. Text on the alias map also no longer calls it display-only, since short labels form dispatch claim keys. No behaviour change.
