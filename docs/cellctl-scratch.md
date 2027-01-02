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
- **A person**, with `cellctl scratch <cell> sweep --apply` or `cellctl gc`, and for clones
  that no local record clears, with `sweep --ask-servers` ("Clones that stay" below).

Nothing else does. **If no desk of the cell is started again, nothing is cleaned**: there
is no timer outside a window. A window that lives less than ten minutes starts the
wait of dead desks but never sweeps. Closing a window does not sweep. With
`CELL_SCRATCH_SWEEP_INTERVAL=0` neither recognition nor sweeping runs, and a very long
interval delays every sweep by as much; there is no upper limit on it.

A dead desk's files therefore go at the first sweep that is due after its 24 hours. With
the default interval that is up to about 30 and a half hours after the desk died, if
another window is open all along: at most ten minutes until a window notices, 24 hours,
and at most one interval of 6 hours with one more check. If none is open, count from the
start of the next window. A window of an earlier `cellctl` looks for dead desks only when
it sweeps, so beside one of those it can take 36 hours. A kept entry, a failed sweep or a
longer interval adds to that.

### Finished tasks

A task that finished without a receipt, whether it failed (non-zero exit) or exited
zero, loses its whole work dir once its handoff grace has passed. The grace is 24 hours from the
task's last recorded activity, whatever the retention max-age, so an operator still has
a day to complete or inspect the handoff. The same lease and process-group checks as
below apply. Every work entry goes, Git data included, as does a work dir that is
itself a repository. The record, diagnostics and output tail stay. The report row's
action is `reclaim-work`.

A finished task that was not recorded as cleaned up (`reaped` is false, as after a closed
terminal) is also kept while a process carries its id or uses its files, or when its
desk ran where it cannot be seen from here. Before, an empty process group was enough.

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
- no live process belongs to the task or uses its files, whatever group, parent or user
  it now has. It belongs when the task's id is in its environment; it uses the files when its
  working or root directory, its program, an open or mapped file, or a path among its
  arguments lies in the task;
- no live process could be a leftover without showing it: see "When it cannot be told".

The last two are checked again right before anything is removed, also when a person
acknowledged the dead desk.

A restart of the same machine since then proves all of it at once. The boot is compared
by its identity, not by the clock, and counts only together with a proved identity of the
machine and the same process namespace. A desk that ran on another machine or in a
container cannot be seen from here, so its task is kept. A missing lease file proves
nothing either: a desk may still hold the one that was removed.

From that moment the desk has the same 24 hours as a finished task: the time of death
itself is not known, so the wait starts when the death was recognised, never earlier.
After it, its work entries go, with one difference. **A crash is not a handoff, so unpushed
work stays.** An entry that holds a Git repository anywhere inside goes only if every
repository in it is proved safe to lose:

- no uncommitted, staged or untracked file, no stash, no operation in progress or cut
  short, such as a merge, a rebase or the edits `git merge --autostash` set aside;
- everything any ref names (branches, tags, notes, tracking refs, any other), every
  reflog row, `FETCH_HEAD`, `ORIG_HEAD` and the HEAD of every linked worktree is recorded to
  have come from a server, or gone to one. No kind of ref is excused, and a tracking ref
  is no proof of itself;
- so is every commit and every annotated tag in its object store that nothing names any
  more, such as a dropped stash or the work of a removed worktree. Here it is also enough
  that a repository outside the scratch, which the clone was made from or borrows from, still has it;
- its Git directory holds nothing but what Git is known to put there and the check reads.
  A worktree or repository below `.git`, a tool's own directory, a lock a killed Git left or
  a file with an unknown name keeps it, and the row names that file;
- every worktree it lists was judged in the same sweep, or is gone with nothing staged;
- no submodule, content filter, hidden index mark or other layout that cannot be judged;
- no worktree outside the task, and no repository that stays, still uses its data: see "What
  another repository uses".

A server is an address over https, http, ssh or git, or in the form `host:path`, that is
not this machine. A path, `file://` and every remote helper such as `ext::` are not. These
records count:

- `FETCH_HEAD`, with the address Git really used;
- `assay-fetched` in the repository's Git directory. `deskgit fetch`, in every form, writes
  there what it brought, and `deskgit push` what the server accepted, after it succeeded
  and without any user name or password. The file is kept under about 1 MiB by dropping its
  older half;
- the first reflog row of a clone, which names the address it came from, and the branches
  and tags that clone wrote. They are recognised by order: the clone writes them before
  its `<remote>/HEAD`, which `git gc`, `git pack-refs` and `git reflog expire` leave alone. A
  tag that was repacked afterwards is newer, and no longer counts;
