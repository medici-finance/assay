<!-- GENERATED from plugins/assay/references/desk-shell.md by deskinstall --harness cursor. Do not edit. -->
# Desk-shell mechanics

<!-- assay:harnesslint non-matrix-reference — harness-neutral shell/transport mechanics, not a per-harness capability binding; the capability-to-mechanism matrix and the per-skill degradation cells live in claude-code.md, codex.md and cursor.md -->

Shell and transport mechanics every desk role re-derives from a refusal — how a session
addresses a repo across tool calls, keeps its work isolated, stamps its commits, carries
its loop and session markers, authenticates a fetch or push, asks which repositories
its role can reach, and runs a forge CLI call as its role. None of it is judgment; all of it is the same handful of mechanics,
so it lives here once instead of being rediscovered per session.

This is the fourth file in this bundle's `references/` directory and the first that is not a
per-harness capability binding: [`claude-code.md`](./claude-code.md),
[`codex.md`](./codex.md) and [`cursor.md`](./cursor.md) each bind the neutral
`capability:<name>` vocabulary to one harness, whereas this file is harness-neutral — shell,
git, and desk-tooling mechanics that hold on any harness. The directory's purpose is not
narrowed by it. Where a neutral `capability:<name>` already names a mechanism, this file uses
that vocabulary and names a harness only where the mechanism genuinely is harness-specific.

**House values never appear in this file.** Account slugs and bot user ids, absolute checkout
paths, the roster/config path, the stream-root map, the cell name and comms gateway address, and the
driver's name are all deferred to
the consuming project's own house-rules doc (`CLAUDE.md`) — this reference states the mechanism
and the shape, never a concrete value. That deferral is the whole point of the file: one neutral
reference the dispatch kit loads, with the values resolved by the project layer.

## One call, one chain

**Mechanism.** A session's working directory is not guaranteed to persist between tool calls —
each call may start a fresh shell. So every repo-touching command is either a single
`cd <absolute-path> && …` chain, or uses the tool's own `-C <absolute-path>` flag. A bare `cd`
on its own line, or a relative path that assumes the previous call left you in the right
directory, is a bug waiting for the next call.

**Signal.** A command that "worked last call" now runs somewhere else: `fatal: not a git
repository (or any of the parent directories)`, an edit that lands in the wrong tree, or a
guard refusal because you were addressing the shared checkout without meaning to.

**Correct form.** `git -C /abs/path status`, or `cd /abs/path && <command>`. Always an
absolute path; never a bare `cd`; never a relative path spanning two calls.

## Workspace isolation, and content-triggered write-guard refusals

**Mechanism.** Work in your own worktree, never a shared checkout. A write guard refuses
mutations aimed at a shared checkout — and it can refuse on the *text* of a command, not only
its literal target: a board-writing tool named on the command line, or a shared path appearing
inside a heredoc body, can trip the guard even when the real write is somewhere else entirely.

**Signal.** A guard block that names the shared path or the token it matched and refuses to
run the command — including cases where the command's actual target was outside the shared
checkout and only the *wording* matched.

**Correct form.** Reach the write a different way, not a different shell form of the same
write: use your harness's file-write capability, or an absolute target outside the shared
checkout. Rephrasing the same shared write as a second shell incantation to slip past the
match is routing around the guard. A guard refusal is a STOP — quote it verbatim and escalate;
never evade it.

## Commit identity

**Mechanism.** Role identity is supplied inline, per commit, with `-c user.name` and
`-c user.email` on the `git commit` invocation. A repo-level identity write (`git config
user.*`) inside a **linked worktree** does not stay local to that worktree — it lands in the
**shared** config and changes the identity of every other worktree on that checkout. A bot's
noreply email is keyed to the bot's **user id** (the numeric id read from the hosting forge's
users API for the `<slug>[bot]` account), not to the App id — the two are different numbers,
and building the address from the App id mis-attributes the commit.

**Signal.** Commits authored by the wrong identity; a sibling worktree's author silently
changed after you ran `git config` in yours; a noreply address the forge does not link back to
the bot account.

