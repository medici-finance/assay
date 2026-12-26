---
brief: assay:assay:desk-containers:25
title: "`cellctl desk --force` — diagnose a failed desk boot, repair what it can, ask before each destructive step, `-y` answers yes"
why: >-
  A `cellctl desk` boot fails for a dozen different reasons — a stale role lease, a role worktree
  that will not merge main, a fetch that failed, storage admission. Each failure prints its own
  fix, and the operator has to read it, run it, and retry, one failure at a time. There is no
  single "get this desk running again" command. `--force` runs the boot, and on each known
  failure applies the matching repair: safe repairs run at once, destructive ones are named and
  confirmed first, and `-y` confirms them all. Failures another verb already owns (the reconcile
  preflight, `cellctl reset`, `deskwt`) stay with that verb.
wave: 2
depends: ["desk-containers/10"]
unblocks: []
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
version: 7
authored: 2026-10-13 by the-desk (assay:author-brief, opus-5.5; requested by the driver); revised 2026-10-14 for review rounds 1-4 (security and correctness)
sources:
  - "Driver request 2026-10-13: a `force` option on desk start that attempts to fix whatever stopped the boot; it may ask before anything destructive; `-y` assumes yes and asks nothing"
  - "tools/desk/cmd/cellctl/desk.go cmdDesk — the cockpit refusal, the reconcile preflight call, the house-only role lease (cellcadence.AcquireRole, --end-stale-lock-holder)"
  - "tools/desk/cmd/cellctl/reconcile.go (landed in #2884 for issue #2880) — the reconcile preflight: its `[y/N]` prompt (`readYes`), its pid-and-start-time proof, its cadence clearing, and its recorded 'deliberately no --yes' decision. This brief leaves all of it unchanged."
  - "tools/desk/internal/deskkit/lockholder.go — AcquireHeld / Diagnose / recoverStale: the proven-stale holder path this brief reuses, never re-implements"
  - "tools/desk/cmd/cellctl/git.go fetchMainUnderLock / mergeRoleWorktree / worktreeViaDeskwt — the fetch, merge and worktree failure sites; the `cellctl-fetch.lock` handling the boot already owns; mergeRoleWorktree aborts a conflicting merge before it refuses"
  - "tools/desk/cmd/cellctl/launch.go deskLaunch — storage admission (exit 6), the deskwt-created role worktree symlink, the `live session` worktree lock every boot takes, and scrubbedDeskLaunch's session lock and `has-session` check, which run after the worktree step"
  - "tools/desk/cmd/cellctl/lock.go takeSessionLock (exit 4), main.go die (exit 3) / exitWith"
  - "tools/desk/cmd/cellctl/cell.go loadCellWithKind — the per-run `--kind` override (CELL_KIND_OVERRIDE_INTERNAL) replaces `c.Kind` and records `c.KindOverride`; the persisted kind is `CELL_KIND` in cell.env; desk.go puts the role worktree at `<cell>/worktrees/<role>` for every kind"
  - "tools/desk/cmd/cellctl/comms_startup.go commsPreflight — the existing refusal of house-only authority under a per-run kind (`comms requires a persisted house cell kind`), which the destructive-row gate mirrors"
  - "tools/desk/cmd/cellctl/up.go cmdUp — `up --kind <k> --set` persists `CELL_KIND` before any window launches, and each role window runs a child `cellctl desk ... --kind <k>`; scrubbed `up` already refuses unless `statusLine()` reads `stopped`"
  - "tools/desk/cmd/cellctl/set.go applyEnvKVs / validateKindChange — the ONE write path for every persisted `CELL_KIND` change (`set`, `desk --set`, `up --set`); today it checks only the target kind's required keys, never whether a session is live"
  - "tools/desk/cmd/cellctl/status.go statusLine, down.go cmdDown — the liveness reads main already has: the scrubbed session lock (`run/lock.d` pid) and the cell's tmux session (`tmux has-session -t <session>`)"
  - "tools/desk/cmd/cellctl/cell.go loadCell and reset.go resetCell — the `.reset-in-progress` refusal, and why re-running reset is not a repair this brief may take"
  - "tools/desk/cmd/cellctl/reset.go resetDirectoryInside — the containment helper; #2851 — its open symlink defect"
  - "tools/desk/cmd/deskdispatch/references/common-clauses.md — Git worktree pruning remains with `deskwt`"
  - "docs/streams/desk-containers/brief-21-doctor.md (`cellctl doctor`, apply interactive-only) and brief-24-gc.md (`cellctl gc`, keeps dirty and unmerged worktrees) — the neighbouring verbs this brief draws its boundary against"
  - freshness-checked 2026-10-14 @ e4df633dc (origin/main) — no `--force`, `-y` or `--yes` on `cellctl desk`; the reconcile preflight is the only `[y/N]` prompt in cellctl; nothing in cellctl exits 5; cell kinds are k8s, house, container and scrubbed; `desk`, `up` and `show` accept a per-run `--kind`; `cellctl set <cell> --kind` changes the persisted kind
domain: complicated
consumers:
  - "docs/cellctl.md (the `desk` verb gains `--force` and `-y/--yes`): follow-up desk-containers/25 (this brief; flips to fixed-here when the implementation edits the path)"
