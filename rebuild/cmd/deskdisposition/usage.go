package main

const usage = `deskdisposition — record and read machine-readable PR disposition verdicts.

USAGE:
  deskdisposition set   -R <owner/repo> --pr <N> --verdict <V> --evidence <url|owner/repo#N>
                        [--by <who>] [--date YYYY-MM-DD] [--dry-run]
  deskdisposition read  -R <owner/repo> --pr <N>
  deskdisposition sweep -R <owner/repo> [--limit 100]
  deskdisposition --version

VERDICTS (closed vocabulary):
  SUPERSEDED          the work landed through a different branch/PR — evidence REQUIRED
  RESOLVED-ELSEWHERE  the outcome was reached another way (issue already closed, row
                      already advanced on main) — evidence REQUIRED
  NEEDS-REBASE        established stale-base/conflict defect — stays dispatch-eligible

Advisory comments and unfinished work alone require no disposition write.
Waiting-on-input is represented by its hold label, not a terminal verdict.

set    — requires the same session-role App read as read, then uses gh to write the label
         and marker on GitHub. An identical, complete record is a no-op (exit 0).
         It never closes the PR — that is deskclose's human-authorized act.

read   — label and latest visible marker from a roster-matched account, for deskclose.

sweep  — the CHEAP read the orphan sweep runs before dispatch: one bounded forge read per
         repo, labels only, through the forge that SERVES the repo (GitHub pull requests,
         GitLab merge requests). Prints one line per open change:
             <number>\t<state>\t<verdict>\t<dispatch-eligible>\t<title>
         State is three-state: checked-clean (no record — a real candidate) /
         checked-failed (a record exists) / could-not-check. A could-not-check PR is
         NOT dispatch-eligible: re-dispatching on an unread record is the #728 waste.
         Exits 6 when the repo's list read fails at all — a sweep that could not look
         must never be reported as an empty queue.

Exit: 0 ok/noop · 3 disabled · 4 rate-limited · 5 refused · 6 unverifiable.`