Inline identity changes who the commit says wrote it, not what signs it. On a host whose git
config sets `commit.gpgsign=true`, a bot-authored commit is signed with whatever key that
config names, usually the operator's own. Pass `-c commit.gpgsign=false` on every commit,
merge commits included, unless the role's App has a signing key of its own that this worktree
is configured to use.

**Correct form.** Stamp every commit, and every merge that can create one, inline:

```
git -C /abs/worktree \
  -c user.name='<role-bot-name>' \
  -c user.email='<bot-user-id>+<slug>[bot]@users.noreply.github.com' \
  -c commit.gpgsign=false \
  commit -m '<message>'

git -C /abs/worktree \
  -c user.name='<role-bot-name>' \
  -c user.email='<bot-user-id>+<slug>[bot]@users.noreply.github.com' \
  -c commit.gpgsign=false \
  merge origin/main
```

Never `git config user.*` in a linked worktree. The concrete bot name and user id are house
values — they resolve from the project's house-rules doc, not from here.

## Verifier Git environment

**Mechanism.** A verifier run is launched with a declared Git environment:
`GIT_CONFIG_GLOBAL` names a fixed, include-free file (the null device),
`GIT_CONFIG_NOSYSTEM=1`, injected configuration is off (`GIT_CONFIG_COUNT=0`) and
`GIT_TERMINAL_PROMPT=0`. Every other `GIT_*` variable, whatever its name, and `SSH_ASKPASS`
are removed from the inherited environment: a list of named variables leaves the rest open
(`GIT_OBJECT_DIRECTORY`, `GIT_INDEX_FILE` or `GIT_NAMESPACE` redirect what a read resolves,
`GIT_SSH` or `GIT_EXEC_PATH` put an operator program on the transport path,
`GIT_SSL_NO_VERIFY` turns TLS verification off). They are removed, never set empty: an empty
`GIT_CONFIG` makes `git config` report present keys as absent and refuse `--worktree` writes.
`verifyloop` applies this environment to the runner it spawns, to every Verify row it runs and
to its own Git calls, the Evidence landing's commit steps and pre-push hook included;
`deskdispatch --kit verifier` prints the same `unset` and `export` lines in the verifier
prompt. The operator's global and system configuration, and any `includeIf` rule
they carry, never reach a verifier run. The verifier home's identity, credential helper and
remote keys are written into the clone's own config (`deskwt` role-init uses
`git config --worktree`), never through an `include.path` file.

The repository-authority reader that `statusgen --lint --acceptance-forge` and the outcome
landing use stays strict. It refuses any include that may affect authority (a `remote`, `url`
or `extensions` section) as could-not-check. The declared environment changes what the reader
is given, not what it accepts: with the keys inline and the operator configuration out of
scope, nothing is left for it to refuse.

**Signal.** A protected-table lint in the verifier lane reports
`could-not-check repository authority: ... an include may affect authority` while the same
lint on a CI runner passes. An operator `includeIf` that matches the verifier clone, or an
`include.path` file in the clone that carries `remote.*` keys, is in scope.

**Correct form.** Start the verifier shell with the declared environment before any Verify
row:

```
for v in $(env | sed -n 's/^\([Gg][Ii][Tt]_[A-Za-z0-9_]*\)=.*/\1/p') SSH_ASKPASS; do unset "$v"; done
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_COUNT=0 GIT_TERMINAL_PROMPT=0
```

Write the home's keys inline (`git -C <home> config --worktree <key> <value>`). If an
authority read still reports could-not-check, report it as observed. Never retry by stripping
or rewriting Git configuration, and never relax the reader.

## Loop and session markers

**Mechanism.** The loop-role marker and the session marker are read from the environment by the
desk verbs that need them. Because a fresh shell may back each tool call, they must be exported
in the **same** shell — the same `&&` chain, or the same tool call — as the verb that reads
them. An export in a previous call is already gone.

**Signal.** A desk verb refuses with an empty-marker complaint — no session marker set, or the
loop-role marker unset — even though "it was exported earlier."

**Correct form.** Export the markers alongside the verb in one chain:

```
export DESK_SESSION='<session-id>' && export <LOOP_ROLE_MARKER>='<role>' && <desk-verb> …
```

