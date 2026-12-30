### Fixed

- A workflow instance, packet or handoff is refused when it holds an authorization header that does not start the value (in a command, or on a later line), or a URL whose user alone is the credential. Before, only a header at the start of a value, or one with a bearer or basic scheme, and a URL with a password were refused.
