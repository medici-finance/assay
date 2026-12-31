# Managed task scratch

Command-line forms (flags, precedence, exit codes) are listed in [the `cellctl` command reference](cellctl-cli-reference.md); what changed from the earlier hand-written parser is in [the compatibility table](cellctl-cli-compat.md).

`cellctl` owns disposable task scratch under the cell's private `run/scratch`
directory. House-cell cadence passes and interactive launches enroll automatically,
set `TMPDIR`/`TMP`/`TEMP`, and propagate that owner to Codex command environments.
They, and every `scratch run` task, also set `CLAUDE_CODE_TMPDIR`, the claude harness's
documented temp-root override, to the same work directory: on macOS that root otherwise stays under `/tmp` whatever
`TMPDIR` says, so the harness's per-session scratchpads would land outside every task
record. Codex documents no separate temp-root override and uses `TMPDIR`.
Each invocation records its session, role/task, immutable source revision, creation
and finish times, lifecycle, exit status, child process group, and evidence status.
Git role/worker worktrees remain with `deskwt`.

## Evidence handoff comes before disposal

Use the inherited temporary directory for unique body files and disposable output.
Keep source changes in the assigned worktree. At the end of a pass/session, after
all workers using this scratch have finished, persist required outcomes and evidence
to the existing canonical destination (PR workpad/review, verification receipt, or
durable artifact). Read that destination back, then acknowledge it:

```sh
cellctl scratch "$ASSAY_SCRATCH_CELL" ack \
  --id "$ASSAY_SCRATCH_ID" --receipt '<canonical destination and evidence reference>'
```

This is an explicit attestation by the caller, not an automatic forge upload. Do
not acknowledge while evidence, resumption state, a running delegated task, or work
not yet committed/pushed still depends on scratch. Do not generate further required
output after acknowledgment. A launched session that exits 0 is acknowledged for
you unless `CELL_SCRATCH_ACK_ON_CLOSE=off` (see "Acknowledged on close" below): with
that default a zero exit IS the handoff, so persist evidence before the session
ends. A missing receipt preserves the tree, except for the work dir of a finished
task left past its handoff grace and abandoned build output, both described under
"Periodic maintenance" below.
An acknowledgment alone never overrides a live execution lease or surviving child.

Successful acknowledged tasks become eligible for explicit maintenance after child-tree cleanup. Failed or
interrupted acknowledged tasks keep their result record, receipt and the last
64 KiB of captured output; their disposable workspace is reclaimed. Interactive
terminal descriptors pass through directly to preserve terminal behavior. The
diagnostic bundle records that terminal output could not be captured; redirected
streams and non-interactive launches retain their bounded output tail. Capture
any other required diagnostic file at its canonical destination *before* acknowledgment.
Failed tasks without a receipt keep their workspace until an operator/desk completes
that handoff or its handoff grace (24 hours) runs out; after that a sweep reclaims the
workspace and keeps the record and tail. Mark an inactive run resumable with `ack --resumable`; sweeps always
preserve it. Finish resumption in a new managed run; an old resumable directory is
intentionally not automatically released.

## Bounded one-off tasks

For a task outside a launched house desk, use the same lifecycle owner:

```sh
cellctl scratch <cell> run --session <session> --task <task> \
  --source <owned-worktree> --revision HEAD --snapshot \
  --snapshot-bytes 268435456 -- <executable> <args>
```

`--source` must name the root of a non-bare Git working tree; linked worktrees
are supported. Admission and local Git reads ignore inherited Git routing settings.
Declared inputs must belong to that same working tree.

The child runs in the disposable workspace; `ASSAY_SOURCE_ROOT` and
`ASSAY_SOURCE_REVISION` identify its source. Without `--snapshot`, the workspace
starts empty, suitable for bounded checks using explicit source references.
The child must perform the evidence handoff above, or the desk can acknowledge
after it exits. Its nonzero exit status survives cleanup; cleanup failure following
an otherwise successful command produces a nonzero exit.