files:
    - tools/desk/cmd/cellctl/cobra.go
    - tools/desk/cmd/cellctl/desk.go
    - tools/desk/cmd/cellctl/up.go
    - tools/desk/cmd/cellctl/set.go
    - tools/desk/cmd/cellctl/git.go
    - tools/desk/cmd/cellctl/repair.go
    - tools/desk/cmd/cellctl/repair_test.go
    - docs/cellctl.md
    - changelog/desk-containers-25-desk-force.md
checks:
  - id: "1"
    class: host
    run: cd tools/desk && go build ./... && go vet ./cmd/cellctl/
    expect:
      - {kind: exit, op: ==, value: "0"}
  - id: "2"
    class: host
    run: 'cd tools/desk && go test ./cmd/cellctl/ -run ''^TestRepairRows$'' -count=1 -v > "${TMPDIR:-/tmp}/r25.out" 2>&1 && grep -F -e ''--- PASS: TestRepairRows'' "${TMPDIR:-/tmp}/r25.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'output holds `--- PASS: TestRepairRows`. The suite covers each safe and destructive row on a persisted house cell run with no `--kind`. Each row''s case induces its failure in a temp cell and runs `desk --force -y` with a stub harness, then asserts that the repair ran and the boot reached the harness. The worktree case also asserts the role branch did not move. The stale-holder case uses a holder whose recorded role child has exited, the state `Diagnose` reads as stale.'
  - id: "3"
    class: host
    tags: [neighbour, dereference]
    run: 'cd tools/desk && go test ./cmd/cellctl/ -run ''^TestRepairPreservesState$'' -count=1 -v > "${TMPDIR:-/tmp}/r25.out" 2>&1 && grep -F -e ''--- PASS: TestRepairPreservesState'' "${TMPDIR:-/tmp}/r25.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'output holds `--- PASS: TestRepairPreservesState`. A role worktree that is dirty (a tracked edit plus an untracked file) and conflicts with main ends with `refs/heads/rescue/<role>-<stamp>`, asserted with `git show-ref --verify` (never `rev-parse`), whose commit holds both files and whose parent is the role branch''s HEAD. The role branch (`git rev-parse <role branch>`) is unchanged, and so is no other existing ref (`git for-each-ref` before and after differ only by the new `refs/heads/rescue/` ref and the fresh branch; no `<git-dir>/rescue` path exists). `git worktree list` shows the aside tree at `<wt>.aside-<stamp>`, still registered and locked with the rescue reason, and its `git status --porcelain` output equals the pre-repair output (the untracked file still untracked). The fresh worktree at `<wt>` was added with no `prune`, no `remove` and no `-f`. Nothing is deleted. A pre-existing `refs/heads/rescue/` ref of the same name is left untouched and the row is refused before any write: `git for-each-ref`, `git count-objects -v`, the worktree list and the role worktree''s files are unchanged.'
  - id: "4"
    class: host
    tags: [flow, risk-bearing]
    run: 'cd tools/desk && go test ./cmd/cellctl/ -run ''^TestRepairLiveHolderRefused$'' -count=1 -v > "${TMPDIR:-/tmp}/r25.out" 2>&1 && grep -F -e ''--- PASS: TestRepairLiveHolderRefused'' "${TMPDIR:-/tmp}/r25.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'output holds `--- PASS: TestRepairLiveHolderRefused`. A live, current lease holder with `--force -y` exits non-zero. The holder process is still running afterwards, and the output names `cellctl down`.'
  - id: 4b
    class: host
    tags: [flow, risk-bearing]
    run: 'cd tools/desk && go test ./cmd/cellctl/ -run ''^TestRepairNonHouseNoDestructive$'' -count=1 -v > "${TMPDIR:-/tmp}/r25.out" 2>&1 && grep -F -e ''--- PASS: TestRepairNonHouseNoDestructive'' "${TMPDIR:-/tmp}/r25.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'output holds `--- PASS: TestRepairNonHouseNoDestructive`. A scrubbed cell with a live session (session-lock pid alive) and a k8s cell, each with a dirty role worktree that conflicts with main, are run with `--force -y` and no TTY. Each exits with today''s merge-refusal code and message. Override cases, each with a live session on the shared role worktree and `--force -y` with no TTY: (i) a persisted scrubbed cell that carries `CELL_ROOTS`, run with `--kind house`; (ii) a persisted house cell, run with `--kind house`. Each refuses every destructive row and exits with today''s code. Reverse path: (iii) a persisted house cell run with `--kind k8s` (no `--force`) exits 3 with the house-runs-as-house line before any fetch, lease or worktree step. (iv) the same cell run as `up --kind k8s --set` exits 3 with the same line naming `up`, launches no window, and leaves cell.env byte-identical. In every case the worktree''s files, its lock, `git for-each-ref` and `git worktree list` are unchanged, `git for-each-ref refs/heads/rescue/` prints nothing, and no `<git-dir>/rescue` path exists.'
  - id: 4c
    class: host
    tags: [flow, risk-bearing]
    run: 'cd tools/desk && go test ./cmd/cellctl/ -run ''^TestKindChangeRequiresStopped$'' -count=1 -v > "${TMPDIR:-/tmp}/r25.out" 2>&1 && grep -F -e ''--- PASS: TestKindChangeRequiresStopped'' "${TMPDIR:-/tmp}/r25.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'output holds `--- PASS: TestKindChangeRequiresStopped`. A persisted scrubbed cell that carries `CELL_ROOTS`, with a live session lock (pid alive): `cellctl set example-cell --kind house` exits 3, names `cellctl down`, and leaves cell.env and its backup set byte-identical. The same refusal holds for `CELL_KIND=house` through `set`, and on a cell with a live tmux cell session or a role lease with a live holder. After `cellctl down`, the same `set` succeeds. Re-writing the current kind (`set --kind scrubbed` on that live cell) is not a change and is not refused by this check. With the kind change refused, `cellctl desk example-cell worker-desk --force -y` with no TTY on that still-scrubbed cell, its role worktree dirty and conflicting with main, exits with today''s merge-refusal code, and the live tree''s files, its lock, `git for-each-ref` and `git worktree list` are unchanged.'
  - id: "5"
    class: host
    tags: [flow]
    run: 'cd tools/desk && go test ./cmd/cellctl/ -run ''^TestRepairPrompt$'' -count=1 -v > "${TMPDIR:-/tmp}/r25.out" 2>&1 && grep -F -e ''--- PASS: TestRepairPrompt'' "${TMPDIR:-/tmp}/r25.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'output holds `--- PASS: TestRepairPrompt`. Answering `n` or empty skips the repair and keeps today''s exit code. No TTY and no `-y` exits 5 and prints the fixed line before any state changes, checked by snapshotting the cell dir, the repository''s refs (`git for-each-ref`) and its worktree list. `-y` without `--force` exits 1.'
  - id: "6"
    class: host
    run: 'cd tools/desk && go test ./cmd/cellctl/ -run ''^TestRepairBounded$'' -count=1 -v > "${TMPDIR:-/tmp}/r25.out" 2>&1 && grep -F -e ''--- PASS: TestRepairBounded'' "${TMPDIR:-/tmp}/r25.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'output holds `--- PASS: TestRepairBounded`. A failure that recurs after its repair stops after one attempt, and no run makes more than 5 repairs.'
  - id: "7"
    class: host
    run: 'cd tools/desk && go test ./cmd/cellctl/ -run ''^TestRepairLeavesOwnedRefusals$'' -count=1 -v > "${TMPDIR:-/tmp}/r25.out" 2>&1 && grep -F -e ''--- PASS: TestRepairLeavesOwnedRefusals'' "${TMPDIR:-/tmp}/r25.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'output holds `--- PASS: TestRepairLeavesOwnedRefusals`. With `--force -y` and no TTY, each case is refused as it is today and changes nothing: an unfinished cadence checkpoint (`checkpoint.json` still present; the reconcile preflight''s own refusal is printed), a `.reset-in-progress` marker (names `cellctl reset`), a dangling worktree registration (names `deskwt prune`; `git worktree list` unchanged), and a symlinked role worktree (the link and its target are unchanged).'
  - id: "8"
    class: host
    run: cd tools/desk && go test ./cmd/cellctl/ -count=1
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: The whole package passes, including the CLI docs-parity and shape tests, the existing reconcile and reset tests, and `TestBinaryContainerKindRefusesPolicy` and `TestBinaryRoleContextRefusals/container_cell` on their persisted container fixtures (Task 2).
  - id: "9"
    class: host
    run: cd tools/desk && go test ./internal/deskkit/ -run 'Lock' -count=1
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: The stale-holder path the repair calls is unchanged.
  - id: "10"
    class: host
    run: 'statusgen --root . --lint > "${TMPDIR:-/tmp}/r25-lint.out" 2>&1 && grep -q ''^LINT: PASS'' "${TMPDIR:-/tmp}/r25-lint.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'the lint output ends `LINT: PASS`'
  - id: 10a
    class: host
    run: statusgen --root . --consumers --brief desk-containers/25
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the `consumers:` routing holds against the branch diff
  - id: "11"
    class: model
    tags: [flow]
    target: On a scratch cell whose persisted kind is **house** (run with no `--kind`), whose role worktree is a real directory under the cell (no `deskwt` on PATH), with a prior `cellctl desk` stopped by `kill -STOP` and a dirty role worktree that conflicts with main. (a) Run `cellctl desk example-cell worker-desk --force`. (b) `kill -CONT` the prior desk, run `cellctl down example-cell`, then re-run the same command, answering `y`.
    text: |-
      What to look at: On the scratch house cell the row describes. (a) `cellctl desk example-cell worker-desk --force` with the prior desk stopped by SIGSTOP: it refuses, names `cellctl down`, sends no signal, and the stopped process still exists. (b) SIGCONT, `cellctl down example-cell`, run again and answer `y`: exactly one prompt, naming the rescue ref by full refname and the aside path; the desk launches; `run/repair.log` holds that line; `git show-ref --verify refs/heads/rescue/worker-desk-<stamp>` exits 0; `git worktree list` shows the aside tree registered and locked. The transcript is recorded. No scratch cell: could not check.
      (a) The stopped desk's role child is still alive, so `Diagnose` reads the holder as current: the run refuses, names `cellctl down`, sends no signal, and the stopped process still exists. (b) One prompt appears, naming the rescue ref by its full refname and the aside path. The desk launches. `run/repair.log` holds that line. `git show-ref --verify refs/heads/rescue/worker-desk-<stamp>` exits 0, and `git worktree list` shows the aside tree registered and locked. Record the transcript. No scratch cell available → could-not-check.
  - id: I1
    class: host
    tags: [flow, mutation]
    run: '(o=$(mktemp) && trap ''rm -f "$o"'' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run ''^TestRepairDeskInstances$'' > "$o" 2>&1 && grep -F -- ''--- PASS: TestRepairDeskInstances '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestRepairDeskInstances \('}
    text: 'Named test executes (zero matching tests is not a pass); Instance repair never touches paused peer or replaces an unknown owner; an old reader refuses required instance capability. Mutation: repair by role without instance identity makes the test fail.'
    unmatched:
      - 'What the test itself contains, which its PASS line does not show: instance repair never touches a paused peer or replaces an unknown owner; an old reader refuses the required instance capability'
      - 'Mutation, not run by this command: repair by role without instance identity; the test must fail'
  - id: F1
    class: model
    target: 'Does check I1 catch the faults that its words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check I1: Mutation: repair by role without instance identity makes the test fail. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
---

# Brief 25 — `cellctl desk --force`: repair a failed desk boot

> **Requested amendment — 25 October 2026:** the [desk-instance contract](../../proposals/non-ci-architecture/30-desk-instances-and-rolling-replacement.md) and the Task/Verify additions below amend this unfinished delivery. Earlier singleton/sequential source accounts remain history; unchanged acceptance and gates remain.


## Context
files:
- `tools/desk/cmd/cellctl/cobra.go` — declare `--force` and `-y`/`--yes` on `desk` only (beside `--end-stale-lock-holder`), never on `up`
- `tools/desk/cmd/cellctl/desk.go` — route each known refusal through the repair table below when `--force` is set; refuse a per-run non-house `--kind` on a persisted house cell (see Liveness), with or without `--force`
- `tools/desk/cmd/cellctl/up.go` — `cmdUp` refuses a per-run non-house `--kind` on a persisted house cell before its reconcile preflight and before any `--set` persist, with or without `--set` (see Liveness)
- `tools/desk/cmd/cellctl/set.go` — a `CELL_KIND` change through `applyEnvKVs` (so `set`, `desk --set` and `up --set` alike) refuses unless the cell is stopped (see Liveness)
- `tools/desk/cmd/cellctl/git.go` — under `--force` only, `mergeRoleWorktree` hands its refusal back to the repair table instead of dying; without `--force` its message and exit code are unchanged
- `tools/desk/cmd/cellctl/repair.go` (planned) (new: the repair table, the per-row prompt, the repair log)
- `tools/desk/cmd/cellctl/repair_test.go` (planned) (new)
- `docs/cellctl.md` — the `desk` verb's `--force` / `-y` section
- `changelog/desk-containers-25-desk-force.md` (planned)

facts:
- **How a boot fails today.** Most refusals reachable from `cellctl desk` go through `die()`, which prints `cellctl: <msg>` and exits 3 (`main.go`). Two do not: the storage-admission refusal in `deskLaunch` exits 6 (`launch.go`, `exitWith(6)`), and the session-lock refusal exits 4 (`lock.go`, `exitWith(4)`). `--force` turns these refusals into a table of `{detect, classify, repair}` rows. A failure with no row stays exactly as it is today: same message, same exit code. Nothing in cellctl exits 5 today; this brief gives 5 one meaning (below).
- **What `--force` does not own.** Three repairs already have an owner, and `--force` neither duplicates nor overrides them:
  - **The reconcile preflight** (`reconcile.go`, landed in #2884 for issue #2880) runs before the lease on every `cellctl desk` in a house-kind cell. It proves an unfinished cadence checkpoint or orphan dead by pid and start time, and clears it on one `[y/N]` confirmation. It records a decision: "There is deliberately no --yes flag: clearing stays a human act." `--force` leaves the preflight exactly as it is: it runs first, unchanged, and `-y` never answers its question. Off a TTY it refuses as it does today, so `--force -y` off a TTY does not clear cadence state. That stays a human act.
  - **`cellctl reset`** owns an interrupted reset. Its executor stops every process in the cell scope, runs `worktree remove --force --force` and `RemoveAll` on the cell worktree directory, and in hard mode runs `clean -ffdx` and `branch -D`. Its marker records no mode. A re-run therefore cannot be made preserving from here, so the `.reset-in-progress` refusal is a `never` row.
  - **`deskwt`** owns git worktree pruning (common clauses: "Git worktree pruning remains with `deskwt`"). A registration whose directory is gone is a `never` row that names `deskwt prune`.
- **Three classes, decided per row in code, never by the operator:**
  - **safe** — runs without asking, on every cell kind:
    - re-fetch after a transient fetch failure, with bounded retries;
    - `cellctl cache <cell> clean` when storage admission refused (the exit-6 site). This cleans only the cell's own managed cache.
  - **destructive** — named and confirmed first, and only on a persisted house cell run with no per-run `--kind` (see Liveness):
    - ending a proven-stale role-lease holder;
    - rescuing a role worktree that will not merge main into an off-branch rescue ref under `refs/heads/rescue/`, moving it aside, and cutting a fresh one (one row, one prompt; below).
  - **never** — reported with the manual fix, no repair offered:
    - config and usage errors, model-policy refusals, comms config, shim generation, harness-specific failures;
    - a role lease or session lock held by a LIVE session (the exit-4 site, and a scrubbed cell's `has-session` refusal);
    - every destructive row on a cell whose persisted kind is k8s, scrubbed or container, and on any run that carries a per-run `--kind`, whatever its value;
    - an interrupted reset (`.reset-in-progress`): names `cellctl reset <cell>`;
    - a dangling worktree registration: names `deskwt prune`;
    - an unremovable `FETCH_HEAD`;
    - an unavailable explicit cockpit (`desk.go` refuses rather than replaces it, by recorded design): names `--cockpit tmux`;
    - anything the reconcile preflight refused;
    - a role worktree that is, or resolves through, a symlink (see Containment);
    - anything the table does not name.
- **Liveness comes before any destructive row.** A destructive row may run only once this invocation itself holds the proof that no live session owns the role. Today only a house run has that proof before the worktree step: `cmdDesk` takes the role lease (`cellcadence.AcquireRole`) before `deskLaunch`, and only when the run's kind is house. On a scrubbed run, the session lock (`takeSessionLock`, exit 4) and the `tmux has-session` check run in `scrubbedDeskLaunch`, after `deskLaunch` has already merged main into the role worktree. On a k8s run, nothing establishes liveness before that merge. A repair hooked to the merge failure could therefore commit or move a running desk's tree before the live-session refusal ever runs. The `live session` worktree lock that every boot takes records no pid, so this brief never reads it as a liveness signal in either direction. The lease is the proof.
  - **The gate keys on the persisted kind, never the run's kind.** The run's kind is not a property of the cell: `--kind` on `desk` (and `up`) replaces `c.Kind` for one run (`loadCellWithKind`), every kind shares the role worktree path `<cell>/worktrees/<role>`, and a scrubbed or k8s cell carries `CELL_ROOTS` whenever it was made with roots, so it loads as house under `--kind house`. A destructive row therefore runs only when the `CELL_KIND` line in cell.env itself reads `house` AND the run carries no per-run `--kind` (`c.KindOverride == ""`). The gate parses cell.env alone, with the same parser `loadCell` uses, into an environment that holds nothing from the process; it never reads `c.Env`, which falls through to the process environment when a hand-edited cell.env lacks the line. A missing or empty line means not house. This is the persisted-kind test `commsPreflight` applies to comms, made strict and read from the file: any `--kind`, even `--kind house`, makes every destructive row `never`. Every other run keeps today's merge refusal, and only the safe rows run.
  - **Closing the reverse path.** A live session in the shared role worktree that never took the lease would let a later `--force` run find the lease free. Three paths lead there, and this brief closes each where main can see it:
    - **A per-run non-house kind on a persisted house cell** (`--kind k8s`, `--kind scrubbed`, `--kind container`). `cmdDesk` refuses it as its first step, with or without `--force` and with or without `--set`. It dies with exit 3 and `cellctl: desk: a house cell runs as house; change the persisted kind with cellctl set <cell> --kind <k> on a stopped cell`. The refusal sits after `loadCellWithKind`, so a `--kind` whose own precondition fails at load (`--kind container` with no `CELL_CONTAINER_LAUNCHER`) still refuses with today's load message. It replaces today's `desk <house cell> --kind <k> --set`, which persists `CELL_KIND=<k>` (`desk.go` L203-L205): that persist path is refused on a house cell, and the line points to `cellctl set`, whose kind change has the stopped-cell check below.
    - **The same through `up`.** `up` does not launch k8s or house windows through its own `cmdDesk`: each window runs a child `cellctl desk ... --kind <k>`, and `up --kind <k> --set` persists `CELL_KIND=<k>` before any window starts, so the child would load a cell that is no longer house. `cmdUp` therefore makes the same refusal itself, with `up` in place of `desk`, as its first step: before its reconcile preflight, before any `--set` persist (`up.go` L413-L415) and before any window opens, so cell.env is byte-identical after the refusal. `up <house cell> --kind <k> --set` is refused the same way as on `desk`.
    - **A change of the persisted kind while a session is live.** `cellctl set <cell> --kind house` (or `CELL_KIND=house`), `desk --kind <k> --set` and `up --kind <k> --set` all write through `applyEnvKVs`. A `CELL_KIND` change there (a new value that differs from the file's current line) refuses with exit 3, nothing written, unless the cell is stopped by every liveness read main has: `statusLine()` reads `stopped` (no scrubbed session lock), `tmux has-session -t <session>` finds no cell session, and no role lease has a live holder other than this process (`deskkit.Diagnose`; a `desk --set` run that already holds its own lease is not refused by it). The message names `cellctl down <cell>`.
    - **Declared residuals.** Main records nothing for a session that holds no role lease, no scrubbed session lock and no window in the cell's tmux session: today a k8s-kind `cellctl desk` run directly in a terminal or under the herdr or orca cockpit, and a container-kind session. A kind change cannot see such a session. Sessions launched before the implementation ships are the second residual. `docs/cellctl.md` gives the operator rule for both: stop every desk of the cell (`cellctl down <cell>`, and close any desk started directly in a terminal) before changing `CELL_KIND`, and before the first `--force` run after a change or after upgrading.
  - **Trust model.** The persisted-kind gate guards against operator error, not a hostile session. A session running as the operator's user can already rewrite cell.env or run git in its own tree, so this gate grants such a session no new authority; the same holds for the comms preflight it mirrors.
- **Destructive here means "changes state the operator may want", never "loses it".** Each destructive repair preserves what it displaces, and the prompt names where it goes.
  - **The non-merging role worktree** is one row with one prompt, naming the rescue ref by its full refname and the aside path. When `mergeRoleWorktree` refuses, it has already aborted any merge it started, so the tree is as the session left it. The row never commits on, resets, or moves the role branch. It:
    1. Checks the rescue ref's name first: if `git show-ref --verify --quiet refs/heads/rescue/<role>-<UTC stamp>` finds it, or the aside path `<wt>.aside-<UTC stamp>` already exists, the row is refused before anything is written, objects included. The ref is always spelled with its full refname. A bare `rescue/...` passed to `update-ref` lands at `<git-dir>/rescue/...`, outside `refs/`: `rev-parse` still resolves it, but `for-each-ref` does not list it and `gc --prune=now` drops the commit it alone keeps (git 2.56).
    2. Builds the rescue commit off-branch. It seeds a temporary index from HEAD (`GIT_INDEX_FILE=<tmp> git read-tree HEAD`), stages the whole tree into that index, untracked files included (`git add -A` under the same `GIT_INDEX_FILE`), writes it (`write-tree`), commits it with the cell's commit identity (`commit-tree <tree> -p HEAD`), and points the new `refs/heads/rescue/<role>-<UTC stamp>` at it, create-only (`update-ref refs/heads/rescue/<role>-<UTC stamp> <commit> ""`), so a ref that appears between the check and the write is still never overwritten. The real index, the working tree and the role branch are untouched. A clean tree gets the rescue ref at HEAD.
    3. Runs `git worktree unlock <wt>`, then `git worktree move <wt> <wt>.aside-<UTC stamp>`, then `git worktree lock --reason "cellctl <cell>/<role> rescue aside"` on the moved tree. The aside tree keeps its files, index and branch exactly as they were. If `move` fails, the row re-locks `<wt>` with the boot's own `live session` reason, stops the boot with the move error, and names the rescue ref it already wrote by its full refname, so the role tree is never left unlocked.
    4. Cuts a fresh worktree at `<wt>` from the fetched main on a new `<cell>-cell/<role>-<stamp>` branch, with a plain `worktree add` and no `-f`.

    `move` keeps the aside tree a valid, registered, locked worktree, so nothing needs pruning and no registration dangles. A plain rename would leave a missing-but-locked registration that only `add -f -f`, `prune` or `remove` could clear. Because the rescue commit is never on the role branch, the session's untracked files (a stray `.env` or token file included) never reach a branch the desk keeps working on or later pushes. They exist only in the local `refs/heads/rescue/*` ref and the aside tree, both of which are never pushed.
  - **A lease holder** gets SIGTERM only, and only when `deskkit.Diagnose` proves it stale: it holds the lock but its recorded role child has exited, and it is the same cell, the same role, a `cellctl` command, and not the current pid. This is exactly the `--end-stale-lock-holder` path from `tools/desk/internal/deskkit/lockholder.go`; `--force` calls it and never re-implements it. Never SIGKILL.
- **Displaced state is kept until a human removes it.** `--force` never deletes an aside tree or a rescue ref, and no verb does it automatically. Rescue refs live under `refs/heads/rescue/`, so `for-each-ref` lists them and `git gc` keeps their commits. Brief 24's `cellctl gc` keeps any worktree with uncommitted changes or an unmerged, unpushed branch, so it leaves both alone. `cellctl reset`, a human act, does sweep them: its `RemoveAll` of the cell worktree directory takes the aside trees, and `--hard` runs `branch -D` on every `refs/heads/*` branch but main, rescue refs included (reset.go L358-L379 at main). `docs/cellctl.md` names the manual step: review, then remove the aside tree through `deskwt` and delete the ref by hand. It also states that rescue refs and the aside tree's branch are local recovery state that is never pushed: they can hold untracked files, so any of their content bound for a remote needs a secret check first. Adopting them into `gc` would be a follow-up to brief 24, not part of this brief.
- **A live session is out of scope.** A role lease or session lock held by a live, current holder means a desk is already running. `--force` does not end it, even with `-y`. It prints the holder and `cellctl down <cell>` as the manual step. Ending a running desk kills its in-flight agents and loses their unsaved work, and that loss cannot be undone. Whether `--force` should ever do that is a separate decision for the driver, not this brief.
- **Prompts.** One prompt per destructive repair, naming the failure, the action, and where the displaced state goes, e.g. `role lease held by pid 4121 (stale: cellctl desk, its role child 4130 has exited). End it with SIGTERM? [y/N]`. Default is No. Anything but `y`/`yes` declines, the repair is skipped, and the boot stops with today's message and exit code. Read the answer with the existing `readYes` and gate it on the existing fail-closed `isTTY`; do not add a second prompt reader or TTY check.
  - `-y` / `--yes` answers yes to every prompt in THIS table and prints each action it took. It never changes a `never` row, and it never answers the reconcile preflight.
  - **No TTY and no `-y`:** refuse before any destructive step, with exit 5 and the fixed line `cellctl: desk --force: a destructive repair needs a TTY or -y`. The fixed line is part of the contract. `cellctl desk` passes the harness's own exit status through (`runForeground`), so a harness that exits 5 cannot be told apart from this refusal by the code alone. `docs/cellctl.md` says so and tells scripts to match the line.
  - `-y` without `--force` is a usage error (exit 1).
- **Loop bound.** After a repair the boot step that failed is retried. Each row may fire at most once per invocation, and the whole run makes at most 5 repairs. A failure that repeats after its repair stops the boot, with the repair log printed. `--force` must never spin.
- **Repair log.** Every action, safe or destructive, gets one line on stderr and is appended to `<cell>/run/repair.log`. A line holds exactly these fields: UTC stamp, role, row id, action, displaced-state location. It never captures git or credential-helper output, because fetch-failure output can carry a token. `DRY_RUN=1` prints the plan, prompts nothing, and changes nothing.
- **Containment.** Every path a repair moves, renames or removes must resolve inside the cell's own worktree root. Check this with `resetDirectoryInside` (`reset.go`), the helper reset uses; this brief adds no second, weaker check. An error from the helper, or a path outside the root, is a `never` row: containment fails closed. The helper's symlink handling has an open defect (#2851). Until #2851 is closed, a role worktree path that is a symlink or resolves through one is `never`. Note that a deskwt-created role worktree is linked into the cell as a symlink (`launch.go`), so this case is common.
  - **Writes to the shared git dir.** The repository's common git dir is shared, as on every boot. A repair writes to it only additively:
    - the rescue commit's objects (blobs, tree and commit);
    - the new `refs/heads/rescue/<role>-<UTC stamp>` ref, always written by its full refname and create-only (`update-ref refs/heads/rescue/<role>-<UTC stamp> <commit> ""`): an existing ref is never overwritten, and a name collision is a `never` row refused before any write;
    - the fresh role branch, which is new by name;
    - the registration update that `git worktree move/lock/unlock/add` makes for this cell's own role worktree.

    Nothing else is written there: no existing ref moves (the role branch included), and nothing in it is deleted or pruned. The temporary index lives outside the git dir and is removed after `write-tree`.
- **No name clash.** `cellctl reset [--hard]` stays the cell-wide verb, and `--force` never calls reset's executor. `--force` exists today only on `cellctl set`, where it means something else; it is added to `desk` only.
- **Boundary with `cellctl doctor`** (brief 21, on main). doctor diagnoses every stuck state. Its fixes apply only through `doctor --apply <plan-id>`, on a TTY, with a confirm code. `--force` is the boot-path subset: it covers only the rows above, and only for this role. Two faults overlap, a proven-stale lease holder and storage over budget. For both, doctor names the same underlying action this brief uses: the existing stale-holder end and `cache clean`. Where both verbs cover a fault, the owner verb's action does the work and neither re-implements it. `--force` (with or without `-y`) never calls `doctor --plan` or `doctor --apply`, because doctor's apply path is interactive-only by design.

## Ground rules
- NEVER git push / trigger workflows / run mutating commands against any shared cluster or shared checkout. Tests use temp dirs and throwaway git repos only.
- Stop at `implemented` — you do not set verified/done.
- Public repository: example values only (`example-cell`, `example-org/example-repo`); no real organisation, host or person names.
- If a refusal site in the tree has no clear repair, or contradicts these facts, leave it `never` and record it in the PR body. Do not invent a repair.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Desk-instance scope — 25 October 2026

Read the [instance contract](../../proposals/non-ci-architecture/30-desk-instances-and-rolling-replacement.md) and refresh affected active claims/PRs before implementation. This is a source-pinned **adapt** handoff from public main `57196d5da`, not evidence of deployment. The Task and Verify additions below carry this owner's delta; unchanged obligations remain.

## Task
1. Inventory every refusal reachable from `cellctl desk`: every `die()` and every `exitWith(n)` in cmdDesk → reconcilePreflight → deskLaunch → scrubbedDeskLaunch / runInteractiveHarness, plus loadCell. Map each one to a row id and a class, by cell kind. The inventory goes in `repair.go` as a comment table and in the PR body, with each site's exit code.
2. Implement the repair rows, the per-row prompt (reusing `readYes` and `isTTY`), the persisted-house, no-override gate on destructive rows, the non-house `--kind` refusal on a persisted house cell in both `cmdDesk` and `cmdUp`, the stopped-cell check on a `CELL_KIND` change in `applyEnvKVs`, the `-y` handling, the no-TTY refusal and its fixed line, the loop bound, and the repair log. Leave `reconcile.go` and `reset.go` unchanged. In `git.go`, change only `mergeRoleWorktree`'s refusal hand-back under `--force`. The house refusal changes two existing tests, which run `desk … --kind container` against a fixture whose persisted kind is house and expect a later per-kind refusal: `TestBinaryContainerKindRefusesPolicy` (`policy_binary_test.go`, expects "house or k8s cell") and the `container cell` subtest of `TestBinaryRoleContextRefusals` (`rolecontext_test.go`, expects "CELL_ROLE_CONTEXT currently requires a house or k8s cell"). Move both onto a persisted container fixture: rewrite the fixture's cell.env to `CELL_KIND=container` with `CELL_CONTAINER_LAUNCHER` set, as `TestBinaryCheckContainer` in `rolecontext_test.go` already does, and drop the per-run `--kind container`. Each keeps its own expected message. Change no other existing test's expectation; if another one turns red, report NEEDS_CONTEXT.
3. Declare `--force` and `-y/--yes` on `desk` in `cobra.go`. Update the CLI docs-parity tests.
4. Write `docs/cellctl.md`'s section and the changelog fragment. The section covers:
   - the three classes and the row table, per cell kind;
   - what `-y` does and does not do (it does not answer the reconcile preflight);
   - the live-session rule, the persisted-kind gate (read from cell.env itself; a missing line is not house), the `--kind` refusal on `desk` and `up`, the stopped-cell rule for `CELL_KIND` changes, and the two declared residuals with their operator rule: stop every desk of the cell before changing `CELL_KIND`, and before the first `--force` run after a change or after upgrading;
   - where displaced state goes (rescue refs under `refs/heads/rescue/`, aside trees at `<wt>.aside-<stamp>`), the manual step that removes it, that `cellctl reset` removes the aside trees and `cellctl reset --hard` also deletes the rescue refs, and that rescue refs and aside branches are never pushed and need a secret check before any of their content goes to a remote. Because rescue refs sit in the branch namespace, it names the forms that would publish them anyway, `git push --all` and `git push --mirror` from the cell repository, and says not to use them there;
   - the `--kind` rules in §"Every per-run choice": a per-run non-house `--kind` on a persisted house cell is refused on `desk` and `up`, with or without `--set`, so the "`--set` persists EVERY override" bullet gains that exception and points to `cellctl set <cell> --kind <k>` on a stopped cell;
   - the exit-5 fixed line.

- **Instance amendment:** For configurations declaring required multi-instance support, force/repair must resolve exact instance/generation and refuse ambiguous role targets or unsupported readers. Keep existing singleton repair unchanged; do not start missing desired population through a separate launcher. Resume/cleanup cannot override instance pause, stronger stops, peer ownership or genuine safety brakes; aggregate work pacing remains approximate.

## Verify (executable — no prose-only DoD items)

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

## Review
Gate: model. All four risk answers are no. Every destructive repair preserves what it displaces, never moves an existing ref, and runs only on a persisted house cell with no per-run `--kind`, and only after this run holds the role lease (taken by the boot's `AcquireRole`, or obtained by the stale-holder row on its `Diagnose` proof). A live session is never ended, and the stale-holder signal is the existing reviewed path. The repairs that delete (`cellctl reset`) or clear without a `-y` (the reconcile preflight) stay with their owner verbs, as `never` rows.

The reviewer checks rows 3, 4, 4b, 4c, 5 and 7. They also confirm that no repair row:
- deletes a directory;
- deletes, force-moves or overwrites a branch ref, or commits on, resets or checks out the role branch;
- prunes or removes a worktree, or forces a worktree add or move;
- sends SIGKILL.

They also confirm that `repair.go` reaches none of reset's executor, the cadence-clearing path, or doctor's plan or apply path. Instrument: `grep -n -E 'RemoveAll|"-D"|"-f"|"--force"|"prune"|"remove"|SIGKILL|"commit"|"reset"|"checkout"|resetCell|resetGit|clearCadence|reconcileApply|doctorApply|update-ref|c\.Kind([^O]|$)' tools/desk/cmd/cellctl/repair.go`. Any hit is a finding, with two exceptions: a create-only `update-ref refs/heads/rescue/<role>-<stamp> <commit> ""` call that spells the full refname (a bare `rescue/...` name is a finding), and the `--force` flag's own name inside a message. A `c.Kind` hit is a finding because the destructive-row gate must read the `CELL_KIND` line of cell.env itself and `c.KindOverride`, never the run's kind or `c.Env`. The pattern `c\.Kind([^O]|$)` deliberately does not match `c.KindOverride`, which the gate is required to read. Also confirm that the diff leaves `reconcile.go` and `reset.go` unchanged and touches `git.go` only in `mergeRoleWorktree`, and that the only non-`--force` behaviour changes are the non-house `--kind` refusal on a persisted house cell in `desk.go` and `up.go` (which also refuses `--kind <k> --set` there, the persist path `docs/cellctl.md` §"Every per-run choice" documents today) and the stopped-cell check on a `CELL_KIND` change in `set.go`.
