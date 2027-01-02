### Fixed
- `cellctl scratch <cell> sweep --ask-servers` no longer takes the answer of a server on this machine for the real server's, when a rule in the user's own Git configuration sends the address here. It contacts nothing then, keeps the clone and says why. Names that end in `.localhost` and the machine's own host name and addresses count as this machine, here and in every scratch sweep. A host name with letters outside ASCII (`müller.example`) counts as this machine too, since some programs read such a name as a local address; its `xn--` form does not.
- `deskgit fetch` and `deskgit push` no longer record a local path with an `@` in it as a server's address, so the scratch sweep does not take commits that only went there for saved.
- `cellctl scratch <cell> sweep` no longer removes a clone on the word of a Git command that succeeded with a warning, such as `git status` on a directory it cannot open. The clone is kept and the row shows the warning.
- `cellctl scratch <cell> sweep --ask-servers` no longer counts a server's answer when Git writes anything on standard error beside it, and contacts nothing when that happens while the address is looked up. This also refuses an ssh server that shows a banner, one whose key is stored on first contact (that once), and an https address that the server redirects. The docs say what to do about each.
- `cellctl scratch <cell> sweep --ask-servers` does not contact a server whose address it could not print first.

### Changed
- `cellctl scratch <cell> sweep --ask-servers` prints each address on standard error right before it is first contacted. What is not printable in an address is shown escaped there and in the report. An address with an `@` behind its first slash is neither shown nor asked.
