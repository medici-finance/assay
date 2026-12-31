### Changed
- `deskread issues`, `changes` and `issue-list --label`, and `deskmonitor inbound`, keep the lists
  they read from GitHub on this machine (in `kept-lists` of the desk state directory, readable by
  its owner only) and ask only for what was updated since. A repeat takes one request instead of up
  to one for every 25 or 100 items, whichever desk asks. A kept list is used only when the forge's
  own count and names confirm it in that same read; otherwise the list is read whole, as before. The
  whole list is read again every 12 hours. GitLab, and jobs that read with a workflow token, read as
  before.
- `deskread label-events` for three or more issues of a GitHub repository first asks which of them
  changed, a hundred to a request, and reads only those again.
- `scanloop run` asks who wrote the inbound issues, and for their threads, a hundred to a request
  instead of one by one. The reads are as fresh as before and nothing is kept between passes. An
  issue that a shared answer cannot give whole is still read by itself.
- `statusgen --forge` reads everything about a single pull request in one go. In a session that
  names no role to read as, it starts `deskread` once and not again for every read.