- a reflog row of a fetch or push that names a remote, when that remote's address is known
  to have been a server's at that moment. It is known when it is the remote the clone was
  made with and still has the address it was cloned from, or when the repository's configuration has not been written
  since. Other writes to the configuration, by `git push -u`, a tracking branch or
  `git config`, do not matter in the first case. A second address, one only for pushes, or a
  rule that rewrites addresses voids it, and so does a clone from anywhere but a server.

Three things are taken for granted, because nothing shows afterwards that they were not so.
In each case a commit that is on no server could be deleted:

- that nobody sent the clone's remote to another repository for a time and back again. One
  command is enough: `git -c url.<local path>.insteadOf=<server>` with `clone`, `fetch` or
  `push`. After a fetch `FETCH_HEAD` shows the address really used, and is believed over a row,
  but the next ordinary `git fetch` overwrites it. A rule that was set for a while and is
  there neither when the desk starts nor when the sweep runs is the same case;
- that the clock was not set back after the clone was made. A branch or tag written
  afterwards could then look older than the clone's `<remote>/HEAD`, and so like one that the
  clone brought;
- that the records in the clone are Git's and `deskgit`'s own. A desk that writes them by hand
  can claim anything.

What counts is that a server had the commit once. It may have dropped it since, for instance
after a force push.

#### Redirected addresses

A rule `url.<local path>.insteadOf` in Git configuration outside the clone sends a server's
address elsewhere, and Git's own records do not show it. So does an address the
configuration adds to a remote. The sweep therefore reads the configuration Git uses for
`cellctl` itself (the files it finds by default or through `GIT_CONFIG_GLOBAL`, `GIT_CONFIG_SYSTEM`
and `GIT_CONFIG_NOSYSTEM`, and what `GIT_CONFIG_COUNT` or `GIT_CONFIG_PARAMETERS` adds) and the one
the desk was started with. Files included under a condition are read whether it holds or not.
`processes.json` records which files the desk was given, and whether they redirected anything
then, never a value from the environment. If either configuration redirects to
something that is no server, cannot be read or is unknown, only `FETCH_HEAD` and
`assay-fetched` still count.

**A desk started by an earlier `cellctl` has no such record.** Almost all of its clones
stay, until a person sweeps with `--ask-servers`.

#### File systems mounted inside

An entry that holds a mounted file system (a disk image, a network share, a bind mount, a
single mounted file) stays and is named, in every kind of task: nothing on it is the
task's. A mount at the work dir itself, or in a task that was handed off, keeps the whole
task. This is checked in the plan, again right before the removal, and on every open
directory during it, so a mount that appears meanwhile stops the removal there. On Linux
mounts are told apart by their number, on macOS by their device. If the system does not
answer, the files stay. Unmount it, and the next sweep goes on.

#### What another repository uses

A repository can have its objects, its refs or its whole Git directory somewhere else. An
entry that a repository which stays needs stays too and is named, in every kind of task,
also when it looks like an ordinary folder. Repositories that stay are looked for in the
whole scratch of this cell and of the other cells under the same cells root, live desks
included, however many files that is. Another task that the same sweep would take counts as one
that stays, so what it uses goes one sweep later. Two dead tasks whose repositories use each
other therefore both stay, until a person removes one. Followed are, through any number of steps, `objects/info/alternates`, a
`.git` file, `commondir`, every link inside a Git directory, `core.worktree`, included configuration
files, and the pointers of Jujutsu, Got, Mercurial, Sapling and Bazaar.

- A path to something that is gone keeps nothing when it lies in a scratch root searched here.
  Any other path that leads nowhere, as one written in a container does, keeps a task whose id
  is in it, and an entry when `work/<name>` is in it. A single equal word is not enough.
- A folder or pointer file that cannot be read holds up its own task only. The report lists it
  (`unread`), because it may hide a repository that uses another task's entries.
- The whole search is done once for the plan. Right before each removal the task itself is searched
  again, and everything else only when the last search is ten times as old as it took. So the
  searches add little more than twice the time of one, however many tasks go.

Not seen, and so able to lose something:

- **A repository in a folder that cannot be read**, in another task. A worktree there is listed
  by its clone, which therefore stays, in any kind of task, until somebody can look. What the
  clone does not record is not seen: a `git clone --shared` of it, or objects that lie in a
  plain folder. From a dead desk such a hidden repository loses only what is on a server,
  objects in a plain folder and contents that were staged and not committed. A finished or
  handed-off task's clone goes without any proof. An earlier `cellctl` kept it in some of
  these cases, but only because a folder it could not read stopped its whole sweep.
