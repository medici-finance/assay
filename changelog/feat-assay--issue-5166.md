### Fixed
- The `author-brief` rule table now lists `pattern-human-floor-output`, `pattern-human-role-not-decision` and `pattern-schema-violation`. They were enforced by `statusgen patterns --lint` but missing from the lint registry the table is generated from. A new test fails when any pattern rule constant is left out of that registry.
