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
issues: [5877]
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
  resolves credentials) and a gap between them reads as success, (b) 26 kind gates across 15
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
- **House gates.** 26 `c.Kind == "house"` / `!= "house"` / `case "house"` sites across 15 files in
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
   `help/concepts.txt`, whose `CELL_KIND` line (line 74) gains both `scrubbed`, missing today, and
   `peer`. `peer` needs `CELL_ROOTS`, as `house` does (`loadCell`, `set.go`). Its `DESKD`
   defaults to `0`, as `house` does. `DESKD=1` turns on `deskd` under the existing `deskd` rules, with custody from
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
   `home/.gitconfig` (a regular file, not a link) whose `[credential]` section sets `helper =`
   to the empty value, which resets git's helper list. Never read, copy or link the operator's config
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
   - `home/.config/gh` is a real directory that is not the operator's. `home/.gitconfig` is a
     regular file, not a link, and sets the empty `credential.helper`. The composed window's
     effective git config, read outside any repository (`git config --list --show-origin` run
     with the composed environment), lists no file outside the cell and no non-empty
     `credential.helper`. Checking the file alone is not enough: the row reads what the window's
     git reads.
   - The window environment, composed by the same function the launch uses (Task 4) from the
     shell `check` runs in, holds none of `ASSAY_CONFIG_HOME` (other than the cell's),
     `CELLCTL_OPERATOR_CONFIG_HOME`, `CELLCTL_GH_AMBIENT`, `GH_TOKEN`, `GH_ENTERPRISE_TOKEN`,
     `GITHUB_TOKEN`, or any name matching `_(APP|APP_ID|PEM|TOKEN|INSTALL_ID(_[A-Z0-9_]+)?)$`
     other than the two keep-list names in Task 4. It also holds no inherited git, ssh or netrc
     variable from Task 4's list; the values Task 4 sets are the cell's. The row prints names
     only, never values. Shell variables that the composition strips are listed as stripped, not
     missed.
   - `CELLCTL_DESKWT` is not `0`, and `deskwt` is on the window's `PATH`, so role worktrees
     land under a sanctioned prefix.

   The custody rows are not only an on-demand report. Today `check` runs only from the `check`
   command (`cobra.go:582-590`). For a peer cell, `cellctl up` and `cellctl desk` run the same
   custody rows, from the same function, before they open any window, and refuse on any MISS.
   The refusal names the failing rows, and no window opens. A key or `.gitconfig` that someone
   swaps for a link after the scaffold is therefore caught at the next start, not only when an
   operator thinks to run `check`.
4. **Window environment and the fail-closed marker.** For a peer cell, both the claude and codex
   arms compose the window from the launching shell with every name in Task 3's list removed.
   Then they set `ASSAY_CONFIG_HOME=home/.config/assay` and
   `GH_CONFIG_DIR=home/.config/gh`, plus a new marker,
   `ASSAY_CELL_IDENTITY_HOME=home/.config/assay`. The shim template for a peer cell does
   not read the operator's gh login, so `CELLCTL_GH_AMBIENT` is never set. A `gh` child that has
   no role credential fails instead of acting as the operator.

   **The harness-login keep-list** has exactly two names, the only harness sign-in variables
   that match the strip pattern: `CLAUDE_CODE_OAUTH_TOKEN` and `ANTHROPIC_AUTH_TOKEN`. They pass
   through. The provider path already sets `ANTHROPIC_AUTH_TOKEN` itself after composition
   (`launch.go:354-360`). Harness keys that do not match the pattern, such as
   `ANTHROPIC_API_KEY`, `OPENAI_API_KEY` and `CODEX_API_KEY`, are not identity names here and
   are left as they are today. The keep-list never names a forge or App variable. No entry
   begins with `GH_`, `GITHUB_` or `GITLAB_`, and none ends in `_APP`, `_APP_ID`, `_PEM` or
   `_INSTALL_ID`. Adding a name to the list is a reviewed change.

   **Git, ssh and netrc.** The claude window runs under the operator's `HOME` so that the
   harness login works. The window environment is built from `os.Environ` (`launch.go:244`),
   and the shim swaps `HOME` only for desk verbs (`cellctlshim.go:32`). A raw `git` in the
   window would therefore read the operator's global and system git config, credential helpers,
   `.netrc` and ssh agent. On a stock macOS host, the system git config alone supplies the
   keychain credential helper, even with `HOME` and `XDG_CONFIG_HOME` pointed at an empty
   directory. So the composition also does the following.
   - It strips `SSH_AUTH_SOCK`, `SSH_AGENT_PID`, every name beginning `GIT_CONFIG` (`_GLOBAL`,
     `_SYSTEM`, `_NOSYSTEM`, `_COUNT`, `_KEY_<n>`, `_VALUE_<n>`, `_PARAMETERS`),
     `GIT_ASKPASS`, `SSH_ASKPASS`, `GIT_SSH`, `GIT_SSH_COMMAND`, `GIT_PROXY_COMMAND` and
     `NETRC`. `deskgit/exec.go:20-36` names these as execution and config-injection vectors.
   - It sets `GIT_CONFIG_GLOBAL=home/.gitconfig`, `GIT_CONFIG_NOSYSTEM=1`,
     `GIT_TERMINAL_PROMPT=0`, `NETRC=/dev/null`, and `GIT_SSH_COMMAND` to an ssh invocation
     that uses no agent and no default key, for example `ssh -F /dev/null -o IdentityAgent=none
     -o IdentitiesOnly=yes -o IdentityFile=/dev/null -o BatchMode=yes`. The implementer picks
     the exact flags, and the Verify row proves them. `deskwt/rolefetch.go:83-89` is the
     precedent for the git part. `GIT_CONFIG_GLOBAL` replaces both `~/.gitconfig` and
     `$XDG_CONFIG_HOME/git/config`. Repository and worktree config are still read, so a
     credential helper that `deskwt role-init` writes for the role keeps working.
   - It puts a `git` wrapper, written into the cell directory, first on the window's `PATH`.
     The wrapper runs the real git with `HOME` and `XDG_CONFIG_HOME` set to the cell home, so
     the `$HOME/.netrc` that git's HTTP layer can read comes from the cell.
   - It does not set `XDG_CONFIG_HOME` for the whole window. The cursor harness reads its config
     there (`cursorbundle/attribution.go:15-16`), and so does the writeguard shared-root sentinel
     (`writeguard/main.go:228-236`). The credential readers that would otherwise follow
     `XDG_CONFIG_HOME` are pinned directly: gh by `GH_CONFIG_DIR`, which wins over it
     (`homeresolve.go:281-287`), and git by `GIT_CONFIG_GLOBAL`.

   **What this boundary is.** The window still runs as the operator's OS user. Peer stops
   accidental use of the operator's credentials, and every desk verb fails closed. It is not
   isolation from a hostile process: a process that calls git by absolute path, reads the
   operator's files directly or talks to the keychain is out of reach here. That isolation
   comes from a per-role OS identity, which is desk-containers/40's scope. The PR body and
   docs/cellctl.md say so in those words.

   **The marker check.** In deskkit, add `CheckCellIdentityHome() error`. Every resolver of the
   roster, `apps.env`, App keys and the token cache calls it before it reads anything. The
   function returns an error and does not exit; a verb turns the error into `deskkit.Refused`
   (exit 4). When the marker is set, the function resolves three paths with
   `filepath.EvalSymlinks`: the marker's value, `$HOME/.config/assay`, and the head of the
   config search path. It then compares the resolved paths. It refuses unless the resolved
   `$HOME/.config/assay` and the resolved head of the search path each equal the resolved
   marker, and the resolved marker lies inside the cell directory. A marker that is itself a
   link to the cell's config home therefore passes, and one that links anywhere else refuses.
   A verb run by absolute path, which skips the shim and reads the operator's `HOME`, refuses.
   It does not mint as the operator. When the marker is unset, behaviour is unchanged.

   **Writeguard must not fail open.** The writeguard hook reads the roster (its callout path,
   `writeguard/main.go:20-22` and `:160-162`, and the config echo at `:72`). It runs under the
   harness's operator `HOME`, not through the shim. Its error path allows the call
   (`main.go:77-81`), and a hook exit other than a deny does not block. The hook blocks with a
   JSON deny on exit 0, because `go run` does not pass exit 2 through (`main.go:43-47`). So a
   marker refusal inside writeguard would switch the guard off in every peer window. When the
   marker is set, writeguard reads the roster from the resolved marker directory through the
   marker-aware resolver, not from `$HOME`. It applies the same resolve-and-compare rule,
   checking the marker against `ASSAY_CONFIG_HOME` in place of `$HOME`. If that check refuses,
   writeguard returns a deny decision for every call it evaluates, with a reason that begins
   `refused: cell identity home`. It never returns an exit-4 or error path that the harness
   would treat as an allow.
5. **Parity with house.** `up` opens every role in `ROLES`. `down`, `cadence`, `status`,
   `reset`, `reconcile` and `desk` behave as on a house cell. The verify-desk window gets
   per-session verify roots. `cellctl status` prints per-role cadence status. The
   `[dry-run]`/`[launch]` lines print `kind=peer` and `identity=cell (home/.config/assay)`.
6. **Kind change.** `cellctl set <cell> --kind peer` is allowed from `k8s` (any `DESKD`) and from
   `scrubbed` only when the cell already passes every custody row in Task 3 as it stands on
   disk. That means: the config home is a real directory holding `roster.env` and `apps.env`;
   no key, and no other entry in the config home, resolves into the operator's config home;
   `home/.gitconfig` is a regular file with the empty `credential.helper`, not a link; and
   `CELL_ROOTS` is in `cell.env` or given in the same call. The k8s scaffold does not meet
   this by default. It links the operator's `.gitconfig` into the cell (`new.go:150`), and its
   README tells the operator to add one `<role>-app.pem` link per role into the real config
   home (`new.go:246-247`). So a k8s cell refuses until those links are replaced by the cell's
   own files. The refusal runs the same custody function as `check`, names each failing row,
   and writes nothing. A scrubbed cell keeps its `ROLES` line; widening it is a separate `set`. From `house` the change is refused: its config home is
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
  marker. Every credential resolver in deskkit calls it, and writeguard calls it when the marker
  is set, turning a refusal into a deny. A new resolver or hook that does not call it is a
  review finding.
- The refusal text begins `refused: cell identity home` and names both paths. It never prints
  a value from the config home.

## Definition of Done

Every Verify row passes. A peer cell scaffolded on a host that also has a house cell starts all
five roles with `cellctl up`. Its desks mint as the cell's own Apps, and a desk verb run by
absolute path refuses. A raw `git credential fill` or ssh probe in the window gets no operator
credential, and writeguard denies rather than allows when the marker check fails. `cellctl check`
names any identity variable the window would otherwise have inherited, and `up` and `desk`
refuse a cell that fails a custody row. The house, scrubbed, k8s and container tests pass unchanged. docs/cellctl.md
describes the kind, its check and the kind change.

## Verify

All tests below are implementation deliverables (planned), not results claimed by this
authoring PR. Named tests must execute; zero matches or a skip fails independent
verification. The brief declares `sensitive-data: yes`, so every row is risk-bearing and
must fail on the implementation's base: rows 1 to 6, 8 and 10 to 12 name tests this change
adds, row 7 also greps an oracle line this change adds, and row 9 greps documentation and a
help line this change adds.

| # | Class | Env | Command | Expect |
|---|---|---|---|---|
| 1 | check | tree | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run '^TestOwnIdentityScaffold$' > "$o" 2>&1 && grep -F -- '--- PASS: TestOwnIdentityScaffold ' "$o")` | Named PASS (planned). `new --kind peer` writes `CELL_KIND=peer`, `CELL_ROOTS`, five roles and `DESKD=0`. The config home, gh config and `.gitconfig` are real files or directories with the stated modes, none of them a link and none `os.SameFile` with the operator fixture's. The roster lists only the roots' repos, and an existing target directory is refused. |
| 2 | check | tree | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run '^TestOwnIdentityCheckRows$' > "$o" 2>&1 && grep -F -- '--- PASS: TestOwnIdentityCheckRows ' "$o")` | Named PASS (planned). Each case MISSes with its own row: the config home linked to the operator's; a real config home that is a bind-style alias (`os.SameFile`) of the operator's; a key link escaping the cell directory; a key at 0644; a missing `roster.env` or `apps.env`; a gh config linked to the operator's; a `.gitconfig` that is a link, or that sets a non-empty credential helper; a composed window whose effective git config (`git config --list --show-origin`, outside any repository) names a file outside the cell, given a launching shell that exports `GIT_CONFIG_COUNT`, `GIT_CONFIG_KEY_0` and `GIT_CONFIG_VALUE_0` setting a helper (the row reads the effective config, not only the file); a composed window holding `REVIEWER_APP_ID`, `WORKER_PEM`, `GH_TOKEN` or a foreign `ASSAY_CONFIG_HOME` (the row text names the variable and never its value); `CELLCTL_DESKWT=0`. A complete fixture passes every row. |
| 3 | check | tree | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run '^TestOwnIdentityWindowEnvironment$' > "$o" 2>&1 && grep -F -- '--- PASS: TestOwnIdentityWindowEnvironment ' "$o")` | Named PASS (planned). For both the claude and codex arms, a launching shell that exports every identity name from Task 3 yields a window with none of them. In that window, `ASSAY_CONFIG_HOME`, `GH_CONFIG_DIR` and `ASSAY_CELL_IDENTITY_HOME` name the cell's paths, `CELLCTL_GH_AMBIENT` is unset, the generated shim does not read the operator's gh login, and the harness keep-list variables survive. The keep-list is exactly `CLAUDE_CODE_OAUTH_TOKEN` and `ANTHROPIC_AUTH_TOKEN`; the test fails if any entry begins `GH_`, `GITHUB_` or `GITLAB_`, or ends in `_APP`, `_APP_ID`, `_PEM` or `_INSTALL_ID`. Every git, ssh and netrc name from Task 4's strip list, exported in the launching shell, is absent or carries the cell's value: `GIT_CONFIG_GLOBAL` is `home/.gitconfig`, `GIT_CONFIG_NOSYSTEM` is `1`, `NETRC` is `/dev/null`, `GIT_SSH_COMMAND` is the pinned command, the cell's `git` wrapper is first on `PATH`, and `XDG_CONFIG_HOME` is not set by the composition. A house cell's window is unchanged byte for byte. |
| 4 | check | tree | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && go -C tools/desk test -count=1 -v ./internal/deskkit/ -run '^TestCellIdentityHomeFailsClosed$' > "$o" 2>&1 && grep -F -- '--- PASS: TestCellIdentityHomeFailsClosed ' "$o")` | Named PASS (planned). With the marker set: the operator's `HOME` refuses (exit 4, text begins `refused: cell identity home`) before any file is read; a foreign `ASSAY_CONFIG_HOME` refuses; a config home linked to a path other than the marker's refuses; matching paths resolve. A marker whose value is itself a link to the cell's config home passes, and a marker that links to the operator's config home, or to any path outside the cell directory, refuses even when `$HOME/.config/assay` resolves to the same place. The function returns an error and never exits. With the marker unset, resolution is identical to today. Every exported roster, `apps.env`, key and token-cache resolver is covered by a case. |
| 5 | check | tree | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run '^TestOwnIdentityHouseParity$' > "$o" 2>&1 && grep -F -- '--- PASS: TestOwnIdentityHouseParity ' "$o")` | Named PASS (planned). For each mechanics site from Task 1 (`up` opens all roles, `cadence`, `status`, `down`, `reset`, `reconcile`, `desk` leases, per-session verify roots), a peer cell takes the house branch, and each custody site takes its own branch. The dry-run line prints `kind=peer` and `identity=cell`. |
| 6 | check +flow | tree | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run '^TestOwnIdentityResolvesToCellApp$' > "$o" 2>&1 && grep -F -- '--- PASS: TestOwnIdentityResolvesToCellApp ' "$o")` | Named PASS (planned). The compiled cellctl scaffolds a peer cell beside a fixture operator config home that holds a different App. `desktoken worker-desk --repo example-org/example-repo` runs in the composed window against an `httptest` forge (`GITHUB_API_URL`). The JWT `iss` the forge receives is the cell App's id, never the operator App's, and the printed cache path is inside the cell's config home. The same verb run by absolute path with the operator's `HOME` refuses, and the forge receives no request. |
| 7 | check | tree | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run '^TestShellOracleParity$' > "$o" 2>&1 && grep -F -- '--- PASS: TestShellOracleParity ' "$o" && grep -n -F 'KIND_VALUES="k8s house container scrubbed peer"' tools/cellctl/testdata/cellctl-shell-oracle.sh)` | Named PASS, and the oracle line exists (both after this change). The oracle and the binary agree on `--kind peer` loading and on `set --kind peer` with and without `CELL_ROOTS`. |
| 8 | check | tree | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run '^TestOwnIdentityKindChange$' > "$o" 2>&1 && grep -F -- '--- PASS: TestOwnIdentityKindChange ' "$o")` | Named PASS (planned). The change from k8s and from scrubbed succeeds when the cell passes every custody row. A k8s cell as the k8s scaffold leaves it, with a `.gitconfig` link to the operator fixture's and a `<role>-app.pem` link into the operator fixture's config home, refuses `set --kind peer`; the refusal names both rows and nothing is written. The change from house, and from peer back to house, is refused with no write and no backup. |
| 9 | check | tree | `grep -n -F 'CELL_KIND=peer' docs/cellctl.md && grep -n -F 'ASSAY_CELL_IDENTITY_HOME' docs/cellctl.md && grep -n -E 'CELL_KIND=.*scrubbed.*peer' tools/desk/cmd/cellctl/help/concepts.txt` | Each grep matches: the kind's documentation, the marker's documentation, and the help text's kind line naming both `scrubbed` and `peer`. None matches on base, where that help line reads `k8s`, `house` and `container` only. |
| 10 | check +flow | tree | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run '^TestOwnIdentityRawGitNoOperatorCredential$' > "$o" 2>&1 && grep -F -- '--- PASS: TestOwnIdentityRawGitNoOperatorCredential ' "$o")` | Named PASS (planned). The launching shell holds a fixture operator `HOME` whose `.gitconfig` and `XDG_CONFIG_HOME/git/config` name a fixture credential helper (a script that prints a password and leaves a marker file when run), a fixture `.netrc`, a `GIT_CONFIG_COUNT` injection of the same helper, `GIT_CONFIG_SYSTEM` naming a system-level fixture with the same helper, and `SSH_AUTH_SOCK` naming a fixture agent socket. In the composed peer window, run from a directory outside any repository: `git credential fill` for an https host returns no password and the helper's marker file is never created; the same holds with `GIT_CONFIG_SYSTEM` re-added after composition, which proves `GIT_CONFIG_NOSYSTEM=1` covers the system file; `git config --list --show-origin` names only the cell's `.gitconfig`; `ssh-add -l` exits 2 (no agent); and `ssh -G example.invalid` under the window's `GIT_SSH_COMMAND` prints `identityagent none` and no identity file other than `/dev/null`. |
| 11 | check | tree | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && go -C tools/desk test -count=1 -v ./cmd/writeguard/ -run '^TestWriteguardFailsClosedOnCellIdentityRefusal$' > "$o" 2>&1 && grep -F -- '--- PASS: TestWriteguardFailsClosedOnCellIdentityRefusal ' "$o")` | Named PASS (planned). With the marker set and the operator fixture's `HOME`, writeguard reads the callout from the cell's roster, not the operator fixture's. With the marker set and the check failing (marker linked outside the cell, or `ASSAY_CONFIG_HOME` not equal to it), a write the guard evaluates returns a JSON deny on exit 0 whose reason begins `refused: cell identity home`; the test fails if the hook allows the call, exits 4 or prints no decision. With the marker unset, decisions are identical to today. |
| 12 | check | tree | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run '^TestOwnIdentityUpRefusesBrokenCustody$' > "$o" 2>&1 && grep -F -- '--- PASS: TestOwnIdentityUpRefusesBrokenCustody ' "$o")` | Named PASS (planned). A scaffolded peer cell that passes `check` is then given a planted link (a role key linked into the operator fixture's config home, then separately a `.gitconfig` linked to the operator fixture's). For each, `cellctl up` and `cellctl desk` refuse before any window opens, name the failing custody row, and launch nothing (no `[dry-run]` or `[launch]` line is printed). Restoring the real file lets both start. |

## Pre-mortem

- **A harness login rides an identity-shaped name.** Some harness sign-ins use a variable ending
  in `_TOKEN`. A blanket strip would sign the window out, and a blanket keep would let an App
  token through. The keep-list names exact variables, row 3 pins them, and the check row prints
  what was kept.
- **A verb run outside the window.** A process started with `env -i` loses the marker as well as
  the cell's `HOME`, and would then read the operator's config home. That is a deliberate scrub,
  and it is outside this brief. The roster gate still limits it to the operator's own repos.
- **The operator's git, ssh and netrc credentials.** The window keeps the operator's `HOME`
  for the harness login, so writing the cell's own `.gitconfig` is not enough on its own: git
  would still read the operator's global and system config, and ssh the operator's agent.
  Task 4 pins `GIT_CONFIG_GLOBAL` to the cell's file, sets `GIT_CONFIG_NOSYSTEM=1`, empties
  the credential helper list, strips the agent socket and the git and ssh override variables,
  and fronts git with a wrapper that uses the cell's `HOME`. Row 10 proves a raw
  `git credential fill` and an ssh probe in the composed window get no operator credential.
  What remains is a process that deliberately bypasses the window's environment, for example
  git by absolute path reading the operator's `.netrc`, or a direct keychain read. That is the
  same-OS-user limit stated in Task 4. Peer prevents accidental use, and every desk verb fails
  closed; hostile-process isolation is desk-containers/40's per-role OS identity. Desk pushes
  go through the role's minted credential as they do now.
- **A k8s cell carries links into the operator's config.** The k8s scaffold links the
  operator's `.gitconfig` and asks for key links into the real config home. Task 6 refuses the
  kind change until those are the cell's own files, and Task 3 makes `up` and `desk` re-run
  the custody rows at every start, so a link planted later stops the cell (rows 8 and 12).
- **The marker check switches writeguard off.** Writeguard runs under the operator's `HOME`
  and fails open on error. Task 4 has it read the cell's roster through the marker and deny on
  a refusal, and row 11 fails if the hook allows the call or exits without a decision.
- **The design-approval gate wants a design record.** If dispatch refuses a sensitive-data brief
  that has no approved design record, the human's answer to the decision above is recorded as
  `DR-desk-containers-41` before dispatch, and this brief gains `design: DR-desk-containers-41`.
- **Open question for the implementer, not the human:** whether `CheckCellIdentityHome` also
  belongs in `deskd`'s in-process custody (`enterDeskCustody`). It sets the same paths, so the
  check should pass there. Add it if the custody path calls any resolver before it sets
  `ASSAY_CONFIG_HOME`.
