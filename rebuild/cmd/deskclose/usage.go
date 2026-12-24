package main

const usage = `deskclose — close issues/PRs only as propagation of a human-authorized event.

USAGE:
  deskclose duplicate      -R <owner/repo> <item> --of <ref> --mined <summary> [--kind K] [--of-kind K]
  deskclose superseded     -R <owner/repo> <item> --by <ref> [--kind K] [--by-kind K] [--dispute <reason>]
      A worker proposes. A reviewer confirms or disputes the last visible proposal
      from the worker login and numeric account ID pinned in the roster.
  deskclose review-request -R <owner/repo> <item> [--kind K]
  deskclose manifest       -R <owner/repo> --file <manifest.yaml> [--resume-from <N>]
                                                                 [--max-wait <dur>]
      manifest is the documented human-ruled BATCH lane — many items, one recorded
      ruling, one digest-bound authorization: the human's own ruling comment IS the
      manifest's authorized-by, and its digest binds it to exactly the rows they saw.
  deskclose self-withdraw  -R <owner/repo> <item> --because {superseded|abandoned}
                                                  [--by <ref>] [--kind K]
      the authoring App closes its OWN DRAFT — pinned by login AND roster bot id;
      no ruling, no disposition record; --because superseded requires --by (recorded,
      not verified), --because abandoned refuses it. Not a draft → refused; another
      author → refused; needs-decision (or older decision-needed) → refused.
  deskclose verify-gate-refire -R <owner/repo> <item> --reason <text> [--kind K]
      the VERIFIER session reopens, comments on, and re-closes a CLOSED issue carrying
      the verify-gate label, so its close event fires again. Any other role → refused
      by name; no verify-gate label → refused; a change → refused; already open →
      no-op. NOT the human sign-off: a bot's close of a verify-gate issue is reopened
      by the repository's verify-gate close workflow, whatever this lane decides.
  deskclose triage         -R <owner/repo> <item> --disposition not-planned
                                                  [--tracker <ref>] [--kind K]
  deskclose triage         -R <owner/repo> <item> --disposition human-decided
                                                  --decision <url> --tracker <ref> [--kind K]
      the intake front door's "close, no fix PR" exit for an ISSUE. Each disposition
      authorizes on an artifact deskclose FETCHES and VERIFIES, never a caller flag:
      --disposition not-planned closes only on a ` + "`" + triageMarker + "`" + ` marker
      comment ON the issue authored by a roster-trusted account and not minimized (a
      bare marker string, a minimized one, or one by an untrusted author does NOT
      authorize). --disposition human-decided closes only on the human's OWN ruling
      comment on the issue (--decision <url>: a GitHub #issuecomment-<id> permalink or a
      GitLab #note_<id> link, on the forge, host and project serving the issue), fetched
      and its author verified as the blessing authority — a blanket ruling grant never
      stands in for it. --tracker is
      never authority: when given it must name an EXISTING item (verified by a read),
      and it is required for human-decided (the close NAMES the continuing work). A
      queued decision requires an unedited human choice of an offered option. The
      command adds and confirms human-decided, then removes needs-decision (and the
      older decision-needed spelling) before closing. not-planned refuses every
      decision label. PRs are refused; an
      already-closed issue is a no-op.
  deskclose --version

Every mode accepts --dry-run (validate + read the remote, write nothing) and
--rulings <path> (where to read R-1 from; the SIGN-OFF URL in it is fetched and
verified either way, so this flag cannot manufacture authority).

TYPED ITEM REFERENCES. <item> and every <ref> take a number that may STATE which
kind of object it names:

  N        #N        owner/repo#N       kind unstated — the forge resolves it
  !N       owner/repo!N                 a merge request / pull request
  <web URL>                             the kind the URL's own path states
                                        (…/issues/N, …/pull/N, …/-/merge_requests/N)

The # sigil is neutral, not "an issue": on a forge with ONE number sequence (GitHub)
it is the ordinary way to write a pull-request reference, and it keeps that meaning
here. Where a project numbers issues and merge requests SEPARATELY (GitLab), a bare
number can name two different objects, and reading it would be a guess — so it stays
a could-not-check refusal, and the kind is stated instead: ! for a change, or the
kind flag for either. --kind applies to <item>; --of-kind and --by-kind apply to the
target of that mode. K is issue or mr (pr is an alias of mr). A sigil and a kind flag
that disagree are refused, never resolved in favour of one of them.

DISPOSITION RECORDS. A pull-request target must already carry a machine-readable
disposition record (deskdisposition: the disposition:<verdict> label plus the
<!-- desk-disposition v1 --> marker comment). deskclose READS that record through
` + "`deskdisposition read --json`" + ` — it does not re-derive the verdict and does not
parse the marker itself. NEEDS-REBASE means live work and is refused; a record whose
Evidence names a different item than the caller declared is refused; an unreadable
record is could-not-check and is refused.

Exit: 0 ok/noop · 3 disabled · 4 rate-limited · 5 refused · 6 unverifiable.`
