### Fixed

- `deskdecision ensure` refuses a reply line in author text: a brief whose id, title or decision
  text carries a `Ruling-Subject:` line is not filed as a decision issue (exit 5). A line that
  starts with the prefix counts as one, so a mention must sit inside a line. Raw HTML and link
  reference definitions are refused there too, and a backtick, `<` or `>` in the id. Put a literal
  `<...>` in a code span on one line or in a fenced block; a comment on its own lines, such as the
  typed card, is allowed. The reply block the tool prints is unchanged.