A snapshot streams *all tracked blobs* from the resolved Git revision, including
files marked `export-ignore`; it is not a recursive directory copy. Git metadata,
credentials in Git configuration, untracked files, and generated working-tree output
are not implicitly imported. When a test/review requires extra generated data, name
each regular source-relative file with repeatable `--input <path>`. Inputs require
literal directory components and a single filesystem link; source identities are
checked through opened directory/file handles. The combined
snapshot/input byte limit is enforced; exceeding it fails rather than silently
dropping data. Increase the explicit limit or use source references when appropriate.
Submodules and escaping repository symlinks require an explicit separate checkout
or input plan; snapshots refuse them rather than presenting incomplete source.
Never point an input at managed output. Do not replace this with recursive copies
of the source working directory.

## Cleanup and recovery

```sh
cellctl scratch <cell> sweep                         # dry-run
cellctl scratch <cell> sweep --apply
cellctl scratch <cell> sweep --apply --max-age 168h --max-bytes 268435456
cellctl scratch <cell> inventory --path <legacy-temp-root>
```

Startup and completion only register/finalize ownership. They never inventory historical
payloads or reclaim data. The running supervisor's periodic sweep (below) and the
explicit sweep above do the recursive accounting and reclamation; interrupted
completion conservatively leaves the task protected.
The default retention policy is seven days and 256 MiB for retained diagnostics,
oldest first. Set `CELL_SCRATCH_MAX_AGE` (a Go duration, such as `168h`) and
`CELL_SCRATCH_MAX_BYTES` (integer bytes) in the existing `cell.env` to persist
that policy across launches. One-off run and sweep flags override those values
for that invocation.
These are retention budgets, not a disk quota for active/pending work: protected data
can exceed them. Reports explicitly set `over_budget` instead of deleting protected
data; the sweep command returns 2 for that condition. Normal cleanup returns 0,
and partial/deletion failures return 1 with per-path reasons, logical file bytes,
and actual reclaimed bytes. Dry-run and apply use the same decision function.
Logical bytes are not allocated blocks or filesystem free-space measurements.
Directory entries and filesystem metadata are not counted.

Maintenance serializes other sweeps with a maintenance lease. Recursive inventory runs outside the root admission lock; each eligible run's execution lease remains held through revalidation and deletion. Short root transactions cover enrollment and lifecycle metadata. Live,
resumable, unacknowledged, and unverified trees stay intact, with a reason in the
report. Git data does not keep an acknowledged task, nor the work dir of a finished
task past its handoff grace. It does keep an entry of a dead desk unless it is proved
pushed and clean, and the build output of a task whose desk is not proved ended (see
below). The work dir of a finished task or a dead desk past the handoff grace, and
abandoned build output, are the only parts of an unacknowledged tree a sweep can
remove. The root and destructive operations use Go's confined
`os.Root`, so a symlink cannot redirect deletion outside the scratch root. While
planning, the sweep pins the identity (device and inode) of every path it may
delete through, the task, its `work` and each planned entry, before measuring
them. Inside the root, every removal opens the target's parent one real directory
at a time from the root, checking on each open handle that it is not a link, kept
its identity once opened, and is the directory the plan pinned. The last name must
also still be the one pinned: a directory is opened and proved the same way,
emptied through that handle, then removed only while empty; anything else, a link
included, is unlinked itself, never followed. The pins are also checked under the
sweep lock before any record is written. A path component swapped for a link, or a
different directory or file renamed onto a planned name, after planning therefore
keeps the task or fails the removal (reported as partial) instead of redirecting it
into another task. Not covered: a file renamed onto the last name in the instant
between its identity check and the unlink, or an empty directory renamed there
before the final empty-only removal, is removed in its place (on systems without a
directory-only removal, any file renamed there then), and entries moved into a
planned directory are removed with it. A failed inspection is reported as partial,
not as a clean observation.

Catchable termination uses the existing process-tree supervisor, then releases
ownership. A desk that could not do that (kill -9, out of memory, power loss, a full
disk) is recovered on proof that it has ended; see "Dead desks" below. PID existence
and age alone never authorize recovery. Missing enrollment, inaccessible liveness,
surviving children, and non-Unix abandoned-process recovery stay could-not-check/kept. Normal
completion works with the cross-platform process supervisor. The process group/job
contract cannot prove inactivity for a child that escapes containment or delegates
to an unrelated service: do not acknowledge those runs until their separate
ownership has been resolved.

## Existing scratch and rollout

