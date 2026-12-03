---
brief: assay:assay:desk-containers:41
title: A peer cell kind — house mechanics under the cell's own roster and App identities
why: >-
  An operator who runs a second cell on the same host, with its own repo set and its own GitHub
  Apps, has no kind that fits. `house` runs every role with cadence and per-session roots but
  reads the operator's roster and Apps through a symlink. `scrubbed` has the cell's own config
  home but runs one role. `k8s` with `DESKD=0` has its own config home and every role, but no
  cadence and no status, and its desks inherit the launching shell's identity variables
  (#5877). This brief adds one kind that runs the house code path in everything except where
  credentials come from: the roster, `apps.env`, the App keys and the token cache come from the
  cell's own `home/.config/assay`, and a desk verb that cannot prove it is reading that
  directory refuses instead of falling back to the operator's.
wave: 1
depends: []
unblocks: []
effort: L
gate: human
gate-why: >-
  This changes credential custody. A desk window in the new kind must mint only as the cell's
  own Apps, never the operator's, and a desk verb must refuse rather than fall back. The human
  picks the kind's name and shape (the one question below) and confirms that the fail-closed
  rule is the one the implementation enforces.
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}
decision-trigger: creation
issues: []
schema: brief-v2
version: 1
authored: 2026-12-03 by assay-desk-app (driver request in session)
sources:
  - "Driver request in session: a cell that runs like a house cell but acts under its own GitHub identities, because scrubbed and k8s cells do not work for this."
  - "Issue #5877: `cellctl check` does not yet test whether the launching shell exports another cell's identity variables (cited by docs/cellctl.md as the open gap for k8s cells)."
  - "freshness-checked 2026-12-03 @ 61cafde24b (origin/main): tools/desk/cmd/cellctl/{cell.go,new.go,check.go,desk.go,launch.go,shims.go,homeresolve.go,codex_environment.go,helper_custody.go,env.go,envkeys.go,up.go,up_converge.go,down_settle.go,cadence.go,status.go,sessionroots.go,set.go,reset.go,reconcile.go,comms.go,comms_init.go,git.go,rolesecret.go,oracle_parity_test.go}."
  - "freshness-checked 2026-12-03 @ 61cafde24b (origin/main): tools/desk/internal/deskkit/{cellctlshim.go,confighome.go,appconfig.go,credentialprovider.go,rosterconfig.go,rolesecret.go}; tools/desk/cmd/deskboot/binarypin.go; tools/desk/cmd/deskwt/{deskwt.go,branchcollision.go}; tools/desk/cmd/deskdispatch/worktree.go; tools/desk/cmd/desktoken/main.go."
  - "freshness-checked 2026-12-03 @ 61cafde24b (origin/main): docs/cellctl.md (kind table lines 75-114, the launch-environment section lines 129-174, kind change lines 1546-1550), tools/cellctl/testdata/cellctl-shell-oracle.sh (KIND_VALUES line 1040, load_cell kind case lines 306-340)."
exec-tier: strong
exec-tier-why: >-
  Yes to (a) the fail-closed rule spans two programs (cellctl composes the window, deskkit
  resolves credentials) and a gap between them reads as success, (b) 26 kind gates across 17
  files must each be classed as launch mechanics or credential custody, and (c) a check that
  reads only the shell it runs in can pass while the composed window still carries the
  operator's identity.
domain: complicated
outcome: none
consumers:
  - "tools/desk/cmd/cellctl/: follow-up desk-containers/41 (the new kind, its scaffold, check rows, window environment and kind change)"
  - "tools/desk/internal/deskkit/: follow-up desk-containers/41 (the cell identity marker and its refusal)"
  - "tools/cellctl/testdata/cellctl-shell-oracle.sh: follow-up desk-containers/41 (kind list and load_cell case)"
  - "docs/cellctl.md: follow-up desk-containers/41 (kind table row, scaffold, check rows, kind change)"
---

# Brief 41 — A peer cell kind: house mechanics under the cell's own identities

## Context

