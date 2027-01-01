### Fixed
- In a shallow clone `statusgen --lint` no longer calls a failed run stale because of the commit at which the clone begins. That commit seems to have written every file, so the lint named it as later work. It now says that it doesn't know whether the failure is stale. The checks of the brief about stale failures run again, against tests that exist.