Unknown legacy paths are inventory-only, even if old or named like a managed run.
There is no adopt-by-name or adopt-by-age deletion flag. Establish ownership,
activity, resumption and canonical evidence manually before moving any required
data into a newly enrolled run; leave the legacy directory untouched for its owner.
Never glob-delete a harness temporary root. This implementation does not inspect or
delete existing user scratch during installation.

Automatic enrollment covers the house launcher process paths, both interactive
and cadence. Scrubbed tmux sessions, container/cluster runtimes, external IDE
sessions, and harness owned roots that ignore inherited temporary-directory
settings require explicit `scratch run` or remain report-only. `scratch run` sets the
same temp-root variables as a launch, `CLAUDE_CODE_TMPDIR` included; a root with no
documented override stays report-only. A nested managed
task keeps its own lease and receipt; the parent must wait for it before handing
off its own scratch.

Git data in scratch is disposable. Verifier tracking clones, snapshot checkouts and
scratch worktrees are copies of pushed work; a verify or worker pass can be re-run,
and work that matters is pushed before its session ends. So an acknowledged task is
reclaimed with its Git data, bare clones, `.git` directories and repositories at the
work root included, and so is the work dir of a finished task past its handoff
grace. A desk that died handed nothing off, so its Git data is judged first ("Dead
desks" below).
The filesystem classifier recognizes Git markers and repository storage/reference
layouts without running Git or following metadata links. An ordinary output file
named `HEAD` alone is not a repository marker. Role and worker worktrees outside
scratch stay with `deskwt`; this is not a second Git worktree pruner.

### Acknowledged on close

A desk session that exits 0 acknowledges its own scratch as it closes, with a
receipt naming the session (`acknowledged on close: session <session> (<role>)
exited 0`), so the next sweep reclaims it rather than waiting out the handoff grace.
This covers interactive sessions, whose output cellctl cannot capture and which
otherwise stayed `pending` until the grace ran out. A failed session is not
acknowledged. Set `CELL_SCRATCH_ACK_ON_CLOSE=off` in `cell.env` to keep every
session's scratch pending until an explicit `ack`.

This trades away a safety margin on purpose. With the setting on, the whole task,
its record included, can go at the next sweep instead of 24h later, so nothing in
scratch survives a clean exit: evidence not yet read back from its destination, or
output from a process that outlived the recorded child group (one that is still
running keeps the tree, because the record is not `Reaped`). A session that needs
scratch after it exits should set the key off or write that output elsewhere.
A task that exits non-zero and is never acknowledged also loses its work dir, Git
data and unpushed commits included, once the 24h grace has passed.

### Read-only trees

Go marks module-cache directories read-only (0555), so a task that set its own
`GOMODCACHE` used to fail removal with `permission denied` on every sweep. When a
removal fails that way, the sweep makes the directories under the entry, and the
directory being emptied, owner-writable through the same confined `os.Root` and
retries once. A directory's mode is only widened for its owner (setuid, setgid and
sticky are kept); file modes are never changed.

A directory its owner cannot even list (mode 0000, as a killed test leaves) also stops
the measuring that comes before removal. When the task is one whose work this sweep may
remove, an applied sweep opens such directories for their owner in the same way and
measures again. In any other task, and in a dry run, the directory is left as it is and
the entry is kept and named.

## Quality-history investigation

At the inspected source revision, `docs/quality/diffs.jsonl` is not tracked.
`qualgen/store.go` defines it as an append-only table; `qualgen/mine.go` mines
history and stores per-file line content. A working-directory copy therefore
imports generated historical data that a commit snapshot would not contain.
Tracked `docs/quality/metrics.jsonl` remains in snapshots: silently excluding it
would change the repository under test. Mining also records changes to tracked
quality artifacts; this lifecycle change does not redefine the quality model or
delete its historical evidence. Use bounded task-specific inputs or immutable
references when the complete history is unnecessary.

The snapshot manifest comes solely from Git objects and cannot traverse its output;
declared input imports reject managed output. Diagnostic capture replaces a bounded
tail instead of self-appending. These close the scratch-copy/output amplification
paths without truncating required source or canonical quality evidence.

## Verification

From `tools/desk`:

