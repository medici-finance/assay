# Host desk cadence

Command-line forms (flags, precedence, exit codes) are listed in [the `cellctl` command reference](cellctl-cli-reference.md); what changed from the earlier hand-written parser is in [the compatibility table](cellctl-cli-compat.md).

`cellctl` can own the clock for a host desk whose harness cannot wake itself after
its current turn. The cockpit runs one foreground Go supervisor; that supervisor
starts a bounded role pass, waits for completion, then waits the configured interval.
Herdr and Orca supply the terminal. Codex and Cursor supply the agent pass.

```sh
cellctl up house --cockpit herdr --harness codex --cadence 5m --tick-budget 20m
cellctl up example --cockpit orca --harness cursor --cadence 30m --tick-budget 20m
```

Configure each role's model first. Codex keeps its existing model-policy resolution.
Cursor uses `CURSOR_MODEL_<role>` (role hyphens become underscores), then
`CURSOR_MODEL_default`, then `TIER_MODEL_<TIER>_CURSOR`; there is no inferred model.
Cursor uses the `agent` CLI and its own authentication and installed skills. Cursor
currently refuses model-policy files, Claude providers/config directories, and
non-house cell kinds. A host cell's name is operator-selected; `house` is the kind.

For one role:

```sh
cellctl desk house review-desk --cadence 30m --tick-budget 20m
cellctl set house CELL_CADENCE=30m CELL_TICK_BUDGET=20m
cellctl cadence house status
```

Codex desks default to an interactive terminal session. This applies after harness
policy resolution to direct `desk` launches and each role opened by `up`.
Before invoking the role, the bootstrap requests native `get_goal`, creates the
standing objective only when no Goal exists, and reads it back. Only a matching,
active readback admits the standing role. Existing objectives, usage, budgets and
paused state are preserved; a mismatch or unavailable Goal tools leaves the session
waiting for user direction with a could-not-check report. No token budget is added.

Native Goals continue authorized work after ordinary final responses and completed
batches while the terminal remains interactive. An empty queue does not complete the
standing objective. `/goal` inspects it; `/goal pause` and `/goal clear` retain user
control. Blocking conditions, interruption and native continuation limits can stop
progress: this is not a durable polling clock or a permanent-service guarantee.

If a user says "correct and resume" while the Goal is inactive, the bootstrap
instructs the desk to complete the authorized correction under its existing
safeguards and then read native state again. If the state is still inactive and
the exposed tools offer no resume operation, it gives the exact `/goal resume`
control instead of claiming success or asking again for correction permission.
Matching active readback remains required for standing continuation. The launcher
does not own or mutate native Goal state.

Explicit `--cadence` / `CELL_CADENCE` durations select the existing headless supervisor;
`--cadence off` or saved `CELL_CADENCE=off` explicitly selects interactive mode.
A tick budget requires an explicit cadence; `off` ignores a saved budget. Codex tick
launches disable native Goals and never receive the standing bootstrap.

