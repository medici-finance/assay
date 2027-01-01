### Changed
- `deskread issues`, `changes` and `issue-list --label`, and `deskmonitor inbound`, keep the lists
  they read from GitHub on this machine (in `kept-lists` of the desk state directory, readable by
  its owner only) and ask only for what was updated since. A repeat takes one request instead of up
  to one for every 25 or 100 items, or a few where more than that was updated in the last 20 minutes.
  The first read takes one more than before. A list is shared only between callers of the same App,
  installation and permissions. It is removed after 7 unused days, and earlier when one of these reads,
  or a REST read of the repository, finds that GitHub does not show it any more. A kept list is used only when the forge's own count and names, and the
  repository's id, confirm it in that same read; otherwise the list is read whole, as before. The
  whole list is read again every 12 hours; until then a changed label or title that GitHub served more
  than 20 minutes late can be missing. `--live` reads everything from the forge. GitLab, and jobs that
  read with a workflow token, read as before.
- `deskread label-events` for three or more issues of a GitHub repository first asks which of them
  changed, a hundred to a request, and reads only those again, and those that name an account, an
  app or a label that is called something else now.
- `scanloop run` asks who wrote the inbound issues, and for their threads, a hundred to a request
  instead of one by one. The reads are as fresh as before and nothing is kept between passes. An
  issue that a shared answer cannot give whole is still read by itself.
- `deskread commit` and `change-commits` read one commit for all that have the same two addresses and
  no account named in GitHub's shared answer. For a minute that answer now serves the whole run, where
  each group of items read it again.
- `statusgen --forge` reads everything about a single pull request in one go. In a session that
  names no role to read as, it starts `deskread` once and not again for every read. The labels that
  decide what is work and what waits for a person are always read from the forge (`deskread --live`).
