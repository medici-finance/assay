### Changed
- `deskflip`, `deskpr`, `deskfile`, `deskclose` and `deskreply` send the forge
  reads that do not need each other at the same time instead of one after
  another, on GitHub. A `deskflip` refusal for a red check now waits for 2 round
  trips instead of 5, a dry run for 5 instead of 14, and a flip for 10 instead of
  19. What each command decides, the order it judges in and what it writes are
  unchanged, and the last reads before a write still come last, one after the
  other. GitLab reads stay one at a time.
- The commands of one host share a limit of 8 requests in flight, through lock
  files in `forge-reads/` in the state directory;
  `ASSAY_TOKEN_CONCURRENCY_TRIP` changes it. A command that finds the limit used
  up does not wait: it reads one request at a time, as before. So with 8 or more
  commands running at once each is about as fast as it was.
- `deskpr` reads the change it updates or edits once instead of twice on GitHub,
  and looks for the merge verdict of a new or updated change sooner. It still
  waits up to 3.5 seconds for one.
- `deskfile new` reads the repo's label names once per filing. A filing whose
  exact identity is filed already still costs one search.