```sh
go test ./internal/cellscratch ./cmd/cellctl ./internal/cellrunner -run 'TestScratch|TestDeadDesk|TestObserved|TestRun|TestCadenceExecutes|TestInteractiveOwner' -count=1 -timeout 180s
(cd ../../loopadmin && go test ./process -run 'TestObserved|TestRun|TestCacheObservedRoutes' -count=1 -timeout 45s)
go run ./cmd/muhar -spec internal/cellscratch/mutations.json
```

Fixtures own all trees and subprocesses. They cover handoff, failure, SIGKILL,
surviving children, pending/resumable/foreign/Git paths, path escapes, competing
sweeps, partial deletion and retry, snapshot completeness and bounds, and repeated
worker/reviewer/verifier passes across the supported host harnesses.

Maintenance streams directory entries and retains at most 262,144 inventory entries per list and 64 directory levels. A walk that only measures bytes retains no entries, so it pages through a tree of any width: after each page of 262,144 entries it checks for cancellation and carries on. A task's work dir is listed the same way, but planning retains a pin and a name for each entry it may delete, so at most 262,144 work entries are examined per task per sweep: a wider work dir is reclaimed one bounded batch per sweep, and the report row says so. Removal empties a directory a page at a time, for at most 64 pages; a directory still not empty after that fails that removal, which reports an error and is retried by a later sweep. Only depth past 64 levels, or the scratch root's own listing past the entry limit, reports partial accounting. When the scratch root's own listing is over the limit, the sweep reclaims nothing. When one entry cannot be inspected, that entry alone is kept, with the reason in its report row and its name in the sweep's error, and the rest of the plan still runs: fully measured tasks beside it are reclaimed by the usual rules. That covers a walk over the depth limit (`over the maintenance inventory limit`), a directory that cannot be read, and an entry that changed while it was read. It is safe because no decision about a task reads another task's tree: each deletion rests on that task's own lease, record and pinned identities, checked again at removal. A task whose execution lease is live or unavailable is kept for that reason before its walk is judged, so it is neither named nor makes the sweep partial. The kept entry's bytes are what the walk counted before it stopped, a lower bound, so the budget rules can only reclaim less, never more. Two failures still withhold reclamation from the whole sweep: a fault of the scratch root itself (it cannot be listed, or its path now names another directory) and a stopped sweep. A sweep with a kept, uninspectable entry is partial, so the periodic sweep records a failed attempt rather than a stamp; each such sweep still reclaims the rest, and the wait between them never grows past the ordinary interval. A wider legacy inventory returns an error rather than presenting a prefix as complete. These are reversible local safety defaults, not latency objectives.

For a scratch root listing wider than the default, explicitly raise the maintenance-only budget, for example `ASSAY_MAINTENANCE_ENTRY_LIMIT=524288 cellctl cache house clean` (or the existing scratch sweep command). Values must be 1 through 1,048,576. Invalid values and exhausted budgets fail closed; there is no unlimited fallback. This setting does not change retained-data protections, per-role authority or launch pressure policy. A scratch root listing beyond the finite ceiling, or a tree beyond the depth limit, remains incomplete and requires owner-assisted layout correction.

The default entry budget covers the representative fixture with 150,000 compiler-cache entries and 75,000 module-cache entries. The override remains finite; it is a maintenance resource budget, not a launch-policy or retention override.

## Periodic maintenance

A desk launched by `cellctl` runs the scratch sweep itself while its supervisor is
alive, so a long-running cell does not depend on an operator remembering to sweep.
The first sweep runs ten minutes after launch and later ones follow
`CELL_SCRATCH_SWEEP_INTERVAL` in `cell.env` (a Go duration of at least `1m`;
default `6h`; `0` turns periodic maintenance off). The sweep never runs on the
launch or completion path. Sibling supervisors in one cell share the same
maintenance lease and a `maintenance.stamp` file in the scratch root, so while
sweeps finish cleanly the cell sweeps at most once per interval however many desks
are running. A sibling that finds the lease busy skips quietly. The stamp is
written only after a sweep that finishes without errors or partial accounting. A
sweep that fails or ends partial writes `maintenance.stamp.attempt` instead, with
its time and how many sweeps in a row have failed, and no supervisor on the cell
starts another sweep before the retry delay has passed: ten minutes after the
first failure, doubling with each further failure, never more than the interval.
A missing or damaged attempt record counts as no failure, so the cell is due again
as soon as its stamp is. A supervisor that did not just run a sweep checks again
after ten minutes (or the interval, if shorter); the one that ran the failing sweep
waits a whole interval before its own next check. The retry therefore runs at the
first sibling check after the delay, or a whole interval later on a cell with one
supervisor, and siblings coalesce onto one retry rather than each sweeping in
turn. The next finished sweep writes the stamp and removes the attempt record. A sweep stopped with its
supervisor records nothing, so the next supervisor's check finds it due. A
periodic sweep waits at most ten seconds for a sibling launch's scratch
transaction and writes no lock-wait line to the desk's terminal. Stopping the supervisor cancels a sweep in
progress: it stops before its next deletion and reports partial accounting.
Each sweep appends one JSON summary line to `run/scratch-maintenance.log` beside
the scratch root (rotated once past 1 MiB), and a cadenced supervisor also
prints it on stderr. A failed sweep is logged and never stops the desk.

