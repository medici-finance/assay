package main

const rootLong = `deskdecision — the decision-issue gate.

  deskdecision ensure <brief-file> [--repo <owner/name>] [--at creation|start|spec]
                      [--held] [--dry-run] [--as <role>]
  deskdecision --version

ensure files ONE self-contained decision issue for a 'gate: human' brief, unless
the brief already has one: its frontmatter 'decision-issue: <N>' (read, never
written), or an issue in any state whose body carries the marker
'<!-- decision-gate: <id> -->' or the legacy '<!-- needs-decision: <id> -->'.
It is the port of the repo-local helper tools/decision-issue.sh, and both use
the same title and markers, so either finds the other's issue. This port's body
prints the whole reply a ruling needs, the Ruling-Subject line included.

Exit codes:
  0  ok              — not-gated, not-needed, deferred, exists, created or dry-run
  4  rate-limited    — the write budget refused the filing; nothing was filed
  5  refused         — the brief or the command line is malformed
  6  could-not-check — a lookup or the filing failed; nothing is created on a
                       lookup that could not be completed`

const ensureLong = `Files the decision issue for a 'gate: human' brief, once.

Order: the brief's own checks (gate, board row, decision-trigger against --at,
spec ripeness) run first and read no credential; then every existing-record
lookup; then the body is composed and checked for self-containment (no links or
URLs); then — unless --dry-run — the issue is filed and labelled needs-decision
when that label exists on the repo (filed unlabelled with a notice when it does
not).

A brief that already has an issue reports it and files nothing. When that issue
is open and prints no usable Ruling-Subject line (it was filed before the line
was printed), --dry-run also prints the two-line reply on stderr, derived from
the brief as it reads now. When the decision text on the issue differs from the
brief, it says so and prints no reply.

--repo defaults to the working directory's origin remote. --at names the calling
stage (default start); a brief whose decision-trigger is a later stage is
deferred. --held files for a brief whose board row already reads done (the
decision-gate hold refused a change to it). --as names the role whose credential
performs the reads and the filing (default: the dispatcher role).`
