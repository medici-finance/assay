# Managed Go caches

Enable managed compiler and module caches through the existing `cell.env`:

```dotenv
CELL_GO_CACHE=on
CELL_GO_CACHE_BYTES=8589934592
CELL_GO_CACHE_MIN_FREE=10737418240
CELL_GO_CACHE_BUILD_MAX_AGE=24h
CELL_GO_CACHE_LOW_WATER_PERCENT=60
CELL_GO_CACHE_TRIM_MIN_AGE=2h
CELL_GO_TRIMPATH=on
```

The shipped default is **off**. Enabling selects an 8 GiB logical-byte budget,
a 10 GiB minimum available-space floor, a 24-hour compiler-cache trim age, a
60% low-water mark and a 2-hour trim safety floor. These are configurable starting values,
not a filesystem quota or a promise about peak build size. Budget bytes must be
positive; a floor of `0` disables only the free-space floor. The trim age is a
Go duration in whole seconds of at least `2h` (see "Trimming the compiler cache
under live consumers"). The low-water mark is a whole percentage of the budget
above 0 and below 75 (the high-water mark); the safety floor is a whole-second
duration of at least `2h`. Invalid values refuse launch. No host-wide scheduled job is installed; the `deskwt prune` sweep
pressure-checks every marked cache root under the cells root on each pass as
the cadence backstop (see "Launch, cleanup and recovery").

To enable it for every cell on a machine, put the same lines in the machine-wide
defaults file, `$CELLS_ROOT/defaults.env`, instead of in each `cell.env`, and opt
one cell back out in its own file. `cellctl new` writes that file with these keys
already in it, commented out at their compiled defaults (`cellctl defaults init`
writes it for a cells root that has none), so enabling the cache is uncommenting
one line and changing `off` to `on`:

```dotenv
# $CELLS_ROOT/defaults.env — every cell under this cells root
CELL_GO_CACHE=on
```

```dotenv
# <cell-dir>/cell.env — this cell only
CELL_GO_CACHE=off
```

A cell's `cell.env` overrides the defaults file key by key, and the defaults file
overrides the shell `cellctl` was started from. Each cell still gets its own root
and its own budget: `CELL_GO_CACHE_ROOT` names one cell's root and is refused in
the defaults file, while `CELL_GO_CACHE_BYTES`, `CELL_GO_CACHE_MIN_FREE`,
`CELL_GO_CACHE_BUILD_MAX_AGE`, `CELL_GO_CACHE_LOW_WATER_PERCENT` and
`CELL_GO_CACHE_TRIM_MIN_AGE` may be shared there. `cellctl check <cell>` prints the effective state and the layer that
supplied it, for example `managed Go cache: on (CELL_GO_CACHE=on from defaults
file)`. Container cells ignore the setting, and on a platform the cache does not
support a machine-wide `on` refuses every launch just as a per-cell `on` does. See
[Machine-wide defaults](cellctl.md#machine-wide-defaults--defaultsenv).

## Scope and trust

The default root is `<canonical-cell-directory>/go-cache`. Optional
`CELL_GO_CACHE_ROOT` must be a clean absolute path with an existing parent. The
manager creates the final directory with mode 0700 and an ownership marker
bound to the canonical cell directory. Existing unmarked roots, another cell's
marker, symlink components, foreign ownership and unsafe write permissions are
refused. Configure a new empty path to move storage; never adopt a user cache.
Ambient `GOCACHE`, `GOMODCACHE` and `GOPATH` are not overrides for this feature.

The cell is the trust boundary: its tasks share writable cache data, while
distinct cells do not. This is cooperation within one OS account and cell, not
a sandbox against a malicious process with that account's privileges. Only
managed consumers may use these paths. Do not export them into unrelated shells
or delegate cache users to services that outlive process supervision.

Before HOME changes, the launcher composes `GOCACHE=<root>/build`,
`GOMODCACHE=<root>/mod`, `GOPATH=<root>/gopath`, `GOTMPDIR=<root>/tmp` (see
"Build work directories"), `GOFLAGS` (see "Builds share
the cache across worktrees") and non-secret serialized `ASSAY_GO_CACHE_POLICY`. Codex receives these in its command environment;
scrubbed cells add only these validated values to their composed environment.
Changing task HOME does not create another compiler cache. Launch plans print
the effective root, trust-domain digest and policy without initializing a cache.

The byte budget covers `build` and `mod` together on one filesystem. Traversed
entries must have the root's device identity. Symlinks, hardlinks, foreign owners
and filesystem crossings refuse measurement/cleanup, preventing alias counting
or traversal into another storage domain. Each cell has its own byte budget;
cells on the same filesystem sample the same available-space pool. There is no
aggregate cross-cell quota or reservation for future build writes. `gopath` is
stable but never reclaimed: installed executables are not disposable compiler
or module cache entries. `tmp` is outside the budget too: it holds build work
directories and test temporary directories, which the sweep in "Build work
directories" removes by age.
Scratch, worktrees and session evidence are excluded.

## Build work directories

Every `go build`, `go test` and `go run` creates a work directory named
`go-build<digits>` under `GOTMPDIR` and removes it when it ends. A build that is
killed — a pass ended by its budget, an agent stopped mid-run — leaves it behind,
and nothing else removes it, so an unmanaged `GOTMPDIR` grows by one compile
tree per killed build. A managed cache therefore exports `GOTMPDIR=<root>/tmp`,
and enrollment creates that directory (the Go toolchain refuses a `GOTMPDIR`
that does not exist).

Every maintenance pass sweeps it, before it measures: each live `clean`,
`Check` and `deskwt prune` pass, and the cadence maintenance between passes even
when its fresh measurement lets it skip the walk. A `go-build*` directory is
removed only when both hold:

- **No live consumer can hold it.** A consumer enrolls before its child starts,
  so every work directory it creates is newer than its enrollment, and a
  directory's modification time is never earlier than its creation. A directory
  whose modification time is before the earliest active record's enrollment
  (less the two-second clock margin) was created before every live consumer
  existed. Consumers enroll under the same lock the sweep decides under, so the
  set of records cannot change while it decides. An active record whose
  enrollment time cannot be read refuses the whole sweep.
- **Nothing in it changed within `CELL_GO_CACHE_BUILD_MAX_AGE`.** The directory
  and every member are walked through the verified root with the measurement's
  checks; a linked, foreign, cross-device or other-writable member refuses that
  directory. This also covers a `GOTMPDIR` user the records cannot see, such as
  a shell that copied the variables.

A directory that fails either test is kept. One that its build removes while the
sweep runs is already gone: it is neither kept nor refused.

Every launch needs the per-root lock, and there can be many gigabytes of
leftovers, so the sweep holds the lock only to decide. It walks the directories
without it. Between two directories, once a removable one has waited for a second,
it takes the lock, reads the consumer records again, checks that each directory
is still the one it walked with the times it had then, and renames it to
`cellcache-removing-<hex>` under `tmp/`. It removes the renamed directories after
it has let the lock go, so no consumer meets one half removed. If a pass is
killed there, the next pass finishes the removal; `condemned` counts the ones
still there, and `finished` the ones an earlier pass had renamed and this one
removed. `status` takes the lock only for a moment.

The walk is what finds a change deep in a directory, by a `GOTMPDIR` user without
a record. Such a change after the walk goes unnoticed. The time for it is about a
second, plus the walk of the directory that is being looked at when the second is
over, which can be long for a large one, or the removal of one leftover of a
killed pass, plus the wait for the lock, at most a minute.

A pass spends at most 30 seconds on `tmp/`, checked between directories. It takes
them in random order, so directories that are held or refused, and are therefore
walked again by every pass, do not keep later passes from the rest. `unreached`
counts the ones a pass did not look at, and `reason` says that it stopped.

`cellctl cache <cell> wipe` with no live consumer removes what is in `tmp/`
whatever its age, with no time limit, and keeps `tmp/` itself. What the checks
refuse stays, and is named in `reason`. With a live consumer it removes no more
than any other pass. A build outside the cell that uses this `GOTMPDIR` loses its
work directory to a wipe, as it loses the cache.

`go test` also creates each test's temporary directory (`t.TempDir()`) under
`GOTMPDIR`, and a killed test binary leaves it behind. The sweep applies the same
two tests to every entry not named `go-build*`, with one addition: a test can set
its directory's modification time back, so the directory's inode change time,
which cannot be set, must pass both tests too. There can be hundreds of these, so
the report counts them in `tmp_sweep.other` and does not name them: `removed` and
`removed_bytes`, and `kept`, which includes `held` (with `held_bytes`) and
`refused`. When any is refused, `reason` names the first. A temporary directory
that holds a symlink or a hard link is refused, so it stays until someone removes
it by hand.

The sweep never holds admission: a refusal is reported in the pass's
`tmp_sweep` object (`removed`, `removed_bytes`, `kept`, `held`, `held_count`,
`held_bytes`, `unreached`, `condemned`, `finished`, `other` and a `reason` starting `could-not-check`), never as a pass failure. A dry run (`status`) lists
what it would remove and removes nothing.

The bound this gives is the oldest live record's lifetime, not the trim age
alone. A standing role window is an active record for as long as it runs, so
every work directory created after it enrolled is kept, whichever consumer
created it, including consumers that have already exited: the sweep cannot tell
whose directory it is, and no PID or age is accepted as proof. Each such
`go-build*` directory is listed in `held` with the record that holds it, so a window holding
the sweep is visible in the report, and `held_count` and `held_bytes` total them.
The recorded report keeps only the first few (see [Recorded report size](#recorded-report-size));
`cellctl cache <cell> status` prints every one it reached. The record named is the oldest live one. A
directory goes at the first pass after every live record that enrolled before it
last changed is released; until then each pass names the oldest such record
still live. A policy recorded before this setting existed
exports no `GOTMPDIR`, creates no `tmp/` and is never swept, so consumers it
launched keep their custody; relaunch them to move their work directories.

## Builds share the cache across worktrees

Every consumer of a managed cache builds with `-trimpath`: the launcher exports
`GOFLAGS=-trimpath` beside `GOCACHE`, and records it in the policy. Without it,
`cmd/go` keys each package outside GOROOT on its absolute directory, so the same
code built in a new dispatch worktree — a fresh path per dispatch, review round
or verify run — is compiled again and stored under a new key, and the cache
grows by one full compile set per worktree however little the code changed.
With it, a second worktree at the same commit reuses the first one's entries.

An ambient `GOFLAGS` in the launching shell is extended, never replaced: the
launcher appends `-trimpath` unless it is already present. Opt one cell out with
`CELL_GO_TRIMPATH=off` in its `cell.env`, or every cell in `defaults.env`; the
launcher then exports no `GOFLAGS` and an ambient value passes through untouched.
Two effects of `-trimpath` to know before keeping it on: source paths in panics,
stack traces and `runtime.Caller` are module-relative rather than absolute, so
code that locates files beside its own source must not rely on them; and the flag
is part of every cache key, so builds with and without it do not share entries.
Consumers launched before the change carry no `GOFLAGS` in their recorded policy
and keep custody unchanged; relaunch them to share entries.

## Launch, cleanup and recovery

Managed harness launches acquire durable cache-consumer custody before starting
a child. Host interactive and cadence paths use the existing process supervisor.
Scrubbed tmux panes retain a `cellctl cache-run` supervisor inside the pane, so
detaching the caller does not end custody. Interactive streams remain terminal
descriptors; cache management adds no output pipes or log tee. Container
launchers must configure caches inside their own runtime: no host root is mounted
automatically.

Ordinary completion keeps warm caches. Every managed launch, cadence pass,
`deskdispatch`, and explicit `clean` measures usage under a per-root interprocess
lock. Under byte-budget or free-space pressure with no active consumer record,
the compiler and module roots are removed whole. Go's read-only module
directories are made writable through verified open directory descriptors during
that inactive cleanup. No `go clean -cache` runs.

Under pressure **with** active consumer records, the module cache and `gopath`
are untouched: active records protect them, including module readers. The
compiler cache is trimmed instead, as the next section describes.

### Trimming the compiler cache under live consumers

A record held by one long-running desk would otherwise stop the cache shrinking
at all, so the budget would only delay the next storage hold. Under the same
per-root lock, every live (non-dry-run) check trims the compiler cache when it
finds byte-budget or free-space pressure with consumer records held, or when
the cache's logical size is above the **high-water mark** (75% of the budget)
whether or not records are held. 75% is the margin the lock-free admission
pre-check (`Admit`) requires, so a cache trimmed below it lets the next launch
admit without waiting on the lock. It also trims, records or none, when free
space is above the floor but inside the launch's **free-space margin** (the
floor plus a quarter of the budget, the margin a bounded launch refuses on), so
the `clean` that refusal names acts on it. That margin trim takes `build/`
entries oldest first and stops as soon as it has taken the bytes the margin is
short: it does not go on to the low-water mark, and it does not run the age
trim, so the rest of the cache stays warm. It runs only when the compiler
cache is at least that large: when emptying `build/` could not clear the
margin, nothing is trimmed for it and the shortfall says so. It applies only
when the margin is the sole cause; a pass under pressure or above the
high-water mark trims as it always has. The margin is not pressure: it never
removes a root whole or touches `mod/`.

A trim lists every selected entry with its modification time and removes them
**oldest first** until the cache is at or under the **low-water mark**
(`CELL_GO_CACHE_LOW_WATER_PERCENT`, default 60% of the budget), so the next
few builds do not immediately trigger another trim. Past the low-water mark it
keeps going only through entries older than `CELL_GO_CACHE_BUILD_MAX_AGE`, so
everything the age trim always removed still goes. It never removes an entry
younger than the **safety floor** (`CELL_GO_CACHE_TRIM_MIN_AGE`, default `2h`,
never below `2h`), however far over the low-water mark the cache is: reaching
that floor first ends the trim with a reported shortfall. The floor is checked
again against each entry's modification time at removal, so an entry a build
looked up after the listing is kept. It selects the same names the Go toolchain's own trim selects: entries
named `*-a` or `*-d` inside the 256 two-hex-digit subdirectories of `build/`.
A `*-d` entry is usually a file, but the executables that `go run` and `go tool`
cache are `*-d` **directories**; an aged one is removed whole, as the toolchain
removes it. Other files under `build/`, the whole of `mod/` and `gopath/` are
never selected. Where it differs from the toolchain is custody: the toolchain
removes whatever it selects, while this trim first applies the checks below and
skips anything that fails them.

This is safe with consumers live because of how the Go toolchain uses its cache:

- `go` refreshes an entry's modification time when it looks up one that is more
  than an hour old, so an entry a running build has looked up is at most about an
  hour old. The safety floor is refused below `2h`, so it always leaves that
  refresh at least an hour of margin; the trim age, refused below
  `2h`, is never below it in practice.
- An entry missing at lookup is a cache miss: `go` rebuilds it, and never
  produces a wrong build from it. Two narrow windows remain. The first is a
  lookup that lands between the trim's age check and its removal. The second is
  a build step that opens an entry's path more than the safety floor minus an
  hour after looking it up. Either can fail that one build step, which is then
  retried. The Go toolchain's own trim accepts the same windows, with a 5-day
  margin where this one uses the configured floor.
- Removing a file another process has open does not disturb that process on
  macOS or Linux.

Module directories have neither property: they carry no use stamp, and a module
removed under a running build cannot be refetched mid-build. That is why `mod/`
stays behind the consumer records.

The trim uses the same checks as measurement. An entry, or any member of a
directory entry, that is linked, foreign, on another device or writable by
others is refused, and nothing is followed through it. Measurement runs first
and applies those checks to all of `build/` and `mod/`. A bad entry anywhere
there therefore makes the pass `could-not-check` **before the trim runs**:
nothing is trimmed, and the failure names the failing check. Such an entry
keeps admission `could-not-check` until it is removed. This fails safe: the
trim never runs on a cache it could not measure. Inside the trim, a directory
entry is checked in full before any of it is removed, and one bad member refuses
the whole directory. An entry that turns bad between measurement and the trim
is skipped, never followed, and reported, and the trim continues with the next
entry; the pass still ends `could-not-check`. Files are unlinked through the verified root, and directories are removed
by the same verified-descriptor path as inactive cleanup. If the trim clears pressure, admission passes with consumers
still running. If it does not, the result is `storage-deferred` as before.
Below the high-water mark, outside the free-space margin and without pressure
nothing is trimmed, so warm caches stay warm. Above it, with consumers live, every pass trims down to the
safety floor where it must to reach the low-water mark, so the narrow windows
above apply on routine passes, not only under pressure. When what a trim can
never take (the module cache) alone holds the cache above the low-water mark,
emptying `build/` could not reach it: the trim then takes only entries past the
trim age and reports the shortfall as untrimmable, rather than evicting every
entry past the floor on each pass. Pressure with no consumer records still removes the compiler
and module roots whole, as before. An explicit `cellctl cache <cell> wipe` that
finds live records runs the same trim with a target of zero, so it removes every
entry older than the safety floor and keeps the rest. Its outcome, like every
pass's, is decided by the measurement after it: when no pressure remains it
records `checked-clean` (its reason names the records it kept data for), so the
next launch admits without a second `clean`; when pressure remains it records
`storage-deferred`, and a launch refusing that record judges its remedy from
that measurement, naming a clean only where one could bring the cache inside
the launch margins. A wipe that could not measure in full leaves a refusal
saying that a clean must follow the wipe. A dry run
(`status`, `deskwt prune --dry-run`) trims nothing.

A policy recorded before these settings existed has no trim age, low-water mark
or safety floor; it trims at the compiled defaults. A setting left at its
default is not serialized, so a default policy's form is unchanged and
consumers launched by an older `cellctl` keep their custody.

Each report that trimmed carries a `low_water_trim` object: the trigger
(`pressure`, `high-water`, `margin` or `wipe`), the target and floor it used, whether the
low-water mark was reached and, when the floor stopped the trim first, the
`shortfall_bytes` still above the target with a reason naming the floor.

The `deskwt prune` sweep runs the same pressure check on a cadence: each pass
discovers the marked roots under the cells root (a custom `CELL_GO_CACHE_ROOT`
outside it is out of the sweep's sight; `cellctl cache <cell> clean` remains
its instrument) and enforces each root's last recorded policy. It removes
whole roots only under pressure with no live consumer record, trims the
compiler cache as described above otherwise, and prints a count line only
when it acts. A cache whose last measurement is older than five minutes, but
otherwise sound and inside the launch margins, is measured while the sweep goes
through the worktrees; `deskwt prune --dry-run` does not measure it and says when
it was measured last. Nothing cheaper than reading the cache shows that it has
grown, because writes below `build/` and `mod/` leave no mark at the top, so no
live sweep relies on an older number. A root whose owning directory the sweep itself removed
is reaped as an orphan, gated on its lease set re-read under its own lock.

The same lock serializes cleanup and consumer enrollment. Active records survive
supervisor crashes and uncertain child-tree cleanup for as long as their holder
lock (below) is held or the child's process group has a process in it, and a
timestamp-only record until confirmed recovery. Age never proves inactivity,
and the only pid read is the process group the record names.

Each record file carries an exclusive holder lock (`flock`), taken before
the record's content is written. The supervisor holds it for the consumer's
whole lifetime and passes it to the child as an inherited descriptor
(without close-on-exec), so the child shares it and it survives `exec`. A
descendant shares it only while it keeps that descriptor open: the child's
exec chain and its plain fork/exec descendants (a shell running a command,
for example) do. A descendant started through a runtime whose spawn API
passes only stdio does not: Python's `subprocess` defaults, Node's and Bun's
`child_process` spawns, and a process that closes its descriptors all drop
it. That includes tool commands, such as a `go build` or `go test`, that an
agent harness under the supervisor starts.

So the record also names the child's process group. The runner starts the
child as the leader of a new process group (whose id is the child's pid), and
the supervisor appends `starting` to the record before the child starts and
`group <pid>` once it has. A descendant stays in that group, whether or not
it kept the descriptor, unless it moves itself to another group or session.
A sweep (clean, wipe and the orphan-root reap) treats a record as stale only
when the group it names has no process left (`kill(-group, 0)` fails with
`ESRCH`) and it can then take the record's lock, which means no process still
holds it. It removes a stale record (reported as `swept_stale`; a dry run
removes no record) and then treats the cache as having no consumer. A record
that says `starting` but names no group (the supervisor stopped between the
two writes) stays pinned until recovery: a child may have started in a group
nothing names. When the supervisor cannot prove its tree finished, it keeps
its share of the lock until it exits.

The boundary is a descendant that both drops the lock and leaves the group:
one started in a new session or process group (`setsid`, Node's `detached`,
Python's `start_new_session` or `process_group`, a daemon, or a job of an
interactive shell with job control) that does not keep the inherited
descriptor. After a supervisor crash, once the group is empty and no process
holds the lock, a sweep can report the record as `swept_stale` while such a
process still uses the cache; `mod/`, `gopath/`, `tmp/` and the whole root
then lose that record's protection. This is the same boundary as the
runner's own proof that a tree has stopped, which also reads the group.
Every process holding the lock shares one open file description, so one
that unlocks it (`flock(fd, LOCK_UN)` on the inherited descriptor, fd 3 when
it is the only one passed) releases it for all of them while they still run;
the record then stays live only while its group has a process. A group id
the system reuses for an unrelated group keeps a record live until that
group ends; it never sweeps one. This is cooperation inside one OS account,
as for the owned root, not protection from a process in the consumer's own
tree. Records written before this lock existed carry only a timestamp and no
lock to probe. They stay pinned until `cellctl cache <cell> recover --confirm-stopped`.

Long-running roles can hold the module cache, and compiler-cache
entries younger than the trim age, beyond the byte budget. Existing tasks are
never killed to meet a floor.

### Consumer enrollment and the recorded measurement

Enrollment is the last check before a supervised child starts. Every child the
process supervisor runs with the cell's cache policy in its environment passes
it: harness windows, cadence passes, scratch tasks, and the hidden `cellctl cache-run` supervisor inside a scrubbed tmux
pane. It waits at most two seconds for the lock, then reads the recorded
measurement.

A measurement that is invalid refuses. When the cache root exists and its
measurement carries no timestamp, is dated in the future or is missing (no
readable `report.json`), enrollment refuses, starts no child, leaves
`report.json` as it found it and asks for `cellctl cache <cell> clean`.

A measurement that is only stale admits. Stale means older than five minutes
and otherwise sound: owned, stamped and clean, with no top-level change to
`build` or `mod` since it, and inside the size and free-space margins. Only
those two top-level directories are checked for change: writes deeper in the
cache do not move their timestamps and are not detected, so the size margin
rests on the recorded size, however old it is. With no freshness bound (the
default, below) nothing limits that age. Enrollment does not re-measure it. It reads free space now,
starts the child, leaves `report.json` as it was, and prints one line on
stderr naming the age:

```text
cache-enrollment: recorded measurement is stale: 1h0m0s old (fresh within 5m0s); admitted on its recorded size, free space read now
```

The bounded preparation report (`storage-admission`) says the same, with
`"admission":"precheck-stale"` and the recorded measurement's own time. A
launch owner that wants a freshness bound asks for one in the policy
(`measurement_max_age_seconds` in the `ASSAY_GO_CACHE_POLICY` JSON).
Preparation and enrollment then refuse a measurement older than that bound,
including a bound under five minutes,
and one clean clears the refusal: `cellctl up`, `cellctl desk` and scratch
launches run it themselves, once (next two sections). No cell setting writes the bound today: a
cell launch takes the default, which is no bound.

One case admits without a prior measurement: a cache root that does not exist
yet. Enrollment creates it, so the root is known empty without an inventory.
It makes the cache directories, records a `bounded-empty` measurement in
`report.json` after one free-space check, and starts the child. If that check
finds less free space than the floor plus a quarter of the byte budget, it
records a `storage-deferred` report instead and starts no child.

On an existing root, enrollment never runs the clean itself, for three
reasons:

- The clean is a full inventory, up to 1,048,576 entries per tree, and may
  trim or remove roots. Running it at enrollment would make each child start,
  down to a small scratch task, cost a maintenance pass.
- The clean releases the lock while it walks and discards its pass when a
  consumer enrolls meanwhile. A clean started from inside an enrollment would
  contend with the very enrollment it serves.
- Re-measuring belongs to the launch owner's preparation, which runs before
  enrollment and can report to the operator. `cellctl cache-run` has no
  preparation of its own because its one caller, a scrubbed `cellctl desk`
  launch, prepares in the parent before it opens the pane.

A refusal at enrollment therefore means the measurement is missing or
invalid, older than a freshness bound the policy asks for, or failed one of
the size, free-space or top-level-change checks. Run
`cellctl cache <cell> clean`, then retry.

If safe cleanup cannot satisfy policy, `deskdispatch` reports typed
`storage-deferred`, exit 6 and JSON measurements **before** credentials, claims,
worktrees or prompts. All execution kits are conservatively treated as potentially
storage-heavy, including review and verification. The item remains queued.
Missing measurements are `could-not-check`, also exit 6. Retry the same item after
space returns: the gate measures again and normal claim deduplication still
applies. A held harness launch starts no child; cadence records a failed pass
and can retry at its next interval.

### Checked-clean is not the same as admissible

A pass reports `checked-clean` while the logical size is within the byte budget
and free space is at or above the floor. A bounded launch asks for more: size at
most three quarters of the budget, and free space at least the floor plus a
quarter of the budget. A cache between the two is clean by measurement and still
refused at launch. Neither limit moves; the report and the refusal say what the
gap is.

A report outside either launch margin carries `launch_shortfall`, a
`checked-clean` one included:

- `size_over_bytes`: how far the size is above three quarters of the budget;
- `free_short_bytes`: how far free space is below the floor plus a quarter of
  the budget;
- `outside_build_bytes`: the measured size not under `build/`, which no trim
  takes (absent when no pass measured it);
- `remedy`: the same advice a launch refusal gives.

The remedy depends on what a clean can actually remove:

- **Module data alone is over the size margin.** A clean removes `mod/` only
  under budget or disk pressure, so a clean alone cannot clear this. Raise
  `CELL_GO_CACHE_BYTES` to the figure named, or, with no live consumer, run
  `cellctl cache <cell> wipe`.
- **Compiler-cache entries are too young to trim.** Wait until enough of them
  have been unused for the age named, then clean, or raise the budget. The age
  is the safety floor, or the trim age when data outside `build/` already holds
  the cache above the low-water mark. Entries that builds keep using stay young.
- **Free space is short but above the floor.** A clean trims compiler-cache
  entries past the safety floor, oldest first, and stops once it has taken the
  bytes named, so the refusal names a clean first. When the compiler cache is smaller
  than the shortfall, a clean cannot clear it and trims nothing for it (it still
  sweeps leftover `GOTMPDIR` work directories): free the bytes named on the
  cache filesystem. A wipe is offered then only when the cache is at least as
  large as the shortfall.
- **Free space is below the floor.** A clean is named only when what it could
  remove covers the shortfall.

Raising the budget also raises the free-space requirement; the advice says so
when the new requirement is not met. A refusal of a measurement older than five
minutes still just asks for a fresh one. `deskdispatch` and `deskwt` admit
through the locked check, so a `checked-clean` report with a shortfall does not
by itself hold a dispatch.

### `cellctl up` cleans once on a reclaimable deferral

Bounded launch preparation never walks the cache. There are two narrow
exceptions: `cellctl up`, described here, and the one re-measure
that `cellctl desk` and scratch launches take (next section). When up's preparation defers for one of these
reasons, up runs the same clean as `cellctl cache <cell> clean`, once, and then
prepares again:

- the recorded size is over three quarters of the budget;
- the free-space margin above the floor is short;
- the recorded measurement carries no timestamp, is dated in the future, is
  missing, or is older than the policy's freshness bound (only when the policy
  sets one; age alone is not a deferral);
- a top-level `build` or `mod` directory changed after it.

The clean is a full, not-dry `Check` under the same lock and maintenance entry
budget. Like cadence maintenance, it first waits out the two-second timestamp
margin. Up prints one line naming the reason and the logical bytes before and
after:

```text
up cache clean: recorded size 900000 is within a quarter of budget 800000; logical bytes before 900000, after 0, reclaimed 900000; outcome checked-clean
```

If the cache is still over its margin after that clean, or the clean itself
cannot finish, up refuses: `up preparation: storage-deferred: …; no windows
launched`. After a clean that finished, a
refusal over size or free space gives what is left to do, not the clean that
just ran. A refusal after one that could not finish says

- what failed, the first three failures and how many more; a character that a
  terminal could act on, as the name of a cache entry can hold one, is escaped;
- how much free space a launch is short of, in bytes and in GB, when it is;
- the command to run, with the cell's name in it.

For example, with `ASSAY_MAINTENANCE_ENTRY_LIMIT=262144` set and a cache wider than that:

```text
cellctl: up preparation: storage-deferred: partial cache measurement or cleanup: measure build: maintenance inventory limit exceeded; accounting incomplete: more than 262144 entries; free space is 1893027840 bytes (1.9 GB) short: a launch needs 37580963840 bytes (37.6 GB), the floor plus a quarter of the budget, and has 35687936000 bytes (35.7 GB); run ASSAY_MAINTENANCE_ENTRY_LIMIT=1048576 cellctl cache example clean before retrying launch; inspect cellctl cache example status, then retry the same item (nothing claimed); no windows launched
```

That pass is recorded as incomplete, so the next launch refuses on the record,
names the failure again and asks for a clean. Up never cleans twice or loops. Every other refusal goes
back to the operator untouched:

- corrupt accounting;
- a last pass that was dirty, partial or storage-deferred;
- a foreign owner or domain;
- a new empty cache short of space.

`wipe` and `recover --confirm-stopped` stay manual. Consumer enrollment keeps
the bounded refusal and never cleans. `deskdispatch` admits through `Admit`:
when the lock-free pre-check cannot admit, it runs the full locked check, which
on a real (not dry-run) dispatch may trim or remove inactive roots under
pressure, as described above.

### Desk and scratch launches re-measure once

`cellctl desk` and scratch launches take a narrower form of the same step. When
the only refusal is that the recorded measurement carries no timestamp, is
dated in the future, is missing, or is older than the policy's freshness bound
(when the policy sets one), or the measurement is older than five minutes and
a size, free-space or top-level-change check refused it, the launch runs the
same clean once to record a fresh measurement, then prepares again and admits or
refuses on the fresh numbers. It prints one line in the same form:

```text
launch cache re-measure: recorded measurement is unstamped or future-dated; logical bytes before 0, after 0, reclaimed 0; outcome checked-clean
```

A measurement that is only stale, with no bound set and every other check
passing, needs no re-measure: it admits as described under "Consumer
enrollment and the recorded measurement". When a stale measurement fails one
of those other checks, the refusal is of the old estimate, so the launch
re-measures and the fresh numbers decide. Its refusals say the same as up's.
Consumer enrollment and `cellctl cache-run` still refuse an invalid measurement,
or one past the bound, and leave the clean to the operator. These launches never clean for size or
free-space pressure on a fresh measurement, never re-measure twice and never
loop. The re-measure is not a read-only measurement, though: it is the full
clean. If its fresh walk finds the cache past its high-water mark or under
pressure, it trims the compiler cache, or removes the roots whole when no
consumer is live, before the launch admits or refuses. Every refusal `up` leaves
to the operator is left to the operator here too.

```sh
cellctl cache example status
cellctl cache example clean
# After externally checking ALL consumers and surviving children have stopped:
cellctl cache example recover --confirm-stopped
```

`status` is dry-run: no initialization, removal or report rewrite. A missing root
is could-not-check, never invented as zero usage. A `checked-clean` result from
either command does not promise a launch will admit: read `launch_shortfall`
(see [Checked-clean is not the same as admissible](#checked-clean-is-not-the-same-as-admissible)). `clean` writes a report and
removes data only under pressure, above the high-water mark or inside the
free-space margin; it does not
force a warm purge. With consumers live, that removal is the compiler-cache
trim only. Recovery only
clears crash custody after explicit operator confirmation. It neither kills tasks
nor removes cache data. Never confirm while a consumer is live.

## Measurements and platforms

The root's `report.json` and `previous.json` retain the latest two live reports
for next-cleanup comparisons. Each complete JSON record includes policy,
filesystem identity, UTC before/after timestamps, logical usage, available bytes,
skipped active records, reclaimed logical bytes, the number and summed logical
bytes of compiler-cache entries the trim removed (`trimmed_build_entries`,
`trimmed_build_bytes`), the trim's `low_water_trim` outcome, the `GOTMPDIR`
sweep's `tmp_sweep` outcome and cleanup failures. The trimmed counts are what the
trim removed, barring a concurrent removal or a partially failed directory
removal; reclaimed bytes are a before/after difference that concurrent
builds can blur. Retention
is bounded; export reports if longer history is needed. Status and dispatch also
emit current JSON, with every character a terminal could act on as a JSON
escape. Failure to persist a live report refuses admission.

### Recorded report size

A reader refuses a `report.json` over 64 KiB, so the recorded report is cut to
fit: each list (`skipped_active`, `swept_stale`, `failures`, and `removed` and
`held` under `tmp_sweep`) keeps its first 8 entries, `omitted` counts the ones
left out by list name, and each entry and `reason` is cut to 512 bytes. The
report a command prints is not cut. A report still over the limit is not
written: the previous one stays and the pass reports the failure.

Usage and reclaimed bytes are **logical**, not allocated blocks. Sparse files,
compression and copy-on-write mean logical reclamation need not equal space
gained; free space is measured again after cleanup. Unavailable measurements are
JSON `null` with a partial/could-not-check outcome, never zero or success. Active
builds can change files during the walk; a disappearance conservatively defers
admission for retry. This is a sampled budget, not a hard write quota.

macOS and Linux use native device/owner metadata, available blocks and advisory
locking. Windows and other platforms explicitly refuse opt-in; cache-off launch
behavior is unchanged. Cross-compilation is not native Windows runtime proof.

Focused fixtures use small synthetic files, race consumers and cleanup including
path replacement, check uncertain custody and typed dispatch recovery, and build
an import-free Go package twice with different HOME values. Toolchain downloads
and proxy access are disabled.

### Mutation gate

Reproducible mutants live in `tools/desk/internal/cellcache/mutations.json`, and
`python3 internal/cellcache/mutate.py` (run from `tools/desk`; `--shard i/n` runs
a slice) plants each one and requires a behaviour test
(`--- FAIL:`) to catch it. It plants them in a temporary copy of the module, so
the checkout is never written and a killed run leaves it clean. Every mutant ends
in one of three states: `CAUGHT`, `MISSED`, or `COULD-NOT-MUTATE` (the mutant
does not compile, its `file` is absolute, escapes the module or is not a file
there, its `old` text is empty, equals `new` or no longer matches, or the suite
timed out; `CELLCACHE_MUTATE_SUITE_TIMEOUT` sets the per-suite limit in seconds,
at most 3600, and by default it is twice the largest `-timeout` in the spec's
test command, at least 300 and at most 3600; any other value, including `nan`, `inf`, zero, a
negative or non-numeric one, is reported as a broken harness, exit 2, before any
suite starts). A timeout, or any error while reading a suite's output, kills the
suite's whole process group. A package that hits its own `go test -timeout`
prints no `--- FAIL:` and judges nothing: a mutant no other package catches is
`COULD-NOT-MUTATE`, never `MISSED`, and a baseline whose only failures are such
timeouts is reported `COULD-NOT-CHECK` for those packages rather than as a broken
harness. The spec's `-timeout` is sized to its slowest package (the cache package
took about 180s on a loaded developer host, so it is 600s). A full run takes
hours, not minutes: it runs the suite 156 times (the baseline, the control and the
spec's 154 mutations), each run about as long as its slowest package, and each one
is capped by the suite limit above, by default 1200s for the shipped spec. A
`--shard i/n` slice still runs the baseline and the control. The gate exits 1 on
any `MISSED` or `COULD-NOT-MUTATE`, and on a could-not-check baseline. The spec's
`control` mutation must be caught or the harness is reported broken (exit 2) with
no per-mutant verdict. SIGTERM and SIGINT stop the running suite and remove the
copy. The map uses its own runner rather than `muhar` because of one case:
`muhar`'s per-mutation run scores a mutant whose build fails as caught (its
schemata mode compiles mutants first and sets non-compiling ones aside, but
those still rebuild per mutation and count as caught), which is tracked in #2639.
Counting a build failure as a catch would hide exactly the stale mutations this
gate must surface.

CI runs the gate through the staged workflow
`ci/staged-workflows/cellcache-mutate.yml`; until a maintainer promotes it to
`.github/workflows/` the gate runs only when someone runs it. The
`TestMutateGate*` tests run on every PR and prove each state and guard above
against a throwaway module. The guards are each checked by planting their
removal and seeing a named test fail, including the group kill on timeout (a
test where the suite's child outlives its shell and holds no pipe), the group
kill when reading output fails, and each bad-timeout value.

## Dispatch destination volumes

On macOS and Linux, `deskdispatch` also checks the item checkout (`--root`) and
its process temporary directory before any forge read, claim, or worktree creation.
These destinations may be on different filesystems from the managed cache. They
inherit the managed cache minimum-free-space floor. Set `DESK_MIN_FREE_BYTES` in
the dispatch process environment to select a separate nonnegative byte floor,
including for dispatches without managed Go caches. With neither setting present,
existing admission behavior is unchanged; `0` disables these destination checks.
The cache's own budget and floor remain governed by its existing policy.

Each checked destination emits a `storage-volume` JSON report with the configured
floor, available bytes, path, dry-run state, and admission outcome. Insufficient
space or an unreadable measurement returns exit 6 (`storage-deferred`) before
claiming work. Free space and retry the same item. Dry-run performs the same
read-only measurements and reports the hold. This is a point-in-time admission
check, not a storage reservation or active-task quota; other writers can consume
space after admission. It does not measure arbitrary custom output destinations.
An explicit nonzero floor on an unsupported platform fails closed.

Cache maintenance streams directory entries, with a limit of 1,048,576 entries per tree/list and 64 directory levels. A cache within a budget of 100 GiB can hold more than the 262,144 entries that other maintenance allows by default, and a pass that gives up records that it could not measure, so every later launch refuses. What the limit bounds is memory, and the time the cache lock is held while a trim lists its entries or whole roots are removed; the walk that measures does not hold the lock. Incomplete accounting reports could-not-check; it grants no fresh clean report, cleanup permission or launch admission. Candidate accumulation is bounded by the same entry limit.

`ASSAY_MAINTENANCE_ENTRY_LIMIT` sets another limit for one command, 1 through 1,048,576, so for the cache it can only lower it. A cache with more entries than that has to be emptied with no live consumer; the refusal prints the `go clean` command for the tree. Invalid values and exhausted budgets fail closed; there is no unlimited fallback. This setting does not change retained-data protections, per-role authority or launch pressure policy. Trees beyond the finite ceiling or depth limit remain incomplete and require owner-assisted layout correction.

The existing cadence supervisor triggers this cache maintenance between completed passes and again at the due boundary when accounting is dirty, stale or otherwise cannot be proved clean. It retains the same owner’s finite inventory and reclamation checks. Interactive mode (`--cadence off`) and initial bounded startup still require operator `cache clean` when accounting refuses, except that `cellctl up` runs that clean itself once on a size, free-space or measurement deferral (see "`cellctl up` cleans once on a reclaimable deferral"), and desk and scratch launches run it once only on an unstamped, future-dated or missing measurement, one past the policy's freshness bound, or one older than five minutes that another check refused (see "Desk and scratch launches re-measure once"). Scratch diagnostic retention remains operator-triggered; no new background service is installed.

The tests measure a cache with 262,145 compiler-cache entries and 75,000 module-cache entries in full with the default limit. The override remains finite; it is a maintenance resource budget, not a launch-policy or retention override.
