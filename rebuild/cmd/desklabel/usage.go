package main

const usage = `desklabel — set or clear ONE label on an issue or change, as the session's own App role.

USAGE:
  desklabel add <owner/repo> <number> <label> [--kind issue|mr] [--dry-run]
  desklabel rm  <owner/repo> <number> <label> [--kind issue|mr] [--dry-run]
  desklabel vocabulary
  desklabel --version

add    — ensures <label> is on the target. Already present: no-op (exit 0), no write.
rm     — takes <label> off the target. Already absent: no-op (exit 0), no write.

VOCABULARY (closed; the acting role is read from the session, never from a flag):
  shared — any role may set or clear:   the topology decision-owed labels (read from the
                                         topology loader) · help wanted
  worker-owned:                          superseded? · disposition:superseded ·
                                         disposition:resolved-elsewhere · disposition:needs-rebase
  reviewer-owned:                        authorization-needed · approval-needed
  refused for EVERY role:                human-decided (it records a human act)
  anything else:                         refused — no desklabel vocabulary entry
  (desklabel vocabulary prints the live table, one row per label.)

--kind   states whether <number> is an issue or a change (mr; pr is an alias). Needed only
         where a bare number is ambiguous: a GitLab project carrying BOTH issue #N and
         merge request !N. On a one-sequence forge the stated kind is validated, never
         used to route.
--dry-run validates the ownership check and reads the target's kind and labels, then
         stops before the write, printing what would happen.

Exit: 0 ok/noop · 3 disabled · 4 rate-limited · 5 refused · 6 unverifiable.`
