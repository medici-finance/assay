### Fixed
- A brief's `files:` declaration may put an upper-case `NEW` marker word before a backtick-quoted path (`` `a.go` + NEW `b.go` ``). The path is declared as planned, where the grammar used to refuse the bullet as an unsupported tail and block the brief's outcome record.