files: `tools/desk/cmd/cellctl/{cell.go,new.go,check.go,desk.go,launch.go,shims.go,codex_environment.go,homeresolve.go,env.go,envkeys.go,set.go,up.go,up_converge.go,down_settle.go,cadence.go,status.go,sessionroots.go,reset.go,reconcile.go,comms.go,comms_init.go,cursor.go,rolesecret.go}`,
`tools/desk/internal/deskkit/{cellctlshim.go,confighome.go,rosterconfig.go}`,
`tools/desk/internal/deskkit/cellidentity.go` (planned),
`tools/desk/internal/deskkit/cellidentity_test.go` (planned),
`tools/desk/cmd/cellctl/ownidentity_test.go` (planned),
`tools/desk/cmd/cellctl/ownidentity_flow_test.go` (planned),
`tools/cellctl/testdata/cellctl-shell-oracle.sh`, `tools/desk/cmd/cellctl/help/concepts.txt`,
`docs/cellctl.md`, `changelog/cellctl-peer-kind.md` (planned).

facts (freshness-checked 2026-12-03 @ 61cafde24b):

- **Kinds.** `kindValues` is `k8s`, `house`, `container`, `scrubbed` (`cell.go:29`); an absent
  `CELL_KIND` is `k8s` (`cell.go:506`). The cell's config home is always `home/.config/assay` (cell paths in this brief are relative to the cell directory)
  (`cell.go`, `c.Config`). The kind decides what that path is.
- **House.** `newHouse` links `home/.config/assay` to the operator's config home
  (`new.go:364`, `new.go:385`) and links the gh config and `.gitconfig` the same way.
  `checkHouse` requires the link: the row `config home linked to the operator's` passes only
  when the config home is the operator's (`check.go:464-466`). A house cell with a real config
  home fails its own check.
- **Scrubbed.** `newScrubbed` (`new.go:495`) makes a real config home at mode 0700 and a
  one-repo roster. `checkScrubbed` requires a real directory, regular 0600 key files that are not
  links, and a harness login under the cell home (`check.go:553-560`). `up` on a scrubbed cell
  refuses unless the cell is stopped and then boots only `Roles[0]` (`up.go:296-309`).
- **k8s with `DESKD=0`.** docs/cellctl.md recommends it for a second cell (line 84) and gives a
  hand-written recipe (lines 95-114). `cellctl cadence` dies `cadence is only defined for house
  cells` (`cadence.go:296`), and the `desk`/`up` cadence path dies `cadence currently requires a
  house cell` (`cadence.go:37`). `cellctl status` on a k8s cell that is not kube-selected dies
  `status is only defined for a scrubbed cell (kind=k8s)` (`status.go:54`). Per-session verify
  roots are house-only (`sessionroots.go:41`).
- **House gates.** 26 `c.Kind == "house"` / `!= "house"` / `case "house"` sites across 17 files in
  `tools/desk/cmd/cellctl/` (non-test): `up.go` 4, `desk.go` 4, `check.go` 3, `cadence.go` 2,
  `cell.go` 2, `up_converge.go` 2, and one each in `comms.go`, `comms_init.go`,
  `down_settle.go`, `new.go`, `reconcile.go`, `reset.go`, `sessionroots.go`, `set.go`,
  `status.go`. `cursor.go` and `rolesecret.go` test the kind in other forms.
- **How a desk verb finds credentials.** The roster is read only from `$HOME/.config/assay/roster.env`;
  exporting roster variables has no effect (`rosterconfig.go:1203`). `apps.env`, the App keys
  and the token cache are searched in `$ASSAY_CONFIG_HOME` first, then `$HOME/.config/assay`, and
  the token cache is written to the first (`confighome.go:39-45`). These environment variables win
  over the files: `<ROLE>_APP`, `<PREFIX>_APP_ID`, `<PREFIX>_INSTALL_ID` and
  `<PREFIX>_INSTALL_ID_<OWNER>`, `<PREFIX>_PEM`, `<PREFIX>_TOKEN`, the fixed-name
  `REVIEWER_*`/`VERIFIER_PEM`, and `GH_TOKEN`/`GH_ENTERPRISE_TOKEN`/`GITHUB_TOKEN` (docs/cellctl.md
  lines 129-157).
