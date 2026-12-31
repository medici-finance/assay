### Fixed

- A workflow instance, packet or handoff is refused when it holds an authorization header that does not start the value (in a command, or on a later line), or a URL whose user alone is the credential. A header with a short or word-like value inside a sentence, and a URL whose user is shorter than 16 characters, still pass; section 12 of the workflow instance spec lists what does. Before, only a header at the start of a value, or one with a bearer or basic scheme, and a URL with a password were refused.
