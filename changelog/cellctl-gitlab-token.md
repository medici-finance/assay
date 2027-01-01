### Fixed
- `cellctl` no longer passes `GITLAB_TOKEN` from the shell on to the desks. This is the token that `deskgitlab create` needs, and a desk with it could push to `main`, merge, and approve as any account. Peer cells and the comms service did not get it before either. If you started desks from a shell that had it, restart them.
