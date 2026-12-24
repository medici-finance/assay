package main

const usage = `deskrestamp — re-apply a change's existing dispatched-* stamp under the dispatcher's identity.

USAGE:
  deskrestamp <owner/repo> <pr> [--dry-run]
  deskrestamp --version

The PR must already carry a COMPLETE, READABLE stamp (one dispatched-model:<slug> label and
one dispatched-tier:<strong|any> label). deskrestamp removes whichever of those labels the
floor cannot attribute to an accepted authority — a foreign applier, or a present label the
timeline read cannot attribute at all — and re-applies the SAME pair under the session's
dispatcher App, so the floor reads the stamp as that App's attestation. It then posts one
comment recording both the original applier(s) and the re-stamp actor.

This repair is available only per label, and only when that label's standing application is
BOTH the roster's own blessing authority (the driver's own login, read dynamically — never
any other trusted login) AND applied strictly before 2026-09-27T00:00:00Z (the #336 legacy
backlog; see REFUSED below).

REFUSED (exit 5): an unreadable/incomplete stamp (re-dispatch validates a fresh --model/--tier
instead — this verb preserves content, it never invents it); a session role that is not a
bound dispatcher; a repo outside the desk-tools set; a standing foreign applier that is an
App, a bot, any login other than the roster's own blessing authority (trusted or not), a
blessing-authority application AT OR AFTER the cutoff, or a present label the timeline cannot
attribute to anyone at all — re-attesting that content under the dispatcher would be
laundering, not repair, so the dispatch ceremony (a fresh --model/--tier) is the sanctioned
path for those cases instead.
NOOP (exit 0): the pair already stands under an accepted label authority — no label provenance
to repair. This verb does not check claim liveness or establish current review authority;
it cannot renew a released dispatch. Review verdicts still check the live review claim family.

--dry-run reads the PR and its label timeline, prints what would be removed and re-applied,
         and writes nothing.

Exit: 0 ok/noop · 3 disabled · 4 rate-limited · 5 refused · 6 unverifiable.`
