package main

const usage = `deskroster — self-declared open-work → session roster (out-of-git).

Each desk session declares what it's working on; list joins the roster with
live GitHub PR state and dispatch claims for a full "who owns what" view.

USAGE:
  deskroster set   --repo R --pr N --what "..." [--role "..."] [--session NAME]
  deskroster set   --role LOOP --width N
  deskroster drop  --repo R --pr N [--session NAME]
  deskroster list
  deskroster mine  [--session NAME]
  deskroster width --role LOOP [--verbose]
  deskroster capacity --role LOOP --repo R[,R...] [--in-flight N] [--depth N] [--held N] [--continuation N]
  deskroster repos [--scope write|scan|topology|roots|all]
  deskroster apps
  deskroster preflight --role R [--root DIR] [--repo OWNER/NAME] [--remote NAME] [--branch NAME]
  deskroster liveness --repo OWNER/NAME
  deskroster --version

"width" is the agent-pool size of one desk LOOP — how many subagents that window
runs concurrently. It is the knob the coordinator moves when "deskboard throughput"
names a stage as the bottleneck, and the value that loop re-reads every tick.
Widths are bounded: a width the role's write budget or the shared App token's
concurrency ceiling cannot carry is REFUSED (exit 5) naming the maximum it will
accept, and a tripped circuit breaker pins the width at what is already in flight
until it clears. Widening is never a way to buy budget.

"capacity" is the READ-ONLY landing-capacity view: for each repo it reads the meters the
loop's landing write is gated by (the gate's own plan, never a copied cap), and prints each
meter's use, the remaining writes, the in-flight reservations, the further items that fit
and, with --depth, advice bounded by the actionable depth, that capacity and the roster
maximum. It is dated and scoped to this host's audit ledger; the forge's own quota and
other hosts' writes are printed as unknown. An exhausted or unreadable meter never reads
as spare capacity, held or continuation work is never a dispatch lane, and the view
changes no width and no limit. An unreadable meter exits 6.

A set width DECAYS: it is honoured for one hour and then the loop reads its shipped
default again, so a coordinator that died cannot leave a pool permanently wide.
Defaults live in ONE place (internal/deskkit/width.go) — the skill bodies point at
that table rather than stating a number that could drift from it.

"repos --scope roots" prints the configured board-root map: DESK_ROOTS replaces
the compiled defaults, with malformed or disallowed entries refused before output.
"topology" stays the compiled inventory; "all" retains write, scan and topology.

"repos" and "apps" PRINT THE LIVE SETS the tools actually use, so a skill, a
runbook or a session can READ them instead of carrying its own list. Carrying a
list is the defect: the desk skills' repo rosters had drifted from the tools' set
in BOTH directions (#258) — naming repos the tools refuse to act on (phantom
coverage) while omitting one they do (a monitoring blind spot). A list you print
cannot drift from the list you enforce.

preflight is the OPERATING-ENVELOPE check, run BEFORE any work is claimed:
five three-state checks (cold token mint, App scopes vs the role's duties, a
read-only write-transport probe, commit identity, declared sibling checkouts),
each with a named remediation. Red = could-not-run for the whole pass: one line,
exit 6, nothing claimed. "deskroster preflight --help" exits 0.

"liveness" is a read-only NOTICE surface: it asks GitHub what it CURRENTLY says about
every trusted login the roster configures (Humans, Bless, Bots) and prints a NOTICE for
each one that is not exactly what the roster expects (deleted, renamed, reclaimed,
unpinned). It never gates and never changes TrustedAuthor/TrustedHumanAuthor/Blessed's
verdict — see tools/desk/README.md's "Roster liveness" section. GitHub-only in this
version; a non-GitHub-backed --repo prints one explicit line rather than skipping silently.

Session resolution: --session flag → $DESK_SESSION → $CLAUDE_SESSION_ID.
An explicit --session always wins over an inherited environment variable.
Unresolvable → exit 6 (never guess a session identity).

Storage (out-of-git, machine-local): ~/.config/assay/roster/<session>.json

Exit: 0 ok/noop · 3 disabled · 4 rate-limited · 5 refused · 6 unverifiable.`

const livenessUsage = `deskroster liveness --repo OWNER/NAME

Read-only: asks the repo's own forge what it CURRENTLY says about every trusted
login the roster configures — on GitHub: Humans, Bless, Bots; on GitLab: the
forge-qualified bot/service-account identities (Config.BotIdents) — and prints a
NOTICE line for each one that is not exactly what the roster expects (deleted,
renamed, reclaimed, suspended, or unpinned). It never gates, never auto-revokes, and
never changes TrustedAuthor/TrustedHumanAuthor's verdict — see the roster liveness
section of tools/desk/README.md. GitHub and GitLab are supported; any other forge
prints a could-not-check NOTICE naming the gap.`

const preflightUsage = `deskroster preflight — desk operating-envelope check, run BEFORE any work is claimed.

USAGE:
  deskroster preflight --role <role> [--root <dir>] [--repo <owner/name>]
                       [--remote <name>] [--branch <name>] [--claimed-brief <id>] [--verbose]

Runs six checks, each answering checked-clean / checked-failed / could-not-check
/ not-applicable with a NAMED remediation:

  token-mint-cold        a credential is obtainable from a FRESH scrubbed process:
                         GitHub mints an App token; GitLab verifies the PAT custody
                         path read-only (it does NOT rotate)                       (#794 #567 #655)
  app-scopes-vs-duties   the installation's grant covers the role's duties; on a
                         GitLab-forge repo this GitHub-grant read does not apply and
                         is not-applicable (confirm PAT scopes at the group's Access
                         Tokens page) — it does NOT redden the envelope            (#571 #655 #671)
  write-transport        a READ-ONLY probe of the role's landing path             (#823)
  commit-identity        the commit email carries the BOT USER id, not the App id (#638)
  sibling-checkouts      the checkouts the QUEUED briefs declare are present      (#679 #661)
  ambient-identity       no usable ambient human gh identity is the clean state
                         (gh not logged in with no stored credential readable by
                         gh auth token, a 401 on /user, or an App token's 403); a
                         stored credential behind "not logged in" is could-not-check;
                         a HUMAN login is a non-blocking WARNING NOTICE (a fall-through
                         would act as that human); a bot/App slug is checked-failed;
                         and the origin credential helper resolves to the minted App
                         token. Not-applicable on a GitLab-forge repo       (#1527 #1798)

Sibling checkouts resolve through the configured roots (DESK_ROOTS / topology),
not a flat ../<repo>; at boot an absent sibling is a NOTICE, and only a brief
named by --claimed-brief turns its own absent sibling into a hard failure (#661).

A NOTICE (an absent unclaimed sibling, a human ambient login) never blocks the
pass; it rides the summary line as "· NOTICE <check>: …".

A checked-failed or could-not-check result is COULD-NOT-RUN for the whole pass:
one summary line, exit 6. The desk stops — it does not claim work, burn a pass,
or file an issue about its own envelope (those issues already exist; the refs
above are them). A not-applicable check does NOT block the pass and is surfaced
on its own line rather than counted as checked-clean.

A probe REJECTION is a STOP. It is never retried under another identity
(AGENTS.md, "Scope rejections") and this verb offers no way to.

Exit: 0 all checked-clean · 3 disabled · 5 refused (bad flags) · 6 preflight red.`