The concrete marker names and values are the project's config; the invariant is that the export
and the verb share a shell.

## Scratch files

**Mechanism.** A per-invocation scratch file — a body for `deskpr create`/`deskreply`, a JSON
snapshot passed between two verbs — is minted fresh on every invocation, never a fixed path in
a shared scratch directory. A fixed name is a race: two concurrent sessions (or two parallel
workers sharing one scratch dir) converging on the same path can each overwrite the other's
file, so the loser posts — or plans against — the OTHER session's content. The mechanism this
name resolves to is platform-specific but the property (unique, private, collision-proof) is
not: unix/POSIX shells use `mktemp` (`mktemp "${TMPDIR:-/tmp}/name.XXXXXX"` — the explicit
template argument is portable across BSD and GNU `mktemp`), PowerShell uses
`New-TemporaryFile`, and Go code uses `os.CreateTemp("", "name-*")`. All three create the file
with an exclusive/atomic open and hand back the name that won, so no `$$`/date/session suffix
can alias it.

**Signal.** Two sessions' writes interleaved in one file; a body or plan carrying content that
does not match what this session intended to write; a scratch directory that never empties
because nothing owns cleanup of a fixed name.

**Correct form.** Mint the file where the step runs, immediately before use — never a path
composed ahead of time and handed across a call boundary:

```
BODY=$(mktemp "${TMPDIR:-/tmp}/pr-body.XXXXXX")     # unix
$body = New-TemporaryFile                            # PowerShell
f, _ := os.CreateTemp("", "pr-body-*")                # Go
```

A skill body names this mechanism as "a per-invocation scratch file (desk-shell.md §Scratch
files)" rather than spelling `mktemp` as if every adopter's shell has it.

**Dispatched runs.** A unique name stops an overwrite, not a wrong pick: every run of one desk
session inherits the same `TMPDIR`. `deskdispatch` therefore gives each dispatch claim its own
folder, `<TMPDIR>/assay-claim-<uid>/<claim key>/` (no `-<uid>` where the host has no user id),
and names it in the prompt under **Your scratch folder**. A dispatched run writes every body,
decision and workpad file there, passes it by full path, and never chooses a file by how recent
it is. `deskpr`, `deskreply` and `deskfile`, run from a dispatched worktree, refuse a body or
decision file outside it. The folder stays inside `TMPDIR`, so the scratch owner's clean-up
covers it. A claim key byte outside `A-Za-z0-9._-` is written `=XX` in the folder name.

## Managed task scratch

House-cell interactive sessions and cadence passes receive a machine-owned scratch
workspace through `TMPDIR`, `TMP`, and `TEMP`. Use it for unique body files and
disposable output. Keep source changes in the assigned Git worktree. For standalone
bounded commands, `cellctl scratch <cell> run --source <owned-worktree> --task <task>
--session <session> -- <command>` supplies the same lifecycle. Its optional tracked
snapshot and explicit extra inputs have a byte budget; never recursively copy a
working directory with generated history or scratch output into another scratch tree.

The top-level owner waits for every task sharing that scratch, persists required
outcomes/evidence to the existing canonical destination, reads them back, then calls
`cellctl scratch <ASSAY_SCRATCH_CELL> ack --id <ASSAY_SCRATCH_ID>
--receipt <canonical-evidence-reference>` before the final completion message.
A delegated agent never acknowledges its parent's scratch. Resumable work stays
protected. A finished task with no receipt keeps its work dir only through a 24-hour
handoff grace; a sweep then reclaims it, keeping its record, output tail and Git data.
No further required output may be created after ack.
On failures, publish required diagnostics before acknowledgment too; the runtime
retains only its bounded output tail, receipt and result after handoff.

The runtime releases/reclaims scratch on ordinary completion or catchable termination;
restart cleanup requires the execution lease and child-liveness proof. One owner,
`cellctl scratch`, handles dry-run/apply, budgets and conservative recovery. Git
worktrees remain `deskwt`'s responsibility. Unmarked legacy or harness owned
directories are inventory-only; neither names nor age establish deletion authority.
See `docs/cellctl-scratch.md` in the toolkit for flags, retention limits and supported
host paths. Do not add shell deletion hooks to individual roles.

