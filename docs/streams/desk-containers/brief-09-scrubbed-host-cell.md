---
brief: assay:assay:desk-containers:09
title: "cellctl: host-local harness cell — scrubbed per-cell environment, `smoke`, `status`, session lock, stricter `check`"
wave: 0
depends: []
unblocks: ["desk-containers/10"]
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
authored: 2026-09-16 by the-desk dispatch (issue #1193)
sources:
  - "#1193 — the request: a product-cell session on the operator's laptop wrote an out-of-tree bridge (a `CELL_KIND=local` registration plus a shell function shadowing `cellctl`) because no cell kind ran the harness directly on the host inside a scrubbed environment; its `smoke`, `status`, session-lock and stricter-`check` behaviours have no `cellctl` equivalent ('What the bridge does' items 1-6)"
  - "tools/cellctl/cellctl:223-236 — `load_cell`'s kind switch: `k8s|house|container`, anything else dies with exit 3 before any verb runs (why `CELL_KIND=local` fails at cell.env parse)"
  - "tools/cellctl/cellctl:161-164 — the design rule the house kind is built on: the session keeps the operator's REAL HOME; only the desk verbs see the cell config-home, through `shim/`"
  - "tools/cellctl/cellctl:921-939 — `check_house`: the config home is a SYMLINK to the operator's; gitconfig and gh config are linked, never scrubbed"
  - "tools/cellctl/cellctl:1192-1205 — `check_codex_harness`: the codex login-status row already exists (`codex login status`, or its `--json` form); the scrubbed kind reuses it under the cell's own `CODEX_HOME`"
  - "tools/cellctl/cellctl:1311-1315 — the existing `[dry-run]` line `cmd_desk` prints under `DRY_RUN=1`; the plan grammar below extends it, it does not replace it"
  - "tools/cellctl/cellctl:1386-1405 — the two exec lines (codex / claude) every role window launches through; the scrubbed arm wraps them in `env -i`"
  - "tools/cellctl/cellctl:2168-2176 — the verb dispatch table `smoke` and `status` join"
  - "docs/cellctl.md §'Why the session keeps the real `HOME`' — the rule this kind deliberately inverts, and why the inversion is a KIND, not a flag on `house`"
  - "docs/cellctl.md §'House cells — `--kind house`' and §'Container cells' — the two nearest kinds; the scrubbed kind's section is written in the same register between them"
  - "docs/cellctl.md §'`cellctl check` — the codex harness block' — the row table the stricter rows extend"
  - "tools/cellctl/tests/house-cell.test.sh, tools/cellctl/tests/harness.test.sh — the fixture style every Verify row below follows: stub harness binaries on a private PATH, a temp operator config home, `DRY_RUN=1`, no network, no live model"
  - "freshness-checked 2026-09-16 @ 872ac03e — `git log origin/main -- tools/cellctl/cellctl` tops at #1189 (root drift + DESKD gating); no kind beyond k8s/house/container, no `smoke`/`status` verb, no session lock exists on main"
why: >-
  A cell that runs the harness directly on the laptop today has to keep the operator's whole
  shell — real HOME, forge login, gitconfig, SSH agent, cluster credentials — because the only
  host kind (`house`) is built to. A session that must NOT inherit any of that had no kind to
  register under, so it grew an out-of-tree bridge in a fourth language. Giving `cellctl` a kind
  that runs the harness on the host inside an environment it fully composes — nothing from the
  parent shell leaks in — plus the three verbs the bridge had to invent (`smoke`, `status`, the
  session lock) retires the reason the bridge exists.
version: 2
id: de019175-8488-4b78-a2f9-f7d804e44220
exec-tier: strong
exec-tier-why: (a) the env-composition and lock designs are fixed here but the codex/claude one-shot probe shapes must be verified against the installed CLIs at pickup; (c) an env leak that survives the tests is exactly the fault class this kind exists to close
consumers:
  - "tools/cellctl/testdata/cellctl-shell-oracle.sh: follow-up desk-containers/09 (this brief; flips to fixed-here when the implementation edits the path)"
  - "tools/cellctl/tests/scrubbed-cell.test.sh: follow-up desk-containers/09 (this brief; new file, flips to fixed-here when it lands)"
  - "docs/cellctl.md: follow-up desk-containers/09 (this brief; the new kind's section + the two new verbs)"
  - "tools/cellctl/tests/house-cell.test.sh: out-of-scope (the house kind is untouched — row 9 proves the neighbour still passes; no edit is owed)"
---

# Brief 09 — cellctl: host-local harness cell — scrubbed per-cell environment, `smoke`, `status`, session lock, stricter `check`

## Context

files:
- `tools/desk/cmd/cellctl/` — the Go launcher that now carries this brief's behaviour (`loadCell` kind switch, `cmdNew`, `cmdCheck`, `cmdDesk`, `cmdSmoke`, `cmdStatus`, `cmdDown`); the bash implementation this brief landed (`load_cell` kind switch, a fourth kind `scrubbed`; `cmd_new --kind scrubbed`; `check_scrubbed`; the scrubbed arm of `cmd_desk`; two new verbs `smoke` and `status`; the session lock; `cmd_down` on a scrubbed cell) is kept as the parity oracle at `tools/cellctl/testdata/cellctl-shell-oracle.sh` (moved there in #1739).
- `tools/cellctl/tests/scrubbed-cell.test.sh` (planned) — the fixture suite, `--case <name>` selectable; every Verify row below names its case.
- `docs/cellctl.md` — new section *Scrubbed cells — `--kind scrubbed`* placed between *House cells* and *Container cells*; `smoke` and `status` added to the header usage block and the verb walk-through; the stricter rows appended to the `check` tables.
- `changelog/desk-containers-09-scrubbed-cell.md` (planned) — one `### Added` bullet.

facts:
- **Kinds today (2026-09-16 @ 872ac03e):** `load_cell` accepts exactly `k8s|house|container`
  (`tools/cellctl/cellctl:224-236`); any other `CELL_KIND` is `die` → exit 3 at cell.env parse,
  before the verb's own flags are read. This is why `cellctl up <cell> --harness claude` on a
  bridge-era `CELL_KIND=local` registration never reaches `--harness`.
- **Why a KIND and not a flag on `house`:** `house` links the cell config-home to the
  operator's real one by symlink and keeps the real `HOME` for the harness (`check_house`,
  `tools/cellctl/cellctl:921-939`; docs §*Why the session keeps the real `HOME`*). The
  scrubbed cell's whole point is the opposite: its own config home, its own harness login, its
  own roster scoped to one repo. A mode flag would leave one `check` function proving two
  contradictory contracts; a kind gives each its own `check_*` and leaves `house` byte-for-byte
  as it is (row 9).
