# `cellctl` — running one Assay cell on a laptop

For opt-in stable Go caches and disk budgets, see [Managed Go caches](cellctl-go-cache.md).

`topology.yaml` (see `docs/adopting-assay.md` §5) says what a **cell** *is*: one lead plus its agent
fleet, accountable for its own repo set. This document is the other half — how that cell **runs** on
one machine: a persistent `deskd`, one window per desk role, and each of those windows resolving the
cell's own roster and App keys rather than the operator's.

`cellctl` is a Go program (`tools/desk/cmd/cellctl`) that does it; releases ship it inside the
desk-tools tarball (see [Install](#install)). It exists because doing it by hand is a dozen steps
with three sharp edges (a harness login that vanishes when `HOME` is swapped, four windows racing
on one `.git`, a tmux window name that has to match what `down` looks for), and a tool is the only
place those stay fixed. The bash script it was ported from is kept in the tree only as a test
fixture, `tools/cellctl/testdata/cellctl-shell-oracle.sh` — the oracle the Go program is proved
against, never the launcher (see [Parity with the shell oracle](#parity-with-the-shell-oracle)).

`cellctl` is **optional**, in the same sense as the desk-tools binaries: it automates a pipeline you
can also stand up by hand. Nothing else in Assay depends on it.

For local messages between desk roles, see [Host desk communications](cellctl-comms.md).

The command line is Cobra commands with scoped settings resolution: the generated
[command reference](cellctl-cli-reference.md) lists every verb and flag, and the
[compatibility table](cellctl-cli-compat.md) lists every way the surface differs from the earlier
hand-written parser. `cellctl --help`, `cellctl <verb> --help` and `--version` read no cell, no
credential and no roster.

For an existing container deployment, the **container** kind provides registration and lifecycle
delegation instead of host worktrees and credential symlinks. See [Container cells](#container-cells).
For a harness that must run on the host but must NOT inherit the launching shell's credentials, the
**scrubbed** kind composes a fully isolated environment instead. See
[Scrubbed cells](#scrubbed-cells----kind-scrubbed).

---

## What a cell is, on a laptop

One directory. Everything the cell needs is under it, except the private keys, which stay in the
operator's config home and are reached by symlink.

```
<cells-root>/<cell>/
  cell.env             the per-cell variables (written by `cellctl new`)
  cells-<cell>.yaml    this cell's slice of cells.yaml — and nothing else
  home/                the CELL config-home (see below)
    .config/assay/
      roster.env       THIS cell's trust roster and repo sets
      apps.env         THIS cell's App ids
      <role>-app.pem   symlinks into the operator's real config home
    .config/gh         symlink to the operator's real gh config
    .gitconfig         symlink to the operator's real gitconfig
  bin/                 deskd + deskcli for this cell
  index/               the persistent deskd index (survives restarts)
  worktrees/<role>/    one worktree per role, merged up to origin/main at every boot
  shim/                generated — every desk verb wrapped to run with HOME=<cell>/home
```

That is the **k8s** kind — a full cell with its own `deskd`, roster and App keys. A **house** cell
(`--kind house`, below) is the same shape minus what it does not need: `home/.config/assay` is one
symlink to the operator's real config home, there is no `cells-<cell>.yaml`, `bin/` or `index/`
unless `DESKD=1`, and `cell.env` carries the stream-root map (`CELL_ROOTS`).

The **cells root** defaults to `${CELLS_ROOT:-${XDG_DATA_HOME:-$HOME/.local/share}/assay/cells}`.
The **desk-tools bindir** the shims wrap defaults to `${DESK_TOOLS_BIN:-/opt/desk-tools/bin}` — the
path the pinned desk-tools tarball installs to (`docs/adopting-assay.md`, PRIMITIVE:
`install-desk-tools`). The **operator's real config home**, which the App-key symlinks point into, is
`${ASSAY_CONFIG_HOME:-$HOME/.config/assay}`. Override any of the three in the environment, with one
exception: a scrubbed cell takes `DESK_TOOLS_BIN` from its `cell.env` or the machine-wide
`defaults.env` only (see [The composed environment](#the-composed-environment)).

Running two cells on one laptop is two directories under the cells root, each with its own roster,
its own Apps, its own `deskd` port, and its own tmux session. They share nothing but the binaries.

---

## Choosing a cell kind

Pick the kind before `cellctl new`. Only the operator can make this choice, so a session setting up
a cell asks rather than picking one. The kind decides whose roster the desks read and how many desks
can run at once. Changing it later means building a new cell directory, with two exceptions: a
`k8s` or `scrubbed` cell can become `peer` with `cellctl set <cell> --kind peer` once it passes
every peer custody row, and nothing else changes into or out of `peer` (see
[Peer cells](#peer-cells----kind-peer)).

| The operator wants | Kind | Roster and Apps | Desks at once |
|---|---|---|---|
| Their own desks on the repos already in `~/.config/assay` | `house` | the operator's, by symlink | all roles |
| A second cell beside the house cell: another repo set, its own roster and Apps, every desk running | `peer` — **recommended for a second cell** | the cell's own, in a real `home/.config/assay` inside the cell; the window strips the launching shell's identity variables and `check`, `up` and `desk` refuse a cell that fails a custody row | all roles |
| The same, without the peer custody rows | `k8s` with `DESKD=0` — use `peer` instead | the cell's own, in the cell directory's `home/.config/assay`, only when launched from a shell that does not point elsewhere (see below) | all roles |
| A cell that serves cross-org reads through a persistent `deskd` | `k8s` (`DESKD` unset or `1`) | the cell's own, only when launched from a shell that does not point elsewhere (see below) | all roles |
| A harness that must inherit nothing from the launching shell | `scrubbed` | the cell's own, one repo only | **one role** |
| An existing container deployment | `container` | the container's | one via `up` (the-desk); other roles by explicit `cellctl desk` |

Two points are easy to miss:

- **A scrubbed cell runs one desk.** It is single-occupancy by construction (see
  [The session lock](#the-session-lock--two-independent-layers)). `cellctl up` on a scrubbed cell
  starts only the first entry in `ROLES`. Choose it when isolation matters more than a parallel desk
  pool, and say so to the operator when you choose it.
- **`k8s` with `DESKD=0` is written by hand today.** `cellctl new --kind peer` scaffolds the same
  shape with the custody rows; prefer it. `cellctl new --kind k8s` requires the deskd App
  PEM and `--orgs`. To get the no-deskd shape, write the directory from
  [What a cell is, on a laptop](#what-a-cell-is-on-a-laptop) without `bin/` and `index/`. Create
  `home`, `home/.config` and `home/.config/assay` mode 0700, as `cellctl new` does: that directory
  holds the roster, `apps.env`, the key links and the token cache. Give `cell.env` these lines:

  ```bash
  CELL=<cell>
  CELL_KIND=k8s
  CELL_FORGE=github
  CELL_REPO=<checkout>
  CELL_ROOTS=<owner>/<repo>=<checkout>
  CELLS_CONFIG=<cells-root>/<cell>/cells-<cell>.yaml
  ROLES="the-desk review-desk verify-desk intake-desk worker-desk"
  DESKD=0
  ```

  Fill `home/.config/assay/roster.env` and `apps.env` for this cell's repos and Apps only (see the
  hand steps under `cellctl new`). `cellctl check <cell>` reports the deskd App key and `--orgs`
  rows as `n/a` when `DESKD=0`.

**Key file names.** The desk verbs do not all find a key the same way. `desktoken`, and the verbs
that mint through it, read one key file per role: `<app-name>.pem`, where `<app-name>` is the
role's `<ROLE>_APP` binding (the environment first, then `apps.env`) and defaults to `<role>-app`.
A `<PREFIX>_PEM` environment variable naming a key path takes precedence over the file; `<PREFIX>`
is the App name upper-cased, `-` as `_`, any trailing `_APP` dropped, so `<ROLE>_PEM` for the
default name. Some verbs read a fixed, role-named key whatever the binding: `deskpost` mints the
reviewer from `REVIEWER_PEM`, else `reviewer-app.pem`, and the verifier signing verbs
(`deskverdict`, `verifyloop`) read `VERIFIER_PEM`, else `verifier-app.pem`. So a role that
`apps.env` binds to an App by its slug needs its one key file under both names: `<slug>.pem` for
`desktoken`, and `<role>-app.pem` for the fixed-name verbs. A cell that carries only one of the two
fails the other lookup (`private key not found` from `desktoken`, `cannot read reviewer App key`
from `deskpost`).

**Launch from a shell that does not point elsewhere.** This applies to every `k8s` cell, with or
without `deskd`. A host launch builds each role window's environment from the launching shell; with
the default shim-based harnesses the shim swaps only `HOME`, so every other variable the shell
exports reaches the desk verbs. (A `codex` harness sets `ASSAY_CONFIG_HOME` to the cell's config
for its command subprocesses, but resets none of the other variables below.) The roster is always
read from `$HOME/.config/assay`, so it is the cell's. The App credentials are not, because the
resolvers read these variables ahead of the cell's own `apps.env` and key files:

- `ASSAY_CONFIG_HOME`: searched before `$HOME/.config/assay` for `apps.env`, the App keys and the
  token cache, and the token cache is written to the first of those.
- `<ROLE>_APP`: read from the environment before `apps.env`. It picks the App name a role mints as,
  and so the `<PREFIX>` of every variable below.
- `<PREFIX>_APP_ID`: read from the environment before `apps.env`.
- `<PREFIX>_INSTALL_ID`: read from the environment only; when it is unset, `desktoken` looks the
  installation up on the forge.
- `<PREFIX>_PEM`: a key path that takes precedence over `<app-name>.pem`.
- The role-keyed `<ROLE>_APP_ID`, `<ROLE>_INSTALL_ID` (or the per-owner
  `<ROLE>_INSTALL_ID_<OWNER>`) and `<ROLE>_PEM` that the fixed-name verbs read whatever the
  binding: `deskpost` reads `REVIEWER_APP_ID` and the install ids from the environment before
  `apps.env`, and `REVIEWER_PEM` from the environment; the verifier signing verbs read
  `VERIFIER_PEM` from the environment.
- `<PREFIX>_TOKEN`: a token-cache path. A cached token there that is still inside the reuse window
  is handed out as the role's token without checking which App minted it; a stale one is replaced
  by a fresh mint written to that path.
- `GH_TOKEN`, `GITHUB_TOKEN` and `GH_ENTERPRISE_TOKEN`: the shim passes an explicit one through
  untouched. A verb that mints its own role token honours an inherited `GH_TOKEN` only once it is
  shown to be the role's App, but a `gh` child uses these as is, and so do `deskadvisory` and
  `deskclaim-ref` run without `--token-file`.

So a launching shell that exports any of these for another cell or config home makes this cell's
desks read this cell's roster but mint as, or reuse the cached token of, another App. Run
`cellctl check`, `desk` and `up` for this cell from a shell that exports none of them, or only
values that point at this cell's own `home/.config/assay` and Apps. On a `k8s` cell `cellctl check`
does not test this (#5877). A `peer` cell strips these names from every window and its `check` row
names any the launching shell holds (see [Peer cells](#peer-cells----kind-peer)).

Before the first `up`, prove each role in the environment its window will get. In the shell you will
launch from, first confirm that none of the variables above is set for anything but this cell:
`printenv ASSAY_CONFIG_HOME` prints nothing or this cell's `home/.config/assay`, and
`env | cut -d= -f1 | grep -E '_(APP|APP_ID|PEM|TOKEN|INSTALL_ID(_[A-Z0-9_]+)?)$'` (names only, so
no token is printed; it also matches `GH_TOKEN`, `GITHUB_TOKEN`, `GH_ENTERPRISE_TOKEN` and the
per-owner install ids) lists no variable that belongs to another cell or App.
Then run `desktoken --no-rotate <role> --repo <owner>/<repo>` with only `HOME` set to the cell's `home`
directory, leaving the rest of that shell's environment as it is. Do not set or clear any of these
variables for the proof alone: a proof run in an environment the desks never get passes even when
the launch reads another cell's credentials. A successful `desktoken` run shows that a key was
found and a token minted, not whose key it was, so the environment check is the step that tests
isolation.

---

## Why the session keeps the real `HOME`

This section applies to the **house** and **k8s** host launch paths. A container launcher assigns
the harness its own container home and supplies that environment's authentication separately.

This is the one design rule worth reading before anything else, because getting it wrong looks like a
harness bug rather than a configuration mistake.

The obvious way to give a cell its own identity is to run the whole agent session with
`HOME=<cell>/home`. **Do not.** The harness keys its login credentials, installed plugins and memory
by `HOME`; move `HOME` and the session comes up logged out, with no plugins, in a cell directory that
has none of that — and the failure presents as "it asked me to log in again", not as "the cell home
is wrong".

What actually needs the cell's config-home is much smaller: the **desk verbs**, which read
`$HOME/.config/assay/roster.env` for the trust roster and the App bindings. So `cellctl` generates a
`shim/` directory holding one wrapper per desk-tools binary —

```bash
#!/usr/bin/env bash
exec env HOME="<cell>/home" "/opt/desk-tools/bin/deskboard" "$@"
```

— and puts `shim/` **first** on the session's `PATH`. The session keeps the operator's real `HOME`
and `CLAUDE_CONFIG_DIR`; every desk verb it invokes resolves the cell's roster and the cell's Apps.
The split is exact: identity for the tools that write, the operator's own environment for the harness
that hosts them.

The entries of the cell's own `bin/` are linked into `shim/` too, except `deskd` and `deskcli`: they
are no desk tools, and `deskboot`'s `binary-pin` step starts no desk while `shim/` holds a program
that is not a pinned one. The files stay in `bin/`, where `cellctl deskd` runs `deskd`
directly. A cell launched by an earlier release still has the links; `cellctl check` names each with
the `rm` command that ends it, to be run once. A launch that writes the shims (any but a Codex one)
names them too, and what it left out. A scrubbed cell's `bin/` is linked whole.

For Codex command subprocesses, `cellctl` composes the cell `HOME`, `USERPROFILE`
and `ASSAY_CONFIG_HOME` directly. It first records the independently resolved
operator config path in `CELLCTL_OPERATOR_CONFIG_HOME`; nested launches preserve
that context. This is automatic launch metadata, not a replacement for the
active roster override. Existing config aliases are resolved before composition;
missing inputs remain missing and fail preflight. Operator Claude configuration,
including an explicit positional override, is preserved for policy rechecks.
When the composing environment is already cell-scoped, nothing is recorded:
the context stays unset and the house check refuses, rather than accepting
whatever the cell link points at. A config candidate is cell-scoped when the
path, taken as written and resolved one element at a time as the OS resolves
it, passes through a cell's config link (whatever the stored spelling of each
link: absolute, relative, a trailing separator or dot element; and a parent
element after a link applies to the resolved path, whether it sits in the path
itself or in a link's stored target) or lies inside a cell home,
including one that does not exist yet. "A cell" is this cell or any sibling
under the same cells root. A path that cannot be resolved to the end (too many
links, an unreadable element) counts as cell-scoped. The house check applies the
same test to its expected target, so a config override that is an alias of the
cell link is refused even when the link points at the right place: the link
compared with itself establishes nothing.

Only `cellctl` consumes this context: the operator-config resolver serves the
common operator-directory check, the house config-link check, and configuration
paths used by `new`/`new --kind house`; Codex composition carries it onward.
Desk tools still read the cell's `ASSAY_CONFIG_HOME`. The house check requires the
link, the active config and the independent operator target to agree; comparing
the same named symlink to itself cannot establish that identity. Relative config
links and distinct aliases of the same resource remain valid. Scrubbed and
container launch paths keep their separate config contracts.

The shims are regenerated on every `cellctl desk`, so installing a new desk-tools release picks up
automatically.

---

## Install

`cellctl` ships inside `desk-tools-<platform>.tar.gz` (#850) — the same tarball, on the same
`checksums.txt`-pinned channel, as every other desk-tools binary; the `install-desk-tools`
PRIMITIVE (`docs/adopting-assay.md`) and `deskinstall` both extract it onto your bindir alongside
the rest, no extra step. It is a Go program (`tools/desk/cmd/cellctl`), cross-compiled PER
PLATFORM like every other desk verb, so each platform's tarball carries its own build.
`make desk-install` in this repo installs it too, from the same `desk-build` output.

The filename inside the tarball is unchanged, so the from-tarball line still reads:

```bash
install -m 0755 ./cellctl ~/.local/bin/cellctl                 # from an extracted release tarball
# or, from a checkout of this repo (needs a Go toolchain):
cd tools/desk && go build -o ~/.local/bin/cellctl ./cmd/cellctl
```

`cellctl` needs `git` and `tmux` (the default cockpit) on `PATH` — `cellctl check` reports each
one. A checkout build needs a Go toolchain; a tarball install does not.

A packaged copy reports the umbrella release tag it shipped at via `cellctl --version` (or
`cellctl version`) — the same contract `statusgen --version` uses, so a stale copy is detectable.
The tag is stamped at link time (`-ldflags -X main.cellctlVersion=<tag>`) exactly as every other
desk binary's is. A plain source build carries no tag and reports `dev-<commit>` instead — the
first 12 hex characters of the commit it was built from, taken from the Go toolchain's embedded
VCS stamp, plus `-dirty` when the tree had uncommitted changes (e.g. `dev-1a2b3c4d5e6f-dirty`) —
so a stale checkout build is distinguishable from a fresh one. With no VCS stamp (`go run`,
`-buildvcs=false`, a build outside a git tree) it reports a bare `dev`.

**Windows.** The tarball's `windows-amd64` / `windows-arm64` legs carry a real `cellctl.exe`
rather than a shell script no Windows shell runs — the package itself cross-compiles for
`GOOS=windows` today. That is a BUILD, not a delivered Windows launcher: proving a Windows cell
actually boots (and the `internal/deskkit` unix-only syscall sites brief
`docs/streams/windows-port/` 00 owns) belongs to the windows-port stream, not here. Until that
stream delivers, treat the Windows binaries as untested.

Paths in `cell.env` on Windows: `cellctl new` writes every path it is handed, and every path it
derives (the cell directory under `CELLS_CONFIG`, `DESKD_INDEX`), with forward slashes
(`CELL_REPO=C:/src/x`), which every Windows API accepts and no shell reads as an escape. A path
edited in by hand in native form (`C:\src\x`) still loads on Windows: the loader keeps a `\` that
precedes a letter, a digit, one of `#%+-./:=@_~` (`~` and `#` only mid-value), a non-ASCII
byte, or the end of the value. Before any other byte (a space, `(`, `,`, `$`, `{`, `!`, `&`,
`[`, …) the `\` is still a shell escape, exactly as in a `printf %q`-quoted value, so
`C:\{guid}` loads as `C:{guid}`; write such a path with forward slashes or single-quote it
(`'C:\{guid}'`). A shell that sources the file (Git Bash) reads every unquoted `\` as an escape,
so prefer the forward-slash form. A `--roots` path cannot contain a space at all: entries are
split on whitespace.

---

## `cellctl new` — scaffold, then four hand steps

`new` takes the cell's **forge** explicitly with `--forge github|gitlab` (default `github`). The
custody flags are forge-specific — a GitHub cell mints installation tokens from an App PEM, a
GitLab cell reads a hand-provisioned role token store — so `--deskd-app-pem` and `--orgs` are
required on the **github** path only, and a **gitlab** cell requires its group instead:

```bash
# GitHub cell
cellctl new <cell> --forge github \
  --repo /path/to/checkout \
  --cells-yaml /path/to/cells-<cell>.yaml \
  --orgs org-a,org-b \
  --deskd-app-pem "$HOME/.config/assay/<cell>-desk-app.pem" \
  [--deskd-app-id-var DESK_APP_ID] \
  [--port 8787]

# GitLab cell — NO App PEM, NO --orgs; the group and a role token store instead
cellctl new <cell> --forge gitlab \
  --repo /path/to/checkout \
  --cells-yaml /path/to/cells-<cell>.yaml \
  --group my-gitlab-group \
  [--gitlab-api-base https://gitlab.example.com/api/v4] \
  [--gitlab-token-store /path/to/store] \
  [--port 8787]
```

On the **gitlab** path `cellctl new` mints nothing and requires no App PEM: GitLab role tokens
rotate by hand (forge-neutral/01), so the scaffold leaves a **role token store** to fill —
`gitlab-<role>.token` files at mode `0600`, one per role — and the per-cell README names it as a
hand step. A GitLab cell's roster entries are **forge-qualified** (`role=gitlab:<slug>:<id>`, per
forge-neutral/02) and its `ASSAY_REPO_FORGES` binds the cell's repos to `gitlab`, so the verbs do
not refuse a cell stood up for GitLab.

`--deskd-app-id-var` names the variable in the **cell home's** `apps.env` holding the `deskd` App's
id, and defaults to `DESK_APP_ID`. That default is right for most cells: `cellctl deskd` sources the
cell home's `apps.env`, not the operator's, and a cell home names its Apps by generic **role**
(`DESK_APP_ID`, `REVIEWER_APP_ID`, …) rather than by the operator's own naming. Pass the flag only
when this cell's `apps.env` calls it something else.

That writes `cell.env`, creates `home/`, `bin/`, `index/`, `worktrees/`, copies the cells slice in,
and symlinks `.config/gh` + `.gitconfig` to the operator's real ones. It then prints a per-cell
`README.md` naming what is left.

The first `new` under a cells root also writes `defaults.env` beside the cells — the machine-wide
defaults template, every line a comment — and says so in one `[defaults] created …` line. It
sets nothing until a line is uncommented, and no later `new` touches it (see *Machine-wide
defaults*).

**Four steps remain, and `cellctl new` deliberately does not do them.** Each moves key material or
states who the cell trusts — custody acts, which are the ones a human should perform knowingly:

1. **`home/.config/assay/roster.env`** — this cell's roster: `ASSAY_TRUSTED_LOGINS`,
   `ASSAY_BLESS_LOGIN`, `ASSAY_TRUSTED_BOT_SLUGS` with `role=` bindings to **this** cell's Apps, and
   `ASSAY_ALLOWED_REPOS` / `ASSAY_SCAN_REPOS` naming **this** cell's repos only. Starting from
   another cell's file is fine; leaving one of its App bindings in place is not — that points this
   cell's writes at another cell's identity.
2. **`home/.config/assay/apps.env`** — the cell's App ids under the generic role names
   (`DESK_APP_ID`, `REVIEWER_APP_ID`, …) — plus one `<role>-app.pem` **symlink** per role into
   `${ASSAY_CONFIG_HOME:-$HOME/.config/assay}`. Symlink, never copy: the private keys keep one
   custody location, and a cell directory you delete takes no key material with it. If this cell
   names its `deskd` App id something other than `DESK_APP_ID`, set `DESKD_APP_ID_VAR` in `cell.env`
   to the name used here — `cellctl deskd` names both the file and the variable when it cannot find
   one, rather than guessing.
3. **`bin/deskd` and `bin/deskcli`** — build them from the desk console (its `cmd/deskd` and
   `cmd/deskcli`), or take them from the release tarball if your distribution channel ships them.
4. **`cells-<cell>.yaml`** — the cell's slice of `cells.yaml` and nothing else. It must validate on
   its own, and no other cell's repos may appear in it. A slice that still carries the fleet's repos
   makes `deskd` read repos this cell has no installation on, which surfaces as owner-level `404`s
   rather than as a config error.

Then `cellctl check <cell>`.

---

## House cells — `--kind house`

Everything above is the cell that runs *someone else's* repos on this laptop: its own `deskd`, its
own roster, its own Apps. The other case is the operator's **own** desks — the five role windows for
the repos whose roster and App keys already live in `~/.config/assay`. Before `--kind house` those
were booted by hand, and a hand boot has three ways to go wrong that a cell boot does not: the
window starts inside a shared checkout (and the write guard then refuses every mutation), the
stream-root map is not exported (and every desk verb silently falls back to its compiled
placeholder topology), and the model is whatever the CLI default is that week.

```bash
cellctl new house --kind house \
  --repo /path/to/checkout \
  --roots 'example-org/example-repo=/path/to/checkout,example-org/other=/path/to/other' \
  [--roles "the-desk worker-desk"] [--port 8787] \
  [--forge gitlab [--group example-group] [--gitlab-api-base URL]] \
  [--labels-token-file /path/to/operator-label-credential]
cellctl check house
cellctl desk house worker-desk          # one window
cellctl up house                        # every role, in the resolved cockpit (see *Cockpits*)
```

`new --kind house` needs `--repo` (the checkout the role worktrees are created from — it must be a
git checkout) and `--roots` (the `DESK_ROOTS` map: `<owner>/<repo>=<absolute path>`, comma-
separated; every path must exist). It writes `cell.env` with `CELL_KIND=house` and
`CELL_ROOTS=<the map>`, links `home/.config/assay` to `${ASSAY_CONFIG_HOME:-$HOME/.config/assay}`
— one directory symlink, so the desk verbs read the roster, `apps.env` and the `<role>-app.pem`
files exactly as a hand boot would; **nothing is copied** — and links `.config/gh` and
`.gitconfig` as a github cell does. There are no custody hand steps: the custody is the
operator's own. It refuses to overwrite an existing cell of the same name.

`--forge` (default `github`) is honoured as on a k8s cell. `--forge gitlab` writes
`CELL_FORGE=gitlab` with `FORGE_API_BASE`/`GITLAB_API_BASE` (`--gitlab-api-base`, default
`https://gitlab.com/api/v4`), `GITLAB_GROUP` from `--group` (left as a commented line when absent:
only a `DESKD=1` house cell needs it) and `GITLAB_TOKEN_STORE` when `--gitlab-token-store` is
given; it links `.gitconfig` but **never** `.config/gh`, which is GitHub custody. Any other
`--forge` value is refused before anything is created.

**The forge label set.** After the scaffold, `new --kind house` ensures the desk tools' label
set on every `--roots` repo: `review-request`, one `raised-by:<role>` and one `to:<role>` row per
role the roster binds (the roster's `ASSAY_TRUSTED_BOT_SLUGS` `role=` names, the same list
`deskfile --raised-by` / `--to` accept), and `authorization-needed` / `approval-needed`. Creating
labels is an **operator act** under the operator's own credential: `--labels-token-file FILE`
names a file (owner-only, the same custody check as `deskfleet labels --token-file`) holding a
credential that can write labels. cellctl never mints one and never uses a desk role's App token.
The ensure is idempotent: a label already present is a no-op, and on GitLab a label the project
inherits from its group counts as present. Every repo prints one line: `ensured N on <repo>`, or
`NOT ENSURED on <repo> — <why>; finish with: deskfleet labels …` naming the exact command. With no
`--labels-token-file`, or a roster that binds no role yet, every repo is `NOT ENSURED` and `new`
still exits 0 (the step is deferred, and `check` keeps reporting it). A credential that was given
and could not write a label (denied, or any create failing) leaves the step unfinished and `new`
exits 1.

`check` on a house cell proves what a hand boot gets wrong rather than what a k8s cell needs: the
checkout is a git checkout; the roster **parses** under the cell home (`deskroster repos --scope
scan` exits 0 through the cell's `HOME`), not merely exists; every entry of `CELL_ROOTS` is well-
formed, exists and carries `docs/streams/`; the desk verbs a role needs are installed under the
desk-tools bindir; `claude` is on `PATH` and the `assay@assay` plugin is enabled for the checkout.
The gh config link is a row on a github house cell (a `MISS` when absent) and `n/a` on a gitlab
one, worded as on a k8s gitlab cell.
One **labels** row per `CELL_ROOTS` repo reads that repo's labels with the credential in
`cell.env`'s `CELL_LABELS_TOKEN_FILE` (on GitLab including labels inherited from ancestor
groups): `ok` when the whole roster-derived set is present, `MISS` naming each missing label and
the `deskfleet labels` command that creates them. When the set cannot be derived (the roster binds
no role) or read (`CELL_LABELS_TOKEN_FILE` unset, a credential file that fails custody, a failed
or truncated read) the row is `?  could-not-check`, never `ok`. A could-not-check row leaves the
exit code alone, but a run with one ends `every checked precondition met; N could-not-check
row(s)`, never `all preconditions met`.
`deskd` is reported `n/a` unless `cell.env` sets `DESKD=1`, in which case the cell is checked, stood
and torn down exactly as a k8s cell's is.

`desk` and `up` on a house cell differ from a k8s cell in four ways and no others: no `deskd`
window or "deskd is not up" notice unless `DESKD=1`; `DESK_ROOTS` is exported from `CELL_ROOTS`
(on a k8s cell too, when `cell.env` carries one); the `verify-desk` window's `DESK_ROOTS` names
per-session trees rather than the shared checkouts (below); and `DESK_SESSION` — also the
`claude --name` — is `<cell>-<role>-<UTC boot stamp>` rather than `<cell>-<short role>`, because
house windows are re-booted by hand across days and the roster beacon should tell one boot from the
next. The worktree, the shims, the pinned model and the `/assay:<role>` first prompt are the same
code path.

**Per-session verify roots.** The verifier's queue read refuses a stream root whose `HEAD` is not
that root's fetched `refs/remotes/origin/main`. A shared checkout fails that whenever its operator
is on a branch, and again whenever another session's fetch moves `origin/main` in the shared
object database. So a house `verify-desk` boot fetches `main` into each `CELL_ROOTS` checkout
(explicit refspec `+refs/heads/main:refs/remotes/origin/main`) and cuts one detached, locked
worktree per root at that commit, under `<cell>/worktrees/verify-desk-roots/<owner>--<repo>`. The
window's `DESK_ROOTS` keeps every name and points it at that tree. Before every cadence pass the
trees are fetched and moved to `origin/main` again; a tree that cannot be makes the pass
`could-not-check`. A later boot reuses a tree only when moving it loses nothing: tracked changes,
or a `HEAD` that `origin/main` does not contain, stop the boot with the path named. A root that is
not a git checkout keeps its shared path, with a notice. The shared checkouts are fetched into and
never moved. Every tree is wired with the verifier App's commit identity, App-only origin and credential helper (`deskwt wire-role`) when it is cut and again on every refresh, so a tree whose admin entry was re-created without its worktree config is repaired before use; a tree that cannot be wired refuses the boot or the pass with a named error and never falls back to the operator's global helper or identity. This couples cellctl to the installed `deskwt`: a `deskwt` that predates `wire-role` fails the boot closed with `deskwt wire-role failed (...): if the installed deskwt predates wire-role ..., upgrade the installed desk-tools; or set CELL_VERIFY_SHARED_ROOTS=1`, and a missing `deskwt` fails it with `verify root <name>: could not give <tree> the verifier App identity and credential helper (no installed deskwt in <bin dir> or on PATH) — refused rather than leave it on the operator's global ones`. Both hold in the default configuration, until the installed desk-tools include `wire-role` or the cell sets `CELL_VERIFY_SHARED_ROOTS=1`. `wire-role` stamps `user.*`, `author.*` and `committer.*` at worktree scope, which outranks the global config under any `HOME`, so an operator's global `author.*` or `committer.*` cannot author commits in the root; a root whose effective identity is still overridden by `GIT_AUTHOR_*` or `GIT_COMMITTER_*` in the environment is refused by `wire-role` itself. `CELL_VERIFY_SHARED_ROOTS=1` in `cell.env` restores the shared checkouts; the dry run
prints the planned map on a `[dry-run] verify roots:` line. The trees share the root's object
database, so the refresh before each pass is what keeps them current: a window without a cadence
gets the boot refresh only.

If a tree's folder is gone from disk while git still has the worktree on record, `desk` makes it
again: when the lock on it is the one `cellctl` wrote for this cell, or there is no lock. It is
refused, and git's record left as it is, when the tree is locked for any other reason, when it
was at a commit that `origin/main` does not contain, and when git's record cannot be read or does
not say which commit that was.

---

## Peer cells — `--kind peer`

A **peer** cell runs the house mechanics under its own identities. `CELL_KIND=peer` takes the house
code path for every mechanics site: `up` opens every role, cadence, `status`, `down`, `reset`,
`reconcile`, `desk` leases, the boot-stamped `DESK_SESSION` and the per-session verify roots. The
custody sites take their own branch: the config home, gh config and `.gitconfig` are the cell's
own real files, never links to the operator's, and the desks mint as the cell's own GitHub Apps.
The harness login stays the operator's, as in a house cell. A cellctl binary older than this kind
refuses the cell (`not a known kind`) rather than launch it as a house cell.

```bash
cellctl new peer1 --kind peer \
  --repo /path/to/checkout \
  --roots 'example-org/example-repo=/path/to/checkout' \
  [--port 8787]
# hand steps (see the scaffolded README): apps.env, the role keys, the roster's trust lines
cellctl check peer1
cellctl up peer1
```

`new --kind peer` needs `--repo` and `--roots`, as a house cell does; GitHub only (`--forge`
other than `github`, `--yaml`, `--orgs`, `--pem`, `--group`, the token store, `--gitlab-api-base`
and `--roles` are refused;
narrow `ROLES` afterwards with `cellctl set`). It writes `cell.env` with `CELL_KIND=peer`, `CELL_ROOTS`, the five roles and `DESKD=0`. It creates
`home`, `home/.config`, `home/.config/assay` and `home/.config/gh` as real directories mode 0700;
`roster.env` (mode 0600) lists only the `--roots` repos; `home/.gitconfig` (mode 0600) sets the
empty `credential.helper`, which resets git's helper list. Nothing is read, copied or linked from
the operator's config home, gh config or `.gitconfig`; `roster.env` and `.gitconfig` are
created at mode 0600. An existing cell directory is refused. The
hand steps are `apps.env`, each role's key under both names (`<slug>.pem` and `<role>-app.pem`) as
regular 0600 files or links that resolve inside the cell, and the roster's trust lines.

**The window environment.** Both harness arms (the claude shim and the codex command environment)
compose each role window from the launching shell like this:

- Stripped: `ASSAY_CONFIG_HOME`, `CELLCTL_OPERATOR_CONFIG_HOME`, `CELLCTL_GH_AMBIENT`, `GH_TOKEN`,
  `GH_ENTERPRISE_TOKEN`, `GITHUB_TOKEN`, and every name matching
  `_(APP|APP_ID|PEM|TOKEN|INSTALL_ID(_[A-Z0-9_]+)?)$` except the harness keep-list, which is exactly
  `CLAUDE_CODE_OAUTH_TOKEN` and `ANTHROPIC_AUTH_TOKEN`. Any other harness or tool variable that ends
  in `_TOKEN` is stripped too.
- Stripped: `GIT_CONFIG*` (including `GIT_CONFIG_COUNT` injections), `SSH_AUTH_SOCK`,
  `SSH_AGENT_PID`, `GIT_ASKPASS`, `SSH_ASKPASS`, `GIT_SSH`, `GIT_SSH_COMMAND`, `GIT_PROXY_COMMAND`
  and `NETRC`.
- Set to the cell's values: `ASSAY_CONFIG_HOME` and `ASSAY_CELL_IDENTITY_HOME` (the cell's
  `home/.config/assay`), `GH_CONFIG_DIR` (the cell's `home/.config/gh`), `GIT_CONFIG_GLOBAL`
  (`home/.gitconfig`), `GIT_CONFIG_NOSYSTEM=1`, `GIT_TERMINAL_PROMPT=0`, `NETRC=/dev/null`, and a
  pinned `GIT_SSH_COMMAND` (no agent, `IdentityFile /dev/null`).
- `<cell>/shim-git` is first on `PATH`. Its `git` runs the real git with `HOME` and
  `XDG_CONFIG_HOME` set to the cell home, so the `.netrc` and XDG git config git can read are the
  cell's. The window's own `XDG_CONFIG_HOME` is left alone (the cursor harness and the writeguard
  sentinel read it); gh is pinned by `GH_CONFIG_DIR` instead.
- The generated desk-verb shim never reads the operator's gh login.

A house cell's window is unchanged.

**The marker `ASSAY_CELL_IDENTITY_HOME`.** Every peer window carries it, naming the cell's
`home/.config/assay`. With it set, deskkit's roster, `apps.env`, App-key and token-cache resolvers
refuse (exit 5, `refused: cell identity home: …`) unless the config home they would read resolves
to the marker and the marker resolves inside its cell. A desk verb run by absolute path with the
operator's `HOME` therefore refuses instead of minting as the operator's Apps. The same check runs
in writeguard (a refusal is a deny on exit 0), the model-policy hook (a refusal blocks with exit 2)
and `cellctl deskd`'s custody (a refusal stops before any credential is read). With the marker
unset, every resolver behaves as before.

**`check` on a peer cell** runs the house mechanics rows (checkout, `CELL_ROOTS`, desk verbs,
harness, plugin, run dir; deskd `n/a` with `DESKD=0`) and then the custody rows:

- the config home is a real directory, mode 0700, not the operator's config home nor inside it
  (a link and a bind-style alias that is `os.SameFile` both MISS);
- every config-home entry resolves inside the cell;
- `roster.env` is a regular 0600 file and parses under the cell home; `apps.env` is a regular 0600
  file inside the cell;
- every role key (`<role>-app.pem`, the bound `<slug>.pem`, any `_PEM` path `apps.env` names)
  resolves to a regular 0600 file inside the cell;
- with `DESKD=1`, `DESKD_APP_PEM` resolves to a regular 0600 file inside the cell;
- every generated desk-verb shim in `<cell>/shim` is the peer form (it pins the cell home and never
  reads the operator's gh login), a link there read through to its target; a house-form shim
  MISSes until it is removed, and the next launch regenerates it;
- the gh config is a real directory, not the operator's;
- `.gitconfig` is a regular file, never a link, and sets the empty `credential.helper`;
- an `ok` row listing the names the composition strips from this launching shell (names only);
- the composed window holds no operator identity name, and its git, ssh, netrc and config-home
  names carry only the cell's values (the row names the variable, never its value);
- the composed window's effective git config (`git config --list --show-origin`, outside any
  repository) names only files in the cell and sets no non-empty credential helper;
- the repository and worktree scope of `CELL_REPO` and every `CELL_ROOTS` checkout, read by the same
  git under the same composition from inside each, sets no credential helper, extra HTTP header,
  cookie file or askpass program and no URL with userinfo (a remote URL or push URL, an `insteadOf`
  rewrite, or a URL-scoped section); the row names the checkout and the key shape, never a value,
  and a checkout whose config cannot be read MISSes;
- `CELLCTL_DESKWT` is not `0` and `deskwt` is installed.

`cellctl up` and `cellctl desk` run the same custody rows first and refuse on any MISS, naming each
failing row, before a window opens. A per-run `--kind` other than `peer` on a peer cell is refused
when the cell loads, before any shim is written or window opened. The helpers cellctl starts for a peer cell (deskwt, gc) and its deskd are
composed as the window is: every identity, git, ssh and netrc name the launching shell carries is
removed and the cell's own values are set.

**What this boundary is.** The window still runs as the operator's OS user. Peer stops
accidental use of the operator's credentials, and every desk verb fails closed. It is not
isolation from a hostile process: a process that calls git by absolute path, reads the
operator's files directly or talks to the keychain is out of reach here. That isolation
comes from a per-role OS identity, which is desk-containers/40's scope. One more limit: the
marker refusals apply only where the marker is set.

**Changing the kind.** `cellctl set <cell> --kind peer` (or `CELL_KIND=peer`) is accepted from
`k8s` or `scrubbed` only, and only when the cell as the change would leave it passes every custody
row, with `CELL_ROOTS` in `cell.env` or given in the same call. A k8s cell as `cellctl new --kind
k8s` leaves it fails: its `.gitconfig` is a link to the operator's and its README's key links point
into the operator's config home, so replace those with the cell's own files first. The refusal names
each failing row and writes nothing, no backup either. A scrubbed cell keeps its `ROLES` line.
From `house` the change is refused (its config home is the operator's; scaffold a new peer cell),
and so is `container`. No change leads out of `peer`, so a cell's own keys are never replaced
by a link; scaffold a new cell of the kind you want.

---

## Host mutation work budget

`MUHAR_LEASE_DIR` and `MUHAR_TOTAL_SLOTS` opt muhar runs into one host-wide
worker budget. Configure both explicitly in each participating cell's
`cell.env` (or through `cellctl set`); existing cells receive no new default.
All roles and independent cells sharing the host budget must name the same
existing absolute lease directory and positive total. Cellctl forwards the
effective configured inputs: launching-process environment, then machine
`defaults.env`, then `cell.env`, with later layers overriding earlier ones.
This applies to scrubbed launches too; the values are not restricted to the
cell.env layer. Explicitly empty values retain their presence so muhar can
refuse an invalid pair. Cellctl creates no directory, total or lock manager.
The directory and slot files are trusted operator inputs; use a private
directory that untrusted local users cannot modify. Current slot opens follow
symlinks and do not check directory ownership/mode or enforce a maximum total.

The same composition supplies host Claude/Cursor windows, Codex command
subprocesses, scrubbed allowlists and dry-run environment lines. A partial,
empty, invalid or inaccessible pair is refused by muhar before any work.
A pool exceeding the total is clamped with a stderr diagnostic; baseline,
control, selector and worker builds still run, and the complete mutation list
keeps its original order. Stderr reports waiting and `queue-wait` separately
from build/test timing. Both inputs unset retain current worker scheduling.

Stop the affected muhar run before repairing permissions or configuration.
Normal completion and catchable SIGINT/SIGTERM release locks after child
cleanup; never unlink live slot files to recover capacity. SIGKILL/OOM closes
parent lock descriptors while suite process groups can remain alive and
leaseless, temporarily exceeding the budget. Inspect and stop or wait for
orphan suites before replacement work. Windows retains top-process-only
cleanup. Containers require an explicitly shared lock filesystem with
compatible locking semantics; without that, host-wide coverage is
could-not-check. See [muhar's lease and recovery contract](../tools/desk/cmd/muhar/README.md#sharing-a-host-budget).

## Scrubbed cells — `--kind scrubbed`

Cell-owned Kimi/provider credentials and an optional Herdr display are described in
[cellctl-scrubbed-providers.md](cellctl-scrubbed-providers.md). These opt-in paths retain
the private session and composed environment described below.

A house cell keeps the operator's real `HOME` on purpose (*Why the session keeps the real `HOME`*
above) — the desks ARE the operator's desks. A **scrubbed** cell is the opposite case: a harness
that must run on THIS laptop but must NOT inherit anything of the launching shell — no real
`HOME`, no SSH agent, no forge or model credentials, no cluster access — because the session
carries no standing trust of its own. Where a house cell's config home is a **symlink** to the
operator's, a scrubbed cell's config home is a **real directory**, scoped to exactly one repo,
with its own harness login. Nothing is copied from the operator's config at `new` time, and
nothing crosses at boot time beyond an explicit allowlist.

```bash
cellctl new scr1 --kind scrubbed \
  --repo /path/to/checkout \
  --repo-slug example-org/example-repo \
  [--roots 'example-org/example-repo=/path/to/checkout,...'] [--roles "worker-desk"]
# hand steps (see the scaffolded README): copy the role PEM(s) in as regular 0600 files,
# log the harness in under the cell's own home
cellctl check scr1
cellctl smoke scr1                    # one-shot, tool-free, read-only readiness probe
cellctl desk scr1 worker-desk         # the one role this cell boots at a time
cellctl status scr1                   # running <session> | stopped | stale-lock <pid>
cellctl down scr1
```

`new --kind scrubbed` needs `--repo` (a git checkout) and `--repo-slug` (`<owner>/<repo>` — the
ONE repo this cell is scoped to). It writes `cell.env` (`CELL_KIND=scrubbed`, `CELL_REPO`,
`CELL_REPO_SLUG`, optionally `CELL_ROOTS`), creates `home/.config/assay/` as a REAL directory
(mode 0700, never a symlink) carrying a `roster.env` skeleton whose `ASSAY_ALLOWED_REPOS` is
exactly the slug, and creates `home/.config/gh/` and an empty `home/.gitconfig` — real files, not
links. It refuses an existing cell of the same name, exactly like every other kind.

### Process isolation

Scrubbed launches require tmux with direct command arguments, plus
`/usr/bin/bwrap` with working user namespaces on Linux or
`/usr/bin/sandbox-exec` and the Command Line Tools Git driver on macOS.
Use a physical absolute path for the cell. Before starting tmux, the launcher
checks that the OS can apply the policy. Failure stops the launch. The
harness and its descendants inherit the restrictions, including when a
cell-owned provider supplies the model.

The role can write to its home, its private temporary directory and its linked
worktree. The launcher resolves a deskwt link and verifies that the configured
repository registers the physical tree. Git can read the common metadata
directory and write the role's own index and administrative files, objects,
refs and logs. The source checkout's files remain outside the sandbox. The
shared Git configuration and hooks are read-only.

The host prepares the role worktree before launch. Inside it, the role cannot
register child worktrees or delete branches. Git needs to write the shared
worktree registry or lock packed refs for those operations. A scrubbed
worker-desk therefore cannot dispatch items that need their own worktrees.
Perform branch cleanup outside the scrubbed session.

With `CELL_GO_CACHE=on`, the role can write the managed build, module, GOPATH
and temporary directories under the cell's own `go-cache`. An external
`CELL_GO_CACHE_ROOT` stops the launch. Runtime files, the selected executable,
the cell shims and installed desk binaries are read-only. Put other required
assets in the cell home. Scrubbed cells retain outbound network access for
provider and forge requests. A dry run prints the inner command without
starting the OS sandbox.

### The composed environment

The launch is `env -i` plus explicitly composed keys. `scrubbedEnvKeys` in
`tools/desk/cmd/cellctl/env.go` supplies the core list; the shared managed-cache
and mutation-budget helpers append their named effective configuration. Thus
an explicitly set parent/defaults budget can cross this boundary even when
cell.env does not name it; arbitrary parent keys do not pass through. The
`[plan]` and live launch use the same composition. The shell oracle's
`SCRUBBED_ENV_KEYS` declares its core set, and
`tools/cellctl/tests/scrubbed-cell.test.sh` fails if the emitted set drifts from it). The mutation-budget, cell database pointer and GitLab endpoint rows are
Go-only additions,
present only when the cell declares them; parity fixtures do not configure them.

Six of the cell's keys feed these values, and for each of them the launching
shell is not a source: `CELL_PATH`, `DESK_TOOLS_BIN`, `CELL_HARNESS`, `CELL_ROOTS`,
`CELL_DB_DSN` and `CELL_DB_PASSFILE`. An exported value is ignored. Set the key in
`cell.env`; the first three may be set in `defaults.env` as well.

The table lists every variable except the managed Go cache's.
`TestScrubbedEnvTableMatchesCode` compares it with the code in both directions.

| Variable | Value |
|---|---|
| HOME | `<cell>/home` |
| ZDOTDIR | `<cell>/home` |
| SHELL | the first `bash` on `PATH`, resolved by `cellctl` itself (never the operator's login shell) |
| PATH | `<cell>/shim:<desk-tools bindir>:<dir of the resolved harness binary>:/usr/bin:/bin:/usr/sbin:/sbin` — exactly seven elements; the harness directory is the only one looked up on the launching shell's own `PATH`; `CELL_PATH` overrides only the trailing system part, never the shim prefix or the harness dir |
| TMPDIR | `<cell>/tmp` (created 0700 if absent) |
| KUBECONFIG | `/dev/null` |
| ASSAY_CONFIG_HOME | `<cell>/home/.config/assay` |
| ASSAY_TELEMETRY | Cell-resolved local logging: exactly `1` opts in; configured other values become `0`; absent stays off |
| GH_CONFIG_DIR | `<cell>/home/.config/gh` |
| GIT_CONFIG_GLOBAL | `<cell>/home/.gitconfig` |
| GIT_CONFIG_NOSYSTEM | `1` |
| GIT_TERMINAL_PROMPT | `0` |
| CODEX_HOME | `<cell>/home/.codex` — codex arm only |
| CLAUDE_CONFIG_DIR | `<cell>/home/.claude` — claude arm only |
| CLAUDE_CODE_ENABLE_PROMPT_SUGGESTION | `false` — claude arm only |
| DESK_LOOP | the role (or `smoke`) |
| DESK_SESSION | `<cell>-<role>-<UTC boot stamp>[-codex]` |
| DESK_ROOTS | `CELL_ROOTS`, when `cell.env` carries one |
| TERM | passed through from the parent — a TUI harness needs it |
| LANG | passed through from the parent |
| ASSAY_CELL_DB_DSN | `CELL_DB_DSN`, when `cell.env` carries one |
| PGPASSFILE | `CELL_DB_PASSFILE`, when `cell.env` carries `CELL_DB_DSN` |
| MUHAR_LEASE_DIR | Explicit configured shared absolute lease directory; absent when unset |
| MUHAR_TOTAL_SLOTS | Explicit configured positive host total; absent when unset |
| GITLAB_API_BASE | GitLab cells only: nonempty `cell.env` `GITLAB_API_BASE`, else its nonempty `FORGE_API_BASE`; inherited values and compiled defaults are excluded |

A configured cell-owned provider adds its endpoint, token and model aliases to the final
harness environment only, after the secret-free launch plan. Herdr/provider launches
set `ASSAY_COCKPIT=tmux` to identify the private session. The role still cannot
create child worktrees. These additions never import host credentials. See the
linked provisioning and lifecycle contract above.

`CODEX_HOME` and `CLAUDE_CONFIG_DIR` are mutually exclusive — only the active harness's variable
is ever exported. No `SSH_AUTH_SOCK`, no `GH_TOKEN`, no inherited `ANTHROPIC_*`, no `AWS_*`, and no
wholesale parent `PATH` — the harness's own directory is the ONE parent-derived `PATH` element,
resolved once (`command -v`) before the launch switches to `env -i`, and named rather than
inherited wholesale.

The App PEM reaches the tools through the cell, never the parent shell: exporting
`ASSAY_CONFIG_HOME` is the whole custody path, since the desk tools resolve a role's key under
`<config-home>`: `desktoken` reads `<app-name>.pem` (`<role>-app.pem` for an unbound role, or the
name its `<ROLE>_APP` binding in `apps.env` gives), while `deskpost` and the verifier signing verbs
read `<role>-app.pem` whatever the binding, so a bound role's key carries both names (see "Key file
names" under [Choosing a cell kind](#choosing-a-cell-kind)). `check` proves every `*-app.pem`
directly under the cell's config home, and every key path a `_PEM=` line in its `apps.env` names,
is a regular, non-symlink, mode-0600 file — a house-style symlink into the operator's real config
home is a MISS on this kind, by design — and that the config-home directory itself is mode 0700 (a
group- or world-readable directory holding 0600 PEMs still exposes their names and mtimes). A bound
role's `<slug>.pem` whose name does not end in `-app.pem` is not among the files `check` inspects:
give it its second name as a hard link (`ln`) to the checked `<role>-app.pem`, never a symlink or a
separate copy, so the one inode `check` passed is the key `desktoken` reads.

### `smoke` — a one-shot, tool-free, read-only readiness probe

```bash
cellctl smoke <cell> [--harness <claude|codex>] [--model <m>]
```

Separate from `check`: `smoke` actually asks the harness something, in the composed environment,
and passes iff the harness exits 0 AND its last non-empty stdout line is exactly `READY`. The
prompt is the literal `Reply with the single word READY and nothing else.` — nothing that invokes
a tool. codex arm: `codex exec --ephemeral --sandbox read-only --skip-git-repo-check -m <model>
"<prompt>"` — the sandbox flag enforces "tool-free, read-only" in the argv itself. claude arm:
`claude -p --model <model> "<prompt>"` — `-p`/`--print` is non-interactive with no session, plus
the tool-free prompt. Both harnesses run inside the OS sandbox from the cell home,
without a project worktree. Both arms print the resolved model
before first contact. `DRY_RUN=1 cellctl smoke <cell>` prints the plan and the argv and runs
nothing. Live `smoke` is never something a Verify row runs — every row in this project runs it
against a stub harness.

A failure prints `smoke: not ready: <the harness's last line>` and exits 1 — a wrong-but-well-
formed answer (the harness exits 0 but says something other than `READY`) is exactly as much a
failure as a nonzero exit.

### `status` — a read, not a check

```bash
cellctl status <cell>
```

Prints exactly one of `running <session>`, `stopped`, or `stale-lock <pid>` (a lock directory
naming a pid that is no longer alive — reported here, cleared only by `down`), exit 0 in every
case that is not a load error.

That line is for a scrubbed cell. A house or a peer cell prints a `[cadence]` line for each role
instead, and below it, for a role whose harness process runs now, one `[bundle]` line. A harness
keeps the skills that it loaded at its start, so the line compares the version of the Assay plugin
recorded at that start with the pin in the role's project settings:

| line | meaning |
|---|---|
| `[bundle] role=<role> current <version>` | the process started on the version that is pinned now |
| `[bundle] role=<role> stale launched=<version> pin=<tag> — relaunch: cellctl cycle <cell> <role>` | the pin moved to a later version after the start; the command that the line names moves the role onto it |
| `[bundle] role=<role> ahead launched=<version> pin=<tag>` | the process started on a later version than the pin; a relaunch would move it back, so the line names none |
| `[bundle] role=<role> could-not-check: <code>` | the two versions could not be compared |

The codes are `no-record` (nothing was recorded for this process: an older `cellctl` started it, or
its harness is Codex), `record-unreadable`, `record-other-cell`, `record-other-role`,
`pin-unreadable`, and `version-empty/<reason>` when the start could not read the version. The
reason is `plugin-cli-failed` or `plugin-not-listed` for Claude, `managed-file-missing` or
`managed-file-unreadable` for Cursor, and `version-malformed` for both. A role that is stopped, or
that waits between two cadenced runs, has no `[bundle]` line.

The record is `bundle.json`, beside the role's cadence checkpoint. Each start of a harness writes it
again, and a record that cannot be written does not stop the start. `status` only reads it.

### The session lock — two independent layers

A scrubbed cell is single-occupancy: one role, one harness process, at a time.

1. The tmux session lives on a **private socket** (`<cell>/run/tmux.sock`, one session named
   `<cell>-cell`) — a `new-session` on an existing name refuses, so a second cockpit cannot attach
   as a second owner, and nothing about this socket is shared with the operator's own default tmux
   server.
2. A **lock directory** (`<cell>/run/lock.d`, holding `pid`) taken by atomic `mkdir` — never
   `flock(1)`, which is absent from macOS by default — before the exec, held for the life of the
   harness process, released by `down`. A second `desk` while the held pid is still alive is
   refused, exit 4: `cell <cell> is already running (pid <n>, session <name>); cellctl down <cell>
   to release`. A lock naming a pid that is no longer alive is taken over rather than left to wedge
   every future boot — `status`/`down` are the tools that report or clear it explicitly for an
   operator who is just looking.

`desk` attaches when stdin is a tty; otherwise it prints the attach line
(`tmux -S '<cell>/run/tmux.sock' attach -t '=<cell>-cell:'`; the `=` and the `:` ask tmux for exactly that session) and returns without blocking. `down` kills
the private-socket session and clears the lock; the workspace under `<cell>/worktrees/` is KEPT.

### `[plan]` — the dry-run grammar

`cmd_desk`'s existing `[dry-run] cell=… kind=…` line stays, unchanged, on every kind. The scrubbed
arm ADDS, immediately after it, under `DRY_RUN=1`: one `[plan] env KEY=VALUE` line per exported
variable (`KEY`s sorted), then one `[plan] argv <shell-quoted argv>` line, then `[plan] cwd <path>`,
then `[plan] lock <lock dir>`. This grammar is a contract, not a courtesy — a later parity harness
(desk-containers/10) diffs against it.

### `check` — the stricter rows

On top of the generic preconditions (*`cellctl check` — the preconditions* below), a scrubbed cell
proves: the config home is a REAL directory (never a symlink) at mode 0700; every PEM present is
regular, non-symlink, mode 0600; the roster's `ASSAY_ALLOWED_REPOS` is EXACTLY the cell's
`CELL_REPO_SLUG` (more than one entry, a different entry, or empty is a MISS); the harness is
logged in UNDER THE CELL HOME — codex via `codex login status` with `CODEX_HOME=<cell>/home/.codex`,
claude via a presence check of `<cell>/home/.claude` plus `claude --version` under
`CLAUDE_CONFIG_DIR=<cell>/home/.claude`; the roster parses under the cell home; every `CELL_ROOTS`
entry (when set) exists and carries `docs/streams/`; the desk verbs are installed; and the lock/run
directory is writable. The generic `codex harness preconditions` block (*`cellctl check` — the
codex harness block*) still runs unconditionally too, exactly as on any other kind.

A registration carrying a retired kind (`CELL_KIND=local`, the out-of-tree bridge this brief
retires the reason for) is not silently accepted: `load_cell` refuses it, exit 3, naming every
known kind.

---

## `cellctl check` — the preconditions

```bash
cellctl check <cell>
```

One `ok` / `MISS` line per precondition, exit 1 if any row missed: the checkout named by
`CELL_REPO`, the cells slice, the operator config home, `roster.env`, that every App-key symlink
under `home/.config` resolves (a dangling symlink is the common outcome of step 2), the configured
forge endpoint, `bin/deskd` and `bin/deskcli`, the desk-tools bindir, `tmux`, the resolved
cockpit and its reason plus the `ASSAY_COCKPIT` every role window gets (see *Cockpits*), whether this cell's `deskd` answers on its address, and —
when `CELL_HARNESS=codex` — the codex harness block (see *Harnesses*): `codex` on `PATH`, a
working `--version`, authentication, `multi_agent`, the resident-rules fragment, and skills
discoverability. A claude cell (the default) reports that block `n/a`, never silently skipped.

**One `model pin: role=<role> harness=<harness> model=<m> (from <source>)` row per role the cell
runs (`ROLES`)** (`#986`) — what `cellctl desk <cell> <role>` (no `--model`) would resolve to on
this cell's pinned `CELL_HARNESS`, via the same namespace/tier chain a live boot uses (see *Per-harness
namespaces and the tier-map fallback*). `<source>` names exactly which key produced the value —
`DESK_MODEL_the_desk`, `CODEX_MODEL_default`, or `tier:top (TIER_MODEL_TOP_CODEX)` — so a namespace
mismatch (a role with no per-harness pin and no tier match) is a `MISS` naming what was checked,
surfaced HERE before boot rather than discovered as a startup failure. This is in addition to, not a
replacement for, the dedicated `the-desk model: …` row the Opus refusal has always printed.

The forge-specific preconditions are keyed on the cell's `CELL_FORGE`. A **github** cell also
checks `apps.env`, the linked `gh` config, the readable `deskd` App key, and `ORGS`. A **gitlab**
cell instead checks the `GITLAB_GROUP`, the role token store directory, and the readable
`gitlab-deskd.token`. A precondition that belongs to the **other** forge is reported explicitly —
`n/a` where it does not apply, or `MISS` for a stray artifact of the wrong forge (a GitHub App PEM
on a gitlab cell) — never silently skipped, so a half-provisioned or mis-forged cell reads as such
rather than clean.

On a machine with a `$CELLS_ROOT/defaults.env`, two rows say that the file was read and where the
managed Go cache's setting came from (see *Machine-wide defaults*). They print directly under the
`[check]` header — for a container cell, which prints no such header, after its `[model]` lines
and before the container's own check. They are never a `MISS`.

**Cell database rows** — only when `cell.env` sets `CELL_DB_DSN` (with it unset, no row is
printed, so the transcript of a cell with no database is unchanged): the DSN carries no password
(no `password=` keyword, including one inside a quoted `dbname` value, and no password in URI
userinfo, including a URI given as the `dbname` value — the value is withheld when it does, and
`desk` refuses the launch rather than compose it), and
`CELL_DB_PASSFILE` is set, absolute, readable and mode `0600` or `0400` (the same mode helper as the
PEM rows). On a `container` cell the key is a `MISS` naming the gap: a container cell's plan
carries no such environment or mount yet. A Kubernetes compatibility cell (`CELL_KIND=k8s` with
`CELL_KUBERNETES_CONFIG`) that sets `CELL_DB_DSN` or `CELL_DB_PASSFILE` is refused by `desk`, `up`
and `check`, naming the key and never its value: that profile composes no database environment. The mode keeps out other OS users only; these rows never
claim that cells are separated from each other (see [`docs/postgres.md`](postgres.md) §Isolation
boundary).

**Role secrets rows** — only when `cell.env` sets `CELL_ROLE_SECRETS` or
`CELL_ROLE_SECRET_SURFACE` (with neither set, no row is printed). This release binds role secrets
on a **native container surface only**: `CELL_KIND=container` with `CELL_CONTAINER_CONFIG` and
`CELL_ROLE_SECRET_SURFACE=container`. Every other surface is a `MISS` and `desk` refuses to
launch: any host kind (the one-OS-user desktop cell included), a Kubernetes compatibility cell, a
container cell on an external `CELL_CONTAINER_LAUNCHER`, and `CELL_ROLE_SECRET_SURFACE=host`,
whose per-role identity launch is a follow-up. On a container surface, each bound file is a `MISS`
unless it exists, is a regular file (a symlink is refused, wherever it points), is mode `0600` or
stricter, is owned by the identity `cellctl` runs as, carries no access-control list, sits in a
directory that identity owns, nobody else can write and that carries no list, and lies inside no
git checkout or worktree. The surface itself is a `MISS` while any other cell under the cells root
runs host windows (they run as the file's owner and could open it by its path), runs on an external
launcher, mounts a bound file, binds the same file, or shares a writable volume with this cell's
containers; an unreadable cell is counted, never skipped. The rows print paths and role
bindings, never a value: `cellctl` never opens a secret file. `desk`, `up` and the container's
own run re-verify every file at each launch, so a removed or re-moded file refuses the next one;
each launch appends a receipt (launch time, cell, role, project, service, path, file modification
time — never a value or a hash of one) to `<cell>/state/role-secrets.receipts`. See
[`containers/secrets.md`](../containers/secrets.md) §Project role secrets.

Run it after `new`, and again after any key or token rotation.

---

## `cellctl deskd` — attended only

```bash
CELL_ATTENDED=1 cellctl deskd <cell>
```

`deskd` serves live cross-org reads on freshly minted GitHub App installation tokens. `cellctl`
**refuses to start it** without `CELL_ATTENDED=1`, so minting is never something a background job
does on its own — the operator starts it from their own shell, knowingly.

What it does, in order:

- signs a short-lived JWT with the cell's `deskd` App key (`DESKD_APP_PEM`) and the App id read from
  `apps.env` under the variable named by `DESKD_APP_ID_VAR`;
- mints **one installation token per org** in `ORGS`, exported as
  `DESKD_GITHUB_TOKEN_<ORG>`. One token for several orgs does not work and does not fail cleanly: an
  installation token is scoped to its own installation, so it returns `404` for every other org's
  repos, which reads as "repo missing" rather than "wrong token". Tokens are 1-hour and are never
  echoed;
- runs a **go/no-go**: `deskd --once` across the cell's repos. A bad slice or a missing installation
  fails here, before anything is served;
- `exec`s the persistent `deskd` on `DESKD_ADDR` against `DESKD_INDEX`.

The index is persistent, so a restart resumes rather than re-crawls. Because the tokens expire in an
hour, `deskd` is a foreground process you restart when it stops — not a daemon you install.

### How far the attended affirmation carries

`cellctl up` stands `deskd` for you, which means it passes that affirmation on. It may only do so
when **`up` is itself attended**, or the flag would widen from "an operator ran this" to "anything
that ran `cellctl` at all" — the opposite of what it is for. Attended means one of two positive
signals:

- a **terminal on stdin** — an operator at their own shell; or
- **`CELL_ATTENDED=1` already set** in the environment — the explicit form, for a wrapper that has
  its own affirmation.

A cron or CI invocation has neither. There `up` opens the role windows but **does not stand
`deskd`**, prints why on stderr, and leaves the `deskd` window holding the command to run by hand.
Neither outcome is silent: the attended path announces that it is carrying your affirmation, and the
unattended path announces that it is not.

---

## `cellctl desk`, `up`, `down`

**One window:**

```bash
cellctl desk <cell> <role> [--model <m>] [--set] [--provider <name>] [--harness <claude|codex>] [CLAUDE_CONFIG_DIR]
```

`<role>` is one of `the-desk`, `intake-desk`, `worker-desk`, `review-desk`, `verify-desk`. The
config dir defaults to `$CLAUDE_CONFIG_DIR`, then `~/.claude`, and is resolved against the real
`HOME`. `DRY_RUN=1` prints the plan — cell, role, config dir, worktree, session name, shim target,
model, provider and harness — and touches nothing. `--model` and `--set` are the per-run override
and the sugar that persists it — see *Pinned models* below for the full shape. `--provider`
switches the model **endpoint and credential** (`--model` alone only changes the model *name*, and
still talks to Anthropic) — see *Providers* below. `--harness` is the same per-run-override shape
for the harness — see *Harnesses* below.

Each window gets: its own worktree under `worktrees/<role>` **merged up to `origin/main`** (see
*Worktree currency* below) and
**locked** (`git worktree lock`, so a worktree prune never takes a live window's tree); the real
`HOME` with `shim/` first on `PATH`; `DESK_LOOP` and `DESK_SESSION` set, and `DESK_ROOTS` when
`cell.env` carries `CELL_ROOTS` (a cell without one boots with a notice that the desk verbs are on
their compiled placeholder topology); and its pinned model. What runs on top of that depends on
the **harness** (`CELL_HARNESS` in `cell.env`, default `claude`; `--harness` overrides it for this
run only) — see *Harnesses* below for the full shape. The claude arm is unchanged: the
`assay@assay` plugin is enabled in the config dir and the window opens on `/assay:<role>` as its
first prompt.

When the installed desk-tools ship a `deskwt role-init` that supports the role (probe: `deskwt
role-init --help` exits 0), `cellctl desk` lets **it** create the role worktree on first boot — its
last output line is the path — and links `worktrees/<role>` to that tree, so cellctl and the desk
skills agree on the worktree's name and the next boot merges the same tree up to main. A `deskwt`
that is absent or refuses the probe leaves cellctl's own worktree path in charge; `CELLCTL_DESKWT=0`
forces that path.

**Worktree currency.** An existing role worktree is brought up to the fetched `origin/main` with a
real merge — a fast-forward when the tree carries nothing of its own, a two-parent merge commit
when it does — never a rebase, and never left behind. (The earlier `--ff-only`-or-notice arm booted
the desk on whatever the tree was: a role worktree that had ever carried a local commit could never
fast-forward again, so every later boot ran days behind main, silently, until the desk's first
board read said `STALE:drift` and its loop refused every flip — #1157.) On a conflict the generated
single-writer files — `STATUS.md` and `docs/streams/FINDINGS.md`, overridable as the
space-separated `CELLCTL_GENERATED_FILES` — are taken from main outright, never hand-merged; any
**other** conflict **stops the boot**: the merge is aborted, the tree is left exactly as it was,
the conflicting paths are named, and nothing is launched. Resolve by hand (`git -C <worktree>
merge <sha>` — merge, never rebase), then re-run. Inside the session, `deskboot`'s own
`worktree-current` step re-proves the same thing against the same `FETCH_HEAD` and refuses a tree
that is behind, so a hand boot that skipped the launcher is caught too.

Each window is named **`<cell>-<short role>`** — the role without its `-desk` suffix, except
`the-desk`, which keeps its full name (`<cell>-the-desk`, `<cell>-pr-review`, `<cell>-verify`,
`<cell>-intake`, `<cell>-worker`). That one string is used for **both** surfaces: `DESK_SESSION`, the
roster beacon, and `claude --name`, the session's display name — so the cell's coordinator sees the
same identity in the roster and in its agent listing rather than two names for one window. A
non-claude harness gets a **`-codex`** suffix on that name (`<cell>-<short role>-codex`, or
`<cell>-<role>-<UTC stamp>-codex` on a house cell), so which harness a window is on is visible from
the roster the same way the model is.

Two details in the boot are there for a reason. The shared `fetch` is **serialised with a lock
directory**, because several windows starting at once fetch the same `.git` and race on the ref lock.
And a `fetch` that exits non-zero from that race has still written `FETCH_HEAD` — which is the only
thing the boot reads — so it is reported as a notice and the boot continues.

**The whole cockpit:**

```bash
cellctl up <cell> [--role <name>]... [--no-the-desk] [--no-attach] [--cockpit auto|tmux|herdr|orca] \
                  [--lease-wait <duration>] [--plan | --apply <plan-id>] [--json] \
                  [--automate '<cron>'] [--model <m>] [--provider <name>] [--harness <claude|codex>] \
                  [CLAUDE_CONFIG_DIR]
```

`up` **converges** the cell: it brings every targeted role to running and leaves a running role
alone, so it is safe to run again on a half-up cell. Targets are the roles in `ROLES` (plus
`the-desk` unless `--no-the-desk`), or exactly the roles named by `--role <name>` (repeatable;
`--no-the-desk` and `--with-the-desk` stay as aliases). Each target is classified from its cadence
lease (`run/cadence/<role>/owner.lock`):

| Disposition | Meaning | What `up` does |
|---|---|---|
| up | the lease is held by a live process | row `already-up`; never relaunched, its window never touched |
| stale | a running checkpoint with no live holder | row `failed`, naming the verb that clears its class (below); plain `up` never reconciles it |
| absent | no lease holder, no checkpoint | its window is opened |

A `k8s` cell has no cadence leases. There a role is up when a process of the same user runs that this
cell started as that role's desk, and absent otherwise; it is never stale.

Windows are opened **one at a time**: role N+1 opens only after role N has taken its lease and
passed the scratch sweep, or has failed. On a `k8s` cell it waits for role N's desk process instead.
`--lease-wait` (default 2m) bounds how long `up` waits for one role; a window that never takes its
lease, or whose desk process never starts, is a `failed` row. On an existing cockpit
session `up` adds only the missing windows. A cell with a `deskd` window or a configured comms
window starts those first, as before.

A launch that ends before its role child starts leaves its last error line in
`<cell>/run/cadence/<role>/launch-error.json` (mode 0600), and `up` shows that line in the role's
row at once, since the window it was printed in is gone. It is the one message the launch exited
with, not a copy of the window: what looks like a credential, and control and bidi characters, are
taken out, and it is cut at 600 bytes. `up` removes an older record before it opens a window. A window that was killed leaves
no line, and its row says only what the lease shows.

It ends with one table, one row per targeted role: `up`, `already-up`, `reconciled+up`, `scheduled` or `failed`
(with the first line of the error, verbatim). `scheduled` is a cadenced role that took its lease and is
resting until its next pass is due (its last pass was under one interval ago): it has no role child yet,
and the detail names the next due time. The exit code is 0 when every role is `up`, `already-up`,
`reconciled+up` or `scheduled`, otherwise 1. `--json` prints the `cell-op-result` document
([the machine seam](cellctl-machine-seam.md)) with one entry per role and nothing else on stdout.

**Stale roles.** A hand-closed window leaves a checkpoint behind; `up` does not clear it for you.
`cellctl up <cell> --plan` writes ONE plan that clears every stale role among the targeted roles (`--role` limits them; otherwise the cell's `ROLES`) and stale comms state (it works off a
terminal and changes nothing else; with nothing stale it writes no plan). `cellctl up <cell>
--apply <plan-id>` works on a terminal only: it shows the plan, takes the typed confirm,
re-measures each role, clears the stale state and then launches the targets, reporting the cleared
roles as `reconciled+up`. A role that came alive between plan and apply is refused `plan-stale`
(exit 5), naming the role, and nothing is launched. Stale comms state is refused the same way,
with the reconcile inventory and a pointer to the verb that clears it.

**Plan ids.** Every `--plan` names its plan with two lowercase words and a hyphen, such as
`amber-falcon`, and ends with the line `apply on a terminal: cellctl up <cell> --apply
amber-falcon`. The words come from fixed lists built into `cellctl`. An id is never reused within
a cell, including the ids of plans already applied. A plan stored with an older 24-character hex
id still applies by that id. The id only finds the plan: apply still shows it and asks for the
typed confirm code, one lowercase word chosen from the plan's digest and never a word of its id.
A plan stored with the older 8-hex-character confirm code is refused `plan-invalid`, naming the
retired form; make the plan again.

`--plan` clears only a role whose checkpoint names a supervisor that has exited (the *dead* class).
The stale row names the verb that accepts the role's own class:

- **dead**: `cellctl up <cell> --plan`, then `--apply <plan-id>`.
- **alive or could-not-check** (a role-marked process is still running, no owner record survived
  with a start time, or the checkpoint is unreadable or names another cell or role): once the
  prior harness and all its children have stopped (the row lists any role-marked pids still
  running), `cellctl cadence <cell> recover <role> --confirm-stopped`, then `cellctl up <cell>
  --role <role>`. Stale comms state names `cellctl comms <cell> recover --confirm-stopped`.
- **lease could not be probed**: neither verb can clear it, since both take the lease. Once the
  prior harness and all its children have stopped, repair the lease file by hand, check the role
  with `cellctl cadence <cell> status <role>`, then run `cellctl up <cell> --role <role>`. This row
  lists no pids: a role whose lease could not be probed is never treated as free, so its marked
  processes are not inventoried. An empty list here does not mean nothing is still running.

When `--plan` finds stale state but nothing it can plan, it still returns could-not-check (exit
code unchanged) and prints one line per role naming that role's recovery.

`--model <m>` applies the per-run override (see *Pinned models* below) to **every** role window this
run opens, the-desk included — there is no per-role `--model-<role>` form, since that case is
already `cellctl desk <cell> <role> --model <m>` on the one window that needs it. It is a live
cockpit's `cellctl desk <cell> <role>` invocation itself that carries `--model`, so the window that
actually boots resolves the same override the plan named. `--provider <name>` threads onto every
role window the same way, for the same reason — see *Providers* below.

`cellctl up <cell> --dry-run` (or `DRY_RUN=1 cellctl up <cell>`) prints the resolved cockpit and
each role's disposition (an absent role shows the command its window would run) and launches
nothing. On a house cell, stale comms checkpoints and orphaned processes carrying the cell's
marker are inventoried by pid and start time; `up` refuses them with the whole inventory and a
pointer to the verb that clears them: `up --plan`, then `up --apply`, for a dead record or orphans
alone, otherwise `cellctl comms <cell> recover --confirm-stopped` (see the stale-row recovery list
above). A dry run prints the inventory and plan
and changes nothing. `cellctl desk <cell> <role>` runs the same preflight for its one role. See
[Reconcile preflight](cellctl-cadence.md#reconcile-preflight). `--harness <h>` overrides `CELL_HARNESS` for **every** role window this run opens (the-desk
included — there is no per-role `--harness-<role>` form) by threading `--harness <h>` onto each
role's own `cellctl desk <cell> <role>` invocation; `[dry-run] harness=<h> — applied to every role
window below` announces it once. See *Harnesses* below.

**`the-desk` is a default window, not an opt-in.** It is first in `ROLES_DEFAULT`; if a hand-edited
`cell.env` `ROLES` omits it, `up` prepends it anyway, and the `the-desk` window is the one selected
when the session comes up. `--no-the-desk` opts out and leaves the four loop roles. `--with-the-desk`
is accepted and does nothing — it was the flag when the coordinator was opt-in, and silently
ignoring it is better than failing a command that asks for what already happens.

Each window re-invokes `cellctl` by its **absolute** path, resolved once at startup (the running
executable's own path). A tmux window runs in the cell directory, where a relative invocation path
(`./cellctl`) does not resolve.

**Down:**

```bash
cellctl down <cell> [--keep-deskd] [--only-desks] [--cockpit auto|tmux|herdr|orca]
```

Kills the session and this cell's `deskd` — matched on its own `--config` path, so another cell's
`deskd` on the same laptop is untouched. `--keep-deskd` leaves it standing. The tmux session is
torn down whichever cockpit resolves, and what a non-tmux cockpit opened is closed where that
cockpit offers a verb for it and **named for you to close by hand where it does not**. With
`--only-desks` the other tabs of the cell's Herdr workspace and the other Orca terminals of its checkout
stay open, and so does the one in which you type it.

`down` then `up` is a round trip: no `up --plan` or `cadence recover` is needed in between. A
cadence role's supervisor is stopped first, by a stop request the role's next launch clears (a stop
an operator wrote stays). Each interactive role is waited for after the close, with one 20-second
bound, and its checkpoint is left finished; when that cannot be proved, `down` exits 1 and names
`cellctl up <cell> --plan`. [Host desk cadence](cellctl-cadence.md#stop-and-recovery) has the evidence
rule.

A role session can leave processes behind, such as a background loop its harness started in a
process group of its own. On a house cell, `down` lists what each role session has started (the
process tree under the supervisor that holds the role lease) before it signals anything, and once
that session is over it ends what is left, with the same SIGTERM, 5-second grace and SIGKILL the
reconcile preflight uses, re-checking each process by pid and start time. It prints each process it
ends. Everything else still descended from a stopped session is ended, a helper it started to serve
others included, but never another `cellctl` and everything under it, a process of another cell or
another user and everything under that, or the process running `down` and what it runs under. Nor
does it end a process that hosts one of those, such as a tmux server the session started that now
holds another role's window: `down` names that process and the one under it, and leaves both
running for you to stop by hand. A loop an interactive session detaches while `down` is already
running can be missed. A session `down` did not stop (a surface left for you to close by hand) keeps its
processes. A process `down` cannot tie to a session it stopped is left running; one that carries
the cell's marker for a role no window owns is named with its pid and, where one is known, its
top-level parent. That includes a loop already detached before `down` ran, and on macOS a shell
loop is named only while one of the commands under it carries a readable marker
([Reconcile preflight](cellctl-cadence.md#reconcile-preflight)). Scrubbed and container cells
have no per-role lease and are not covered.

`cellctl down <cell> <role>` closes **one** role. It applies only to a role that is already paused
or drained: a role that is not is refused `role-busy` before any plan is shown, and `down` never
pauses it for you, so declining the confirm leaves the cell exactly as it was. Run
`cellctl pause <cell> <role>` (or `drain`) first. It stops that role's cadence alone, re-measures the role idle, re-verifies the role's
surface identity against the live cockpit, and issues exactly one single-surface close
(`tmux kill-window -t <id>`, `herdr tab close <tab>`, `orca terminal close --terminal <h>`), then waits
for an interactive role's owner and ends that session's leftovers as the cell-wide `down` does. It never
closes a session, a workspace, a sibling's window or another cell's. A role with no surface receipt,
or a cockpit build without the close verb, is refused `per-role-close-unsupported`, and only the
cell-wide `down` can close it.

### Lifecycle — `pause`, `resume`, `drain`, `cycle`

```bash
cellctl pause  <cell> [role...]
cellctl resume <cell> [--foreign <stop>]
cellctl drain  <cell> [role...] [--timeout 20m] [--handoff-wait 60s] [--now]
```

These verbs are adapters onto the runner-lifecycle states and transitions in the cell operator
surface proposal (`docs/proposals/non-ci-architecture/21-cell-operator-surface.md`, §Lifecycle
states and transitions). The role states are `running`, `pausing`, `paused`, `draining`, `drained`
and `stopped`, and anything that proposal does not define is refused. The verbs' meaning is the
transitions, not the files behind them.

- **`pause`** stops new work at the next tick boundary: no new cadence pass, dispatch or claim. Work
  already running finishes. Pausing a paused role does nothing.
- **`resume`** lifts only the stops `pause` created, each checked by identity. A stop that someone
  else set, such as `DISABLED`, `STOP`, `STOP.<role>` or a cell stop that existed before the pause,
  stays where it is, and the result names it. `--foreign <stop>` lifts one of those by name, and only
  on the operator's terminal confirm.
- **`drain`** pauses, then waits for every targeted role at once: to be idle, and for its desk to
  write its handoff record. It polls at most every 10s. `--timeout` bounds the whole wait, work in
  flight and handoff records together. Inside it, each desk has `--handoff-wait` from the moment its
  role is idle, so silent desks cost that wait once, not once each. A desk that writes no record in
  time gets the fallback record below, and the result names it. The roles are then stopped through
  the per-role `down` above. The time the operator takes to type the confirm code for an interactive
  role does not count against `--timeout`. A drain never cancels an external effect already in flight. If
  work is still running at the timeout, the drain exits 1 (`partial`, `role-busy`), leaves those
  roles up and paused, and names `drain <cell> --now` and `resume <cell>` in `next[]`. If the idle
  signal cannot be read, the drain ends `could-not-check` and stops nothing.
- **`drain --now`** waits only `--handoff-wait` for handoff records. It then plans the stop of every
  targeted role and lists each claim still held as **abandoned: an unknown outcome to reconcile**,
  in the plan, in the result's `actions[]` and in the role's handoff record. It is applied only by
  the interactive confirm.

**The idle signal, per mode.** A cadence-mode role is idle between passes when it holds no dispatch
claim. For an interactive role, the checkpoint stays `running` for as long as the harness lives, so
it says nothing about idleness. cellctl measures the claims and the harness's extra children, and
reports the harness turn itself as **could-not-check**, which is never treated as idle. As a result,
an interactive role is stopped only through the operator's terminal confirm, on a plan stating that
harness idleness was not measured.

**Expect `drain --now` for an interactive role.** The harness's long-lived helpers are recorded
once, when its lease confirms. Any process the harness starts after that, such as a tool server
it keeps open, counts as an extra child for the rest of the session. A timed drain of such a role
therefore usually ends at `--timeout` with `partial`/`role-busy`. That is the safe direction: it
never reads a busy harness as idle. Check the role yourself and finish with `drain <cell> <role>
--now`.

**A k8s cell** keeps no lease for its desks, so these verbs read which desk runs from the process list, by
the cell marker each desk carries. The helpers are then the processes that a desk started in its first 30
seconds; any later one counts as work.

**Every state change needs a terminal** on stdin and stdout. Off a terminal, each of these verbs is
refused `not-interactive` and changes nothing, and `--plan` prints what would be done. A transition
request recorded in a file under the cell is a request, never authority. Only `pause`, a timed
`drain` and a per-role stop of a role already paused or drained are ever taken from a record. The
stop is taken only after the role re-measures idle, whatever the record says about it. `resume`,
`start`, `restart`, `cycle`, `drain --now` and a foreign-stop lift always need the terminal; `cycle`
takes its typed confirm before it pauses anything. Every verb emits
the `cell-op-v1` result (`--json`).

**The handoff record.** A desk asked to drain writes a short record of the claims it held, the PRs it
was driving, the decision it was waiting on and what it was doing. The next boot reads it before the
first sweep. The shape is stated once, in
[`plugins/assay/references/handoff-note.md`](../plugins/assay/references/handoff-note.md). If the
desk writes no record by the deadline, cellctl writes a fallback naming what it measured.

**Interim mechanism.** Today the transitions are implemented on the existing stop flags and cadence,
behind one internal interface in `tools/desk/cmd/cellctl/lifecycle.go`:

- a pause is a cell stop flag in the config home, created only when absent and recorded with its
  identity;
- the per-mode idle signal is the cadence checkpoint plus the dispatch claims;
- the handoff record is `run/handoff/<role>.md` under the cell.

This is the first implementation, not the design. The runner lifecycle and its coordination store
replace it, and the proposal above records that migration.

#### `cycle` — drain, sync, check, restart

`cellctl cycle <cell> [role...]` takes each role window (default: the cell's `ROLES`, each name checked
against the known roles like a named one) through drain,
sync, check and restart, one role at a time. The first role that does not come back stops the cycle,
so a bad pin never takes down more than one role. `--all-at-once` drains every targeted role together.

**The confirm comes first.** Before it pauses, drains, stops or restarts anything, the cycle shows its
plan — one line per targeted role, saying whether it will be cycled or skipped as down — and takes the
typed confirm code on the terminal, through the one apply path every state-changing verb uses
([`spec/cell-op-v1.md`](../spec/cell-op-v1.md) §6). A wrong or absent code ends the cycle
`refused`/`confirm-mismatch` with nothing changed; a role whose state changed between the plan and the
code ends it `plan-stale`. This holds on every path, `--all-at-once` and `--force-after-timeout`
included, and when every targeted role is down. The confirms named in the steps below, for an
interactive role's stop and a stop forced after a timeout, come on top of this one.

1. **Stop new work and drain.** This is `drain` itself, bounded by `--drain-timeout` (default 30m),
   handoff records included. A stop forced after that timeout (`--force-after-timeout`, below) first
   gives the desks up to one more `--handoff-wait` to write their records.
   An interactive role's stop needs the operator's confirm, as it does under `drain`; a declined
   confirm stops nothing, and the cycle lifts its own stop so the role keeps running. On timeout the
   role is not restarted. The cycle lifts its own stops so the role keeps running, names each claim
   still held, and exits non-zero. The cycle stamps each stop flag it creates with its own
   invocation id in the pause record, and every lift it makes, on success, decline or timeout, lifts
   only those. A pause it did not create is kept on every path: one the operator set before the
   cycle, or set on a different flag while the cycle waited. A pause asked for on the very flag the
   cycle holds is not recorded as a second claimant: `pause` reports "already paused", and the cycle
   lifts that flag at its next step. A role under a stop the cycle did not create is not restarted,
   because the cadence guard stops its supervisor before the first heartbeat is written: the cycle
   still syncs and checks it, leaves it down with the stop kept, ends partial, and `Next` names the
   verb that clears the stop it found, then `cellctl up <cell> --role <role>`. An operator's cadence
   `STOP` is cleared by `cellctl cadence <cell> resume <role>`. A pause in the pause record is cleared
   by `cellctl resume <cell>`, which lifts every pause recorded in the cell, not only this role's. Any
   other stop flag is lifted only by name, with `cellctl resume <cell> --foreign <flag>`. The role's
   own cadence `STOP` that the drain's `down` wrote (body `cellctl down`) is not such a stop: the
   launch removes it, so the role is restarted. A stop recorded with the cycle's own id that is still
   there is reported as a lift the cycle could not make, not as an operator's pause. Under
   `--all-at-once`, a role the cycle ends before reaching is reported down, and `Next` names
   `cellctl up <cell> --role <role>` for it. Under `--all-at-once`, a role the drain had already
   stopped before the timeout is reported down, its stop is lifted, and `Next` names
   `cellctl up <cell> --role <role>` to bring it back. With `--force-after-timeout` it plans the stop the way
   `drain --now` does, listing each held claim as abandoned, and applies it only on the confirm. A
   forced confirm that applies only in part reports the roles whose stop applied the same way: down,
   stop lifted, `up` in `Next`.
2. **Sync and check.** The role's harness placement is brought to the marketplace pin
   (`extraKnownMarketplaces.assay.source.ref` in the role worktree's `.claude/settings.json`). The
   pin must be a strict release version, `X.Y.Z` with an optional leading `v`. Any other value is
   could-not-check, and it is never compared or printed into a remedy:
   - **claude:** `claude plugin update assay@assay -s project` in the worktree, with the settings
     bytes restored afterwards. The worktree's project record is then read back and compared with
     the pin. A record that differs from the pin, behind or ahead of it, fails the check and names the
     remedy: re-point the marketplace to the pin, then uninstall → install. The cycle never uninstalls.
     "Checked" on this path means the record's version equals the pin; unlike the cursor path it does
     not verify the bundle's content or its marketplace source. The `settings.json` restore keeps the
     file's own mode, even when the update replaced the file with the same bytes. A mode that cannot
     be read before the update is could-not-check.
   - **cursor:** the cell's own desk-tools `deskinstall` (under `DESK_TOOLS_BIN`, never the first
     one on `PATH`), run as `deskinstall --harness cursor --forge <CELL_FORGE> --release v<pin> --check`,
     placing on drift and checking again.
   - **codex:** no placement mode exists, so the check is could-not-check.

   A failed check leaves the role down and says why. A could-not-check one restarts the role, and the
   cycle's outcome is could-not-check, never ok.
3. **Restart.** The window reopens as `up <cell> --role <role> --no-attach` does, and its cadence is
   resumed. That child `up` has no terminal on stdin, so unless `CELL_ATTENDED=1` is already set it
   runs unattended even when `cycle` is on a terminal: a deskd that is down is not stood. Run
   `cellctl up <cell>` on a terminal to stand it.
4. **Heartbeat.** The cycle waits up to `--heartbeat-wait` for a heartbeat in the role's cadence
   checkpoint that is newer than the restart and not dated past now (plus a five-minute clock skew), so a
   future-dated checkpoint is not a fresh heartbeat.

The report is one line per role (`report:<role>`): drained or forced, the plugin version before and
after, and the heartbeat. A role that was down before the cycle is skipped and says so.

**List:** `cellctl ls` prints the cells under the cells root. No cells is not an error.

**Persisting a `cell.env` change:** `cellctl set <cell> KEY=VALUE [...]` — see *Pinned models* below
for the common case (a model pin) and *`cell.env`* below for the full key list.

---

## Cockpits

A **cockpit** is only the surface the role windows appear in. Nothing else about a cell changes
with it: the per-role locked worktree, the roster beacon, the pinned model, the shim `PATH` and the
`/assay:<role>` first prompt are identical in all three, and every window runs the same command —
`cellctl desk <cell> <role>`. No cockpit is ever required.

```
CELL_COCKPIT=auto        # cell.env: auto (default) | tmux | herdr | orca
cellctl up <cell> --cockpit herdr    # override for this run
```

### What `auto` picks, and why

`auto` resolves by **presence on PATH** — never a flag someone has to remember, the same stance
the per-item worktree arm takes:

1. **`herdr` on PATH** → herdr. It has labelled tabs and a semantic agent state
   (`idle | working | blocked | done`), so the five desks show what they are each doing in its
   sidebar rather than as five anonymous panes, and its background server keeps them alive.
2. **else `orca` on PATH *and reachable*** → orca. Its CLI is a thin client of its desktop app, so
   an `orca` binary alone is not enough: `cellctl` runs a cheap read verb first, bounded natively —
   `timeout`/`gtimeout` when either is on PATH, else a background-and-watchdog fallback that needs
   no external binary — so the probe returns within the bound regardless of how the CLI itself
   behaves when its app is closed, and an app that does not answer **falls through** rather than
   failing.
3. **else** → tmux, the always-works arm.

An **explicit** cockpit — `--cockpit <v>` or `CELL_COCKPIT` — that is not available is a refusal
naming exactly what is missing (`herdr is not on PATH`; `orca is on PATH but its desktop app is not
reachable`), never a silent fall-through to something else. `--cockpit` beats `cell.env`, which
beats the default.

### Which one was chosen

Every `up`, `down` and `check` says so, in one line, with the reason:

```
[cockpit] herdr (auto: on PATH)
[cockpit] tmux (fallback: no herdr/orca on PATH)
[cockpit] tmux (orca on PATH but app unreachable)
[cockpit] orca (explicit: --cockpit)
```

`cellctl check <cell>` carries the same resolution as a precondition row, and states orca's
reachability whenever orca is installed — so "which surface will my windows appear in, and why" is
answerable before booting rather than after.

### One value per cell: `ASSAY_COCKPIT`

The cockpit is also where the worker-desk role cuts each dispatched item's worktree (its
*Cockpit-aware worktree creation* step), so the same choice governs both. Every host role window
`cellctl desk` opens — on its own, or as one of the windows `up` opens — carries the **resolved**
cockpit in its environment as `ASSAY_COCKPIT`:

| `CELL_COCKPIT` / `--cockpit` | `ASSAY_COCKPIT` in the window | The worker-desk worktree arm |
|---|---|---|
| `auto` (default) | what `auto` resolved to — `herdr`, `orca` or `tmux`; never `auto` itself | that cockpit's |
| `herdr` / `orca` | the same value | `herdr worktree create` / `orca worktree create` |
| `tmux` | `tmux` | the plain `git worktree add` — no cockpit CLI needed |

- `desk` resolves exactly as `up` does (`--cockpit` beats `cell.env`, which beats `auto`), and an
  explicit cockpit that is not available is **refused** there too, naming what is missing — it is
  never exported as some other value. `up` passes each window the cockpit it resolved
  (`--cockpit <resolved>` on the window's `cellctl desk` command), so a one-run `up --cockpit`
  override reaches the windows as well.
- The cell's value always wins over an `ASSAY_COCKPIT` the launching shell happened to carry.
- `cellctl check <cell>` prints the value and the arm it selects on the line after the cockpit row:
  `ok    ASSAY_COCKPIT=tmux exported into every role window (worker-desk worktree arm: plain git worktree add, no cockpit CLI needed)`.
- A scrubbed cell retains private tmux as process owner. An explicit Herdr setting
  displays that session. The [scrubbed process policy](#process-isolation) blocks
  child worktree creation and branch deletion regardless of display.
- An `--automate` run (below) carries no cockpit value; the cockpit launches it.

With no cell at all, nothing exports `ASSAY_COCKPIT`, and the worker-desk step keeps its own
presence-on-PATH order. That skill also accepts `supacode` and `plain` as values an operator may
export by hand; `cellctl` has no supacode window shape, so it never exports that one — a cell's
windows never select supacode, whatever is on `PATH`, until such a shape exists.

The worker-desk step refuses a named cockpit only when its CLI is not on `PATH`. A named cockpit
whose installed build cannot pin the base or the per-item path still falls through to the plain
`git worktree add` there, exactly as it does with nothing set — the value chooses a cockpit, it
never makes one required.

Resolving the cockpit at every `desk` boot means a host with `orca` installed runs the same
bounded reachability probe `up` and `check` already run (`orca repo list`, `CELLCTL_ORCA_TIMEOUT`
seconds, 5 by default) once per window, dry runs included.

### The three shapes

| Cockpit | What `up` opens |
|---|---|
| **tmux** | a session `<cell>-cell`: the `deskd` window (only when the cell has one, i.e. `DESKD=1` on a house cell), the comms window when comms is configured, then one window per role. Whichever window comes first creates the session; a cell with no deskd gets no placeholder window |
| **herdr** | one **labelled tab per window**, labelled with the bare window name (`<role>`, `deskd`): the workspace already carries the cell's name, so herdr's agents window reads `<cell> - <role>`. A receipt or tab from an older build labelled `<cell>-<role>` is still recognised by a per-role `down`. Each tab is fed the same `cellctl desk <cell> <role>` command every other cockpit runs (via `herdr pane run`, into a pane the tab's own `tab create` cut). The `deskd` window is a tab too when the cell has one (`DESKD=1` on a house cell); a cell with no deskd gets no placeholder tab. If herdr has no window (a "workspace" in herdr's own grammar) open yet, `up` starts one first — the same trigger point and create-if-absent shape as tmux's `<cell>-cell` session — before any tab lands; an already-open window is unchanged |
| **orca** | one **terminal per role** under the cell directory (registered with Orca via `orca repo add` first — Orca 404s an unregistered path), running the same `cellctl desk` command; or, with `--automate`, one scheduled automation per role instead |

### The `--automate` recipe (orca only)

```bash
cellctl up <cell> --cockpit orca --automate '*/30 * * * *'
```

One automation per role on that trigger, each fronted by an **exit-code precheck** —
`cellctl check <cell>`, which is exit-code honest (0 when every precondition holds, 1 when one does
not). A tick on a cell that is not fit to boot records a skipped run and launches no model at all.
`--automate` is refused on any other cockpit rather than quietly ignored.

Two limits worth knowing before you use it. A scheduled run is launched by the cockpit, not by
`cellctl`, so it does **not** carry the cell's shim `PATH`, `DESK_ROOTS` or pinned model — use the
live-terminal shape where those matter. And automations **outlive `cellctl down`** on purpose:
taking the windows down is not the same act as cancelling a schedule, so `down` names them rather
than deleting them.

### Fall-through rules

These cockpit CLIs move fast, so every verb and flag whose spelling `cellctl` cannot see is
**probed from `--help` at run time**, never hard-coded as a truth that may have drifted:

- herdr hosts the composite `cellctl desk` command via `herdr pane run <pane_id> <cmd>`, on a pane
  from `herdr tab create` — **not** `herdr agent start`, whose `-- AGENT_ARG...` list is appended
  directly to the KIND's canonical executable rather than run as a wrapping shell command (verified
  live against herdr 0.8.2), so it cannot host cellctl's fetch-worktree-shim-then-exec sequence. A
  build with no `tab create` or no `pane run` is a refusal naming `--cockpit tmux`, because nothing
  could host a window; `herdr down` looks up each window's tab by label (`herdr tab list`) and
  closes it by `tab_id` (`herdr tab close <tab_id>` — real herdr has no `--label` on `close`);
  before any of that, `up` checks `herdr workspace list` (herdr's own noun for what this file calls
  a "window") and, finding none open, brings one up itself with
  `herdr workspace create --label <cell>-<the first window>` — mirroring the tmux arm's
  `tmux has-session || tmux new-session` — before creating a single tab, dropping the workspace's
  own auto-seeded default tab once the cell's real tabs exist in it. A build that cannot list or
  create workspaces, or whose `workspace create` fails, is a refusal naming herdr and the exact
  command tried, never a silently-opened nothing (#985);
- orca's create-a-terminal verb and its command / worktree-selector / name flags are read from its
  own help (`--worktree path:<dir>`, not `--cwd` — orca advertises no such flag on this verb). Where
  the verb or the command flag is absent, `cellctl` **prints the exact per-role commands to run by
  hand** and refuses, rather than guessing a spelling; `orca down` closes everything for the cell in
  one call (`orca terminal close --worktree path:<cell-dir> --all`) when the build advertises it;
- `--automate` refuses unless `orca automations create` advertises the flags the shape depends on —
  above all `--precheck`, which is the whole point of it;
- anything a cockpit cannot close on `down` is **named**, never left unsaid.

In every one of these cases `--cockpit tmux` is the answer that always works.

---

## Pinned models

**Every role window launches on a model named in `cell.env`. The CLI default is never used.** A
default that moves under a running cell changes what five long-lived loops do without anything in the
cell saying so, which is the kind of drift a cell exists to keep out.

```
DESK_MODEL_DEFAULT=sonnet     # every role that has no override
DESK_MODEL_the_desk=fable     # per-role override: the role name with `-` replaced by `_`
DESK_MODEL_intake_desk=opus   # the intake role's judgment work needs a strong tier
```

An override is `DESK_MODEL_<role>` with hyphens replaced by underscores — `DESK_MODEL_the_desk`,
`DESK_MODEL_review_desk` (a pin still set under the retired `DESK_MODEL_pr_review_desk` is honoured when the new key is unset), `DESK_MODEL_verify_desk`, and so on. Values are whatever
`claude --model` accepts: an alias (`fable`, `opus`, `sonnet`, `haiku`) or a full model id, including
a long-context variant. `DESK_MODEL_DEFAULT` itself falls back to `sonnet` if `cell.env` omits it, and
`cellctl new` scaffolds all three lines above so a fresh cell is pinned from the start.

**Why the defaults are shaped that way.** The four loop roles are mechanical dispatchers: they read a
board, claim an item, open a worktree, and hand the actual judgment to the agent they dispatch. The
coordinator window is where judgment happens in the loop itself. So the loops get the cheaper model
and `the-desk` gets the top tier available — and the loops' pin can be moved per cell, which is the
point of putting it in `cell.env` rather than in the launcher's source.

**The intake role is the exception among the loops.** Its skill reserves its judgment work (triage,
decision authoring, scoping, recording a handoff for every issue it judges) for a strong model tier,
and a session on a lower tier is told to do mechanical work only. A cell whose intake role started on
`sonnet` therefore judged nothing until an operator noticed. New cells scaffold
`DESK_MODEL_intake_desk=opus` (`opus` is the strong-tier alias), and the seeded provider defaults give
`intake-desk` tier `strong` under every provider. The cost is a stronger model for that one role;
removing the line returns the role to `DESK_MODEL_DEFAULT`. Which tier alias means which model is owned
by the alias table in `policy.go`, not by this section.

**Which of the two settings applies depends on the cell kind.** Two mechanisms decide a role's model
and the first wins outright:

| Cell kind | What decides the model | Where the intake change lives |
|---|---|---|
| house or k8s cell with `CELL_MODEL_POLICY` | that policy file, whole | nothing here rewrites a policy file; edit it |
| house or k8s cell with no policy, and a shared `CELLS_ROOT/providers.json` | the provider defaults: that file, with the cell's own `providers.json` (or the file `CELL_PROVIDER_OVERRIDES` names) merged over it key by key; the `DESK_MODEL_*` pins are not read | the seed `providers.json`, which `cellctl providers init` copies once |
| house or k8s cell with no policy, no shared `providers.json`, and no `CELL_PROVIDER_DEFAULTS` or `CELL_PROVIDER_OVERRIDES` | the pins in `cell.env`, read as on a container cell. A freshly scaffolded house cell is in this state until someone runs `cellctl providers init` | the scaffolded `DESK_MODEL_intake_desk` line |
| container or scrubbed cell | the pins in `cell.env` (container and scrubbed cells never take provider defaults) | the scaffolded `DESK_MODEL_intake_desk` line |

**Moving an existing installation.** No existing `cell.env` and no existing provider-defaults file is
rewritten by an upgrade, and `cellctl providers init` never overwrites a file that exists. Three ways,
by reach:

- **Every cell:** set `intake-desk` to tier `strong` in the shared `CELLS_ROOT/providers.json`.
- **One cell:** put only that key in the cell's own `providers.json`, for example
  `{"providers":{"anthropic":{"desks":{"intake-desk":{"tier":"strong"}}}}}`. It is merged over the
  shared file, **so the shared `CELLS_ROOT/providers.json` must already exist.** With the shared file
  absent and a per-cell file (or a `CELL_PROVIDER_*` setting) present, `cellctl desk`, `up` and `check`
  refuse with `cannot read provider defaults`, and the cell cannot launch. Run `cellctl providers init`
  first if the shared file is missing, knowing that creating it moves every house or k8s cell without
  a policy from reading its pins to reading the provider defaults.
- **A cell that resolves through neither a policy nor provider defaults** (a house or k8s cell with no
  shared `providers.json`, and a container or scrubbed cell): `cellctl set <cell> DESK_MODEL_intake_desk=opus`.

A running window pins the SHA-256 of the policy it launched under and refuses once that file changes,
so **changing a provider-defaults file a running cell reads requires restarting that cell's windows.**

**A pin the cell does not read says so.** `cellctl set <cell> KEY=VALUE` (and the role sugar) writes a
model pin as before, with the same exit code, and then prints one notice on stderr when the cell's
current resolution will not read it: the cell resolves through a model policy or provider defaults
(the notice names the key and the file or files that decide, the shared provider-defaults file and the
per-cell override path), or the key belongs to a pin namespace the cell's harness does not read (it
names the namespace the harness reads; the role-sugar call that names `--harness` chose its
namespace on purpose and gets no namespace notice). A pin written ahead of removing a provider-defaults file is
legitimate, so the write is not refused; `cellctl desk --set` refuses in the same situation because it
cannot persist what it was asked to.

**The coordinator's pin cannot be moved down to Opus.** `opus` is no longer the top tier, and the
coordinator role is defined to run on whichever model is. `cellctl desk <cell> the-desk` (including
its `DRY_RUN=1` plan) and `cellctl check` both refuse a resolved `DESK_MODEL_the_desk` that is the
`opus` alias or a `claude-opus-*` id — whether that value came from `DESK_MODEL_the_desk` itself or
fell through to `DESK_MODEL_DEFAULT` — and print the value plus the variable to change. Every other
role's pin, including `opus`, is untouched.

`cellctl desk` prints the resolved model on its launch line and in `DRY_RUN=1` output, so which model
a window is on is visible without reading the config.

### Per-harness namespaces and the tier-map fallback (`#986`)

**Every harness keeps its own pin namespace — a Claude model name means nothing to Codex, and vice
versa.** `DESK_MODEL_<role>` / `DESK_MODEL_DEFAULT` are the **claude** namespace, unchanged from
above. Codex gets its own: `CODEX_MODEL_<role>` (per-role override) and `CODEX_MODEL_default` (the
harness-wide fallback, no compiled default — see the tier map below). The two namespaces are never
cross-read: pinning `DESK_MODEL_the_desk=fable` says nothing about what `--harness codex` resolves
to, and pinning `CODEX_MODEL_the_desk` says nothing about the claude arm.

```
DESK_MODEL_DEFAULT=sonnet        # claude namespace — every role, absent a per-role override
DESK_MODEL_the_desk=fable        # claude namespace — per-role
CODEX_MODEL_default=gpt-5.6-terra  # codex namespace — every role, absent a per-role override
CODEX_MODEL_the_desk=gpt-5.6-terra # codex namespace — per-role
```

**The tier-map fallback.** A role with *neither* its harness's per-role pin *nor* that harness's
`_DEFAULT`/`_default` falls back to a TIER: `the-desk` resolves at **top**, every other role at
**mid** (the same "coordinator gets the top tier, loops get the cheaper one" split the Why section
above already documents — `fast` exists in the table but is not assigned to any role automatically;
pin a role there directly if you want it). This is what lets a cell pinned Claude-only today (the
common case — every cell `cellctl new` scaffolds is claude-only until an operator adds Codex pins)
boot `--harness codex` with a real, working model name and no manual re-pin:

| Tier | claude | codex |
|---|---|---|
| top (`the-desk`) | `fable` | `gpt-5.6-terra` |
| mid (every other role) | `sonnet` | `gpt-5.6-terra` |
| fast (not auto-assigned) | `haiku` | `gpt-5.6-terra` |

These are the **compiled defaults** (`gpt-5.6-terra` is the one codex model id proven live against
a real build — `docs/codex-smoke-runs/2026-09-12-codex-0.154.0.md` — used for all three codex tiers
until a confirmed cheaper/faster id replaces one of them). Every entry is overridable in `cell.env`
by its own key, the same one-key-one-value override shape `DESK_MODEL_<role>` and
`CELL_PROVIDER_<NAME>_*` already use elsewhere in this file:

```
TIER_MODEL_TOP_CLAUDE=fable
TIER_MODEL_MID_CLAUDE=sonnet
TIER_MODEL_FAST_CLAUDE=haiku
TIER_MODEL_TOP_CODEX=gpt-5.6-terra
TIER_MODEL_MID_CODEX=gpt-5.6-terra
TIER_MODEL_FAST_CODEX=gpt-5.6-terra
```

Resolution order, per role and per the ACTIVE harness (`resolveRoleModel` in
`tools/desk/cmd/cellctl/model.go`): (1) that
harness's own per-role pin, (2) that harness's own default, (3) the tier map, by this role's tier
and the harness's own column. Claude always resolves at step 2 today — `DESK_MODEL_DEFAULT` carries
a compiled default (`sonnet`) — which is exactly what keeps `--harness claude` unaffected by any of
this. A role/harness with nothing at any of the three steps (an operator has, deliberately or by
typo, blanked a `TIER_MODEL_<TIER>_<HARNESS>` entry to the empty string, and set neither the
per-role nor the default pin either) is a clean refusal — `cellctl desk` dies naming every place it
checked, rather than launching a harness on an empty or bogus model name; `cellctl check` surfaces
the same gap as a MISS before boot (see *`cellctl check` — the codex harness block* is a different
row — the per-role rows are covered right below it in *`cell.env`*'s table and by the *`cellctl
check`* section above).

**`--model <m>` is never routed through any of this.** An explicit override — flag or
`DESK_MODEL_OVERRIDE` — passes straight to the selected harness verbatim, on either harness,
exactly as *`--model` — a per-run override* below describes; it is not a namespace or a tier, and
bypasses both.

**`cellctl set` writes to whichever namespace is ACTIVE.** The role-sugar form
`cellctl set <cell> <role> [--harness claude|codex] --model <m>` computes the KEY itself from the
harness given (or, absent `--harness`, the cell's own `CELL_HARNESS`) — `CODEX_MODEL_<role>` on
codex, `DESK_MODEL_<role>` on claude — so `cellctl set <cell> the-desk --harness codex --model X`
writes `CODEX_MODEL_the_desk=X`, never `DESK_MODEL_the_desk`. The plain `KEY=VALUE` form (`cellctl
set <cell> CODEX_MODEL_the_desk=X`) still works too — the role-sugar form is convenience, not the
only path. See *`cellctl set` — persisting a change* below for the shared mechanics (backup,
before/after, `--force`).

### `--model` — a per-run override

Running one role (or a whole cell) on another model for a while does not have to mean hand-editing
`cell.env` first:

```bash
cellctl desk <cell> <role> --model <m>     # this ONE window, this run only
cellctl up   <cell>        --model <m>     # every role window this run opens
DESK_MODEL_OVERRIDE=<m> cellctl desk <cell> <role>   # the equivalent env form, for wrappers
```

`--model <m>` **wins over** `DESK_MODEL_<role>` and `DESK_MODEL_DEFAULT` for that invocation only —
it never touches `cell.env`. `DESK_MODEL_OVERRIDE` in the environment does the same thing for a
wrapper that cannot pass a flag; an explicit `--model` wins when both are given. `cellctl up
--model <m>` threads the override onto **every** role window it opens (the-desk included) by
passing it on to each role's own `cellctl desk <cell> <role> --model <m>` invocation — there is no
per-role `--model-<role>` form, since a single role's override is already `cellctl desk <cell>
<role> --model <m>`.

The source of the value is never left implicit: the `[launch]` line and every `DRY_RUN=1` plan print
`model=<m> (override)` rather than just `model=<m>`, so the transcript shows whether a window is on
its `cell.env` pin or on a for-this-run override.

**The Opus refusal is not an escape hatch via `--model`.** `cellctl desk <cell> the-desk --model
opus` (or a `claude-opus-*` id, or `DESK_MODEL_OVERRIDE=opus`) is refused with exactly the same
message as an Opus **pin** — the rule binds the resolved model, whichever source produced it.

**`cellctl check` is never affected by `--model` or `DESK_MODEL_OVERRIDE`.** It has no `--model`
flag and does not read the env form, so its the-desk-model row always reports what a plain boot —
no override — would resolve to.

**`--model` changes the model *name* only.** A non-Anthropic model still needs
`ANTHROPIC_BASE_URL` / `ANTHROPIC_AUTH_TOKEN` set in the shell that runs `cellctl` — `cellctl`
**inherits** them (they reach the `claude` process it execs, same as any other environment
variable) but does **not** set, validate or manage them itself. Exporting the right pair for the
model you are overriding to is on you.

### `cellctl set` — persisting a change

```bash
cellctl set <cell> DESK_MODEL_the_desk=glm-5.3
cellctl set <cell> KEY=VALUE [KEY=VALUE...] [--force]
cellctl set <cell> <role> [--harness claude|codex] --model <m>   # role-sugar, harness-aware (#986)
```

Rewrites an existing `KEY=` line **in place** (comment lines and every other line's ordering
untouched) or **appends** a key that has no active line yet. Writes exactly **one backup**,
`cell.env.bak-<ts>`, before the first edit of a call — a multi-key `set` is one backup for the
whole call, not one per key. Refuses a key that is not a known `cell.env` key (see the table below;
the `DESK_MODEL_<role>`, `CODEX_MODEL_<role>`, `TIER_MODEL_<TIER>_<HARNESS>` families count as
known for each of the five roles / three tiers / two harnesses; the known keys are those
`cellctl defaults print` lists as a machine-wide default or under *Per-cell keys*) unless `--force`, and a
refusal — unknown key **or** the Opus rule below — touches nothing: no backup, no edit. Prints each
key's before/after value. Applies the **same** the-desk/Opus refusal to `DESK_MODEL_the_desk` as a
live boot and `check` do (codex's `CODEX_MODEL_the_desk` is never subject to it — see *Harnesses*),
and `--force` does not bypass it — `--force` widens which *keys* `set` will touch, not which
*values* the Opus rule allows.

**The third form is role-sugar for the model pin specifically.** It computes the KEY itself from
the ACTIVE harness — `--harness` on this call if given, else the cell's own `CELL_HARNESS` — so
`cellctl set <cell> <role> --harness codex --model X` writes `CODEX_MODEL_<role>=X`, and the same
call with `--harness claude` (or no `--harness` on a claude-pinned cell) writes `DESK_MODEL_<role>=X`
— never the other namespace's key. It needs `--model`; a role name with no `--model` is refused, and
it cannot be combined with a `KEY=VALUE` pair in the same call. See *Per-harness namespaces and the
tier-map fallback* above for why the namespace choice matters.

**Sugar: override now and persist it in one call.**

```bash
cellctl desk <cell> <role> --model <m> --set
```

`--set` applies `--model <m>` for this run **and** persists it — equivalent to `--model <m>`
followed by `cellctl set <cell> DESK_MODEL_<role>=<m>`. Under `DRY_RUN=1` it prints what it *would*
persist and writes nothing — a dry run touches nothing, `--set` included.

**`CELL_HARNESS` is a known key too** — `cellctl set <cell> CELL_HARNESS=codex` persists the harness
pin the same way, with the same value check as the harness flag itself: only `claude` or `codex` is
accepted (not bypassable by `--force`, which only widens which *keys* `set` will touch).

### Every per-run choice — override for one run, `--set` to persist, `show` to read (`#1303`)

Since `#1303` the same shape covers **every** per-run choice, not just the model: the kind (how and
where the windows run), the cockpit, the harness and the provider.

```bash
cellctl desk <cell> <role> [--kind <k>] [--cockpit <c>] [--harness <h>] [--provider <p>] [--model <m>] [--set]
cellctl up   <cell>        [--kind <k>] [--cockpit <c>] [--harness <h>] [--provider <p>] [--model <m>] [--set]
cellctl set  <cell>        [--kind <k>] [--cockpit <c>] [--harness <h>] [--provider <p>]
cellctl show <cell>        [--kind <k>] [--cockpit <c>] [--harness <h>] [--provider <p>] [--model <m>]
```

- **Each flag overrides its `cell.env` key for that run only** (`CELL_KIND`, `CELL_COCKPIT`,
  `CELL_HARNESS`, `CELL_PROVIDER`, the model pin) without touching the file. `--kind` is applied
  *before* the cell loads — the kind's own preconditions are asserted at load, so `--kind house` on
  a cell with no `CELL_ROOTS`, or `--kind container` with no `CELL_CONTAINER_LAUNCHER`, refuses
  right there naming the missing key, exactly as a `cell.env` carrying that kind would. On a
  `peer` cell any `--kind` other than `peer` is refused at load. `--cockpit`
  on a single `desk` window is accepted (and persistable) but drives nothing in that window —
  a `desk` boot opens in the calling terminal; the cockpit is `up`'s concern. A per-run `--kind`
  is reported as `kind=<k> (override)` on the `[dry-run]`/`[launch]` lines.
- **`--set` persists EVERY override given on that invocation**, each to its own key, through the
  same one-backup path `cellctl set` uses (`cell.env.bak-<ts>` first, then each `[set] KEY:
  before -> after` line). An override not given is never re-written. On `desk`, `--model` persists
  to the ACTIVE harness's `<FAMILY>_MODEL_<role>`; on `up` it persists to that key for every role
  window the run opens (the-desk included unless `--no-the-desk`), since that is exactly the set of
  windows the override applied to. `--set` with nothing to persist is refused; the the-desk Opus
  rule and the kind precondition apply to the persisted values as they do to the run.
- **`cellctl set <cell> --kind/--cockpit/--harness/--provider`** is sugar for the matching
  `KEY=VALUE`, validated by the same rules: an unknown kind/cockpit/harness is refused before
  anything is written, and a kind change refuses when the target kind's own precondition
  (`container`: an absolute executable `CELL_CONTAINER_LAUNCHER`; `house`: `CELL_ROOTS`; `scrubbed`:
  `CELL_REPO_SLUG`; `peer`: `CELL_ROOTS`, a `k8s` or `scrubbed` source kind, and every peer custody
  row) is neither already in `cell.env` nor given in the same call — so `cellctl set
  <cell> --kind house CELL_ROOTS=…` in one call passes while `--kind house` alone on an
  un-rooted cell does not, and nothing (no backup either) is written on the refusal. `house` to
  `peer` and any change out of `peer` are always refused. With a role
  name, `--harness` keeps its `#986` meaning — it *selects* the namespace for `--model` and is not
  itself persisted; without a role it is the `CELL_HARNESS` sugar. `--model` on `set` still needs a
  role (the harness-wide default is the `KEY=VALUE` form).
- **`cellctl show <cell>` is a read.** One greppable line per choice — `[show] KEY=VALUE (source)`
  with source `flag` (given on this invocation), `cell.env` (the file's own line), `defaults.env`
  (the machine-wide file supplied it and `cell.env` does not set it — see *Machine-wide defaults*)
  or `default` (cellctl's compiled fallback; the provider prints `unset (default: anthropic)`) — then one
  `[show] model <role>=<m> (source)` line per role, resolved exactly as a plain `desk` boot on the
  shown harness would (`cell.env <KEY>`, `default: <KEY>` for a compiled default, `default:
  tier:<t> (<KEY>)` for the tier map, `flag` for an explicit `--model`). It accepts the same flags
  as `desk`/`up`, so "what would this invocation resolve to" is answerable before booting it, and a
  `--kind` the cell is not provisioned for refuses just as `desk` would. Nothing is launched or
  written.

### Cheap-default reset

A pin that nobody revisits drifts to the most expensive setting and stays there. The reset is the
periodic pull-back for pins nobody chose: a **DEFAULT** model pin older than the TTL is lowered to
the harness's mid-tier model, and people move back up only when they need to.

- **Pin record.** Every model pin written through `cellctl set` (or `desk`/`up --set`) is recorded in
  `<cell>/model-pins.json` with the value the loader reads, when it was set and who owns it. A pin an
  operator sets is **EXPLICIT**: plain `set`, the role form and `--set` all record EXPLICIT, and the
  reset never touches it. Only `cellctl set <cell> ... --default` records a **DEFAULT** pin, one the
  reset may lower; `--default` on a call that sets no model pin is refused. The latest `set` decides
  the kind. Clearing a pin (`KEY=`) drops its record.
- **What moves.** A DEFAULT pin moves only when all of these hold: it is older than the TTL; its
  `cell.env` line is still there, non-empty and equal to the record (a different value was
  hand-edited: that is an operator's choice, so its record is dropped and the pin is explicit from
  then on); the mid-tier model ranks strictly BELOW it (by the
  cell's tier map, then by the Claude family name: haiku < sonnet < opus/fable; a model neither
  places is never moved, and the reset never raises a pin); it is not a claude pin on a provider cell
  (`CELL_PROVIDER` or `--provider`, whose endpoint rejects tier names); and it is not the
  coordinator's model, meaning neither the `the-desk` pin nor a harness default (`DESK_MODEL_DEFAULT`,
  `CODEX_MODEL_default`, `CURSOR_MODEL_default`) while `the-desk` has no pin of its own on that
  harness. EXPLICIT pins and pins with no record (provenance unknown) are never touched. Pin keys are
  the exact per-role and harness-default names; `DESK_MODEL_OVERRIDE` and other keys sharing the
  prefix are never pins.
- **Target.** `TIER_MODEL_MID_<HARNESS>` from the cell's own files (`cell.env`, the machine-wide
  defaults file), else the compiled tier map, never a variable exported in the launching shell.
- **When.** At every `cellctl desk` boot, and on demand with `cellctl models reset <cell>
  [--model-ttl <Nd>]`. Each repin prints one line, `[model-reset] <role>: <old> -> <new> (...)`; a
  boot with nothing to repin prints nothing. Under `DRY_RUN=1` both plan the repin, mark each line
  `[dry-run: not written]` and write nothing. `show` and `check` apply the same rule read-only, so the
  model they report is the one the next boot runs: `show` prints the pending line and tags the role
  row `pending model-reset of cell.env <KEY>`, `check` prints a `warn  model reset pending:` row.
- **Write.** A live reset writes one `cell.env.bak-<stamp>` backup, rewrites `cell.env` atomically
  (temp file and rename) and keeps the previous value in the record (`prev`). Every writer of
  `cell.env` and the record (`set`, a boot, `models reset`) holds `<cell>/.model-pins.lock`; a boot
  that cannot take it within a few seconds skips its reset with one `[model-reset] skipped` line.
  The lock is a directory holding the owner's pid. A dead owner's lock is taken over, and a release
  removes the lock only while it still carries the releasing process's pid; two waiters that take
  over the same dead lock together can both proceed, and the cost is a lost update, never a torn
  file. A lock directory with no pid file is never taken over: `set` and `models reset` refuse and
  name the directory to remove by hand once no `cellctl` is running; a boot skips its reset.
- **Scope of the boot reset.** The boot reset runs early in `cellctl desk`, before the model is
  resolved and before the boot's later refusals, for every role's DEFAULT pins, under a model policy
  and under `--model` alike. A boot that is then refused (for its own role's model, say) has
  already lowered other roles' aged DEFAULT pins, written the backup and updated the record.
  Only pins recorded with `set --default` are ever touched.
- **TTL.** `CELL_MODEL_TTL_DAYS` in `cell.env`, default `7` (weekly); `0` turns the reset off for the
  cell. It takes `7d`, a bare number of days (up to five digits, optional fraction) or a Go duration
  (`36h`); anything else, `NaN`, `Inf`, exponents and underscores included, is refused by `set`. A
  hand-edited malformed value refuses a boot and is a `check` MISS. `--model-ttl` replaces the cell's
  value for one `models reset` call, so it also works while the cell's line is malformed.

---

## Harnesses

**Every role window boots on a harness pinned in `cell.env`, the same way its model is.** Default
`claude`. `CELL_HARNESS=claude|codex`; `--harness <h>` on `cellctl desk`/`cellctl up` overrides it
for that run only, without touching `cell.env`.

```
CELL_HARNESS=claude          # cell.env: claude (default) | codex
cellctl desk <cell> the-desk --harness codex     # this ONE window, this run only
cellctl up   <cell>          --harness codex     # every role window this run opens
```

`cellctl up --harness <h>` threads the override onto **every** role window it opens (the-desk
included) by passing `--harness <h>` on to each role's own `cellctl desk <cell> <role> --harness
<h>` invocation — there is no per-role `--harness-<role>` form, the same shape the model override
uses. The source is visible without reading the config: `[dry-run]`/`[launch]` print `harness=<h>`,
and a non-claude window's `DESK_SESSION` carries a `-codex` suffix (see *`cellctl desk`, `up`,
`down`* above).

### The claude arm — unchanged

Exactly what this document already describes above: `claude --name <session> --model <model>
"/assay:<role>"`, with the `assay@assay` plugin enabled in the config dir first.

### The codex arm

```bash
codex --sandbox danger-full-access -C <worktree> -m <model> "Invoke the \"assay:<role>\" skill now."
```

The same exported env the claude arm gets — `DESK_LOOP`, `DESK_SESSION`, `DESK_ROOTS` (when
`cell.env` carries `CELL_ROOTS`), and `shim/` first on `PATH`. `cellctl` sets no
`CLAUDE_CONFIG_DIR` on the Codex process itself (one the launching shell exports is inherited
unchanged); the command environment `cellctl` composes for its subprocesses carries the
resolved Claude config directory (a positional override when one is given, otherwise the operator's,
resolved before `HOME` changes), so a policy recheck that routes through Claude reads that
configuration. The model comes from the **codex namespace** — `CODEX_MODEL_<role>` /
`CODEX_MODEL_default`, falling back to the tier map — never the claude arm's `DESK_MODEL_<role>` /
`DESK_MODEL_DEFAULT` (`#986`: the two were conflated before this, which is why a Claude-only pin
used to reach `codex -m` unchanged and fail there). See *Per-harness namespaces and the tier-map
fallback* above for the full resolution order.

The command above describes a host session. A scrubbed Codex role instead
uses `--sandbox workspace-write` inside the mandatory OS sandbox. The host
controller prepares the worktree first. On macOS the launcher tests a nested
sandbox before opening the tmux session. Systems that refuse a second
Seatbelt profile cannot run scrubbed Codex role windows. The launch stops
with a diagnostic and leaves both restrictions in place. The tool-free
smoke probe does not exercise shell commands. Claude uses a single OS
sandbox and does not require nesting.

**The-desk's Opus refusal binds the claude arm only.** `opus` / `claude-opus-*` is a Claude-family
alias with no meaning to codex, so on `--harness codex` the refusal never fires — the resolved
model prints as is, whatever it is. Pin the-desk to a sane default on a codex cell the same way you
would for claude; nothing stops a codex the-desk from being pointed at a nonsense model name, the
same as any other role.

**The resident-rules fragment.** Codex has no Claude-style `SessionStart` hook to carry the
methodology's resident operating rules, so on this arm they travel in `AGENTS.md` instead. The
fragment is the shipped `codex/AGENTS-assay.md` (generated from `resident-rules.md`; see
`docs/adopting-assay.md`'s *Running Assay on Codex*), and `cellctl desk --harness codex` reads it
from the Assay plugin bundle installed in the session's Codex home, never from the cell's
checkout: `<codex home>/plugins/cache/assay/assay/<X.Y.Z>/codex/AGENTS-assay.md`, where the codex
home is `$CODEX_HOME` (else `~/.codex`) on a host cell and `<cell home>/.codex` on a scrubbed cell.
When several versions are cached, the newest version directory wins, even if Codex has an older
one enabled.

At boot it keeps that block current in the **worktree's own** `AGENTS.md`:

- With no block yet, it appends the fragment inside the shared Assay bindings delimiters
  (`<!-- assay:bindings:begin -->` / `<!-- assay:bindings:end -->`).
- A block whose `RESIDENT OPERATING RULES (assay plugin vX.Y.Z)` stamp is older than the
  fragment's (or that carries no stamp) is rewritten, and the boot prints
  `resident-rules block refreshed vOLD -> vNEW`. A block at the same or a newer stamp is left
  alone, so a boot never downgrades it. This stamp rule covers a delimited block and the
  legacy form below alike.
- A block an earlier boot appended without delimiters (from the heading through the
  `See the assay skill bodies…` line) is replaced in place by a delimited one only when its
  stamp is older than the fragment's or it carries none; the boot prints the same `refreshed`
  line. A legacy block at the same or a newer stamp is left as it is, still without delimiters.
- Content outside the block is kept byte for byte. Because the refresh rewrites a tracked
  `AGENTS.md` whenever the installed plugin is newer, expect that file to show as modified in
  a codex worktree.
- With no bundle installed, the boot prints a `NOTICE: no resident-rules fragment in the
  installed Assay plugin at <path>` line naming the path it tried, and leaves `AGENTS.md`
  untouched.

This is belt-and-suspenders alongside a checkout whose root `AGENTS.md` already carries the
fragment, which `cellctl check` verifies separately (below).

### `cellctl check` — the codex harness block

Only asked for when `CELL_HARNESS=codex` (a claude cell reports the whole block `n/a`, never
silently skipped). On a scrubbed cell every row that runs `codex` runs it the way the cell's
launch does: with `CODEX_HOME=<cell home>/.codex` and the composed launch `PATH` (its trailing part
is `CELL_PATH`), so a row reads the cell's own Codex home, never the home of the shell running
`check`. Like `cellctl smoke`, it is handed only the composed environment allowlist, never the
environment of the shell running `check`. When that environment cannot be composed (an
unresolvable Go cache policy, or a forge endpoint that cannot be exported), `check` prints one
`MISS` row naming why and the Codex rows fail; a launch or `smoke` refuses on the same error. A house or k8s cell's launch keeps the operator's own Codex home, so its rows read the
checker's environment.

| Row | What it proves |
|---|---|
| `codex on PATH` | `command -v codex` |
| `codex --version` | the binary actually runs |
| `codex authenticated` | `codex login status` (or its `--json` form), whichever the installed build answers. A saved login passes this even when its credential can no longer refresh; on a scrubbed cell `cellctl smoke <cell>` makes a real call and is the check that it still answers |
| `[features] multi_agent = true` | read via a `codex config get`-style verb when the build advertises one, else a literal read of `~/.codex/config.toml` (`CODEX_HOME` respected); a `-c` override on the invocation itself is not visible to this row, which the row's own text says |
| resident-rules fragment present | the checkout's own root `AGENTS.md` (`$CELL_REPO/AGENTS.md`) carries the fragment's marker text |
| skills discoverable | **either** the marketplace plugin arm (`codex plugin list`, under the cell's Codex home on a scrubbed cell, reports `assay`) **or** the file-placement arm (`.agents/skills/` holds at least one skill directory) — see `docs/adopting-assay.md`'s two Codex install arms |

Every codex CLI verb this block probes has moved across releases (per the codex-smoke-run
findings), so the probe is defensive: it tries the documented spelling first and never hard-codes
a single one as the only truth.

---

## Providers

**`--model` only changes the model *name*.** `claude --model glm-5.3` still talks to Anthropic and
fails, because the endpoint and the credential are separate settings `--model` never touches. A
**provider** is the missing piece: a named endpoint + credential pair, declared in `cell.env` and
switched with `--provider <name>` or `CELL_PROVIDER`.

```bash
# cell.env
CELL_PROVIDER=zai                                              # optional default (unset = Anthropic)
CELL_PROVIDER_ZAI_BASE_URL=https://api.z.ai/api/anthropic
CELL_PROVIDER_ZAI_TOKEN_ENV=ZAI_API_KEY                        # the NAME of an env var, never a token

cellctl desk <cell> worker-desk --provider zai                 # override for one run
cellctl up   <cell> --provider zai                              # every role window this run opens
```

A provider name (`zai`, anything — or a built-in preset, below) resolves to two `cell.env` variables,
`CELL_PROVIDER_<NAME>_BASE_URL` and `CELL_PROVIDER_<NAME>_TOKEN_ENV` (the name upper-cased, `-` as
`_`). The launched `claude` process gets `ANTHROPIC_BASE_URL` from the first and
`ANTHROPIC_AUTH_TOKEN` from `${!CELL_PROVIDER_<NAME>_TOKEN_ENV}` — the **value** of whichever
environment variable `_TOKEN_ENV` names, read from the shell that ran `cellctl`. **The token itself
is never written to `cell.env`** — only the name of the variable that carries it — so a leaked or
mistakenly public `cell.env` leaks no credential. Missing any piece (the provider unnamed, its
`_BASE_URL` unset, its `_TOKEN_ENV` unset, or the named variable itself unset in this shell) is a
refusal naming exactly what is missing, before anything launches.

`--provider` on `cellctl desk`/`up` overrides `cell.env`'s `CELL_PROVIDER` for one run, the same way
`--model` overrides a pin — it never edits `cell.env`. `cellctl set <cell> CELL_PROVIDER=zai` (and
the `CELL_PROVIDER_<NAME>_*` keys) persist a default the way any other `cellctl set` key does.

Both `cellctl desk`'s launch line and `DRY_RUN=1` plan print `provider=<name>` (or `provider=anthropic`
when none is set), so which endpoint a window is on is visible without reading `cell.env`.
`cellctl check` carries three rows for a cell's default `CELL_PROVIDER` (base URL declared, token-env
variable named, and that variable actually set in *this* shell) plus a model row — unset
`CELL_PROVIDER` is `n/a`, not a `MISS`, because a provider is opt-in. Every row prints the endpoint,
the env var's **name**, the model and *set*/*unset* — never a token value.

### Built-in presets: `kimi` and `glm` (`#1303`)

Two providers resolve with **no** `CELL_PROVIDER_<NAME>_*` line at all — the operator exports the
one env var and boots:

| Preset | `ANTHROPIC_BASE_URL` | token env NAME | default model |
|---|---|---|---|
| `kimi` | `https://api.kimi.com/coding` | `KIMI_API_KEY` | `k3[1m]` |
| `glm` | `https://api.z.ai/api/anthropic` | `ZAI_API_KEY` | `glm-5.3[1m]` |

```bash
export KIMI_API_KEY=…                                 # in your shell, never in cell.env
cellctl desk <cell> worker-desk --provider kimi       # this window, this run
cellctl up   <cell> --provider glm --set              # every window, and persist CELL_PROVIDER=glm
cellctl set  <cell> --provider kimi                   # persist without booting
cellctl show <cell> --provider kimi                   # the effective endpoint / env NAME (set|unset) / model
```

Any `CELL_PROVIDER_<NAME>_{BASE_URL,TOKEN_ENV,MODEL}` line overrides the matching preset value
**piecewise** (a proxy endpoint for `glm` with the preset's token env and model, say); a name with
no preset needs its own lines exactly as before. `cellctl check`/`show` tag each value `preset`,
`cell.env` or `unset`.

**`CELL_PROVIDER_<NAME>_MODEL` — the provider's model.** A provider window resolves its model as
`--model` (or `DESK_MODEL_OVERRIDE`) > the role's own `DESK_MODEL_<role>` pin > the provider model
(`CELL_PROVIDER_<NAME>_MODEL`, else the preset's) > the usual `DESK_MODEL_DEFAULT`/tier chain. The
harness-wide default and the tier map are Anthropic names a provider endpoint rejects, which is why
the provider model sits above them; a per-role pin is still honoured because it was set on purpose
(`cellctl new` pins the-desk to `fable`, so a provider the-desk needs that pin changed — or
`--model` — to run on the provider's model; `[dry-run]`/`show` print what resolved). `--set`
persists `--model` per the widened-scope rules above, into `DESK_MODEL_<role>`.

**What the launch exports with a provider active** (and touches not at all without one):

- `ANTHROPIC_API_KEY` is **unset** for the launched process — an inherited API key wins over the
  auth token and silently routes to Anthropic.
- `ANTHROPIC_BASE_URL`, `ANTHROPIC_AUTH_TOKEN` as before.
- `ANTHROPIC_MODEL` = the model this window launches with, and
  `ANTHROPIC_DEFAULT_OPUS_MODEL` / `ANTHROPIC_DEFAULT_SONNET_MODEL` /
  `ANTHROPIC_DEFAULT_HAIKU_MODEL` = a name the endpoint accepts — the provider model (else the
  launch model). Every alias maps to that one flat model.

**One model per provider.** A provider names one flat `MODEL`; the per-tier provider keys
(`CELL_PROVIDER_<NAME>_MODEL_TOP` / `_MID` / `_FAST`), the `--model-top` / `--model-mid` /
`--model-fast` flags and the `CELL_TIER_MODEL_<TIER>` environment are retired (#6183): `set`
refuses the keys as unknown and `desk` / `up` refuse the flags. A different model per role or
tier is what model policy routes — see [Per-role provider, model and effort
policy](#per-role-provider-model-and-effort-policy).

A provider is a **claude-harness** seam: `--harness codex` with a provider (flag or `CELL_PROVIDER`)
is refused rather than launching codex against Anthropic with a provider the operator asked for.

---

## `cell.env`

`cellctl new` writes it; edit it directly afterwards.

| Variable | What it is |
|---|---|
| `CELL` | the cell name (also the tmux session prefix) |
| `CELL_KIND` | `k8s` (default — a cell scaffolded before kinds existed carries none), `house` (the operator's own desks; see *House cells*), `container` (see *Container cells*), or `scrubbed` (a composed environment; see *Scrubbed cells*) |
| `CELL_ROOTS` | the stream-root map, `<owner>/<repo>=<abs path>,...`, exported to every role window as `DESK_ROOTS`; **required** on a house cell, optional on k8s/scrubbed (unset = the verbs' compiled placeholder topology, and `desk` says so) |
| `CELL_REPO_SLUG` | **scrubbed only** — `<owner>/<repo>`; the ONE repo this cell is scoped to (checked against the roster's `ASSAY_ALLOWED_REPOS`) |
| `CELL_LABELS_TOKEN_FILE` | **house** — a file (owner-only) holding an operator credential that can read labels; `check` reads each `CELL_ROOTS` repo's forge label set with it. Unset: the labels rows are could-not-check. Never a desk role's App token |
| `CELL_PATH` | **scrubbed only** — overrides the trailing system part of the composed `PATH` (never the shim prefix or the resolved harness dir); a value exported in the launching shell is ignored |
| `CELL_COCKPIT` | the surface `up` opens the role windows in: `auto` (default — herdr if on PATH, else orca if on PATH and its desktop app answers, else tmux), `tmux`, `herdr` or `orca`; `--cockpit` overrides it per run (see *Cockpits*) |
| `DESKD` | **house** — `1` to require and stand a `deskd` as a k8s cell does (default `0`: no deskd, and `check` reports it `n/a`) |
| `CELL_FORGE` | the cell's forge, `github` or `gitlab` (default `github` — a cell scaffolded before forge support carries none and is a GitHub cell by construction) |
| `CELL_REPO` | the checkout the role worktrees are created from |
| `CELLS_CONFIG` | this cell's `cells.yaml` slice (default `<cell-dir>/cells-<cell>.yaml`) |
| `FORGE_API_BASE` | the forge API endpoint, derived from the forge (github: `https://api.<GITHUB_HOST>`; gitlab: the GitLab API base) — the single home of the host, so no verb spells a literal |
| `DESKD_ADDR` | the address `deskd` serves on (default `127.0.0.1:8787` — give a second cell its own port) |
| `DESKD_INDEX` | the persistent `deskd` index path |
| `DESKD_APP_PEM` | **github** — the `deskd` read App's private key, in the operator's config home |
| `DESKD_APP_ID_VAR` | **github** — the variable name in the **cell home's** `apps.env` holding that App's id (default `DESK_APP_ID`, the generic role name a cell `apps.env` uses) |
| `ORGS` | **github** — comma-separated orgs to mint one installation token each for |
| `GITLAB_GROUP` | **gitlab** — the GitLab group this cell reads |
| `GITLAB_API_BASE` | **gitlab** — the GitLab API base deskkit's GitLab custody reads (kept equal to `FORGE_API_BASE`). On a GitLab cell, the base `cell.env` states (this key when set non-empty, else its `FORGE_API_BASE`) is exported as `GITLAB_API_BASE` into the claude and cursor role windows and Codex command subprocesses. Scrubbed launches compose the same cell-declared value. Host windows retain their existing inheritance policy when no base is declared; cellctl's compiled `gitlab.com` fallback is never exported, so `desktoken` still refuses an unconfigured base. `FORGE_API_BASE` itself is not exported. Codex command and scrubbed exports refuse unparseable URLs and URL userinfo, nonempty queries or fragments before producing arguments or plans, since these fields can carry credentials; refusals omit the URL. Existing host Claude/Cursor forwarding is unchanged. Changes to this credential destination require security review (#4845); inherited-value clearing, HTTPS enforcement and conflicting-key policy remain separate (#4855) |
| `GITLAB_TOKEN_STORE` | **gitlab** — the directory holding the hand-provisioned `gitlab-<role>.token` files (default: the cell config home) |
| `DESKD_GITLAB_TOKEN_FILE` | **gitlab** — the `deskd` read token file (default `<store>/gitlab-deskd.token`, mode `0600`); never minted by cellctl |
| `ROLES` | the role windows `up` opens (default: all five) |
| `DESK_MODEL_DEFAULT` | the **claude**-namespace model every role window launches on absent a per-role pin (default `sonnet`) |
| `DESK_MODEL_<role>` | **claude**-namespace per-role model override — role name with `-` as `_`, e.g. `DESK_MODEL_the_desk=fable`; an Opus pin here (or via `DESK_MODEL_DEFAULT`) is refused for `the-desk` |
| `CODEX_MODEL_default` | the **codex**-namespace equivalent of `DESK_MODEL_DEFAULT` — no compiled default; absent, a role falls to the tier map (see *Per-harness namespaces and the tier-map fallback*) |
| `CODEX_MODEL_<role>` | **codex**-namespace per-role model override, same `-`-as-`_` role naming; the Opus refusal does NOT apply here (Opus is a Claude-only concept) |
| `TIER_MODEL_TOP_CLAUDE` / `_MID_CLAUDE` / `_FAST_CLAUDE` | overrides one entry of the claude column of the tier-map fallback (compiled defaults `fable`/`sonnet`/`haiku`) |
| `TIER_MODEL_TOP_CODEX` / `_MID_CODEX` / `_FAST_CODEX` | overrides one entry of the codex column of the tier-map fallback (compiled default `gpt-5.6-terra` for all three today) |
| `TIER_MODEL_TOP_CURSOR` / `_MID_CURSOR` / `_FAST_CURSOR` | overrides one entry of the cursor column of the tier-map fallback (no compiled default). `TIER_MODEL_TOP_CURSOR` has a second meaning when no model policy is active: it is the strong-tier model id the standing Cursor desk boot prompt names for a strong subagent (under a policy the prompt names the policy's `cursor` top tier and this variable is not read); unset or `auto`, the prompt names no id and the hold stays unless the session's own model is confirmed strong |
| `CELL_HARNESS` | the harness every role window boots on: `claude` (default) or `codex`; `--harness` overrides it per run (see *Harnesses*); `--set` persists the override, `cellctl set --harness` the same without a boot; on a scrubbed cell a value exported in the launching shell is ignored |
| `CELL_KIND` / `CELL_COCKPIT` / `CELL_PROVIDER` | overridable per run with `--kind` / `--cockpit` / `--provider` on `desk`/`up`, persisted by `--set` or `cellctl set --kind/--cockpit/--provider`, read back by `cellctl show` (see *Every per-run choice*) |
| `CELL_PROVIDER` | the default provider name for `cellctl desk`/`up` (unset = Anthropic); `--provider` overrides it per run — see *Providers* |
| `CELL_PROVIDER_<NAME>_BASE_URL` | the provider's endpoint — exported as `ANTHROPIC_BASE_URL` when this provider is resolved |
| `CELL_PROVIDER_<NAME>_TOKEN_ENV` | the **name** of an env var (never the token itself) whose value is exported as `ANTHROPIC_AUTH_TOKEN`; that env var must be set in the shell running `cellctl` |
| `TMUX_SESSION` | override the tmux session name (default `<cell>-cell`). A name that tmux reads as something else is refused, by `set` and when the cell is loaded, because `cellctl` could not find the session again, or would find another: a `:`, `.` or `\` anywhere, a `$` in front, a `;` at the end, a `#` at the end or before one of `#(,{}hDFHIPSTW`, and the name of a terminal (`/dev/...`, `pts/2`, `ttys003`) or of a client without one (`client-<number>`). A `$` inside a name (`a$b`) is allowed, but tmux 3.4 does not find such a session again. Change it with `cellctl set <cell> TMUX_SESSION=<name>`. `down` then looks for the new name, so end a session that still runs under the old one by hand: `tmux list-sessions -F '#{session_id} #{session_name}'` shows its id, and `tmux kill-session -t '<id>'`, with the quotes, ends it |
| `CELL_DB_DSN` | the cell's own PostgreSQL database, as a libpq connection string with **no password** (for example `host=127.0.0.1 port=5432 dbname=cell_example_cell user=cell_example_cell sslmode=disable`); when set, every role window gets it as `ASSAY_CELL_DB_DSN`; unset, the cell has no database and nothing is composed (see [`docs/postgres.md`](postgres.md)) |
| `CELL_DB_PASSFILE` | the absolute path of that database's pgpass file (mode `0600` or `0400`, outside the repository); exported as `PGPASSFILE` when `CELL_DB_DSN` is set, so libpq reads the password itself and it is never an environment value or an argv element |
| `CELL_ROLE_SECRETS` | role-secret bindings for a native container cell, comma-separated `<owner>/<repo>:<role>:<service>=<absolute path>` entries: the project must be the container cell's repository, the role `worker-desk` or `verify-desk` (any other role refuses every launch), the service a `service:<name>` name. Each file is mounted read-only at `/run/secrets/role-<service>` into that role's container only, and `ASSAY_ROLE_SECRET_<SERVICE>_FILE` (`.` and `-` spelled `_`) names the path; no value is ever read, printed or exported. Read from `cell.env` only: a value from the shell or `defaults.env` is refused. See *Role secrets* below |
| `CELL_ROLE_SECRET_SURFACE` | the read-isolation surface the cell declares for its role secrets; only `container` is accepted this release. Unset, `host` (per-role OS identity launch is not built yet) or anything else binds no role secret: `check` reports a MISS and `desk` refuses |

**Reserved key, not yet a lever: `CELL_DEV_ENV_FILE`.** It is kept out of the table above
because `cellctl` does not read it yet. The design-decision record `DR-desk-containers-35` is
approved: the file reaches only windows that can open no role secret, each surface proves the
coordinator is its only writer, and the launcher pin is kept in one install file
(`/etc/assay/launcher-pin` on Linux, `/private/etc/assay/launcher-pin` on macOS). No surface binds
the file until the launcher behaviour (the `ASSAY_CELL_DEV_ENV_FILE` path, the launcher record,
the coordinator's write verb and its change receipts) lands with brief desk-containers/37, which
also makes it a lever. The key names the cell's one dev-env
file, an absolute path outside every git checkout and worktree: `NAME=value` and `#` comment
lines only, every name in the `DEVENV_[A-Z0-9_]+` namespace, every value dev-only and at least 8
characters. The coordinator role is its only writer; worker, reviewer and verifier read it only,
and only in a window that can open no role secret; intake neither. A Verify row receives only the names its `Env` cell declares
(`service:<name>:<NAME>[,<NAME>…]`). It is read from `cell.env` only, never `defaults.env` or
the launching shell. The contract is [`containers/secrets.md`](../containers/secrets.md) §4.5.

### Machine-wide defaults — `defaults.env`

A setting every cell on a machine should share is written once, in `defaults.env` directly
under the cells root (`$CELLS_ROOT/defaults.env`; *What a cell is, on a laptop* gives the root's
default), instead of once per `cell.env`:

```dotenv
# $CELLS_ROOT/defaults.env — applies to every cell under this cells root
CELL_GO_CACHE=on
```

The file uses `cell.env`'s grammar (`KEY=VALUE`, an optional `export`, the same quoting, `#`
comments) and is read by every verb that loads a cell. A value is taken from the highest layer
that sets the key:

| Order | Layer | |
|---|---|---|
| 1 (lowest) | cellctl's compiled default | |
| 2 | the process environment | the shell `cellctl` was started from |
| 3 | `$CELLS_ROOT/defaults.env` | this file |
| 4 (highest) | the cell's own `cell.env` | |

So a cell overrides the machine, and the machine overrides the shell — the same relation
`cell.env` has always had to the shell. A flag given on one invocation (`--harness`, `--model`, …)
still overrides all four for that run, as before.

- **A file that sets no key changes no value.** The file is optional. With no file, or with the
  file `cellctl new` writes (every line a comment), each cell resolves every key exactly as it did
  before the file existed, and launches the same. What does differ is `cellctl check`'s output,
  by the two rows described under *What `check` and `show` say*: a cells root that has a
  defaults file prints them for every cell, and a root without one prints them only for a cell
  that sets `CELL_GO_CACHE` somewhere.
- **A file that is there is read strictly.** If it cannot be read, is not a regular file, or
  carries a line that is neither blank, a `#` comment nor an assignment, every verb that loads a
  cell refuses and names the file and the line. (A stray line in a `cell.env` is skipped, as it
  always was; the shared file is held to more because one typo there is every cell's typo.)
- **A line with an empty value sets nothing.** In this file an assignment whose value is empty
  once it is unquoted and its `$VAR` references are expanded — `KEY=`, `KEY=""`, `KEY=''`,
  `KEY=$A_VARIABLE_THAT_IS_NOT_SET` — is skipped, for every key: the layer below stands exactly
  as if the line were still commented out, and `check` and `show` do not count it as a key the
  file set. An empty line lower in the file does not undo a line above it that set the key. The
  line is still checked, so an empty assignment to a key the file refuses is refused. The cost:
  this file cannot blank a variable the shell exports, or remove a compiled default, for every
  cell at once. A cell that needs a key empty says so in its own `cell.env`, where an empty
  assignment sets the key to empty as it always has. Spaces inside quotes are a value, not an
  empty one.
- **cellctl writes it once, when there is none, and never changes it afterwards.** `cellctl new`
  writes the template (below) into a cells root that has no `defaults.env` and says so in one
  line; `cellctl defaults init` does the same for a cells root that already has cells, and
  refuses when a file is there. Neither overwrites, appends to or replaces an existing file —
  whatever it holds — and a `new` that cannot write it still scaffolds its cell and prints a
  notice. `new` also prints a notice when what is already at the path is not a regular file (a
  directory, a symlink to nothing): it leaves it alone, and no cell under the root loads until
  it is replaced or removed. From then on the file is edited by hand. `cellctl set` and `--set`
  resolve a cell through all four layers and write the cell's own `cell.env` only, so
  `cellctl set <cell> KEY=VALUE` is how one cell departs from a machine default. `set` accepts
  without `--force` every key the template lists as a machine-wide default or under *Per-cell
  keys*; a key cellctl does not read, and a key the template lists under *Taken from the
  command's environment*, still needs `--force` or a hand edit of that `cell.env`.
- **It applies to every cell kind.** A scrubbed or container launch still composes its child
  environment from its own fixed list of variables, so a key in this file reaches such a child
  only through a variable on that list (a scrubbed cell's `PATH` takes `DESK_TOOLS_BIN` and
  `CELL_PATH` from here, and not from the shell); and host model policy
  (`CELL_PROVIDER_DEFAULTS`, `CELL_MODEL_POLICY`, `CELL_ROLE_CONTEXT`) stays refused on those
  kinds whichever layer names it.
- **The file is as trusted as the cells root is.** It configures every cell under the root, so
  whoever can write the root directory or the file configures them all. cellctl assumes the
  cells root is writable by its owner only, and does not check: `cellctl new` creates a missing
  cells root with mode `0755` (each cell directory inside it `0700`), the file cellctl writes is
  `0600`, and a file made by hand takes whatever mode its author's umask gives it. On a machine
  where another account can write the cells root, that account can already replace a cell's
  directory, and can now also set a default for every cell at once — keep the root yours. The
  file holds no secrets of its own. It is opened as `providers.json` is — a regular file only,
  never a FIFO or a directory.
- **A cell is named by ONE directory under the cells root, in `[a-z0-9-]`.** `demo` and
  `cell-2` are cell names. A nested name (`team/demo`), an upper-case letter, `_` or `.` in the
  name, an absolute path, `.`, and a name that leaves the root through `..` (`../other/x`,
  `team/..`) are refused — by `new` (every kind, a container cell included), by `set` and by
  every verb that loads a cell — in a message that names the name, the root and the rule. A
  cell's `CELL=` value is held to the same rule, because it is what a launch stamps into every
  child as `ASSAY_CELL` and what the cell-scoped stop flags (`STOP.cell.<cell>`) name the cell
  by; a cell cellctl accepts is a cell those flags can address. The test is on the name as
  written, so a cell directory that is a symlink to somewhere else still loads. `defaults.env`
  is not available as a cell name. A cell made earlier under a name outside the rule (a nested
  `team/demo`, `Demo`, `demo_1`) no longer loads: rename its directory and set `CELL=` to the
  new name.
- **There is one file per cells root.** Every cell takes the cells root's file. That holds for
  the later cellctl processes a launch starts, as far as each is told where the cell is. The
  model-policy hook, a container cell's console, the comms pane, a cadence-supervised role pane
  and a managed scratch task are each handed the cells root the launch resolved and the cell's
  name under it. An ordinary role pane is handed the cell's name and takes the root from its
  own environment. Two commands are as they were before this file existed: the `deskd` stand
  pane and the precheck of a scheduled (`--automate`) run name the cell by its `CELL=` value and
  take the cells root from their own environment, so they reach the same cell only when
  `CELLS_ROOT` is the same there.

**The template, and the list of keys.** `cellctl defaults print` writes the template to
standard output. It is generated from the one registry of keys cellctl keeps, and it prints
every key in that registry except the four internal variables in the last row of the refused
table below, which cellctl sets for its own child processes and which appear in that table only:

```sh
cellctl defaults print                                    # every key, its meaning, its compiled default
cellctl defaults init                                     # write it as $CELLS_ROOT/defaults.env, if none
cellctl defaults print | diff - "$CELLS_ROOT/defaults.env"   # what an existing file changed, or lacks
```

Every key that can be a machine-wide default appears as a commented-out `# KEY=<compiled default>`
line under a one-line description, grouped (managed Go cache and task scratch; harness, cockpit
and launch; cadence and boot; models and tiers; providers and model policy; policy). An empty
value means the key is unset by default or its default is derived, and the description says
which. After them, still as comments, come the keys the file refuses, each with its reason. The
`cell.env` table above describes the keys a cell most often sets; where the two differ, the
printed template is the fuller list.

The template, unedited, sets nothing, and uncommenting a line whose value is empty still sets
nothing. Uncommenting a line that shows a value sets that key to that value for every cell under
the root. That changes nothing only where the process environment does not set the same key to
something else: a value in this file outranks the environment, by design, also when it is the
compiled default. With `CELL_GO_CACHE=on` exported in the shell, uncommenting
`# CELL_GO_CACHE=off` turns the managed cache off for every cell that does not set it in its own
`cell.env`.

A test keeps the registry level with the program: it walks cellctl's source and fails when a
key is read that the registry does not classify. It recognises three shapes of read — a call to
`os.Getenv` or `os.LookupEnv`, a call to one of cellctl's own layered-environment readers, and
a call to one of the two helpers that read the key they are handed. It does not see a scan of
the whole environment for a name or a prefix, a `$VAR` reference inside a file value, or a
variable that only a child process reads, so a key read in one of those ways alone can be
missing from the registry and from the template.

**Keys the file refuses.** The file may set a key that is a machine-wide lever, and any key
cellctl does not read at all (it is carried in the environment as a `cell.env` line would be).
Every other key cellctl reads is refused, naming the key, the file and the line. There are three
kinds. A key that names or scopes one cell, or binds a resource one cell holds, cannot be a
machine-wide default — the value would be wrong for every cell but one — and goes in the cell's
own `cell.env`. A switch for one run of one command, and a location or host variable cellctl
follows from the shell that started it, are refused because this file outranks the process
environment: set here, no shell could take the value back, and several of them decide where this
file and the operator's credentials are found. And the variables cellctl sets for its own child
processes are not configuration.

| Refused in `defaults.env` | Why |
|---|---|
| `CELL`, `CELL_KIND`, `ROLES` | what one cell is: its name, its kind (each kind has its own preconditions) and its role windows |
| `CELL_REPO`, `CELL_REPO_SLUG`, `CELL_ROOTS`, `CELLS_CONFIG`, `CELL_COMMS_CONFIG`, `CELL_LABELS_TOKEN_FILE` | what one cell is scoped to: its checkout, its one repository, its stream-root map, its `cells.yaml` slice, a comms manifest that names its single cell, the operator credential file its repos' labels are read with |
| `DESKD`, `DESKD_ADDR`, `DESKD_INDEX`, `TMUX_SESSION` | what one running cell holds: whether it stands a `deskd`, the address that `deskd` binds, its index, the session `down` stops |
| `CELL_GO_CACHE_ROOT` | a managed cache root is marked for exactly one cell, and a second cell is refused it |
| `CELL_CONTAINER_CONFIG`, `CELL_CONTAINER_LAUNCHER` | bind one cell to its container definition or launcher |
| `CELL_DB_DSN`, `CELL_DB_PASSFILE` | one cell's database and its credential file: each cell has its own role and database ([docs/postgres.md](postgres.md)) |
| `CELL_ROLE_SECRETS`, `CELL_ROLE_SECRET_SURFACE` | one cell's project-secret bindings and the read-isolation surface that keeps them from its non-holding windows; read from the cell's own `cell.env` only ([`containers/secrets.md`](../containers/secrets.md)) |
| `CELL_KUBERNETES_CONFIG` | binds one cell to its explicit Kubernetes compatibility profile and approved target |
| `CELL_FORGE`, `GITHUB_HOST`, `FORGE_API_BASE`, `GITLAB_API_BASE`, `GITLAB_GROUP`, `GITLAB_TOKEN_STORE`, `DESKD_GITLAB_TOKEN_FILE`, `DESKD_APP_PEM`, `DESKD_APP_ID_VAR`, `ORGS` | one cell's forge binding: which forge its credentials are minted for, held in and sent to |
| `CELLS_ROOT`, `XDG_DATA_HOME` | locate this file: the cells root, and the data directory its default is under, are resolved before the file is read |
| `DRY_RUN`, `CELL_ATTENDED`, `DESK_MODEL_OVERRIDE` | switches for one run: a dry run, the statement that a person is at this command, and a model that outranks every pin — give them in the environment of the command they are for |
| `ASSAY_PERF_PROFILE`, `ASSAY_PERF_SESSION_ID`, `ASSAY_PERF_AGENT_ID`, `ASSAY_PERF_PARENT_AGENT_ID`, `ASSAY_PERF_PARENT_INVOCATION_ID`, `ASSAY_PERF_ROLE`, `ASSAY_PERF_WORK`, `DESK_LOOP` | descriptive context for one invocation, validated from the launching environment; never persistent cell or machine defaults |
| `ASSAY_CONFIG_HOME`, `XDG_CONFIG_HOME`, `GH_CONFIG_DIR`, `CLAUDE_CONFIG_DIR`, `CODEX_HOME` | locate the operator's own config homes — where the desk tools, the GitHub CLI and the harnesses find their credentials |
| `DESK_TOOLS_HOTFIX` | locates the hotfix overlay directory for one run of `cellctl hotfix`, shim generation and `deskboot`; the directory must be root-owned wherever it is, so no file names it |
| `HOME`, `USERPROFILE`, `APPDATA`, `LOCALAPPDATA`, `PATH`, `SUDO_USER`, `TERM`, `LANG`, `HERDR_TAB_ID`, `ORCA_TERMINAL_HANDLE` | the host's own variables, taken from the launching shell (`DESK_TOOLS_BIN` and `CELL_PATH` are the levers for the parts of `PATH` cellctl composes) |
| `CELL_KIND_OVERRIDE_INTERNAL`, `ASSAY_SCRATCH_ID`, `DESK_SESSION`, `CELLCTL_PARITY_MUTATE`, `CELLOP_FIXTURE_TRACE`, `CELLCTL_OPERATOR_CONFIG_HOME` | not configuration: set by cellctl for a process it starts and read back there, or a test hook |

Typical uses of the file are `CELL_GO_CACHE` and its `_BYTES` / `_MIN_FREE` budget,
`CELL_COCKPIT`, `CELL_HARNESS`, and the model keys (`DESK_MODEL_DEFAULT`, the `TIER_MODEL_*`
map).

**What `check` and `show` say.** When a defaults file was read, `cellctl check <cell>` prints
the file and the keys it sets, and the managed Go cache's effective state with the layer that
supplied `CELL_GO_CACHE` — directly under its `[check]` header, or for a container cell after
its `[model]` lines:

```text
  ok    cell defaults: read <cells-root>/defaults.env (1 key(s): CELL_GO_CACHE; this cell's cell.env overrides each)
  ok    managed Go cache: on (CELL_GO_CACHE=on from defaults file)
```

The layer reads `process environment`, `defaults file` or `cell.env`, or the row says
`CELL_GO_CACHE unset`. A line with an empty value is not among the keys listed. A file with every
line commented out — the one `cellctl new` writes — reads `(it sets no keys; …)`. With no defaults file the same two rows print only when
`CELL_GO_CACHE` is set somewhere (`n/a   cell defaults: none read — no <path>`), and a cell that
uses neither prints neither. Neither row is ever a `MISS`, so `check`'s exit code does not depend on them: a
`CELL_GO_CACHE` value the cache refuses is a `warn` here and a refusal at launch. `cellctl show`
labels a value the file supplied `defaults.env`.

**Checking it.** From `tools/desk`:

```sh
go test ./cmd/cellctl/ -run 'TestCellDefaults|TestEnvKey|TestDefaultsVerb|TestNestedCellReentry|TestCellName' -count=1
go run ./cmd/muhar -spec cmd/cellctl/defaults-mutations.json
```

The second command breaks the layer one way at a time — the overlay skipped, the order swapped, a
refused key let through, an empty line allowed to set its key, a template line left uncommented,
a cell name outside the root let through, a re-entry handed the wrong cells root — and reports
whether the tests named in the spec notice each one. It is run by hand; no CI
job runs it yet.

## Managed repository stores (proposed, not active)

A cell can own its own clone of each repository it works in. The clone is called a store, and it
lives at `<cell>/repos/<repo key>/source`. It replaces sharing the operator's checkout. The
contract is `spec/cell-workspaces-v1.md` section 5.4, and the code is `workspace/repository.go`
(pure), `workspace/local/repository.go` (the effects) and
`tools/desk/cmd/cellctl/workspace_repository.go` (composition).

**Nothing is active.** No verb provisions a store and no new `cell.env` key turns it on. The
operator decision for the first cell is still open. Until it is recorded, a cell works only from
the checkouts `CELL_REPO` and `CELL_ROOTS` name.

What cellctl owns once the decision is recorded:

- **Repository identity.** Each `CELL_ROOTS` key, or any remote URL the shared origin parser
  reads, resolves on the cell's forge (`CELL_FORGE`, with its host) to a canonical identity.
  GitHub and GitLab route paths case-insensitively, so `Acme/Tools`,
  `https://github.com/acme/tools.git` and `git@github.com:acme/tools.git` are one store.
  `other/tools`, or `acme/tools` on a second forge, is a different store. The store key is the
  repository's base name plus a digest of forge and path, so two same-named repositories never
  share a directory.
- **Legacy scope.** Every store stays physically outside the following, compared by resolved path
  and by Git common directory:
  - `CELL_REPO`;
  - every `CELL_ROOTS` checkout and its `.claude/worktrees`;
  - the cell's `worktrees`, `comms`, `tmp` and Go cache directories;
  - the old sanctioned temporary worktree prefix that `deskwt` compiles in.

  cellctl reads the legacy keys to work out this scope and never writes them. Rollback, child and
  container profiles keep the same legacy keys, so they see the same checkouts as before.
- **Publication.** cellctl writes `<cell>/run/workspaces/stores.json`, a generation-stamped
  mapping, and writes it only after every store has verified. The generation check and the
  rename happen under an exclusive lock beside the file, bounded: two publishers from one prior
  generation cannot both succeed, and one that cannot get the lock in time is refused as `busy`. A managed-aware reader takes store
  paths from this file alone, and finds it through one key, `CELL_WORKSPACE_STORES_V1` (below).
  The mapping's contents are never exported as environment variables, so a reader that knows
  nothing of it still sees the legacy keys exactly as before. The file carries the separately
  versioned schema `cell-repository/v1`, which the workspace v1 reader refuses as an unknown
  schema.
  The lock file `stores.json.lock` stays beside the mapping after a publication; a rollback
  removes it together with `stores.json`.
- **Cell binding.** The cell's UUID is recorded against its resolved root in a machine-level
  registry. A copied or moved cell directory that presents the same UUID is refused.

The clone itself goes through an injected transport, which is the role's existing forge
credential path. cellctl picks no new credential and stores none: an origin URL that carries a
credential is refused. So is a store whose only remote is not `origin`, whose origin is not the
requested repository on its forge (a local path, a file URL and another owner or host are all
refused), whose branches track anything but `origin`, or whose Git directory carries an older
remote-definition file it did not make. Before the mapping is written, every
store the call made is read again.

Proposed configuration, for the activation decision only. The key is not registered and nothing
reads it today:

| Key | Meaning |
|---|---|
| `CELL_WORKSPACE_STORES_V1` | The absolute path of the cell's store mapping file (schema `cell-repository/v1`). No default: when absent, the cell has no managed stores, and nothing is inferred from `CELL_REPO`, `CELL_ROOTS` or any other key. |

It is the only key. There is no mode key, no repository-list key and no registry key. The
repository allowlist, the transport and the cell-identity registry location are inputs of an
activation, named by its own manifest and ruling, and none of them has a default.

Tests: `TestCellRepositoryIsolation` and `TestCellRootBinding` (`workspace/local`, with mutation
entries in `workspace/local/mutations.json`), and `TestStoreOriginNames` (`workspace/local`), and `TestWorkspaceRootMapAtomic`, `TestWorkspacePublishRereadsProvisioned` and `TestWorkspaceMappingPublishExclusive` (`cellctl`).

## Container cells

### Native Docker runtime (Go)

`cellctl` owns Docker launch, inspection, console recovery and shutdown when
`CELL_CONTAINER_CONFIG` names a deployment JSON file. There is no host-side shell
or Python launcher in this path. Docker and tmux must be installed locally.

```sh
cellctl new sample --kind container --container-config /absolute/cells.json
cellctl check sample
cellctl up sample
cellctl status sample
cellctl down sample
```

The deployment uses the `cell-containers-v1` schema. Paths and credentials remain
operator-owned data; do not commit real deployment files. For example:

```json
{
  "schema": "cell-containers-v1",
  "docker_host": "unix:///absolute/docker.sock",
  "image": "sha256:<64 lowercase hexadecimal characters>",
  "platform": "linux/amd64",
  "cells": {
    "sample": {
      "repo": "example-org/example-repo",
      "incoming": "/absolute/incoming",
      "roles": {
        "desk": {
          "harness": "codex",
          "models": {"codex": "<model-id>"},
          "volume": "sample-desk-work",
          "config": "/absolute/desk-config",
          "app_key": "/absolute/desk-key.pem",
          "startup_action": "paused"
        }
      }
    }
  }
}
```

The image must already exist locally by immutable ID; launching never pulls an
image. Each role's named work volume must already exist. The image implements the
`paused` and `handoff` entrypoint actions and consumes `CELL_HARNESS`, `CELL_MODEL`
and the other cell environment values. `paused` mounts no forge key; `handoff`
is coordinator-only and mounts the role's private key read-only. Image building,
workspace provisioning and model login remain explicit provisioning operations.
The native runtime does not require an implementation language inside the image.

Roles are `desk`, `worker`, `reviewer`, `verifier`, `intake-loop` and `issue-loop`.
They map to the existing role skill names. Register only one intake role per cell
because both intake keys map to `intake-desk`. `new` imports the selected roles'
harness/model pins into `cell.env`; subsequent `desk --harness/--model` overrides
remain authoritative. The initial registry supports one default harness across
its enabled roles, with explicit per-launch overrides available.

`up`/`desk` inspect Docker independently of tmux. A matching running container is
attached by immutable container ID. When its console has disappeared, a new tmux
console runs Go `cellctl container-run`, which rechecks identity and attaches with
`docker attach --sig-proxy=false`. When neither exists, the same runner launches
the configured container. Repeated matching model/harness arguments reconnect;
changed values refuse and require an explicit restart. Inspection failures are
errors, never evidence that a container is absent. Failed runners retain their
pane and diagnostic output until the next explicit `up` attempt. The console's
runner command reaches tmux as separate arguments, so no shell (including the
operator's default shell) parses the model or any other value. Model pins with
control characters are refused when the deployment is loaded and when a launch is
planned.

Runtime checks compare the inspected container with the plan, each refusal naming
the one setting that differs: name and immutable image ID, ownership labels (an
`adopt_container_id` admits only an unlabelled container), every planned
environment value, no environment beyond the plan and the image's own defaults,
entrypoint (must be the image's) and arguments, user, terminal settings, read-only
root, privilege, added and dropped capabilities, devices, bind mounts outside the
plan, added groups, published ports, process/memory/CPU limits, process, IPC and
user namespace modes, no-new-privileges, the `/tmp` tmpfs, the dedicated network
and every mount's source, target and mode. Only an explicitly configured local Unix
Docker socket is supported. `check` performs file and local Docker metadata checks
for every registered role, reporting every role's file and Docker check failures
together (a configuration or plan error stops at the first role), without launching
a model, minting tokens, creating networks or contacting a forge. As the preflight
for `up`, `check` plans from the registered model pins, so a container started with
a `desk --harness/--model` override is reported as a mismatch. `DRY_RUN=1` makes
no Docker calls.

`status` and `down` act on what is running. They read the harness and model a
container was launched with (so a `desk --harness/--model` override is reported
and stopped) and still apply every other runtime check before reporting or
stopping it. One role's refusal never skips the remaining roles; the command
exits nonzero after all roles were handled, naming each refused one. `down` stops
only verified containers before closing their consoles and never removes
workspace volumes. `status` is a native-runtime verb; the external launcher
contract below has none. The host user and Docker administrator remain outside
this isolation boundary. Reconnecting compares the settings listed here
(user, terminal, entrypoint and environment, read-only root, capabilities,
devices and device requests, groups, ports, limits, namespaces, security options,
tmpfs, network and mounts); other engine-level settings, such as the runtime,
sysctls or ulimits, are not compared.

These runtime settings are fixed, not configurable: user `501:501` (the image must
work for that UID), 256 processes, 4 GiB memory, 2 CPUs, a `/tmp` tmpfs of 512 MiB
(`rw,nosuid,nodev,mode=1777`), read-only root, all capabilities dropped and
no-new-privileges. `platform` defaults to `linux/amd64`.

The per-cell network `assay-product-<cell>` is a naming and attachment boundary,
**not** an egress or host-isolation boundary: containers keep outbound network
access and whatever the Docker host routes to them. `cellctl` creates the network
with the label `assay.product-cell=<cell>` and refuses an existing network of that
name without that label.

Directory mounts (`incoming` and each role's `config`) are validated against
protected paths: none may be the host root `/`, and none may equal or contain a
configured credential (any role's `app_key` or `claude_token`), the Docker
socket (the configured one and the standard locations), the operator's home
directory, or the cell's own directory (and so the cells root above it). The
check compares the configured paths as written when the deployment is loaded, and
compares file identity (device and inode) whenever a plan is built and again
immediately before launch, so any other spelling of a protected directory (a
symlink, a case or Unicode-normalization variant, or a filesystem alias) is
refused too. Only these paths are protected: other host data that a mount
contains is the operator's choice.

A cell can optionally set `host_lock` to an absolute advisory lock file shared
with a previous host launcher. It is honoured for the `desk` role only: the Go
runner holds it for that console's lifetime and refuses a held or unreadable lock.
Other roles never take it. Retire the old host launcher during migration:
a host-only file lock cannot establish mutual exclusion after its owning console
process has died while Docker continues running.

For Claude, supply `claude_token` as a private regular file. `codex_sandbox` defaults
to `workspace-write`; `container` requires a nonempty
`container_boundary_approved_by` record. That field only records who accepted the
container as the sole boundary; `cellctl` verifies nothing about the decision or
the person beyond the value being present. The selected image must enforce those
settings. Credentials are mounted read-only; they are never copied to the workspace
or supplied as command-line token values.

#### Migrating an external launcher

Keep the existing image, volume, config and credential paths in the deployment
JSON. If preserving a running unlabelled container, record its **full** Docker ID
in that role's `adopt_container_id`. Go still checks its runtime configuration;
this field does not bypass ownership mismatches or isolation checks. Newly launched
containers carry cell/role labels and do not need this migration field. Disconnect
the previous console before reconnecting through Go, so its advisory lock is free.

After installing a release containing the native runtime, switch the registration
atomically (the setter saves a backup):

```sh
cellctl set sample CELL_KIND=container CELL_CONTAINER_LAUNCHER= \
  CELL_CONTAINER_CONFIG=/absolute/cells.json
cellctl check sample
cellctl up sample
```

Both runtime selectors set at once is an error. Restore the saved registration to
return to the previous launcher; neither registration change alters the work volume.
Once migration is verified, retire the old host scripts. Keep the deployment JSON
and image assets that the Go runtime still uses.

### External launcher compatibility

Register an existing container launcher to make the cell visible to `cellctl ls`
and start it through the same command entry point:

```sh
cellctl new sample --kind container --repo example-org/example-repo \
  --launcher /absolute/path/to/container-launcher
cellctl ls
cellctl check sample
cellctl up sample
cellctl desk sample the-desk --model sonnet
cellctl down sample
```

Registration creates only `<cells-root>/sample/cell.env`, mode 0600. It records
`CELL_KIND=container`, `CELL_REPO`, `CELL_CONTAINER_LAUNCHER`, `CELL_HARNESS`, model
pins and `ROLES`. It does not clone a host checkout, link a config home, copy keys,
contact Docker, or log into a model provider. The repo value identifies the
container's repository; it need not name a directory on the host.

The launcher must already exist at an absolute executable path. `cellctl` invokes
it directly as an argument vector, never as a shell command string:

| Command | Launcher receives |
| --- | --- |
| `check sample` | `check` |
| `desk sample the-desk` | `desk the-desk --harness claude --model <resolved-pin>` |
| `up sample` | The same coordinator launch as `desk sample the-desk` |
| `down sample` | `down` |
| `status sample` | Not part of this contract: refuses without invoking the launcher |

The default role list is `the-desk`. This first integration supports `up` only
when that is the sole configured role. For additional roles, register them with
`--roles` and use explicit `desk` commands. Multi-role container cockpits,
`--no-attach`, scheduling and host `deskd` are outside this integration; those
options refuse instead of falling through to host launches. Whether an already
running container is attached or reported as running belongs to the launcher.

Model resolution, the coordinator's Opus refusal, `--model`, `--harness`, and
`desk --set` use the existing `cellctl` rules. Unsupported host config-directory
and provider arguments refuse: model credentials belong to the container
launcher. `DRY_RUN=1` prints the intended call without invoking the launcher or
persisting a model override. A nonzero launcher exit is preserved.

The launcher receives a clean environment containing only `HOME`, `PATH`,
`TERM`, `CELL`, `CELL_KIND`, `CELL_DIR`, `CELL_REPO`, `CELL_ROOTS`, `CELL_HARNESS`
and `ROLES`. For `desk`, the argument vector's harness and model are authoritative,
including per-invocation overrides. Forge tokens, model tokens, SSH-agent settings
and the operator's `CLAUDE_CONFIG_DIR` are not forwarded from the parent shell.
The launcher is trusted **host code**, not sandboxed by this environment cleanup.
It can read host files with the operator's authority; this contract does not
establish isolation from another unrestricted host process.

The deployment launcher owns the remaining checks and actions:

- `check`: validate the local engine target, pinned image, own-cell volumes,
  credential-file presence/mode and supported harness. Report unavailable state
  as a failure, not as an empty or stopped cell. Keep this check free of model
  execution and forge credential minting.
- `desk`: ensure the selected role uses its own writable workspace, roster and
  credential mounts; verify container ownership before attaching; pass the
  supplied model to the harness and invoke the selected role's Assay skill.
  Enforce the runtime credential contract before opening the agent.
- `down`: stop only containers verified to belong to this cell. Preserve working
  volumes and refuse ambiguous ownership.

No container runtime implementation is bundled by this registration change.
The existing [container credential contract](../containers/secrets.md) still
applies to deployments using the published desk images. A container launcher
must not mount the operator's whole home, credentials directory or engine socket
into an agent merely because those paths are available on its host.

---

## Parity with the shell oracle

`cellctl` was a 3,000-line shell script before it was a Go program, and the script is still in
the tree at `tools/cellctl/testdata/cellctl-shell-oracle.sh` — under `testdata/`, and with a
banner saying so, because it is a test fixture and not the launcher. It is not dead weight and it
is not a fallback: it is the **ORACLE** the Go program is proved against, and it stays until a
human signs the cutover. Do not install or run it as `cellctl`; the launcher is the Go program
(see [Install](#install)).

**The harness.** `tools/cellctl/tests/parity.test.sh` runs both implementations over the same
hand-built fixtures and diffs what they produce:

```bash
CELLCTL_A=tools/cellctl/testdata/cellctl-shell-oracle.sh CELLCTL_B=tools/desk/cellctl \
  bash tools/cellctl/tests/parity.test.sh
```

For every cell in the matrix it runs `DRY_RUN=1 <impl> <verb> <args>` under both, normalises the
two things that legitimately differ (each copy's own path, and the fixture root each was given,
plus the clock-derived tokens the launcher itself stamps into a session name or a backup
filename), and diffs stdout, stderr and the exit code. Any difference is a divergence naming
`<kind>/<harness>/<cockpit>/<verb>`, and the harness exits 1.

**The matrix** is 200 cells: kinds {k8s, house, container, scrubbed} × harness {claude, codex} ×
cockpit {tmux, herdr, orca} × verbs {check, desk, up, down, set, ls, smoke, status}, plus `new`
per kind × forge {github, gitlab}. `new` has no dry run, so parity there is a byte-diff of the
whole tree each implementation scaffolds — paths, mode bits and file contents. `PARITY_ONLY=<substring>`
narrows a run to one cell or one verb.

The oracle follows the current dry-run and custody contracts: host `down` plans
without tearing down, Codex re-entry commands carry the cell root, and scrubbed
Herdr displays a privately owned tmux session while scrubbed Orca is refused.
Its standing Codex prompt is a literal fixture beside the shell script, never
read from the production composer. The baseline matrix has no stored width
overrides or existing house cadence checkpoints; the oracle refuses those
configured cases rather than guessing their state. Go behavior tests cover them.

**The machine-wide defaults file is outside the matrix too.** `$CELLS_ROOT/defaults.env` exists
only in the Go program — the oracle neither reads nor writes it. A cells root without the file
resolves every key as the oracle does, so the dry-run cells of the matrix still diff clean. The
`new` cells differ by exactly the file: the Go `new` writes `defaults.env` into the cells root
and prints one `[defaults] created …` line. The harness drops that line from both sides before
comparing output, and the tree it compares is the scaffolded cell's own directory, which the
file is not in. The layer's own behaviour is asserted by Go tests rather than by diff.

**`deskd` is deliberately outside the matrix.** It has no `DRY_RUN` plan path in the oracle, so
there is nothing to diff, and giving it one would mean editing the oracle. It is also the single
most credential-sensitive verb — the script hand-built an RS256 App JWT with `openssl` and
exchanged it for per-org installation tokens. The Go port mints nothing of its own: it goes
through `deskkit.RoleTokenForRepo`, the same custody code every other desk verb's credential
travels, and the package contains no `crypto/rsa`, no `crypto/x509`, no JWT and no `openssl`
shell-out. That is asserted at the source level rather than by diff.

**Two independent layers, not one.** The plan diff above is the first. The second is the
eighteen behavioural suites beside it (`tools/cellctl/tests/*.test.sh`), which assert what was
WRITTEN, what a stub RECORDED and which exit code came back — so they fail for different reasons
than a textual diff:

```bash
for s in tools/cellctl/tests/*.test.sh; do
  case "$s" in *parity*) continue;; esac
  CELLCTL=tools/desk/cellctl bash "$s" || echo "suite red: $s"
done
```

Each suite honours `$CELLCTL`, defaulting to the oracle, so the SAME suite runs against either
implementation. A handful of cases observe a MECHANISM the two implementations do not share — a
stub recording the `$HOME` of a shell-out, a grep of the implementation's own source, the
sed-stamp packaging exception — and those state themselves `n/a` against the binary rather than
failing.

**The negative control.** A harness that diffs nothing is a green lamp wired to nothing. Building
with `-tags parity` compiles in a divergence injector that drops one named `[plan] env` line, and
the harness must then go RED:

```bash
cd tools/desk && go build -tags parity -o /tmp/cellctl-parity ./cmd/cellctl && cd ../..
CELLCTL_PARITY_MUTATE=KUBECONFIG CELLCTL_A=tools/cellctl/testdata/cellctl-shell-oracle.sh \
  CELLCTL_B=/tmp/cellctl-parity \
  bash tools/cellctl/tests/parity.test.sh     # expected: exit 1, naming scrubbed/…/desk cells
```

`KUBECONFIG` is the canary on purpose: it is the cluster-isolation control, the most damaging
line to lose silently. The injector lives in exactly one file, behind `//go:build parity`, so a
release build — the one a tagless `go build` produces — contains none of that code and ignores
the variable entirely.

## Per-role provider, model and effort policy

For shared provider model defaults and per-desk effort with cell-level exceptions,
see [Shared provider defaults](cellctl-provider-defaults.md). For a complete standalone
policy, see [Cell model policy](cellctl-model-policy.md); `CELL_MODEL_POLICY` takes
precedence over shared defaults. Existing legacy cell pins apply when neither is configured.

## Per-role starting context

To give each role its own plugins, skills, memory directory, instruction file, dispatched-agent
definitions and connector set — instead of one shared starting context for every window and
every agent it dispatches — see [Per-role starting context](cellctl-role-context.md).
`CELL_ROLE_CONTEXT` is unset by default, and a cell without it launches exactly as before.


### Claude prompt suggestions

Every `cellctl desk` Claude launch, including provider-backed GLM/Kimi sessions,
exports `CLAUDE_CODE_ENABLE_PROMPT_SUGGESTION=false`. Scrubbed desk and smoke
launches compose the same value; an inherited `true` does not override it.
The dry-run output shows the value. Container base and harness images also default
it to `false`, covering direct Claude processes started in those images.

External schedulers that launch Claude themselves, such as Orca automations,
do not inherit a future `cellctl desk` environment. Set the same variable in their
job environment or the Claude configuration they load. For direct host invocations,
set `"env": {"CLAUDE_CODE_ENABLE_PROMPT_SUGGESTION": "false"}` in the relevant
Claude `settings.json`; this covers cron without relying on interactive shell rc
files. Claude settings can override inherited environment variables, so remove any
contradictory `true` from higher-priority settings. Existing processes do not acquire
new shell exports; use `/config` or restart the affected session after rollout.

### Claude auto-compact window

A host `cellctl desk` Claude launch (house and k8s kinds, including provider-backed
GLM/Kimi sessions) exports `CLAUDE_CODE_AUTO_COMPACT_WINDOW=200000`, so a long-running
desk session compacts at 200K tokens instead of re-reading an ever-growing prefix on
every turn — on a 1M-context model the window would otherwise never trip. It is neutral
for 200K-context models, which compact there anyway. A non-empty value set in the
cell's `cell.env` (or in the launching environment) wins over the default. An empty
value is treated as unset, so it cannot switch the export off: the 200000 default
still applies, and only a larger number widens the window. Scrubbed cells do not
compose this variable — their launch environment is exactly the allowlist in
[The composed environment](#the-composed-environment) — and neither do container
cells, whose launch is delegated to the operator's own launcher.

## `cellctl gc` — reclaim a cell's disk

`cellctl gc <cell> [--role <role>]` runs the dry form of each existing reclaim target and
prints one JSON line per target on stdout: `target`, `outcome` (`planned`, `skipped`,
`failed` or `could-not-check`), `bytes` (what the target measured in its scope; null where
it measured no figure), and an optional `items` and `detail`. There is no "would reclaim"
byte figure: no target's dry run forecasts one. The targets are:

- `scratch`: the managed task scratch sweep's dry run
  ([Managed task scratch](cellctl-scratch.md)); `items` is how many entries it would act
  on. The dry run takes the sweep's own locks, so while a sibling's sweep holds them the
  line can report `failed`; on a cell with no scratch root yet, the dry run creates the
  empty root and its owner record, as `cellctl scratch <cell> sweep` does;
- `go-cache`: the managed Go cache's recorded measurement
  ([Managed Go caches](cellctl-go-cache.md)), read through the cache's bounded metadata
  reader; nothing is walked and no cache lock is taken. `bytes` is the recorded logical
  size, and `detail` names the recorded outcome and when it was measured. A recorded
  `storage-deferred` (over budget or floor) is `planned`, with the reason in `detail`; a
  recorded `could-not-check`, or no recorded measurement at all, is `could-not-check`.
  `skipped` while `CELL_GO_CACHE` is off;
- `worktrees:<owner/repo>`: the installed `deskwt prune --repo <path> --no-cache --dry-run`,
  once per `CELL_ROOTS` checkout, run as the role's loop (`DESK_LOOP`) when `--role` is given.

gc adds no delete logic of its own. A target that fails or could not check is reported, the
remaining targets still run, and the exit code is 1. `--role` applies to this report only.

**Apply on a terminal.** `cellctl gc <cell> --run` is the one command that keeps a cell's
disk clean. `gc --plan [--json]` writes a plan and changes nothing else. `gc --run` and
`gc --apply <plan-id>` are the state-changing forms [cell-op-v1](../spec/cell-op-v1.md) §5
names: they are refused off a terminal and in a desk session, and on a terminal they show
the plan and ask for its confirm code. Each confirmed action then runs its target for real,
through the same guarded entry point as the standalone verb:

- `scratch`: `cellctl scratch <cell> sweep --apply`;
- `go-cache`: `cellctl cache <cell> clean` (skipped while `CELL_GO_CACHE` is off);
- `worktrees:<owner/repo>`: `deskwt prune --repo <path> --no-cache`.

The scheduled, off-terminal apply stays held by the ruling on #7280 until cell-op-v1
specifies a non-interactive maintenance class; between runs, the desk supervisor's
periodic scratch sweep (`CELL_SCRATCH_SWEEP_INTERVAL`) keeps reclaiming scratch.

## `cellctl upgrade` — a cell on the newest release

```
cellctl upgrade
```

That is the whole upgrade, on a laptop and in a pod, with GitHub and with GitLab. A cell name is needed
only where there is more than one cell. On a machine whose Assay is older than this command, paste this
line once instead; it fetches the release, compares it with the pinned hash and starts the `cellctl` in it:

```
f=$(mktemp) && curl -fsSLo "$f" https://raw.githubusercontent.com/medici-finance/assay/main/scripts/upgrade.sh && sh "$f"
```

What you do:

1. Answer one question. Before it, the command has looked at everything and says what will change and which
   folders it writes into. If something is in the way that only you can mend, it lists all of it at once and
   changes nothing.
2. Merge the one request that it opens. No reviewer has seen it, so merge it only if you started the
   upgrade and the screen shows its number. It waits for the merge and goes on by itself. Until then the
   old version is whole. A repository that has all of it already gets no request. On GitLab the request also
   brings the lines in `.gitlab-ci.yml` that Assay wrote up to the new version. Your own lines stay. Where
   both changed the same line, the file stays as it is, and the last lines on the screen say what to put in.
   The job for the board now also records what you merge. The look before names the line of the roster that it
   needs, and the last lines on the screen name the one setting of the project that is left, with its page.
3. Type your password when `sudo` asks for it: only root may place the tools in `/opt/desk-tools/bin`. The
   password counts for that step alone.
   In a container where you are root nothing is asked.

Then the desks run on the new version. Stop it with Ctrl-C or close the window at any point; the same
command goes on from there. If you close the request instead of merging it, the old desks start again.

A desk that ended by itself is no obstacle: its window was closed, Claude quit in it, the terminal program
or the pod is gone. The command names it before the question and, after your yes, clears what it left behind,
as `cellctl up --apply` does, before it closes the others and before it starts them again. Its worktrees and
branches stay. A program that such a desk left running may be a push or a long test run. The question names
each one, with its pid and since when it runs, and your yes ends it, with what it starts after that; to let
it finish, answer no and come back later. One that shows up after your yes is not ended: the command waits for it as for running work, and
one line names it and the `kill` that ends it sooner. One that something else may use is never ended, and
found before the question it stops the command there. Where it cannot be told whether a desk still works,
the command also stops there, with what settles it. All of this holds for `--back` too.

A desk that works is waited for, as long as it takes: one that holds a claim, or in which a program runs. The
screen names the desk and each program in it, with its pid, since when it runs and the `kill` that ends it,
because a helper such as a language server may never end by itself. When the forge or the list of the
programs does not answer for a while, the command says so once and looks again; what it cannot read is no
sign that a desk is idle. Only where the claims could not be read once since it started, as in a cell that
lacks the access to them, it closes a desk after two minutes in which no program ran there. While the desks
start, it names each one that runs and each one that failed. A failed one can be read in its window, and the
last lines say how to open it.

The desks open where they were: in tmux, Herdr or Orca. In Herdr and Orca only the windows of the desks close
on the way. Your own tabs and terminals beside them stay, and so does the one in which you type this. The
session of tmux closes whole, so there the command has to be typed in another window, and says so. An Orca
that cannot close its terminals from the command line leaves that to you: the command names the desks that
still run and waits for some minutes.

`cellctl upgrade --back` returns to the version before: tools, plugin, settings, and, through a second
request, the repository. Of the settings it takes back the lines that the upgrade wrote; one that somebody
changed since then stays, and it names it. In the same way it takes its own lines out of `.gitlab-ci.yml`:
your changes there stay, such as the tag of a runner, and where somebody changed the same line it leaves the
file and says what has to change. Results that the desks recorded after the upgrade have no place in the older form
of a brief; they stay in the history of the repository.

The way back needs the programs that the upgrade replaced, and root keeps only those that were its own. Where
others than root can change `/opt/desk-tools` or its `bin`, or one of them is a link, the upgrade renames it to
`.old` and makes a new one. Its programs don't come back, and the lines before the question say that `--back`
can't undo this upgrade. The next one can be undone.

Old programs in other folders of your `PATH` become links to the new ones, so that your shell finds these.
The old ones stay beside them, in `.assay-before`, until `--back` puts them back. The folders of wrappers that
cells have stay as they are, and so does a folder that another cell names as its own with `DESK_TOOLS_BIN`. One
that this cell uses too is exchanged; the list before the question has it.

The tools belong to all cells of the machine. While another one runs, the upgrade and the way back stop before
the question, and again right before the exchange, and give the line that closes it. A cell runs when its session
of tmux is there, a role of it is held or a desk of it is among the running programs; where that cannot be told,
it counts as running. The upgrade knows the cells in the cells root, in the usual one, in the folder you are
in, and in folders called `cells` in your home, one or two folders deeper too, and those that a running desk
names, wherever they are. It asks only cells of yours or root's: of a cell whose folder or `cell.env` belongs to
another user it opens nothing. A scrubbed cell's own tmux is asked only where nobody but you can change the
folders that lead to it. Otherwise the line says what settles it. So it cannot see the desks of another user, or
desks that none of these signs leads to, such as those of a cell in any other folder when their programs don't
say which cell they belong to. Close such a cell yourself before you answer.

As long as nothing is merged and no tool is exchanged, `--back` only closes the request and lets the desks
take new work again. It waits for no desk and closes none, with one exception: where the upgrade had closed
desks already, it closes what was opened since then and starts the desks again, because a desk that was
opened during the pause was refused and does nothing. A request that was open already when the upgrade came to
it, such as one of another cell of the project, stays open, and the command names it.

On a k8s cell that is back on v1.0.112 or older, don't type `cellctl up` while its desks run: these versions
open them a second time. The last line of `--back` says where the desks are.

While an upgrade is unfinished, `cellctl up` ends with a line that names both commands. A desk that the upgrade
paused gives the same line as its reason when it stops.

Root starts the `deskinstall` that is installed already. Where there is none yet that can do this, it starts
the one of the release that `main` pins, out of a copy that only root can change. Root's step fetches
nothing from your origin, so it needs no login there: the command has fetched `main` as you, shows the commit,
and root reads the pins at exactly that one, out of your checkout and as you.

What it never does: merge, change or copy a role's token, give an account more rights, close a desk that is at work, exchange the tools
while another cell of the machine that it can see uses them, or install a program whose hash or signature it has not
checked. It runs only for a person at a terminal. `cellctl upgrade --plan [--json]` tells a program or an
agent what would be done and does nothing.

Where the upgrade stands, and the lines that it changed in the settings, is in the cell's `upgrade` folder.

A cell whose desks run in containers has nothing to install on the host: start it from the newer image.

## Host desk cadence

Codex desks default to interactive sessions whose bootstrap establishes and reads back
a native standing Goal before invoking the role. Existing Goals and user pause/clear
authority are preserved. Explicit `--cadence <duration>` selects repeated bounded
headless passes; `--cadence off` explicitly selects interactive mode. Claude and Cursor
retain their existing behavior. See [Host desk cadence](cellctl-cadence.md) for Goal
admission, container-image limits, cadence setup, status and stop/recovery.

### Configured comms startup

For a house cell, `cellctl set <cell> CELL_COMMS_CONFIG=<absolute-manifest-path>`
selects the existing comms manifest. `cellctl up` starts one configured interim
gateway/drain supervisor in its own cockpit surface; absent or disabled config
keeps desk-only startup. `cellctl down` stops the supervisor before closing its
owned surface and preserves mailbox data. See [host desk communications](cellctl-comms.md)
for configuration, quoting, recovery and cockpit requirements.

## Local performance opt-in

Set `ASSAY_TELEMETRY=1` with `cellctl set <cell>` or in the machine defaults.
The effective cell value overrides machine defaults, which override the launching process.
Explicit empty, `0`, and other non-`1` values turn collection off. `cellctl show <cell>`
prints the normalized effective value and source when configured. Existing desk sessions retain their old
process environment; restart a role normally to apply a changed launch setting.

The normalized switch reaches house Claude/Codex/Cursor processes, Codex command-side
configuration, pre-harness desk helpers, the comms service, scratch/cadence children,
scrubbed desk/smoke processes and native/external container
launcher environments. Only this non-secret bounded value is forwarded; scrubbed allowlists,
credential boundaries and cluster quarantine are unchanged. Existing containers may require
an explicit restart to apply a different opt-in; status/down can inspect their actual bounded
launch selection. An external launcher must preserve this documented environment key when
it creates the container. No upload or performance payload expansion is enabled.

Logging remains optional and best-effort. Enabled does not prove the sink is writable or
that every invocation completed. Inspect the local perf day file and report coverage; missing
samples are unknown, never zero. No tool installation or live role restart occurs during tests.


## Trusted compatibility Kubernetes desks

`cellctl compat-prepare --cell <name> --role <role> --agent-version <exact> --model <id>`
plans local cold-volume preparation without consulting the cell registry. It uses
only explicit flags and defaults, with no environment/config inputs. `--prepare`
creates the retained descriptor/history; `--readback` reads an unused preparation.
Both require the authorized UID/GID 999 preparation context and preinstalled inputs.
Follow the [preparation guide](kubernetes-compatibility-preparation.md) for the
reviewed source build and companion binary/delegate placement in existing role
images. This local command makes no cluster or model call and grants no activation.

`CELL_KIND=k8s` keeps its existing local launch path unless the cell explicitly
sets `CELL_KUBERNETES_CONFIG` to an absolute `cell-kube-compat-v1` JSON file.
The closed schema and unresolved example are in
`containers/k8s/compatibility/`. The example pins the candidate's published role images
for `linux/amd64`, but is not deployable: agent, initialization and actual operator
values need qualification. A missing or invalid explicit profile makes no API
operation. There is no ambient context discovery,
credential-plugin execution, proxy, insecure TLS or redirect fallback.

Use the opt-in `containers/k8s/components/compatibility-cellctl` root only after
custodian-owned preparation and qualification of its published image pins. It
inherits the historical five-role package and retains its Secrets, PVCs and network floor;
all five workloads install at zero replicas. Only exact-name StatefulSet/scale
reads and updates, Pod reads and named-container attach are in the operator
Role. This does not authorize Secret access, arbitrary Pod creation, exec,
port forwarding, debug, RBAC mutation or a managed operator. The operator is
already a custodian of each selected role's PEM, model credential and transcript.
Effective terminal, log, node and downstream-log access must meet that boundary.

Prepare the retained volume with the approved pinned Claude-compatible package,
its version manifest, role instructions, repository/toolchain inputs and the exact
launch descriptor. The descriptor hash is both the operator profile's `launch_id`
and the image launch environment value. Its initial prompt reads the baked role
skill and starts that role under existing STOP, claim and human gates. The child
is launched once with its pinned model and instructions. The same descriptor binds
the cell; the launcher stamps the existing cell, role, loop and session markers
for the child so cell-scoped STOP and role/claim controls retain their owners; no package installer,
plugin enable command or second agent invocation runs during boot. Explicit
`desk-session --prepare` creates cold history only where no history exists.
Ordinary boot never invents first-boot permission from absent history.

The [custodian preparation guide](kubernetes-compatibility-preparation.md) gives
the approved-input inventory, descriptor/preparation/readback commands and exact
profile/workload mapping for all five roles. `launch_id` is the canonical
descriptor hash retained in `.assay-compat/state.json`, not a descriptor field or
the checksum of its pretty-printed JSON. Preparation and offline configuration
checks do not authorize the live sequence below.

For a prepared cell named `example`, the bounded sequence is:

```sh
cellctl check example
cellctl up example --plan --json
cellctl up example --json
cellctl attach example worker-desk
# Detach: Ctrl-] then type detach and press Enter.
cellctl attach example worker-desk
cellctl status example
cellctl down example worker-desk
cellctl up example --role worker-desk --json
```

Check, dry run and plan remain offline. Ordinary up starts a proven cold/clean
execution or keeps the exact current one. Apply uses the existing cell-op-v1
terminal confirmation, re-measure and one-time plan consumption. It grants no
new authority and has no blanket-consent flag. Host model/provider/cockpit,
cadence and role-context overrides are refused by this pinned profile. Existing
STOP flags and local lease/checkpoint/orphan state are checked before remote
start; selecting the profile never clears a local role or claim.

Attach is presentation only: input, output and resize are withheld until the
native stream upgrade is followed by an exact execution recheck. Reconnect,
detach or connection loss never scales a workload, invokes another agent, resends
the initial prompt or signals an agent. A slow detached presentation keeps a
bounded display tail; the container runtime owns transcript retention. The
existing transcript custody restrictions apply to logs and collectors too.
Ctrl-] is reserved for the local detach command. Unknown escape text is forwarded
without that control byte, so ordinary text is retained without permitting an
attach terminal to enter the supervisor's controlled-stop protocol.

Down requires an operator terminal. Its plan explicitly asks the custodian to
confirm that the role is interactively idle and all claims/effects are reconciled
where no machine signal exists; a known busy/unmeasured signal still holds it.
The execution-bound supervisor frame stops and reaps the complete private Linux
process namespace, including detached/reparented descendants. Only then may the
launcher retain clean history and a clean termination message. Cellctl must see
that exact container ID terminate with the matching message before scale-down
or a new execution. A clean last-termination state can prove the old container
even if Kubernetes already restarted a held container in the same Pod.

Missing/corrupt history, same-Pod restart, changed container ID/restart count,
partition, absent Pod, surviving work or lost termination acknowledgement stays
held. Scale/delete acceptance and Ready/NotReady are not stop proof. Do not
force-delete, reset history, release claims or retry a replacement automatically.
The custodian must first reconcile the old execution, downstream effects and
claimed work through the existing manual controls. Unknown means held.

Receipts at `run/kubecompat/<role>.json` bind the cell, role, profile digest,
namespace, StatefulSet UID, Pod UID, container name/ID, restart count and image.
They are writable observations, not authority. Filesystem retention, process
continuation and conversation continuation are separate: a PVC only proves the
filesystem part. A new clean Pod starts a new agent execution; this profile makes
no conversation-resume or unattended crash/partition recovery promise.

The opt-in component and example bind the candidate's published role manifest digests,
which the release roll re-pins once a maintainer applies its staged patch (the CI check catches drift until then);
its [candidate record and preparation handoff](../containers/k8s/components/compatibility-cellctl/README.md)
identify the exact release source, artifact checksum and remaining operator acts.
The historical base still uses v1.0.52. Both select Linux AMD64 nodes; a multi-platform
verify-runner release does not supply ARM64 desk images.
`sh containers/k8s/check.sh --compatibility-cellctl --self-test` passes the hostile
synthetic fixtures but still reports `checked-failed` on the actual component's
unprepared launch identities. Real per-role initialization/launch values and
existing custodian groups remain required; never replace them with fixture values.
Brief 31 remains blocked, and this pin checkpoint is not its final immutable
delivery for independent qualification. Runtime/model usefulness, effective
custody and activation retain their separate human qualification gates.
