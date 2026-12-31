### Fixed
- `cellctl` scratch: the files of a desk that was killed, ran out of memory, lost power or filled the disk are now reclaimed 24 hours after a later window, sweep or restart check has proved that every process of that desk is gone; before, they stayed for ever. A Git repository among them goes only when it is clean and everything in it is recorded to have come from or gone to a server; otherwise it is kept and named in the report. The report counts the files that go without such a proof.
- `cellctl scratch sweep`: one entry that cannot be inspected, such as a directory with mode 0000, no longer stops every other task from being reclaimed. Inside a task that may be reclaimed the sweep opens the directory and removes it.

### Changed
- `cellctl scratch sweep`: a task without a receipt now reports which state it is in (inside its wait, desk not proved ended and why, processes not proved gone, or already emptied) instead of `pending evidence handoff` for all of them.
- `deskgit fetch --pr` and `--branch` note the fetched commit and its server in `.git/assay-fetched`, so the scratch sweep can tell it from a commit made in that clone.
- `cellctl` scratch: a finished task that was not recorded as cleaned up is kept while a live process still carries its id or uses its files.