## Config home

**Mechanism.** The desk tools' own config/roster/state directory is the literal path
`~/.config/assay`, where the leading `~/` is expanded via `os.UserHomeDir()`
(`tools/desk/internal/deskkit/appconfig.go`'s `expandHome`) — never `os.UserConfigDir()` and
never `%APPDATA%`. `os.UserHomeDir()` returns `%USERPROFILE%` on Windows, so the SAME literal
path resolves there too, as `%USERPROFILE%\.config\assay` — this is the brief-02 ruling
(`docs/streams/windows-port/portability-audit.md` §Config-home recommendation): keep
`~/.config/assay` unchanged rather than branch on `%APPDATA%`, because it already works on
Windows through the one home-dir resolver and stays a single documented path across every
platform. A skill body that spells this as a bare `~/.config/assay/…` literal is stating the
resolved unix path as if it were POSIX-only, when the mechanism (one `~/`-relative path,
expanded by `os.UserHomeDir()`) already covers Windows.

**Signal.** A step that reads as if it requires a POSIX home directory (`~/...`) when the
actual requirement is only "the config home, resolved by the one `~/`-expansion every
platform shares"; a Windows session unsure whether a `~/.config/assay/HEARTBEAT` instruction
applies to it.

**Correct form.** Name the mechanism, not just the unix-looking literal: "the config home
(desk-shell.md §Config home: `~/.config/assay`, expanded via `os.UserHomeDir()` — resolves to
`%USERPROFILE%\.config\assay` on Windows)" rather than a bare `~/.config/assay` with no
cross-platform note. The literal path is correct on every platform; what a skill body must
stop implying is that the `~/` spelling is a unix-only shell expansion rather than a resolved
Go path.

## HEARTBEAT lease

**Mechanism.** The optional `HEARTBEAT` file in the config home is a dead-man lease: when it
exists and its mtime is older than 24h, every desk verb refuses (STOP-ALL); when it is absent
the feature is off. A progressing cell renews a fresh lease, and only a lapsed lease needs a
human. The renewal is made by the desk tools, never by a desk's own `touch`: when a verb
completes an outward mutating act the forge confirmed (a branch push, a PR create or edit, a
review or comment post, an issue file or attach, an Evidence landing, a ready flip), the same
call that writes the act's audit row re-reads the lease's age and, only if it is still fresh,
sets its mtime to now; the row ends ` | heartbeat=renewed`. A lease already stale at that
moment is left stale (` | heartbeat=stale-not-renewed`), and an absent file is never created.

**Signal.** A session reasoning that because it is alive (ticking, reading the board, minting a
credential, sweeping a quiet queue) the lease should stay fresh; or one about to `touch` the
file itself after a stale-lease refusal.

**Correct form.** Liveness never renews; only a successful outward act does, and the tools do
it. A stale-lease refusal is the lease firing: quote it, stand down, and leave the revival to
the driver (or a cron the driver owns). A desk never creates, touches or deletes `HEARTBEAT`
by hand.

## Role separation: one config home per role window

**A shared config home gives no separation between roles.** Every desk tool reads a role's
App key, `apps.env` and token cache from the App-credential search path (`$ASSAY_CONFIG_HOME`,
then the config home). When one directory holds every role's credential, any window can mint
any role. A coordinator window can then post a reviewer verdict, and a worker can approve its
own change. The loop checks below catch a mistake. They do not stop a session that sets its
own environment.

**Provision.** Give each role window its own `ASSAY_CONFIG_HOME`, with an owner-only mode.
It holds the App key, `apps.env` entry and token cache of each role that a tool run in that
window acts as, and no other role's:

| Window | Role keys in its config home | Why each extra key is there |
|---|---|---|
| `the-desk` | `desk`, plus `worker` or `verifier` if it dispatches those kits | a dispatched agent runs in this window's environment and mints its own kit's role |
| `worker-desk` | `worker`, `desk` | `deskdispatch` takes the claim and the model stamp as `desk`: the dispatcher attests, never the dispatched role |
| `review-desk` (retired name `pr-review-desk`) | `reviewer`, plus `worker` if it runs `deskreply` | a review dispatch claims and stamps as `reviewer` |
| `verify-desk` | `verifier`, `desk` | a verifier dispatch claims as `verifier` and stamps as `desk` |
| `intake-desk` | `issue-loop`, plus `worker` if it runs `deskreply` | `deskreply` posts as `worker` from this window |

Add `verifier` to any window that runs `deskevidence`. A review kit claims and stamps as
`reviewer` wherever it is dispatched, and the table gives `the-desk` no `reviewer` key:
dispatch review kits from `review-desk`. From a `the-desk` home provisioned by this table,
a review dispatch fails closed when it mints the reviewer claim credential. Add a by-name role (`cell-issues`,
`release-runner`, `auditor`) only to the window that uses it. Every extra key is reach that
window keeps over another role. The table is the minimum the tools need today, not a
boundary. Leave no role key in the shared config home itself: the search path always ends
there, so a key left in it is readable from every window. The roster (`roster.env`) stays in
the shared config home; the knob moves only the App-credential files. Each window's launcher
exports both `DESK_LOOP` and that window's `ASSAY_CONFIG_HOME`. Separate config homes under
one OS user still let a determined session read another directory. A separate OS user (or
host) per role is what makes the split a boundary.

**What the tools check (#6069).** The loop-to-role table is the one every desk verb reads:
`the-desk` acts as `desk`, `worker-desk` as `worker`, `review-desk` (or its retired name `pr-review-desk`) as `reviewer`,
`verify-desk` as `verifier`, and `intake-desk` as `issue-loop`.

- `desktoken` refuses, with exit 5, a role that another loop acts as, when `$DESK_LOOP` is
  set, whatever the flags: `desktoken --no-rotate <role> --repo <slug>` is checked too. An
  unknown loop is exit 6. Roles no loop acts as (`cell-issues`,
  `release-runner`, `auditor`, `intake-loop`) are taken by name from any window. An unset
  `$DESK_LOOP` (an operator's shell) is not checked.
- `desktoken --no-rotate <role> --repo <slug> --cross-role "<reason>"` admits a refused mint
  and writes the loop, the role and the reason into the audit row, on every use including a
  cache reuse. `deskreply` posts as `worker` and `deskevidence` always lands as
  `verifier`, so each passes the override itself when called from another loop's window, with
  a reason naming the verb. One exception: in a `verify-desk` window, on a PR the verifier
  App opened, `deskreply` posts as `verifier` and needs no override; if it cannot read the
  PR's author there, it refuses (exit 6). A `verify-desk` window that replies on any other
  PR also needs the `worker` key. `deskdispatch` prints its claim commands with the override when
  the shell that runs them (the dispatching window, or the dispatched agent's loop) does not
  take the role they name.
- `deskpost review`, `deskpost security-review` and `deskpost finish` refuse to post a verdict
  unless `$DESK_LOOP` acts as `reviewer`, before any read or write.

## Authenticated transport

<!-- BEGIN authenticated transport -->

Fetch and push under a role's identity with `deskgit fetch` and `deskgit push`, each in its
role-bound `--as <role>` form. Their flags, output, refusal texts and exit codes are
documented in `tools/desk/README.md` §"Authenticated transport — `--as <role>` (fetch and
push)", not in this file.

`deskgit` binds to the current working directory; it does not accept git's `-C`
option or a repository operand. Select the already-resolved repository directory
before invoking it, in the same shell call. For a worker's board-root refresh:

```bash
(cd "$root" && deskgit fetch --as worker) && fanoutloop plan --root "$root"
```

`root` is an absolute path from the configured board-root inventory. The subshell
keeps the caller's worktree as its working directory after the read. The `&&`
prevents a failed directory selection or fetch from producing a stale plan. Select
the bound role for other desks; never infer supported flags from `git`'s interface.

Never hand-roll the credential-helper recipe these verbs replace: they have no raw fallback,
whatever they exit with. When one refuses or cannot verify a step, fix the cause it names if
that cause is the session's own state (for example, check out a branch instead of working on a
detached HEAD); otherwise stop and escalate.

<!-- END authenticated transport -->

## Which repositories a role can see

**Mechanism.** Whether a push, fetch, or post will work depends on whether the role's App is
installed on the target repository — a coverage question, distinct from whether the credential
is valid. To list the repositories a role's App installations can reach, use
`desktoken coverage <role>` (desk-tools/09). Do not hand-roll a probe, and do not restate that
verb's output shape here — it belongs to that brief.

**Signal.** A push or post fails not on the credential but because the role's App is not
installed where you are aiming it.

**Correct form.** `desktoken coverage <role>`.

## Forge CLI as the role

<!-- BEGIN forge cli as the role -->

**Mechanism.** A desk's only forge credential is its role App's, resolved by
`desktoken --no-rotate <role> --repo <owner/name>`.
`desktoken` prints the PATH of an owner-only custody file on stdout, never the token itself,
and exits 0 ok · 3 disabled · 5 refused · 6 unverifiable. A caller that only needs the
credential's location passes `--no-rotate`. On GitHub the flag changes nothing: the App
credential is minted or reused as before. On a GitLab-resolved repo the form without it ROTATES
the role's credential, so rotation is an explicit act (`desktoken <role> --forge gitlab`), never
a side effect of a read. There the printed file is the role's custody file and the only copy of
its credential: never delete it or treat it as temporary. The desk verbs resolve that same
credential on their own from `$DESK_LOOP` and have no ambient fallback. A bare `gh` call has no
such resolution. It runs as whatever login the local CLI holds, usually a trusted human's
personal one, or fails when there is none. A trusted human on the roster is a person whose
comments and rulings count. That login is not a role credential, and a desk never borrows it,
whether through the CLI's stored login or by reading it with `gh auth token`.

**Prefer a desk verb.** When a desk verb covers the call, use the verb and skip `gh`:
`deskread` for issue, change and comment reads (`deskread --help` lists its kinds),
`deskboard` for board views, and `deskfile`, `deskpr`, `deskreply` and `deskpost` for writes.
Use `gh` only for a call that no verb covers, and then only through the recipe below.

**Correct form.** Run the whole recipe in one shell call (§One call, one chain). It works in
bash and zsh. The role comes from `$DESK_LOOP` and nowhere else: a role named by hand could
differ from the loop's. The `case` arms mirror the compiled loop-to-role table (`loopTokenRoles`
in `tools/desk/internal/deskkit/roletoken.go`, retired loop names included), and a test holds
the two in step. The recipe stops before any `gh` call unless `desktoken` exits 0, prints a
path, and that path names a file holding a token: something other than whitespace. A size
check alone is not enough. A file holding only a newline has a non-zero size but yields an
empty `GH_TOKEN`, and `gh` treats an empty `GH_TOKEN` as unset and runs as the host's stored
login, which is a human's, and exits 0.

```bash
repo='<owner>/<repo>'
case "${DESK_LOOP:-}" in
  the-desk)                 role=desk ;;
  worker-desk|batch-fanout) role=worker ;;
  review-desk|pr-review-desk) role=reviewer ;;
  verify-desk)              role=verifier ;;
  intake-desk|issue-loop)   role=issue-loop ;;
  *)                        role= ;;
esac
if [ -z "$role" ]; then
  printf '%s\n' "desk-auth: refused: \$DESK_LOOP is unset or names no desk role; export this window's loop name in this shell" >&2
  false
elif ! tokfile="$(desktoken --no-rotate "$role" --repo "$repo")"; then
  printf '%s\n' "desk-auth: unauthenticated: role App custody for '$role' is unavailable (desktoken failed; its stderr names the cause)" >&2
  false
elif [ -z "$tokfile" ] || [ ! -f "$tokfile" ] || ! grep -q '[^[:space:]]' "$tokfile"; then
  printf '%s\n' "desk-auth: unauthenticated: role App custody for '$role' is unavailable (desktoken printed no path, or the file is missing, empty or whitespace only)" >&2
  false
else
  GH_TOKEN="$(cat "$tokfile")" gh issue list -R "$repo" --limit 1 --json number
fi
```

Prefix each further `gh` call in the same shell call the same way. Scope `GH_TOKEN` to one
command. Never `export` it, and never leave it set in a long-lived or shared shell. Never print,
echo, copy or log the token or the custody file's contents. Only the path may appear in output.
Never run the recipe under shell tracing (`set -x`, `zsh -x`): a trace prints the expanded
`GH_TOKEN=` assignment.
In PowerShell, set the variable for the one call and remove it afterwards:

```powershell
$tok = (Get-Content -Raw -LiteralPath $tokfile)
if ([string]::IsNullOrWhiteSpace($tok)) { throw "desk-auth: unauthenticated: role App custody for '$role' is unavailable (the file is empty or whitespace only)" }
try { $env:GH_TOKEN = $tok.Trim(); gh issue list -R $repo --limit 1 --json number }
finally { Remove-Item Env:GH_TOKEN -ErrorAction SilentlyContinue; Remove-Variable tok -ErrorAction SilentlyContinue }
```

Before those lines, apply the same checks as the bash form: the `$env:DESK_LOOP` role mapping,
a zero `$LASTEXITCODE` from `desktoken`, and a path that names an existing file. The
`IsNullOrWhiteSpace` test is the value check: never set `GH_TOKEN` from a value that fails it.

**Two failures, two diagnoses.** Keep them apart. A report that merges them sends the repair to
the wrong identity.

- **Desk unauthenticated.** `desktoken` exits non-zero, prints no path, or names a missing or
  empty file, or one holding only whitespace. This is the ONLY desk-authentication failure.
  Report it as `desk-auth: unauthenticated: role App custody for '<role>' is unavailable`,
  with the refusal `desktoken` wrote to stderr, then stop and escalate the custody gap under
  the desk's escalation rules. A token that mints but is refused on the target repository
  is a coverage gap, not a custody one (§Which repositories a role can see).
- **No human CLI login.** `gh auth status` reports no login, or `gh auth token` fails for a
  roster human. That is a fact about the host, not about the desk. Report it, if at all, as
  `no human gh login on this host: not a desk-authentication failure`, and carry on under the
  role token. It matters only for a command the human driver runs as themselves, such as a
  ruling posted from the driver's own account. That is the driver's own path, and the driver
  repairs it.

**Personal OAuth is never the default repair.** Never repair a desk failure by running `gh auth
login` with a person's account, reading a roster human's token, or exporting a personal token.
The repair is the role's custody: the cause `desktoken` names, provisioning the App, its
installation coverage, or `desktoken <role> --fresh` after a permission change. When the session
cannot make that repair, it escalates.

<!-- END forge cli as the role -->

## Cross-desk transport — the comms lane

**Mechanism.** A hand-off to another desk is addressed to that role's LANE at the cell gateway,
through the client verbs `deskcomms send` (payload on stdin; `--to <role>`, `--verb <verb>`,
`--ref <id>` repeatable, `--class routine|sensitive`, `--to-cell <cell>` for the coordinator's
cross-cell sends only), `deskcomms poll --json` (this session's own per-role mailbox, including payloads) and
`deskcomms ack <id>` (moves, never deletes). The sender's `{cell, role}` come from the session
context the launcher exports — the cell marker and the role marker `deskcomms --help` names —
never from an argument: a caller says who a message is FOR, never who it is FROM. The gateway's
loopback address and the per-role signing key are read from the environment variables that same
help text names; their VALUES are the project's cell config (the key file is mode 0600, never
committed). The client preflight (reserved-verb → identity → parse → lane ACL → content scan →
rate limit → mint → submit) calls the same functions the gateway re-runs authoritatively, so a
refusal here is behaviour-identical to the gateway's — and an agent that never runs the client
verb meets the whole stack at the gateway anyway. There is no local-spool fallback: an
unreachable gateway is a refusal, not a queue. New message IDs use hyphenated UUID v4
format so a recipient can quote the ID in a reply without a bare secret-shaped hex run.
Caller-generated correlation/run IDs should use the same UUID format, preserving the
separators end to end. IDs identify messages; they grant no authority. Older opaque IDs
remain valid for poll/ack. The payload scan still applies: a field named correlation ID
is not a secret exemption, and a refused payload is never reformatted and retried to bypass
its refusal. Which verb a hand-off uses, and the five hand-off
kinds, are stated once in the "Cross-desk hand-offs — the lane verbs" section every desk-role
skill carries; this file owns only the transport.

**Signal.** `refused: reserved-verb …` (a human-gate move named as a verb); `refused:
cross-cell-verb …` or an out-of-lane refusal (the lane ACL); `session identity is not
established` (the cell or role marker is missing from THIS shell); a gateway-unreachable refusal
(the plane is not enabled here, or the address is unset). Exit **3** disabled · **4**
rate-limited · **5** refused · **6** unverifiable.

**Correct form (enabled lane only).** Export the markers in the SAME chain as the verb (§Loop and session markers),
then ONE send with the kind on the payload's first line:

```
printf '%s\n' 'request-act' '<the one action, plus its evidence pointers>' \
  | deskcomms send --to <role> --verb handoff --ref <issue-or-pr-id>
deskcomms poll --json     # every sweep after cutover: read your own lane and payloads
deskcomms ack <id>        # once acted on
```

`poll --json` needs a `deskcomms` from a desk-tools release that ships the flag; an older
binary refuses it as an unknown flag. Install matching binaries rather than reading plain
`poll` output, which omits payloads.

Select the transport from the project's recorded cutover state before invoking a comms verb.
The shared "Cross-desk hand-offs — the lane verbs" skill block owns the pre-cutover branch,
including skipping `poll` while explicitly config-off and continuing the work-queue sweep.
Absent identity or gateway configuration alone is not evidence that this branch applies;
a failed enabled lane never permits fallback. Unknown or conflicting state stops comms only, not
the work-queue sweep; the block names where the record is read and how an absent key reads.


## Optional local performance context

Operator-selected local collection uses the existing perfrec instrument.
Launchers never create opt-in; explicit workflow consent permits bounded local
work linkage. Keep immutable context per launch: new agents get new opaque
session/agent identities, ordinary tool children get fresh invocation identities,
and work is selected for each assignment. A typed child runner passes its own
invocation only as the child's parent. Explicit resume uses the existing
launcher's retained private native-ID mapping or reports a continuity gap.
Do not place this data in a shared global shell or public workpad.

The canonical flag/environment table is in the attribution specification.
Use the shared parser bindings and public perfrec resolver, including empty
clears and replacement work lists. Attribution never changes the operational
DESK_LOOP. When a child needs a different operational loop, preserve originating
desk attribution through --perf-loop-role on supported tool calls. Unsupported
adapters remain explicit gaps; optional writer failure cannot block the operation.

Apply validated handoff entries to each tool call with per-command `env KEY=value
... tool ...` arguments or that tool's supported `--perf-*` flags. Quote values;
never evaluate the handoff as shell code or export it into a persistent shell.
Use `--perf-loop-role` for descriptive desk attribution; never alter `DESK_LOOP`.

## Ref arguments

Use this Bash helper with values read into variables from structured output. Never
paste a branch name into a shell line. Stop on any nonzero result. The `branch`
form returns one API path for the authenticated recipe above. The `pr` form
fetches the head into `refs/heads/prN` using the worker role.

```bash
desk_ref_argument() {
  local LC_ALL=C
  case "$1" in
    branch)
      [[ $# == 3 && $2 =~ ^[A-Za-z0-9_-]+/[A-Za-z0-9_.-]+$ &&
         $3 =~ ^[A-Za-z0-9_][A-Za-z0-9_./-]*$ ]] || return 2
      git check-ref-format "refs/heads/$3" || return 2
      printf 'repos/%s/branches/%s\n' "$2" "${3//\//%2F}"
      ;;
    pr)
      [[ $# == 2 && $2 =~ ^[1-9][0-9]*$ ]] || return 2
      deskgit fetch --as worker --pr "$2"
      ;;
    *) return 2 ;;
  esac
}
```