- **What a house window carries today.** The claude-arm window starts from the launching
  shell's whole environment (`launch.go:244`). `unsetRoleSecretEnv` strips only
  `ASSAY_ROLE_SECRET_*` (`deskkit/rolesecret.go:57`). The cell shim swaps `HOME` to the cell home
  for desk verbs on `PATH` and hands the operator's own gh login to `gh` children as
  `CELLCTL_GH_AMBIENT` (`deskkit/cellctlshim.go:27-44`). It leaves `ASSAY_CONFIG_HOME` and every
  identity variable above in place. A desk verb run by absolute path skips the shim and reads the
  operator's `HOME`. The codex arm sets `ASSAY_CONFIG_HOME` to the cell's config home
  (`codex_environment.go:49`) but points `GH_CONFIG_DIR` at the operator's gh config
  (`codex_environment.go:51`).
- **Helpers before the harness.** `deskHelperEnv` already scopes `HOME`, `USERPROFILE` and
  `ASSAY_CONFIG_HOME` to the cell for `deskwt role-init` and `deskd` custody
  (`helper_custody.go:12-25`).
- **Worktrees.** With `CELLCTL_DESKWT=1` (the default, `envkeys.go:92`) and `deskwt` on `PATH`,
  every kind creates the role worktree through `deskwt role-init` under a sanctioned prefix
  and links `<cell>/worktrees/<role>` to it (`launch.go:186-191`). Otherwise the launcher
  falls back to `git worktree add` under `<cell>/worktrees/` (`launch.go:193-196`), which is
  outside the prefixes that `deskdispatch` and `deskwt` accept
  (`deskdispatch/worktree.go:110-114`, `deskwt/deskwt.go:136-138`). A branch already checked
  out in another worktree is refused by `deskwt` (`deskwt/branchcollision.go:203-207`).
- **Kind change.** docs/cellctl.md line 79 says a kind change means a new cell directory. But
  `cellctl set --kind` exists and refuses only when the target kind's precondition is missing
  (docs/cellctl.md lines 1546-1550; `TestKindChangeNeedsPrecondition`).
- **Oracle.** `tools/cellctl/testdata/cellctl-shell-oracle.sh` models kinds: `KIND_VALUES`
  (line 1040), the `load_cell` kind case (lines 306-340), and `set` validation (line 1018).
  `TestShellOracleParity` (`oracle_parity_test.go:17`) runs it. `help/concepts.txt` and the
  oracle's header comment (line 205) still list `k8s|house|container` and omit `scrubbed`.
- `grep -rn -E 'func TestOwnIdentity|CELL_IDENTITY_HOME' tools/desk` exits 1.

single-point-of-failure: the deskkit marker check (Task 4), which decides whether a desk verb
may read the config home it resolved. The layers behind it: the window environment is built
without the operator's identity variables (Task 3), so a verb that got past the check still
finds no operator value to read; `cellctl check` refuses a cell whose config home is or reaches
the operator's (Task 2); and the cell's roster lists only the cell's repos, so a mint for a
repo outside it is refused by the roster gate that exists today.

design-fit:
  owner: cellctl (it owns cell kinds, scaffolds, checks and window environments); deskkit (it owns config-home resolution)
  contract: none (it extends the kind enum, the cell check and the window environment)
  retires: [the hand-written k8s `DESKD=0` recipe as the recommended second-cell path]
  weight: verbs +0, flags +0, kind values +1, config keys +0, window env keys +1 (the cell identity marker), refusal predicates +config-home-is-operator/marker-mismatch/identity-env-in-window/key-escapes-cell
  why-add: No existing kind gives every role, cadence and its own identities at once (Context). The house path already exists; the change is where it reads credentials.

## Read first

- docs/cellctl.md: "Choosing a cell kind" and "Launch from a shell that does not point
  elsewhere" (lines 75-174), the house and scrubbed scaffold sections, and the `set --kind`
  rules (lines 1546-1550).
- `tools/desk/cmd/cellctl/check.go`: `checkHouse` and `checkScrubbed`. The new kind's rows
  reuse scrubbed's custody rows and house's mechanics rows.
