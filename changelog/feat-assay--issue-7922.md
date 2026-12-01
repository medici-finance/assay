### Fixed
- The worker-desk plan no longer holds every addressed inbox issue as `placeholder could-not-check` when one configured root carries a placeholder whose source repo is outside the admitted dispatch scope. Checking which issues a board already carries now reads only the placeholder's declared issue; the scope check still applies when that placeholder itself is dispatched.
