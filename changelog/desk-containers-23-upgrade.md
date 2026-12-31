### Added
- `cellctl upgrade` takes a cell to the newest release with one command: it checks everything first, asks once, opens one request for you to merge, places the tools after your password and starts the desks again. It can be broken off anywhere and typed again, and `cellctl upgrade --back` returns to the version before. It works with GitHub and GitLab, on macOS and Linux. On GitLab the request also brings the lines in `.gitlab-ci.yml` that Assay wrote up to the new version, and the look before names an `issue-loop` or `intake-loop` account that is not a Developer. Desks that ended by themselves are cleared on the way. `docs/cellctl.md` has the one line for machines that do not have the command yet.
- `deskinstall --stage` fetches and checks a release without installing it, and `upgrade-assay --install-platform` adds the pin lines that an install on this platform needs.

### Fixed
- `cellctl up` on a k8s cell reports a desk whose program ends at once as failed right away, with the reason, and does not wait two minutes for it.
- `cellctl` reads running work as a role of the cell, and fetches for the verify desk with the cell's own credential.