- `tools/desk/internal/deskkit/confighome.go` and `rosterconfig.go`: the two resolution
  planes the marker check has to cover.

## Human decision

A second cell on the same host needs every desk, cadence and status, the way a house cell runs,
while its desks act as the cell's own GitHub Apps. House cells read the operator's
credentials by design, and the other kinds each lack part of the house mechanics (Context).

What is not decided: is this a new kind, or a setting on `house`?

Options:
1. **A new kind, `peer` (recommended).** `CELL_KIND=peer` runs the house code path through one
   predicate. Scaffold, check, window environment and kind change are its own. A cellctl
   binary older than this change refuses the cell (`not a known kind`) and never launches it as
   a house cell under the operator's credentials. docs/cellctl.md gets one kind-table row.
   Cost: the 26 house gates go through one predicate, and the kind enum, oracle and help grow
   by one value.
2. **A setting on `house`, `CELL_IDENTITY=cell`.** Fewer changed lines. But a binary older than
   this change ignores or warns on the key, launches the cell as a plain house cell, and its
   desks then inherit the launching shell's identity variables. The kind table no longer says
   on its own whose credentials a cell reads.
3. **Hold.** Keep the hand-written k8s `DESKD=0` recipe and close #5877 for k8s cells only.
   The second cell still has no cadence or status.

Default if no answer: none. This blocks until answered. Nothing in this brief is built under
option 3, and a credential path is not opened by silence. If option 2 is chosen, replace
`CELL_KIND=peer` with `CELL_KIND=house` plus `CELL_IDENTITY=cell` throughout. The test names
are written to fit either option and do not change.

## Ground rules

- Authoring this brief implements nothing. Implementation is a draft PR on its own branch.
- No test touches a real credential, App, forge or the operator's own config home. Fixtures
  use a temporary operator home and a temporary cell, synthetic keys made with
  `crypto/rsa`, and an `httptest` forge reached through `GITHUB_API_URL`.
- House, scrubbed, k8s and container behaviour do not change. Every existing `TestNewHouse*`,
  `TestHouseCheck*`, `TestScrubbed*`, `TestCadence*` and `TestKindChange*` test passes
  unchanged.
- Never weaken a custody control: `unsetRoleSecretEnv`, the scrubbed allowlist (`env.go`),
  the shim's rule that desk verbs never see `CELLCTL_GH_AMBIENT` as `GH_TOKEN`, and the roster
  gate stay as they are. If a step needs one loosened, stop and report it.
- Stop at implemented; a non-implementer verifies.

## Task

1. **The kind and its predicate.** Add `peer` to `kindValues` (`cell.go`), the oracle's
   `KIND_VALUES` and `load_cell` case, the `CELL_KIND` key help (`envkeys.go`), and
   `help/concepts.txt`, fixing that file's missing `scrubbed` in the same edit. `peer` needs
   `CELL_ROOTS`, as `house` does (`loadCell`, `set.go`). Its `DESKD` defaults to `0`, as
   `house` does. `DESKD=1` turns on `deskd` under the existing `deskd` rules, with custody from
   `enterDeskCustody`. Add `func (c *Cell) houseMechanics() bool` (true for `house` and
   `peer`). Sort every house-kind site listed in Context into one of two classes, and
   list them in the PR body:
   - **Mechanics** (`up`, `down`, `desk`, `cadence`, `status`, `reset`, `reconcile`, comms,
     cursor, per-session verify roots, the session stamp, role leases): switch the site to the
     predicate.
   - **Custody** (`newHouse`, `checkHouse`, the house labels credential in `new.go`, `ghConfigRow`):
     leave the site house-only, and give `peer` its own arm in Tasks 2 and 3.

   A site that fits neither class stops the work and is reported.
2. **Scaffold: `cellctl new --kind peer`.** Write `cell.env` (`CELL_KIND=peer`, `CELL_ROOTS`,
   all five roles in `ROLES`, `DESKD=0`) and make these real directories at mode 0700, none of
   them a link: `home`, `home/.config`, `home/.config/assay` and `home/.config/gh`. Write a
   mode-0600 `roster.env` skeleton listing only the `CELL_ROOTS` repos, and a real
   `home/.gitconfig` with no `credential.helper`. Never read, copy or link the operator's config
   home, gh config or gitconfig. The README lists the hand steps: fill `apps.env`, and put each
   role's key in under both names (`<slug>.pem` and `<role>-app.pem`) as regular 0600 files or
   as links that resolve inside the cell directory. The harness login stays the operator's, as
   in house. Refuse a target directory that already exists.
