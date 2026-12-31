### Changed
- `deskflip`, `deskpr`, `deskfile`, `deskclose` and `deskreply` send the forge
  reads that do not need each other at the same time instead of one after
  another, on GitHub. A `deskflip` refusal for a red check now waits for 2 round
  trips instead of 5, a dry run for 4 instead of 14, and a flip for 9 instead of
  19. What each command decides, the order it judges in and what it writes are
  unchanged, and the last reads before a write still come last. At most 8
  requests of one command are in flight at once; `ASSAY_TOKEN_CONCURRENCY_TRIP`
  lowers that. GitLab reads stay one at a time.
- `deskpr` reads the change it updates or edits once instead of twice on GitHub,
  and looks for the merge verdict of a new or updated change sooner. It still
  waits up to 3.5 seconds for one.
- `deskfile new` reads the repo's label names once per filing.
