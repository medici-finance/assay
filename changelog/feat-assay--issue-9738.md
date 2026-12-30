### Fixed

- The commit commands a role session is given (the shared desk shell reference, the worker prompts and the pr-shepherd merge step) now pass `-c commit.gpgsign=false` on commits and merges. Before, a host whose git config sets `commit.gpgsign=true` signed a role App's commit with that config's key, usually the operator's own. An App with its own signing key keeps signing.
- The publish-identity gate's commit listing passes `--no-show-signature`, so a host that sets `log.showSignature=true` no longer puts verifier output into the commit names it reads.

### Added

- `deskpr create` and `deskpr update` print a `signed-commit: NOTICE` line when a commit about to be pushed is authored by a role App and carries a signature. It is a notice only; nothing is refused.