- **The scrubbed environment is COMPOSED, not filtered.** The launch is `env -i` plus an
  explicit allowlist — the parent shell contributes nothing by default. Exported set, all
  values under the cell directory unless stated (this list IS the interface contract; the docs
  table and the dry-run plan both derive from it):
  `HOME=<cell>/home` · `ZDOTDIR=<cell>/home` · `SHELL` = the bash `cellctl` itself runs under
  (`$BASH`), never the operator's login shell · `PATH=<cell>/shim:<desk-tools bindir>:<dir of
  the harness binary, resolved once at launch>:/usr/bin:/bin:/usr/sbin:/sbin` (a cell.env
  `CELL_PATH` key overrides the trailing system part, never the shim prefix) · `TMPDIR=<cell>/tmp`
  (created 0700 if absent) · `KUBECONFIG=/dev/null` · `ASSAY_CONFIG_HOME=<cell>/home/.config/assay`
  · `GH_CONFIG_DIR=<cell>/home/.config/gh` · `GIT_CONFIG_GLOBAL=<cell>/home/.gitconfig` ·
  `GIT_CONFIG_NOSYSTEM=1` · `GIT_TERMINAL_PROMPT=0` · on codex `CODEX_HOME=<cell>/home/.codex`,
  on claude `CLAUDE_CONFIG_DIR=<cell>/home/.claude` (only the active harness's var is set) ·
  `DESK_LOOP=<role>` · `DESK_SESSION=<cell>-<role>-<UTC boot stamp>[-codex]` · `DESK_ROOTS`
  from `CELL_ROOTS` when set · `TERM` and `LANG` passed through from the parent (the only two
  value pass-throughs; a TUI harness needs them). The composed `PATH` has EXACTLY seven
  elements in order — `<cell>/shim`, the desk-tools bindir, `dirname` of the resolved harness
  binary, then `/usr/bin`, `/bin`, `/usr/sbin`, `/sbin`. The harness dir is the ONE
  parent-derived `PATH` element (resolving the harness is how it is found), so it is NAMED and
  PINNED rather than treated as a leak; every other element is fixed. No wholesale parent
  `PATH` is inherited, and nothing else crosses: no `SSH_AUTH_SOCK`, no `GH_TOKEN`, no
  `ANTHROPIC_*`, no `AWS_*`.
- **The App PEM reaches the tools through the cell, never the parent shell.** The desk tools
  resolve a role's key from the config home (`<config-home>/<role>-app.pem`, and the
  `<ROLE>_PEM=` entries of `apps.env`), so exporting `ASSAY_CONFIG_HOME` into the cell is the
  whole custody path. `check` proves every PEM the cell's `apps.env` names — and every
  `<role>-app.pem` present under the cell config home — is a **regular, non-symlink, mode 0600
  file** (`stat -f '%Lp'` on BSD, `stat -c '%a'` on GNU; the row tries both, exactly as the
  existing codex rows try two spellings). A house-style symlink into the operator's real
  config home is a MISS on this kind by design.
- **Config-home directory mode.** The directory the PEMs live in carries a custody claim of its
  own: `check` requires `<cell>/home/.config/assay` be mode **0700** (`stat -f '%Lp'` / `stat -c
  '%a'`, the same two-spelling row shape as the PEM row) — a group- or world-readable directory
  holding 0600 PEMs still exposes their names and mtimes, so the 0600 file row does not carry
  the directory claim. `new` creates it 0700; `check` fails closed on a widened mode.
- **Roster scope row:** the cell's `roster.env` must carry an `ASSAY_ALLOWED_REPOS=` line whose
  value is exactly `CELL_REPO_SLUG` (a new cell.env key, `<owner>/<repo>`, written by `new`
  from `--repo-slug`; `CELL_REPO` stays the checkout path). More than one entry, a different
  entry, or a bare `ASSAY_ALLOWED_REPOS=` is a MISS — the cell is one repo by construction.
- **Harness login row:** codex → the existing `codex login status` probe
  (`tools/cellctl/cellctl:1199-1200`) run with `CODEX_HOME=<cell>/home/.codex`; claude → a
  presence check of `<cell>/home/.claude` and `claude --version` under
  `CLAUDE_CONFIG_DIR=<cell>/home/.claude`. Neither row contacts a model.
- **`smoke` is a one-shot, tool-free, read-only readiness probe, separate from `check`.** Same
  composed environment as `desk`; the prompt is the literal `Reply with the single word READY
  and nothing else.`; the verb passes iff the harness exits 0 AND the last non-empty stdout
  line is exactly `READY`. codex arm: `codex exec --ephemeral --sandbox read-only
  --skip-git-repo-check -m <resolved model> "<prompt>"` (`--ephemeral`, `-s/--sandbox` and
  `--skip-git-repo-check` verified present in `codex exec --help`, codex-cli on the authoring
  host, 2026-09-16 — re-verify at pickup, the codex CLI's flags have moved across releases).
  claude arm: `claude -p --model <resolved model> "<prompt>"` (`-p/--print` verified in
  `claude --help`, 2026-09-16). `DRY_RUN=1 cellctl smoke` prints the plan and the argv and
  runs nothing. Live `smoke` is NEVER a Verify row: every row runs a stub harness.
  **Arm asymmetry, stated so it is a decision not a gap:** on codex, "tool-free, read-only" is
  enforced in the argv (`--sandbox read-only`); on claude it rests on `-p` (non-interactive,
  no session) plus the tool-free prompt, because `claude -p` has no argv sandbox equal to
  codex's. If the installed `claude` build offers a tool/permission-restriction flag, the
  implementer adds it and row 5 asserts it — verify at pickup rather than assuming one exists.
  Both arms print their resolved model before first contact so the plan is auditable; neither
  contacts a model on any Verify row.
- **`status <cell>`** prints exactly one of `running <session-name>` / `stopped` (plus
  `stale-lock <pid>` when a lock dir names a dead pid — reported, and cleared only by
  `down`), exit 0 in every case that is not a load error — it is a read, not a check.
- **Session lock, two independent layers.** (1) The tmux session lives on a **private socket**
  `tmux -S <cell>/run/tmux.sock` with one session named `<cell>-cell`; `new-session` on an
  existing name refuses, so a second cockpit cannot attach as a second owner. (2) A lock
  directory `<cell>/run/lock.d` taken by atomic `mkdir` and holding `pid` — taken by `desk`
  before the exec, held for the life of the harness process, released by `down`; a second
  `desk` while the pid is alive is refused with exit 4 and the message `cell <cell> is already
  running (pid <n>, session <name>); cellctl down <cell> to release`. `flock(1)` is NOT used:
  the CLI is absent from macOS by default (verified 2026-09-16), and a mkdir lock needs no
  fork to another language. `up` attaches when stdin is a tty, otherwise prints the attach
  line (`--no-attach` keeps its meaning). `down` kills the private-socket session and clears
  the lock; the workspace under `<cell>/worktrees/` is kept.
- **Launch shape on codex** is the existing arm's (`tools/cellctl/cellctl:1394`), sandbox
  included — this brief changes the ENVIRONMENT the exec runs in, not the argv; the bridge's
  `--sandbox workspace-write --ask-for-approval on-request --no-alt-screen` shape is recorded
  in #1193 item 6 and is NOT adopted here (docs §*The codex arm* explains why
  `danger-full-access` is the worktree-creation precondition). `up <cell> --model <m>` is
  accepted only when `status` is `stopped`; otherwise refused with the running session named.
- **Existing DRY_RUN line stays.** `cmd_desk` already prints one `[dry-run] cell=… kind=…`
  line (`tools/cellctl/cellctl:1311-1315`). The scrubbed arm ADDS, after it, the **plan**: one
  `[plan] env KEY=VALUE` line per exported variable, KEYs sorted, then one `[plan] argv <shell-
  quoted argv>` line, then `[plan] cwd <path>`, then `[plan] lock <lock dir>`. This grammar is
  what brief 10's parity harness diffs, so it is part of this brief's contract, not a
  courtesy.
- **No fork to another language.** The implementation stays bash + the tools already required
  (`git`, `tmux`, `curl`, `openssl`, `python3` per docs §*Install*); it adds no Python and no
  new binary. `python3` is already a stated dependency and may be used exactly where the
  existing script uses it (`plugin_enabled`), nowhere new.
- **Verification is offline by construction:** every row runs against a stub `codex` / `claude`
  / `tmux` / desk-verb set on a private `PATH` and a temp `CELLS_ROOT`, the shape
  `tools/cellctl/tests/house-cell.test.sh` and `harness.test.sh` already use. A row that would
  need a live model is not a row.

single-point-of-failure: the `env -i` allowlist in the scrubbed arm of `cmd_desk` — behind it: the
stub-harness test records the FULL environment it received and row 3 asserts the composed `PATH` is
exactly the seven named elements and every parent-shell canary (env var AND `PATH` dir) is absent
(fails in a different component — the recorded env file — for a different reason than the allowlist
itself), and `check`'s PEM/roster/config-home-mode rows fail closed on a cell whose custody was
wired house-style even when the launch env is right.

## Ground rules
- NEVER git push to main / trigger workflows / run mutating infra commands. Feature branch +
  draft PR only.
- Stop at `implemented` — you do not set verified/done.
- NEVER commit `STATUS.md` on a branch (single writer = main's CI).
- Never run `smoke` against a live harness in a test or a Verify row; stubs only.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. `load_cell`: add `scrubbed)` to the kind switch — `DESKD=0` forced (like `container`),
   `CELL_REPO` required and a git checkout, `CELL_REPO_SLUG` required (`<owner>/<repo>`),
   `CELL_ROOTS` optional. Update the `die` text to list `k8s|house|container|scrubbed`.
2. `cmd_new --kind scrubbed --repo <checkout> --repo-slug <owner/repo> [--roots …]`: write
   `cell.env` (`CELL_KIND=scrubbed`, `CELL_REPO`, `CELL_REPO_SLUG`, `CELL_HARNESS`, model
   pins, `ROLES`), create `home/.config/assay/` as a REAL directory (never a symlink), write a
   `roster.env` skeleton carrying `ASSAY_ALLOWED_REPOS=<slug>`, create `home/.config/gh/`,
   `home/.gitconfig` (empty), `tmp/` 0700, `run/`. Print the hand steps (copy the role PEMs in
   as regular 0600 files; log the harness in under the cell home) — nothing is copied from the
   operator's config home. Refuse an existing cell of the same name.
3. `check_scrubbed`: the rows in facts — config home is a real directory (not a symlink) AND
   mode 0700; every PEM regular/non-symlink/0600; `ASSAY_ALLOWED_REPOS` exactly the slug; harness login under
   the cell home; roster parses under the cell home (`deskroster repos --scope scan`, as house
   does); `CELL_ROOTS` rows when set; desk verbs installed; `tmux` on PATH; lock/run dir
   writable. Wire it in `cmd_check`'s kind case.
4. `cmd_desk` scrubbed arm: compose the environment per facts, take the lock, print the
   `[plan]` lines under `DRY_RUN=1` (after the existing `[dry-run]` line) and return; live,
   `exec env -i <allowlist> <harness argv>` inside the private-socket tmux session.
5. `cmd_smoke <cell> [--harness <h>] [--model <m>]`: same composition, the one-shot probe per
   facts; `READY` → exit 0 and print `READY`; anything else → exit 1 and print the harness's
   last line prefixed `smoke: not ready:`; `DRY_RUN=1` prints the plan only.
6. `cmd_status <cell>`: `running <session>` / `stopped` / `stale-lock <pid>`, exit 0.
7. `cmd_down` scrubbed arm: kill the private-socket session, clear the lock, keep worktrees.
   `cmd_up` scrubbed arm: refuse when `status` is not `stopped`; attach on a tty.
8. Add `smoke` and `status` to the dispatch table and the header usage block.
9. `tools/cellctl/tests/scrubbed-cell.test.sh` (planned) with `--case` selection; cases: `new`,
   `check-pass`, `check-pem`, `check-roster`, `check-home-mode`, `env-scrub`, `plan-grammar`,
   `smoke-ready`, `smoke-not-ready`, `lock`, `status`, `down`, `legacy-kinds`. Each case prints `ok`/`FAIL`
   rows in the existing suites' format and exits non-zero on any FAIL.
10. `docs/cellctl.md`: the new section, the env table (one row per exported var, generated
    from the same list the code holds — state the list ONCE in the script as a variable the
    docs row and the plan both read), the two verbs, the stricter `check` rows.
11. Changelog fragment.

## Verify (executable — no prose-only DoD items)
| # | Command | Expect | Class |
|---|---------|--------|-------|
| 1 | `shellcheck tools/cellctl/testdata/cellctl-shell-oracle.sh` | exit 0 (red on the merge-base is not expected here — this row guards the edit) | check:ci |
| 2 | `d=$(mktemp -d) && go -C tools/desk build -o "$d/cellctl" ./cmd/cellctl && CELLCTL="$d/cellctl" bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pass` | exit 0 — claim, as first written: a scrubbed fixture cell with regular 0600 PEMs, an exact `ASSAY_ALLOWED_REPOS`, a stub `codex` whose `login status` exits 0, passes every row. Red on the merge-base: the script does not exist (exit 127) and `cellctl check` on the fixture dies `CELL_KIND=scrubbed is not a known kind` (exit 3) | check:ci |
| 3 | `d=$(mktemp -d) && go -C tools/desk build -o "$d/cellctl" ./cmd/cellctl && CELLCTL="$d/cellctl" bash tools/cellctl/tests/scrubbed-cell.test.sh --case env-scrub` | exit 0 — claim, as first written: the case exports `GH_TOKEN=canary-parent`, `SSH_AUTH_SOCK=/nonexistent`, `ANTHROPIC_API_KEY=canary` AND a canary directory on the parent `PATH`, launches `desk` against a stub harness that dumps its environment, and asserts: (i) none of the three env canaries is present; (ii) every allowlisted KEY is present with its cell-relative value; (iii) the composed `PATH` equals EXACTLY `<cell>/shim`, the desk-tools bindir, `dirname` of the resolved stub harness, `/usr/bin`, `/bin`, `/usr/sbin`, `/sbin` — in that order and with no other element, so the harness dir is the one permitted parent-derived element and the injected canary dir does NOT appear. A leak of any additional parent-`PATH` element is still red. (the flow: parent shell → `cellctl desk` → composed env → what the harness process actually receives). Red on the merge-base: exit 127 | check:ci +mutation +flow |
| 4 | `b=$(mktemp -d)/cellctl && (cd tools/desk && go build -o "$b" ./cmd/cellctl) && CELLCTL="$b" bash tools/cellctl/tests/scrubbed-cell.test.sh --case plan-grammar` | exit 0 — claim, as first written: `DRY_RUN=1 cellctl desk <fixture> the-desk` prints the existing `[dry-run]` line THEN `[plan] env` lines in sorted KEY order, then `[plan] argv`, `[plan] cwd`, `[plan] lock`; the set of `[plan] env` KEYs equals the allowlist variable in the script (dereferencing: the plan is generated from the list, so a KEY added to one and not the other fails here). Red on the merge-base: exit 127 | check:ci +dereference |
| 5 | `d=$(mktemp -d) && go -C tools/desk build -o "$d/cellctl" ./cmd/cellctl && CELLCTL="$d/cellctl" bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-ready` | exit 0 — claim, as first written: a stub harness printing `READY` makes `cellctl smoke` exit 0 and print `READY`; the stub records it was invoked with `exec --ephemeral --sandbox read-only` (codex) / `-p` (claude) and under `HOME=<cell>/home`. Red on the merge-base: exit 127 | check:ci |
| 6 | `d=$(mktemp -d) && go -C tools/desk build -o "$d/cellctl" ./cmd/cellctl && CELLCTL="$d/cellctl" bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-not-ready` | exit 0 — claim, as first written: a stub printing `READY` but exiting 2, and a stub exiting 0 printing `I cannot`, each make `smoke` exit 1 with `smoke: not ready:` on stdout — the verb cannot pass on a wrong-but-well-formed answer | check:ci +mutation |
| 7 | `d=$(mktemp -d) && go -C tools/desk build -o "$d/cellctl" ./cmd/cellctl && CELLCTL="$d/cellctl" bash tools/cellctl/tests/scrubbed-cell.test.sh --case lock` | exit 0 — claim, as first written: with a lock dir holding a live pid, a second `desk` exits 4 with `is already running (pid`; with a dead pid, `status` prints `stale-lock` and `down` clears it; after `down`, `desk` proceeds | check:ci +mutation |
| 8 | `b=$(mktemp -d)/cellctl && (cd tools/desk && go build -o "$b" ./cmd/cellctl) && CELLCTL="$b" bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pem` | exit 0 — claim, as first written: a PEM that is a symlink → `MISS` row naming `symlink`; a regular 0644 PEM → `MISS` row naming `0600`; a regular 0600 PEM → `ok`; `check` exits 1 on either MISS | check:ci +mutation |
| 9 | `bash tools/cellctl/tests/house-cell.test.sh` | exit 0 — the house kind is untouched (neighbour row; this suite passes on the merge-base too, so it is the regression guard, not the feature proof) | check:ci +neighbour |
| 10 | `b=$(mktemp -d)/cellctl && (cd tools/desk && go build -o "$b" ./cmd/cellctl) && CELLCTL="$b" bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-roster` | exit 0 — claim, as first written: `ASSAY_ALLOWED_REPOS=example-org/example-repo,example-org/other` → `MISS`; `ASSAY_ALLOWED_REPOS=` → `MISS`; `ASSAY_ALLOWED_REPOS=example-org/example-repo` on a cell with that slug → `ok` | check:ci +mutation |
| 11 | `d=$(mktemp -d); mkdir -p "$d/x"; printf 'CELL_KIND=scrubbed\nCELL_REPO=%s\nCELL_REPO_SLUG=example-org/example-repo\nCELL_HARNESS=codex\n' "$PWD" > "$d/x/cell.env"; b="$(mktemp -d)/cellctl"; (cd tools/desk && go build -o "$b" ./cmd/cellctl); CELLS_ROOT="$d" "$b" check x; test $? -eq 1` | exit 0 — a bare scrubbed cell.env with an empty home is LOADED (no exit-3 die) and `check` reports MISS rows and exits 1. Red on a launcher without the `scrubbed` kind: `check` exits 3 (`is not a known kind`), so the `test` fails. Red on the merge-base: `tools/desk/cmd/cellctl` does not exist yet, so `go build` fails, running `"$b"` exits 127 and the `test` fails | check +dereference |
| 12 | `for k in HOME ZDOTDIR PATH TMPDIR KUBECONFIG ASSAY_CONFIG_HOME GH_CONFIG_DIR GIT_CONFIG_GLOBAL GIT_CONFIG_NOSYSTEM GIT_TERMINAL_PROMPT CODEX_HOME CLAUDE_CONFIG_DIR DESK_LOOP DESK_SESSION DESK_ROOTS; do grep -qF "\| $k \|" docs/cellctl.md \|\| { echo "missing env row: $k"; exit 1; }; done` | exit 0 — the docs env table (first column the bare variable name) carries a row per exported variable. Red on the merge-base: exits 1 at `ZDOTDIR` | check |
| 13 | `grep -c '^## Scrubbed cells' docs/cellctl.md` | exit 0; prints `1` | check |
| 14 | `o=$(mktemp) && statusgen --root . --consumers --brief desk-containers/09 --delivery 58a019271393631e2f57b7b7a94887082d2618a6 --base 4e213c78271bb82baec36dbb0bdb6762e0a0fdac > "$o" 2>&1; s=$?; grep -e '^summary: ' -e DISPROVED -e COULD-NOT "$o"; test $s -eq 0 && grep -q -E -e '^summary: [1-9][0-9]* corroborated, 0 disproved' "$o"` | exit 0; the summary line reads at least one corroborated and 0 disproved. Claim, as first written: every `consumers:` routing above is corroborated or deferred by the diff | check:ci |
| 15 | `b=$(mktemp -d)/cellctl && (cd tools/desk && go build -o "$b" ./cmd/cellctl) && CELLCTL="$b" bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-home-mode` | exit 0 — claim, as first written: a cell whose `home/.config/assay` is mode 0755 → `check` prints a `MISS` naming `0700` and exits 1; the same cell at 0700 → `ok` — the directory holding the PEMs carries its own custody row, not only the 0600 file row. Red on the merge-base: `--case check-home-mode` is unknown to the suite (exit 2) | check:ci +mutation |

## Acceptance amendment — 2026-12-25 (version 2)

Version 2 changes the cells named below. Row order, classes, shells and the Evidence record are
unchanged. Each new check passes on main and was seen to fail when what it covers is wrong.

- **Row 2 (Command+Expect).** It tested the retired shell script; it now builds and tests the program that ships.
- **Row 3 (Command+Expect).** It tested the retired shell script; it now builds and tests the program that ships.
- **Row 4 (Command+Expect).** The suite tests the retired shell script by default, so a fault in the shipped Go program would go unseen; the row now builds the shipped program and runs the same case against it.
- **Row 5 (Command+Expect).** It tested the retired shell script; it now builds and tests the program that ships.
- **Row 6 (Command+Expect).** It tested the retired shell script; it now builds and tests the program that ships.
- **Row 7 (Command+Expect).** It tested the retired shell script; it now builds and tests the program that ships.
- **Row 8 (Command+Expect).** The suite tests the retired shell script by default, so a fault in the shipped Go program would go unseen; the row now builds the shipped program and runs the same case against it.
- **Row 10 (Command+Expect).** The suite tests the retired shell script by default, so a fault in the shipped Go program would go unseen; the row now builds the shipped program and runs the same case against it.
- **Row 14 (Command+Expect).** Pinned to the delivery commit and its parent, because without them the tool compares with a moving base; it attests the delivery itself so it cannot fail on the old code.
- **Row 15 (Command+Expect).** The suite tests the retired shell script by default, so a fault in the shipped Go program would go unseen; the row now builds the shipped program and runs the same case against it.

## Definition of Done
- Verify rows green, recorded in Evidence by a non-implementer.
- A registration written for the retired bridge kind still refuses (row 11's sibling: a
  `CELL_KIND=local` cell.env exits 3 on this brief's merge — brief 11 owns the migration
  message; this brief must not silently accept `local`).
- `house`, `k8s`, `container` behaviour byte-identical (rows 9 and the existing suites
  `harness.test.sh`, `container-cell.test.sh`, `cockpit.test.sh` still exit 0).
- The plan grammar (`[plan] env|argv|cwd|lock`) is documented in `docs/cellctl.md` — brief 10
  depends on it.
- `docs/cellctl.md` regenerated with the new section, env table and verb rows (docs-regen item).

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item. -->
### Non-implementer verifier run — VERIFY: FAIL (row 1 only: shellcheck regression introduced by this item's own merged commit; rows 2-15 + full suite green) — verify-desk-dispatch-20260920T0246Z (verify-desk dispatch), @ merged main `e4109205`, 2026-09-19/20

Own temp worktree off origin/main, offline envelope, not the implementer. Implementation commit in scope: 58a019271 (PR #1263). Filed: #1355 (the row-1 bug).

| # | Command | Expect | Observed | Date | Runner |
|---|---------|--------|----------|------|--------|
| 1 | shellcheck tools/cellctl/cellctl | exit 0 | exit 1 — 7 SC2086 (info) findings, lines 726, 729, 768, 995, 996, 1801, 2188 (unquoted $KIND_VALUES/$COCKPIT_VALUES/$HARNESS_VALUES in value_in calls); parent 58a019271^ shellchecks clean (exit 0), so the findings were introduced by this item's own commit. **FAIL — filed #1355** | 2026-09-19 | verify-desk-dispatch-20260920T0246Z |
| 2 | bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pass | exit 0 | exit 0 — 8 ok rows (PEM row, roster ASSAY_ALLOWED_REPOS row, harness login under cell home, config home real-dir + mode 0700) | 2026-09-19 | verify-desk-dispatch-20260920T0246Z |
| 3 | bash tools/cellctl/tests/scrubbed-cell.test.sh --case env-scrub | exit 0 | exit 0 — 12 ok rows: no GH_TOKEN / SSH_AUTH_SOCK / ANTHROPIC_API_KEY canary reaches the harness; allowlist keys present with cell-relative values; composed PATH is EXACTLY the 7 named elements in order — no canary dir | 2026-09-19 | verify-desk-dispatch-20260920T0246Z |
| 4 | bash tools/cellctl/tests/scrubbed-cell.test.sh --case plan-grammar | exit 0 | exit 0 — 6 ok rows: existing [dry-run] line first, [plan] env KEY-sorted, then argv, cwd, lock; KEY set dereferences SCRUBBED_ENV_KEYS minus the inactive harness var | 2026-09-19 | verify-desk-dispatch-20260920T0246Z |
| 5 | bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-ready | exit 0 | exit 0 — 8 ok rows, both arms: claude invoked with -p, codex invoked with exec --ephemeral --sandbox read-only, each under the cell HOME; prints READY | 2026-09-19 | verify-desk-dispatch-20260920T0246Z |
| 6 | bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-not-ready | exit 0 | exit 0 — 4 ok rows: READY-but-exit-2 → exit 1 with "smoke: not ready:"; wrong-but-well-formed answer → exit 1, names what it said | 2026-09-19 | verify-desk-dispatch-20260920T0246Z |
| 7 | bash tools/cellctl/tests/scrubbed-cell.test.sh --case lock | exit 0 | exit 0 — 6 ok rows: second desk while pid alive exits 4 naming "cellctl down"; dead pid → status prints stale-lock; down clears; after down, desk proceeds | 2026-09-19 | verify-desk-dispatch-20260920T0246Z |
| 8 | bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pem | exit 0 | exit 0 — 5 ok rows: symlink PEM → MISS naming symlink, exit 1; regular 0644 → MISS naming 0600, exit 1; regular 0600 → ok | 2026-09-19 | verify-desk-dispatch-20260920T0246Z |
| 9 | bash tools/cellctl/tests/house-cell.test.sh | exit 0 | exit 0 — 53 ok, 0 FAIL (house kind untouched) | 2026-09-19 | verify-desk-dispatch-20260920T0246Z |
| 10 | bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-roster | exit 0 | exit 0 — 3 ok rows: two-slug value MISS, empty value MISS, exact slug ok | 2026-09-19 | verify-desk-dispatch-20260920T0246Z |
| 11 | bare cell.env in a temp CELLS_ROOT: cellctl check x; test $? -eq 1 | exit 0 (overall) | exit 0 overall — check loaded kind=scrubbed (no exit-3 die), printed MISS rows and exited 1; find stderr noise on the absent .config dir is cosmetic | 2026-09-19 | verify-desk-dispatch-20260920T0246Z |
| 12 | all 15 SCRUBBED_ENV_KEYS names present in the docs env table (grep per key) | exit 0 | exit 0 — all 15 variable names found in the docs env table; no missing env row | 2026-09-19 | verify-desk-dispatch-20260920T0246Z |
| 13 | grep -c '^## Scrubbed cells' docs/cellctl.md | exit 0; prints 1 | exit 0, printed 1 | 2026-09-19 | verify-desk-dispatch-20260920T0246Z |
| 14 | statusgen --consumers --root . --base $(git merge-base origin/main HEAD) | exit 0 | exit 0 — no brief files in the diff (post-merge base == HEAD, empty diff, trivially green); a wider corroboration run at base 58a019271^ exits 1 but judges other briefs' claims in that window, not this item's | 2026-09-19 | verify-desk-dispatch-20260920T0246Z |
| 15 | bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-home-mode | exit 0 | exit 0 — 3 ok rows: 0755 config home → MISS naming 0700, exit 1; 0700 → ok | 2026-09-19 | verify-desk-dispatch-20260920T0246Z |

Supplementary (DoD corroboration): full suite scrubbed-cell.test.sh (all 13 cases incl. new, status, down, legacy-kinds) exit 0, 77 ok / 0 FAIL — including a retired CELL_KIND=local registration still refuses (exit 3) and k8s default untouched; neighbour suites harness.test.sh, container-cell.test.sh, cockpit.test.sh each exit 0 (byte-identical-behaviour clause).

RISK-BEARING VALUE (brief risk all-no, gate model, diff touches no risk-classed path — the fail-safe trigger does not strictly fire; enumerated anyway):
- RISK-VALUE: DERIVED — pem-mode = 0600 @ tools/cellctl/cellctl:1312 — the repo's standing custody convention for key/token files (same 0600 at cellctl:1417, :2808-2812); check fails closed on widening (row 8 green).
- RISK-VALUE: DERIVED — config-home-mode = 0700 @ tools/cellctl/cellctl:1288 (created 0700 at cellctl:2941) — owner-only traversal for the directory holding the 0600 PEMs; check fails closed (row 15 green).
- RISK-VALUE: DERIVED — scrubbed-path-tail = /usr/bin:/bin:/usr/sbin:/sbin @ tools/cellctl/cellctl:1670, full composed order at cellctl:1674 — fixed system tail (never wholesale parent PATH) behind the shim prefix and the one named parent-derived element; row 3 proves the exact 7-element order and canary-dir absence.
- Remaining literals (SCRUBBED_ENV_KEYS 19-key allowlist @ cellctl:1616; lock-refusal exit 4 + message @ cellctl:1711-1712; unknown-kind exit 3) are reversible operational knobs — rows 3/4/7/11 pin each; rank last, no derivation owed.

VERIFY: FAIL — Verify row 1 only (shellcheck exit 1, seven SC2086 findings, NEW in merged commit 58a019271; filed #1355). The unquoted expansions are functionally intentional (value_in takes multiple words) but need disable directives or quoting to satisfy the row's exit-0 expectation. Class: lint regression introduced by the merged implementation. Rows 2-15 all green — the feature behaviour itself is verified sound. Per the fail rule the item does NOT advance: status stays implemented, no flip.

### Non-implementer verifier run — VERIFY: FAIL — 3/15 pass, 11 could-not-check, 1 fail (row 1 shellcheck exit 1; rows 2-10,14,15 are check:ci with the hermetic witness owed on darwin; rows 11-13 plain check pass) — 2026-09-23 claude-opus-4-8-verifier

Fresh classification pass, own temp worktree detached at merged origin/main, offline envelope (KUBECONFIG=/dev/null), not the implementer. Merged SHA 39866201. Row 1 was already FAIL on the 2026-09-20 pass (filed #1355); it remains red. The original item commit 58a019271 (PR #1263) introduced the `value_in $KIND_VALUES/$COCKPIT_VALUES/$HARNESS_VALUES` unquoted-expansion (SC2086) findings #1355 tracks; those exact lines were re-touched by #1308 keeping the same pattern, and the SC2030/SC2031 subshell findings on lines 925/1320 arrived via the #1388 merge (git blame at 39866201) — none fixed the row-1 defect.

| # | Command | Expected | Observed (exit + key output) | Date | Runner |
|---|---------|----------|------------------------------|------|--------|
| 1 | shellcheck tools/cellctl/cellctl | exit 0 | FAIL — exit 1; 7 SC2086 (info) unquoted-expansion findings on value_in $KIND_VALUES / $COCKPIT_VALUES / $HARNESS_VALUES (lines 993, 996, 1044, 1271, 1272, 2134, 2608) plus 4 SC2030/SC2031 subshell findings (lines 925, 1320). Same defect class as #1355 (originally exit-1 on this item's commit 58a019271); still red on merged main 39866201 | 2026-09-23 | claude-opus-4-8-verifier |
| 2 | bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pass | exit 0 | COULD-NOT-CHECK — hermetic witness owed (darwin); direct run (supporting only): exit 0; 8 ok / 0 FAIL (PEM row, roster ASSAY_ALLOWED_REPOS row, harness login under cell home, config home real-dir + mode 0700) | 2026-09-23 | claude-opus-4-8-verifier |
| 3 | bash tools/cellctl/tests/scrubbed-cell.test.sh --case env-scrub | exit 0 | COULD-NOT-CHECK — hermetic witness owed (darwin); direct run (supporting only): exit 0; 13 ok / 0 FAIL: no GH_TOKEN / SSH_AUTH_SOCK / ANTHROPIC_API_KEY canary reaches the harness; allowlist keys present with cell-relative values; composed PATH is EXACTLY the 7 named elements in order, no canary dir | 2026-09-23 | claude-opus-4-8-verifier |
| 4 | bash tools/cellctl/tests/scrubbed-cell.test.sh --case plan-grammar | exit 0 | COULD-NOT-CHECK — hermetic witness owed (darwin); direct run (supporting only): exit 0; 6 ok / 0 FAIL: existing dry-run line first, then plan env KEY-sorted, argv, cwd, lock; env KEY set dereferences the allowlist variable minus the inactive harness var | 2026-09-23 | claude-opus-4-8-verifier |
| 5 | bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-ready | exit 0 | COULD-NOT-CHECK — hermetic witness owed (darwin); direct run (supporting only): exit 0; 8 ok / 0 FAIL: codex arm invoked with exec --ephemeral --sandbox read-only, claude arm with -p, each under the cell HOME; prints READY | 2026-09-23 | claude-opus-4-8-verifier |
| 6 | bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-not-ready | exit 0 | COULD-NOT-CHECK — hermetic witness owed (darwin); direct run (supporting only): exit 0; 4 ok / 0 FAIL: READY-but-exit-2 and wrong-but-well-formed answer each give exit 1 with "smoke: not ready:" | 2026-09-23 | claude-opus-4-8-verifier |
| 7 | bash tools/cellctl/tests/scrubbed-cell.test.sh --case lock | exit 0 | COULD-NOT-CHECK — hermetic witness owed (darwin); direct run (supporting only): exit 0; 6 ok / 0 FAIL: second desk while pid alive exits 4 naming "cellctl down"; dead pid → status prints stale-lock; down clears; after down, desk proceeds | 2026-09-23 | claude-opus-4-8-verifier |
| 8 | bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pem | exit 0 | COULD-NOT-CHECK — hermetic witness owed (darwin); direct run (supporting only): exit 0; 5 ok / 0 FAIL: symlink PEM → MISS naming symlink, exit 1; regular 0644 → MISS naming 0600, exit 1; regular 0600 → ok | 2026-09-23 | claude-opus-4-8-verifier |
| 9 | bash tools/cellctl/tests/house-cell.test.sh | exit 0 | COULD-NOT-CHECK — hermetic witness owed (darwin); direct run (supporting only): exit 0; 53 ok / 0 FAIL (house kind untouched, regression guard) | 2026-09-23 | claude-opus-4-8-verifier |
| 10 | bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-roster | exit 0 | COULD-NOT-CHECK — hermetic witness owed (darwin); direct run (supporting only): exit 0; 3 ok / 0 FAIL: two-slug value MISS, empty value MISS, exact slug ok | 2026-09-23 | claude-opus-4-8-verifier |
| 11 | d=$(mktemp -d); mkdir -p "$d/x"; printf 'CELL_KIND=scrubbed\nCELL_REPO=%s\nCELL_REPO_SLUG=example-org/example-repo\nCELL_HARNESS=codex\n' "$PWD" > "$d/x/cell.env"; CELLS_ROOT="$d" bash tools/cellctl/cellctl check x; test $? -eq 1 | exit 0 (overall) | PASS — exit 0 overall; check loaded kind=scrubbed (no exit-3 die), printed MISS rows and exited 1 | 2026-09-23 | claude-opus-4-8-verifier |
| 12 | for k in HOME ZDOTDIR PATH TMPDIR KUBECONFIG ASSAY_CONFIG_HOME GH_CONFIG_DIR GIT_CONFIG_GLOBAL GIT_CONFIG_NOSYSTEM GIT_TERMINAL_PROMPT CODEX_HOME CLAUDE_CONFIG_DIR DESK_LOOP DESK_SESSION DESK_ROOTS; do grep -qF "\| $k \|" docs/cellctl.md \|\| { echo "missing env row: $k"; exit 1; }; done | exit 0 | PASS — exit 0; no "missing env row" line printed; all 15 variable-name rows present in the docs env table | 2026-09-23 | claude-opus-4-8-verifier |
| 13 | grep -c '^## Scrubbed cells' docs/cellctl.md | exit 0; prints 1 | PASS — exit 0, printed 1 | 2026-09-23 | claude-opus-4-8-verifier |
| 14 | statusgen --consumers --root . --base $(git merge-base origin/main HEAD) | exit 0 | COULD-NOT-CHECK — merged tree; base == HEAD so the diff is empty and no consumers: routing is corroborated. Re-run at 39866201: exit 0, "consumers: no brief files in the diff against 39866201ce48... — nothing to corroborate" (nothing corroborated, nothing disproved) | 2026-09-23 | claude-opus-4-8-verifier |
| 15 | bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-home-mode | exit 0 | COULD-NOT-CHECK — hermetic witness owed (darwin); direct run (supporting only): exit 0; 3 ok / 0 FAIL: 0755 config home → MISS naming 0700, exit 1; 0700 → ok | 2026-09-23 | claude-opus-4-8-verifier |

Execution witness (statusgen verifyrun, left uncommitted in the brief file for the desk): rows 11, 12, 13 pass; every check:ci row (1-10, 14, 15) is could-not-run on this host because the hermetic network-off sandbox needs Linux `unshare --net` and this host is darwin — recorded verbatim as could-not-check for the witness lane, neither pass nor fail. Row 1's FAIL above is my own direct manual run of shellcheck, a static linter that needs no network, so the offline envelope does not limit it.

RISK-BEARING VALUE (brief risk all-no, gate model, merged-main diff empty — the fail-safe trigger does not strictly fire; enumerated over the brief's own pinned literals anyway):
- RISK-VALUE: DERIVED — pem-mode = 0600 @ tools/cellctl/cellctl:1639 — repo's standing custody convention for key/PEM files; check_scrubbed fails closed on any widening (row 8 direct run: MISS on widening).
- RISK-VALUE: DERIVED — config-home-mode = 0700 @ tools/cellctl/cellctl:1615 — owner-only traversal for the directory holding the 0600 PEMs (a group/world-readable dir leaks PEM names and mtimes); check fails closed (row 15 direct run: MISS at 0755).
- RISK-VALUE: DERIVED — scrubbed-path-tail = /usr/bin:/bin:/usr/sbin:/sbin @ tools/cellctl/cellctl:1998 — the fixed system tail behind the shim prefix and the one named parent-derived element (the resolved harness dir); never a wholesale parent PATH; row 3's direct run shows the exact 7-element order and canary-dir absence.
- Remaining literals rank last as reversible operational knobs, no derivation owed: SCRUBBED_ENV_KEYS allowlist @ tools/cellctl/cellctl:1943 (rows 3/4 pin it), lock-refusal exit 4 + message @ tools/cellctl/cellctl:2039 (row 7), unknown-kind exit 3 @ tools/cellctl/cellctl:325 (row 11).

VERIFY: FAIL — 3/15 pass, 11 could-not-check, 1 fail. Row 1 (shellcheck exit 1, a static linter needing no network) is the fail; rows 2-10 and 15 are check:ci COULD-NOT-CHECK (hermetic witness owed on darwin, #1491), row 14 is the merged-tree consumers could-not-check; rows 11-13 (plain `check`) pass on the direct run. Per the fail rule the item does NOT advance: status stays implemented, no flip.

Row 1 (shellcheck on the cellctl script) still fails: the SC2086 findings tracked at #1355 plus the SC2030/SC2031 subshell findings. The check:ci rows (2-10, 14, 15) are could-not-check pending the Linux hermetic witness (#1491); rows 11-13 (plain `check`) pass on the direct run.

### Non-implementer verifier re-run — VERIFY: BLOCKED — 0 fail; row 1 now green; check:ci hermetic witness still owed on darwin — 2026-10-01 claude-opus-5-5[1m]

What moved since the last run (2026-09-23 @ 39866201): #1816 (merged 2026-09-30) made the bash oracle shellcheck-clean (#1355 closed), so row 1 has gone from FAIL to exit 0. #1739 moved the oracle to tools/cellctl/testdata/cellctl-shell-oracle.sh. #1970 (f60962e1a) re-pointed this brief's Context and `consumers:` at the Go launcher in tools/desk/cmd/cellctl, and row 1 now names the oracle path, which exists on main. Row 11 now builds and runs the Go port. Rows 2-10, 14 and 15 are unchanged. They are check:ci rows, and on this darwin host the hermetic network-off witness still cannot run them (#1491 open).

This run used a temporary detached worktree at merged origin/main 01015a725b5d6b8c78ce76a1f43b8966d2373c54, with KUBECONFIG=/dev/null and no network-dependent row. The verifier did not implement this item. Toolchain: GNU bash 5.3.20, shellcheck 0.11.0, go1.27.1 darwin/arm64, statusgen v1.0.29.

| # | Command | Expect | Observed | Date | Runner |
|---|---------|--------|----------|------|--------|
| 1 | shellcheck tools/cellctl/testdata/cellctl-shell-oracle.sh | exit 0 | Verify row 1. exit 0 with no findings. The path the row names exists on main. The direct run passes. The hermetic check:ci witness could-not-check on darwin (witness row 1 below) | 2026-10-01 | assay-verifier-app[bot] @ 01015a725b5d (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 2 | bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pass | exit 0; fully provisioned fixture passes every row | Verify row 2. exit 0: 8 ok, 0 FAIL (PEM row, ASSAY_ALLOWED_REPOS row, codex login under the cell home, config home is a real directory with mode 0700, generic codex block). The direct run passes. Hermetic witness could-not-check (darwin) | 2026-10-01 | assay-verifier-app[bot] @ 01015a725b5d (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 3 | bash tools/cellctl/tests/scrubbed-cell.test.sh --case env-scrub | exit 0; no env canaries; allowlist keys cell-relative; composed PATH exactly 7 elements, no canary dir | Verify row 3. exit 0: 13 ok, 0 FAIL. The GH_TOKEN, SSH_AUTH_SOCK and ANTHROPIC_API_KEY canaries are all absent. HOME, TMPDIR, KUBECONFIG=/dev/null, GIT_TERMINAL_PROMPT=0 and CLAUDE_CONFIG_DIR are cell-relative, CODEX_HOME is absent on the claude arm, and DESK_ROOTS comes from CELL_ROOTS. Last line: "composed PATH is EXACTLY the 7 named elements, in order — no canary dir". Hermetic witness could-not-check (darwin) | 2026-10-01 | assay-verifier-app[bot] @ 01015a725b5d (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 4 | bash tools/cellctl/tests/scrubbed-cell.test.sh --case plan-grammar | exit 0; dry-run line, then sorted plan env, argv, cwd, lock; env KEY set equals the allowlist variable | Verify row 4. exit 0: 6 ok, 0 FAIL. The dry-run line comes first, the plan env lines are KEY-sorted, and argv, cwd and lock follow in that order. The env KEY set equals the allowlist variable minus the inactive harness var. Hermetic witness could-not-check (darwin) | 2026-10-01 | assay-verifier-app[bot] @ 01015a725b5d (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 5 | bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-ready | exit 0; READY stub makes smoke exit 0; codex argv exec --ephemeral --sandbox read-only, claude -p; HOME is the cell home | Verify row 5. exit 0: 8 ok, 0 FAIL across both arms. claude was invoked with -p and codex with exec --ephemeral --sandbox read-only, each under the cell home, and each printed READY. Hermetic witness could-not-check (darwin) | 2026-10-01 | assay-verifier-app[bot] @ 01015a725b5d (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 6 | bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-not-ready | exit 0; READY-but-exit-2 and exit-0 "I cannot" each give smoke exit 1 with "smoke: not ready:" | Verify row 6. exit 0: 4 ok, 0 FAIL. READY with a nonzero exit gives exit 1 plus the "smoke: not ready:" line. A wrong but well-formed answer gives exit 1 and names what it said. Hermetic witness could-not-check (darwin) | 2026-10-01 | assay-verifier-app[bot] @ 01015a725b5d (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 7 | bash tools/cellctl/tests/scrubbed-cell.test.sh --case lock | exit 0; live-pid second desk exits 4 "is already running (pid"; dead pid shows stale-lock, down clears, desk proceeds | Verify row 7. exit 0: 6 ok, 0 FAIL. While the pid is alive, a second desk exits 4 with the exact refusal, which names cellctl down. A dead pid shows stale-lock in status, down clears it, and desk proceeds after down. Hermetic witness could-not-check (darwin) | 2026-10-01 | assay-verifier-app[bot] @ 01015a725b5d (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 8 | bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pem | exit 0; symlink PEM MISS naming symlink; 0644 MISS naming 0600; 0600 ok; check exits 1 on either MISS | Verify row 8. exit 0: 5 ok, 0 FAIL. A symlink PEM gives a MISS naming symlink and exit 1. A 0644 PEM gives a MISS naming 0600 and exit 1. A regular 0600 PEM is ok. Hermetic witness could-not-check (darwin) | 2026-10-01 | assay-verifier-app[bot] @ 01015a725b5d (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 9 | bash tools/cellctl/tests/house-cell.test.sh | exit 0 (neighbour regression guard) | Verify row 9. exit 0: 54 ok, 0 FAIL, last line "house-cell.test.sh: OK". Hermetic witness could-not-check (darwin) | 2026-10-01 | assay-verifier-app[bot] @ 01015a725b5d (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 10 | bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-roster | exit 0; two-slug MISS; empty MISS; exact slug ok | Verify row 10. exit 0: 3 ok, 0 FAIL. Multiple entries give a MISS, an empty value gives a MISS, and the exact slug is ok. Hermetic witness could-not-check (darwin) | 2026-10-01 | assay-verifier-app[bot] @ 01015a725b5d (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 11 | d=$(mktemp -d); mkdir -p "$d/x"; printf 'CELL_KIND=scrubbed\nCELL_REPO=%s\nCELL_REPO_SLUG=example-org/example-repo\nCELL_HARNESS=codex\n' "$PWD" > "$d/x/cell.env"; b="$(mktemp -d)/cellctl"; (cd tools/desk && go build -o "$b" ./cmd/cellctl); CELLS_ROOT="$d" "$b" check x; test $? -eq 1 | exit 0; bare scrubbed cell.env loads and check exits 1 with MISS rows | Verify row 11. Overall exit 0. The Go build succeeded. check printed "[check] cell=x ... kind=scrubbed", so the cell loaded with no exit-3 die. It reported MISS rows (config home is a REAL directory, config home mode 0700, roster ASSAY_ALLOWED_REPOS exactly the slug, harness login under the cell home) and ended "[check] fix the MISS rows first" with exit 1. Witness row 11: pass | 2026-10-01 | assay-verifier-app[bot] @ 01015a725b5d (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 12 | for k in HOME ZDOTDIR PATH TMPDIR KUBECONFIG ASSAY_CONFIG_HOME GH_CONFIG_DIR GIT_CONFIG_GLOBAL GIT_CONFIG_NOSYSTEM GIT_TERMINAL_PROMPT CODEX_HOME CLAUDE_CONFIG_DIR DESK_LOOP DESK_SESSION DESK_ROOTS; do grep -qF "\| $k \|" docs/cellctl.md \|\| { echo "missing env row: $k"; exit 1; }; done | exit 0; a docs env-table row per exported var | Verify row 12. Two forms were run. (a) The raw markdown source of the cell, with its table-escape backslashes, pasted literally into bash -c gives "syntax error near unexpected token" and exit 2. (b) The table-rendered form, with plain pipes, exits 0 and prints no "missing env row" line. The rendered form is the authored command, so it is the observation counted. Witness row 12 (which unescapes the cell): pass | 2026-10-01 | assay-verifier-app[bot] @ 01015a725b5d (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 13 | grep -c '^## Scrubbed cells' docs/cellctl.md | exit 0; prints 1 | Verify row 13. exit 0, printed 1. Witness row 13: pass | 2026-10-01 | assay-verifier-app[bot] @ 01015a725b5d (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 14 | statusgen --consumers --root "$(git rev-parse --show-toplevel)" --base $(git merge-base origin/main HEAD) | exit 0; every consumers routing corroborated or deferred | Verify row 14. The as-authored root of "." was replaced with the absolute toplevel because the bare-dot root is write-guarded. exit 0: "consumers: no brief files in the diff against 01015a725b5d... — nothing to corroborate". The merge-base equals HEAD on merged main, so this result is vacuous. A supporting non-vacuous run at --base f60962e1a^ also exits 0: the oracle routing is CORROBORATED, and scrubbed-cell.test.sh and docs/cellctl.md are UNCHECKED, meaning they were not edited in that window. Hermetic witness could-not-check (darwin) | 2026-10-01 | assay-verifier-app[bot] @ 01015a725b5d (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 15 | bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-home-mode | exit 0; 0755 config home MISS naming 0700, exit 1; 0700 ok | Verify row 15. exit 0: 3 ok, 0 FAIL. A 0755 config home gives a MISS naming 0700 and exit 1. A 0700 config home is ok. Hermetic witness could-not-check (darwin) | 2026-10-01 | assay-verifier-app[bot] @ 01015a725b5d (claude-opus-5-5[1m]) (on-behalf-of human:ian) |

Supporting runs that discharge no Verify row and are listed for scope traceability. They correspond to Definition of Done clauses:
- The full scrubbed-cell.test.sh suite (all 13 cases) against the default bash oracle: exit 0, 78 ok, 0 FAIL.
- The same full suite with CELLCTL set to a fresh Go build of tools/desk/cmd/cellctl: exit 0, 78 ok, 0 FAIL. All nine per-case Verify rows also pass individually against the Go build.
- harness.test.sh, container-cell.test.sh and cockpit.test.sh each exit 0 with 0 FAIL (the DoD byte-identical clause).
- A CELL_KIND=local cell.env still refuses with exit 3 and "is not a known kind (k8s|house|container|scrubbed)" on both the oracle and the Go build (the DoD retired-bridge clause).

Scope finding: the brief's Context now says the Go launcher carries this behaviour. But rows 2-10 and 15 run scrubbed-cell.test.sh with CELLCTL unset, so as written they exercise the bash oracle, and only row 11 exercises the Go port. The Go-port runs above passed, but no Verify row pins them. Tracked on #1968.

Execution witness (statusgen verifyrun --dry-run, as emitted; it was not written back to the brief):

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `shellcheck tools/cellctl/testdata/cellctl-shell-oracle.sh` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-01 | assay-verifier-app[bot] @ 01015a725b5d (on-behalf-of human:ian) (forge-identity) |
| 2 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pass` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-01 | assay-verifier-app[bot] @ 01015a725b5d (on-behalf-of human:ian) (forge-identity) |
| 3 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case env-scrub` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-01 | assay-verifier-app[bot] @ 01015a725b5d (on-behalf-of human:ian) (forge-identity) |
| 4 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case plan-grammar` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-01 | assay-verifier-app[bot] @ 01015a725b5d (on-behalf-of human:ian) (forge-identity) |
| 5 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-ready` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-01 | assay-verifier-app[bot] @ 01015a725b5d (on-behalf-of human:ian) (forge-identity) |
| 6 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-not-ready` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-01 | assay-verifier-app[bot] @ 01015a725b5d (on-behalf-of human:ian) (forge-identity) |
| 7 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case lock` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-01 | assay-verifier-app[bot] @ 01015a725b5d (on-behalf-of human:ian) (forge-identity) |
| 8 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pem` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-01 | assay-verifier-app[bot] @ 01015a725b5d (on-behalf-of human:ian) (forge-identity) |
| 9 | `bash tools/cellctl/tests/house-cell.test.sh` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-01 | assay-verifier-app[bot] @ 01015a725b5d (on-behalf-of human:ian) (forge-identity) |
| 10 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-roster` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-01 | assay-verifier-app[bot] @ 01015a725b5d (on-behalf-of human:ian) (forge-identity) |
| 11 | `d=$(mktemp -d); mkdir -p "$d/x"; printf 'CELL_KIND=scrubbed\nCELL_REPO=%s\nCELL_REPO_SLUG=example-org/example-repo\nCELL_HARNESS=codex\n' "$PWD" > "$d/x/cell.env"; b="$(mktemp -d)/cellctl"; (cd tools/desk && go build -o "$b" ./cmd/cellctl); CELLS_ROOT="$d" "$b" check x; test $? -eq 1` | pass exit=0 | sha256:ea447d5d2f35 | 2026-10-01 | assay-verifier-app[bot] @ 01015a725b5d (on-behalf-of human:ian) (forge-identity) |
| 12 | `for k in HOME ZDOTDIR PATH TMPDIR KUBECONFIG ASSAY_CONFIG_HOME GH_CONFIG_DIR GIT_CONFIG_GLOBAL GIT_CONFIG_NOSYSTEM GIT_TERMINAL_PROMPT CODEX_HOME CLAUDE_CONFIG_DIR DESK_LOOP DESK_SESSION DESK_ROOTS; do grep -qF "\| $k \|" docs/cellctl.md \|\| { echo "missing env row: $k"; exit 1; }; done` | pass exit=0 | sha256:e3b0c44298fc | 2026-10-01 | assay-verifier-app[bot] @ 01015a725b5d (on-behalf-of human:ian) (forge-identity) |
| 13 | `grep -c '^## Scrubbed cells' docs/cellctl.md` | pass exit=0 | sha256:4355a46b19d3 | 2026-10-01 | assay-verifier-app[bot] @ 01015a725b5d (on-behalf-of human:ian) (forge-identity) |
| 14 | `statusgen --consumers --root . --base $(git merge-base origin/main HEAD)` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-01 | assay-verifier-app[bot] @ 01015a725b5d (on-behalf-of human:ian) (forge-identity) |
| 15 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-home-mode` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-01 | assay-verifier-app[bot] @ 01015a725b5d (on-behalf-of human:ian) (forge-identity) |

RISK-BEARING VALUE. The brief's risk is all no and it is not irreversible. The metadata is present, and the diff scope (cellctl launcher, oracle, tests, docs) is not a risk-classed path, so the fail-safe trigger does not strictly fire. The values were enumerated anyway, from the Deliverables and the merged code in both implementations:
- pem-mode = 0o600 @ tools/desk/cmd/cellctl/check.go:392 (oracle: tools/cellctl/testdata/cellctl-shell-oracle.sh:1712)
- config-home-mode = 0o700 @ tools/desk/cmd/cellctl/check.go:352 (oracle :1688). The config home is created 0700 at tools/desk/cmd/cellctl/new.go:505 and oracle :3504
- path-tail = "/usr/bin:/bin:/usr/sbin:/sbin" @ tools/desk/cmd/cellctl/env.go:120 (oracle :2071)
- env allowlist = a 19-key list @ tools/desk/cmd/cellctl/env.go:19 (oracle :2016)
- lock-refusal exit = 4 @ tools/desk/cmd/cellctl/lock.go:28 (oracle :2113)
- unknown-kind exit = 3 via die @ tools/desk/cmd/cellctl/cell.go:340 (oracle :343)
- smoke prompt = "Reply with the single word READY and nothing else." @ tools/desk/cmd/cellctl/smoke.go:50 (oracle :2591)

Ranking: every value here can be undone by an edit and a redeploy. The three custody values rank highest because a wrong value silently widens what the cell exposes. The exit codes, the prompt and the allowlist are operational contract and rank last.
- RISK-VALUE: DERIVED — pem-mode = 0o600 @ tools/desk/cmd/cellctl/check.go:392 — an App private key must be readable and writable by its owner only. 0600 is the narrowest mode that still lets the owning user's tools read the key, and it is the same floor ssh enforces on private keys. Any group or other bit exposes the key to other local accounts. check fails closed on a widened mode or a symlink (row 8).
- RISK-VALUE: DERIVED — config-home-mode = 0o700 @ tools/desk/cmd/cellctl/check.go:352 — owner-only list and traverse on the directory holding the PEMs. 0600 on the files does not hide their names or mtimes in a group- or world-listable directory, which is exactly the gap the brief's facts name. 0700 is the minimum the owner needs to use the directory (row 15).
- RISK-VALUE: DERIVED — path-tail = "/usr/bin:/bin:/usr/sbin:/sbin" @ tools/desk/cmd/cellctl/env.go:120 — the default tail is the four OS system directories, and the parent PATH is never inherited wholesale. Three entries stay operator-influenced. First, the desk-tools bindir is DESK_TOOLS_BIN (cell.go:259, default /opt/desk-tools/bin). It is read from an environment seeded from the launching process (cell.go:52-61, :282) with cell.env layered over it (cell.go:290), and it is PATH element 2. Second, the harness directory is resolved on the parent PATH (env.go:29-38). Both come before the tail (env.go:124-126), so a binary in either can shadow a system tool. Third, a CELL_PATH from cell.env or the parent environment replaces the tail outright (env.go:121-122). The Deliverables name the harness directory and a cell.env CELL_PATH but call every other element fixed, so the parent-environment reach of DESK_TOOLS_BIN and CELL_PATH goes beyond what they describe. That tension is a follow-up on #1968, not a verdict here. With the default tail this is the brief's seven-element contract. Row 3 proves the default order and that a parent-PATH canary directory is absent.

rows_passed=3 rows_total=15. Rows 11, 12 and 13 have both a hand run and a witness pass. The 12 check:ci rows (1-10, 14 and 15) each exited 0 on a direct run, but the hermetic network-off witness could-not-check them on darwin. No row failed.

RISK-VALUE: DERIVED — pem-mode = 0o600 @ tools/desk/cmd/cellctl/check.go:392; config-home-mode = 0o700 @ tools/desk/cmd/cellctl/check.go:352; path-tail default = "/usr/bin:/bin:/usr/sbin:/sbin" @ tools/desk/cmd/cellctl/env.go:120, overridable by CELL_PATH from cell.env or the parent environment (env.go:121-122) and preceded by the desk-tools bindir DESK_TOOLS_BIN (cell.go:259) and the harness directory (env.go:124-126) (reasons above)

VERIFY: BLOCKED

### Non-implementer verifier re-run — 2026-10-09 assay-verifier-app[bot] @ ca489e07187b (claude-opus-5-5) (on-behalf-of human:ian)

Third verify pass, on merged main ca489e07187b23ed1687b01795ea9fa7f92e39a9. The verifier did not implement this item. Toolchain: GNU bash 5.3.20, shellcheck 0.11.0, go1.27.1 darwin/arm64, statusgen v1.0.34.

What moved since the last run (2026-10-01 @ 01015a725b5d): docs/cellctl.md (+205 lines), and the Go launcher files check.go, cell.go and new.go under tools/desk/cmd/cellctl (about 100 changed lines each), env.go (+1) and the bash oracle (+2). tools/cellctl/tests/scrubbed-cell.test.sh and house-cell.test.sh did not change.

| Row | Command | Exit | Observed | Date | Runner |
|-----|---------|------|----------|------|--------|
| 1 | Verify row 1 as written (throwaway HOME, KUBECONFIG=/dev/null) | 0 | no output, no findings | 2026-10-09 | assay-verifier-app[bot] @ ca489e07187b (claude-opus-5-5) (on-behalf-of human:ian) |
| 2 | Verify row 2 as written (throwaway HOME, KUBECONFIG=/dev/null) | 0 | 8 ok, 0 FAIL; `scrubbed-cell.test.sh: OK` | 2026-10-09 | assay-verifier-app[bot] @ ca489e07187b (claude-opus-5-5) (on-behalf-of human:ian) |
| 3 | Verify row 3 as written (throwaway HOME, KUBECONFIG=/dev/null) | 0 | 13 ok, 0 FAIL; the last line reads that the composed PATH is exactly the 7 named elements, in order, with no canary dir. Expect clauses (i) and (iii) are asserted; clause (ii) is asserted for only some keys (finding 1) | 2026-10-09 | assay-verifier-app[bot] @ ca489e07187b (claude-opus-5-5) (on-behalf-of human:ian) |
| 4 | Verify row 4 as written (throwaway HOME, KUBECONFIG=/dev/null) | 0 | 6 ok, 0 FAIL | 2026-10-09 | assay-verifier-app[bot] @ ca489e07187b (claude-opus-5-5) (on-behalf-of human:ian) |
| 5 | Verify row 5 as written (throwaway HOME, KUBECONFIG=/dev/null) | 0 | 8 ok, 0 FAIL; the claude stub was called with -p and the codex stub with exec --ephemeral --sandbox read-only, each under the cell home | 2026-10-09 | assay-verifier-app[bot] @ ca489e07187b (claude-opus-5-5) (on-behalf-of human:ian) |
| 6 | Verify row 6 as written (throwaway HOME, KUBECONFIG=/dev/null) | 0 | 4 ok, 0 FAIL | 2026-10-09 | assay-verifier-app[bot] @ ca489e07187b (claude-opus-5-5) (on-behalf-of human:ian) |
| 7 | Verify row 7 as written (throwaway HOME, KUBECONFIG=/dev/null) | 0 | 6 ok, 0 FAIL | 2026-10-09 | assay-verifier-app[bot] @ ca489e07187b (claude-opus-5-5) (on-behalf-of human:ian) |
| 8 | Verify row 8 as written (throwaway HOME, KUBECONFIG=/dev/null) | 0 | 5 ok, 0 FAIL | 2026-10-09 | assay-verifier-app[bot] @ ca489e07187b (claude-opus-5-5) (on-behalf-of human:ian) |
| 9 | Verify row 9 as written (throwaway HOME, KUBECONFIG=/dev/null) | 0 | 54 ok, 0 FAIL; `house-cell.test.sh: OK` | 2026-10-09 | assay-verifier-app[bot] @ ca489e07187b (claude-opus-5-5) (on-behalf-of human:ian) |
| 10 | Verify row 10 as written (throwaway HOME, KUBECONFIG=/dev/null) | 0 | 3 ok, 0 FAIL | 2026-10-09 | assay-verifier-app[bot] @ ca489e07187b (claude-opus-5-5) (on-behalf-of human:ian) |
| 11 | Verify row 11 as written (throwaway HOME, KUBECONFIG=/dev/null) | 0 | the Go build succeeds; `check x` loads the cell as kind=scrubbed without the exit 3 refusal, prints MISS rows (the roster, the config home's 0700 mode, the exact-roster test and the harness login among them), and ends `[check] fix the MISS rows first` | 2026-10-09 | assay-verifier-app[bot] @ ca489e07187b (claude-opus-5-5) (on-behalf-of human:ian) |
| 12 | Verify row 12 with the table's escaped pipes unescaped (throwaway HOME, KUBECONFIG=/dev/null) | 0 | no `missing env row` line. The cell text taken literally, escapes included, is a bash syntax error (exit 2) | 2026-10-09 | assay-verifier-app[bot] @ ca489e07187b (claude-opus-5-5) (on-behalf-of human:ian) |
| 13 | Verify row 13 as written (throwaway HOME, KUBECONFIG=/dev/null) | 0 | prints `1` | 2026-10-09 | assay-verifier-app[bot] @ ca489e07187b (claude-opus-5-5) (on-behalf-of human:ian) |
| 14 | Verify row 14 as written (throwaway HOME, KUBECONFIG=/dev/null) | 0 | prints that there are no brief files in the diff and nothing to corroborate. On merged main the merge-base equals HEAD, so the row passes without checking anything | 2026-10-09 | assay-verifier-app[bot] @ ca489e07187b (claude-opus-5-5) (on-behalf-of human:ian) |
| 15 | Verify row 15 as written (throwaway HOME, KUBECONFIG=/dev/null) | 0 | 3 ok, 0 FAIL | 2026-10-09 | assay-verifier-app[bot] @ ca489e07187b (claude-opus-5-5) (on-behalf-of human:ian) |

Mutations. Each was made to tools/cellctl/testdata/cellctl-shell-oracle.sh, the implementation these rows run, and reverted afterwards; the oracle was byte-identical to main at the end. Nine of ten turned their row red:
- Row 3: `env -i` replaced by `env` at :2151 gives exit 1 with 3 FAILED (all three canaries reach the harness). The parent PATH appended to the composed PATH at :2075 gives exit 1 with 1 FAILED.
- Row 3, **survived**: the ASSAY_CONFIG_HOME value at :2046 changed from the cell's config home to the operator's. Row 3 exits 0, row 4 exits 0 and the full scrubbed suite exits 0 (finding 1).
- Row 6: dropping the exit-code half of the READY test at :2611 gives exit 1 with 2 FAILED. Dropping the READY half gives exit 1 with 2 FAILED.
- Row 7: the live-pid test at :2113 forced false gives exit 1 with 2 FAILED (the second desk no longer exits 4).
- Row 8: the PEM mode 600 changed to 644 at :1714 gives exit 1 with 2 FAILED. The symlink test at :1709 forced false gives exit 1 with 1 FAILED.
- Row 10: the exact roster comparison at :1721 loosened to a prefix match gives exit 1 with 1 FAILED.
- Row 15: the config home mode 700 changed to 755 at :1690 gives exit 1 with 2 FAILED.

Findings. None of them is the reason for the verdict below. Finding 2 is partly tracked already: #2067 for the drift between the two implementations, #1273 for the suite not running in CI. Findings 1, 3 and 4 are not yet filed; the filing follows this Evidence.
1. **Row 3 asserts less than its Expect.** Clause (ii) says every allowlisted key is present with its cell-relative value. The case checks values for HOME, TMPDIR, KUBECONFIG, GIT_TERMINAL_PROMPT, CLAUDE_CONFIG_DIR, CLAUDE_CODE_ENABLE_PROMPT_SUGGESTION, DESK_ROOTS and PATH only. It asserts no value for ASSAY_CONFIG_HOME, GH_CONFIG_DIR, GIT_CONFIG_GLOBAL, GIT_CONFIG_NOSYSTEM, ZDOTDIR, SHELL, DESK_LOOP, DESK_SESSION, TERM or LANG, which is why the mutation above survived. Row 4 compares the dry-run plan's key names with the allowlist, not their values.
   - No implementation defect was observed here: the dry-run plan from both the oracle and a fresh Go build shows ASSAY_CONFIG_HOME, GH_CONFIG_DIR, GIT_CONFIG_GLOBAL, HOME, TMPDIR and ZDOTDIR under the cell directory, and GIT_CONFIG_NOSYSTEM=1.
   - The live harness values of the unasserted keys were not checked.
2. **Rows 2 to 10 and 15 run the bash oracle, and the Go launcher no longer passes the same suite.** The suite defaults CELLCTL to the oracle (scrubbed-cell.test.sh:21); only row 11 builds the Go launcher that Context says carries the behaviour.
   - Supporting run, not a Verify row: the full scrubbed suite with CELLCTL set to a fresh Go build and CELLCTL_DESKWT=0 exits 1 with 76 ok and 2 FAIL, both in the check-pass case. On 2026-10-01 the same run exited 0 with 78 ok.
   - Cause: the Go check now probes `codex features list` (tools/desk/cmd/cellctl/check.go:482, changed by #2007), and the suite's codex stub answers only `config get`. The oracle still probes `codex config get features.multi_agent` (:1948).
   - The other Go cases pass under CELLCTL_DESKWT=0. No workflow under .github/workflows runs this suite.
3. **The suite calls the real deskwt when one is installed.** It puts its stub deskwt in the fixture's desk-tools directory, but both implementations resolve `deskwt role-init` from the parent PATH (tools/desk/cmd/cellctl/git.go:220-228; oracle :1857-1859).
   - On a host with the desk tools installed, every live `desk` case therefore calls the installed deskwt. On the verify host each such call was refused, and each refusal wrote a row to the operator's live desk audit log: about twenty rows over this run, from the row 3, 7 and 9 runs and the supporting suite runs. With the Go build the cases env-scrub, lock, status and down stop at that refusal (exit 3) unless CELLCTL_DESKWT=0 is set.
   - The oracle discards that output and falls back to `git worktree add`, so rows 3 and 7 stay green.
4. Context lists changelog/desk-containers-09-scrubbed-cell.md as planned. It does not exist on main, and nothing under changelog/ names this item. Context also still marks tools/cellctl/tests/scrubbed-cell.test.sh as planned, though it exists.

Not checked: the Definition of Done neighbour suites (harness.test.sh, container-cell.test.sh, cockpit.test.sh), which are not Verify rows; row 14 against a non-empty diff; the live harness values named in finding 1.

RISK-BEARING VALUE. The brief's risk answers are all no. Every value named in the 2026-10-01 block still holds on this main; several line numbers moved, and the current ones are:
- RISK-VALUE: DERIVED — pem-mode = 0o600 @ tools/desk/cmd/cellctl/check.go:425 (oracle :1714) — owner-only read and write is the narrowest mode that still lets the owning user's tools read an App private key. Check fails closed on a wider mode or a symlink (row 8).
- RISK-VALUE: DERIVED — config-home-mode = 0o700 @ tools/desk/cmd/cellctl/check.go:385 (oracle :1690) — owner-only list and traverse on the directory holding the keys, the minimum the owner needs to use it (row 15). The directory is still created 0755 and set to 0700 in a second step (new.go:470-474).
- RISK-VALUE: DERIVED — path-tail = "/usr/bin:/bin:/usr/sbin:/sbin" @ tools/desk/cmd/cellctl/env.go:120 (oracle :2073) — the four system directories; the parent PATH is not inherited (row 3). The CELL_PATH override (env.go:121-122) and the DESK_TOOLS_BIN default (cell.go:295) are unchanged in meaning.
- Unchanged in value: the 19-key env allowlist (env.go:19), lock refusal exit 4 (lock.go:28), unknown-kind exit 3 (cell.go:383) and the smoke prompt (smoke.go:50).

Execution witness, as `statusgen verifyrun --brief <this brief> --root .` wrote it (exit 2). Rows 11, 12 and 13 pass. The twelve check:ci rows are could-not-run, because the verify host is darwin and has no network-off sandbox (#1800):

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `shellcheck tools/cellctl/testdata/cellctl-shell-oracle.sh` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-09 | assay-verifier-app[bot] @ ca489e07187b (on-behalf-of human:ian) (forge-identity) |
| 2 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pass` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-09 | assay-verifier-app[bot] @ ca489e07187b (on-behalf-of human:ian) (forge-identity) |
| 3 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case env-scrub` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-09 | assay-verifier-app[bot] @ ca489e07187b (on-behalf-of human:ian) (forge-identity) |
| 4 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case plan-grammar` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-09 | assay-verifier-app[bot] @ ca489e07187b (on-behalf-of human:ian) (forge-identity) |
| 5 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-ready` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-09 | assay-verifier-app[bot] @ ca489e07187b (on-behalf-of human:ian) (forge-identity) |
| 6 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-not-ready` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-09 | assay-verifier-app[bot] @ ca489e07187b (on-behalf-of human:ian) (forge-identity) |
| 7 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case lock` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-09 | assay-verifier-app[bot] @ ca489e07187b (on-behalf-of human:ian) (forge-identity) |
| 8 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pem` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-09 | assay-verifier-app[bot] @ ca489e07187b (on-behalf-of human:ian) (forge-identity) |
| 9 | `bash tools/cellctl/tests/house-cell.test.sh` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-09 | assay-verifier-app[bot] @ ca489e07187b (on-behalf-of human:ian) (forge-identity) |
| 10 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-roster` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-09 | assay-verifier-app[bot] @ ca489e07187b (on-behalf-of human:ian) (forge-identity) |
| 11 | `d=$(mktemp -d); mkdir -p "$d/x"; printf 'CELL_KIND=scrubbed\nCELL_REPO=%s\nCELL_REPO_SLUG=example-org/example-repo\nCELL_HARNESS=codex\n' "$PWD" > "$d/x/cell.env"; b="$(mktemp -d)/cellctl"; (cd tools/desk && go build -o "$b" ./cmd/cellctl); CELLS_ROOT="$d" "$b" check x; test $? -eq 1` | pass exit=0 | sha256:09a640689e36 | 2026-10-09 | assay-verifier-app[bot] @ ca489e07187b (on-behalf-of human:ian) (forge-identity) |
| 12 | `for k in HOME ZDOTDIR PATH TMPDIR KUBECONFIG ASSAY_CONFIG_HOME GH_CONFIG_DIR GIT_CONFIG_GLOBAL GIT_CONFIG_NOSYSTEM GIT_TERMINAL_PROMPT CODEX_HOME CLAUDE_CONFIG_DIR DESK_LOOP DESK_SESSION DESK_ROOTS; do grep -qF "\| $k \|" docs/cellctl.md \|\| { echo "missing env row: $k"; exit 1; }; done` | pass exit=0 | sha256:e3b0c44298fc | 2026-10-09 | assay-verifier-app[bot] @ ca489e07187b (on-behalf-of human:ian) (forge-identity) |
| 13 | `grep -c '^## Scrubbed cells' docs/cellctl.md` | pass exit=0 | sha256:4355a46b19d3 | 2026-10-09 | assay-verifier-app[bot] @ ca489e07187b (on-behalf-of human:ian) (forge-identity) |
| 14 | `statusgen --consumers --root . --base $(git merge-base origin/main HEAD)` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-09 | assay-verifier-app[bot] @ ca489e07187b (on-behalf-of human:ian) (forge-identity) |
| 15 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-home-mode` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-09 | assay-verifier-app[bot] @ ca489e07187b (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#2448 run=073a714c27279f4c0297fc219caf1e477237349fd7fb43e7adbb00a69a250aa5 source=ca489e07187b23ed1687b01795ea9fa7f92e39a9 brief=docs/streams/desk-containers/brief-09-scrubbed-host-cell.md model=claude-opus-5-5 tier=any

rows_passed=3 rows_total=15. Rows 11, 12 and 13 have a hand run and a witness pass. Rows 1 to 10, 14 and 15 each exit 0 by hand and have no witness. No row failed.

VERIFY: BLOCKED — no row failed. Twelve check:ci rows have no execution witness on this host (#1800), so the run is not a pass. Separately, row 3 does not assert all of its Expect, and the Go launcher fails the check-pass case that the rows run only against the bash oracle.

**The board row is not changed by this run and stays `implemented`.**

### Non-implementer verifier re-run — 2026-10-11 assay-verifier-app[bot] @ 251e9473928e (claude-opus-5-5) (on-behalf-of human:ian)

Fourth verify pass, on merged main 251e9473928e6e8c8c5ffbd331833900331043f1, in a temporary detached worktree cut at that commit. The verifier did not implement this item. Toolchain: GNU bash 5.3.20, shellcheck 0.11.0, go1.27.1 darwin/arm64, tmux 3.7c, git 2.56.0, statusgen v1.0.37.

What moved since the last run (2026-10-09 @ ca489e07187b): the bash oracle, scrubbed-cell.test.sh and house-cell.test.sh are byte-identical. The Go launcher under tools/desk/cmd/cellctl changed through #2446 (per-role starting context), #2470 (a machine-wide defaults.env in the cells root) and #2510 (session and custody for desk helpers). The scrubbed PATH tail is now a named constant in envkeys.go, and docs/cellctl.md gained about 220 lines.

How each row ran: from the worktree root, with a fresh empty HOME per row, KUBECONFIG=/dev/null, GH_TOKEN and DESK_ROOTS unset, and the directories holding the installed desk tools removed from PATH. That keeps the suite from calling the installed deskwt (#2464). Row 11 built offline (GOPROXY=off, module cache already populated). No row contacted a network endpoint or a model.

| # | Command | Expect | Observed | Date | Runner |
|---|---------|--------|----------|------|--------|
| 1 | Verify row 1 as written | exit 0 | exit 0, no output, no findings | 2026-10-11 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 2 | Verify row 2 as written | exit 0; provisioned fixture passes every row | exit 0; 8 ok, 0 FAIL; last line reads scrubbed-cell.test.sh: OK | 2026-10-11 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 3 | Verify row 3 as written | exit 0; no canary reaches the harness; allowlisted keys carry cell values; PATH is exactly the 7 elements | exit 0; 13 ok, 0 FAIL; the three env canaries are absent and the last row reads that the composed PATH is exactly the 7 named elements, in order, with no canary dir. Clause (ii) is asserted for only some keys (finding 1) | 2026-10-11 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 4 | Verify row 4 as written | exit 0; plan grammar and sorted keys equal the allowlist | exit 0; 6 ok, 0 FAIL | 2026-10-11 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 5 | Verify row 5 as written | exit 0; READY passes; stub argv and HOME recorded | exit 0; 8 ok, 0 FAIL; codex stub called with exec --ephemeral --sandbox read-only and claude stub with -p, each under the cell home | 2026-10-11 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 6 | Verify row 6 as written | exit 0; wrong exit code or wrong answer makes smoke exit 1 | exit 0; 4 ok, 0 FAIL | 2026-10-11 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 7 | Verify row 7 as written | exit 0; live pid refuses with exit 4; dead pid is stale-lock; down clears it | exit 0; 6 ok, 0 FAIL | 2026-10-11 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 8 | Verify row 8 as written | exit 0; symlink PEM and 0644 PEM are MISS; 0600 is ok | exit 0; 5 ok, 0 FAIL | 2026-10-11 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 9 | Verify row 9 as written | exit 0 | exit 0; 54 ok, 0 FAIL; last line reads house-cell.test.sh: OK | 2026-10-11 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 10 | Verify row 10 as written | exit 0; two entries and an empty value are MISS; the exact slug is ok | exit 0; 3 ok, 0 FAIL | 2026-10-11 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 11 | Verify row 11 as written | exit 0; a bare scrubbed cell.env loads and check exits 1 | exit 0; the Go build succeeds; check prints kind=scrubbed with no exit-3 refusal, lists MISS rows (roster, config home real directory, config home mode 0700, exact roster scope, harness login under the cell home) and ends with fix the MISS rows first | 2026-10-11 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 12 | Verify row 12 with the table's escaped pipes unescaped | exit 0; a docs env row for each of the 15 keys | exit 0; no missing env row line printed | 2026-10-11 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 13 | Verify row 13 as written | exit 0; prints 1 | exit 0; prints 1 | 2026-10-11 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 14 | Verify row 14 as written | exit 0 | exit 0; prints that the diff against 251e9473928e has no brief files and there is nothing to corroborate. On merged main the merge-base equals HEAD, so this exit 0 corroborates nothing | 2026-10-11 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 15 | Verify row 15 as written | exit 0; a 0755 config home is a MISS naming 0700; 0700 is ok | exit 0; 3 ok, 0 FAIL | 2026-10-11 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |

Mutations. Each mutation went into a scratch copy of tools/cellctl/testdata/cellctl-shell-oracle.sh outside the worktree. The suite ran against that copy through its CELLCTL variable, so the worktree was never edited. First, each of the six cases passed against an unmutated copy. Nine of ten mutations turned their row red, the same result as the 2026-10-09 run:
- Row 3: env -i replaced by env at oracle :2151 gives exit 1, 3 FAIL. Appending the parent PATH to the composed PATH at :2075 gives exit 1, 1 FAIL.
- Row 3, **survived**: the ASSAY_CONFIG_HOME value at :2046 changed from the cell config home to the operator's gives exit 0, 13 ok (finding 1).
- Row 6: dropping the exit-code half of the READY test at :2611 gives exit 1, 2 FAIL. Dropping the READY half gives exit 1, 2 FAIL.
- Row 7: the live-pid test at :2113 forced false gives exit 1, 2 FAIL.
- Row 8: PEM mode 600 changed to 644 at :1714 gives exit 1, 2 FAIL. The symlink test at :1709 forced false gives exit 1, 1 FAIL.
- Row 10: the exact roster comparison at :1721 loosened to a prefix match gives exit 1, 1 FAIL.
- Row 15: config home mode 700 changed to 755 at :1690 gives exit 1, 2 FAIL.

Findings. None of them is the reason for the verdict below.
1. **Row 3 asserts less than its Expect** (not yet filed). Clause (ii) says every allowlisted key is present with its cell-relative value. The env-scrub case checks values only for HOME, TMPDIR, KUBECONFIG, GIT_TERMINAL_PROMPT, CLAUDE_CONFIG_DIR, CLAUDE_CODE_ENABLE_PROMPT_SUGGESTION, DESK_ROOTS and PATH. That gap is why the ASSAY_CONFIG_HOME mutation survived again.
2. **The Go launcher still fails the check-pass case** (#2465). Supporting run, not a Verify row: the full scrubbed suite against a fresh Go build, with CELLCTL_DESKWT=0, exits 1 with 76 ok and 2 FAIL, both in check-pass. The cause is unchanged: the Go check probes codex features list (tools/desk/cmd/cellctl/codex_capacity.go:83), but the suite's codex stub answers only config get. Rows 2 to 10 and 15 run only the bash oracle.
3. **The suite calls the installed deskwt** (#2464). This run avoided it by removing the desk-tools directories from PATH, and no desk audit row was written.
4. Context still lists changelog/desk-containers-09-scrubbed-cell.md and scrubbed-cell.test.sh as planned. The changelog fragment does not exist on main; the test suite does. The frontmatter sources still cite tools/cellctl/cellctl, which is gone from main (#1968 tracks that part). The changelog part is not yet filed.
5. **New: a parent-shell CELL_PATH replaces the composed PATH's system tail.** Context says a cell.env CELL_PATH key overrides the trailing system part, and that the parent shell contributes nothing else. Both implementations, though, read CELL_PATH from the launching process environment. The oracle inherits the exported variable (:2074). The Go launcher seeds its Env from os.Environ (tools/desk/cmd/cellctl/cell.go:58-66), and its defaults template documents the order as compiled default, then process environment, then defaults.env, then cell.env (envkeys.go:405). CELL_PATH is also a machine-wide key now (envkeys.go:122), so a cells-root defaults.env can set it too. Supporting run, not a Verify row: one scratch scrubbed cell with no CELL_PATH in its cell.env, then DRY_RUN=1 desk run under env -i.
   - With no CELL_PATH, both the oracle and a fresh Go build print the 7-element PATH.
   - With CELL_PATH=/parent-canary-dir exported by the parent, both print a PATH of shim, desk-tools bindir, harness dir and then /parent-canary-dir.
   - Row 3 cannot see this because the suite unsets CELL_PATH before its fixture (scrubbed-cell.test.sh:34).
   - Only the operator's own shell or cells root can set the value, so this widens no credential path. It is still the parent-to-cell leak class this kind exists to close, and the brief does not authorise it. Not yet filed.

Not checked: the Definition of Done neighbour suites (harness.test.sh, container-cell.test.sh, cockpit.test.sh), which are not Verify rows; row 14 against a non-empty diff; the live harness values of the keys named in finding 1.

RISK-BEARING VALUE. The brief's risk answers are all no. Enumeration covered the literals named in Context and Task, plus the diff since ca489e07187b in the scrubbed code paths (env.go, check.go, new.go, envkeys.go, cell.go). The only value change in scope is the PATH tail, which moved from a literal into a named constant with the same text. Current lines:
- RISK-VALUE: DERIVED — pem-mode = 0o600 @ tools/desk/cmd/cellctl/check.go:445 (oracle :1714) — owner-only read and write is the narrowest mode that still lets the owning user's tools read an App private key. Check fails closed on a wider mode or a symlink, and row 8 plus its two mutations prove it.
- RISK-VALUE: DERIVED — config-home-mode = 0o700 @ tools/desk/cmd/cellctl/check.go:405 (oracle :1690) — owner-only list and traverse on the directory holding the keys is the minimum the owner needs to use it (row 15 and its mutation). new still creates the directory 0755 and sets it to 0700 in a second step (new.go:561, :569).
- RISK-VALUE: DERIVED — scrubbedPathTail = "/usr/bin:/bin:/usr/sbin:/sbin" @ tools/desk/cmd/cellctl/envkeys.go:89, read at env.go:120 (oracle :2073) — the four standard system directories, with no parent PATH inherited (row 3). The override path is finding 5.
- Unchanged in value: the 19-key env allowlist (tools/desk/cmd/cellctl/env.go:19-23, oracle :2018), lock refusal exit 4 (lock.go:28), unknown-kind exit 3 (cell.go:533) and the smoke prompt (smoke.go:50).

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `shellcheck tools/cellctl/testdata/cellctl-shell-oracle.sh` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ 251e9473928e+dirty (on-behalf-of human:ian) (forge-identity) |
| 2 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pass` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ 251e9473928e+dirty (on-behalf-of human:ian) (forge-identity) |
| 3 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case env-scrub` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ 251e9473928e+dirty (on-behalf-of human:ian) (forge-identity) |
| 4 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case plan-grammar` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ 251e9473928e+dirty (on-behalf-of human:ian) (forge-identity) |
| 5 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-ready` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ 251e9473928e+dirty (on-behalf-of human:ian) (forge-identity) |
| 6 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-not-ready` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ 251e9473928e+dirty (on-behalf-of human:ian) (forge-identity) |
| 7 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case lock` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ 251e9473928e+dirty (on-behalf-of human:ian) (forge-identity) |
| 8 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pem` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ 251e9473928e+dirty (on-behalf-of human:ian) (forge-identity) |
| 9 | `bash tools/cellctl/tests/house-cell.test.sh` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ 251e9473928e+dirty (on-behalf-of human:ian) (forge-identity) |
| 10 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-roster` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ 251e9473928e+dirty (on-behalf-of human:ian) (forge-identity) |
| 11 | `d=$(mktemp -d); mkdir -p "$d/x"; printf 'CELL_KIND=scrubbed\nCELL_REPO=%s\nCELL_REPO_SLUG=example-org/example-repo\nCELL_HARNESS=codex\n' "$PWD" > "$d/x/cell.env"; b="$(mktemp -d)/cellctl"; (cd tools/desk && go build -o "$b" ./cmd/cellctl); CELLS_ROOT="$d" "$b" check x; test $? -eq 1` | pass exit=0 | sha256:8a3287252fac | 2026-10-11 | assay-verifier-app[bot] @ 251e9473928e+dirty (on-behalf-of human:ian) (forge-identity) |
| 12 | `for k in HOME ZDOTDIR PATH TMPDIR KUBECONFIG ASSAY_CONFIG_HOME GH_CONFIG_DIR GIT_CONFIG_GLOBAL GIT_CONFIG_NOSYSTEM GIT_TERMINAL_PROMPT CODEX_HOME CLAUDE_CONFIG_DIR DESK_LOOP DESK_SESSION DESK_ROOTS; do grep -qF "\| $k \|" docs/cellctl.md \|\| { echo "missing env row: $k"; exit 1; }; done` | pass exit=0 | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ 251e9473928e+dirty (on-behalf-of human:ian) (forge-identity) |
| 13 | `grep -c '^## Scrubbed cells' docs/cellctl.md` | pass exit=0 | sha256:4355a46b19d3 | 2026-10-11 | assay-verifier-app[bot] @ 251e9473928e+dirty (on-behalf-of human:ian) (forge-identity) |
| 14 | `statusgen --consumers --root . --base $(git merge-base origin/main HEAD)` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ 251e9473928e+dirty (on-behalf-of human:ian) (forge-identity) |
| 15 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-home-mode` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ 251e9473928e+dirty (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#2562 run=f232d5a5593feaf989e034c38d6ea7573f88b80cb9999e9d55c5cb9599343599 source=251e9473928e6e8c8c5ffbd331833900331043f1 brief=docs/streams/desk-containers/brief-09-scrubbed-host-cell.md model=claude-opus-5-5 tier=any

rows_passed=3 rows_total=15. Rows 11, 12 and 13 have a hand run and a witness pass. Rows 1 to 10, 14 and 15 each exit 0 by hand and have no witness: the network-off sandbox is unavailable on this darwin host (#1800). Row 14 is vacuous at this source (merge-base = HEAD, no brief in the diff). No row failed. The witness stamps its runner `+dirty` only because this Evidence edit preceded it; the tree's only change is this Evidence section.

VERIFY: BLOCKED — no row failed. Twelve check:ci rows have no execution witness on this host (#1800), so the run is not a pass. Separately, row 3 does not assert all of its Expect (finding 1), the Go launcher fails the check-pass case that the rows run only against the oracle (finding 2, #2465), a parent-exported CELL_PATH replaces the scrubbed PATH tail (finding 5), and the changelog fragment is still owed (finding 4).

**The board row is not changed by this run and stays `implemented`.**

### Non-implementer verifier re-run — 2026-10-15 assay-verifier-app[bot] @ 44054ca37568 (claude-opus-5-5)

Fifth verify pass, on merged main 44054ca3756857c34eb818601a4ddcb19a7b4da5, in a temporary detached worktree cut at that commit. The verifier did not implement this item. The work was delivered by #1263 (squash 58a019271393, 2026-09-17). Follow-ups moved the oracle (#1739) and made it shellcheck-clean (#1816). Toolchain: GNU bash 5.3.20, shellcheck 0.11.0, go1.27.2 darwin/arm64, git 2.56.0, statusgen v1.0.42.

Expected values, taken from the brief before any test was read: every row exits 0. Row 13 prints 1. Row 11 loads a bare scrubbed cell.env with no exit-3 refusal, and its check exits 1 on MISS rows. The composed launch PATH is exactly the seven named elements. PEMs must be regular non-symlink 0600 files, and the config home must be a real directory at 0700. ASSAY_ALLOWED_REPOS must equal the cell's one slug. A second desk on a live lock exits 4. Smoke passes only on exit 0 with a last line of exactly READY.

What moved since the last run (2026-10-11 @ 251e9473928e): scrubbed-cell.test.sh and house-cell.test.sh are byte-identical. The oracle changed in the house up-window path only: a cell with no deskd opens no placeholder window. No scrubbed function changed. In the Go launcher, check.go, new.go, cell.go, envkeys.go and smoke.go changed. Their scrubbed literals are unchanged (see the risk lines below).

How each row ran: from the worktree root, each row in its own env -i shell with a fresh empty HOME and TMPDIR in a scratch directory outside the worktree. KUBECONFIG=/dev/null. PATH held only the system and Homebrew directories plus a scratch bin holding statusgen. No installed desk verb was on PATH, so the suite could not call the installed deskwt (#2464). Row 11 built offline (GOPROXY=off, GOTOOLCHAIN=local, scratch GOCACHE). No row contacted a model or wrote to the network. After every row the worktree had no modified, untracked or ignored file.

| # | Command | Expect | Observed | Date | Runner |
|---|---------|--------|----------|------|--------|
| 1 | `shellcheck tools/cellctl/testdata/cellctl-shell-oracle.sh` | exit 0 | Verify row 1: exit 0, no output, no findings | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 2 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pass` | exit 0; the provisioned fixture passes every row | Verify row 2: exit 0; 8 ok, 0 FAIL. The rows cover the PEM, exact roster scope, codex login under the cell home, real config-home directory, mode 0700, and the generic codex block. Last line: scrubbed-cell.test.sh: OK | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 3 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case env-scrub` | exit 0; no env canary; allowlisted keys carry cell values; PATH is exactly the 7 elements | Verify row 3: exit 0; 13 ok, 0 FAIL. The GH_TOKEN, SSH_AUTH_SOCK and ANTHROPIC_API_KEY canaries are absent. Last assertion: composed PATH is EXACTLY the 7 named elements, in order, with no canary dir. The case checks clause (ii) for only some keys (finding 1), so it was discharged directly below | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 4 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case plan-grammar` | exit 0; dry-run line first, sorted env keys, then argv, cwd, lock; key set equals the allowlist | Verify row 4: exit 0; 6 ok, 0 FAIL. The plan env key set equals SCRUBBED_ENV_KEYS minus the inactive harness var | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 5 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-ready` | exit 0; READY passes; argv and HOME recorded per arm | Verify row 5: exit 0; 8 ok, 0 FAIL. The codex stub was called with exec --ephemeral --sandbox read-only and the claude stub with -p, each under the cell home | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 6 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-not-ready` | exit 0; READY with exit 2 and a well-formed wrong answer both make smoke exit 1 with smoke: not ready: | Verify row 6: exit 0; 4 ok, 0 FAIL | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 7 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case lock` | exit 0; a live pid refuses with exit 4; a dead pid reads stale-lock; down clears it; desk then proceeds | Verify row 7: exit 0; 6 ok, 0 FAIL | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 8 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pem` | exit 0; a symlink PEM and a 0644 PEM are MISS and check exits 1; a 0600 PEM is ok | Verify row 8: exit 0; 5 ok, 0 FAIL | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 9 | `bash tools/cellctl/tests/house-cell.test.sh` | exit 0 | Verify row 9: exit 0; 54 ok, 0 FAIL. Last line: house-cell.test.sh: OK | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 10 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-roster` | exit 0; two entries and an empty value are MISS; the exact slug is ok | Verify row 10: exit 0; 3 ok, 0 FAIL | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 11 | `d=$(mktemp -d); mkdir -p "$d/x"; printf 'CELL_KIND=scrubbed\nCELL_REPO=%s\nCELL_REPO_SLUG=example-org/example-repo\nCELL_HARNESS=codex\n' "$PWD" > "$d/x/cell.env"; b="$(mktemp -d)/cellctl"; (cd tools/desk && go build -o "$b" ./cmd/cellctl); CELLS_ROOT="$d" "$b" check x; test $? -eq 1` | exit 0; a bare scrubbed cell.env loads with no exit-3 refusal and check exits 1 | Verify row 11: exit 0. The Go build succeeded. check printed kind=scrubbed with no unknown-kind refusal. It listed MISS rows for the roster, real config-home directory, config home mode 0700, exact roster scope, harness login under the cell home, and roster parse. It ended with fix the MISS rows first | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 12 | `for k in HOME ZDOTDIR PATH TMPDIR KUBECONFIG ASSAY_CONFIG_HOME GH_CONFIG_DIR GIT_CONFIG_GLOBAL GIT_CONFIG_NOSYSTEM GIT_TERMINAL_PROMPT CODEX_HOME CLAUDE_CONFIG_DIR DESK_LOOP DESK_SESSION DESK_ROOTS; do grep -qF "\| $k \|" docs/cellctl.md \|\| { echo "missing env row: $k"; exit 1; }; done` | exit 0; one docs env-table row per key | Verify row 12, run with the table's escaped pipes unescaped: exit 0, no missing env row line | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 13 | `grep -c '^## Scrubbed cells' docs/cellctl.md` | exit 0; prints 1 | Verify row 13: exit 0; prints 1 | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 14 | `statusgen --consumers --root . --base $(git merge-base origin/main HEAD)` | exit 0 | Verify row 14: exit 0. Output: no brief files in the diff against 44054ca37568, nothing to corroborate. On merged main the merge-base equals HEAD, so this exit 0 corroborates nothing about the original diff | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 15 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-home-mode` | exit 0; a 0755 config home is a MISS naming 0700 and exits 1; 0700 is ok | Verify row 15: exit 0; 3 ok, 0 FAIL | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |

Row 3 clause (ii), checked directly (supporting run for Verify row 3, not a new row). A scratch scrubbed cell was made with the oracle's new verb. DRY_RUN=1 desk then ran for the-desk on the claude arm under env -i, with both the oracle and a fresh offline Go build. Both printed identical plan env lines. ASSAY_CONFIG_HOME was the cell's home/.config/assay. GH_CONFIG_DIR was the cell's home/.config/gh. GIT_CONFIG_GLOBAL was the cell's home/.gitconfig. HOME and ZDOTDIR were the cell home, TMPDIR was the cell tmp, and CLAUDE_CONFIG_DIR was the cell's home/.claude. KUBECONFIG=/dev/null, GIT_CONFIG_NOSYSTEM=1, GIT_TERMINAL_PROMPT=0 and DESK_LOOP=the-desk. DESK_SESSION was the cell, role and UTC stamp. SHELL was the bash running cellctl. TERM and LANG were passed through. CODEX_HOME was absent (inactive harness), and so was DESK_ROOTS (no CELL_ROOTS). PATH was the 7 elements. The behaviour meets clause (ii); only the suite's assertion is narrower.

Mutations. Each mutation went into a scratch copy of the oracle outside the worktree. The suite ran against that copy through its CELLCTL variable, so the worktree was never edited. First, all six cases passed against an unmutated copy. Nine of ten mutations turned their row red:
- Row 3: env -i changed to env at oracle :2152 gives exit 1 with 3 FAIL. Appending the parent PATH to the composed PATH at :2076 gives exit 1 with 1 FAIL.
- Row 3, **survived**: the ASSAY_CONFIG_HOME value at :2047 pointed at an operator path gives exit 0 with 13 ok (finding 1).
- Row 6: dropping the exit-code half of the READY test at :2612 gives exit 1 with 2 FAIL. Dropping the READY half gives exit 1 with 2 FAIL.
- Row 7: the live-pid test at :2114 forced false gives exit 1 with 2 FAIL.
- Row 8: PEM mode 600 changed to 644 at :1715 gives exit 1 with 2 FAIL. The symlink test forced false gives exit 1 with 1 FAIL.
- Row 10: the exact roster comparison at :1722 loosened to a prefix match gives exit 1 with 1 FAIL.
- Row 15: config home mode 700 changed to 755 at :1691 gives exit 1 with 2 FAIL.

Definition of Done supporting runs (not Verify rows):
- harness.test.sh exits 0 (60 ok), container-cell.test.sh exits 0 (9 tests OK) and cockpit.test.sh exits 0 (49 ok).
- A CELL_KIND=local cell.env makes check exit 3 on both the oracle and the Go build, with the message that local is not a known kind.
- The aggregated CHANGELOG.md carries this item's Added entry (CHANGELOG.md:2604). This resolves the changelog part of the earlier finding 4.

Execution witness. `statusgen verifyrun --dry-run` was attempted and wrote nothing.
- With a scratch HOME, its pre-work admission refused (no roster).
- With the operator HOME, admission needs to mint a verifier App token on the forge. That is outside this run's offline envelope, so the step was not taken.
- Even if admitted, its check:ci sandbox is unshare --net, a Linux facility this darwin host lacks.
- The pinned-container mode needs a running container engine. None was running.
- So no witness exists for rows 1 to 10, 14 and 15 from this run. The witness is could-not-check, not a pass.

Findings. None of them is a failed row.
1. **Row 3 asserts less than its Expect** (still open). The env-scrub case checks values only for HOME, TMPDIR, KUBECONFIG, GIT_TERMINAL_PROMPT, CLAUDE_CONFIG_DIR, the suggestion flag, DESK_ROOTS and PATH. The ASSAY_CONFIG_HOME mutation survives. The behaviour is right (direct check above). The test does not pin it.
2. **The Go launcher still fails the check-pass case** (#2465). Supporting run: the full scrubbed suite against a fresh offline Go build, with CELLCTL_DESKWT=0, exits 1 with 76 ok and 2 FAIL, both in check-pass. Rows 2 to 10 and 15 run only the bash oracle.
3. **A parent-exported CELL_PATH replaces the composed PATH's system tail** (still open). The scratch cell had no CELL_PATH in its cell.env. Without the variable, both implementations print the 7-element PATH. With CELL_PATH=/parent-canary-dir exported by the parent shell, both print shim, desk-tools bindir, harness dir and then /parent-canary-dir. The oracle reads it at :2075. The Go launcher seeds its env from the process environment (tools/desk/cmd/cellctl/cell.go:60). Context allows only a cell.env CELL_PATH to override the tail. Row 3 cannot see this because the suite unsets CELL_PATH before its fixture (scrubbed-cell.test.sh:33-34). This widens no credential path, but it is the parent-to-cell leak class this kind exists to close.
4. Frontmatter sources still cite tools/cellctl/cellctl, which is no longer on main (#1968).

RISK-BEARING VALUE. The brief's four risk answers are all no. Enumeration covered the literals named in Context and Task, plus the scrubbed paths of the oracle and the Go launcher at this source. No scrubbed literal changed since 251e9473928e.
- RISK-VALUE: DERIVED — pem-mode = 0o600 @ tools/desk/cmd/cellctl/check.go:470 (oracle :1715) — owner-only read and write is the narrowest mode that still lets the owning user's desk tools read an App private key. Check fails closed on a wider mode or a symlink (row 8 and its two mutations).
- RISK-VALUE: DERIVED — config-home-mode = 0o700 @ tools/desk/cmd/cellctl/check.go:430 (oracle :1691) — owner-only list and traverse on the directory holding the keys is the minimum its owner needs. Any group or other bit exposes key names and mtimes (row 15 and its mutation). new creates the directory 0755 and then sets it to 0700 (tools/desk/cmd/cellctl/new.go:496, :504).
- RISK-VALUE: DERIVED — scrubbedPathTail = "/usr/bin:/bin:/usr/sbin:/sbin" @ tools/desk/cmd/cellctl/envkeys.go:89 (oracle :2074) — the four standard system directories, with no parent PATH inherited (row 3 and its PATH mutation). The parent-override path is finding 3.
- Lower-ranked and unchanged: the 19-key env allowlist (tools/desk/cmd/cellctl/env.go:19-23, oracle :2019). The lock-refusal exit code 4 (tools/desk/cmd/cellctl/lock.go:28, oracle :2116). The unknown-kind exit 3 (tools/desk/cmd/cellctl/cell.go:533, oracle :346). The smoke prompt (tools/desk/cmd/cellctl/smoke.go:47, oracle :2594). These are reversible by an edit and a redeploy.

Verification-Attestation: medici-finance/assay#2990 run=96a691c43b93fd25f4370dd03fafd645c5bb7cd6b70c875ba3fda75b49b13f48 source=44054ca3756857c34eb818601a4ddcb19a7b4da5 brief=docs/streams/desk-containers/brief-09-scrubbed-host-cell.md model=claude-opus-5-5 tier=any

rows_passed=15 rows_total=15 by direct run. No row failed. The execution witness for the check:ci rows is could-not-check on this host, and the verified cell derives only from that witness.

**VERIFY: BLOCKED** — 15/15 rows exit 0 by direct run and 0 fail. The check:ci execution witness could not run here: no unshare on darwin, no running container engine, and admission needs a forge token mint outside the offline envelope. It must be produced on a Linux runner. Findings 1 to 3 are open test or contract gaps, not failed rows.

**The board row is not changed by this run and stays `implemented`.**

### Non-implementer verifier re-run — 2026-10-24 assay-verifier-app[bot] @ 385cb29e5682 (claude-opus-5-5)

Sixth verify pass, on merged main 385cb29e5682dcb9a886b298076f722b4823ec1b, in a clean detached worktree cut at that commit. The verifier did not implement this item. Prior attempts: 2026-09-19/20 FAIL (row 1 shellcheck), 2026-09-23 FAIL (row 1; check:ci rows could-not-check), 2026-10-01, 2026-10-09 and 2026-10-11 BLOCKED (no check:ci witness), and 2026-10-15 BLOCKED at 44054ca37568 (15/15 exit 0 by direct run on darwin, no check:ci witness). This run is the first to produce that witness, and it is the first to run the rows on Linux.

Expected values, taken from the brief before any row ran: every row exits 0, and row 13 prints 1.

How the rows ran. Admission (`deskdispatch --check-verifier`) passed first. The whole table was split into two disjoint selections that together cover all 15 rows:
- Rows 1 to 10 and 15 ran inside one admission bracket. The host opened it with `statusgen verifyrun --open-bracket`. The container then ran `statusgen verifyrun --sandbox=container-netns --rows 1,2,3,4,5,6,7,8,9,10,15` in the pinned verify-runner v1.0.59 image (linux/amd64, `--network none`, read-only root, all capabilities dropped, uid 501). The worktree was bind-mounted read-only at /work with no gitdir. The host closed the bracket with `--close-bracket`, and `--bracket-digest` on the witness file reports `verdict=match`.
- Rows 11 to 14 ran on the host with `statusgen verifyrun --rows 11,12,13,14 --dry-run`. Its output was captured outside the worktree, so the worktree stayed clean through every run and through the bracket close.

The bracket's witness is below, as the tool wrote it, unchanged.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `shellcheck tools/cellctl/testdata/cellctl-shell-oracle.sh` | could-not-run exit=127 sandbox=container-netns — the shell could not execute the command (exit 127) | sha256:ffe102138d8c | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682 (on-behalf-of human:ian) (forge-identity) |
| 2 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pass` | fail exit=1 sandbox=container-netns | sha256:0a1529f2d106 | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682 (on-behalf-of human:ian) (forge-identity) |
| 3 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case env-scrub` | fail exit=3 sandbox=container-netns | sha256:fa8cd772e0d2 | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682 (on-behalf-of human:ian) (forge-identity) |
| 4 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case plan-grammar` | fail exit=1 sandbox=container-netns | sha256:364ee6d8863b | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682 (on-behalf-of human:ian) (forge-identity) |
| 5 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-ready` | pass exit=0 sandbox=container-netns | sha256:ffe0fc02199a | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682 (on-behalf-of human:ian) (forge-identity) |
| 6 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-not-ready` | pass exit=0 sandbox=container-netns | sha256:75434b257259 | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682 (on-behalf-of human:ian) (forge-identity) |
| 7 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case lock` | fail exit=3 sandbox=container-netns | sha256:c5164e6d02c5 | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682 (on-behalf-of human:ian) (forge-identity) |
| 8 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pem` | fail exit=1 sandbox=container-netns | sha256:9e2de1430e83 | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682 (on-behalf-of human:ian) (forge-identity) |
| 9 | `bash tools/cellctl/tests/house-cell.test.sh` | pass exit=0 sandbox=container-netns | sha256:42357ffdc08e | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682 (on-behalf-of human:ian) (forge-identity) |
| 10 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-roster` | pass exit=0 sandbox=container-netns | sha256:98f07031cd37 | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682 (on-behalf-of human:ian) (forge-identity) |
| 15 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-home-mode` | fail exit=1 sandbox=container-netns | sha256:30695d9a04b1 | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682 (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:98685d6717c495aecd71bc3b8cb782aa9cc7dc0ac1332b029f60eb2c3a1c1104
Container-Image: sha256:c2e32c7ff99f67951174e8ff835d928d8999b1bb2ecdc7c63d3775528178640e
Verification-Attestation: medici-finance/assay#4313 run=f66c23f8034e17f522fb96c077f305e7ea7493aa1d97538f9b0a47423433a685 source=385cb29e5682dcb9a886b298076f722b4823ec1b brief=docs/streams/desk-containers/brief-09-scrubbed-host-cell.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=f66c23f8034e17f522fb96c077f305e7ea7493aa1d97538f9b0a47423433a685 source=385cb29e5682dcb9a886b298076f722b4823ec1b tree=sha256:98685d6717c495aecd71bc3b8cb782aa9cc7dc0ac1332b029f60eb2c3a1c1104 witness=sha256:30e873cfdb6d88a38e89d98c9859b77c721d96e79c7a5de69a03fc0adc586d44 opened=2026-10-24T18:18:39Z closed=2026-10-24T18:20:55Z before=receipt after=check-verifier

The host run's own table follows, unchanged. Row 14 needs git history (`git merge-base`). It cannot run in the container, which has no gitdir, and on this darwin host the check:ci sandbox (`unshare --net`) does not exist.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 11 | `d=$(mktemp -d); mkdir -p "$d/x"; printf 'CELL_KIND=scrubbed\nCELL_REPO=%s\nCELL_REPO_SLUG=example-org/example-repo\nCELL_HARNESS=codex\n' "$PWD" > "$d/x/cell.env"; b="$(mktemp -d)/cellctl"; (cd tools/desk && go build -o "$b" ./cmd/cellctl); CELLS_ROOT="$d" "$b" check x; test $? -eq 1` | pass exit=0 | sha256:1a4064018ed5 | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682 (on-behalf-of human:ian) (forge-identity) |
| 12 | `for k in HOME ZDOTDIR PATH TMPDIR KUBECONFIG ASSAY_CONFIG_HOME GH_CONFIG_DIR GIT_CONFIG_GLOBAL GIT_CONFIG_NOSYSTEM GIT_TERMINAL_PROMPT CODEX_HOME CLAUDE_CONFIG_DIR DESK_LOOP DESK_SESSION DESK_ROOTS; do grep -qF "\| $k \|" docs/cellctl.md \|\| { echo "missing env row: $k"; exit 1; }; done` | pass exit=0 | sha256:e3b0c44298fc | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682 (on-behalf-of human:ian) (forge-identity) |
| 13 | `grep -c '^## Scrubbed cells' docs/cellctl.md` | pass exit=0 | sha256:4355a46b19d3 | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682 (on-behalf-of human:ian) (forge-identity) |
| 14 | `statusgen --consumers --root . --base $(git merge-base origin/main HEAD)` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682 (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#4313 run=f66c23f8034e17f522fb96c077f305e7ea7493aa1d97538f9b0a47423433a685 source=385cb29e5682dcb9a886b298076f722b4823ec1b brief=docs/streams/desk-containers/brief-09-scrubbed-host-cell.md model=claude-opus-5-5 tier=strong

What each non-pass means. Diagnostic re-runs were made in the same image against a `git archive` copy of the tree at 385cb29e5682, outside the worktree. They are not credited.
- **Row 4 is a real failure, on every platform.** Its last assertion fails in a clean environment: `plan-grammar: [plan] env KEY set equals SCRUBBED_ENV_KEYS minus the inactive harness var`. The plan prints 18 keys. The expected set has 19, and the missing key is `ASSAY_TELEMETRY`. #3050 (c893a16f2, merged 2026-10-15, after the last pass) added `ASSAY_TELEMETRY` to `SCRUBBED_ENV_KEYS` at tools/cellctl/testdata/cellctl-shell-oracle.sh:2023. But the oracle prints that key only when the launching shell exports it (:1355, :2051), and the case still demands the whole allowlist. In the same image with `ASSAY_TELEMETRY=1` exported, the case passes. On the darwin host with `ASSAY_TELEMETRY` unset, it fails the same way. So the earlier darwin passes depended on the operator's environment.
- **Rows 2, 8 and 15 are real failures on Linux.** These are the custody mode checks. Row 2 has 4 FAIL lines: exits 0, all preconditions met, PEM row ok, config home mode 0700 row ok. Row 8 fails `a regular 0600 PEM is ok`. Row 15 fails `0700 config home is ok`. The cause is `scrubbed_mode_is` (oracle :1678-1682), which runs `stat -f '%Lp' "$p" || stat -c '%a' "$p"`. With GNU coreutils 9.1, `-f` means `--file-system`. stat treats `%Lp` as a missing file, prints the file-system block for `$p`, and exits 1. The fallback then appends `700`. The captured value is 6 lines long and never equals `700` or `600`, so every correctly-moded file is reported MISS. On darwin (BSD stat), the same three cases exit 0. The Go launcher's `modeIs` (tools/desk/cmd/cellctl/check.go:430, :470) uses os.Stat and is not affected.
- **Rows 3 and 7 are an instrument limit, not a deliverable verdict.** Both exit 3 with `cellctl: desk: tmux is required for a scrubbed cell (the private-socket session) and is not on PATH` (oracle :2136). The suite needs a real tmux, and the pinned image has none.
- **Row 1 is an instrument limit.** It is could-not-run, exit 127, because shellcheck is not in the pinned image.
- **Row 14 is an instrument limit.** It is could-not-run, per the host table above.
- Rows 5, 6, 9 and 10 pass in the container. Rows 11, 12 and 13 pass on the host, and row 13 printed `1` (its output digest sha256:4355a46b19d3 is the sha256 of `1` plus a newline).

Findings carried from 2026-10-15 were not re-examined in this run. They are: 1, row 3 asserts less than its Expect; 2, the Go launcher fails check-pass (#2465); 3, a parent-exported CELL_PATH replaces the PATH tail; 4, the sources cite the removed tools/cellctl/cellctl (#1968).

RISK-BEARING VALUE. The brief's four risk answers are all no, and the gate is model. The literals were enumerated again at 385cb29e5682. Their values have not changed; only the oracle line numbers moved.
- RISK-VALUE: DERIVED — pem-mode = 0o600 @ tools/desk/cmd/cellctl/check.go:470 (oracle :1719) — owner-only read and write is the narrowest mode that still lets the owning user's desk tools read an App private key. Note that on Linux the oracle's probe for this value is broken (rows 2 and 8 above).
- RISK-VALUE: DERIVED — config-home-mode = 0o700 @ tools/desk/cmd/cellctl/check.go:430 (oracle :1695) — owner-only list and traverse is the minimum the owner needs on the directory holding the keys. The oracle's probe for it is broken on Linux in the same way (rows 2 and 15).
- RISK-VALUE: DERIVED — scrubbedPathTail = "/usr/bin:/bin:/usr/sbin:/sbin" @ tools/desk/cmd/cellctl/envkeys.go:89 (oracle :2079) — the four standard system directories, with no parent PATH inherited.
- Lower-ranked and unchanged: the env allowlist (tools/desk/cmd/cellctl/env.go:19-23, oracle :2023, now 20 keys including ASSAY_TELEMETRY), the lock-refusal exit code 4 (tools/desk/cmd/cellctl/lock.go:28), and the smoke prompt (tools/desk/cmd/cellctl/smoke.go:47, oracle :2599). These are reversible by an edit and a redeploy.

Accounting: one container attempt was refused before any row ran. That attempt used a `-v` mount, and the tool reported `container admission refused; no Verify rows executed: the mounted root ... digests to sha256:e3b0c442...`. It produced no witness. The run was repeated under the same receipt with `--mount type=bind`, and that repeat produced the witness above. No other run was discarded.

rows_passed=7 rows_total=15. The witnessed results are: rows 5, 6, 9 and 10 pass in the container; rows 11, 12 and 13 pass on the host; rows 2, 4, 8 and 15 fail on deliverable defects; rows 3 and 7 are blocked by the missing tmux; rows 1 and 14 are could-not-run.

**VERIFY: FAIL** — witnessed under container-netns at 385cb29e5682. Row 4 fails on every platform: #3050 put `ASSAY_TELEMETRY` in the allowlist, but the oracle prints the key only when the launching shell exports it. Rows 2, 8 and 15 fail on Linux: the oracle's `stat -f || stat -c` mode probe misreads GNU stat. Rows 1, 3, 7 and 14 are instrument limits (no shellcheck or tmux in the pinned image, and row 14 needs git and unshare).

**The board row is not changed by this run and stays `implemented`.**
### Non-implementer verifier re-run — 2026-10-27 assay-verifier-app[bot] @ b1d3c0a44a01 (claude-opus-5-5)

Seventh verify pass, on merged main b1d3c0a44a01a8fbf65f030c5e08a1e520037e07, in a clean detached worktree cut at that commit. The verifier did not implement this item. The previous pass (2026-10-24, at 385cb29e5682) was **VERIFY: FAIL**. Since then no commit has changed tools/cellctl/ (the shell oracle and both test suites are byte-identical); the commits in between changed only the Go launcher under tools/desk/cmd/cellctl/ and docs/cellctl.md.

Expected values, taken from the brief before any row ran: every row exits 0, and row 13 prints 1. No row carries a risk-bearing, live, mutating or end-to-end tag, and the brief's four risk answers are all no, so no row is risk-bearing and no fail-first base run is owed.

How the rows ran. Admission (`deskdispatch --check-verifier`) passed first. The 15 rows were split into two disjoint selections that together cover all of them:
- Rows 1 to 10, 14 and 15 (every check:ci row) ran inside one admission bracket. The host opened it with `statusgen verifyrun --open-bracket`, with the receipt outside the worktree. The container then ran `statusgen verifyrun --sandbox=container-netns --rows 1,2,3,4,5,6,7,8,9,10,14,15` in the pinned verify-runner v1.0.63 image (digest on the Container-Image line; statusgen v1.0.63, linux/amd64 under emulation, GNU coreutils 9.1). The container had `--network none` (only loopback and a downed tunnel interface present), a read-only root, all capabilities dropped, no-new-privileges, a non-root uid and a tmpfs HOME and /tmp. The worktree and its git directory were bind-mounted read-only with `--mount type=bind,...,readonly`, so row 14 could resolve `git merge-base`, which the previous pass could not. No forge credential was in the container. The host closed the bracket with `--close-bracket`, and `--bracket-digest` on the witness file reports `verdict=match`.
- Rows 11, 12 and 13 ran on the darwin host with `statusgen verifyrun --rows 11,12,13 --dry-run` (go1.27.2, git 2.56.0). The output was captured outside the worktree, so the worktree stayed clean through every run and through the bracket close.

The bracket's witness file follows, as the tool wrote it, unchanged.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `shellcheck tools/cellctl/testdata/cellctl-shell-oracle.sh` | could-not-run exit=127 sandbox=container-netns — the shell could not execute the command (exit 127) | sha256:ffe102138d8c | 2026-10-27 | assay-verifier-app[bot] @ b1d3c0a44a01 (on-behalf-of human:ian) (forge-identity) |
| 2 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pass` | fail exit=1 sandbox=container-netns | sha256:0a1529f2d106 | 2026-10-27 | assay-verifier-app[bot] @ b1d3c0a44a01 (on-behalf-of human:ian) (forge-identity) |
| 3 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case env-scrub` | fail exit=3 sandbox=container-netns | sha256:fa8cd772e0d2 | 2026-10-27 | assay-verifier-app[bot] @ b1d3c0a44a01 (on-behalf-of human:ian) (forge-identity) |
| 4 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case plan-grammar` | fail exit=1 sandbox=container-netns | sha256:364ee6d8863b | 2026-10-27 | assay-verifier-app[bot] @ b1d3c0a44a01 (on-behalf-of human:ian) (forge-identity) |
| 5 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-ready` | pass exit=0 sandbox=container-netns | sha256:ffe0fc02199a | 2026-10-27 | assay-verifier-app[bot] @ b1d3c0a44a01 (on-behalf-of human:ian) (forge-identity) |
| 6 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-not-ready` | pass exit=0 sandbox=container-netns | sha256:75434b257259 | 2026-10-27 | assay-verifier-app[bot] @ b1d3c0a44a01 (on-behalf-of human:ian) (forge-identity) |
| 7 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case lock` | fail exit=3 sandbox=container-netns | sha256:c5164e6d02c5 | 2026-10-27 | assay-verifier-app[bot] @ b1d3c0a44a01 (on-behalf-of human:ian) (forge-identity) |
| 8 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pem` | fail exit=1 sandbox=container-netns | sha256:9e2de1430e83 | 2026-10-27 | assay-verifier-app[bot] @ b1d3c0a44a01 (on-behalf-of human:ian) (forge-identity) |
| 9 | `bash tools/cellctl/tests/house-cell.test.sh` | pass exit=0 sandbox=container-netns | sha256:42357ffdc08e | 2026-10-27 | assay-verifier-app[bot] @ b1d3c0a44a01 (on-behalf-of human:ian) (forge-identity) |
| 10 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-roster` | pass exit=0 sandbox=container-netns | sha256:98f07031cd37 | 2026-10-27 | assay-verifier-app[bot] @ b1d3c0a44a01 (on-behalf-of human:ian) (forge-identity) |
| 14 | `statusgen --consumers --root . --base $(git merge-base origin/main HEAD)` | pass exit=0 sandbox=container-netns | sha256:5b4d96b1bf78 | 2026-10-27 | assay-verifier-app[bot] @ b1d3c0a44a01 (on-behalf-of human:ian) (forge-identity) |
| 15 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-home-mode` | fail exit=1 sandbox=container-netns | sha256:30695d9a04b1 | 2026-10-27 | assay-verifier-app[bot] @ b1d3c0a44a01 (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:5af4c9a39564d9634cb1089d5ad22ee79687d28690cd5905982c88f2b4a0b8ed
Container-Image: sha256:3a3cb3913f1311f1a9bf13ddd53c4f27361566f74ac90c89f78991e5452644b8
Verification-Attestation: medici-finance/assay#4644 run=8e4246134f3b12cfa0d4402ba1732fe5142d1ac6c366797b1b3898145a4b7f38 source=b1d3c0a44a01a8fbf65f030c5e08a1e520037e07 brief=docs/streams/desk-containers/brief-09-scrubbed-host-cell.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=8e4246134f3b12cfa0d4402ba1732fe5142d1ac6c366797b1b3898145a4b7f38 source=b1d3c0a44a01a8fbf65f030c5e08a1e520037e07 tree=sha256:5af4c9a39564d9634cb1089d5ad22ee79687d28690cd5905982c88f2b4a0b8ed witness=sha256:86b6d7624168a5ea99907f1ef1bc4a6abea16c1ba86256b4a3b41578b065cd4d opened=2026-10-27T20:53:35Z closed=2026-10-27T20:55:23Z before=receipt after=check-verifier

The host run's own table follows, unchanged.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 11 | `d=$(mktemp -d); mkdir -p "$d/x"; printf 'CELL_KIND=scrubbed\nCELL_REPO=%s\nCELL_REPO_SLUG=example-org/example-repo\nCELL_HARNESS=codex\n' "$PWD" > "$d/x/cell.env"; b="$(mktemp -d)/cellctl"; (cd tools/desk && go build -o "$b" ./cmd/cellctl); CELLS_ROOT="$d" "$b" check x; test $? -eq 1` | pass exit=0 | sha256:ec59f7a26744 | 2026-10-27 | assay-verifier-app[bot] @ b1d3c0a44a01 (on-behalf-of human:ian) (forge-identity) |
| 12 | `for k in HOME ZDOTDIR PATH TMPDIR KUBECONFIG ASSAY_CONFIG_HOME GH_CONFIG_DIR GIT_CONFIG_GLOBAL GIT_CONFIG_NOSYSTEM GIT_TERMINAL_PROMPT CODEX_HOME CLAUDE_CONFIG_DIR DESK_LOOP DESK_SESSION DESK_ROOTS; do grep -qF "\| $k \|" docs/cellctl.md \|\| { echo "missing env row: $k"; exit 1; }; done` | pass exit=0 | sha256:e3b0c44298fc | 2026-10-27 | assay-verifier-app[bot] @ b1d3c0a44a01 (on-behalf-of human:ian) (forge-identity) |
| 13 | `grep -c '^## Scrubbed cells' docs/cellctl.md` | pass exit=0 | sha256:4355a46b19d3 | 2026-10-27 | assay-verifier-app[bot] @ b1d3c0a44a01 (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#4644 run=8e4246134f3b12cfa0d4402ba1732fe5142d1ac6c366797b1b3898145a4b7f38 source=b1d3c0a44a01a8fbf65f030c5e08a1e520037e07 brief=docs/streams/desk-containers/brief-09-scrubbed-host-cell.md model=claude-opus-5-5 tier=strong

What each non-pass means. Diagnostic re-runs were made in the same image against a `git archive` copy of the tree at b1d3c0a44a01, outside the worktree, and on the darwin host against the same copy. They are not credited. Every failing row's output digest is identical to the 2026-10-24 pass, which matches the unchanged tools/cellctl/ tree.
- **Row 4 is a real failure, on every platform** (#4316, open). The failing assertion is `plan-grammar: [plan] env KEY set equals SCRUBBED_ENV_KEYS minus the inactive harness var`. `ASSAY_TELEMETRY` is in `SCRUBBED_ENV_KEYS` (tools/cellctl/testdata/cellctl-shell-oracle.sh:2023), but the oracle prints that key only when the launching shell exports it (:1355, :2051). In the same image with `ASSAY_TELEMETRY=1` exported the case exits 0. On the darwin host with `ASSAY_TELEMETRY` removed from the environment it fails the same way.
- **Rows 2, 8 and 15 are real failures on Linux** (#4317, open). Row 2 fails four assertions: `exits 0 on a fully-provisioned scrubbed cell`, `reports all preconditions met`, `PEM row ok`, `config home mode 0700 row ok`. Row 8 fails `a regular 0600 PEM is ok`. Row 15 fails `0700 config home is ok`. The cause is unchanged: `scrubbed_mode_is` (oracle :1678-1682) runs `stat -f '%Lp' "$p" || stat -c '%a' "$p"`. Under GNU stat `-f` means `--file-system`, so the captured value is several lines long (5 lines in the diagnostic probe on a 0600 file, last line `600`) and never equals `600` or `700`. On the darwin host (BSD stat) the same three cases exit 0. The Go launcher's `modeIs` (tools/desk/cmd/cellctl/check.go:447, :487) uses os.Stat and is not affected.
- **Rows 3 and 7 are an instrument limit, not a deliverable verdict** (#4318, open). Both exit 3. The suite needs a real tmux, the pinned v1.0.63 image still has none, and the oracle's scrubbed desk arm dies with exit 3 when tmux is not on PATH (:2136). On the darwin host, which has tmux, both cases exit 0.
- **Row 1 is an instrument limit** (#4318). It is could-not-run, exit 127, because shellcheck is not in the pinned image. On the darwin host, shellcheck 0.11.0 on the oracle exits 0.
- Rows 5, 6, 9, 10 and 14 pass in the container. Row 14 ran at merged main, where `git merge-base origin/main HEAD` is HEAD itself, so its diff is empty. Rows 11, 12 and 13 pass on the host, and row 13's output digest sha256:4355a46b19d3 is the sha256 of `1` plus a newline.

Findings carried from earlier passes were not re-examined here: row 3 asserts less than its Expect; the Go launcher fails check-pass (#2465); a parent-exported CELL_PATH replaces the PATH tail; the sources cite the removed tools/cellctl/cellctl (#1968).

RISK-BEARING VALUE. The brief's four risk answers are all no and the gate is model. The literals were enumerated again at b1d3c0a44a01 over the brief's Deliverables and the scrubbed-kind code in the oracle and the Go launcher. Their values are unchanged; some Go line numbers moved.
- RISK-VALUE: DERIVED — pem-mode = 0o600 @ tools/desk/cmd/cellctl/check.go:487 (oracle :1719) — owner-only read and write is the narrowest mode that still lets the owning user's desk tools read an App private key. The oracle's probe for this value is broken on Linux (rows 2 and 8).
- RISK-VALUE: DERIVED — config-home-mode = 0o700 @ tools/desk/cmd/cellctl/check.go:447 (oracle :1695) — owner-only list and traverse is the minimum the owner needs on the directory holding the keys. The oracle's probe for it is broken on Linux in the same way (rows 2 and 15).
- RISK-VALUE: DERIVED — scrubbedPathTail = "/usr/bin:/bin:/usr/sbin:/sbin" @ tools/desk/cmd/cellctl/envkeys.go:89 (oracle :2079) — the four standard system directories, with no parent PATH inherited.
- Lower-ranked and reversible by an edit and a redeploy: the env allowlist (tools/desk/cmd/cellctl/env.go:19-23, oracle :2023, 20 keys including ASSAY_TELEMETRY), the lock-refusal exit code 4 (tools/desk/cmd/cellctl/lock.go:28) and the smoke prompt (tools/desk/cmd/cellctl/smoke.go:58).

Accounting: one container run, one bracket, no discarded attempts. rows_passed=8 rows_total=15. Rows 5, 6, 9, 10 and 14 pass in the container and rows 11, 12 and 13 pass on the host; rows 2, 4, 8 and 15 fail on deliverable defects; rows 3 and 7 fail on the missing tmux and row 1 could not run without shellcheck, both instrument limits of the pinned image.

**VERIFY: FAIL** — witnessed under container-netns at b1d3c0a44a01. Row 4 fails on every platform (#4316). Rows 2, 8 and 15 fail on Linux because the oracle's mode probe misreads GNU stat (#4317). Rows 1, 3 and 7 are instrument limits of the pinned image (#4318). tools/cellctl/ is unchanged since the 2026-10-24 FAIL.

**The board row is not changed by this run and stays `implemented`.**
### Non-implementer verifier re-run — 2026-11-01 assay-verifier-app[bot] @ 65a4deb064cb (claude-opus-5-5)

Fresh verify pass on merged main 65a4deb064cb58ccc387b276e6ddf5dfc9f7aef2, in a clean detached worktree cut at that commit. The verifier did not implement this item and did not reuse any earlier run's results. Admission (`deskdispatch --check-verifier`) passed before any row ran and again at the bracket close. Gate: model; all four risk answers are no.

Expected values, taken from the brief before any row ran: every row exits 0, and row 13 prints 1.

How the rows ran. All 15 rows ran inside one closed admission bracket, under the interim container-lane ruling. The host opened it with `statusgen verifyrun --open-bracket`. The container then ran `statusgen verifyrun --sandbox=container-netns` over the whole table (no `--rows` filter) in the pinned verify-runner v1.0.67 image (linux/amd64 under emulation on the OrbStack engine behind the `default` docker context, `--network none`, read-only root, all capabilities dropped, uid 501, `GOPROXY=off`). The worktree and its git directory were bind-mounted read-only at their host paths, so row 14's `git merge-base` resolved; at this source the merge-base of origin/main and HEAD is HEAD itself. The image carries shellcheck 0.9.0 and tmux 3.3a, so rows 1, 3 and 7 ran this time. The host closed the bracket with `--close-bracket`, and `--bracket-digest` on the witness reports `verdict=match`. The witness follows, as the tool wrote it, unchanged.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `shellcheck tools/cellctl/testdata/cellctl-shell-oracle.sh` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-01 | assay-verifier-app[bot] @ 65a4deb064cb (on-behalf-of human:ian) (forge-identity) |
| 2 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pass` | fail exit=1 sandbox=container-netns | sha256:0a1529f2d106 | 2026-11-01 | assay-verifier-app[bot] @ 65a4deb064cb (on-behalf-of human:ian) (forge-identity) |
| 3 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case env-scrub` | pass exit=0 sandbox=container-netns | sha256:060acf87d1cd | 2026-11-01 | assay-verifier-app[bot] @ 65a4deb064cb (on-behalf-of human:ian) (forge-identity) |
| 4 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case plan-grammar` | fail exit=1 sandbox=container-netns | sha256:364ee6d8863b | 2026-11-01 | assay-verifier-app[bot] @ 65a4deb064cb (on-behalf-of human:ian) (forge-identity) |
| 5 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-ready` | pass exit=0 sandbox=container-netns | sha256:ffe0fc02199a | 2026-11-01 | assay-verifier-app[bot] @ 65a4deb064cb (on-behalf-of human:ian) (forge-identity) |
| 6 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-not-ready` | pass exit=0 sandbox=container-netns | sha256:75434b257259 | 2026-11-01 | assay-verifier-app[bot] @ 65a4deb064cb (on-behalf-of human:ian) (forge-identity) |
| 7 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case lock` | pass exit=0 sandbox=container-netns | sha256:98d859828b9a | 2026-11-01 | assay-verifier-app[bot] @ 65a4deb064cb (on-behalf-of human:ian) (forge-identity) |
| 8 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pem` | fail exit=1 sandbox=container-netns | sha256:9e2de1430e83 | 2026-11-01 | assay-verifier-app[bot] @ 65a4deb064cb (on-behalf-of human:ian) (forge-identity) |
| 9 | `bash tools/cellctl/tests/house-cell.test.sh` | pass exit=0 sandbox=container-netns | sha256:42357ffdc08e | 2026-11-01 | assay-verifier-app[bot] @ 65a4deb064cb (on-behalf-of human:ian) (forge-identity) |
| 10 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-roster` | pass exit=0 sandbox=container-netns | sha256:98f07031cd37 | 2026-11-01 | assay-verifier-app[bot] @ 65a4deb064cb (on-behalf-of human:ian) (forge-identity) |
| 11 | `d=$(mktemp -d); mkdir -p "$d/x"; printf 'CELL_KIND=scrubbed\nCELL_REPO=%s\nCELL_REPO_SLUG=example-org/example-repo\nCELL_HARNESS=codex\n' "$PWD" > "$d/x/cell.env"; b="$(mktemp -d)/cellctl"; (cd tools/desk && go build -o "$b" ./cmd/cellctl); CELLS_ROOT="$d" "$b" check x; test $? -eq 1` | pass exit=0 sandbox=container-netns | sha256:9dc0c0bab477 | 2026-11-01 | assay-verifier-app[bot] @ 65a4deb064cb (on-behalf-of human:ian) (forge-identity) |
| 12 | `for k in HOME ZDOTDIR PATH TMPDIR KUBECONFIG ASSAY_CONFIG_HOME GH_CONFIG_DIR GIT_CONFIG_GLOBAL GIT_CONFIG_NOSYSTEM GIT_TERMINAL_PROMPT CODEX_HOME CLAUDE_CONFIG_DIR DESK_LOOP DESK_SESSION DESK_ROOTS; do grep -qF "\| $k \|" docs/cellctl.md \|\| { echo "missing env row: $k"; exit 1; }; done` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-01 | assay-verifier-app[bot] @ 65a4deb064cb (on-behalf-of human:ian) (forge-identity) |
| 13 | `grep -c '^## Scrubbed cells' docs/cellctl.md` | pass exit=0 sandbox=container-netns | sha256:4355a46b19d3 | 2026-11-01 | assay-verifier-app[bot] @ 65a4deb064cb (on-behalf-of human:ian) (forge-identity) |
| 14 | `statusgen --consumers --root . --base $(git merge-base origin/main HEAD)` | pass exit=0 sandbox=container-netns | sha256:ef7e1c46e701 | 2026-11-01 | assay-verifier-app[bot] @ 65a4deb064cb (on-behalf-of human:ian) (forge-identity) |
| 15 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-home-mode` | fail exit=1 sandbox=container-netns | sha256:30695d9a04b1 | 2026-11-01 | assay-verifier-app[bot] @ 65a4deb064cb (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:367fbaf9533fa9e8a20d8661914b6f5e06bfc1741075c77b1a61ad4b74cd0712
Container-Image: sha256:f073d208c69e1e2f5ce5b680ad536d7a3cef3c80756823b9643cab4f7d1068aa
Verification-Attestation: medici-finance/assay#5207 run=0d089a60c79376fb520cfbb7c95782b28a892e988b313369fec2715f6ce6bb61 source=65a4deb064cb58ccc387b276e6ddf5dfc9f7aef2 brief=docs/streams/desk-containers/brief-09-scrubbed-host-cell.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=0d089a60c79376fb520cfbb7c95782b28a892e988b313369fec2715f6ce6bb61 source=65a4deb064cb58ccc387b276e6ddf5dfc9f7aef2 tree=sha256:367fbaf9533fa9e8a20d8661914b6f5e06bfc1741075c77b1a61ad4b74cd0712 witness=sha256:35563200f308576699a2264db11fe2416f27641811ff20c0d5a5f2e262e065a5 opened=2026-11-01T21:33:00Z closed=2026-11-01T21:36:37Z before=receipt after=check-verifier

What each failing row means. The diagnostics below were run in the same image (and, where stated, on the darwin host) against a `git archive` copy of tools/cellctl at 65a4deb064cb, outside the worktree. They are supplemental host and container observations with no acceptance credit.
- **Rows 2, 8 and 15 fail on Linux: an implementation defect in the shell oracle, still open as #4317.** Failing assertions: row 2 `check-pass: exits 0 on a fully-provisioned scrubbed cell`, `reports all preconditions met`, `PEM row ok`, `config home mode 0700 row ok`; row 8 `check-pem: a regular 0600 PEM is ok`; row 15 `check-home-mode: 0700 config home is ok`. The cause is unchanged at this source: `scrubbed_mode_is` (tools/cellctl/testdata/cellctl-shell-oracle.sh:1678-1682) runs `stat -f '%Lp' "$p" || stat -c '%a' "$p"`. In the image (GNU coreutils 9.1) that capture on a 0700 directory came back 6 lines long with `700` only on the last line, so it never equals `700` or `600`. On the darwin host (BSD stat) the same three cases exit 0 with no FAIL line, which places the fault in the probe, not in the cases or the rows.
- **Row 4 fails on every platform: an implementation defect, still open as #4316.** The failing assertion is `plan-grammar: [plan] env KEY set equals SCRUBBED_ENV_KEYS minus the inactive harness var`. `SCRUBBED_ENV_KEYS` (oracle :2023) lists `ASSAY_TELEMETRY`, but the oracle prints that key only when the launching shell exports it (:1355, :2051). In the image the case exits 1 with the variable unset and exits 0 with `ASSAY_TELEMETRY=0` exported; on the darwin host with the variable removed from the environment it also exits 1.
- Rows 1, 3, 5, 6, 7, 9, 10, 11, 12, 13 and 14 pass. Row 13's output digest sha256:4355a46b19d3 is the sha256 of `1` plus a newline, so it printed `1`.

Blocker classification: implementation, #4317 (with #4316 for row 4). The four failing rows are the brief's own Verify rows run exactly as written, and their Expect cells state the brief's contract (custody modes 0600/0700 checked with either stat spelling; one `[plan] env` line per allowlisted key). The rows are correct; the delivered oracle code does not meet them. Both issues were open when this run started.

RISK-BEARING VALUE. Risk metadata is present and all four answers are no, including irreversible: no. Literals enumerated over the deliverable (the Go launcher under tools/desk/cmd/cellctl and the shell oracle) at 65a4deb064cb:
- pem-mode = 0o600 @ tools/desk/cmd/cellctl/check.go:515 (oracle :1719, `scrubbed_mode_is "$f" 600`)
- config-home-mode = 0o700 @ tools/desk/cmd/cellctl/check.go:475 (oracle :1695, `scrubbed_mode_is "$CELL_CONFIG" 700`)
- run-dir mode = 0o700 @ tools/desk/cmd/cellctl/check.go:557
- scrubbedPathTail = "/usr/bin:/bin:/usr/sbin:/sbin" @ tools/desk/cmd/cellctl/envkeys.go:89 (oracle :2079)
- the scrubbed env allowlist SCRUBBED_ENV_KEYS (20 keys) @ tools/cellctl/testdata/cellctl-shell-oracle.sh:2023
- lock refusal exit code 4 @ tools/desk/cmd/cellctl/lock.go:28
- smoke prompt "Reply with the single word READY and nothing else." @ tools/desk/cmd/cellctl/smoke.go:58

Ranked: the two custody modes first (a widened mode exposes an App private key, and a key once read cannot be un-read even though the mode itself is fixed by an edit), then the PATH tail and the allowlist (a leak of parent authority into the harness, fixed by an edit and a redeploy), then the exit code and the prompt (reversible caller contracts).
- RISK-VALUE: DERIVED — pem-mode = 0o600 @ tools/desk/cmd/cellctl/check.go:515 — owner read and write only is the narrowest mode that still lets the owning user's desk tools read an App private key; any group or other bit lets a second local principal read the key. The oracle's probe for this value is broken on Linux (#4317, rows 2 and 8).
- RISK-VALUE: DERIVED — config-home-mode = 0o700 @ tools/desk/cmd/cellctl/check.go:475 — owner list and traverse only is the least the owner needs on the directory that holds the keys; a group or world bit exposes key names and mtimes, which the brief's facts call out. The oracle's probe for this value is broken on Linux in the same way (#4317, rows 2 and 15).
- RISK-VALUE: DERIVED — scrubbedPathTail = "/usr/bin:/bin:/usr/sbin:/sbin" @ tools/desk/cmd/cellctl/envkeys.go:89 — the four standard system directories and nothing from the parent PATH, which is the brief's stated seven-element contract minus the shim, the desk-tools bindir and the harness dir; row 3 passed here and asserts it.
- The allowlist, exit code 4 and the smoke prompt are lower-ranked and reversible by an edit and a redeploy; no derivation is owed.

Accounting: one container attempt, no discarded runs. rows_passed=11 rows_total=15. Rows 2, 4, 8 and 15 fail on implementation defects (#4317 for 2, 8 and 15; #4316 for 4). No row is unrun.

**VERIFY: FAIL** — 11/15 pass in one container-netns bracket at 65a4deb064cb; rows 2, 8 and 15 fail on Linux on the oracle's GNU-stat mode probe (#4317), and row 4 fails on every platform on the conditional `ASSAY_TELEMETRY` plan key (#4316).

**The board row is not changed by this run and stays `implemented`.**

### Non-implementer verifier re-run — 2026-11-06 assay-verifier-app[bot] @ e9410e9e1354 (claude-opus-5-5)

Fresh verify pass on merged main e9410e9e13540d3f9565de9d986334ea4b644bce, in a clean detached worktree cut at that commit. The verifier did not implement this item and reused no earlier run's results. Admission (`deskdispatch --check-verifier`, record medici-finance/assay#5585) passed before any row ran, at the bracket open and at the bracket close. Gate: model; all four risk answers are no. Since the previous pass (65a4deb064cb) the only change under tools/cellctl/testdata is the up_tmux window naming from desk-containers/18; scrubbed_mode_is and SCRUBBED_ENV_KEYS are byte-identical.

Expected values, taken from the brief before any row ran: every row exits 0, and row 13 prints 1.

How the rows ran. All 15 rows ran in one closed admission bracket, under the interim container-lane ruling. The host opened it with `statusgen verifyrun --open-bracket --history-out`. The container ran `statusgen verifyrun --sandbox=container-netns --fail-first --base 4e213c78271b --history-pack` over the whole table (no `--rows` filter) in the pinned verify-runner v1.0.75 image (sha256:732786a33ebf, native linux/arm64 on OrbStack, `--network none`, read-only root, all capabilities dropped, no-new-privileges, uid 501, `GOPROXY=off`). The worktree and its git common directory were bind-mounted read-only at their host paths, so row 14's `git merge-base` resolved (at this source it is HEAD itself). The fail-first base is 4e213c78271b, the first parent of the squash commit 58a019271393 (#1263) that delivered this item. The host closed the bracket with `--close-bracket`, and `--bracket-digest` reports `verdict=match` with one Tree-Digest, Container-Image and attestation line in the span. The witness follows as the tool wrote it.

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `shellcheck tools/cellctl/testdata/cellctl-shell-oracle.sh` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-06 | assay-verifier-app[bot] @ e9410e9e1354 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=e9410e9e1354 |
| 2 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pass` | fail exit=1 sandbox=container-netns | sha256:0a1529f2d106 | 2026-11-06 | assay-verifier-app[bot] @ e9410e9e1354 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=e9410e9e1354 |
| 3 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case env-scrub` | pass exit=0 sandbox=container-netns | sha256:060acf87d1cd | 2026-11-06 | assay-verifier-app[bot] @ e9410e9e1354 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=e9410e9e1354 |
| 4 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case plan-grammar` | fail exit=1 sandbox=container-netns | sha256:364ee6d8863b | 2026-11-06 | assay-verifier-app[bot] @ e9410e9e1354 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=e9410e9e1354 |
| 5 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-ready` | pass exit=0 sandbox=container-netns | sha256:ffe0fc02199a | 2026-11-06 | assay-verifier-app[bot] @ e9410e9e1354 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=e9410e9e1354 |
| 6 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-not-ready` | pass exit=0 sandbox=container-netns | sha256:75434b257259 | 2026-11-06 | assay-verifier-app[bot] @ e9410e9e1354 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=e9410e9e1354 |
| 7 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case lock` | pass exit=0 sandbox=container-netns | sha256:98d859828b9a | 2026-11-06 | assay-verifier-app[bot] @ e9410e9e1354 (on-behalf-of human:ian) (forge-identity) | base=4e213c78271b unproven · head=e9410e9e1354 |
| 8 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pem` | fail exit=1 sandbox=container-netns | sha256:9e2de1430e83 | 2026-11-06 | assay-verifier-app[bot] @ e9410e9e1354 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=e9410e9e1354 |
| 9 | `bash tools/cellctl/tests/house-cell.test.sh` | pass exit=0 sandbox=container-netns | sha256:42357ffdc08e | 2026-11-06 | assay-verifier-app[bot] @ e9410e9e1354 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=e9410e9e1354 |
| 10 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-roster` | pass exit=0 sandbox=container-netns | sha256:98f07031cd37 | 2026-11-06 | assay-verifier-app[bot] @ e9410e9e1354 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=e9410e9e1354 |
| 11 | `d=$(mktemp -d); mkdir -p "$d/x"; printf 'CELL_KIND=scrubbed\nCELL_REPO=%s\nCELL_REPO_SLUG=example-org/example-repo\nCELL_HARNESS=codex\n' "$PWD" > "$d/x/cell.env"; b="$(mktemp -d)/cellctl"; (cd tools/desk && go build -o "$b" ./cmd/cellctl); CELLS_ROOT="$d" "$b" check x; test $? -eq 1` | pass exit=0 sandbox=container-netns | sha256:0982c320a9da | 2026-11-06 | assay-verifier-app[bot] @ e9410e9e1354 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=e9410e9e1354 |
| 12 | `for k in HOME ZDOTDIR PATH TMPDIR KUBECONFIG ASSAY_CONFIG_HOME GH_CONFIG_DIR GIT_CONFIG_GLOBAL GIT_CONFIG_NOSYSTEM GIT_TERMINAL_PROMPT CODEX_HOME CLAUDE_CONFIG_DIR DESK_LOOP DESK_SESSION DESK_ROOTS; do grep -qF "\| $k \|" docs/cellctl.md \|\| { echo "missing env row: $k"; exit 1; }; done` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-06 | assay-verifier-app[bot] @ e9410e9e1354 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=e9410e9e1354 |
| 13 | `grep -c '^## Scrubbed cells' docs/cellctl.md` | pass exit=0 sandbox=container-netns | sha256:4355a46b19d3 | 2026-11-06 | assay-verifier-app[bot] @ e9410e9e1354 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=e9410e9e1354 |
| 14 | `statusgen --consumers --root . --base $(git merge-base origin/main HEAD)` | pass exit=0 sandbox=container-netns | sha256:bca1117dfc97 | 2026-11-06 | assay-verifier-app[bot] @ e9410e9e1354 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=e9410e9e1354 |
| 15 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-home-mode` | fail exit=1 sandbox=container-netns | sha256:30695d9a04b1 | 2026-11-06 | assay-verifier-app[bot] @ e9410e9e1354 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=e9410e9e1354 |
Tree-Digest: sha256:8b4df5b4377c4fb7d4e183f13b2b7f41cccba1f7bbd7c321a8f88016d20a12c2
Container-Image: sha256:732786a33ebfa6dc1d80d396781df1f31c5331f67a8c0bd97518785f5a72b173
Verification-Attestation: medici-finance/assay#5585 run=19592f2cf25a8c3384c155e8c836514c2fdf1b3b5c05eda33f77c4ebd5fa2d32 source=e9410e9e13540d3f9565de9d986334ea4b644bce brief=docs/streams/desk-containers/brief-09-scrubbed-host-cell.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=19592f2cf25a8c3384c155e8c836514c2fdf1b3b5c05eda33f77c4ebd5fa2d32 source=e9410e9e13540d3f9565de9d986334ea4b644bce tree=sha256:8b4df5b4377c4fb7d4e183f13b2b7f41cccba1f7bbd7c321a8f88016d20a12c2 witness=sha256:2a031f18bfcfb8b645ee5c8707522827f7a40997ba7e0da87d78d45ac9919774 opened=2026-11-06T16:04:35Z closed=2026-11-06T16:08:05Z before=receipt after=check-verifier

What each failing row means. These diagnostics ran on a `git archive` copy of tools/cellctl at e9410e9e1354, outside the worktree, in the same image and on the darwin host. They are supplemental observations with no acceptance credit.
- **Rows 2, 8 and 15 fail on Linux: an implementation defect in the shell oracle, still open as #4317.** Failing assertions: row 2 `check-pass: exits 0 on a fully-provisioned scrubbed cell`, `reports all preconditions met`, `PEM row ok`, `config home mode 0700 row ok`; row 8 `check-pem: a regular 0600 PEM is ok`; row 15 `check-home-mode: 0700 config home is ok`. Cause: `scrubbed_mode_is` (tools/cellctl/testdata/cellctl-shell-oracle.sh:1678-1682) runs `stat -f '%Lp' "$p" || stat -c '%a' "$p"`. Under GNU coreutils 9.1, `stat -f` is filesystem mode: it prints a multi-line filesystem report and exits 0, so the `||` fallback never runs. On a 0700 directory the capture was 6 lines with `700` only on the last, so it never equals `700` or `600`. On the darwin host (BSD stat) the same three cases exit 0.
- **Row 4 fails on every platform: an implementation defect, still open as #4316.** Failing assertion: `plan-grammar: [plan] env KEY set equals SCRUBBED_ENV_KEYS minus the inactive harness var`. `SCRUBBED_ENV_KEYS` (oracle :2023) lists `ASSAY_TELEMETRY`, but the oracle prints that plan line only when the launching shell exports the variable (:1355, :2051). On the darwin host the case fails with the variable unset and exits 0 with `ASSAY_TELEMETRY=0` exported.
- Rows 1, 3, 5, 6, 7, 9, 10, 11, 12, 13 and 14 pass. Row 13's output digest sha256:4355a46b19d3 is the sha256 of `1` plus a newline.

Fail-first. The tool selected row 7 as risk-bearing (its Expect contains the word "live"); no other row matches, and the brief-wide risk answers are all no. At base 4e213c78271b row 7 is `unproven`: the suite tools/cellctl/tests/scrubbed-cell.test.sh does not exist before the delivering commit, so the row exits 127 there and the tool records it as not run rather than red. Every ancestor of the delivery lacks the suite, so no admissible base can show this row red. The row passes at head.

RISK-BEARING VALUE. Risk metadata is present and all four answers are no, including irreversible: no. Literals enumerated over the deliverable (the Go launcher under tools/desk/cmd/cellctl and the shell oracle) at e9410e9e1354:
- pem-mode = 0o600 @ tools/desk/cmd/cellctl/check.go:515 (oracle :1719, `scrubbed_mode_is "$f" 600`)
- config-home-mode = 0o700 @ tools/desk/cmd/cellctl/check.go:475 (oracle :1695, `scrubbed_mode_is "$CELL_CONFIG" 700`)
- run-dir mode = 0o700 @ tools/desk/cmd/cellctl/check.go:557
- scrubbedPathTail = "/usr/bin:/bin:/usr/sbin:/sbin" @ tools/desk/cmd/cellctl/envkeys.go:89 (oracle :2079)
- SCRUBBED_ENV_KEYS (20 keys) @ tools/cellctl/testdata/cellctl-shell-oracle.sh:2023
- lock refusal exit code 4 @ tools/desk/cmd/cellctl/lock.go:28
- smoke prompt "Reply with the single word READY and nothing else." @ tools/desk/cmd/cellctl/smoke.go:58

Ranked: the two custody modes first (a widened mode exposes an App private key, and a key once read cannot be un-read even after the mode is fixed), then the PATH tail and the allowlist (a leak of parent authority into the harness, fixed by an edit and a redeploy), then the exit code and the prompt (reversible caller contracts).
- RISK-VALUE: DERIVED — pem-mode = 0o600 @ tools/desk/cmd/cellctl/check.go:515 — owner read and write is the narrowest mode that still lets the owning user's desk tools read an App private key; any group or other bit lets a second local principal read it. The oracle's probe for this value is broken on Linux (#4317, rows 2 and 8).
- RISK-VALUE: DERIVED — config-home-mode = 0o700 @ tools/desk/cmd/cellctl/check.go:475 — owner list and traverse is the least the owner needs on the directory holding the keys; a group or world bit exposes key names and mtimes, as the brief's facts state. The oracle's probe is broken on Linux the same way (#4317, rows 2 and 15).
- RISK-VALUE: DERIVED — scrubbedPathTail = "/usr/bin:/bin:/usr/sbin:/sbin" @ tools/desk/cmd/cellctl/envkeys.go:89 — the four standard system directories and nothing from the parent PATH, which is the brief's seven-element contract minus the shim, the desk-tools bindir and the harness dir; row 3 passed and asserts it.
- The allowlist, exit code 4 and the smoke prompt rank lower and are reversible by an edit and a redeploy; no derivation is owed.

Accounting: one container attempt, credited, no discarded runs. rows_passed=11 rows_total=15. Rows 2, 4, 8 and 15 fail on implementation defects (#4317 for 2, 8 and 15; #4316 for 4). No row is unrun. The board row is not changed by this run and stays `implemented`.

**VERIFY: FAIL** — 11/15 pass in one container-netns bracket at e9410e9e1354; rows 2, 8 and 15 fail on Linux on the oracle's GNU-stat mode probe (#4317), and row 4 fails on every platform on the conditional `ASSAY_TELEMETRY` plan key (#4316).

### Non-implementer verifier re-run — 2026-11-08 assay-verifier-app[bot] @ d725ec020dd6 (claude-opus-5-5)

This is a fresh verify pass on merged main d725ec020dd66d4ff160ff8c02abbab6bb117631, in a clean detached worktree cut at that commit, under desk tools v1.0.78. The verifier did not implement this item and reused no results from earlier runs. Admission (`deskdispatch --check-verifier`, record medici-finance/assay#5719) passed before any row ran, at each bracket open, and at each bracket close. Gate: model; all four risk answers are no. A change to the item's inputs woke this pass. Since the previous pass (e9410e9e1354), the only change under tools/desk/cmd/cellctl is the Cursor launch prompt (cursor.go and launch.go, commit 77b7fca44). tools/cellctl is byte-identical, so `scrubbed_mode_is` and `SCRUBBED_ENV_KEYS` are unchanged.

Expected values, taken from the brief before any row ran: every row exits 0, and row 13 prints 1.

How the rows ran. All 15 rows ran in one closed admission bracket, under the interim container-lane ruling.
- The host opened the bracket with `statusgen verifyrun --open-bracket --history-out`.
- The container ran `statusgen verifyrun --sandbox=container-netns --fail-first --base 4e213c78271b --history-pack` over the whole table, with no `--rows` filter.
- The image was the pinned verify-runner v1.0.75, passed as its native linux/arm64 manifest sha256:576cb2e49407 (index sha256:732786a33ebf). It ran on OrbStack with `--network none`, a read-only root, all capabilities dropped, no-new-privileges, uid 501 and `GOPROXY=off`.
- The worktree and its git common directory were bind-mounted read-only at their host paths, so row 14's `git merge-base` resolved. At this source it resolves to HEAD itself.
- The fail-first base is 4e213c78271b, the first parent of the squash commit 58a019271393 (#1263) that delivered this item.
- The host closed the bracket with `--close-bracket`. `--bracket-digest` reports `verdict=match`, with one Tree-Digest line, one Container-Image line and one attestation line in the span.

The witness follows as the tool wrote it.

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `shellcheck tools/cellctl/testdata/cellctl-shell-oracle.sh` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-08 | assay-verifier-app[bot] @ d725ec020dd6 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=d725ec020dd6 |
| 2 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pass` | fail exit=1 sandbox=container-netns | sha256:0a1529f2d106 | 2026-11-08 | assay-verifier-app[bot] @ d725ec020dd6 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=d725ec020dd6 |
| 3 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case env-scrub` | pass exit=0 sandbox=container-netns | sha256:060acf87d1cd | 2026-11-08 | assay-verifier-app[bot] @ d725ec020dd6 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=d725ec020dd6 |
| 4 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case plan-grammar` | fail exit=1 sandbox=container-netns | sha256:364ee6d8863b | 2026-11-08 | assay-verifier-app[bot] @ d725ec020dd6 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=d725ec020dd6 |
| 5 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-ready` | pass exit=0 sandbox=container-netns | sha256:ffe0fc02199a | 2026-11-08 | assay-verifier-app[bot] @ d725ec020dd6 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=d725ec020dd6 |
| 6 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-not-ready` | pass exit=0 sandbox=container-netns | sha256:75434b257259 | 2026-11-08 | assay-verifier-app[bot] @ d725ec020dd6 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=d725ec020dd6 |
| 7 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case lock` | pass exit=0 sandbox=container-netns | sha256:98d859828b9a | 2026-11-08 | assay-verifier-app[bot] @ d725ec020dd6 (on-behalf-of human:ian) (forge-identity) | base=4e213c78271b unproven · head=d725ec020dd6 |
| 8 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pem` | fail exit=1 sandbox=container-netns | sha256:9e2de1430e83 | 2026-11-08 | assay-verifier-app[bot] @ d725ec020dd6 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=d725ec020dd6 |
| 9 | `bash tools/cellctl/tests/house-cell.test.sh` | pass exit=0 sandbox=container-netns | sha256:42357ffdc08e | 2026-11-08 | assay-verifier-app[bot] @ d725ec020dd6 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=d725ec020dd6 |
| 10 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-roster` | pass exit=0 sandbox=container-netns | sha256:98f07031cd37 | 2026-11-08 | assay-verifier-app[bot] @ d725ec020dd6 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=d725ec020dd6 |
| 11 | `d=$(mktemp -d); mkdir -p "$d/x"; printf 'CELL_KIND=scrubbed\nCELL_REPO=%s\nCELL_REPO_SLUG=example-org/example-repo\nCELL_HARNESS=codex\n' "$PWD" > "$d/x/cell.env"; b="$(mktemp -d)/cellctl"; (cd tools/desk && go build -o "$b" ./cmd/cellctl); CELLS_ROOT="$d" "$b" check x; test $? -eq 1` | could-not-run exit=1 sandbox=container-netns — image module cache predates go.sum (github.com/go-logr/logr v1.4.4 vs v1.4.3; github.com/mattn/go-isatty v0.0.24 vs v0.0.20; go.yaml.in/yaml/v3 v3.0.5 vs v3.0.4; and 1 more): the row stopped on module resolution before its check ran. Re-run in the verify-runner image of a release whose tools/desk go.mod and go.sum match the verified tree, normally the first release that contains the verified commit | sha256:417b8b234625 | 2026-11-08 | assay-verifier-app[bot] @ d725ec020dd6 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=d725ec020dd6 |
| 12 | `for k in HOME ZDOTDIR PATH TMPDIR KUBECONFIG ASSAY_CONFIG_HOME GH_CONFIG_DIR GIT_CONFIG_GLOBAL GIT_CONFIG_NOSYSTEM GIT_TERMINAL_PROMPT CODEX_HOME CLAUDE_CONFIG_DIR DESK_LOOP DESK_SESSION DESK_ROOTS; do grep -qF "\| $k \|" docs/cellctl.md \|\| { echo "missing env row: $k"; exit 1; }; done` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-08 | assay-verifier-app[bot] @ d725ec020dd6 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=d725ec020dd6 |
| 13 | `grep -c '^## Scrubbed cells' docs/cellctl.md` | pass exit=0 sandbox=container-netns | sha256:4355a46b19d3 | 2026-11-08 | assay-verifier-app[bot] @ d725ec020dd6 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=d725ec020dd6 |
| 14 | `statusgen --consumers --root . --base $(git merge-base origin/main HEAD)` | pass exit=0 sandbox=container-netns | sha256:d81b3da6cc78 | 2026-11-08 | assay-verifier-app[bot] @ d725ec020dd6 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=d725ec020dd6 |
| 15 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-home-mode` | fail exit=1 sandbox=container-netns | sha256:30695d9a04b1 | 2026-11-08 | assay-verifier-app[bot] @ d725ec020dd6 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=d725ec020dd6 |
Tree-Digest: sha256:a47c4a328abb105b6dbe7c122b78f65f9f4f830c2d85185e933fcfeb1628424a
Container-Image: sha256:576cb2e49407447769b79a32af370a23e1c108d62842b8f1772a809d1d3b7617
Verification-Attestation: medici-finance/assay#5719 run=a99af4c9fc48b32a69afdcddf43dd1827c7da59751a9ed1bf7d5928f30333b00 source=d725ec020dd66d4ff160ff8c02abbab6bb117631 brief=docs/streams/desk-containers/brief-09-scrubbed-host-cell.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=a99af4c9fc48b32a69afdcddf43dd1827c7da59751a9ed1bf7d5928f30333b00 source=d725ec020dd66d4ff160ff8c02abbab6bb117631 tree=sha256:a47c4a328abb105b6dbe7c122b78f65f9f4f830c2d85185e933fcfeb1628424a witness=sha256:366b7621ec88473c31d3dda725ae192d9f5ccd667c6d1db1386de53ef14ad0e5 opened=2026-11-08T00:33:53Z closed=2026-11-08T00:38:54Z before=receipt after=check-verifier

What each failing or unrun row means. These diagnostics give no acceptance credit. They ran on a `git archive` copy of tools/cellctl at d725ec020dd6, outside the worktree, both in the same image and on the darwin host. The row 11 probe ran on the darwin host from the worktree, with scratch outside it.
- **Rows 2, 8 and 15 fail on Linux. This is an implementation defect in the shell oracle, which the previous pass cited as #4317.**
  - Failing assertions: row 2 `check-pass: exits 0 on a fully-provisioned scrubbed cell`, `reports all preconditions met`, `PEM row ok` and `config home mode 0700 row ok`; row 8 `check-pem: a regular 0600 PEM is ok`; row 15 `check-home-mode: 0700 config home is ok`.
  - Cause: `scrubbed_mode_is` (tools/cellctl/testdata/cellctl-shell-oracle.sh:1678-1682) runs `stat -f '%Lp' "$p" || stat -c '%a' "$p"`. Under GNU coreutils in the image, `stat -f` means filesystem mode, so it prints a filesystem report for the path instead of the file mode. The captured mode is therefore never exactly `700` or `600`.
  - On the darwin host (BSD stat), the same three cases exit 0.
- **Row 4 fails on every platform. This is an implementation defect, which the previous pass cited as #4316.**
  - Failing assertion: `plan-grammar: [plan] env KEY set equals SCRUBBED_ENV_KEYS minus the inactive harness var`.
  - Cause: `SCRUBBED_ENV_KEYS` (oracle :2023) lists `ASSAY_TELEMETRY`, but the oracle prints that plan line only when the launching shell exports the variable.
  - In the image, the case exits 1 with the variable unset and exits 0 with `ASSAY_TELEMETRY=0` exported. On the darwin host, with the variable removed, it also exits 1.
- **Row 11 did not reach its check. This is a limit of the instrument, not an implementation result.**
  - The module cache in the pinned v1.0.75 image predates tools/desk go.sum at this source. verifyrun names github.com/go-logr/logr v1.4.4 vs v1.4.3, github.com/mattn/go-isatty v0.0.24 vs v0.0.20, go.yaml.in/yaml/v3 v3.0.5 vs v3.0.4, and one more.
  - Under `GOPROXY=off`, `go build` stopped on module resolution, and verifyrun recorded the row as could-not-run.
  - What it needs: a verify-runner image whose module cache matches the verified tree (a release at or after this commit), re-pinned for the container lane.
  - Supplemental host probe, no credit: the same command on the darwin host, with its own module cache, exits 0 with 8 MISS rows and no `is not a known kind` line. That matches the row's Expect.
- Rows 1, 3, 5, 6, 7, 9, 10, 12, 13 and 14 pass. Row 13's output digest, sha256:4355a46b19d3, is the sha256 of `1` followed by a newline.

Fail-first. The tool selected row 7 as risk-bearing, because its Expect contains the word "live". No other row matches, and all four brief-wide risk answers are no. At base 4e213c78271b, row 7 is `unproven`. The suite tools/cellctl/tests/scrubbed-cell.test.sh does not exist before the delivering commit, so the row exits 127 there, and the tool records it as not run rather than red. Every ancestor of the delivery lacks the suite, so no admissible base can show this row red. At head, the row passes.

RISK-BEARING VALUE. Risk metadata is present, and all four answers are no, including irreversible: no. The literals enumerated over the deliverable at d725ec020dd6 (the Go launcher under tools/desk/cmd/cellctl and the shell oracle) are:
- pem-mode = 0o600 @ tools/desk/cmd/cellctl/check.go:515 (oracle :1719, `scrubbed_mode_is "$f" 600`)
- config-home-mode = 0o700 @ tools/desk/cmd/cellctl/check.go:475 (oracle :1695, `scrubbed_mode_is "$CELL_CONFIG" 700`)
- run-dir mode = 0o700 @ tools/desk/cmd/cellctl/check.go:557
- scrubbedPathTail = "/usr/bin:/bin:/usr/sbin:/sbin" @ tools/desk/cmd/cellctl/envkeys.go:89 (oracle :2079)
- SCRUBBED_ENV_KEYS (20 keys) @ tools/cellctl/testdata/cellctl-shell-oracle.sh:2023
- lock refusal exit code 4 @ tools/desk/cmd/cellctl/lock.go:28
- smoke prompt "Reply with the single word READY and nothing else." @ tools/desk/cmd/cellctl/smoke.go:58
- One more literal from the wake change, outside this item's scrubbed-kind contract: the Cursor interactive-desk prompt suffix @ tools/desk/cmd/cellctl/cursor.go:21, a reversible piece of launch text.

Ranking, highest first:
1. The two custody modes. A widened mode exposes an App private key, and a key once read stays read even after the mode is fixed.
2. The PATH tail and the allowlist. A mistake here leaks parent authority into the harness, and an edit plus a redeploy fixes it.
3. The exit code, the smoke prompt and the Cursor prompt text. These are reversible caller contracts.

- RISK-VALUE: DERIVED — pem-mode = 0o600 @ tools/desk/cmd/cellctl/check.go:515 — owner read and write is the narrowest mode that still lets the owning user's desk tools read an App private key; any group or other bit lets a second local principal read it. The oracle's probe for this value is broken on Linux (#4317, rows 2 and 8).
- RISK-VALUE: DERIVED — config-home-mode = 0o700 @ tools/desk/cmd/cellctl/check.go:475 — owner list and traverse is the least the owner needs on the directory that holds the keys; a group or world bit exposes key names and mtimes, as the brief's facts state. The oracle's probe for this value is broken on Linux in the same way (#4317, rows 2 and 15).
- RISK-VALUE: DERIVED — scrubbedPathTail = "/usr/bin:/bin:/usr/sbin:/sbin" @ tools/desk/cmd/cellctl/envkeys.go:89 — the four standard system directories and nothing from the parent PATH. This is the brief's seven-element contract minus the shim, the desk-tools bindir and the harness dir; row 3 passed and asserts it.
- The allowlist, exit code 4, the smoke prompt and the Cursor prompt text rank lower and can be reversed by an edit and a redeploy, so no derivation is owed.

Accounting: this dispatch ran the Verify table twice.
- Before either run, the verifier stopped one container start under the first bracket before any row ran, because its container environment carried a Go module flag that earlier passes did not use. It wrote no witness and ran no rows, so it is not counted as an attempt.
- Attempt 1 ran all 15 rows under the first bracket (closed, `verdict=match`). It mounted the wrong git directory, so row 14's `git merge-base` failed in the container (`gitfile does not point to a valid repository`) and the row read exit 2. Discarded, superseded by attempt 2; its witness is not landed.
- Attempt 2 is the witness above, run under a fresh bracket with the git common directory mounted. Credited.

Result: rows_passed=10, rows_total=15. Rows 2, 4, 8 and 15 fail on implementation defects (#4317 for rows 2, 8 and 15; #4316 for row 4). Row 11 is could-not-run because of the image module cache. This run does not change the board row, which stays `implemented`.

**VERIFY: FAIL** — 10/15 pass in one container-netns bracket at d725ec020dd6; rows 2, 8 and 15 fail on Linux on the oracle's GNU-stat mode probe (#4317), row 4 fails on every platform on the conditional `ASSAY_TELEMETRY` plan key (#4316), and row 11 is could-not-run because the module cache in the pinned v1.0.75 image predates tools/desk go.sum.

### Non-implementer verifier re-run — 2026-11-08 assay-verifier-app[bot] @ 61e68411ff93 (claude-opus-5-5)

This is a fresh verify pass on merged main 61e68411ff93f1aa3f2a955b505f2f77ec046c20, in a clean detached worktree cut at that commit, under desk tools v1.0.78. The verifier did not implement this item and reused no results from earlier runs. Admission (`deskdispatch --check-verifier`, record medici-finance/assay#5763) passed before any row ran, at the bracket open, and at the bracket close. Gate: model; all four risk answers are no. A change to the item's inputs woke this pass. Since the previous pass (d725ec020dd6), no commit has changed tools/cellctl, tools/desk/cmd/cellctl, docs/cellctl.md or tools/desk go.mod and go.sum; the only commit in that range that touches this brief is the previous pass's own Evidence landing.

Expected values, taken from the brief before any row ran: every row exits 0, and row 13 prints 1.

How the rows ran. All 15 rows ran in one closed admission bracket, under the interim container-lane ruling.
- The host opened the bracket with `statusgen verifyrun --open-bracket --history-out`.
- The container ran `statusgen verifyrun --sandbox=container-netns --fail-first --base 4e213c78271b --history-pack` over the whole table, with no `--rows` filter.
- The image was the pinned verify-runner v1.0.75, passed as its native linux/arm64 manifest sha256:576cb2e49407 (index sha256:732786a33ebf). It ran on OrbStack with `--network none`, a read-only root, all capabilities dropped, no-new-privileges, uid 501 and `GOPROXY=off`.
- The worktree and its git common directory were bind-mounted read-only at their host paths, so row 14's `git merge-base` resolved. At this source it resolves to HEAD itself.
- The fail-first base is 4e213c78271b, the first parent of the squash commit 58a019271393 (#1263) that delivered this item.
- The host closed the bracket with `--close-bracket`. `--bracket-digest` reports `verdict=match`, with one Tree-Digest line, one Container-Image line and one attestation line in the span.

The witness follows as the tool wrote it.

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `shellcheck tools/cellctl/testdata/cellctl-shell-oracle.sh` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-08 | assay-verifier-app[bot] @ 61e68411ff93 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=61e68411ff93 |
| 2 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pass` | fail exit=1 sandbox=container-netns | sha256:0a1529f2d106 | 2026-11-08 | assay-verifier-app[bot] @ 61e68411ff93 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=61e68411ff93 |
| 3 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case env-scrub` | pass exit=0 sandbox=container-netns | sha256:060acf87d1cd | 2026-11-08 | assay-verifier-app[bot] @ 61e68411ff93 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=61e68411ff93 |
| 4 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case plan-grammar` | fail exit=1 sandbox=container-netns | sha256:364ee6d8863b | 2026-11-08 | assay-verifier-app[bot] @ 61e68411ff93 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=61e68411ff93 |
| 5 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-ready` | pass exit=0 sandbox=container-netns | sha256:ffe0fc02199a | 2026-11-08 | assay-verifier-app[bot] @ 61e68411ff93 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=61e68411ff93 |
| 6 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-not-ready` | pass exit=0 sandbox=container-netns | sha256:75434b257259 | 2026-11-08 | assay-verifier-app[bot] @ 61e68411ff93 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=61e68411ff93 |
| 7 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case lock` | pass exit=0 sandbox=container-netns | sha256:98d859828b9a | 2026-11-08 | assay-verifier-app[bot] @ 61e68411ff93 (on-behalf-of human:ian) (forge-identity) | base=4e213c78271b unproven · head=61e68411ff93 |
| 8 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pem` | fail exit=1 sandbox=container-netns | sha256:9e2de1430e83 | 2026-11-08 | assay-verifier-app[bot] @ 61e68411ff93 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=61e68411ff93 |
| 9 | `bash tools/cellctl/tests/house-cell.test.sh` | pass exit=0 sandbox=container-netns | sha256:42357ffdc08e | 2026-11-08 | assay-verifier-app[bot] @ 61e68411ff93 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=61e68411ff93 |
| 10 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-roster` | pass exit=0 sandbox=container-netns | sha256:98f07031cd37 | 2026-11-08 | assay-verifier-app[bot] @ 61e68411ff93 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=61e68411ff93 |
| 11 | `d=$(mktemp -d); mkdir -p "$d/x"; printf 'CELL_KIND=scrubbed\nCELL_REPO=%s\nCELL_REPO_SLUG=example-org/example-repo\nCELL_HARNESS=codex\n' "$PWD" > "$d/x/cell.env"; b="$(mktemp -d)/cellctl"; (cd tools/desk && go build -o "$b" ./cmd/cellctl); CELLS_ROOT="$d" "$b" check x; test $? -eq 1` | could-not-run exit=1 sandbox=container-netns — image module cache predates go.sum (github.com/go-logr/logr v1.4.4 vs v1.4.3; github.com/mattn/go-isatty v0.0.24 vs v0.0.20; go.yaml.in/yaml/v3 v3.0.5 vs v3.0.4; and 1 more): the row stopped on module resolution before its check ran. Re-run in the verify-runner image of a release whose tools/desk go.mod and go.sum match the verified tree, normally the first release that contains the verified commit | sha256:7df78fb87152 | 2026-11-08 | assay-verifier-app[bot] @ 61e68411ff93 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=61e68411ff93 |
| 12 | `for k in HOME ZDOTDIR PATH TMPDIR KUBECONFIG ASSAY_CONFIG_HOME GH_CONFIG_DIR GIT_CONFIG_GLOBAL GIT_CONFIG_NOSYSTEM GIT_TERMINAL_PROMPT CODEX_HOME CLAUDE_CONFIG_DIR DESK_LOOP DESK_SESSION DESK_ROOTS; do grep -qF "\| $k \|" docs/cellctl.md \|\| { echo "missing env row: $k"; exit 1; }; done` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-08 | assay-verifier-app[bot] @ 61e68411ff93 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=61e68411ff93 |
| 13 | `grep -c '^## Scrubbed cells' docs/cellctl.md` | pass exit=0 sandbox=container-netns | sha256:4355a46b19d3 | 2026-11-08 | assay-verifier-app[bot] @ 61e68411ff93 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=61e68411ff93 |
| 14 | `statusgen --consumers --root . --base $(git merge-base origin/main HEAD)` | pass exit=0 sandbox=container-netns | sha256:30703b16d802 | 2026-11-08 | assay-verifier-app[bot] @ 61e68411ff93 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=61e68411ff93 |
| 15 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-home-mode` | fail exit=1 sandbox=container-netns | sha256:30695d9a04b1 | 2026-11-08 | assay-verifier-app[bot] @ 61e68411ff93 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=61e68411ff93 |
Tree-Digest: sha256:ffaa7f4a37cf0580d85783bba3c4883b885b88d4157d133c7295d824a09d289a
Container-Image: sha256:576cb2e49407447769b79a32af370a23e1c108d62842b8f1772a809d1d3b7617
Verification-Attestation: medici-finance/assay#5763 run=cfd06cc4d42178e372d551d08151031935258ead86ac855e5a6b28011d304217 source=61e68411ff93f1aa3f2a955b505f2f77ec046c20 brief=docs/streams/desk-containers/brief-09-scrubbed-host-cell.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=cfd06cc4d42178e372d551d08151031935258ead86ac855e5a6b28011d304217 source=61e68411ff93f1aa3f2a955b505f2f77ec046c20 tree=sha256:ffaa7f4a37cf0580d85783bba3c4883b885b88d4157d133c7295d824a09d289a witness=sha256:3a2066f88579fc9e992bb894d5fb36bb1b3244021317566d359eb72e1a128ecb opened=2026-11-08T03:05:30Z closed=2026-11-08T03:08:38Z before=receipt after=check-verifier

What each failing or unrun row means. These diagnostics give no acceptance credit. They ran on a `git archive` copy of tools/cellctl at 61e68411ff93, outside the worktree, both in the same image and on the darwin host. The row 11 probe ran on the darwin host from the worktree, with scratch outside it.
- **Rows 2, 8 and 15 fail on Linux. This is an implementation defect in the shell oracle, cited by earlier passes as #4317.**
  - Failing assertions, reproduced in the image: row 2 `check-pass: exits 0 on a fully-provisioned scrubbed cell`, `reports all preconditions met`, `PEM row ok` and `config home mode 0700 row ok`; row 8 `check-pem: a regular 0600 PEM is ok`; row 15 `check-home-mode: 0700 config home is ok`.
  - Cause: `scrubbed_mode_is` (tools/cellctl/testdata/cellctl-shell-oracle.sh:1678-1682) runs `stat -f '%Lp' "$p" || stat -c '%a' "$p"` inside one command substitution. Under GNU coreutils in the image, `stat -f` means filesystem status and `%Lp` is read as a second file operand: it prints a filesystem report for the path and exits 1, so the `||` arm also runs and its mode is appended after that report. The captured value is never exactly `700` or `600`.
  - On the darwin host (BSD stat), the same three cases exit 0.
- **Row 4 fails on every platform. This is an implementation defect, cited by earlier passes as #4316.**
  - Failing assertion: `plan-grammar: [plan] env KEY set equals SCRUBBED_ENV_KEYS minus the inactive harness var`.
  - Cause: `SCRUBBED_ENV_KEYS` (oracle :2023) lists `ASSAY_TELEMETRY`, but the oracle prints that plan line only when the launching shell exports the variable.
  - In the image, the case exits 1 with the variable unset and exits 0 with `ASSAY_TELEMETRY=0` exported. On the darwin host, with the variable removed from the environment, it also exits 1.
- **Row 11 did not reach its check. This is a limit of the instrument, not an implementation result.**
  - The module cache in the pinned v1.0.75 image predates tools/desk go.sum at this source. verifyrun names github.com/go-logr/logr v1.4.4 vs v1.4.3, github.com/mattn/go-isatty v0.0.24 vs v0.0.20, go.yaml.in/yaml/v3 v3.0.5 vs v3.0.4, and one more.
  - Under `GOPROXY=off`, `go build` stopped on module resolution, and verifyrun recorded the row as could-not-run.
  - What it needs: a verify-runner image whose module cache matches the verified tree (a release at or after this commit), re-pinned for the container lane.
  - Supplemental host probe, no credit: the same command on the darwin host, with its own module cache and `GOPROXY=off`, exits 0 with 8 MISS rows and no `is not a known kind` line. That matches the row's Expect.
- Rows 1, 3, 5, 6, 7, 9, 10, 12, 13 and 14 pass. Row 13's output digest, sha256:4355a46b19d3, is the sha256 of `1` followed by a newline.

Fail-first. The tool selected row 7 as risk-bearing, because its Expect contains the word "live". No other row matches, and all four brief-wide risk answers are no. At base 4e213c78271b, row 7 is `unproven`. The suite tools/cellctl/tests/scrubbed-cell.test.sh does not exist before the delivering commit, so the row exits 127 there, and the tool records it as not run rather than red. Every ancestor of the delivery lacks the suite, so no admissible base can show this row red. At head, the row passes.

RISK-BEARING VALUE. Risk metadata is present, and all four answers are no, including irreversible: no. The literals enumerated over the deliverable at 61e68411ff93 (the Go launcher under tools/desk/cmd/cellctl and the shell oracle) are:
- pem-mode = 0o600 @ tools/desk/cmd/cellctl/check.go:515 (oracle :1719, `scrubbed_mode_is "$f" 600`)
- config-home-mode = 0o700 @ tools/desk/cmd/cellctl/check.go:475 (oracle :1695, `scrubbed_mode_is "$CELL_CONFIG" 700`)
- run-dir mode = 0o700 @ tools/desk/cmd/cellctl/check.go:557
- scrubbedPathTail = "/usr/bin:/bin:/usr/sbin:/sbin" @ tools/desk/cmd/cellctl/envkeys.go:89 (oracle :2079)
- SCRUBBED_ENV_KEYS (20 keys) @ tools/cellctl/testdata/cellctl-shell-oracle.sh:2023
- lock refusal exit code 4 @ tools/desk/cmd/cellctl/lock.go:28
- smoke prompt "Reply with the single word READY and nothing else." @ tools/desk/cmd/cellctl/smoke.go:58

Ranking, highest first:
1. The two custody modes. A widened mode exposes an App private key, and a key once read stays read even after the mode is fixed.
2. The PATH tail and the allowlist. A mistake here leaks parent authority into the harness, and an edit plus a redeploy fixes it.
3. The exit code and the smoke prompt. These are reversible caller contracts.

- RISK-VALUE: DERIVED — pem-mode = 0o600 @ tools/desk/cmd/cellctl/check.go:515 — owner read and write is the narrowest mode that still lets the owning user's desk tools read an App private key; any group or other bit lets a second local principal read it. The oracle's probe for this value is broken on Linux (#4317, rows 2 and 8).
- RISK-VALUE: DERIVED — config-home-mode = 0o700 @ tools/desk/cmd/cellctl/check.go:475 — owner list and traverse is the least the owner needs on the directory that holds the keys; a group or world bit exposes key names and mtimes, as the brief's facts state. The oracle's probe for this value is broken on Linux in the same way (#4317, rows 2 and 15).
- RISK-VALUE: DERIVED — scrubbedPathTail = "/usr/bin:/bin:/usr/sbin:/sbin" @ tools/desk/cmd/cellctl/envkeys.go:89 — the four standard system directories and nothing from the parent PATH. This is the brief's seven-element contract minus the shim, the desk-tools bindir and the harness dir; row 3 passed and asserts it.
- The allowlist, exit code 4 and the smoke prompt rank lower and can be reversed by an edit and a redeploy, so no derivation is owed.

Accounting: this dispatch ran the Verify table once. Attempt 1 ran all 15 rows under one bracket (closed, `verdict=match`) and is the witness above. Credited.

Result: rows_passed=10, rows_total=15. Rows 2, 4, 8 and 15 fail on implementation defects (#4317 for rows 2, 8 and 15; #4316 for row 4). Row 11 is could-not-run because of the image module cache. This run does not change the board row, which stays `implemented`.

**VERIFY: FAIL** — 10/15 pass in one container-netns bracket at 61e68411ff93; rows 2, 8 and 15 fail on Linux on the oracle's GNU-stat mode probe (#4317), row 4 fails on every platform on the conditional `ASSAY_TELEMETRY` plan key (#4316), and row 11 is could-not-run because the module cache in the pinned v1.0.75 image predates tools/desk go.sum.
### Non-implementer verifier re-run — 2026-11-10 assay-verifier-app[bot] @ 612750a12406 (claude-opus-5-5)

This is a fresh verify pass on merged main 612750a12406f19a96a83e6ea7687d794f772f9f, in a clean detached worktree cut at that commit, under desk tools v1.0.81. The verifier did not implement this item and reused no results from earlier runs. Admission (`deskdispatch --check-verifier`, record medici-finance/assay#5964) passed before any row ran, at the bracket open, and at the bracket close. Gate: model; all four risk answers are no. Since the previous pass (61e68411ff93), tools/cellctl/testdata/cellctl-shell-oracle.sh and tools/cellctl/tests/scrubbed-cell.test.sh are byte-identical. tools/desk/cmd/cellctl gained the opt-in MUHAR_LEASE_DIR and MUHAR_TOTAL_SLOTS keys, which are read from cell.env only, never from the parent shell. docs/cellctl.md gained a "Choosing a cell kind" table and further wording. The verify-runner lane now provisions a module cache for every Go module root in the tree.

Expected values, taken from the brief before any row ran: every row exits 0, and row 13 prints 1.

How the rows ran. All 15 rows ran in one closed admission bracket, under the interim container-lane ruling.
- The host opened the bracket with `statusgen verifyrun --open-bracket --history-out --module-cache`. The module cache was a new empty directory outside the worktree, digest sha256:7f8fa9800956.
- The container ran `statusgen verifyrun --sandbox=container-netns --fail-first --base 4e213c78271b --history-pack` over the whole table, with no `--rows` filter.
- The image was the verify-runner v1.0.81 pinned by the release asset verify-runner-image.txt (its sha256 matches checksums.txt). The index is sha256:03a2949dfe48 and it was passed as its native linux/arm64 manifest, sha256:41ac76c853fb.
- It ran on OrbStack with `--network none`, a read-only root, all capabilities dropped, no-new-privileges, uid 501, the module cache mounted read-only at /go/pkg/mod, `GOPROXY=off`, `GOTOOLCHAIN=local` and `GOFLAGS=-mod=readonly`.
- The worktree and its git common directory were bind-mounted read-only at their host paths, so row 14's `git merge-base` resolved.
- The fail-first base is 4e213c78271b, the first parent of the squash commit 58a019271393 (#1263) that delivered this item.
- The host closed the bracket with `--close-bracket`. `--bracket-digest` reports `verdict=match`, with one Tree-Digest line, one Container-Image line and one attestation line in the span.

The witness follows as the tool wrote it.

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `shellcheck tools/cellctl/testdata/cellctl-shell-oracle.sh` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=612750a12406 |
| 2 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pass` | fail exit=1 sandbox=container-netns | sha256:0a1529f2d106 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=612750a12406 |
| 3 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case env-scrub` | pass exit=0 sandbox=container-netns | sha256:060acf87d1cd | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=612750a12406 |
| 4 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case plan-grammar` | fail exit=1 sandbox=container-netns | sha256:364ee6d8863b | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=612750a12406 |
| 5 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-ready` | pass exit=0 sandbox=container-netns | sha256:ffe0fc02199a | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=612750a12406 |
| 6 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-not-ready` | pass exit=0 sandbox=container-netns | sha256:75434b257259 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=612750a12406 |
| 7 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case lock` | pass exit=0 sandbox=container-netns | sha256:98d859828b9a | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=4e213c78271b unproven · head=612750a12406 |
| 8 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pem` | fail exit=1 sandbox=container-netns | sha256:9e2de1430e83 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=612750a12406 |
| 9 | `bash tools/cellctl/tests/house-cell.test.sh` | pass exit=0 sandbox=container-netns | sha256:42357ffdc08e | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=612750a12406 |
| 10 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-roster` | pass exit=0 sandbox=container-netns | sha256:98f07031cd37 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=612750a12406 |
| 11 | `d=$(mktemp -d); mkdir -p "$d/x"; printf 'CELL_KIND=scrubbed\nCELL_REPO=%s\nCELL_REPO_SLUG=example-org/example-repo\nCELL_HARNESS=codex\n' "$PWD" > "$d/x/cell.env"; b="$(mktemp -d)/cellctl"; (cd tools/desk && go build -o "$b" ./cmd/cellctl); CELLS_ROOT="$d" "$b" check x; test $? -eq 1` | pass exit=0 sandbox=container-netns | sha256:e4ce60ab300c | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=612750a12406 |
| 12 | `for k in HOME ZDOTDIR PATH TMPDIR KUBECONFIG ASSAY_CONFIG_HOME GH_CONFIG_DIR GIT_CONFIG_GLOBAL GIT_CONFIG_NOSYSTEM GIT_TERMINAL_PROMPT CODEX_HOME CLAUDE_CONFIG_DIR DESK_LOOP DESK_SESSION DESK_ROOTS; do grep -qF "\| $k \|" docs/cellctl.md \|\| { echo "missing env row: $k"; exit 1; }; done` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=612750a12406 |
| 13 | `grep -c '^## Scrubbed cells' docs/cellctl.md` | pass exit=0 sandbox=container-netns | sha256:4355a46b19d3 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=612750a12406 |
| 14 | `statusgen --consumers --root . --base $(git merge-base origin/main HEAD)` | pass exit=0 sandbox=container-netns | sha256:06359049ad61 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=612750a12406 |
| 15 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-home-mode` | fail exit=1 sandbox=container-netns | sha256:30695d9a04b1 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=612750a12406 |
Tree-Digest: sha256:bbf58e1999a2879bff899fd22c5d41834fbc884451654c5085000f4eedc075b6
Container-Image: sha256:41ac76c853fbb5b5feebd9b1f302de531d879080e9dafe10b086691751de6f74
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#5964 run=fe176c2614586be5c3697d2286ee308de890bdbdd417f584d4e2ea61ab17fd67 source=612750a12406f19a96a83e6ea7687d794f772f9f brief=docs/streams/desk-containers/brief-09-scrubbed-host-cell.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=fe176c2614586be5c3697d2286ee308de890bdbdd417f584d4e2ea61ab17fd67 source=612750a12406f19a96a83e6ea7687d794f772f9f tree=sha256:bbf58e1999a2879bff899fd22c5d41834fbc884451654c5085000f4eedc075b6 witness=sha256:f61c8605dd971189a35d70692b1d2dc5a107dad3c39505a19ae5917ed06a3413 opened=2026-11-10T05:45:05Z closed=2026-11-10T05:49:40Z before=receipt after=check-verifier

What each failing row means. These diagnostics give no acceptance credit. They ran on a `git archive` copy of tools/cellctl and docs/cellctl.md at 612750a12406, outside the worktree, both in the same image and on the darwin host.
- **Rows 2, 8 and 15 fail on Linux. This is an implementation defect in the shell oracle, still open as #4317.**
  - Failing assertions, reproduced in the image: row 2 `check-pass: exits 0 on a fully-provisioned scrubbed cell`, `reports all preconditions met`, `PEM row ok` and `config home mode 0700 row ok`; row 8 `check-pem: a regular 0600 PEM is ok`; row 15 `check-home-mode: 0700 config home is ok`.
  - Cause: `scrubbed_mode_is` (tools/cellctl/testdata/cellctl-shell-oracle.sh:1680) runs `stat -f '%Lp' "$p" || stat -c '%a' "$p"` inside one command substitution. Under GNU coreutils in the image, `stat -f` prints a filesystem report and exits 1, so the `||` arm also runs and its mode is appended. A probe on a 0700 directory in the image captured the filesystem report followed by `700`, never exactly `700`.
  - On the darwin host (BSD stat), the same three cases exit 0.
- **Row 4 fails on every platform. This is an implementation defect, still open as #4316.**
  - Failing assertion: `plan-grammar: [plan] env KEY set equals SCRUBBED_ENV_KEYS minus the inactive harness var`.
  - Cause: `SCRUBBED_ENV_KEYS` (oracle :2023) lists `ASSAY_TELEMETRY`, but the oracle prints that plan line only when the launching shell exports the variable.
  - In the image, the case exits 1 with the variable unset and exits 0 with `ASSAY_TELEMETRY=0` exported. On the darwin host, with the variable removed from the environment, it also exits 1.
- **Row 11 now passes.** The previous pass recorded it as could-not-run because the image's baked module cache predated tools/desk go.sum. This pass supplied a cache downloaded for the tree under verification, and the row ran to its check and exited 0.
- Rows 1, 3, 5, 6, 7, 9, 10, 11, 12, 13 and 14 pass. Row 13's output digest, sha256:4355a46b19d3, is the sha256 of `1` followed by a newline.

Fail-first. The tool selected row 7 as risk-bearing, because its Expect contains the word "live". No other row matches, and all four brief-wide risk answers are no. At base 4e213c78271b, row 7 is `unproven`. The suite tools/cellctl/tests/scrubbed-cell.test.sh does not exist before the delivering commit, so the row cannot run there, and the tool records it as not run rather than red. Every ancestor of the delivery lacks the suite, so no admissible base can show this row red. At head, the row passes.

RISK-BEARING VALUE. Risk metadata is present, and all four answers are no, including irreversible: no. The literals enumerated over the deliverable at 612750a12406 (the Go launcher under tools/desk/cmd/cellctl and the shell oracle) are:
- pem-mode = 0o600 @ tools/desk/cmd/cellctl/check.go:515 (oracle :1719, `scrubbed_mode_is "$f" 600`)
- config-home-mode = 0o700 @ tools/desk/cmd/cellctl/check.go:475 (oracle :1695, `scrubbed_mode_is "$CELL_CONFIG" 700`)
- run-dir mode = 0o700 @ tools/desk/cmd/cellctl/check.go:557
- scrubbedPathTail = "/usr/bin:/bin:/usr/sbin:/sbin" @ tools/desk/cmd/cellctl/envkeys.go:89
- SCRUBBED_ENV_KEYS (20 keys) @ tools/cellctl/testdata/cellctl-shell-oracle.sh:2023
- MUHAR_LEASE_DIR and MUHAR_TOTAL_SLOTS registry keys @ tools/desk/cmd/cellctl/envkeys.go:101-103 (new since the previous pass; read from cell.env at tools/desk/cmd/cellctl/budget.go:11-12, unset by default)
- lock refusal exit code 4 @ tools/desk/cmd/cellctl/lock.go:28
- smoke prompt "Reply with the single word READY and nothing else." @ tools/desk/cmd/cellctl/smoke.go:58

Ranking, highest first:
1. The two custody modes. A widened mode exposes an App private key, and a key once read stays read even after the mode is fixed.
2. The PATH tail, the allowlist and the two MUHAR keys. A mistake here leaks parent authority into the harness, and an edit plus a redeploy fixes it. The MUHAR keys come from the cell's own cell.env, not the parent shell, so they add no parent-derived element.
3. The exit code and the smoke prompt. These are reversible caller contracts.

- RISK-VALUE: DERIVED — pem-mode = 0o600 @ tools/desk/cmd/cellctl/check.go:515 — owner read and write is the narrowest mode that still lets the owning user's desk tools read an App private key; any group or other bit lets a second local principal read it. The oracle's probe for this value is broken on Linux (#4317, rows 2 and 8).
- RISK-VALUE: DERIVED — config-home-mode = 0o700 @ tools/desk/cmd/cellctl/check.go:475 — owner list and traverse is the least the owner needs on the directory that holds the keys; a group or world bit exposes key names and mtimes, as the brief's facts state. The oracle's probe for this value is broken on Linux in the same way (#4317, rows 2 and 15).
- RISK-VALUE: DERIVED — scrubbedPathTail = "/usr/bin:/bin:/usr/sbin:/sbin" @ tools/desk/cmd/cellctl/envkeys.go:89 — the four standard system directories and nothing from the parent PATH. This is the brief's seven-element contract minus the shim, the desk-tools bindir and the harness dir; row 3 passed and asserts it.
- The allowlist, the MUHAR keys, exit code 4 and the smoke prompt rank lower and can be reversed by an edit and a redeploy, so no derivation is owed.

Accounting: this dispatch ran the Verify table once. Attempt 1 ran all 15 rows under one bracket (closed, `verdict=match`) and is the witness above. Credited. No attempt was discarded or uncredited.

Result: rows_passed=11, rows_total=15. Rows 2, 4, 8 and 15 fail on implementation defects (#4317 for rows 2, 8 and 15; #4316 for row 4). This run does not change the board row, which stays `implemented`.

**VERIFY: FAIL** — 11/15 pass in one container-netns bracket at 612750a12406; rows 2, 8 and 15 fail on Linux on the oracle's GNU-stat mode probe (#4317), and row 4 fails on every platform on the conditional `ASSAY_TELEMETRY` plan key (#4316).
### Non-implementer verifier re-run — 2026-11-11 assay-verifier-app[bot] @ cb4946581f6e (claude-opus-5-5)

This is a fresh verify pass on merged main cb4946581f6e4a95d9aa8d896fae3d0741c14e77, in a clean detached worktree cut at that commit, under desk tools v1.0.82. The verifier did not implement this item and reused no results from earlier runs; the earlier same-day pass was invalidated by the desk-tools upgrade (medici-finance/assay#6125). Admission (`deskdispatch --check-verifier`, record medici-finance/assay#6133) passed before any row ran, at the bracket open, and at the bracket close. Gate: model; all four risk answers are no. Since the previous pass (612750a12406), tools/cellctl/tests/scrubbed-cell.test.sh and the Go launcher under tools/desk/cmd/cellctl are byte-identical. tools/cellctl/testdata/cellctl-shell-oracle.sh and docs/cellctl.md changed in #5910 (the wake input): the oracle's Codex multi_agent check now reads `codex features list` instead of `codex config get`, and docs/cellctl.md gained an oracle-contract paragraph and the `desktoken --no-rotate` spelling.

Expected values, taken from the brief before any row ran: every row exits 0, and row 13 prints 1.

How the rows ran. All 15 rows ran in one closed admission bracket, under the interim container-lane ruling.
- The host opened the bracket with `statusgen verifyrun --open-bracket --history-out --module-cache`. The module cache was a new empty directory outside the worktree, digest sha256:7f8fa9800956.
- The container ran `statusgen verifyrun --sandbox=container-netns --fail-first --base 4e213c78271b --history-pack` over the whole table, with no `--rows` filter.
- The image was the verify-runner v1.0.82 pinned by the release asset verify-runner-image.txt (its sha256 matches checksums.txt). The index is sha256:43db6da8cd15 and it was passed as its native linux/arm64 manifest, sha256:7a90fa8c54cc.
- It ran on OrbStack with `--network none`, a read-only root, all capabilities dropped, no-new-privileges, uid 501, the module cache mounted read-only at /go/pkg/mod, `GOPROXY=off`, `GOTOOLCHAIN=local` and `GOFLAGS=-mod=readonly`.
- The worktree and its git common directory were bind-mounted read-only at their host paths, so row 14's `git merge-base` resolved.
- The fail-first base is 4e213c78271b, the first parent of the squash commit 58a019271393 (#1263) that delivered this item.
- The host closed the bracket with `--close-bracket`. `--bracket-digest` reports `verdict=match`, with one Tree-Digest line, one Container-Image line and one attestation line in the span.

The witness follows as the tool wrote it.

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `shellcheck tools/cellctl/testdata/cellctl-shell-oracle.sh` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-11 | assay-verifier-app[bot] @ cb4946581f6e (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=cb4946581f6e |
| 2 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pass` | fail exit=1 sandbox=container-netns | sha256:0a1529f2d106 | 2026-11-11 | assay-verifier-app[bot] @ cb4946581f6e (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=cb4946581f6e |
| 3 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case env-scrub` | pass exit=0 sandbox=container-netns | sha256:060acf87d1cd | 2026-11-11 | assay-verifier-app[bot] @ cb4946581f6e (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=cb4946581f6e |
| 4 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case plan-grammar` | fail exit=1 sandbox=container-netns | sha256:364ee6d8863b | 2026-11-11 | assay-verifier-app[bot] @ cb4946581f6e (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=cb4946581f6e |
| 5 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-ready` | pass exit=0 sandbox=container-netns | sha256:ffe0fc02199a | 2026-11-11 | assay-verifier-app[bot] @ cb4946581f6e (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=cb4946581f6e |
| 6 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-not-ready` | pass exit=0 sandbox=container-netns | sha256:75434b257259 | 2026-11-11 | assay-verifier-app[bot] @ cb4946581f6e (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=cb4946581f6e |
| 7 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case lock` | pass exit=0 sandbox=container-netns | sha256:98d859828b9a | 2026-11-11 | assay-verifier-app[bot] @ cb4946581f6e (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=4e213c78271b unproven · head=cb4946581f6e |
| 8 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pem` | fail exit=1 sandbox=container-netns | sha256:9e2de1430e83 | 2026-11-11 | assay-verifier-app[bot] @ cb4946581f6e (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=cb4946581f6e |
| 9 | `bash tools/cellctl/tests/house-cell.test.sh` | pass exit=0 sandbox=container-netns | sha256:42357ffdc08e | 2026-11-11 | assay-verifier-app[bot] @ cb4946581f6e (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=cb4946581f6e |
| 10 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-roster` | pass exit=0 sandbox=container-netns | sha256:98f07031cd37 | 2026-11-11 | assay-verifier-app[bot] @ cb4946581f6e (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=cb4946581f6e |
| 11 | `d=$(mktemp -d); mkdir -p "$d/x"; printf 'CELL_KIND=scrubbed\nCELL_REPO=%s\nCELL_REPO_SLUG=example-org/example-repo\nCELL_HARNESS=codex\n' "$PWD" > "$d/x/cell.env"; b="$(mktemp -d)/cellctl"; (cd tools/desk && go build -o "$b" ./cmd/cellctl); CELLS_ROOT="$d" "$b" check x; test $? -eq 1` | pass exit=0 sandbox=container-netns | sha256:f4ef21067777 | 2026-11-11 | assay-verifier-app[bot] @ cb4946581f6e (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=cb4946581f6e |
| 12 | `for k in HOME ZDOTDIR PATH TMPDIR KUBECONFIG ASSAY_CONFIG_HOME GH_CONFIG_DIR GIT_CONFIG_GLOBAL GIT_CONFIG_NOSYSTEM GIT_TERMINAL_PROMPT CODEX_HOME CLAUDE_CONFIG_DIR DESK_LOOP DESK_SESSION DESK_ROOTS; do grep -qF "\| $k \|" docs/cellctl.md \|\| { echo "missing env row: $k"; exit 1; }; done` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-11 | assay-verifier-app[bot] @ cb4946581f6e (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=cb4946581f6e |
| 13 | `grep -c '^## Scrubbed cells' docs/cellctl.md` | pass exit=0 sandbox=container-netns | sha256:4355a46b19d3 | 2026-11-11 | assay-verifier-app[bot] @ cb4946581f6e (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=cb4946581f6e |
| 14 | `statusgen --consumers --root . --base $(git merge-base origin/main HEAD)` | pass exit=0 sandbox=container-netns | sha256:4f5b314b85d9 | 2026-11-11 | assay-verifier-app[bot] @ cb4946581f6e (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=cb4946581f6e |
| 15 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-home-mode` | fail exit=1 sandbox=container-netns | sha256:30695d9a04b1 | 2026-11-11 | assay-verifier-app[bot] @ cb4946581f6e (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=cb4946581f6e |
Tree-Digest: sha256:0ab0243b9bdf0f0a7acfd487ced068a6376d92b623b4a055e6eea136c9d1b6c2
Container-Image: sha256:7a90fa8c54ccd6770af558a6843bdf485584558e13221e07f8c62b75053e0046
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6133 run=5562dbdb95c5b513105c8ff0149280bc3554b76f4cfcca07f59f82b4c0385429 source=cb4946581f6e4a95d9aa8d896fae3d0741c14e77 brief=docs/streams/desk-containers/brief-09-scrubbed-host-cell.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=5562dbdb95c5b513105c8ff0149280bc3554b76f4cfcca07f59f82b4c0385429 source=cb4946581f6e4a95d9aa8d896fae3d0741c14e77 tree=sha256:0ab0243b9bdf0f0a7acfd487ced068a6376d92b623b4a055e6eea136c9d1b6c2 witness=sha256:94982dce078aa539db7769840fbdcdc1fcc9676a16c459d67f5db2d10a89072b opened=2026-11-11T15:49:35Z closed=2026-11-11T15:54:41Z before=receipt after=check-verifier

What each failing row means. These diagnostics give no acceptance credit. They ran on a `git archive` copy of tools/cellctl and docs/cellctl.md at cb4946581f6e, outside the worktree, both in the same image and on the darwin host.
- **Row 2 now fails on every platform, with a new cause beside #4317.** In both the image and on the darwin host, `check` on the check-pass fixture prints `MISS  Codex multi_agent effective state is enabled (codex features list)`. Since #5910 (commit ea4f9842d6f2), the oracle's `codex_multi_agent_on` (tools/cellctl/testdata/cellctl-shell-oracle.sh:1979-1987) runs `codex features list`, but the stub `codex` in tools/cellctl/tests/scrubbed-cell.test.sh (lines 103-120) still answers only `config get` for that state and has no `features list` arm. The darwin failing assertions are `check-pass: exits 0 on a fully-provisioned scrubbed cell` and `check-pass: reports all preconditions met`; the previous pass recorded the darwin case as exit 0. This is a test-fixture regression introduced by #5910 and needs its own bug issue.
- **Rows 2, 8 and 15 also fail on Linux on #4317, still open.** The failing assertions in the image are row 2 `PEM row ok` and `config home mode 0700 row ok`, row 8 `check-pem: a regular 0600 PEM is ok`, and row 15 `check-home-mode: 0700 config home is ok`. Cause: `scrubbed_mode_is` (oracle :1710-1714) runs `stat -f '%Lp' "$p" || stat -c '%a' "$p"` inside one command substitution. Under GNU coreutils `stat -f` prints a filesystem report and exits 1, so the `||` arm also runs and its mode is appended. A probe on a 0700 directory in the image captured the filesystem report, never exactly `700`. On the darwin host (BSD stat) the check-pem and check-home-mode cases exit 0.
- **Row 4 fails on every platform on #4316, still open.** Failing assertion: `plan-grammar: [plan] env KEY set equals SCRUBBED_ENV_KEYS minus the inactive harness var`. `SCRUBBED_ENV_KEYS` (oracle :2062) lists `ASSAY_TELEMETRY`, but the oracle prints that plan line only when the launching shell exports the variable. In the image the case exits 1 with the variable unset and exits 0 with `ASSAY_TELEMETRY=0` exported; on the darwin host, with the variable removed from the environment, it also exits 1.
- Rows 1, 3, 5, 6, 7, 9, 10, 11, 12, 13 and 14 pass. Row 13's output digest, sha256:4355a46b19d3, is the sha256 of `1` followed by a newline.

Fail-first. The tool selected row 7 as risk-bearing, because its Expect contains the word "live". No other row matches, and all four brief-wide risk answers are no. At base 4e213c78271b, row 7 is `unproven`: the suite tools/cellctl/tests/scrubbed-cell.test.sh does not exist before the delivering commit, so no admissible base can show the row red, and the tool records it as unproven rather than red. At head, the row passes.

RISK-BEARING VALUE. Risk metadata is present, and all four answers are no, including irreversible: no. The literals enumerated over the deliverable at cb4946581f6e (the Go launcher under tools/desk/cmd/cellctl, unchanged since the previous pass, and the shell oracle) are:
- pem-mode = 0o600 @ tools/desk/cmd/cellctl/check.go:515 (oracle :1751, `scrubbed_mode_is "$f" 600`)
- config-home-mode = 0o700 @ tools/desk/cmd/cellctl/check.go:475 (oracle :1727, `scrubbed_mode_is "$CELL_CONFIG" 700`)
- run-dir mode = 0o700 @ tools/desk/cmd/cellctl/check.go:557
- scrubbedPathTail = "/usr/bin:/bin:/usr/sbin:/sbin" @ tools/desk/cmd/cellctl/envkeys.go:89
- SCRUBBED_ENV_KEYS (20 keys) @ tools/cellctl/testdata/cellctl-shell-oracle.sh:2062
- MUHAR_LEASE_DIR and MUHAR_TOTAL_SLOTS registry keys @ tools/desk/cmd/cellctl/envkeys.go:101-104 (read from cell.env only, unset by default)
- lock refusal exit code 4 @ tools/desk/cmd/cellctl/lock.go:28
- smoke prompt "Reply with the single word READY and nothing else." @ tools/desk/cmd/cellctl/smoke.go:58

Ranking, highest first:
1. The two custody modes. A widened mode exposes an App private key, and a key once read stays read even after the mode is fixed.
2. The PATH tail, the allowlist and the two MUHAR keys. A mistake here leaks parent authority into the harness, and an edit plus a redeploy fixes it.
3. The exit code and the smoke prompt. These are reversible caller contracts.

- RISK-VALUE: DERIVED — pem-mode = 0o600 @ tools/desk/cmd/cellctl/check.go:515 — owner read and write is the narrowest mode that still lets the owning user's desk tools read an App private key; any group or other bit lets a second local principal read it. The oracle's probe for this value is broken on Linux (#4317, rows 2 and 8).
- RISK-VALUE: DERIVED — config-home-mode = 0o700 @ tools/desk/cmd/cellctl/check.go:475 — owner list and traverse is the least the owner needs on the directory that holds the keys; a group or world bit exposes key names and mtimes, as the brief's facts state. The oracle's probe for this value is broken on Linux in the same way (#4317, rows 2 and 15).
- RISK-VALUE: DERIVED — scrubbedPathTail = "/usr/bin:/bin:/usr/sbin:/sbin" @ tools/desk/cmd/cellctl/envkeys.go:89 — the four standard system directories and nothing from the parent PATH. This is the brief's seven-element contract minus the shim, the desk-tools bindir and the harness dir; row 3 passed and asserts it.
- The allowlist, the MUHAR keys, exit code 4 and the smoke prompt rank lower and can be reversed by an edit and a redeploy, so no derivation is owed.

Accounting: this dispatch ran the Verify table once. Attempt 1 ran all 15 rows under one bracket (closed, `verdict=match`) and is the witness above. Credited. No attempt was discarded or uncredited.

Result: rows_passed=11, rows_total=15. Rows 2, 4, 8 and 15 fail on implementation defects: #4317 for rows 2, 8 and 15; #4316 for row 4; and, new in this pass, the scrubbed-cell test's codex stub lacking a `features list` arm after #5910, for row 2 on every platform. This run does not change the board row, which stays `implemented`.

**VERIFY: FAIL** — 11/15 pass in one container-netns bracket at cb4946581f6e; row 2 fails on every platform because the test stub lacks `codex features list` after #5910 (and on Linux on #4317); rows 8 and 15 fail on Linux on the oracle's GNU-stat mode probe (#4317); row 4 fails on every platform on the conditional `ASSAY_TELEMETRY` plan key (#4316).
### Non-implementer verifier re-run — 2026-11-12 assay-verifier-app[bot] @ c77685c72dd8 (claude-opus-5-5)

This is a fresh verify pass on merged main c77685c72dd8664fdb275de1050248d412626898, in a clean detached worktree cut at that commit, under desk tools v1.0.83. The verifier did not implement this item and reused no results from earlier runs. Admission (`deskdispatch --check-verifier`, record medici-finance/assay#6325) passed before any row ran, at the bracket open, and at the bracket close. Gate: model; all four risk answers are no.

Why this re-pass: the inputs changed since the previous pass at cb4946581f6e. tools/cellctl/tests/scrubbed-cell.test.sh gained only the fail-closed scratch-directory guard for #6161 (five lines before its EXIT trap; no case body or stub changed). tools/desk/cmd/cellctl/check.go gained a could-not-check row kind and a shared summary, plus the house-cell labels rows; envkeys.go gained one cell key, CELL_LABELS_TOKEN_FILE. docs/cellctl.md and tools/cellctl/tests/house-cell.test.sh also changed. tools/cellctl/testdata/cellctl-shell-oracle.sh is byte-identical.

Expected values, taken from the brief before any row ran: every row exits 0, and row 13 prints 1.

How the rows ran. All 15 rows ran in one closed admission bracket, under the interim container-lane ruling.
- The host opened the bracket with `statusgen verifyrun --open-bracket --history-out --module-cache`. The module cache was a new empty directory outside the worktree, digest sha256:7f8fa9800956.
- The container ran `statusgen verifyrun --sandbox=container-netns --fail-first --base 4e213c78271b --history-pack` over the whole table, with no `--rows` filter.
- The image was the v1.0.83 verify-runner, pinned by digest sha256:472a3fce50e1 (the Container-Image line below), running linux/arm64.
- It ran on OrbStack with `--network none`, a read-only root, all capabilities dropped, no-new-privileges, uid 501, the module cache mounted read-only at /go/pkg/mod, `GOPROXY=off`, `GOTOOLCHAIN=local` and `GOFLAGS=-mod=readonly`.
- The worktree and its git common directory were bind-mounted read-only at their host paths, so row 14's `git merge-base` resolved.
- The fail-first base is 4e213c78271b, the first parent of the squash commit 58a019271393 (#1263) that delivered this item.
- The host closed the bracket with `--close-bracket`. `--bracket-digest` reports `verdict=match`, with one Tree-Digest line, one Container-Image line and one attestation line in the span.

The witness follows as the tool wrote it.

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `shellcheck tools/cellctl/testdata/cellctl-shell-oracle.sh` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-12 | assay-verifier-app[bot] @ c77685c72dd8 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=c77685c72dd8 |
| 2 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pass` | fail exit=1 sandbox=container-netns | sha256:0a1529f2d106 | 2026-11-12 | assay-verifier-app[bot] @ c77685c72dd8 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=c77685c72dd8 |
| 3 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case env-scrub` | pass exit=0 sandbox=container-netns | sha256:060acf87d1cd | 2026-11-12 | assay-verifier-app[bot] @ c77685c72dd8 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=c77685c72dd8 |
| 4 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case plan-grammar` | fail exit=1 sandbox=container-netns | sha256:364ee6d8863b | 2026-11-12 | assay-verifier-app[bot] @ c77685c72dd8 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=c77685c72dd8 |
| 5 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-ready` | pass exit=0 sandbox=container-netns | sha256:ffe0fc02199a | 2026-11-12 | assay-verifier-app[bot] @ c77685c72dd8 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=c77685c72dd8 |
| 6 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-not-ready` | pass exit=0 sandbox=container-netns | sha256:75434b257259 | 2026-11-12 | assay-verifier-app[bot] @ c77685c72dd8 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=c77685c72dd8 |
| 7 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case lock` | pass exit=0 sandbox=container-netns | sha256:98d859828b9a | 2026-11-12 | assay-verifier-app[bot] @ c77685c72dd8 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=4e213c78271b unproven · head=c77685c72dd8 |
| 8 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pem` | fail exit=1 sandbox=container-netns | sha256:9e2de1430e83 | 2026-11-12 | assay-verifier-app[bot] @ c77685c72dd8 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=c77685c72dd8 |
| 9 | `bash tools/cellctl/tests/house-cell.test.sh` | pass exit=0 sandbox=container-netns | sha256:42357ffdc08e | 2026-11-12 | assay-verifier-app[bot] @ c77685c72dd8 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=c77685c72dd8 |
| 10 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-roster` | pass exit=0 sandbox=container-netns | sha256:98f07031cd37 | 2026-11-12 | assay-verifier-app[bot] @ c77685c72dd8 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=c77685c72dd8 |
| 11 | `d=$(mktemp -d); mkdir -p "$d/x"; printf 'CELL_KIND=scrubbed\nCELL_REPO=%s\nCELL_REPO_SLUG=example-org/example-repo\nCELL_HARNESS=codex\n' "$PWD" > "$d/x/cell.env"; b="$(mktemp -d)/cellctl"; (cd tools/desk && go build -o "$b" ./cmd/cellctl); CELLS_ROOT="$d" "$b" check x; test $? -eq 1` | pass exit=0 sandbox=container-netns | sha256:61a525a6a8a7 | 2026-11-12 | assay-verifier-app[bot] @ c77685c72dd8 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=c77685c72dd8 |
| 12 | `for k in HOME ZDOTDIR PATH TMPDIR KUBECONFIG ASSAY_CONFIG_HOME GH_CONFIG_DIR GIT_CONFIG_GLOBAL GIT_CONFIG_NOSYSTEM GIT_TERMINAL_PROMPT CODEX_HOME CLAUDE_CONFIG_DIR DESK_LOOP DESK_SESSION DESK_ROOTS; do grep -qF "\| $k \|" docs/cellctl.md \|\| { echo "missing env row: $k"; exit 1; }; done` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-12 | assay-verifier-app[bot] @ c77685c72dd8 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=c77685c72dd8 |
| 13 | `grep -c '^## Scrubbed cells' docs/cellctl.md` | pass exit=0 sandbox=container-netns | sha256:4355a46b19d3 | 2026-11-12 | assay-verifier-app[bot] @ c77685c72dd8 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=c77685c72dd8 |
| 14 | `statusgen --consumers --root . --base $(git merge-base origin/main HEAD)` | pass exit=0 sandbox=container-netns | sha256:5eb3e6241be1 | 2026-11-12 | assay-verifier-app[bot] @ c77685c72dd8 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=c77685c72dd8 |
| 15 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-home-mode` | fail exit=1 sandbox=container-netns | sha256:30695d9a04b1 | 2026-11-12 | assay-verifier-app[bot] @ c77685c72dd8 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=c77685c72dd8 |
Tree-Digest: sha256:219c0205b57d7fa363ec802f7693abd783d99eebb7c4c6e52b820b25c961f9ab
Container-Image: sha256:472a3fce50e18c742c36ac54d6898331ea7edad409c2499dc2d8855e8dac71b4
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6325 run=022d47a81ae37514713221f690b70f56a40f53c622ef8b813f6f509591cb4433 source=c77685c72dd8664fdb275de1050248d412626898 brief=docs/streams/desk-containers/brief-09-scrubbed-host-cell.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=022d47a81ae37514713221f690b70f56a40f53c622ef8b813f6f509591cb4433 source=c77685c72dd8664fdb275de1050248d412626898 tree=sha256:219c0205b57d7fa363ec802f7693abd783d99eebb7c4c6e52b820b25c961f9ab witness=sha256:33b685a177ee8e246181a86f43b8b46099cd0fa644cceb9765a5329faf54c128 opened=2026-11-12T23:14:01Z closed=2026-11-12T23:19:08Z before=receipt after=check-verifier

Compared with the previous pass, every row's result is unchanged. The output digests of rows 1 to 10, 12, 13 and 15 are identical. Row 11's digest changed (the Go launcher's `check` output now carries the new summary and labels rows) and row 14's changed with the tree; both rows still pass.

What each failing row means. These diagnostics give no acceptance credit. They ran on a `git archive` copy of tools/cellctl and docs/cellctl.md at c77685c72dd8, outside the worktree, both in the same image and on the darwin host.
- **Row 2 fails on every platform on #6171, still open.** On the darwin host the failing assertions are `check-pass: exits 0 on a fully-provisioned scrubbed cell` and `check-pass: reports all preconditions met`. The oracle's `codex_multi_agent_on` (tools/cellctl/testdata/cellctl-shell-oracle.sh:1979-1987) runs `codex features list`, but the stub `codex` in tools/cellctl/tests/scrubbed-cell.test.sh (from line 108) still answers only `config get` for that state, at line 115. The #6161 change did not touch the stub.
- **Rows 2, 8 and 15 also fail on Linux on #4317, still open.** In the image, row 2 additionally fails `PEM row ok` and `config home mode 0700 row ok`, row 8 fails `check-pem: a regular 0600 PEM is ok`, and row 15 fails `check-home-mode: 0700 config home is ok`. Cause: `scrubbed_mode_is` (oracle :1710-1714) runs `stat -f '%Lp' "$p" || stat -c '%a' "$p"` inside one command substitution. Under GNU coreutils `stat -f` prints a filesystem report, so the captured value is never exactly `700` or `600`. A probe on a 0700 directory in the image captured the filesystem report. On the darwin host (BSD stat) the check-pem and check-home-mode cases exit 0.
- **Row 4 fails on every platform on #4316, still open.** Failing assertion: `plan-grammar: [plan] env KEY set equals SCRUBBED_ENV_KEYS minus the inactive harness var`. `SCRUBBED_ENV_KEYS` (oracle :2062) lists `ASSAY_TELEMETRY`, but the oracle prints that plan line only when the launching shell exports the variable. On the darwin host the case exits 1 with the variable removed from the environment and exits 0 with `ASSAY_TELEMETRY=0` exported; the image shows the same failing assertion with the variable unset.
- Rows 1, 3, 5, 6, 7, 9, 10, 11, 12, 13 and 14 pass. Row 13's output digest, sha256:4355a46b19d3, is the sha256 of `1` followed by a newline.

Fail-first. The tool selected row 7 as risk-bearing, because its Expect contains the word "live". No other row matches, and all four brief-wide risk answers are no. At base 4e213c78271b, row 7 is `unproven`: the suite tools/cellctl/tests/scrubbed-cell.test.sh does not exist before the delivering commit, so no admissible base can show the row red, and the tool records it as unproven rather than red. At head, the row passes.

RISK-BEARING VALUE. Risk metadata is present, and all four answers are no, including irreversible: no. The literals enumerated over the deliverable at c77685c72dd8 (the Go launcher under tools/desk/cmd/cellctl and the shell oracle) are below. Only line numbers in check.go moved since the previous pass; no value changed.
- pem-mode = 0o600 @ tools/desk/cmd/cellctl/check.go:538 (oracle :1751, `scrubbed_mode_is "$f" 600`)
- config-home-mode = 0o700 @ tools/desk/cmd/cellctl/check.go:498 (oracle :1727, `scrubbed_mode_is "$CELL_CONFIG" 700`)
- run-dir mode = 0o700 @ tools/desk/cmd/cellctl/check.go:580
- scrubbedPathTail = "/usr/bin:/bin:/usr/sbin:/sbin" @ tools/desk/cmd/cellctl/envkeys.go:89
- SCRUBBED_ENV_KEYS (20 keys) @ tools/cellctl/testdata/cellctl-shell-oracle.sh:2062
- MUHAR_LEASE_DIR and MUHAR_TOTAL_SLOTS registry keys @ tools/desk/cmd/cellctl/envkeys.go:101-104 (read from cell.env only, unset by default)
- lock refusal exit code 4 @ tools/desk/cmd/cellctl/lock.go:28
- smoke prompt "Reply with the single word READY and nothing else." @ tools/desk/cmd/cellctl/smoke.go:58

Ranking, highest first:
1. The two custody modes. A widened mode exposes an App private key, and a key once read stays read even after the mode is fixed.
2. The PATH tail, the allowlist and the two MUHAR keys. A mistake here leaks parent authority into the harness, and an edit plus a redeploy fixes it.
3. The exit code and the smoke prompt. These are reversible caller contracts.

- RISK-VALUE: DERIVED — pem-mode = 0o600 @ tools/desk/cmd/cellctl/check.go:538 — owner read and write is the narrowest mode that still lets the owning user's desk tools read an App private key; any group or other bit lets a second local principal read it. The oracle's probe for this value is broken on Linux (#4317, rows 2 and 8).
- RISK-VALUE: DERIVED — config-home-mode = 0o700 @ tools/desk/cmd/cellctl/check.go:498 — owner list and traverse is the least the owner needs on the directory that holds the keys; a group or world bit exposes key names and mtimes, as the brief's facts state. The oracle's probe for this value is broken on Linux in the same way (#4317, rows 2 and 15).
- RISK-VALUE: DERIVED — scrubbedPathTail = "/usr/bin:/bin:/usr/sbin:/sbin" @ tools/desk/cmd/cellctl/envkeys.go:89 — the four standard system directories and nothing from the parent PATH. This is the brief's seven-element contract minus the shim, the desk-tools bindir and the harness dir; row 3 passed and asserts it.
- The allowlist, the MUHAR keys, exit code 4 and the smoke prompt rank lower and can be reversed by an edit and a redeploy, so no derivation is owed.

Accounting: this dispatch ran the Verify table once. Attempt 1 ran all 15 rows under one bracket (closed, `verdict=match`) and is the witness above. Credited. No attempt was discarded or uncredited.

Result: rows_passed=11, rows_total=15. Rows 2, 4, 8 and 15 fail on implementation defects already tracked by open issues: #6171 for row 2 on every platform, #4317 for rows 2, 8 and 15 on Linux, and #4316 for row 4. No new defect was found, so no new issue was filed. This run does not change the board row, which stays `implemented`.

**VERIFY: FAIL** — 11/15 pass in one container-netns bracket at c77685c72dd8; row 2 fails on every platform because the test stub lacks `codex features list` (#6171, and on Linux #4317); rows 8 and 15 fail on Linux on the oracle's GNU-stat mode probe (#4317); row 4 fails on every platform on the conditional `ASSAY_TELEMETRY` plan key (#4316).

### Non-implementer verifier re-run — 2026-11-14 assay-verifier-app[bot] @ 876ca4bca37c (claude-opus-5-5)

This is a fresh verify pass on merged main 876ca4bca37c465d80158bc8c11a5f9346736ef0, in a clean detached worktree cut at that commit, under desk tools v1.0.84. The verifier did not implement this item and reused no results from earlier runs. Admission (`deskdispatch --check-verifier`, record medici-finance/assay#6471) passed before any row ran, at the bracket open, and at the bracket close. Gate: model; all four risk answers are no.

Why this re-pass: the claim was re-admitted under desk tools v1.0.84. Since the previous landed pass at c77685c72dd8, tools/cellctl/ (the shell oracle and both test suites), tools/desk/cmd/cellctl/ and docs/cellctl.md are byte-identical; an earlier run of this dispatch under v1.0.83 could not land because the tool changed after admission, and none of its results are used here.

Expected values, taken from the brief before any row ran: every row exits 0, and row 13 prints 1.

How the rows ran. All 15 rows ran in one closed admission bracket, under the interim container-lane ruling.
- The host opened the bracket with `statusgen verifyrun --open-bracket --history-out --module-cache`. The module cache was a new empty directory outside the worktree, digest sha256:7f8fa9800956.
- The container ran `statusgen verifyrun --sandbox=container-netns --fail-first --base 4e213c78271b --history-pack` over the whole table, with no `--rows` filter.
- The image was the v1.0.84 verify-runner (`ghcr.io/medici-finance/verify-runner:v1.0.84`), pinned by digest sha256:a0d6bbd15f1e (the Container-Image line below), running linux/arm64 with statusgen v1.0.84, git 2.56.1 and go 1.27.3.
- It ran on OrbStack with `--network none`, a read-only root, all capabilities dropped, no-new-privileges, uid 501, the module cache mounted read-only at /go/pkg/mod, `GOPROXY=off`, `GOTOOLCHAIN=local` and `GOFLAGS=-mod=readonly`.
- The worktree and its git common directory were bind-mounted read-only at their host paths, so row 14's `git merge-base` resolved.
- The fail-first base is 4e213c78271b, the first parent of the squash commit 58a019271393 (#1263) that delivered this item.
- The host closed the bracket with `--close-bracket` from inside the worktree. `--bracket-digest` reports `verdict=match`, with one Tree-Digest line, one Container-Image line and one attestation line in the span. The worktree was clean after the container step and after the close.

The witness follows as the tool wrote it.

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `shellcheck tools/cellctl/testdata/cellctl-shell-oracle.sh` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-14 | assay-verifier-app[bot] @ 876ca4bca37c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=876ca4bca37c |
| 2 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pass` | fail exit=1 sandbox=container-netns | sha256:0a1529f2d106 | 2026-11-14 | assay-verifier-app[bot] @ 876ca4bca37c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=876ca4bca37c |
| 3 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case env-scrub` | pass exit=0 sandbox=container-netns | sha256:060acf87d1cd | 2026-11-14 | assay-verifier-app[bot] @ 876ca4bca37c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=876ca4bca37c |
| 4 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case plan-grammar` | fail exit=1 sandbox=container-netns | sha256:364ee6d8863b | 2026-11-14 | assay-verifier-app[bot] @ 876ca4bca37c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=876ca4bca37c |
| 5 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-ready` | pass exit=0 sandbox=container-netns | sha256:ffe0fc02199a | 2026-11-14 | assay-verifier-app[bot] @ 876ca4bca37c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=876ca4bca37c |
| 6 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-not-ready` | pass exit=0 sandbox=container-netns | sha256:75434b257259 | 2026-11-14 | assay-verifier-app[bot] @ 876ca4bca37c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=876ca4bca37c |
| 7 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case lock` | pass exit=0 sandbox=container-netns | sha256:98d859828b9a | 2026-11-14 | assay-verifier-app[bot] @ 876ca4bca37c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=4e213c78271b unproven · head=876ca4bca37c |
| 8 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pem` | fail exit=1 sandbox=container-netns | sha256:9e2de1430e83 | 2026-11-14 | assay-verifier-app[bot] @ 876ca4bca37c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=876ca4bca37c |
| 9 | `bash tools/cellctl/tests/house-cell.test.sh` | pass exit=0 sandbox=container-netns | sha256:42357ffdc08e | 2026-11-14 | assay-verifier-app[bot] @ 876ca4bca37c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=876ca4bca37c |
| 10 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-roster` | pass exit=0 sandbox=container-netns | sha256:98f07031cd37 | 2026-11-14 | assay-verifier-app[bot] @ 876ca4bca37c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=876ca4bca37c |
| 11 | `d=$(mktemp -d); mkdir -p "$d/x"; printf 'CELL_KIND=scrubbed\nCELL_REPO=%s\nCELL_REPO_SLUG=example-org/example-repo\nCELL_HARNESS=codex\n' "$PWD" > "$d/x/cell.env"; b="$(mktemp -d)/cellctl"; (cd tools/desk && go build -o "$b" ./cmd/cellctl); CELLS_ROOT="$d" "$b" check x; test $? -eq 1` | pass exit=0 sandbox=container-netns | sha256:2a8f5b590298 | 2026-11-14 | assay-verifier-app[bot] @ 876ca4bca37c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=876ca4bca37c |
| 12 | `for k in HOME ZDOTDIR PATH TMPDIR KUBECONFIG ASSAY_CONFIG_HOME GH_CONFIG_DIR GIT_CONFIG_GLOBAL GIT_CONFIG_NOSYSTEM GIT_TERMINAL_PROMPT CODEX_HOME CLAUDE_CONFIG_DIR DESK_LOOP DESK_SESSION DESK_ROOTS; do grep -qF "\| $k \|" docs/cellctl.md \|\| { echo "missing env row: $k"; exit 1; }; done` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-14 | assay-verifier-app[bot] @ 876ca4bca37c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=876ca4bca37c |
| 13 | `grep -c '^## Scrubbed cells' docs/cellctl.md` | pass exit=0 sandbox=container-netns | sha256:4355a46b19d3 | 2026-11-14 | assay-verifier-app[bot] @ 876ca4bca37c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=876ca4bca37c |
| 14 | `statusgen --consumers --root . --base $(git merge-base origin/main HEAD)` | pass exit=0 sandbox=container-netns | sha256:e98eda1d7858 | 2026-11-14 | assay-verifier-app[bot] @ 876ca4bca37c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=876ca4bca37c |
| 15 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-home-mode` | fail exit=1 sandbox=container-netns | sha256:30695d9a04b1 | 2026-11-14 | assay-verifier-app[bot] @ 876ca4bca37c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=876ca4bca37c |
Tree-Digest: sha256:91378ff254042b32cbaed37048db853565b9dee9fb49afd6a4997d4cbfa7a8b0
Container-Image: sha256:a0d6bbd15f1e1891bca9429673015f8e8ce85fc63cd561fe9cf7303f2ef3f279
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6471 run=d1106395e44a584f70f99cb8bd55a033d4b1e3066d5fb3944e57c3d2516733cd source=876ca4bca37c465d80158bc8c11a5f9346736ef0 brief=docs/streams/desk-containers/brief-09-scrubbed-host-cell.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=d1106395e44a584f70f99cb8bd55a033d4b1e3066d5fb3944e57c3d2516733cd source=876ca4bca37c465d80158bc8c11a5f9346736ef0 tree=sha256:91378ff254042b32cbaed37048db853565b9dee9fb49afd6a4997d4cbfa7a8b0 witness=sha256:90586d4e2264f2fb5e9fd50be28caae352d62aceed07985baefcc305b95c6ed1 opened=2026-11-14T02:38:02Z closed=2026-11-14T02:41:35Z before=receipt after=check-verifier

Compared with the previous landed pass at c77685c72dd8, every row's result is unchanged. The output digests of rows 1 to 10, 12, 13 and 15 are identical. The digests of rows 11 and 14 changed; both rows still pass.

What each failing row means. These diagnostics give no acceptance credit. After the bracket closed, the four failing cases ran again in the same image (digest sha256:a0d6bbd15f1e, `--network none`, the worktree mounted read-only, `ASSAY_TELEMETRY` unset), with output kept outside the worktree.
- **Row 2 fails on every platform on #6171, still open.** Failing assertions in the image: `check-pass: exits 0 on a fully-provisioned scrubbed cell`, `check-pass: reports all preconditions met`, plus the two Linux-only ones below. The oracle's `codex_multi_agent_on` (tools/cellctl/testdata/cellctl-shell-oracle.sh:1979) runs `codex features list`, but the stub `codex` in tools/cellctl/tests/scrubbed-cell.test.sh still answers only `config get` for that state, at line 115.
- **Rows 2, 8 and 15 also fail on Linux on #4317, still open; it reproduces.** Row 2 also fails `check-pass: PEM row ok` and `check-pass: config home mode 0700 row ok`. Row 8 fails `check-pem: a regular 0600 PEM is ok`, while its symlink and 0644 negatives pass. Row 15 fails `check-home-mode: 0700 config home is ok`, while its 0755 negative passes. Cause: `scrubbed_mode_is` (oracle :1710-1714) still runs `stat -f '%Lp' "$p" || stat -c '%a' "$p"` inside one command substitution, so under GNU coreutils the captured value is never exactly `700` or `600`.
- **Row 4 fails on every platform on #4316, still open.** Failing assertion: `plan-grammar: [plan] env KEY set equals SCRUBBED_ENV_KEYS minus the inactive harness var`. `SCRUBBED_ENV_KEYS` (oracle :2062) lists `ASSAY_TELEMETRY`, but the oracle prints that plan line only when the launching shell exports the variable (oracle :1375 and :2090).
- Rows 1, 3, 5, 6, 7, 9, 10, 11, 12, 13 and 14 pass. Row 13's output digest, sha256:4355a46b19d3, is the sha256 of `1` followed by a newline.

Fail-first. The tool selected row 7 as risk-bearing, because its Expect contains the word "live". No other row matches, and all four brief-wide risk answers are no. At base 4e213c78271b, row 7 is `unproven`: the suite tools/cellctl/tests/scrubbed-cell.test.sh does not exist before the delivering commit, so no admissible base can show the row red. At head, the row passes.

RISK-BEARING VALUE. Risk metadata is present, and all four answers are no, including irreversible: no. The literals enumerated over the deliverable at 876ca4bca37c (the Go launcher under tools/desk/cmd/cellctl and the shell oracle) are below; none changed since the previous pass.
- pem-mode = 0o600 @ tools/desk/cmd/cellctl/check.go:538 (oracle :1751, `scrubbed_mode_is "$f" 600`)
- config-home-mode = 0o700 @ tools/desk/cmd/cellctl/check.go:498 (oracle :1727, `scrubbed_mode_is "$CELL_CONFIG" 700`)
- run-dir mode = 0o700 @ tools/desk/cmd/cellctl/check.go:580
- scrubbedPathTail = "/usr/bin:/bin:/usr/sbin:/sbin" @ tools/desk/cmd/cellctl/envkeys.go:89
- SCRUBBED_ENV_KEYS (20 keys) @ tools/cellctl/testdata/cellctl-shell-oracle.sh:2062
- lock refusal exit code 4 @ tools/desk/cmd/cellctl/lock.go:28
- smoke prompt "Reply with the single word READY and nothing else." @ tools/desk/cmd/cellctl/smoke.go:58

Ranking, highest first: (1) the two custody modes, because a widened mode exposes an App private key and a key once read stays read; (2) the PATH tail and the allowlist, because a mistake leaks parent authority into the harness, fixable by an edit and a redeploy; (3) the exit code and the smoke prompt, reversible caller contracts.

- RISK-VALUE: DERIVED — pem-mode = 0o600 @ tools/desk/cmd/cellctl/check.go:538 — owner read and write is the narrowest mode that still lets the owning user's desk tools read an App private key; any group or other bit lets a second local principal read it. The oracle's probe for this value is broken on Linux (#4317, rows 2 and 8).
- RISK-VALUE: DERIVED — config-home-mode = 0o700 @ tools/desk/cmd/cellctl/check.go:498 — owner list and traverse is the least the owner needs on the directory that holds the keys; a group or world bit exposes key names and mtimes, as the brief's facts state. The oracle's probe for this value is broken on Linux in the same way (#4317, rows 2 and 15).
- RISK-VALUE: DERIVED — scrubbedPathTail = "/usr/bin:/bin:/usr/sbin:/sbin" @ tools/desk/cmd/cellctl/envkeys.go:89 — the four standard system directories and nothing from the parent PATH; this is the brief's seven-element contract minus the shim, the desk-tools bindir and the harness dir, and row 3 passed and asserts it.
- The allowlist, exit code 4 and the smoke prompt rank lower and can be reversed by an edit and a redeploy, so no derivation is owed.

Accounting: this dispatch ran the Verify table once. Attempt 1 ran all 15 rows under one bracket (closed, `verdict=match`) and is the witness above. Before landing, `--bracket-digest --credit` run from inside the worktree on the brief's relative path printed `credit=could-not-check` ("cannot place the brief inside its repository", #5182); the same check on the absolute path printed `credit=not-credited` only because the Evidence lines were not yet committed ("an uncommitted line has no author"). Both runs report `verdict=match`. No credit check could be completed before landing, so the attempt is recorded as uncredited (credit-unchecked). No attempt was discarded.

Result: rows_passed=11, rows_total=15. Rows 2, 4, 8 and 15 fail on implementation defects already tracked by open issues: #6171 for row 2 on every platform, #4317 for rows 2, 8 and 15 on Linux, and #4316 for row 4. No new defect was found, so no new issue was filed. This run does not change the board row, which stays `implemented`.

**VERIFY: FAIL** — 11/15 pass in one container-netns bracket at 876ca4bca37c; row 2 fails on every platform because the test stub lacks `codex features list` (#6171, and on Linux #4317); rows 8 and 15 fail on Linux on the oracle's GNU-stat mode probe (#4317); row 4 fails on every platform on the conditional `ASSAY_TELEMETRY` plan key (#4316).

#### Correction — 2026-11-14

The "Why this re-pass" paragraph of the 2026-11-14 pass above says that tools/desk/cmd/cellctl/ is byte-identical since the previous landed pass at c77685c72dd8. That is wrong. `git diff --stat c77685c72dd8664fdb275de1050248d412626898 876ca4bca37c465d80158bc8c11a5f9346736ef0 -- tools/cellctl/ tools/desk/cmd/cellctl/ docs/cellctl.md` prints one changed file, tools/desk/cmd/cellctl/rolecontext_dispatch_test.go, with 11 insertions (a brief-shaped worker-key test fixture for #6173, commits 43a85e7f3 and 81cc9f66b). tools/cellctl/ and docs/cellctl.md are byte-identical, as stated, and so are the non-test Go sources under tools/desk/cmd/cellctl/. The changed file is a `_test.go` file: row 11's `go build ./cmd/cellctl` does not compile it, and no row builds or runs it. No row result and no verdict changes.
### Non-implementer verifier re-run — 2026-11-16 assay-verifier-app[bot] @ 0240956217eb (claude-opus-5-5)

This is a fresh verify pass on merged main 0240956217eb1a624609e37d675d2beaf443dfe9, in a clean detached worktree cut at that commit, under desk tools v1.0.85. The verifier did not implement this item and reused no results from earlier runs. Admission (`deskdispatch --check-verifier`, record medici-finance/assay#6635) passed before any row ran, at the bracket open, and at the bracket close, and again after the close. Gate: model; all four risk answers are no.

Why this re-pass: the previous landed pass at 876ca4bca37c failed rows 2, 4, 8 and 15. Since then the fixes for all three causes have merged (a5651d519, #6184): the oracle's mode probe scrubbed_mode_is now tries GNU `stat -c '%a'` before BSD `stat -f '%Lp'` (a2dfe849d, #4317); the scrubbed suite's stub `codex` answers `features list` (cf007c993, #6171); and the plan-grammar case exports `ASSAY_TELEMETRY=0`, so its KEY-set comparison no longer depends on the launching shell (cf007c993, #4316). tools/desk/cmd/cellctl/ also changed (role secrets, cycle, workspace repository, an intake model pin), so every row was run again.

Expected values, taken from the brief before any row ran: every row exits 0, and row 13 prints 1.

How the rows ran. All 15 rows ran in one closed admission bracket, under the interim container-lane ruling.
- The host opened the bracket with `statusgen verifyrun --open-bracket --history-out --module-cache`. The module cache was a new empty directory outside the worktree, digest sha256:7f8fa9800956.
- The container ran `statusgen verifyrun --sandbox=container-netns --fail-first --base 4e213c78271b --history-pack` over the whole table, with no `--rows` filter.
- The image was the v1.0.85 verify-runner (`ghcr.io/medici-finance/verify-runner:v1.0.85`), pinned by digest sha256:271d9b171d01 (the Container-Image line below), running linux/arm64 with statusgen v1.0.85, git 2.56.1 and go 1.27.4.
- It ran on OrbStack with `--network none`, a read-only root, all capabilities dropped, no-new-privileges, uid 501, the module cache mounted read-only at /go/pkg/mod, `GOPROXY=off`, `GOTOOLCHAIN=local` and `GOFLAGS=-mod=readonly`.
- The worktree and its git common directory were bind-mounted read-only at their host paths, so row 14's `git merge-base` resolved.
- The fail-first base is 4e213c78271b, the first parent of the squash commit 58a019271393 (#1263) that delivered this item.
- The container step exited 2. Every row printed pass; the only other line it printed is the fail-first result for row 7 (`unproven at base 4e213c78271b`), described below.
- The host closed the bracket with `--close-bracket` from inside the worktree. `--bracket-digest` reports `verdict=match`, with one Tree-Digest line, one Container-Image line and one attestation line in the span. The worktree was clean after the container step and after the close.

The witness follows as the tool wrote it.

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `shellcheck tools/cellctl/testdata/cellctl-shell-oracle.sh` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-16 | assay-verifier-app[bot] @ 0240956217eb (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=0240956217eb |
| 2 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pass` | pass exit=0 sandbox=container-netns | sha256:1671b0e17981 | 2026-11-16 | assay-verifier-app[bot] @ 0240956217eb (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=0240956217eb |
| 3 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case env-scrub` | pass exit=0 sandbox=container-netns | sha256:060acf87d1cd | 2026-11-16 | assay-verifier-app[bot] @ 0240956217eb (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=0240956217eb |
| 4 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case plan-grammar` | pass exit=0 sandbox=container-netns | sha256:ea5b02b5a052 | 2026-11-16 | assay-verifier-app[bot] @ 0240956217eb (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=0240956217eb |
| 5 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-ready` | pass exit=0 sandbox=container-netns | sha256:ffe0fc02199a | 2026-11-16 | assay-verifier-app[bot] @ 0240956217eb (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=0240956217eb |
| 6 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-not-ready` | pass exit=0 sandbox=container-netns | sha256:75434b257259 | 2026-11-16 | assay-verifier-app[bot] @ 0240956217eb (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=0240956217eb |
| 7 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case lock` | pass exit=0 sandbox=container-netns | sha256:98d859828b9a | 2026-11-16 | assay-verifier-app[bot] @ 0240956217eb (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=4e213c78271b unproven · head=0240956217eb |
| 8 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pem` | pass exit=0 sandbox=container-netns | sha256:01001ee90144 | 2026-11-16 | assay-verifier-app[bot] @ 0240956217eb (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=0240956217eb |
| 9 | `bash tools/cellctl/tests/house-cell.test.sh` | pass exit=0 sandbox=container-netns | sha256:42357ffdc08e | 2026-11-16 | assay-verifier-app[bot] @ 0240956217eb (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=0240956217eb |
| 10 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-roster` | pass exit=0 sandbox=container-netns | sha256:98f07031cd37 | 2026-11-16 | assay-verifier-app[bot] @ 0240956217eb (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=0240956217eb |
| 11 | `d=$(mktemp -d); mkdir -p "$d/x"; printf 'CELL_KIND=scrubbed\nCELL_REPO=%s\nCELL_REPO_SLUG=example-org/example-repo\nCELL_HARNESS=codex\n' "$PWD" > "$d/x/cell.env"; b="$(mktemp -d)/cellctl"; (cd tools/desk && go build -o "$b" ./cmd/cellctl); CELLS_ROOT="$d" "$b" check x; test $? -eq 1` | pass exit=0 sandbox=container-netns | sha256:04dc4d167c1b | 2026-11-16 | assay-verifier-app[bot] @ 0240956217eb (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=0240956217eb |
| 12 | `for k in HOME ZDOTDIR PATH TMPDIR KUBECONFIG ASSAY_CONFIG_HOME GH_CONFIG_DIR GIT_CONFIG_GLOBAL GIT_CONFIG_NOSYSTEM GIT_TERMINAL_PROMPT CODEX_HOME CLAUDE_CONFIG_DIR DESK_LOOP DESK_SESSION DESK_ROOTS; do grep -qF "\| $k \|" docs/cellctl.md \|\| { echo "missing env row: $k"; exit 1; }; done` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-16 | assay-verifier-app[bot] @ 0240956217eb (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=0240956217eb |
| 13 | `grep -c '^## Scrubbed cells' docs/cellctl.md` | pass exit=0 sandbox=container-netns | sha256:4355a46b19d3 | 2026-11-16 | assay-verifier-app[bot] @ 0240956217eb (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=0240956217eb |
| 14 | `statusgen --consumers --root . --base $(git merge-base origin/main HEAD)` | pass exit=0 sandbox=container-netns | sha256:cef1f7290c88 | 2026-11-16 | assay-verifier-app[bot] @ 0240956217eb (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=0240956217eb |
| 15 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-home-mode` | pass exit=0 sandbox=container-netns | sha256:6d62b83fd53a | 2026-11-16 | assay-verifier-app[bot] @ 0240956217eb (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=0240956217eb |
Tree-Digest: sha256:8af1148d8ff5d2e48ca78180e3087720d09cf24e03e6f2af6cdabb464dca75b1
Container-Image: sha256:271d9b171d01592693dc055717f2aa22661bae2ed2e6d59d6e50ecfc0fa5943a
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6635 run=75662b6a14026703630a6fdb1046bae472873f02fde951dafc94299fb7a92225 source=0240956217eb1a624609e37d675d2beaf443dfe9 brief=docs/streams/desk-containers/brief-09-scrubbed-host-cell.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=75662b6a14026703630a6fdb1046bae472873f02fde951dafc94299fb7a92225 source=0240956217eb1a624609e37d675d2beaf443dfe9 tree=sha256:8af1148d8ff5d2e48ca78180e3087720d09cf24e03e6f2af6cdabb464dca75b1 witness=sha256:bcbc605ef76dba714fefdddf470f2531cabd3ac75e21728ba31fda1ad9c6395d opened=2026-11-16T17:09:56Z closed=2026-11-16T17:27:55Z before=receipt after=check-verifier

Compared with the previous landed pass at 876ca4bca37c, rows 2, 4, 8 and 15 changed from fail to pass, and every other row still passes. The output digests of rows 1, 3, 5, 6, 7, 9, 10, 12 and 13 are identical to that pass. The digests of rows 2, 4, 8 and 15 changed with the fixes above, and the digests of rows 11 and 14 changed with the launcher sources and the diff base; both rows still pass. Row 13's output digest, sha256:4355a46b19d3, is the sha256 of `1` followed by a newline. The Linux-only custody rows (8, 15 and the PEM and config-home rows inside 2) now pass under GNU coreutils in the image, which is the platform where #4317 reproduced.

Fail-first. The tool selected row 7 as risk-bearing, because its Expect contains the word "live". No other row matches, and all four brief-wide risk answers are no. At base 4e213c78271b, row 7 is `unproven`: the suite tools/cellctl/tests/scrubbed-cell.test.sh does not exist before the delivering commit, so no admissible base can show the row red. At head, the row passes.

RISK-BEARING VALUE. Risk metadata is present, and all four answers are no, including irreversible: no. The literals enumerated over the deliverable at 0240956217eb (the Go launcher under tools/desk/cmd/cellctl and the shell oracle) are below.
- pem-mode = 0o600 @ tools/desk/cmd/cellctl/check.go:542 (oracle :1753, `scrubbed_mode_is "$f" 600`)
- config-home-mode = 0o700 @ tools/desk/cmd/cellctl/check.go:502 (oracle :1729, `scrubbed_mode_is "$CELL_CONFIG" 700`)
- run-dir mode = 0o700 @ tools/desk/cmd/cellctl/check.go:584
- scrubbedPathTail = "/usr/bin:/bin:/usr/sbin:/sbin" @ tools/desk/cmd/cellctl/envkeys.go:89
- SCRUBBED_ENV_KEYS (20 keys) @ tools/cellctl/testdata/cellctl-shell-oracle.sh:2064
- lock refusal exit code 4 @ tools/desk/cmd/cellctl/lock.go:28
- smoke prompt "Reply with the single word READY and nothing else." @ tools/desk/cmd/cellctl/smoke.go:58

Ranking, highest first: (1) the two custody modes, because a widened mode exposes an App private key and a key once read stays read; (2) the PATH tail and the allowlist, because a mistake leaks parent authority into the harness, fixable by an edit and a redeploy; (3) the run-dir mode, the exit code and the smoke prompt, reversible local contracts.

- RISK-VALUE: DERIVED — pem-mode = 0o600 @ tools/desk/cmd/cellctl/check.go:542 — owner read and write is the narrowest mode that still lets the owning user's desk tools read an App private key; any group or other bit lets a second local principal read it. Rows 2 and 8 exercise it (0644 is a MISS, 0600 is ok) and both pass on Linux now.
- RISK-VALUE: DERIVED — config-home-mode = 0o700 @ tools/desk/cmd/cellctl/check.go:502 — owner list and traverse is the least the owner needs on the directory that holds the keys; a group or world bit exposes key names and mtimes, as the brief's facts state. Rows 2 and 15 exercise it (0755 is a MISS, 0700 is ok) and both pass.
- RISK-VALUE: DERIVED — scrubbedPathTail = "/usr/bin:/bin:/usr/sbin:/sbin" @ tools/desk/cmd/cellctl/envkeys.go:89 — the four standard system directories and nothing from the parent PATH; this is the brief's seven-element contract minus the shim, the desk-tools bindir and the harness dir, and row 3, which asserts the exact composed PATH, passed.
- RISK-VALUE: NAMED, NOT DERIVED — SCRUBBED_ENV_KEYS, run-dir mode 0o700, lock exit code 4 and the smoke prompt rank lower and can be reversed by an edit and a redeploy; rows 4, 7 and 5/6 pin their behaviour.

Accounting: this dispatch ran the Verify table once. Attempt 1 (started 2026-11-16T17:09:04Z, finished 2026-11-16T17:28:17Z) ran all 15 rows under one bracket (opened 17:09:56Z, closed 17:27:55Z, `verdict=match`) and is the witness above. Before landing, `--bracket-digest --credit --source 0240956217eb` printed `verdict=match credit=could-not-check` ("--credit needs a --witness file inside a git work tree"), because the witness file sits outside the worktree until the Evidence lands. No credit check could be completed before landing, so the attempt is recorded as uncredited (credit-unchecked). No attempt was discarded.

Result: rows_passed=15, rows_total=15. No defect was found, so no issue was filed. The fixes for #6171, #4317 and #4316 are confirmed at this commit by rows 2, 4, 8 and 15.

**VERIFY: PASS** — 15/15 pass in one container-netns bracket at 0240956217eb; rows 2, 4, 8 and 15, which failed at 876ca4bca37c, now pass after the fixes for #6171, #4317 and #4316 (#6184).

### Non-implementer verifier re-run — 2026-11-24 assay-verifier-app[bot] @ 034614a8c462 (claude-opus-5-5)

This is a fresh verify pass on merged main 034614a8c462b094fa7ec9396c4d70f6e6595a80, in a clean detached worktree cut at that commit, under desk tools v1.0.92. The verifier did not implement this item and reused no results from earlier runs. Admission (`deskdispatch --check-verifier`, record medici-finance/assay#7565) passed before any row ran, at the bracket open, at the bracket close, and again after this Evidence edit. Gate: model; all four risk answers are no.

Why this re-pass: the claim was re-dispatched at 034614a8c462. Since the previous landed pass at 0240956217eb, tools/desk/cmd/cellctl/, the shell oracle and docs/cellctl.md changed, so every row was run again.

Expected values, taken from the brief before any row ran: every row exits 0, and row 13 prints 1.

How the rows ran. All 15 rows ran in one closed admission bracket, under the interim container-lane ruling.
- The host opened the bracket with `statusgen verifyrun --open-bracket --history-out --module-cache --roster-copy`. The module cache was a new empty directory outside the worktree, digest sha256:7f8fa9800956; the roster copy digest is sha256:8ae054f4fdd1.
- The container ran `statusgen verifyrun --sandbox=container-netns --fail-first --delivering-commit 58a019271393 --history-pack` over the whole table, with no `--rows` filter.
- The image was the v1.0.92 verify-runner (`ghcr.io/medici-finance/verify-runner:v1.0.92`), run by digest sha256:d3d958719dea (the Container-Image line below), linux/arm64, statusgen v1.0.92, go 1.27.4.
- It ran on OrbStack with `--network none`, a read-only root, an exec-enabled tmpfs at /tmp, all capabilities dropped, no-new-privileges, uid 501, the module cache mounted read-only at /go/pkg/mod, `GOPROXY=off`, `GOTOOLCHAIN=local` and `GOFLAGS=-mod=readonly`.
- The worktree and its git common directory were bind-mounted read-only at their host paths, so row 14's `git merge-base` resolved.
- The delivering commit is 58a019271393 (medici-finance/assay#1263, the squash merge of this item); its first parent 4e213c78271b is the fail-first base.
- The container step exited 2. Every row printed pass; the only other line it printed is the fail-first result for row 7 (`unproven at base 4e213c78271b`), described below.
- The host closed the bracket with `--close-bracket` from inside the worktree. `--bracket-digest` reports `verdict=match`, with one Tree-Digest line, one Container-Image line and one attestation line in the span. The worktree was clean after the container step and before the close.

The witness follows as the tool wrote it.

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `shellcheck tools/cellctl/testdata/cellctl-shell-oracle.sh` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-24 | assay-verifier-app[bot] @ 034614a8c462 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=034614a8c462 |
| 2 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pass` | pass exit=0 sandbox=container-netns | sha256:1671b0e17981 | 2026-11-24 | assay-verifier-app[bot] @ 034614a8c462 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=034614a8c462 |
| 3 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case env-scrub` | pass exit=0 sandbox=container-netns | sha256:060acf87d1cd | 2026-11-24 | assay-verifier-app[bot] @ 034614a8c462 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=034614a8c462 |
| 4 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case plan-grammar` | pass exit=0 sandbox=container-netns | sha256:ea5b02b5a052 | 2026-11-24 | assay-verifier-app[bot] @ 034614a8c462 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=034614a8c462 |
| 5 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-ready` | pass exit=0 sandbox=container-netns | sha256:ffe0fc02199a | 2026-11-24 | assay-verifier-app[bot] @ 034614a8c462 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=034614a8c462 |
| 6 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-not-ready` | pass exit=0 sandbox=container-netns | sha256:75434b257259 | 2026-11-24 | assay-verifier-app[bot] @ 034614a8c462 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=034614a8c462 |
| 7 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case lock` | pass exit=0 sandbox=container-netns | sha256:98d859828b9a | 2026-11-24 | assay-verifier-app[bot] @ 034614a8c462 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=4e213c78271b unproven · head=034614a8c462 |
| 8 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pem` | pass exit=0 sandbox=container-netns | sha256:01001ee90144 | 2026-11-24 | assay-verifier-app[bot] @ 034614a8c462 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=034614a8c462 |
| 9 | `bash tools/cellctl/tests/house-cell.test.sh` | pass exit=0 sandbox=container-netns | sha256:42357ffdc08e | 2026-11-24 | assay-verifier-app[bot] @ 034614a8c462 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=034614a8c462 |
| 10 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-roster` | pass exit=0 sandbox=container-netns | sha256:98f07031cd37 | 2026-11-24 | assay-verifier-app[bot] @ 034614a8c462 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=034614a8c462 |
| 11 | `d=$(mktemp -d); mkdir -p "$d/x"; printf 'CELL_KIND=scrubbed\nCELL_REPO=%s\nCELL_REPO_SLUG=example-org/example-repo\nCELL_HARNESS=codex\n' "$PWD" > "$d/x/cell.env"; b="$(mktemp -d)/cellctl"; (cd tools/desk && go build -o "$b" ./cmd/cellctl); CELLS_ROOT="$d" "$b" check x; test $? -eq 1` | pass exit=0 sandbox=container-netns | sha256:e1715c748db2 | 2026-11-24 | assay-verifier-app[bot] @ 034614a8c462 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=034614a8c462 |
| 12 | `for k in HOME ZDOTDIR PATH TMPDIR KUBECONFIG ASSAY_CONFIG_HOME GH_CONFIG_DIR GIT_CONFIG_GLOBAL GIT_CONFIG_NOSYSTEM GIT_TERMINAL_PROMPT CODEX_HOME CLAUDE_CONFIG_DIR DESK_LOOP DESK_SESSION DESK_ROOTS; do grep -qF "\| $k \|" docs/cellctl.md \|\| { echo "missing env row: $k"; exit 1; }; done` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-24 | assay-verifier-app[bot] @ 034614a8c462 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=034614a8c462 |
| 13 | `grep -c '^## Scrubbed cells' docs/cellctl.md` | pass exit=0 sandbox=container-netns | sha256:4355a46b19d3 | 2026-11-24 | assay-verifier-app[bot] @ 034614a8c462 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=034614a8c462 |
| 14 | `statusgen --consumers --root . --base $(git merge-base origin/main HEAD)` | pass exit=0 sandbox=container-netns | sha256:37c9006af5c1 | 2026-11-24 | assay-verifier-app[bot] @ 034614a8c462 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=034614a8c462 |
| 15 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-home-mode` | pass exit=0 sandbox=container-netns | sha256:6d62b83fd53a | 2026-11-24 | assay-verifier-app[bot] @ 034614a8c462 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=034614a8c462 |
Tree-Digest: sha256:0d2fc44c1c8d265eb7dca088c90ea5f3c8585cc0ebd893ea66e55cd0a81eb622
Container-Image: sha256:d3d958719dea47fc611e096612c1478bcc07376b7f9783f92433ac8faeeee380
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7565 run=b62585a7848589fe492e0a6174d9ef340cd596aaf5fe436254aab510683fb62a source=034614a8c462b094fa7ec9396c4d70f6e6595a80 brief=docs/streams/desk-containers/brief-09-scrubbed-host-cell.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=b62585a7848589fe492e0a6174d9ef340cd596aaf5fe436254aab510683fb62a source=034614a8c462b094fa7ec9396c4d70f6e6595a80 tree=sha256:0d2fc44c1c8d265eb7dca088c90ea5f3c8585cc0ebd893ea66e55cd0a81eb622 witness=sha256:f72f128a21d218f65be38dc18ca3faa0f6bc25c067cbe9e3d7fd1120204849f5 opened=2026-11-24T16:48:46Z closed=2026-11-24T16:55:18Z before=receipt after=check-verifier

Compared with the previous landed pass at 0240956217eb, every row still passes. The output digests of rows 1 to 10, 12, 13 and 15 are identical to that pass. The digests of rows 11 and 14 changed with the launcher sources and the diff base; both rows still exit 0. Row 13's output digest, sha256:4355a46b19d3, is the sha256 of `1` followed by a newline. The custody rows (8, 15 and the PEM and config-home rows inside 2) pass under GNU coreutils in the image.

Fail-first. The tool selected row 7 as risk-bearing, because its Expect contains the word "live" (a live pid). No other row matches, and all four brief-wide risk answers are no. At base 4e213c78271b, row 7 is `unproven`: tools/cellctl/tests/scrubbed-cell.test.sh does not exist before the delivering commit, so the row cannot execute at that base and no admissible base can show it red. At head, the row passes. This is the same fail-first result the two previous landed passes recorded. The tool exits 2 on it, which is could-not-check, and the fail-first closure check refuses a close on it. Because no base can show the row red, running it again at an unchanged head cannot close the brief. Row 7 needs one of two things: a re-authored row that can run at the base, or the verifyrun change tracked in medici-finance/assay#7516, which would record tests a delivery adds as a proven red at base. That issue's case 1 is this shape.

RISK-BEARING VALUE. Risk metadata is present, and all four answers are no, including irreversible: no. The literals enumerated over the deliverable at 034614a8c462 (the Go launcher under tools/desk/cmd/cellctl and the shell oracle) are below.
- pem-mode = 0o600 @ tools/desk/cmd/cellctl/check.go:542 (oracle :1719, `scrubbed_mode_is "$f" 600`)
- config-home-mode = 0o700 @ tools/desk/cmd/cellctl/check.go:502 (oracle :1695, `scrubbed_mode_is "$CELL_CONFIG" 700`)
- run-dir mode = 0o700 @ tools/desk/cmd/cellctl/check.go:584
- scrubbedPathTail = "/usr/bin:/bin:/usr/sbin:/sbin" @ tools/desk/cmd/cellctl/envkeys.go:89
- SCRUBBED_ENV_KEYS (20 keys) @ tools/cellctl/testdata/cellctl-shell-oracle.sh:2030
- lock refusal exit code 4 @ tools/desk/cmd/cellctl/lock.go:28
- smoke prompt "Reply with the single word READY and nothing else." @ tools/desk/cmd/cellctl/smoke.go:58

Ranking, highest first: (1) the two custody modes, because a widened mode exposes an App private key and a key once read stays read; (2) the PATH tail and the allowlist, because a mistake leaks parent authority into the harness, fixable by an edit and a redeploy; (3) the run-dir mode, the exit code and the smoke prompt, reversible local contracts.

- RISK-VALUE: DERIVED — pem-mode = 0o600 @ tools/desk/cmd/cellctl/check.go:542 — owner read and write is the narrowest mode that still lets the owning user's desk tools read an App private key; any group or other bit lets a second local principal read it. Rows 2 and 8 exercise it (0644 is a MISS, 0600 is ok) and both pass.
- RISK-VALUE: DERIVED — config-home-mode = 0o700 @ tools/desk/cmd/cellctl/check.go:502 — owner list and traverse is the least the owner needs on the directory that holds the keys; a group or world bit exposes key names and mtimes, as the brief's facts state. Rows 2 and 15 exercise it (0755 is a MISS, 0700 is ok) and both pass.
- RISK-VALUE: DERIVED — scrubbedPathTail = "/usr/bin:/bin:/usr/sbin:/sbin" @ tools/desk/cmd/cellctl/envkeys.go:89 — the four standard system directories and nothing from the parent PATH; this is the brief's seven-element contract minus the shim, the desk-tools bindir and the harness dir, and row 3, which asserts the exact composed PATH, passed.
- RISK-VALUE: NAMED, NOT DERIVED — SCRUBBED_ENV_KEYS, run-dir mode 0o700, lock exit code 4 and the smoke prompt rank lower and can be reversed by an edit and a redeploy; rows 4, 7 and 5/6 pin their behaviour.

Accounting: this dispatch ran the Verify table once. Attempt 1 (started 2026-11-24T16:48:24Z, finished 2026-11-24T16:55:18Z) ran all 15 rows under one bracket (opened 16:48:46Z, closed 16:55:18Z, `verdict=match`) and is the witness above. No attempt was discarded.

Result: rows_passed=14, rows_total=15, 0 failed. Rows 1 to 6 and 8 to 15 met their Expect with every obligation met. Row 7 also met its Expect at the source, but its risk-bearing obligation is not met because its fail-first is unproven, so it is counted as could-not-run. No defect in the delivery was found. The blocker is the row's check definition, tracked in medici-finance/assay#7516. The outcome is recorded as blocked and the status stays implemented.

**VERIFY: BLOCKED** — at 034614a8c462: 14 of 15 rows meet their Expect with every obligation met, in one container-netns bracket, and 0 fail. Row 7 meets its Expect at the source, but its fail-first is unproven at base 4e213c78271b because its suite did not exist before the delivering commit. Row 7 needs re-authoring so it can run at the base, or the verifyrun change tracked in medici-finance/assay#7516.

### Non-implementer verifier re-run — 2026-12-05 assay-verifier-app[bot] @ 76a42880d740 (claude-opus-5-5)

This is a fresh verify pass on merged main 76a42880d7402753e595157fde2d17fc79b3b292, in a clean detached worktree cut at that commit, under desk tools v1.0.98. The verifier did not implement this item and reused no results from earlier runs. Admission (`deskdispatch --check-verifier`, record medici-finance/assay#8430) passed before any row ran, at the bracket open, at the bracket close, and again after this Evidence edit. Gate: model; all four risk answers are no.

Why this re-pass: the claim was re-dispatched at 76a42880d740. Since the previous landed pass at 034614a8c462, the Go launcher under tools/desk/cmd/cellctl, the shell oracle and docs/cellctl.md changed (the peer kind, the review-desk rename, the Cursor model policy, the gitlab credential helper rows), so every row was run again.

Expected values, taken from the brief before any row ran: every row exits 0, and row 13 prints 1.

How the rows ran. All 15 rows ran in one closed admission bracket, under the interim container-lane ruling.
- The host opened the bracket with `statusgen verifyrun --open-bracket --module-cache --history-out --roster-copy --git-history`. The module cache was a new empty directory outside the worktree, digest sha256:7f8fa9800956; the roster copy digest is sha256:f95257488efc; the git-history directory digest is sha256:e138aff9065d.
- The container ran `statusgen verifyrun --sandbox=container-netns --fail-first --delivering-commit 58a019271393 --history-pack` over the whole table, with no `--rows` filter.
- The image was the v1.0.98 verify-runner (`ghcr.io/medici-finance/verify-runner:v1.0.98`), run by digest sha256:0355cf391177 (the Container-Image line below), linux/arm64, statusgen v1.0.98, git 2.56.1, go 1.27.4.
- It ran on OrbStack with `--network none`, a read-only root, all capabilities dropped, no-new-privileges, uid 501, the flags the open step printed (module cache read-only at /go/pkg/mod, `GOPROXY=off`, `GOTOOLCHAIN=local`, `GOFLAGS=-mod=readonly`, the roster copy and the git-history directory mounted read-only), and an exec-enabled tmpfs at /tmp with `HOME=/tmp` and `GOCACHE=/tmp/go-build` for row 11's build cache (medici-finance/assay#8422).
- The worktree was bind-mounted read-only at its host path; the git-history directory was mounted read-only at the gitdir the worktree names, so row 14's `git merge-base` resolved without mounting host git configuration.
- The delivering commit is 58a019271393 (medici-finance/assay#1263, the squash merge of this item); its first parent 4e213c78271b is the fail-first base.
- The container step exited 2. Every row printed pass; the only other line it printed is the fail-first result for row 7 (`unproven at base 4e213c78271b`), described below.
- The host closed the bracket with `--close-bracket` from inside the worktree. `--bracket-digest` reports `verdict=match`, with one Tree-Digest line, one Container-Image line and one attestation line in the span. The worktree was clean after the container step and before the close.

The witness follows as the tool wrote it.

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `shellcheck tools/cellctl/testdata/cellctl-shell-oracle.sh` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-05 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=76a42880d740 |
| 2 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pass` | pass exit=0 sandbox=container-netns | sha256:1671b0e17981 | 2026-12-05 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=76a42880d740 |
| 3 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case env-scrub` | pass exit=0 sandbox=container-netns | sha256:060acf87d1cd | 2026-12-05 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=76a42880d740 |
| 4 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case plan-grammar` | pass exit=0 sandbox=container-netns | sha256:ea5b02b5a052 | 2026-12-05 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=76a42880d740 |
| 5 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-ready` | pass exit=0 sandbox=container-netns | sha256:ffe0fc02199a | 2026-12-05 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=76a42880d740 |
| 6 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-not-ready` | pass exit=0 sandbox=container-netns | sha256:75434b257259 | 2026-12-05 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=76a42880d740 |
| 7 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case lock` | pass exit=0 sandbox=container-netns | sha256:98d859828b9a | 2026-12-05 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=4e213c78271b unproven · head=76a42880d740 |
| 8 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pem` | pass exit=0 sandbox=container-netns | sha256:01001ee90144 | 2026-12-05 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=76a42880d740 |
| 9 | `bash tools/cellctl/tests/house-cell.test.sh` | pass exit=0 sandbox=container-netns | sha256:42357ffdc08e | 2026-12-05 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=76a42880d740 |
| 10 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-roster` | pass exit=0 sandbox=container-netns | sha256:98f07031cd37 | 2026-12-05 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=76a42880d740 |
| 11 | `d=$(mktemp -d); mkdir -p "$d/x"; printf 'CELL_KIND=scrubbed\nCELL_REPO=%s\nCELL_REPO_SLUG=example-org/example-repo\nCELL_HARNESS=codex\n' "$PWD" > "$d/x/cell.env"; b="$(mktemp -d)/cellctl"; (cd tools/desk && go build -o "$b" ./cmd/cellctl); CELLS_ROOT="$d" "$b" check x; test $? -eq 1` | pass exit=0 sandbox=container-netns | sha256:9eb4b563eac5 | 2026-12-05 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=76a42880d740 |
| 12 | `for k in HOME ZDOTDIR PATH TMPDIR KUBECONFIG ASSAY_CONFIG_HOME GH_CONFIG_DIR GIT_CONFIG_GLOBAL GIT_CONFIG_NOSYSTEM GIT_TERMINAL_PROMPT CODEX_HOME CLAUDE_CONFIG_DIR DESK_LOOP DESK_SESSION DESK_ROOTS; do grep -qF "\| $k \|" docs/cellctl.md \|\| { echo "missing env row: $k"; exit 1; }; done` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-05 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=76a42880d740 |
| 13 | `grep -c '^## Scrubbed cells' docs/cellctl.md` | pass exit=0 sandbox=container-netns | sha256:4355a46b19d3 | 2026-12-05 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=76a42880d740 |
| 14 | `statusgen --consumers --root . --base $(git merge-base origin/main HEAD)` | pass exit=0 sandbox=container-netns | sha256:6614cba32a49 | 2026-12-05 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=76a42880d740 |
| 15 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-home-mode` | pass exit=0 sandbox=container-netns | sha256:6d62b83fd53a | 2026-12-05 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=76a42880d740 |
Tree-Digest: sha256:887e5bb3632bfb4e748c75a116d9350f1772a9d2d26e9b72e1f6e2c638433e3a
Container-Image: sha256:0355cf391177868757f3fbc408ff97e6e52af8329d53b5f0e2efa6c40becd503
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#8430 run=f8f224eca0752b4b47868c559181ecb0b46d726c979883bcb84d7be4e7f72ec6 source=76a42880d7402753e595157fde2d17fc79b3b292 brief=docs/streams/desk-containers/brief-09-scrubbed-host-cell.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=f8f224eca0752b4b47868c559181ecb0b46d726c979883bcb84d7be4e7f72ec6 source=76a42880d7402753e595157fde2d17fc79b3b292 tree=sha256:887e5bb3632bfb4e748c75a116d9350f1772a9d2d26e9b72e1f6e2c638433e3a witness=sha256:96be0f4a6beb513f9e9df6757d0d08646c043dbde7689a49a8a5e80292952a94 opened=2026-12-05T00:24:02Z closed=2026-12-05T00:37:51Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Compared with the previous landed pass at 034614a8c462, every row still passes. The output digests of rows 1 to 10, 12, 13 and 15 are identical to that pass. The digests of rows 11 and 14 changed with the launcher sources and the diff base; both rows still exit 0. Row 13's output digest, sha256:4355a46b19d3, is the sha256 of `1` followed by a newline. The custody rows (8, 15 and the PEM and config-home rows inside 2) pass under GNU coreutils in the image.

Fail-first. The tool selected row 7 as risk-bearing, because its Expect contains the word "live" (a live pid). No other row matches, and all four brief-wide risk answers are no. At base 4e213c78271b, row 7 is `unproven`: tools/cellctl/tests/scrubbed-cell.test.sh does not exist before the delivering commit, so the row cannot execute at that base and no admissible base can show it red. At head, the row passes. This is the same fail-first result the three previous landed passes recorded, and medici-finance/assay#7516 (case 1, a test row whose suite the delivery adds) is still open, so running the row again at a new head cannot close the brief. Row 7 needs either a re-authored row that can run at the base, or the verifyrun change tracked in medici-finance/assay#7516.

RISK-BEARING VALUE. Risk metadata is present, and all four answers are no, including irreversible: no. The literals enumerated over the deliverable at 76a42880d740 (the Go launcher under tools/desk/cmd/cellctl and the shell oracle) are below.
- pem-mode = 0o600 @ tools/desk/cmd/cellctl/check.go:565 (oracle :1750, `scrubbed_mode_is "$f" 600`)
- config-home-mode = 0o700 @ tools/desk/cmd/cellctl/check.go:525 (oracle :1726, `scrubbed_mode_is "$CELL_CONFIG" 700`)
- run-dir mode = 0o700 @ tools/desk/cmd/cellctl/check.go:599
- scrubbedPathTail = "/usr/bin:/bin:/usr/sbin:/sbin" @ tools/desk/cmd/cellctl/envkeys.go:89
- SCRUBBED_ENV_KEYS (20 keys) @ tools/cellctl/testdata/cellctl-shell-oracle.sh:2175
- lock refusal exit code 4 @ tools/desk/cmd/cellctl/lock.go:28
- smoke prompt "Reply with the single word READY and nothing else." @ tools/desk/cmd/cellctl/smoke.go:58

Ranking, highest first: (1) the two custody modes, because a widened mode exposes an App private key and a key once read stays read; (2) the PATH tail and the allowlist, because a mistake leaks parent authority into the harness, fixable by an edit and a redeploy; (3) the run-dir mode, the exit code and the smoke prompt, reversible local contracts.

- RISK-VALUE: DERIVED — pem-mode = 0o600 @ tools/desk/cmd/cellctl/check.go:565 — owner read and write is the narrowest mode that still lets the owning user's desk tools read an App private key; any group or other bit lets a second local principal read it. Rows 2 and 8 exercise it (0644 is a MISS, 0600 is ok) and both pass.
- RISK-VALUE: DERIVED — config-home-mode = 0o700 @ tools/desk/cmd/cellctl/check.go:525 — owner list and traverse is the least the owner needs on the directory that holds the keys; a group or world bit exposes key names and mtimes, as the brief's facts state. Rows 2 and 15 exercise it (0755 is a MISS, 0700 is ok) and both pass.
- RISK-VALUE: DERIVED — scrubbedPathTail = "/usr/bin:/bin:/usr/sbin:/sbin" @ tools/desk/cmd/cellctl/envkeys.go:89 — the four standard system directories and nothing from the parent PATH; this is the brief's seven-element contract minus the shim, the desk-tools bindir and the harness dir, and row 3, which asserts the exact composed PATH, passed.
- RISK-VALUE: NAMED, NOT DERIVED — SCRUBBED_ENV_KEYS, run-dir mode 0o700, lock exit code 4 and the smoke prompt rank lower and can be reversed by an edit and a redeploy; rows 4, 7 and 5/6 pin their behaviour.

Accounting: this dispatch ran the Verify table once. Attempt 1 (started 2026-12-05T00:23:42Z, finished 2026-12-05T00:37:51Z) ran all 15 rows under one bracket (opened 00:24:02Z, closed 00:37:51Z, `verdict=match`) and is the witness above. No attempt was discarded.

Result: rows_passed=14, rows_total=15, 0 failed. Rows 1 to 6 and 8 to 15 met their Expect with every obligation met. Row 7 also met its Expect at the source, but its risk-bearing obligation is not met because its fail-first is unproven, so it is counted as could-not-run. No defect in the delivery was found. The blocker is the row's check definition, tracked in medici-finance/assay#7516. The outcome is recorded as blocked and the status stays implemented.

**VERIFY: BLOCKED** — at 76a42880d740: 14 of 15 rows meet their Expect with every obligation met, in one container-netns bracket, and 0 fail. Row 7 meets its Expect at the source, but its fail-first is unproven at base 4e213c78271b because its suite did not exist before the delivering commit. Row 7 needs re-authoring so it can run at the base, or the verifyrun change tracked in medici-finance/assay#7516.
### Non-implementer verifier re-run — 2026-12-14 assay-verifier-app[bot] @ af683a2dfcd0 (claude-opus-5-5)

This is a fresh verify pass on merged main af683a2dfcd041f36b9a0a210cb3e69009bdc867, in a clean detached worktree cut at that commit, under desk tools v1.0.101. The verifier did not implement this item and reused no results from earlier runs. Admission (`deskdispatch --check-verifier`, record medici-finance/assay#8841) passed before any row ran, at the bracket open, at the bracket close, and again after the container step. Gate: model; all four risk answers are no.

Why this re-pass: the claim was re-dispatched at af683a2dfcd0. Since the previous landed pass at 76a42880d740, the Go launcher under tools/desk/cmd/cellctl, the shell oracle and docs/cellctl.md changed again (linked-worktree support in scrubbed cells, the shared Git test fixture, scratch reclaim, desk output policy), so every row was run again.

Expected values, taken from the brief before any row ran: every row exits 0, and row 13 prints 1.

How the rows ran. All 15 rows ran in one closed admission bracket, under the interim container-lane ruling. Rows 11 to 13 are host-class `check` rows; they ran inside the same bracket rather than in a separate host run, so this dispatch has a single attempt and every row has the same sandboxed witness.
- The host opened the bracket with `statusgen verifyrun --open-bracket --module-cache --history-out --roster-copy --git-history`. The module cache was a new empty directory outside the worktree, digest sha256:3c2a7f823efd (16 module roots); the roster copy digest is sha256:f95257488efc; the git-history directory digest is sha256:791eed20df96.
- The container ran `statusgen verifyrun --sandbox=container-netns --fail-first --delivering-commit 58a019271393 --history-pack` over the whole table, with no `--rows` filter.
- The image was the v1.0.101 verify-runner (`ghcr.io/medici-finance/verify-runner:v1.0.101`), run by digest sha256:600a6ae0d9f4 (the Container-Image line below), linux/arm64, statusgen v1.0.101, git 2.56.1, go 1.27.4.
- It ran with `--network none`, a read-only root, all capabilities dropped, no-new-privileges, uid 501, the flags the open step printed (module cache read-only at /go/pkg/mod, `GOPROXY=off`, `GOTOOLCHAIN=local`, `GOFLAGS=-mod=readonly`, the roster copy and the git-history directory mounted read-only), and an exec-enabled tmpfs at /tmp with `HOME=/tmp` and `GOCACHE=/tmp/go-build` for row 11's build cache.
- The worktree was bind-mounted read-only at its host path; the git-history directory was mounted read-only at the gitdir the worktree names, so row 14's `git merge-base` resolved without mounting host git configuration.
- The delivering commit is 58a019271393 (medici-finance/assay#1263, the squash merge of this item); its first parent 4e213c78271b is the fail-first base.
- The container step exited 2. Every row printed pass; the only other line it printed is the fail-first result for row 7 (`unproven at base 4e213c78271b`), described below.
- The host closed the bracket with `--close-bracket`. `--bracket-digest` reports `verdict=match`, with one Tree-Digest line, one Container-Image line and one attestation line in the span. The worktree was clean after the container step and before the close.

The witness follows as the tool wrote it.

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `shellcheck tools/cellctl/testdata/cellctl-shell-oracle.sh` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-14 | assay-verifier-app[bot] @ af683a2dfcd0 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=af683a2dfcd0 |
| 2 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pass` | pass exit=0 sandbox=container-netns | sha256:1671b0e17981 | 2026-12-14 | assay-verifier-app[bot] @ af683a2dfcd0 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=af683a2dfcd0 |
| 3 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case env-scrub` | pass exit=0 sandbox=container-netns | sha256:060acf87d1cd | 2026-12-14 | assay-verifier-app[bot] @ af683a2dfcd0 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=af683a2dfcd0 |
| 4 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case plan-grammar` | pass exit=0 sandbox=container-netns | sha256:ea5b02b5a052 | 2026-12-14 | assay-verifier-app[bot] @ af683a2dfcd0 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=af683a2dfcd0 |
| 5 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-ready` | pass exit=0 sandbox=container-netns | sha256:ffe0fc02199a | 2026-12-14 | assay-verifier-app[bot] @ af683a2dfcd0 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=af683a2dfcd0 |
| 6 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-not-ready` | pass exit=0 sandbox=container-netns | sha256:75434b257259 | 2026-12-14 | assay-verifier-app[bot] @ af683a2dfcd0 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=af683a2dfcd0 |
| 7 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case lock` | pass exit=0 sandbox=container-netns | sha256:98d859828b9a | 2026-12-14 | assay-verifier-app[bot] @ af683a2dfcd0 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=4e213c78271b unproven · head=af683a2dfcd0 |
| 8 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pem` | pass exit=0 sandbox=container-netns | sha256:01001ee90144 | 2026-12-14 | assay-verifier-app[bot] @ af683a2dfcd0 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=af683a2dfcd0 |
| 9 | `bash tools/cellctl/tests/house-cell.test.sh` | pass exit=0 sandbox=container-netns | sha256:42357ffdc08e | 2026-12-14 | assay-verifier-app[bot] @ af683a2dfcd0 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=af683a2dfcd0 |
| 10 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-roster` | pass exit=0 sandbox=container-netns | sha256:98f07031cd37 | 2026-12-14 | assay-verifier-app[bot] @ af683a2dfcd0 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=af683a2dfcd0 |
| 11 | `d=$(mktemp -d); mkdir -p "$d/x"; printf 'CELL_KIND=scrubbed\nCELL_REPO=%s\nCELL_REPO_SLUG=example-org/example-repo\nCELL_HARNESS=codex\n' "$PWD" > "$d/x/cell.env"; b="$(mktemp -d)/cellctl"; (cd tools/desk && go build -o "$b" ./cmd/cellctl); CELLS_ROOT="$d" "$b" check x; test $? -eq 1` | pass exit=0 sandbox=container-netns | sha256:7d2142a00553 | 2026-12-14 | assay-verifier-app[bot] @ af683a2dfcd0 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=af683a2dfcd0 |
| 12 | `for k in HOME ZDOTDIR PATH TMPDIR KUBECONFIG ASSAY_CONFIG_HOME GH_CONFIG_DIR GIT_CONFIG_GLOBAL GIT_CONFIG_NOSYSTEM GIT_TERMINAL_PROMPT CODEX_HOME CLAUDE_CONFIG_DIR DESK_LOOP DESK_SESSION DESK_ROOTS; do grep -qF "\| $k \|" docs/cellctl.md \|\| { echo "missing env row: $k"; exit 1; }; done` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-14 | assay-verifier-app[bot] @ af683a2dfcd0 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=af683a2dfcd0 |
| 13 | `grep -c '^## Scrubbed cells' docs/cellctl.md` | pass exit=0 sandbox=container-netns | sha256:4355a46b19d3 | 2026-12-14 | assay-verifier-app[bot] @ af683a2dfcd0 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=af683a2dfcd0 |
| 14 | `statusgen --consumers --root . --base $(git merge-base origin/main HEAD)` | pass exit=0 sandbox=container-netns | sha256:bd5dfe6f01f1 | 2026-12-14 | assay-verifier-app[bot] @ af683a2dfcd0 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=af683a2dfcd0 |
| 15 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-home-mode` | pass exit=0 sandbox=container-netns | sha256:6d62b83fd53a | 2026-12-14 | assay-verifier-app[bot] @ af683a2dfcd0 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=af683a2dfcd0 |
Tree-Digest: sha256:96ab83aeaba40a753bec7729c75b8ec5f6bd703cb2ea58a39f4338863c9a709c
Container-Image: sha256:600a6ae0d9f4bf613099a962f732a39f3aea481941e12d8c04b0293cc282ba6b
Module-Cache: sha256:3c2a7f823efd8df887d5141dbbccf5a698b4f70a6e36342f82bb8cd7269fb1ed
Verification-Attestation: medici-finance/assay#8841 run=3893cfba4de1c2f2e56f9ed7dc661e074998b262fab610fe2e110a7513e33a1e source=af683a2dfcd041f36b9a0a210cb3e69009bdc867 brief=docs/streams/desk-containers/brief-09-scrubbed-host-cell.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=3893cfba4de1c2f2e56f9ed7dc661e074998b262fab610fe2e110a7513e33a1e source=af683a2dfcd041f36b9a0a210cb3e69009bdc867 tree=sha256:96ab83aeaba40a753bec7729c75b8ec5f6bd703cb2ea58a39f4338863c9a709c witness=sha256:f330566fcbdcf6b0360d56c3f25ad4ed8e3216b6aa3ef12538acaefcfecdb913 opened=2026-12-14T01:26:04Z closed=2026-12-14T01:36:21Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Compared with the previous landed pass at 76a42880d740, every row still passes. The output digests of rows 1 to 10, 12, 13 and 15 are identical to that pass. The digests of rows 11 and 14 changed with the launcher sources and the diff base; both rows still exit 0. Row 13's output digest, sha256:4355a46b19d3, is the sha256 of `1` followed by a newline. The custody rows (8, 15 and the PEM and config-home rows inside 2) pass under GNU coreutils in the image.

Fail-first. The tool selected row 7 as risk-bearing, because its Expect contains the word "live" (a live pid). No other row matches, and all four brief-wide risk answers are no. At base 4e213c78271b, row 7 is `unproven`: tools/cellctl/tests/scrubbed-cell.test.sh does not exist before the delivering commit, so the row cannot execute at that base and no admissible base can show it red. At head, the row passes. This is the same fail-first result the previous landed passes recorded, and medici-finance/assay#7516 (a test row whose suite the delivery adds) is still open, so running the row again at a new head cannot close the brief. Row 7 needs either a re-authored row that can run at the base, or the verifyrun change tracked in medici-finance/assay#7516.

RISK-BEARING VALUE. Risk metadata is present, and all four answers are no, including irreversible: no. The literals enumerated over the deliverable at af683a2dfcd0 (the Go launcher under tools/desk/cmd/cellctl and the shell oracle) are below; each was re-read at this commit.
- pem-mode = 0o600 @ tools/desk/cmd/cellctl/check.go:565 (oracle :1750, `scrubbed_mode_is "$f" 600`)
- config-home-mode = 0o700 @ tools/desk/cmd/cellctl/check.go:525 (oracle :1726, `scrubbed_mode_is "$CELL_CONFIG" 700`)
- run-dir mode = 0o700 @ tools/desk/cmd/cellctl/check.go:604
- scrubbedPathTail = "/usr/bin:/bin:/usr/sbin:/sbin" @ tools/desk/cmd/cellctl/envkeys.go:89
- SCRUBBED_ENV_KEYS (20 keys) @ tools/cellctl/testdata/cellctl-shell-oracle.sh:2175
- lock refusal exit code 4 @ tools/desk/cmd/cellctl/lock.go:28
- smoke prompt "Reply with the single word READY and nothing else." @ tools/desk/cmd/cellctl/smoke.go:58

Ranking, highest first: (1) the two custody modes, because a widened mode exposes an App private key and a key once read stays read; (2) the PATH tail and the allowlist, because a mistake leaks parent authority into the harness, fixable by an edit and a redeploy; (3) the run-dir mode, the exit code and the smoke prompt, reversible local contracts.

- RISK-VALUE: DERIVED — pem-mode = 0o600 @ tools/desk/cmd/cellctl/check.go:565 — owner read and write is the narrowest mode that still lets the owning user's desk tools read an App private key; any group or other bit lets a second local principal read it. Rows 2 and 8 exercise it (0644 is a MISS, 0600 is ok) and both pass.
- RISK-VALUE: DERIVED — config-home-mode = 0o700 @ tools/desk/cmd/cellctl/check.go:525 — owner list and traverse is the least the owner needs on the directory that holds the keys; a group or world bit exposes key names and mtimes, as the brief's facts state. Rows 2 and 15 exercise it (0755 is a MISS, 0700 is ok) and both pass.
- RISK-VALUE: DERIVED — scrubbedPathTail = "/usr/bin:/bin:/usr/sbin:/sbin" @ tools/desk/cmd/cellctl/envkeys.go:89 — the four standard system directories and nothing from the parent PATH; this is the brief's seven-element contract minus the shim, the desk-tools bindir and the harness dir, and row 3, which asserts the exact composed PATH, passed.
- RISK-VALUE: NAMED, NOT DERIVED — SCRUBBED_ENV_KEYS, run-dir mode 0o700, lock exit code 4 and the smoke prompt rank lower and can be reversed by an edit and a redeploy; rows 4, 7 and 5/6 pin their behaviour.

Accounting: this dispatch ran the Verify table once. Attempt 1 (started 2026-12-14T01:25:45Z, finished 2026-12-14T01:36:21Z) ran all 15 rows under one bracket (opened 01:26:04Z, container step 01:35:24Z to 01:36:11Z, closed 01:36:21Z, `verdict=match`) and is the witness above. No attempt was discarded.

Result: rows_passed=14, rows_total=15, 0 failed. Rows 1 to 6 and 8 to 15 met their Expect with every obligation met. Row 7 also met its Expect at the source, but its risk-bearing obligation is not met because its fail-first is unproven, so it is counted as could-not-run. No defect in the delivery was found. The blocker is the row's check definition, tracked in medici-finance/assay#7516. The outcome is recorded as blocked and the status stays implemented.

**VERIFY: BLOCKED** — at af683a2dfcd0: 14 of 15 rows meet their Expect with every obligation met, in one container-netns bracket, and 0 fail. Row 7 meets its Expect at the source, but its fail-first is unproven at base 4e213c78271b because its suite did not exist before the delivering commit. Row 7 needs re-authoring so it can run at the base, or the verifyrun change tracked in medici-finance/assay#7516.

### Non-implementer verifier re-run — 2026-12-18 assay-verifier-app[bot] @ 224f23830d89 (claude-opus-5-5)

This is a fresh verify pass on merged main 224f23830d8918c5a8fdb446882c9d130812db0a, in a clean detached worktree cut at that commit, under desk tools v1.0.104. The verifier did not implement this item and reused no results from earlier runs. Admission (`deskdispatch --check-verifier`, record medici-finance/assay#9203) passed before any row ran, at the bracket open, at the bracket close, and again after the Evidence edit. Gate: model; all four risk answers are no.

Why this re-pass: the claim was re-dispatched at 224f23830d89 on changed inputs. Since the previous landed pass at af683a2dfcd0, the cellctl test fixtures and shell oracle changed again (an account for `ssh -G` when the runner uid has none, host setgid kept out of the mode fixtures, the parity suite re-executing under bash, the offline worker rehearsal, hotfix eligibility), the pinned verify-runner image moved to digest sha256:41fdda8a038c, and statusgen moved to v1.0.104, which carries the fail-first change for delivery-added Go tests from medici-finance/assay#9015. Every row was run again.

Expected values, taken from the brief before any row ran: every row exits 0, and row 13 prints 1.

How the rows ran. All 15 rows ran in one closed admission bracket. Rows 11 to 13 are host-class `check` rows; they ran inside the same bracket, so this dispatch has a single attempt and every row has the same sandboxed witness.
- The host opened the bracket with `statusgen verifyrun --open-bracket --module-cache --history-out --roster-copy --git-history --fail-first --delivering-commit 58a019271393`. The module cache was a new empty directory outside the worktree, digest sha256:f5b477dd3745 (16 module roots at head, 12 at the fail-first base); the roster copy digest is sha256:f95257488efc; the git-history directory digest is sha256:1cf089122e93.
- The container ran `statusgen verifyrun --sandbox=container-netns --fail-first --delivering-commit 58a019271393 --history-pack` over the whole table, with no `--rows` filter.
- The image was the pinned verify-runner, run by digest sha256:41fdda8a038c (the Container-Image line below) with `--pull never`, linux/arm64, statusgen v1.0.104, git 2.56.1, go 1.27.4.
- It ran with `--network none`, a read-only root, all capabilities dropped, no-new-privileges, `--user 501:20`, the flags the open step printed (module cache read-only at /go/pkg/mod, `GOPROXY=off`, `GOTOOLCHAIN=local`, `GOFLAGS=-mod=readonly`, the roster copy and the git-history directory mounted read-only), and an exec-enabled tmpfs at /tmp with `HOME=/tmp` and `GOCACHE=/tmp/go-build` for row 11's build cache.
- The worktree was bind-mounted read-only at its host path; the receipt and the history pack were mounted read-only; the git-history directory was mounted read-only at the gitdir the worktree names, so row 14's `git merge-base` resolved without host git configuration.
- The delivering commit is 58a019271393 (medici-finance/assay#1263, the squash merge of this item); its first parent 4e213c78271b is the fail-first base.
- Why fail-first ran although every brief-wide risk answer is no: verifyrun treats row 7 as a risk-bearing row from its own row text, and the closure lint refuses a risk-bearing row with no fail-first witness. The run kept the same fail-first shape as the earlier landed passes so the witness stays comparable.
- The container step exited 2. Every row printed pass; the only other result line it printed is the fail-first result for row 7 (`unproven at base 4e213c78271b`), described below.
- The host closed the bracket with `--close-bracket`. `--bracket-digest` reports `verdict=match`, with one Tree-Digest line, one Container-Image line and one attestation line in the span. The worktree was clean after the container step and before the close.

The witness follows as the tool wrote it.

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `shellcheck tools/cellctl/testdata/cellctl-shell-oracle.sh` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-18 | assay-verifier-app[bot] @ 224f23830d89 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=224f23830d89 |
| 2 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pass` | pass exit=0 sandbox=container-netns | sha256:1671b0e17981 | 2026-12-18 | assay-verifier-app[bot] @ 224f23830d89 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=224f23830d89 |
| 3 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case env-scrub` | pass exit=0 sandbox=container-netns | sha256:060acf87d1cd | 2026-12-18 | assay-verifier-app[bot] @ 224f23830d89 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=224f23830d89 |
| 4 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case plan-grammar` | pass exit=0 sandbox=container-netns | sha256:ea5b02b5a052 | 2026-12-18 | assay-verifier-app[bot] @ 224f23830d89 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=224f23830d89 |
| 5 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-ready` | pass exit=0 sandbox=container-netns | sha256:ffe0fc02199a | 2026-12-18 | assay-verifier-app[bot] @ 224f23830d89 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=224f23830d89 |
| 6 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case smoke-not-ready` | pass exit=0 sandbox=container-netns | sha256:75434b257259 | 2026-12-18 | assay-verifier-app[bot] @ 224f23830d89 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=224f23830d89 |
| 7 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case lock` | pass exit=0 sandbox=container-netns | sha256:98d859828b9a | 2026-12-18 | assay-verifier-app[bot] @ 224f23830d89 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=4e213c78271b unproven · head=224f23830d89 |
| 8 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-pem` | pass exit=0 sandbox=container-netns | sha256:01001ee90144 | 2026-12-18 | assay-verifier-app[bot] @ 224f23830d89 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=224f23830d89 |
| 9 | `bash tools/cellctl/tests/house-cell.test.sh` | pass exit=0 sandbox=container-netns | sha256:42357ffdc08e | 2026-12-18 | assay-verifier-app[bot] @ 224f23830d89 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=224f23830d89 |
| 10 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-roster` | pass exit=0 sandbox=container-netns | sha256:98f07031cd37 | 2026-12-18 | assay-verifier-app[bot] @ 224f23830d89 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=224f23830d89 |
| 11 | `d=$(mktemp -d); mkdir -p "$d/x"; printf 'CELL_KIND=scrubbed\nCELL_REPO=%s\nCELL_REPO_SLUG=example-org/example-repo\nCELL_HARNESS=codex\n' "$PWD" > "$d/x/cell.env"; b="$(mktemp -d)/cellctl"; (cd tools/desk && go build -o "$b" ./cmd/cellctl); CELLS_ROOT="$d" "$b" check x; test $? -eq 1` | pass exit=0 sandbox=container-netns | sha256:da304ad43351 | 2026-12-18 | assay-verifier-app[bot] @ 224f23830d89 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=224f23830d89 |
| 12 | `for k in HOME ZDOTDIR PATH TMPDIR KUBECONFIG ASSAY_CONFIG_HOME GH_CONFIG_DIR GIT_CONFIG_GLOBAL GIT_CONFIG_NOSYSTEM GIT_TERMINAL_PROMPT CODEX_HOME CLAUDE_CONFIG_DIR DESK_LOOP DESK_SESSION DESK_ROOTS; do grep -qF "\| $k \|" docs/cellctl.md \|\| { echo "missing env row: $k"; exit 1; }; done` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-18 | assay-verifier-app[bot] @ 224f23830d89 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=224f23830d89 |
| 13 | `grep -c '^## Scrubbed cells' docs/cellctl.md` | pass exit=0 sandbox=container-netns | sha256:4355a46b19d3 | 2026-12-18 | assay-verifier-app[bot] @ 224f23830d89 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=224f23830d89 |
| 14 | `statusgen --consumers --root . --base $(git merge-base origin/main HEAD)` | pass exit=0 sandbox=container-netns | sha256:38d2dd342f8f | 2026-12-18 | assay-verifier-app[bot] @ 224f23830d89 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=224f23830d89 |
| 15 | `bash tools/cellctl/tests/scrubbed-cell.test.sh --case check-home-mode` | pass exit=0 sandbox=container-netns | sha256:6d62b83fd53a | 2026-12-18 | assay-verifier-app[bot] @ 224f23830d89 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=224f23830d89 |
Tree-Digest: sha256:067ffc5bf69751dd1cfe179f935be337e09f614cfe2b7c7ecb2f47a8bc38e19d
Container-Image: sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5
Module-Cache: sha256:f5b477dd37450f2319b04e73d6ed330546286bea269ca58ce906020c6e7e3ae4
Verification-Attestation: medici-finance/assay#9203 run=1e092d50a7aa93b48c27a9d72b7084583de653588aa450baa0029f701b94353b source=224f23830d8918c5a8fdb446882c9d130812db0a brief=docs/streams/desk-containers/brief-09-scrubbed-host-cell.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=1e092d50a7aa93b48c27a9d72b7084583de653588aa450baa0029f701b94353b source=224f23830d8918c5a8fdb446882c9d130812db0a tree=sha256:067ffc5bf69751dd1cfe179f935be337e09f614cfe2b7c7ecb2f47a8bc38e19d witness=sha256:2c999ddb36972a3ab70a22b65903dd2ba832a77f4fb2d271d0706a297de87d8f opened=2026-12-18T17:36:53Z closed=2026-12-18T17:58:03Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Compared with the previous landed pass at af683a2dfcd0, every row still passes. The output digests of rows 1 to 10, 12, 13 and 15 are identical to that pass. The digests of rows 11 and 14 changed with the launcher and fixture sources and the diff base; both rows still exit 0. These are moved outputs over intact work, not stale Verify rows: no row's command names a count or path the tree has moved past. Row 13's output digest, sha256:4355a46b19d3, is the sha256 of `1` followed by a newline. The custody rows (8, 15 and the PEM and config-home rows inside 2) pass under GNU coreutils in the image.

Grading follows the witness. The witness grades all 15 rows pass at head, and this entry records them that way. Separately, row 7 carries a fail-first obligation that is held.

Fail-first. The tool selected row 7 as risk-bearing; no other row was selected, and all four brief-wide risk answers are no. At base 4e213c78271b the witness records row 7 as `unproven`: tools/cellctl/tests/scrubbed-cell.test.sh does not exist before the delivering commit, so the row cannot execute at that base and no admissible base can show it red. The new v1.0.104 handling from medici-finance/assay#9015 covers only a row that names a Go test absent at base; row 7 runs a bash suite, so it stays unproven. This is a check-definition limit, not an environment fault and not a defect in the delivery, and it is the same result the earlier landed passes recorded. medici-finance/assay#7516 is still open for this case, so running the row again at a new head cannot close the brief. Row 7 needs either a re-authored row that can run at the base, or the remaining verifyrun change tracked in medici-finance/assay#7516.

RISK-BEARING VALUE. Risk metadata is present, and all four answers are no, including irreversible: no. The literals enumerated over the deliverable at 224f23830d89 (the Go launcher under tools/desk/cmd/cellctl and the shell oracle) are below; each was re-read at this commit and sits at the same line as in the previous pass.
- pem-mode = 0o600 @ tools/desk/cmd/cellctl/check.go:565 (oracle :1750, `scrubbed_mode_is "$f" 600`)
- config-home-mode = 0o700 @ tools/desk/cmd/cellctl/check.go:525 (oracle :1726, `scrubbed_mode_is "$CELL_CONFIG" 700`)
- run-dir mode = 0o700 @ tools/desk/cmd/cellctl/check.go:604
- scrubbedPathTail = "/usr/bin:/bin:/usr/sbin:/sbin" @ tools/desk/cmd/cellctl/envkeys.go:89
- SCRUBBED_ENV_KEYS (20 keys) @ tools/cellctl/testdata/cellctl-shell-oracle.sh:2175
- lock refusal exit code 4 @ tools/desk/cmd/cellctl/lock.go:28
- smoke prompt "Reply with the single word READY and nothing else." @ tools/desk/cmd/cellctl/smoke.go:58

Ranking, highest first: (1) the two custody modes, because a widened mode exposes an App private key and a key once read stays read; (2) the PATH tail and the allowlist, because a mistake leaks parent authority into the harness, fixable by an edit and a redeploy; (3) the run-dir mode, the exit code and the smoke prompt, reversible local contracts.

- RISK-VALUE: DERIVED — pem-mode = 0o600 @ tools/desk/cmd/cellctl/check.go:565 — owner read and write is the narrowest mode that still lets the owning user's desk tools read an App private key; any group or other bit lets a second local principal read it. Rows 2 and 8 exercise it (0644 is a MISS, 0600 is ok) and both pass.
- RISK-VALUE: DERIVED — config-home-mode = 0o700 @ tools/desk/cmd/cellctl/check.go:525 — owner list and traverse is the least the owner needs on the directory that holds the keys; a group or world bit exposes key names and mtimes, as the brief's facts state. Rows 2 and 15 exercise it (0755 is a MISS, 0700 is ok) and both pass.
- RISK-VALUE: DERIVED — scrubbedPathTail = "/usr/bin:/bin:/usr/sbin:/sbin" @ tools/desk/cmd/cellctl/envkeys.go:89 — the four standard system directories and nothing from the parent PATH; this is the brief's seven-element contract minus the shim, the desk-tools bindir and the harness dir, and row 3, which asserts the exact composed PATH, passed.
- RISK-VALUE: NAMED, NOT DERIVED — SCRUBBED_ENV_KEYS, run-dir mode 0o700, lock exit code 4 and the smoke prompt rank lower and can be reversed by an edit and a redeploy; rows 4, 7 and 5/6 pin their behaviour.

Accounting: this dispatch ran the Verify table once. Attempt 1 (started 2026-12-18T17:36:21Z, finished 2026-12-18T17:58:04Z) ran all 15 rows under one bracket (opened 17:36:53Z, container step 17:56:27Z to 17:57:48Z, closed 17:58:03Z, `verdict=match`) and is the witness above. A first open-bracket call at 17:36Z was refused for a usage reason (the git-history output directory already existed) before any row ran; it is not an attempt. No attempt was discarded. Credit was not checked before landing, so the attempt is recorded uncredited.

Result: rows_passed=15, rows_total=15, 0 failed, as the witness grades them. One obligation is held: row 7's fail-first is unproven at the base. No defect in the delivery was found. The blocker is the row's check definition, tracked in medici-finance/assay#7516. The outcome is recorded as blocked and the status stays implemented.

**VERIFY: BLOCKED** — at 224f23830d89: all 15 rows pass in one container-netns bracket as the witness grades them, and 0 fail. Row 7's fail-first obligation is held: it is unproven at base 4e213c78271b because its suite did not exist before the delivering commit. Row 7 needs re-authoring so it can run at the base, or the verifyrun change tracked in medici-finance/assay#7516.

## Review
Gate: model (all four risk answers no — a new cell kind plus three verbs on a host launcher;
it composes an environment with STRICTLY LESS of the operator's authority than the existing
house kind grants, adds no credential path, and every row runs against stubs). Reviewer
confirms rows 3, 6, 7, 8, 10 and 15 are NEGATIVE-path (a wrong-but-well-formed cell must go red)
and that the allowlist in the script is the single source both the plan and the docs table read.
Row 3 in particular pins the composed `PATH` to exactly seven elements — the one parent-derived
element (the harness dir) named, every other leak red — so its isolation assertion is
satisfiable rather than self-contradictory.
