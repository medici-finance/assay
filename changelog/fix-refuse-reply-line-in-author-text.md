### Fixed

- `deskdecision ensure` refuses a reply line in author text: a brief whose id, title or decision
  text carries a `Ruling-Subject:` line is not filed as a decision issue (exit 5). A line that
  starts with the prefix counts as one, behind formatting, list and quote marks too. So do the
  prefix, an `@<number>` and a `card=` value in that order anywhere in the three, even as plain
  mentions. Also refused there: raw HTML, or a `<` that could open it, even in a code span or
  behind a backslash; link reference definitions, or any other `]:`; math commands (a `$` with a
  backslash and a letter anywhere in the same text); fenced blocks in a language that may be drawn
  (such as `mermaid`); control characters; and a backtick, `<` or `>` in the id. The refusal names a
  way out that always works, such as leaving out the brackets or the `$`, and the README lists the
  forms that are accepted. The reply block the tool prints is unchanged.