The periodic sweep applies the same policy as `sweep --apply`. That policy has
three rules for tasks that were never acknowledged: finished tasks, dead desks, and
tasks whose desk is not proved ended.

### What starts cleanup, and what does not

- **A running window.** Any house window started by `cellctl desk` or `cellctl up`,
  interactive or cadenced, cleans the whole cell's scratch, not only its own. At its
  start it records which desks have died (this reads records and the process list, never
  a task's files). Ten minutes later it checks whether a sweep is due. No command is
  typed.
- **The restart check.** When `cellctl` finds a dead session, asks, and is answered
  `y`, it records that desk's end too. It deletes nothing.
- **A person**, with `cellctl scratch <cell> sweep --apply` or `cellctl gc`.

Nothing else does. **If no desk of the cell is started again, nothing is cleaned**: there
is no timer outside a window. A window that lives less than ten minutes starts the
wait of dead desks but never sweeps. Closing a window does not sweep. With
`CELL_SCRATCH_SWEEP_INTERVAL=0` neither recognition nor sweeping runs, and a very long
interval delays every sweep by as much; there is no upper limit on it.

A dead desk's files therefore go at the first sweep that is due after its 24 hours: up
to 24 hours plus one interval (6 hours by default) after the next window starts, while a
window is open. A stamp left by another window delays that sweep by at most one interval
and never delays recognition.

### Finished tasks

A task that finished without a receipt, whether it failed (non-zero exit) or exited
zero, loses its whole work dir once its handoff grace has passed. The grace is 24 hours from the
task's last recorded activity, whatever the retention max-age, so an operator still has
a day to complete or inspect the handoff. The same lease and process-group checks as
below apply. Every work entry goes, Git data included, as does a work dir that is
itself a repository. The record, diagnostics and output tail stay. The report row's
action is `reclaim-work`.

### Dead desks

A desk killed with `kill -9`, by the system for lack of memory, by a power loss, or
whose disk was full, cannot write down that it ended. Its record keeps the state
`running`. A sweep, a starting window or the restart check changes that to `recovered`
once all of this is proved:

- its execution lease is free, so the supervisor no longer runs the task;
- the supervisor and the role child it recorded are gone. Each is known by its process
  number *and* its start time (`processes.json` in the task), so a number the system
  has since given to another program neither keeps a dead desk nor hides a live one;
- the child's process group is empty, or its number was given out again, which the
  system does only after a group has emptied;
- no live process carries the task's `ASSAY_SCRATCH_ID` in its environment, so a child
  that left the group still counts.

A restart of the machine since then proves the same at once. The boot is compared by its
identity, not by the clock.

From that moment the desk has the same 24 hours as a finished task: the time of death
itself is not known, so the wait starts when the death was recognised, never earlier.
After it, its work entries go, with one difference. **A crash is not a handoff, so unpushed
work stays.** An entry that holds a Git repository anywhere inside goes only if every
repository in it is proved safe to lose:

- no uncommitted, staged or untracked file, no stash, no merge or rebase in progress;
- every commit of every branch, of HEAD, of its linked worktrees, and every commit made
  there that only the reflog still names, is on a remote-tracking ref of a remote on a
  server, or came with the last fetch from one (`FETCH_HEAD`: all that a checkout of a
  pull request's head leaves). For a clone of a local repository, that repository is asked
  the same question;
- no submodule, bare repository, content filter, hidden index mark or other layout that
  cannot be judged;
- no kept repository beside it, and no worktree outside the task, still uses its data.

Files the repository ignores are disposable. A copied tag on no branch does not keep a
clone while its reflog shows that nothing was committed there. A work dir that is itself a
repository is judged as one. Git is run read-only: without hooks, file monitor, prompts,
network or configuration from outside the repository, for at most two minutes per
repository. The proof is repeated right before removal, and the entry is then renamed with
the ending `.assay-removing`, so a removal that is cut short can be finished later.
Every kept entry is named with its reason in the row's `kept` list and in the
maintenance log (`kept_git`). It stays until a person pushes or deletes it, or
acknowledges the task: an acknowledgment releases the whole task, Git data included.

When something cannot be told, the files stay and the row says what is missing:

- A record from before `processes.json` has no start times. An empty process group is
  still proof. If its number is in use again, macOS can tell a later process by comparing
  its start with the time the record was written; on Linux that is not reliable, so the
  task stays until that process ends.
- A desk that died before it recorded a child is kept until the machine restarts, and
  without `processes.json` for good.
- macOS hides the environment of the programs it ships, such as `/bin/bash`. They are not
  allowed to hold every task for ever, so they count only when they may be a leftover:
  a program from `/bin` or `/usr/bin` that lost its parent, is no job of `launchd`, and
  started during the task's life. Such a process is named in the row and keeps the task
  until it ends, but no longer than seven days after the task began, because it cannot be
  tied to any one desk. After that, and for all other hidden processes, the row of a
  removal says how many there were and names the leftovers. A leftover that hides its environment in some other
  way is not seen.
- A process that removed `ASSAY_SCRATCH_ID` from its own environment and left the group
  cannot be found by either rule.

An earlier `cellctl` in the same cell still reads every record: `record.json` has no new
field, and `recovered` is a state it knows and takes no more from than from `running`.
A dry run writes nothing; it says that an applied sweep would record the end.

### Tasks whose desk is not proved ended

A task that says `running` and could not be proved dead loses only its compiler and
test-binary output, and only when all of these hold:

- it has no receipt and is not resumable;
- its execution lease is free;
- its child process group is recorded as reaped or proved empty;
- its last recorded activity is older than the retention max-age.

The reclaimable output is a top-level `work/go-build<digits>` entry (the Go
toolchain's work directory) or a top-level `work/<tool>-bin-<suffix>` entry with
both parts non-empty (the `os.MkdirTemp` shape for built test and tool binaries,
such as `cellctl-bin-123` or `deskpins-bin-4`), which any rebuild regenerates; a
name such as `go-builder`, `go-build-notes`, `cellctl-bin-` or `-bin-x` is ordinary
work and stays. Git data is judged per entry: each matching entry is walked in
full, and one holding Git data anywhere inside it stays, while build output beside
a Git worktree in the same task can go. An entry that cannot be walked keeps its
task, and the sweep reports partial. Each planned entry
is checked again for Git data right before removal, and any change keeps the whole
task. The age test
uses the same max-age as the rest of the policy, so `CELL_SCRATCH_MAX_AGE=0`
makes an unacknowledged task's build output reclaimable at the first sweep after
its lease is free. Symlinks are never followed:
a `work` that is not a real directory is kept and never planned, every directory
above a deletion target is checked again right before removal, and the removal
itself walks those directories as open handles held to the identities the plan
pinned (see above). A link planted before planning keeps the task; a link or a
renamed directory put in place after planning keeps the task if it lands before
the deletion check and fails the removal if it lands after. Neither can redirect a
sweep into another task's workspace.
The record, diagnostics, output tail and every other workspace entry stay, so
an operator can still complete or inspect the handoff. The report row's
action is `reclaim-build`, and a dry run lists the same rows.

### Reasons in the report

A task without a receipt used to be reported as `pending evidence handoff` whatever its
state. Each state now has its own reason: `pending evidence handoff; work kept until
<time>` or `desk died without finishing; work kept until <time>` inside the wait;
`unfinished task: <why>` for a desk not proved ended; `no evidence handoff, and its
processes are not proved gone: <why>` for a finished one; and `nothing reclaimable is
left` for a task already emptied. A reason with `could-not-check` names what could not be
observed.