Interactive Cursor desks opened by `desk` or `up` use Cursor's built-in
`/loop` skill during role boot. The loop wakes the same chat for its due sweep,
with normal operator input and approvals in that chat. Use the updated Cursor
bundle in the role worktree so the boot can read the
[interactive cadence binding](../plugins/assay/references/cursor.md#interactive-desk-cadence).
An explicit duration still selects the headless supervisor. Changes to these
launch defaults apply the next time a session starts.

The same bootstrap covers host and scrubbed Codex desk argv. Native container cells
run an independently pinned image entrypoint with its own paused/handoff contract;
cellctl does not construct that image's Codex prompt, so this change does not establish
a Goal inside those images. Smoke checks and non-desk commands remain unchanged.

A budget includes the role's exit reserve;
its minimum is 61 seconds and default is 20 minutes. Choose a budget that also fits
the actual work; a review may need substantially more time. Every pass receives
`ASSAY_TICK=1` and `ASSAY_TICK_DEADLINE` in seconds, so it performs one sweep and exits.
The supervisor sends no periodic keystrokes or prompts into a busy interactive turn.

## Switching an existing interactive house

Finish or hand off active work, then exit each Codex desk cleanly so its ownership
checkpoint records completion. Close the old cockpit with `cellctl down house --cockpit herdr`. After the roles have stopped, clear local stop requests and launch:

```sh
cellctl cadence house resume
cellctl up house --cockpit herdr --harness codex --cadence 5m --tick-budget 20m
cellctl cadence house status
```

Keep the explicit cadence flag when choosing repeated headless passes. Omitting it
selects the interactive default unless cell.env saves a duration.
`supervisor=active` identifies a cadence owner; `supervisor=interactive` does not.
If status instead reports `unfinished`, follow the recovery procedure below only after
confirming the old harness and all children have stopped. Do not delete locks or
checkpoints to force a second owner. A launch clears exactly one stop flag itself: the
per-role stop request `cellctl down` wrote (its body reads `cellctl down`), removed by the
role's next launch under the role lease. A stop written by `cadence stop`, an empty marker
or any other body, and every cell-wide flag, stays until `resume` or its own owner lifts it.

## Configuration and ownership

The cadence uses the same resolved model, policy arguments, role, repository roots,
command environment, cockpit and worktree as a normal desk launch. A cockpit command explicitly
pins the cell registry using `--cells-root`, so a cockpit server with a different
inherited environment cannot select a different cell. Provider credentials stay in
memory/environment; the checkpoint contains schedule and completion metadata only.

A per-role operating-system file lock excludes both another supervisor and an
interactive replacement. Every completed pass schedules its successor relative to
completion, so slow passes do not overlap and missed intervals do not build a queue.
A saved next-due time survives supervisor restart. Downtime coalesces into one pass.

State is stored under `<cell>/run/cadence/<role>/checkpoint.json`. A zero agent exit
is insufficient: the last output line must satisfy the existing `desktick` grammar
and name this role. Codex's final-message output file supplies that evidence; progress
logs do not. Missing, invalid or wrong-role summaries and execution errors are
`could-not-check`, never `noop`. `status` distinguishes the current role owner from
its last reported outcome and shows the last supervisor heartbeat and next due time.
The heartbeat proves the supervisor is responding, not that a queue sweep succeeded.

## Stop and recovery

```sh
cellctl cadence house stop review-desk
cellctl cadence house status review-desk
cellctl cadence house resume review-desk
cellctl desk house review-desk --cadence 30m
```

A stop request cancels an active pass on the next supervisor heartbeat (normally five
seconds), then reaps its process tree. `cellctl down` requests this cancellation
before closing cockpit windows, and never overwrites a stop request already there.
`resume` clears only the local stop request; it does
not launch a model, clear the cell's STOP/DISABLED flags, or discard a checkpoint.

An interactive role stops on the hangup the cockpit's close delivers. `cellctl down`
names each interactive owner (its pid and start time) before closing anything, then
waits for them, 20 seconds for them all. When an owner's own cleanup could not prove
itself finished, its checkpoint would stay `running`; down records the stop instead,
but only when the reconcile preflight's evidence below shows the owner it signalled,
that owner's role child and every process carrying the role's marker gone. Otherwise
down finishes the teardown, exits 1 and names `cellctl up <cell> --plan`. So `down`
then `up` needs no recovery in between.

A supervisor crash during a pass or interactive session is ambiguous: the agent might still be running.
An unfinished checkpoint therefore refuses all replacement launches, even when the
supervisor lock is free. Inspect and stop the prior harness and its descendants first.
Only after confirming that they have stopped, explicitly reset that role:

```sh
cellctl cadence house recover review-desk --confirm-stopped
```

The confirmation is an operator assertion, not a PID-based proof. Recovery does not
kill an arbitrary recorded PID. Ordinary resume never clears this condition.

### What a desk leaves running

When a desk's harness ends, cellctl ends the harness's whole process group. A process that
left that group is not reached by this: a polling loop started with `setsid`, a daemon, a
tmux server a test opened. cellctl stops these too, right after the harness has ended:
however an interactive desk ends (it finishes, fails, or its window is closed), and after
every pass of a cadenced desk.

**What is stopped.** Only a process that is provably this desk run's own:

- it carries the run's scratch id in its environment (`ASSAY_SCRATCH_ID`, or a `TMPDIR`
  inside the run's own work directory). The id is made for one run, so another window of
  the same role never matches; or
- cellctl watched it descend from the harness, and the same pid still has the same start
  time. This finds a process whose environment was emptied, or cannot be read: macOS
  withholds it for its own programs, such as `/bin/bash` and `/bin/sleep`.

A name, a path or a command line is never proof. Proof is not enough either: a process is
stopped only when nothing live that is not this run's hosts it, runs in it, or stood above it
on the way down from the desk, even if it has since detached from that. When this cannot be
shown, the process is left and named.

cellctl sends SIGTERM, waits two seconds, then sends SIGKILL. Right before each signal it
looks at the process table again and reads the target's start time once more. No new signal is
sent after six seconds. A reading under way at that moment is still finished, which can take a few
seconds more when `lsof` is slow. The desk's exit code never changes. If it takes more than a
second, a terminal shows `[desk] stopping what this desk left running`.

**What is left alone.** cellctl itself, everything above it, other users' processes and
other runs are never touched. These are left running even when the desk started them:

| Left running | Said? |
|---|---|
| Anything `cellctl` started from inside the desk, with all it hosts: the windows and tmux server of a `cellctl up`, the comms service | no |
| A process started with `ASSAY_OUTLIVES_DESK=1` in its environment | no |
| A process that hosts something live: another desk, a running `cellctl`, a process of another run or another user. Everything beside it stays too | yes |
| A process that accepts connections, on a TCP port or a unix socket outside the run's own work directory, with what it runs under and what it runs: a development server, `adb`, an editor server | yes |
| A process that only its environment ties to this desk, while it runs in a live program that is not the desk's: a shell in a window that a terminal or an editor, already running, opened for the desk | yes |
| Your default tmux server; a tmux server that something outside the desk was seen using; a window in a server the desk did not start; `screen`, `zellij`, `herdr` and other terminal servers | yes |
| What was started in something that is left, and detached from it | yes |
| Helpers other programs share, known by name: `gpg-agent`, `ssh-agent`, a shared `ssh` connection, git's background maintenance, file monitor and credential cache, `watchman`, `colima`, virtual machines, any `<program> daemon` | yes |
| A process that came through a `cellctl` and does not say it is this desk's | yes |
| A process whose sockets cannot be read | yes |

A tmux server also accepts connections. It is stopped when only this desk's processes were
seen using it, which is how a test's server is told from one you work in. Attaching to it is
seen. One short command from outside, such as a single `tmux new-window`, can begin and end
between two readings, and then it is not.

"Yes" is one plain line on the terminal once the harness has given it back, for example
`[desk] left running: "tmux: server" (pid 4242), started by this desk: something other than the desk was seen using this tmux server`.
A process that was sent a signal and still runs "did not stop"; one that was never reached
says "no time was left to stop it". The same lines, and the number of processes stopped, go
to `run/desk-strays.log` in the cell, because a closed window shows nothing. The terminal
names five and counts the rest; the log names all. While a process
of the desk still runs (a helper known by name aside), the desk's scratch is not acknowledged
and not recorded as reaped.

To let your own helper outlive the desk, start it with the mark `ASSAY_OUTLIVES_DESK=1` in its
environment. On Linux that is enough: `ASSAY_OUTLIVES_DESK=1 setsid my-helper &`.

On macOS the mark cannot be read on a script, because the system hides the environment of
`/bin/bash`, `/bin/sh` and `/bin/zsh`, and there is no `setsid`. Start the helper through
`cellctl cache-run` there. That `cellctl` stays above the helper for as long as it runs, and its
environment can be read. This line is for a script, or for an agent's shell tool:

```sh
ASSAY_OUTLIVES_DESK=1 env -u ASSAY_GO_CACHE_POLICY TMPDIR=/tmp perl -MPOSIX -e 'setsid; exec @ARGV' \
  cellctl cache-run ./my-helper </dev/null >my-helper.log 2>&1 &
```

`perl` ships with macOS; here it gives the helper a session of its own, so that closing the
window does not reach it. In a shell with job control, as in a terminal of your own, `setsid` has
no effect there, and the helper stays in that shell's session. `TMPDIR=/tmp` is needed because the
desk's own temporary directory is removed some time after the desk. `env -u` keeps the helper from
counting as a user of the managed Go cache, which would hold up its cleaning; in return, the cache
can be cleaned while the helper builds with it. The same line works on Linux. To end the helper, stop
that `cellctl`. If it is killed with `kill -9` instead, the helper runs on and is named.

The mark goes on the helper itself: a helper that empties the environment of what it starts, and
then ends, takes the mark with it. A marked helper is not offered as an orphan at the next launch
either, and does not make it refuse. On Linux a browser or an editor opened from the desk needs the mark too, unless it accepts
connections; macOS's `open` hands those to the system, so they are never the desk's. The mark also
holds on `cellctl scratch run`.

To turn the whole thing off, set
`CELL_STOP_STRAYS=off` in `cell.env` or in the machine-wide `defaults.env`. A launch then does not
read `strays.json` either, and leaves it where it is.

**A nested task** (`cellctl scratch run` inside a desk) has its own scratch id and lease.
While its supervisor runs it is left alone and named, with everything it detached. Once that supervisor is gone, what
the task left belongs to the desk above it (`ASSAY_SCRATCH_PARENT` names that desk) and is
stopped with the rest. A `scratch run` outside a desk does not stop strays.

**When the supervisor itself was killed** (`kill -9`), nothing is stopped then. While it
lives it keeps the processes it watches in `run/cadence/<role>/strays.json` (pid, start time
and boot), and once more just before it starts to stop them. The preflight below reads that
file at the next launch. The file also stays when something was left running, a helper known by name aside. What only that
file proves never stands in the way of a launch: it is stopped with the rest on a `y`, and what
cannot be stopped, or cannot be proved any more, is named. A `y` is for the processes that the
question lists, with what they start after that. One that is first found later is left and named, and so is one that
the question said would stay. When no record has to be cleared,
nothing is asked about it at all; it is named and left. What a stop would leave is named in both
cases, and so is a file that cannot be used: one that is damaged, is not a plain file, or is not
about a run of the role. When that run's scratch record is gone, the run can no longer be
checked: what still runs is then named, and not stopped. The file goes when the
desk starts, once all it proves has been named. If something of it still runs then, the file moves
to the run's scratch task, which is not recorded as ended or swept before that process ends. When that could not be done, for example because
`ps` does not run, the launch says so and the file is put aside as `strays-unread-<time>.json`
for the next one.

**macOS.** Stopping has never been run on macOS. What this relies on there was looked at on a Mac
with a probe that only reads: start times, which programs hide their environment, and what `lsof`
answers.

**What it can miss.** The supervisor reads the process table four times a second on macOS
and once a second on Linux. A process that carries no readable scratch id is missed when it
detached completely between two readings: on macOS a loop of system programs behind a double
fork, anywhere a daemon that also emptied its environment, `TMPDIR` included. It keeps
running and is not named, as before. A process that serves others in a way that is not a
listening socket, and is not known by name, is stopped with the rest: mark it. So is one that
listens in another network namespace than its own, and, once a `zellij` has ended, one that was
started in it without `zellij`'s own environment. And so is what was started in a window that
another program opened for the desk, and has detached from that window since, or whose program
ended before the desk did. On Linux the same holds where the program above the desk that takes in
orphans, such as a user's service manager, has started such a process itself: the two look alike. On macOS the
sockets are read with the system's `lsof`; what it gives no full answer about is left. Desks of a scrubbed, container or k8s cell are not
covered, and a Windows desk needs none of this: its job object ends everything.

### Reconcile preflight

`cellctl up <cell>`, and `cellctl desk <cell> <role>` for its one role, gather that
evidence before launching anything, so a cell whose windows were closed by hand needs
one answer instead of one recovery per role. The preflight:

1. **Inventories** every role's checkpoint and, for `up`, the comms checkpoint and its
   launch receipt. It lists each unfinished (`running`) record with its pid, recorded start
   time, last heartbeat and recorded surface. A finished record with a failed outcome was
   written by a supervisor that reaped its own child; it is not stale and blocks nothing, as
   before.
2. **Classifies** each record by pid *and* start time, never by pid alone. The start times
   come from the role lease's owner record, which a crashed owner leaves behind (the
   preflight reads it without taking the lease, so the evidence survives the read).
   - `owned`: a live process holds the role lease. That is a running window; it is listed
     and never touched.
   - `dead`: the lease is free, and the recorded supervisor and role child have each
     exited or now belong to a process with a different start time (pid reuse), and no
     process is left in the dead role child's process group. A reused pid is never
     signalled.
   - `alive`: a recorded process still matches its pid and start time; or a process
     carrying the role's marker is still running and is not a signal candidate (shielded, or
     not re-parented to pid 1); or a process without
     a readable marker is still in the dead role child's process group. Such a process
     descends from the role but is not proven ours: it is named and never signalled.
   - `could-not-check`: something could not be measured, including a running pid with no
     recorded start time. It is never treated as dead.
