package main

const usage = `deskfile — filing gate: mandatory dedupe, class-issue attach, per-pass budget.

USAGE:
  deskfile new    -R <owner/repo> --title <t> --body-file <f> [--label ...] [--raised-by <role>]
                  [--to <role>] [--force-new --reason <r>]
                  [--for-pr <owner/repo>#<N> [--brief <id>]]
  deskfile attach -R <owner/repo> --to <N> --body-file <f> [--kind issue|mr]
  deskfile check  -R <owner/repo> --title <t>
  deskfile --version

new    — file a new issue. Runs a dedupe search against the repo's OPEN issues first: if a
         candidate scores at/above the match threshold it REFUSES (exit 5) and prints the
         exact ` + "`attach`" + ` command for the top candidate. A search API failure fails CLOSED
         (exit 6) — minting a possibly-duplicate issue is the expensive direction. The
         escape hatch is --force-new --reason <r>, which bypasses the search and is
         audit-logged. A session may file at most 3 new issues per repo per rolling 24h
         (exit 4 over); attach comments are never budgeted. The budget is charged to the
         FILING agent's own session tag ($DESK_SESSION ahead of the harness session id a
         dispatched agent inherits), so each agent in a fan-out has its own 3.

         WORKFLOW-BOUND FILINGS: --for-pr <owner/repo>#<N> [--brief <id>] files an issue
         that a review or verification of open change request N requires. It is NOT counted
         against the per-session budget above. The PR must be open, and --brief (or, when
         omitted, the PR's own brief, if any) must resolve to a brief file that is the PR's
         brief; otherwise the filing is REFUSED (exit 5; an unreadable PR or brief exits 6).
         --brief without --for-pr, --force-file with --for-pr, and a -R other than the PR's
         own repository are refused (exit 5). A PR with an Authors: trailer needs --brief
         naming a brief whose file its diff touches; a qualified --brief needs the brief file
         to carry a frontmatter brief: id, and a malformed frontmatter id is refused.
         --for-pr does NOT bind the filer to the PR — any session may name any open PR. The
         bound is the counting instead: a per-role, per-PR cap (knob
         issue.file.bound_per_pr over issue.file.window; 0 = off, the default), where the
         role is the one whose App token the session mints (selected by its desk loop,
         DESK_LOOP), never --raised-by, --to or a per-role cap override; an unresolvable role
         exits 6. The cap is read from the environment
         (ASSAY_DESK_ISSUE_FILE_BOUND_PER_PR[__<ROLE>]) and the defaults only, and every
         bound audit line records the cap in force and its source. The per-PR outward-write
         tier still charges every bound filing, twice (the filing and its back-link). The
         fixed repo-wide ceiling (20 writes per hour) does NOT count them: bound filings,
         their back-links and attach --kind mr replies (audit verb attach-pr) are counted
         by their own larger runaway backstop, the write.bound.repo_hour knob
         (ASSAY_DESK_WRITE_BOUND_REPO_HOUR; default 60 per repo per hour; never off), whose
         value and source are on every such audit line. Unbound filings keep the fixed
         ceiling. Each bound filing is its own audit verb (new-bound) naming
         the PR, role and brief. Over the cap: exit 4 with a retry-after. After filing, a
         back-link comment is posted on the PR; if it cannot be confirmed the issue still
         stands and the command exits 6 naming the URL — do not re-file.

         --raised-by <role> stamps the provenance label raised-by:<role> so the by-desk
         issue metric can attribute the filing. The role vocabulary is DERIVED from the
         roster's role-bindings (the role= prefixes on ASSAY_TRUSTED_BOT_SLUGS) — an
         unbound role is REFUSED (exit 5) with the bound set named. Everything else about
         the stamp degrades rather than blocks: omit the flag, or have the label not exist
         on the repo, or fail to check whether it exists, and the issue is still filed —
         UNSTAMPED, with a NOTICE, and its provenance reads as UNKNOWN. Unknown is the
         absence of an answer, never "human-raised". Each outcome is distinguished on the
         audit line (raised-by=<role> | UNSTAMPED:not-requested | UNSTAMPED:label-missing |
         UNSTAMPED:could-not-check). The raised-by:* labels are not forge defaults and
         deskfile does not create them; the NOTICE prints the one-off create command for
         the repo's forge (gh label create on GitHub, glab label create on GitLab).

         --to <role> ADDRESSES the issue to a desk: it stamps the label to:<role> so that
         desk's own sweep (fanoutloop / issueboard) leads with the issue, turning a typed
         "tell the-desk…" relay into a durable, forge-visible message. It takes the SAME
         role vocabulary as --raised-by (one resolver, two flags) — an unbound role is
         REFUSED (exit 5) — and degrades the same way when the to:<role> label does not yet
         exist on the repo (filed UNADDRESSED, a NOTICE prints the one-off forge-selected
         label create). Omitting --to is the normal case and is SILENT. The audit line records
         to=<role> or to=UNADDRESSED:<reason>. CAUTION: on the new subcommand, --to takes a
         ROLE; on the attach subcommand (below), --to takes an issue NUMBER — same token,
         two meanings by subcommand.

         BLOCKER-EVIDENCE GATE: a new filing labelled needs-decision, help wanted or
         question is a blocker claim and is REFUSED (exit 5) unless its body carries an
         "### Evidence" heading followed by a fenced block (the verbatim output of a command
         run this tick). human-only is NOT in the set (an act, not a claim — it has its own
         gate, below) and attach is unaffected. The refusal takes the audited
         --force-new --reason bypass.

         HUMAN-ONLY ACT GATE: a new filing that hands the driver an act — labelled
         human-only, or with a body whose first non-blank line opens with
         BLOCKED-ON-HUMAN — is REFUSED
         (exit 5) unless its body carries the act in runnable form: a fenced block whose
         info string is sh (runs top to bottom) or url (one URL plus the field values, for
         a browser step), closed and non-empty. That is the Act block the ask-decision
         skill defines. --force-new --reason is the only bypass, and the audit line of a
         bypassed filing carries act-gate=bypassed:force-new. attach is unaffected.
         The flag is not scoped to one gate: one --force-new --reason waives the dedupe
         search, the blocker-evidence gate, the fork-test gate (on a needs-decision
         filing) AND this act gate together. A pure ruling with
         no act to run is not a hand-off: file it under needs-decision with its Evidence,
         not with a body led by BLOCKED-ON-HUMAN or the human-only label.

         CORRECTION CAPTURE: --correction "<the human's message>" switches new into skill-bug
         composition mode. With --label skill-bug --section "<skill+section>" --reading
         "<what the skill should have said>", the tool composes the title and body from this
         session's last receipt (deskack) — receipt line, correction
         verbatim, $DESK_LOOP, skill+section, reading. --title/--body-file are composed, not
         passed. With no receipt in the last 30m it REFUSES (exit 5): a correction with
         nothing to correct is not a skill-bug.

attach — post an observation as a comment on issue N (a class issue or duplicate target).
         Never budgeted by the per-session rate; an attach to a change request (--kind mr) is
         held by the PR-bound backstop above (exit 4 over), never by the fixed ceiling. Refuses (exit 5) if N is CLOSED, with reopen-or-new guidance.
         --kind states WHICH object N names: issue (the default — attach is an observation
         on an issue) or mr (pr is accepted as an alias). It matters on GitLab, where
         issues and merge requests are numbered in SEPARATE sequences and #N and !N
         routinely both exist: the kind selects the object the state check reads and the
         note is posted to. On GitHub (one number sequence) the kind is only validated
         against what N is — asking for an issue at a pull request's number is refused
         (exit 6), never posted to the other kind. An unknown kind is refused (exit 5).

check  — dry-run dedupe: prints candidates and exits 0/5 the same as ` + "`new`" + ` would, but
         writes nothing. The verb skills embed in authoring loops.

The body is read from --body-file only (no stdin/inline), capped at 16 KiB, and secret-
scanned; there is no override flag. <owner/repo> must be in the desk-tools repo set
(deskkit.allowedRepos — deskfile adds no list of its own).

FORGE: every verb runs through the typed forge backend the resolver picks for the repo
(the roster's ASSAY_REPO_FORGES binding, else an unambiguous origin host) — GitHub AND
GitLab are both served; nothing shells gh or glab. A repo whose forge cannot be resolved
is a could-not-check REFUSAL (exit 6) naming the configuration that would resolve it,
never an assumed GitHub. Do not substitute a bare glab/gh call on any forge: it bypasses
this tool's dedupe/stamp/budget gates.

Exit: 0 ok/noop · 3 disabled · 4 rate-limited · 5 refused · 6 unverifiable.

DIAGNOSTICS: DESK_TRACE=1 (or a global --trace, any position) prints the full cause
chain, every child process with its command line, exit status and elapsed time, and the
failing child's stderr in full. Credentials are redacted. With it off, output is
unchanged. See tools/desk/README.md, "Diagnostics — DESK_TRACE".`
