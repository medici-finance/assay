### Fixed

- `deskdecision ensure` refuses a reply line in author text: a brief whose id, title or decision
  text carries a `Ruling-Subject:` line is not filed as a decision issue (exit 5). Raw HTML in the
  id or title is refused too; put a literal `<...>` in a code span. The reply block the tool prints
  is unchanged.
