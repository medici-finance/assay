package main

import "github.com/medici-finance/assay/rebuild/internal/claimref"

var usage = `deskclaim-ref — the GitHub-durable, cross-machine dispatch claim (pure-Go port of
tools/dispatch-claim.sh; the only claim path that runs native on Windows).

USAGE:
  deskclaim-ref acquire  <id> [--repo O/R] [--owner O] [--branch B]
  deskclaim-ref progress <id> [--repo O/R] [--owner O] --branch B
  deskclaim-ref release  <id> [--repo O/R] [--owner O]
  deskclaim-ref steal    <id> --reason "<why>" [--repo O/R] [--owner O]
  deskclaim-ref show     <id> [--repo O/R]
  deskclaim-ref list          [--repo O/R]
  deskclaim-ref --version

<id> is the claim key: <repo>--<stream>--<NN> or <repo>--issue-<NN>. The <repo> prefix is
MANDATORY — a bare stream name cross-locks another repo's stream.

A value flag takes "--flag value" or "--flag=value". A missing or empty value, one made only
of whitespace, or another "--" option where the value belongs, is refused (exit 5). A
"--perf-*" flag also refuses a missing value or a "--" option in its place, but an empty
value there clears the inherited performance value. "--branch -" records a branchless
claim (a detached review or verify home).

The forge credential is read from --token-file <0600 file> when given, else GH_TOKEN /
GITHUB_TOKEN / GITLAB_TOKEN. The forge (github/gitlab) resolves from ASSAY_REPO_FORGES or the
origin remote host; every forge call is an in-process git-smart-HTTP request (no gh/glab CLI).

acquire   take the claim if free; reclaim it if the holder is past its TTL; refuse (exit 5)
          if a live holder owns it. Review dispatch supplies --review-run <dispatch ref>
          to bind its checkout to this acquisition and subsequent progress.
progress  advance an acquired claim to state=dispatched (TTL 20m -> 120m).
release   delete the caller-owned claim at the revision read. A missing claim is a no-op.
          A different or unidentified owner is refused (exit 5). The owner defaults to
          DESK_SESSION, then CLAUDE_SESSION_ID. Legacy ownerless claims require an explicit
          takeover or an expired lease before another worker can acquire them.
steal     forcibly take the claim, recording --reason in the replacement — an auditable
          takeover, not a hand-delete. If you reclaimed an unlaunched lease, run
          deskclaim-ref release <id> --repo O/R --token-file FILE in the same DESK_SESSION,
          then rerun the original deskdispatch command with its normal admission flags.
show      print the claim's holder/state/branch/age, or FREE. A claim still at state=claimed
          past CLAIMED_TTL_MIN (default 20m) carries a trailing PREPARED-NOT-LAUNCHED note:
          its dispatch was prepared and never progressed, so no agent is known to run behind it.
list      show every dispatch claim in the repo, with the same note. A claim ref that cannot
          be read is named on stderr as could-not-check (ref + cause) and the rest are still
          listed; that partial listing exits 7. Removing or repairing a bad ref is a
          maintainer act — this tool never deletes it.

CLAIM STORE. Where the claims are kept is resolved from the roster, never chosen here — no
flag selects a store. Roster keys:
  ASSAY_CLAIM_STORE        file | service (one value for the cell, or owner/name=<store> entries)
  ASSAY_CLAIM_DIR          the file store's directory (absolute; default <config home>/dispatch-claims)
  ASSAY_CLAIM_SINGLE_HOST  yes — the declaration that this cell dispatches from this host only
An unknown value — forge-ref included — is refused (exit 6) printing the two valid
values, and a shipped store that cannot be used is refused (exit 6), never replaced by
another. The file and service stores are not shipped in this build yet: setting either
is accepted and ignored until the release that ships it — claims stay in the legacy
forge-ref store and every run prints a NOTICE naming the configured store and that
release. Unset, claims resolve to the legacy forge-ref store, and every run prints:
  ` + claimref.LegacyNotice + `

Exit codes (deskkit contract): 0 ok/acquired · 5 refused (a live holder owns it) ·
6 unverifiable (a claim we could not read or write — NEVER "assume free") ·
7 partial (list only: some claims listed, some refs unreadable — incomplete, never idle).`
