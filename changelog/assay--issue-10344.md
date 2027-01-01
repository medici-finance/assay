### Fixed
- `deskinstall --pinned`: when the fetch of main fails, the message now says that git ran in a login session without a terminal, that a credential helper which needs the keychain or a prompt may not work there, and what kind of `origin` does. git no longer tries to ask for a login on a terminal that is not there.
