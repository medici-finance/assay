### Fixed
- When an intake entry's `triaged`, `triaged-by` or `triager-tier` is wrong,
  the lint's message again quotes at most 14 letters of the value, so a long
  text pasted there by mistake is not repeated in full in a public log.