3. **Finds orphans the cell owns.** Every child cellctl launches for a role carries
   `ASSAY_CELL=<cell>`, `ASSAY_CELL_DIR=<cell directory>` and `ASSAY_CELL_ROLE=<role>`
   (`comms` for the service), and descendants inherit them. A process is an orphan only
   if it carries this cell's marker for a role whose lease is free, and it was re-parented
   to pid 1 (or descends, through marked processes, from one that was). Nothing related to
   anything that may be live and not this cell's is ever a candidate. The shield roots are
   the invoking process, this cell's live lease holders, every process of another user, every
   `cellctl` (any cell's supervisor), and every process whose environment was read and does
   not carry this cell's marker (another cell's role child, an unrelated program). Shielded
   are the roots, their descendants, their ancestors (a terminal-multiplexer server hosting a
   live window) and anything else those ancestors host, walked across processes of every
   user. A parent missing from the process listing is could-not-check. A process whose
   environment is withheld is not a root: every live window has a readable `cellctl`
   supervisor above it, which is. Any live marked process of a role that is not a signal
   candidate (shielded, under a live parent, or under a subreaper) keeps that role's record
   `alive`: a record is `dead` only when no marked process of the role is left running. cellctl drops an inherited
   marker from its own environment at start, so the cockpit processes it starts (a tmux
   server or window, a herdr or orca surface) never carry one. Only the role child and the
   comms service are stamped. Paths and command lines are never ownership proof.
   Where the OS withholds a process's environment (macOS does for its own platform
   binaries, such as a bare `sleep`), the marker cannot be read and the process is never
   signalled. One that stayed in the dead role child's process group keeps the record
   `alive`. One that left that group (its own process group or session) is not seen at all,
   and neither is anything descended from a session with no recorded role child; the record
   can then be cleared while it runs. The exception is a process the killed supervisor had
   watched and kept in `strays.json` (see above): the same pid with the same start time in the
   same boot is proof as strong as the marker, so it is listed as an orphan and stopped on the
   same `y`, unless it hosts something live or is one of the kinds left alone above. Unlike an
   orphan with the marker, one that cannot be stopped is named and the launch goes on. On a Linux host where orphans re-parent to a child
   subreaper rather than pid 1, a real orphan is shielded (the subreaper is an ancestor of the
   invoking process) and is never signalled, but it is still listed: the record is `alive`
   and the preflight refuses, the safe direction.
