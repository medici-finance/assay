### Fixed

- `deskdecision ensure` refuses a reply line in author text: a brief whose id, title or decision
  text carries a `Ruling-Subject:` line is not filed as a decision issue (exit 5). A line that
  starts with the prefix counts as one, behind formatting, list and quote marks too, so a mention
  must sit inside a line. Also refused there: raw HTML, link reference definitions, math commands,
  fenced blocks in a language that may be drawn (such as `mermaid`), control characters, and a
  backtick, `<` or `>` in the id. To show a literal `<...>`, put a backslash before the `<`, or use
  a fenced block that starts in the first column. A code span works only on one line and without a
  `|`. A comment is allowed only on its own lines, starting in the first column with `<!-- `, as
  the typed card does. The reply block the tool prints is unchanged.