- **A path from a container without `work/` in it**, such as `/workspace/store`, when what it
  names is a plain folder of objects.
- **A repository in another task that starts to use an entry while the sweep runs**, between the
  last whole search and the removal.
- **Repositories outside the scratch.** Nothing outside is listed or read, so a use that leads
  through such a repository and back is not seen either. One that borrows objects from a clone in
  the scratch (`git clone --shared` or `--reference` of it) loses them when that clone goes.
  Make such a copy with a plain `git clone`, or run `git repack -ad` in it.

An annotated tag is proved by itself. That its commit is on a server does not show that its
text is.

A clone of a repository on this machine proves nothing by itself. Its commits and tags may
still be found by the same records in that repository, if it still exists.

#### What goes without being judged

These go, with a repository that is otherwise proved or as files outside one:

- files the repository ignores, and hooks somebody wrote; the row counts both;
- its settings (`config`, `info/exclude` and the like), branch descriptions among them, and the
  text of the last commit message typed;
- empty folders;
- a folder of Git objects alone, without refs or a HEAD, that no repository uses. Its files
  count as files outside a repository;
- contents that were staged once and never committed, when nothing is staged any more.
  Git keeps them for a while without a name;
- a change of a file's mode where the repository sets `core.fileMode=false`, and of line endings
  where its settings convert them.

#### Clones that stay

These are kept until a person deals with them, although nothing in them may be unsaved:

- one with an annotated tag that `git gc` has repacked, or that a plain `git fetch` brought
  before another one, which overwrote `FETCH_HEAD`;
- a bare or mirror clone, in which Git records no origin;
- one fetched with `deskgit` from before it wrote `assay-fetched`;
- a repository without a server, such as a test's fixture;
- one with a directory or file in `.git` that Git did not put there, a lock of a killed Git
  included;
- a repository of another version control system (`.hg`, `.sl`, `.jj`, `.got`, `.svn` and
  others), also beside a Git one;
- a bare repository that lost its HEAD;
- an entry that a repository which stays uses;
- and, rightly, every one with a commit, tag, note or stash made there and not pushed, or
  with uncommitted files.

The path as a whole, from a killed desk to its removal, has not been run on macOS.

Every sweep judges a kept clone again. That is a few Git reads each: 24 kept clones of a
large repository took 15 seconds of processor time in one measurement, and about 30 when they
were cloned from a local checkout. Reading the whole object store, which was added after that,
took about 0.4 seconds more for a store with 21,000 commits.

To clear them, a person can let the sweep ask their servers:

```sh
cellctl scratch <cell> sweep --ask-servers           # dry run: shows what would go
cellctl scratch <cell> sweep --ask-servers --apply
```

For each clone that no local record clears, this asks the server in that clone's
configuration, once per address, which branches, tags and pull or merge request heads it
has now (`git ls-remote`). Exactly those objects and their ancestors then count as saved. All
other checks stay as they are: the 24 hours, the processes, uncommitted files, stashes. The
row names what goes (`removes`) and what stays, and the report lists each server asked and
its answer. Each address is printed on standard error right before its first contact, so you
can still stop. If it cannot be printed, or standard error is closed or the null device
(`2>/dev/null`), no server is contacted, the clones stay and the row says to run it with standard
error visible. Windows cannot tell the null device from a console, so there it goes unnoticed.
If a rule in your own Git configuration sends the address elsewhere, the line names both; if it
sends it to this machine or to no server, nothing is contacted and the clone is kept with that
reason. This machine is `localhost`, every name that ends in `.localhost`, the
loopback addresses, and its own host name and addresses. Nothing is looked up, so these ways
here are not noticed: a name that the hosts file, DNS, your ssh configuration or
`http.curloptResolve` points here, a proxy or tunnel, and an IPv6 address with a loopback
IPv4 address inside. What is not printable in an address is shown escaped. An address with an
`@` behind its first slash, as a password with a slash in it gives, is not shown and not
asked. If a server does not answer within 30 seconds, or not without a prompt, its clones are
kept with that reason. So are they when the answer names no ref at all, as a
web page's does. The question uses your own Git configuration for access, its
`core.sshCommand` included, never the clone's, and only https, http, ssh and git addresses; a password in an address is
not used, and neither it nor Git's own message is shown (see below for an answer that comes
with a message). A commit that was replaced on the
server by a force push is not there any more, so its clone stays. A clone of a local checkout
names no server to ask, so the flag cannot clear one that an earlier `cellctl`'s desk left.
A host name with letters outside ASCII (`müller.example`) counts as this machine too, in every
sweep, since some programs read such a name as a local address; its `xn--` form does not.