4. **Asks once, on a terminal:** it prints the plan and asks
   `Clear stale state and stop N orphaned processes? [y/N]`. On `y` it sends SIGTERM to
   each orphan, waits a bounded five seconds, sends SIGKILL to survivors, and re-checks
   each by pid and start time. Before signalling it re-checks that each orphan's role
   lease is still free, and every signal is preceded by a fresh check that the pid still
   has the same start time and marker, then by a check of the kernel's own start time
   recorded at listing (an unreadable one is could-not-check, and nothing is signalled).
   Immediately before every signal the whole shield is also recomputed from a fresh
   listing, because a window can open while the prompt waits: a target no longer listed as
   the same orphan stops the run with nothing further signalled. It
   then closes a recorded comms surface whose identity still matches, runs the same code
   as `cadence recover --confirm-stopped` and `comms recover --confirm-stopped`, re-reads
   the state and continues the launch.
5. **Otherwise refuses as before.** That covers a non-terminal stdin or stdout, an answer
   other than `y`, and any `alive` or `could-not-check` record. The refusal prints the
   full inventory and the exact commands to run by hand, not just the first refusal it
   hits. Orphans with no stale record never blocked a launch, so declining to stop them
   lets the launch continue as it always has.

There is deliberately no `--yes` flag: clearing stays a human act, as `--confirm-stopped`
intends. The operator's `cellctl down` is that act for the one record it clears itself: the
interactive checkpoint of an owner that down named before it signalled it, on the dead
evidence above. A crashed owner with no down behind it still needs this preflight or `recover`. `cellctl up <cell> --dry-run` (or `DRY_RUN=1`) prints the inventory and the plan
and changes nothing. The preflight never touches queued, held or acknowledged comms
messages, keys, configuration, worktrees, branches or the Go cache. When its plan stops or
clears anything, it points at `cellctl cache <cell> status` and
`cellctl cache <cell> recover --confirm-stopped` for a cache consumer record left by a process
it proved dead.

