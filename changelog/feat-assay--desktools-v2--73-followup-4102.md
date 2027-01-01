### Fixed
- The command checks of the desktools-v2/73 brief passed without its recorded delivery, so no run of them could count. Each now also asks for something that this delivery added, and fails without it. Check 4 gets 45 minutes, because the `deskkit` suite can take longer than the default 10. The brief says what such a run shows and what it does not.