**An answer that comes with a message does not count.** If Git succeeds and writes anything on
standard error too, the clone is kept as not checked. A message at the lookup of
the address stops before any contact; one that comes only with the listing does not, and then the
answer is void. The report does not repeat the message; run `git ls-remote <address>`
yourself to see it. Some servers that work are therefore refused:

- An ssh server that shows a banner, every time. `LogLevel ERROR` for that host in your ssh
  configuration silences the banner.
- An ssh server whose key is stored on first contact ("Permanently added …"), that once. The
  next sweep finds the key and can ask.
- An https address that the server redirects, every time. GitLab does this for an address
  without `.git` at the end. `git remote set-url` in the clone can give the full one.
- Every server, while a setting in your own Git configuration makes Git print a message each time.
  The deprecated `core.fsyncObjectFiles` does so only at the listing, so each server is contacted
  and each answer refused; `trace2.normalTarget` set to standard error does so at the lookup.
  Remove the setting, or use `core.fsync` for the first.

The same holds for the local reads in every sweep: a clone is kept when Git warns while it reads
it, as of a directory it cannot open. That row does show the first line of the warning, with what
is not printable escaped. `--ask-servers` cannot clear such a clone, because the question is never
reached. Run `git -C <clone> status` to see the whole message. Known causes:

- **A `.gitattributes` that Git complains about**: an attribute name that is not valid, a pattern
  that starts with `!`, or the file being a symbolic link. If the repository tracks it, this can
  keep every clone of that repository. Git complains while it compares files that changed or are as
  new as its index, as in a fresh clone. The `git status` above shows that and also notes what it
  compared. If a second one is silent, the message no longer keeps the clone. To end it for later
  clones, correct the file in the repository.
- `core.fsyncObjectFiles` in the clone's own configuration: unset it there.
- A branch called `HEAD`: rename or delete it.
- A variable such as `LD_PRELOAD` that names a missing library, in the environment of the sweep.

If your own Git configuration, or the desk's, could not be read without a message, as with
`trace2.normalTarget`, a push or fetch that the clone noted without the server's address does not
count. The row then says so after its reason.

**The periodic sweep never uses the network**, and neither does any sweep without this flag.

Files outside any repository, notes and evidence among them, and files a repository
ignores, such as `.env`, go like any other scratch file after the wait. No proof covers
them, so the row counts both (`loose_files`, `ignored_files`). A work dir that is itself a
repository is judged as one. Git is run read-only: without hooks, file monitor, prompts,
network or configuration from outside the repository, for at most two minutes per
repository. The proof is repeated right before removal. The entry is then noted in the task's
`removing.json` and renamed with the ending `.assay-removing`, so a removal that is cut short
can be finished later. The ending alone proves nothing. Such an entry is judged again like
any other; if that fails, it goes only when the note names it, it and every folder in it
were there then, and no file in it is new or changed since.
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
- A process can hide its environment: macOS withholds it for the programs it ships, such as
  `/bin/bash`, and Linux for one that made itself undumpable. Its files then answer (from
  `/proc`, on macOS from `lsof`); one seen to be elsewhere is cleared. One that hides both
  keeps the task when it runs as the same user, may have started between the desk's start
  and its recognition, and nothing living explains it. Explained means: a visible parent
  (on Linux in the same session, because any process can adopt an orphan), a job of
  `launchd`, or one of the system's own services. There is no time limit. The row names
  its number and program; find out what it is, and the task goes once it has ended.
- For a task without `processes.json`, macOS compares such a process with the time the record
  was created. Linux cannot do that exactly, because it derives start times from the clock as
  it is set now. There a process is excused only if it started more than 26 hours before the
  record, more than any mistaken time zone explains. Process 1 is never a leftover.
- If the process list or `lsof` fails or takes over a minute, every dead desk is kept. Both end when the sweep is stopped.
- A desk that ran in a container is kept once that container has been replaced, even
  after the host restarts. Remove such a task by hand.
- A process of another user that this user may not inspect (the row counts them), and one that shows both
  its environment and its files but has nothing of the task in either, are not taken for
  leftovers, with one exception. A process that works in the desk's own worktree, or has a
  file open there, names no task at all and may have started during the desk's life, could
  be one that opens the task's files only now and then. It keeps the task until it ends.
  One of the same kind that sits anywhere else is not noticed.
- A window or tmux server that was started from inside a desk carries that desk's id for
  as long as it runs, and keeps its task.
- On a disk with no space at all, the end of a desk cannot be recorded. Each check tries
  again; other tasks are still reclaimed.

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