## Codex command environment

Host Codex launches use explicit command-environment settings instead of generated
Bash desk-tool wrappers. The Codex process retains its operator login and plugin
home. Its command subprocesses receive the cell's `HOME` and `USERPROFILE`, native
desk-tools PATH, cell credential directory, role and repository roots. GitHub CLI
configuration retains its original `GH_CONFIG_DIR`, XDG, or native platform location.
No credential value is copied onto launch arguments. Claude and Cursor keep their
existing environment adapters.

On macOS and Linux, the role prompt requires an explicit Bash `shell` argument and
`login=false` on command tools and propagates that requirement to subagents.
The current Codex CLI chooses its default shell from the account database and ignores
`SHELL`; this is an instruction to use the supported per-command override, not a claim
that cellctl changes that CLI default. The launch separately disables shell snapshots,
login-shell use and profile loading, sets `ZDOTDIR` to the cell home, and clears
`BASH_ENV` and `ENV`. The operator's shell configuration is never edited.
Windows retains its native shell and does not acquire a Bash or WSL dependency.
These settings are invocation-local; existing Codex sessions need restarting.
An operator's Codex environment include filters can still remove explicit values.
Such filters must admit the cell home, PATH, role/root and tick variables above;
cellctl does not silently broaden an operator's allowlist.

