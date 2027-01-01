### Fixed
- `cellctl scratch <cell> sweep --ask-servers` no longer takes the answer of a server on this machine for the real server's, when a rule in the user's own Git configuration sends the address here. It contacts nothing then, keeps the clone and says why.
- `deskgit fetch` and `deskgit push` no longer record a local path with an `@` in it as a server's address, so the scratch sweep does not take commits that only went there for saved.

### Changed
- `cellctl scratch <cell> sweep --ask-servers` prints each address on standard error right before it is first contacted.
