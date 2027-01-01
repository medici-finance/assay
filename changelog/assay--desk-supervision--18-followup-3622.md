### Fixed

- `deskdispatch` and `fanoutloop plan`: a repair record that cannot be read is now
  could-not-check (exit 6) and names its file and line. It was skipped, so a fresh item could take
  the slot kept for that repair. (#1923)
- `fanoutloop plan` prints an `admission preview`: whether the repair-admission gate would hold or
  admit a fresh item and a repair now, why, and which repair is waiting. (#1923)