Codex's concurrent child-thread limit is resolved from this cell's effective roster
width. It excludes the primary thread. Each cadence pass resolves it again so a width
change or expiry takes effect. An interactive launch samples it at startup. Feature
checks ask the installed CLI for its effective state instead of requiring a literal
`multi_agent=true` entry; this does not prove account capacity or override managed
limits. See the [Codex configuration reference](https://learn.chatgpt.com/docs/config-file/config-reference).

## Cursor workspace admission

Install the Cursor bindings into each actual role workspace, for example:

```sh
deskinstall --harness cursor --repo /absolute/cell/worktrees/worker-desk
```

A local installation in the source checkout alone is insufficient: uncommitted skills
and configuration do not follow a Git worktree. Launch checks the actual workspace's
role skill, references and bindings. Cadence also refuses a missing or different
source `.cursor/cli.json`, so source permission denials are not silently lost.
Headless passes use `--print --force`; the CLI must advertise that explicit denials
remain enforced. No trust flag, sandbox override or permission-file rewrite is added.

## Lifetime and validation limits

The Go supervisor survives the end of each model turn while its cockpit process
remains running. Closing the cockpit or rebooting stops that process; no OS service
or startup registration is installed by this change. Start the same command again
to resume from the checkpoint. This is fixed-cadence supervision; event-triggered
acceleration through `deskmonitor` is not enabled by this mode.

Execution tests use compiled local fixtures, without model calls or live cockpit
mutation. They exercise multiple passes, deadlines, process-tree cleanup, checkpoint
restart/refusal, missing summaries, and concurrent ownership. Native Windows runtime
execution and complete Windows cockpit lifecycle are separate validation obligations;
Windows compilation alone does not establish those behaviors.

The offline Windows runtime checks can be run from `tools/desk` in PowerShell:

```powershell
go test ./internal/cellcadence ./internal/cellrunner
cd ../../loopadmin && go test ./process && cd ../tools/desk
go test ./cmd/cellctl -run 'TestCodex|TestWindowsCommandEnvironment|TestInteractiveOwner'
```

These checks exercise compiled local fixtures and require no provider login. They do
not certify a complete Windows cell installation or an interactive cockpit launch.

## Bounded storage preparation

`up`, direct `desk`, and cadence restarts share bounded preparation in the existing
cell launcher. A local initialization receipt is bound to cell/configuration,
profile and binary generation; it grants no role lease, stop exemption or storage
allowance. Every launch still checks current role authority and storage custody.
Scratch completion records outcomes and evidence without sweeping historical data.
The scratch sweep owns reclamation: an explicit `cellctl scratch <cell> sweep --apply`,
or the periodic sweep a running desk supervisor starts beside its child (see
[Periodic maintenance](cellctl-scratch.md#periodic-maintenance)).

Final process enrollment never recursively inventories the cache, and neither does
Managed Go-cache preparation, with the two narrow exceptions below. Clean accounting,
current free-space headroom and owned root metadata are required; missing, unstamped,
future-dated, dirty or corrupt accounting refuses with a request to run
`cellctl cache <cell> clean`. A size or free-space margin refusal names a clean
only when one can help
([Checked-clean is not the same as admissible](cellctl-go-cache.md#checked-clean-is-not-the-same-as-admissible)). Accounting that is only stale admits and is reported
stale with its age, unless the policy sets a freshness bound it exceeds
([Managed Go caches](cellctl-go-cache.md#consumer-enrollment-and-the-recorded-measurement)).
Two launch owners run that clean themselves, once, then prepare again: `cellctl up`,
when the refusal is the size or free-space margin or the measurement
([Managed Go caches](cellctl-go-cache.md#cellctl-up-cleans-once-on-a-reclaimable-deferral)),
and `cellctl desk` and scratch launches, only when the measurement is unstamped,
future-dated, missing or past a freshness bound, or older than five minutes
and refused by another check
([Managed Go caches](cellctl-go-cache.md#desk-and-scratch-launches-re-measure-once)). A newly created empty owned root is initialized with
bounded metadata reads. Maintenance inventory releases admission custody while walking,
then reacquires it and revalidates consumer enrollment and current free space before
cleanup. A consumer admitted during inventory invalidates that pass even if it exits
before the pass resumes. Live consumers and uncertain shutdown retain custody.

Resolved `ASSAY_TELEMETRY=1`, including a cell-only setting, records preparation once per
compatible initialization, scratch lock wait/admission, final cache enrollment and confirmed
child start through the existing local performance writer. `up` records first/all confirmed
starts separately; scheduled, refused and unknown starts cannot count as confirmed.
These step intervals overlap and must not be summed as invocation time. No timing SLO
or permission for live enrollment is introduced.

In cache-enabled cadence, the existing supervisor triggers cache maintenance after each completed pass and again at the next due boundary, so normal build writes and accounting aging during the interval do not require manual clean between passes. Fresh clean accounting avoids a recursive scan. A needed refresh waits the existing two-second filesystem timestamp margin before measurement, then uses the same cache clean owner, unlocked inventory and final custody revalidation. The supervisor keeps its role lease and heartbeat while maintenance runs. Its checkpoint records `maintenance` as `checked-clean` or `could-not-check`; failures preserve the next enrollment’s ordinary fail-closed refusal. Uncertain child shutdown never triggers maintenance. This is between-pass work, outside startup and Finish, with no new service or scheduler.

Interactive mode (`--cadence off`) has no between-pass supervisor. Missing, dirty, stale or corrupt accounting there still requires the operator to run `cellctl cache <cell> clean` after writes settle before retrying. First startup also retains bounded admission and its corrective maintenance refusal. Scratch retention does not: the desk process runs the periodic scratch sweep beside the interactive child as well, and writes nothing to its terminal ([Periodic maintenance](cellctl-scratch.md#periodic-maintenance)). See the [scope reconciliation](https://github.com/medici-finance/assay/issues/4172#issuecomment-6354063056).