3. **Check: `cellctl check` on a peer cell.** Reuse house's mechanics rows (roots, desk verbs,
   cockpit, run directory, deskd n/a when `DESKD=0`). Add these custody rows, each a MISS with
   its own text:
   - The config home is a real directory, not a link, at mode 0700. Its resolved path is not
     `os.SameFile` with the operator's config home (`realConfigHome`) and is not inside it.
   - `roster.env` is present, mode 0600, and parses (`deskroster repos --scope scan`).
   - `apps.env` is present. For every role in `ROLES`, each key name the desk verbs read
     resolves, after `EvalSymlinks`, to a regular 0600 file inside the cell directory.
   - `home/.config/gh` is a real directory that is not the operator's. `home/.gitconfig` sets
     no `credential.helper`.
   - The window environment, composed by the same function the launch uses (Task 3) from the
     shell `check` runs in, holds none of `ASSAY_CONFIG_HOME` (other than the cell's),
     `CELLCTL_OPERATOR_CONFIG_HOME`, `CELLCTL_GH_AMBIENT`, `GH_TOKEN`, `GH_ENTERPRISE_TOKEN`,
     `GITHUB_TOKEN`, or any name matching `_(APP|APP_ID|PEM|TOKEN|INSTALL_ID(_[A-Z0-9_]+)?)$`
     other than the harness-login keep-list. The row prints names only, never values. Shell
     variables that the composition strips are listed as stripped, not missed.
   - `CELLCTL_DESKWT` is not `0`, and `deskwt` is on the window's `PATH`, so role worktrees
     land under a sanctioned prefix.
4. **Window environment and the fail-closed marker.** For a peer cell, both the claude and codex
   arms compose the window from the launching shell with every name in Task 3's list removed.
   Then they set `ASSAY_CONFIG_HOME=home/.config/assay` and
   `GH_CONFIG_DIR=home/.config/gh`, plus a new marker,
   `ASSAY_CELL_IDENTITY_HOME=home/.config/assay`. The shim template for a peer cell does
   not read the operator's gh login, so `CELLCTL_GH_AMBIENT` is never set. A `gh` child that has
   no role credential fails instead of acting as the operator. The harness-login keep-list
   names the harness's own login variables, which the operator's sign-in needs. Those
   variables pass through, and the PR body lists them. In deskkit, add `CheckCellIdentityHome()`.
   Every resolver of the roster, `apps.env`, App keys and the token cache calls it before it
   reads anything. When the marker is set, the function refuses (`deskkit.Refused`,
   exit 4) unless both of these resolve, through `EvalSymlinks`, to the marker's path:
   `$HOME/.config/assay` and the head of the config search path. A verb run by
   absolute path, which skips the shim and reads the operator's `HOME`, therefore refuses. It
   does not mint as the operator. When the marker is unset, behaviour is unchanged.
5. **Parity with house.** `up` opens every role in `ROLES`. `down`, `cadence`, `status`,
   `reset`, `reconcile` and `desk` behave as on a house cell. The verify-desk window gets
   per-session verify roots. `cellctl status` prints per-role cadence status. The
   `[dry-run]`/`[launch]` lines print `kind=peer` and `identity=cell (home/.config/assay)`.
6. **Kind change.** `cellctl set <cell> --kind peer` is allowed from `k8s` (any `DESKD`) and from
   `scrubbed` when the config home is already a real directory holding `roster.env`, and
   `CELL_ROOTS` is in `cell.env` or given in the same call. A scrubbed cell keeps its `ROLES`
   line; widening it is a separate `set`. From `house` the change is refused: its config home is
   the operator's, and converting it would mean copying the operator's credentials. The refusal
   says to scaffold a new peer cell. Changing from `peer` to `house` is also refused, so a
   cell's own keys are never replaced by a link. Nothing is written on a refusal. docs/cellctl.md
   line 79 changes from "changing it later means building a new cell directory" to name these
   two allowed changes. The doc's k8s `DESKD=0` row stops being the second-cell recommendation
   and points to `peer`.
7. **Docs and changelog.** docs/cellctl.md gets a `peer` row in the kind table, a scaffold
   section, the check rows, the window-environment rule and the marker, and the kind-change
   rule. Add a changelog fragment.

## Interface contract

- `CELL_KIND=peer` and the marker `ASSAY_CELL_IDENTITY_HOME`. No new flag and no new cell key
  (option 1). Under option 2 there is one cell key, `CELL_IDENTITY=cell|operator`, with
  `operator` as the default, and no new kind.
- `CheckCellIdentityHome()` is the only gate that compares a resolved config home with the
  marker. Every credential resolver in deskkit calls it. A new resolver that does not call it is
  a review finding.
- The refusal text begins `refused: cell identity home` and names both paths. It never prints
  a value from the config home.

## Definition of Done

Every Verify row passes. A peer cell scaffolded on a host that also has a house cell starts all
five roles with `cellctl up`. Its desks mint as the cell's own Apps, and a desk verb run by
absolute path refuses. `cellctl check` names any identity variable the window would otherwise
have inherited. The house, scrubbed, k8s and container tests pass unchanged. docs/cellctl.md
describes the kind, its check and the kind change.

## Verify

All tests below are implementation deliverables (planned), not results claimed by this
authoring PR. Named tests must execute; zero matches or a skip fails independent
verification. The brief declares `sensitive-data: yes`, so every row is risk-bearing and
must fail on the implementation's base: rows 1 to 6 and 8 name tests this change adds, row 7 also greps an oracle
line this change adds, and row 9 greps documentation this change adds.

| # | Class | Env | Command | Expect |
|---|---|---|---|---|
| 1 | check | tree | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run '^TestOwnIdentityScaffold$' > "$o" 2>&1 && grep -F -- '--- PASS: TestOwnIdentityScaffold ' "$o")` | Named PASS (planned). `new --kind peer` writes `CELL_KIND=peer`, `CELL_ROOTS`, five roles and `DESKD=0`. The config home, gh config and `.gitconfig` are real files or directories with the stated modes, none of them a link and none `os.SameFile` with the operator fixture's. The roster lists only the roots' repos, and an existing target directory is refused. |
| 2 | check | tree | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run '^TestOwnIdentityCheckRows$' > "$o" 2>&1 && grep -F -- '--- PASS: TestOwnIdentityCheckRows ' "$o")` | Named PASS (planned). Each case MISSes with its own row: the config home linked to the operator's; a real config home that is a bind-style alias (`os.SameFile`) of the operator's; a key link escaping the cell directory; a key at 0644; a missing `roster.env` or `apps.env`; a gh config linked to the operator's; a `.gitconfig` with a credential helper; a composed window holding `REVIEWER_APP_ID`, `WORKER_PEM`, `GH_TOKEN` or a foreign `ASSAY_CONFIG_HOME` (the row text names the variable and never its value); `CELLCTL_DESKWT=0`. A complete fixture passes every row. |
| 3 | check | tree | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run '^TestOwnIdentityWindowEnvironment$' > "$o" 2>&1 && grep -F -- '--- PASS: TestOwnIdentityWindowEnvironment ' "$o")` | Named PASS (planned). For both the claude and codex arms, a launching shell that exports every identity name from Task 3 yields a window with none of them. In that window, `ASSAY_CONFIG_HOME`, `GH_CONFIG_DIR` and `ASSAY_CELL_IDENTITY_HOME` name the cell's paths, `CELLCTL_GH_AMBIENT` is unset, the generated shim does not read the operator's gh login, and the harness keep-list variables survive. A house cell's window is unchanged byte for byte. |
| 4 | check | tree | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && go -C tools/desk test -count=1 -v ./internal/deskkit/ -run '^TestCellIdentityHomeFailsClosed$' > "$o" 2>&1 && grep -F -- '--- PASS: TestCellIdentityHomeFailsClosed ' "$o")` | Named PASS (planned). With the marker set: the operator's `HOME` refuses (exit 4, text begins `refused: cell identity home`) before any file is read; a foreign `ASSAY_CONFIG_HOME` refuses; a config home linked to a path other than the marker's refuses; matching paths resolve. With the marker unset, resolution is identical to today. Every exported roster, `apps.env`, key and token-cache resolver is covered by a case. |
| 5 | check | tree | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run '^TestOwnIdentityHouseParity$' > "$o" 2>&1 && grep -F -- '--- PASS: TestOwnIdentityHouseParity ' "$o")` | Named PASS (planned). For each mechanics site from Task 1 (`up` opens all roles, `cadence`, `status`, `down`, `reset`, `reconcile`, `desk` leases, per-session verify roots), a peer cell takes the house branch, and each custody site takes its own branch. The dry-run line prints `kind=peer` and `identity=cell`. |
| 6 | check +flow | tree | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run '^TestOwnIdentityResolvesToCellApp$' > "$o" 2>&1 && grep -F -- '--- PASS: TestOwnIdentityResolvesToCellApp ' "$o")` | Named PASS (planned). The compiled cellctl scaffolds a peer cell beside a fixture operator config home that holds a different App. `desktoken worker-desk --repo example-org/example-repo` runs in the composed window against an `httptest` forge (`GITHUB_API_URL`). The JWT `iss` the forge receives is the cell App's id, never the operator App's, and the printed cache path is inside the cell's config home. The same verb run by absolute path with the operator's `HOME` refuses, and the forge receives no request. |
| 7 | check | tree | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run '^TestShellOracleParity$' > "$o" 2>&1 && grep -F -- '--- PASS: TestShellOracleParity ' "$o" && grep -n -F 'KIND_VALUES="k8s house container scrubbed peer"' tools/cellctl/testdata/cellctl-shell-oracle.sh)` | Named PASS, and the oracle line exists (both after this change). The oracle and the binary agree on `--kind peer` loading and on `set --kind peer` with and without `CELL_ROOTS`. |
| 8 | check | tree | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run '^TestOwnIdentityKindChange$' > "$o" 2>&1 && grep -F -- '--- PASS: TestOwnIdentityKindChange ' "$o")` | Named PASS (planned). The change from k8s and from scrubbed with a real config home succeeds. The change from house, and from peer back to house, is refused with no write and no backup. |
| 9 | check | tree | `grep -n -F 'CELL_KIND=peer' docs/cellctl.md && grep -n -F 'ASSAY_CELL_IDENTITY_HOME' docs/cellctl.md && grep -n -F 'scrubbed' tools/desk/cmd/cellctl/help/concepts.txt` | Each grep matches: the kind's documentation, the marker's documentation, and the corrected kind list in the help text. |

## Pre-mortem

- **A harness login rides an identity-shaped name.** Some harness sign-ins use a variable ending
  in `_TOKEN`. A blanket strip would sign the window out, and a blanket keep would let an App
  token through. The keep-list names exact variables, row 3 pins them, and the check row prints
  what was kept.
- **A verb run outside the window.** A process started with `env -i` loses the marker as well as
  the cell's `HOME`, and would then read the operator's config home. That is a deliberate scrub,
  and it is outside this brief. The roster gate still limits it to the operator's own repos.
- **The operator's gitconfig carries a credential helper.** House links that file. A peer cell
  writes its own, so a raw `git push` in a peer window gets no operator credential. Desk pushes
  go through the role's minted credential as they do now.
- **The design-approval gate wants a design record.** If dispatch refuses a sensitive-data brief
  that has no approved design record, the human's answer to the decision above is recorded as
  `DR-desk-containers-41` before dispatch, and this brief gains `design: DR-desk-containers-41`.
- **Open question for the implementer, not the human:** whether `CheckCellIdentityHome` also
  belongs in `deskd`'s in-process custody (`enterDeskCustody`). It sets the same paths, so the
  check should pass there. Add it if the custody path calls any resolver before it sets
  `ASSAY_CONFIG_HOME`.
