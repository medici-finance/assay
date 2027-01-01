### Added
- `cellctl upgrade` takes a cell to the newest release with one command: it checks everything first, asks once, opens one request for you to merge, places the tools after your password and starts the desks again. It can be broken off anywhere and typed again, and `cellctl upgrade --back` returns to the version before, if only root could change the tools that were there. Before the question it lists the folders it writes into; no other cell's folder is among them. It works with GitHub and GitLab, on macOS and Linux. On GitLab the request also brings the lines in `.gitlab-ci.yml` that Assay wrote up to the new version, and the look before names an `issue-loop` or `intake-loop` account that is not a Developer. It also asks for the line of the roster that the job for the board needs to record merges, and says at the end whether the merge commit template is still to be set. Desks that ended by themselves are cleared on the way; a program that one left running is named before the question. `docs/cellctl.md` has the one line for machines that do not have the command yet.
- `deskinstall --stage` fetches and checks a release without installing it, and `upgrade-assay --install-platform` adds the pin lines that an install on this platform needs.
- `cellctl down --only-desks` leaves the other tabs of the cell's Herdr workspace and the other Orca terminals of its checkout open.
- `cellctl up` ends with a line that names an upgrade of the cell that is unfinished.

### Fixed
- `cellctl` writes the wrappers of a cell's desks as files of their own, also where a link stands in their place.
- `cellctl up` on a k8s cell reports a desk whose program ends at once as failed right away, with the reason, and does not wait two minutes for it.
- `cellctl drain`, `cellctl down <cell> <role>` and `cellctl cycle` see the desks of a k8s cell and let their work finish; until now they took each of them for closed.
- `cellctl` reads running work as a role of the cell, and fetches for the verify desk with the cell's own credential.
