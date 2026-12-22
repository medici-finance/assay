---
brief: assay:assay:desk-containers:46
title: Every desk supervisor runs the maintenance pass on a schedule, and cellctl check reports a stale one
why: >-
  Today a desk window clears its temporary folders on a timer, but finished worktrees go only when a
  desk starts, and some windows never trim the build cache. When cleanup stops, nothing says so.
  This gives every window one regular cleanup of all three and makes the health check report when
  it has stopped.
wave: 9
depends: ["desk-containers/45"]
unblocks: []
effort: M
gate: human
risk: {regulatory: no, customer: no, irreversible: yes, sensitive-data: no}
gate-why: >-
  This runs an irreversible deletion every hour with nobody watching, and widens today's timed
  cleanup to finished worktrees. The human chooses whether it is on by default and confirms that the interval, the off switch and the staleness report are
  enough control over it.
decision-trigger: start
issues: []
schema: brief-v2
version: 1
authored: 2026-12-22 by assay-issue-loop-app (scoped from issue #5371)
sources:
  - "Issue #5371: about 73 GB of scratch on one host, none of it reclaimable that day; the 2026-12-21 scope comment names this work."
  - "Ruling C on issue #7280 (https://github.com/medici-finance/assay/issues/7280#issuecomment-7045128391): the scheduled apply waits for the class in desk-containers/45."
  - "Issue #9491: prune leaves directories whose .git file is gone (37.3 GB on one host, where dispatch was refusing reviews for low disk space); it must close before prune is scheduled."
  - "freshness-checked 2026-12-22 @ 631d760dd1 (origin/main): tools/desk/cmd/cellctl/{scratch_maintain.go,cadence.go,desk.go,check.go,envkeys.go,gc.go}, tools/desk/cmd/deskwt/{prune.go,prunesingleton.go}, tools/desk/cmd/deskboot/boot.go, tools/desk/internal/cellcache/maintenance.go. No supervisor schedules prune, and check has no maintenance row."
exec-tier: strong
exec-tier-why: >-
  Yes to (b) two window modes, a child process and three cleaners must agree, and (c) process
  lifetime and overlap faults can survive the tests while deleting files unattended.
domain: complicated
outcome: none
consumers:
  - "tools/desk/cmd/cellctl/: follow-up desk-containers/46 (this brief: the timer, the setting, the retired schedulers and the check row)"
  - "docs/cellctl.md: follow-up desk-containers/46 (this brief: the schedule and the setting)"
  - "docs/cellctl-cli-reference.md: follow-up desk-containers/46 (this brief: the setting and the check row)"
  - "cells that set CELL_SCRATCH_SWEEP_INTERVAL: out-of-scope (the key keeps its meaning; Verify row 6 holds that)"
---

# Brief 46 — Every desk supervisor runs the maintenance pass on a schedule, and cellctl check reports a stale one

## Context

files: `tools/desk/cmd/cellctl/{scratch_maintain.go,cadence.go,desk.go,check.go,envkeys.go,gc.go}`,
`tools/desk/cmd/cellctl/maintain.go` (planned), landed by `desk-containers/45`,
`tools/desk/cmd/cellctl/maintain_schedule.go` (planned),
`tools/desk/cmd/cellctl/maintain_schedule_test.go` (planned),
`tools/desk/cmd/cellctl/scratch_maintain_test.go`,
`tools/desk/cmd/cellctl/startup_guard_test.go`,
`tools/desk/cmd/cellctl/cadence-cache-mutations.json`, `docs/cellctl.md`,
`docs/cellctl-cli-reference.md`, `changelog/cellctl-maintenance-schedule.md` (planned).

facts (freshness-checked 2026-12-22 @ 631d760dd1):

- **The harm, and what this does not reach.** Two separate records. Issue #5371 measured about
  73 GB of scratch on one host with none reclaimable that day: its tasks were never acknowledged
  and were younger than the 168-hour limit. The timed scratch sweep was already running, so more
  frequent cleanup would not have freed it. Issue #9491 records dispatch refusing reviews for low
  disk space on a host where 37.3 GB sat in worktree directories that prune can no longer list.
  This brief frees neither. It removes finished worktrees between desk starts, and trims the
  build cache in windows that never do.
- **What is scheduled today.** `startScratchMaintenance` (`scratch_maintain.go`) sweeps scratch
  inside the supervisor process: first run after 10 minutes (`scratchSweepDelay`), then every
  `CELL_SCRATCH_SWEEP_INTERVAL` (default 6h, floor 1m, `0` off). `cadenceCacheMaintenance` runs
  `cellcache.Maintain` between passes, in cadence mode only.
- **What is not.** No supervisor runs `deskwt prune`; `deskboot` runs it once, when a desk starts
  (`tools/desk/cmd/deskboot/boot.go`). An interactive window never maintains the
  build cache.
- **Old windows run old code.** The scheduler is compiled into the supervisor, so a fix in a newer
  release does nothing until each window restarts.
- **Both modes have a hook.** `runInteractiveHarness` and `runCadencedHarness` (`cadence.go`) each
  start and stop maintenance. A maintenance failure never stops the desk. In interactive mode the
  terminal belongs to the child, so maintenance writes to a log file only.
- **The form to call.** `desk-containers/45` adds `cellctl gc <cell> --role <role> --maintain`:
  unattended, finished work only, one `cell-op-v1` result, refused with `desk-session` or
  `stopped`. It does not exist on the freshness base.
- **Prune has its own debounce.** It skips when another sweep holds its lock or finished less than
  10 minutes ago (`tools/desk/cmd/deskwt/prunesingleton.go`).
- **A known prune defect.** Issue #9491, open on 2026-12-22 with no fix PR: when the OS has deleted
  a worktree's `.git` file, prune clears the registration and leaves the directory on disk. That
  host had 455 such directories of 1,062, holding 37.3 GB. An hourly prune would turn more of them
  into directories that no tool lists.
- **No staleness signal.** `cellctl check` has no row about maintenance.

layering: no new component. The supervisor gains a timer that starts a child process; what may be
removed stays with `desk-containers/45`'s form and its targets. Verify row 3 holds that boundary.

design-fit:
  owner: cellctl's desk supervisor (it owns what runs beside a desk window)
  contract: none (it consumes cell-op-v1)
  retires: [the in-process scratch scheduler, the cadence-only cache maintenance hook]
  weight: verbs +0, flags +0, config keys +1 (`CELL_GC_INTERVAL`), check rows +1, schedulers -1
  why-add: The key is needed to turn deletion off or slow it down. Reusing `CELL_SCRATCH_SWEEP_INTERVAL` was considered; it already means "scratch only" to operators who set it. The check row is needed because a background job that stops is otherwise silent.

**Single point of failure.** If every timer dies, nothing sweeps. The `check` row is the
independent layer: it reads the record of the last completed pass, not the timer, so it fails for
a different reason. Verify row 5 stops the timer and requires the row to fail.

## Read first

- `desk-containers/45` in full, including the ruling its decision record cites.
- `tools/desk/cmd/cellctl/scratch_maintain.go` and `cadence.go`.
- Issue #9491 and its state on the day of pickup.

## Human decision

Desk windows leave finished temporary folders, build caches and git worktrees on the machine. A
cleanup command that may run without a person has been specified. It removes only finished work,
checks each item again just before removal, and obeys the stop flags. No schedule runs it yet.
This decision is whether every running desk window should run it by itself, and how often.

Some cleanup already runs with nobody watching. Every desk window clears finished temporary folders
every six hours. Windows that work in timed passes also trim the build cache, and each desk clears
finished worktrees once when it starts. This would replace the first two with one regular pass and
add two things: finished worktrees go on a timer, and every window trims the build cache.
Temporary folders keep their own six-hour setting.

Each window would clean up after itself, because a machine may run only one desk. Windows that
overlap skip work another has just done. One setting changes the interval or turns cleanup off.
The health check reports when cleanup has not completed for too long.

The cleanup command refuses to start from inside a desk session, as a guard against mistakes. The
schedule starts it outside the session on purpose, so that guard never stops a scheduled run. The
stop flags and the off switch do.

Deletion cannot be undone from the tool. By the existing rules:
- A finished task's temporary folder goes, with any Git data in it, commits never pushed included.
  A task that ended cleanly can go at the next cleanup; one that failed, or was never signed off,
  loses its working files after 24 hours. A task still running is kept.
- A worktree goes only when its commits are merged and no tracked file has changed. An untracked
  file left in it is deleted too. Unmerged commits, changed tracked files and locked worktrees are
  kept.

So the exposure is two things, repeated every hour: work left only in those places is lost by
design, and a fault in a rule could remove more.

Options:
1. **On by default, hourly (recommended)** — every window cleans up from its next restart, with no
   operator action. This removes finished worktrees and excess build cache sooner. It does not end
   every disk problem: temporary folders of tasks that never finished keep most of their files,
   and folders the worktree cleaner can no longer list are separate work.
2. **Built, but off by default** — an operator turns it on for each cell. Safer on day one; cells
   nobody configures keep today's cleanup of temporary folders only, and the health check says
   that the full cleanup is off.
3. **Do not schedule it** — today's partial cleanup stays as it is. Clearing worktrees between
   desk starts stays a command someone must remember to run.

Default if no answer: none — blocks until answered

## Ground rules

- Authoring this brief implements nothing. Implementation is a draft PR on its own branch.
- Never push to main, trigger a workflow or run a mutating infrastructure command.
- Tests use temporary cells, fake child programs and a fake clock. None sweeps a real cell.
- A maintenance failure never stops, delays or writes to a desk's terminal.
- Do not add a removal path or change what counts as finished. If a step needs that, stop and
  report NEEDS_CONTEXT.
- Stop at `implemented`; a non-implementer verifies.

## Task

0. **Check the prerequisites.** If `--maintain` is not on main, or issue #9491 is still open, stop
   and report NEEDS_CONTEXT naming which. Do not schedule the worktrees target around #9491.
1. **Add the setting.** `CELL_GC_INTERVAL` in `envkeys.go`, beside `CELL_SCRATCH_SWEEP_INTERVAL`:
   a duration of at least 1m; `0` turns it off. The default follows the ruling: `1h` for option 1,
   `0` for option 2.
2. **Run the pass as a child.** In `maintain_schedule.go`, a timer first fires after 10 minutes,
   then every interval. Each tick resolves the installed `cellctl` again, so a new release takes
   effect without a restart, and runs `gc <cell> --role <role> --maintain --json`. The child's
   environment is composed without the three desk markers. One pass runs at a time per window; a
   tick that finds one running is dropped. When the desk stops, the child is cancelled and waited
   for. A child that outlives a fixed bound is stopped and recorded as failed.
3. **Use it in both modes.** Start and stop it in `runInteractiveHarness` and
   `runCadencedHarness`. Every desk runs its own timer and needs no other desk or supervisor.
4. **Leave one scheduler.** Remove `startScratchMaintenance` and `cadenceCacheMaintenance` and
   their call sites. The scratch target keeps honouring `CELL_SCRATCH_SWEEP_INTERVAL`, `0`
   included, through `SweepIfDue`. Move the behaviour the retired tests and
   `cadence-cache-mutations.json` protect to the new path; do not just delete them.
5. **Record each pass.** Append one line per pass to `run/maintenance.log`, bounded as
   `run/scratch-maintenance.log` is today, and write the last completed pass (time, outcome, role)
   atomically to one state file for the cell. A refused, failed or partial pass is recorded with
   its reason and does not count as completed. The state file only informs; no desk relies on another having swept.
6. **Report staleness.** Add one row to `cellctl check`:
   - passes when a pass completed within three intervals;
   - fails when the last completed pass is older, or when none completed and a desk has been up
     longer than three intervals; it names the last outcome and the log;
   - says "off" when the interval is `0`, and "held" with the flag's path when a stop flag is set;
   - reports could-not-check when the state file cannot be read.
7. **Documents.** Describe the schedule, the setting, the log and the check row in
   `docs/cellctl.md` and `docs/cellctl-cli-reference.md`, and say that windows opened before this
   release need one restart to gain it.

## Interface contract

- `CELL_GC_INTERVAL`: a duration, `0` for off.
- The state file and log are cellctl's own. Other tools read the state through `cellctl check`.
- Out of scope, and still open on issue #5371: retiring scratch tasks that were never
  acknowledged, and the free-space request `deskdispatch` makes.

## Definition of Done

- One scheduler remains, and it runs in both window modes.
- Verify rows 1 to 8 pass and each is red on the delivery's base.
- The remaining scratch, cache and cadence tests pass.

## Verify

Rows 1 to 6 are planned tests: each must be red on the base because the test does not exist there.

| # | Class | Env | Command | Expect |
|---|---|---|---|---|
| 1 | check | tree | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run '^TestMaintainSchedule$' > "$o" 2>&1 && grep -F -- '--- PASS: TestMaintainSchedule ' "$o")` | Named PASS (planned). With a fake clock, in interactive and in cadence mode: nothing before the delay, then one pass per interval; `0` never runs; a value under the floor is refused; an overlapping tick is dropped. With one desk alone, passes still run. |
| 2 | check +flow | tree | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run '^TestMaintainScheduleFlow$' > "$o" 2>&1 && grep -F -- '--- PASS: TestMaintainScheduleFlow ' "$o")` | Named PASS (planned). A supervisor started with all three desk markers set runs the real built binary as its child on a fixture cell. The finished scratch task and the merged worktree are removed, the live task stays, the state file records a completed pass, and the check row passes. |
| 3 | check +mutation | tree | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run '^TestOneMaintenanceOwner$' > "$o" 2>&1 && grep -F -- '--- PASS: TestOneMaintenanceOwner ' "$o")` | Named PASS (planned). A walk of the non-test source finds one scheduler and no in-process call to a sweep or cache removal from a supervisor path. A planted second caller is reported by name. |
| 4 | check | tree | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run '^TestMaintainChildLifecycle$' > "$o" 2>&1 && grep -F -- '--- PASS: TestMaintainChildLifecycle ' "$o")` | Named PASS (planned). The child is resolved at each tick, so a binary replaced between ticks is the one that runs. Desk stop cancels it and leaves no process. A failing, hanging or missing child is logged, the desk keeps running, and an interactive terminal receives no bytes. |
| 5 | check +mutation | tree | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run '^TestCheckMaintenanceStale$' > "$o" 2>&1 && grep -F -- '--- PASS: TestCheckMaintenanceStale ' "$o")` | Named PASS (planned). With the timer disabled and the setting on, the row fails after three intervals. It passes on a recent pass, says off at `0`, says held with the flag's path, and reports could-not-check on an unreadable state file. A refused, failed or partial pass does not refresh it. |
| 6 | check +neighbour | tree | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run '^TestScratchIntervalKept$' > "$o" 2>&1 && grep -F -- '--- PASS: TestScratchIntervalKept ' "$o")` | Named PASS (planned). `CELL_SCRATCH_SWEEP_INTERVAL` still sets how often scratch is swept, and `0` still turns that target off while the others run. |
| 7 | check +dereference | tree | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run '^TestMaintainDocsMatch$' > "$o" 2>&1 && grep -F -- '--- PASS: TestMaintainDocsMatch ' "$o")` | Named PASS (planned). The default and floor stated in `docs/cellctl.md` equal the declared key's. A planted wrong default fails. |
| 8 | check | tree | `grep -n -F 'CELL_GC_INTERVAL' tools/desk/cmd/cellctl/envkeys.go && statusgen --root . --consumers --brief desk-containers/46 --delivery "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA"` | The key is found (red on base), and the summary reads `3 corroborated, 0 disproved, 1 unchecked`. The one UNCHECKED obligation is the `out-of-scope` entry for `CELL_SCRATCH_SWEEP_INTERVAL`. |

After release, one house confirms on a real host that a pass completed within an hour of a
restart. That is an operational check for the daily system report, not a Verify row.

## Pre-mortem

| Failure mode of the work | Caught by |
|---|---|
| The child inherits the desk markers and refuses every time | row 2 |
| Cleanup stops and nobody notices | row 5 |
| Interactive windows are missed again | row 1 |
| Two schedulers sweep the same thing | row 3 |
| The child garbles the terminal or outlives the desk | row 4 |
| A release fixes cleanup but old windows keep the old code | row 4 for later releases; the first restart is documented |
| An operator who had turned scratch sweeping off finds it on | row 6 |
| Hourly prune strands directories with no `.git` file | Task 0; no row, because the fix belongs to issue #9491 |
| Many desks on one host pay for the same walk | prune's debounce and fresh cache accounting exist already; cost is review-only |

## Evidence
<!-- appended at implementation time: one row per Verify item, filled by someone who did NOT implement. -->

## Review
Gate: human (from frontmatter). The reviewer records the verdict and date.
