# Runtime credential contract (normative)

Status: **normative**. Every image, launch script, compose file, and Kubernetes
manifest under `containers/` implements exactly this contract for how the bot
GitHub App signing key and the model-endpoint credentials reach a running desk.
This document is the single source of truth for the mount path and the
environment-variable names; the launch surfaces do not invent their own.

The one hard constraint this contract exists to guarantee:

> **No secret in any image layer — ever.**

The bot App PEM, any GitHub token, and any model-endpoint API key are **never**
baked into an image. They arrive only at container **runtime**, from a mounted
secret file (the PEM) and from runtime environment variables (the model
credentials). An image layer is distributable; the App PEM is App-signing
custody and the model keys are billable credentials — neither may travel inside
something a `docker pull` hands out.

This rule is backed by three independent controls, not one:

1. **This contract**, reviewed by a human (App-PEM custody is sensitive-data).
2. **`scripts/layer-secret-scan.sh`** (added here), which fails a build if
   key-shaped material appears in any layer or in the image config.
3. **The repository leak-sweep** already gating `main`.

A single control is a single point of failure; a mis-designed contract, a scan
with a pattern gap, and a sweep with a blind spot fail in different ways, so all
three stand behind the rule together. Weakening any of them — retiring a scan
pattern, relaxing a mount to read-write, permitting an image default — is a
human decision, never a model self-clear.

---

## 1. The credential inventory

| Credential | Kind | How it arrives at runtime | Image default allowed? |
|---|---|---|---|
| Bot App signing key (PEM) | Mounted **file**, read-only | Bind-mount / docker secret / k8s Secret volume at `/run/secrets/assay/app.pem` | Path **value** only (see §2). The **file**: never. |
| Model API key / auth token | Runtime **env** | `--env-file` / compose `env_file` / k8s `envFrom` a Secret | Never. |
| Model endpoint + model selection | Runtime **env** | same as above | Never (non-secret, but still runtime-supplied — see §3). |
| GitHub token (if a pre-minted one is used at all) | Runtime **env** | same as above | Never. |
| Project role secret (a `service:<name>` Verify row's credential) | Mounted **file**, read-only, **worker and verifier containers only** | Native container cell (`cellctl`) bind at `/run/secrets/role-<service>`; `ASSAY_ROLE_SECRET_<SERVICE>_FILE` names the path (§4.4) | Never: neither the file nor the path variable. |
| Cell dev-env file (dev-only values a Verify row declares by name) | One `NAME=value` **file** per cell, written by the coordinator role only, outside every checkout | Named by `cell.env` `CELL_DEV_ENV_FILE`; reaches a window as the path `ASSAY_CELL_DEV_ENV_FILE` only in a window that can open no role secret, on a surface that proves the coordinator is the only writer (§4.5, `DR-desk-containers-35`); a row receives only the `DEVENV_*` names it declares (§4.5) | Never: neither the file nor the path variable. |

The desks mint their own short-lived, per-role GitHub tokens **from the mounted
PEM** at runtime (via `desktoken`); the PEM is therefore the root GitHub secret,
and a long-lived `GH_TOKEN`/`GITHUB_TOKEN` is not baked and not required in the
image. If a caller injects one anyway it follows the model-env rule: runtime
env, never a layer.

---

## 2. The App PEM — mounted, read-only, path-by-env

- The PEM is mounted **read-only** at the canonical path
  **`/run/secrets/assay/app.pem`**.
- The container reads that path from the environment variable
  **`ASSAY_APP_PEM_FILE`**.
- The image **may** default `ASSAY_APP_PEM_FILE` to the mount-point *path value*
  (`ASSAY_APP_PEM_FILE=/run/secrets/assay/app.pem`) as a convenience — a path
  string is not a secret. The image **must never** contain the file that path
  points to: no `COPY`/`ADD` of a PEM, no PEM written by a `RUN` step, no PEM
  embedded in a build-arg. In a correctly built image the path is defaulted and
  the file is absent until a runtime mount supplies it.
- Read-only is required: a desk never rewrites its own signing key, and a
  writable mount is an exfiltration/rotation hazard.

Injection recipes are in §4.

---

## 3. Model credentials and endpoints — runtime env only

Model access is configured entirely through runtime environment variables. None
of these may be set as an image `ENV` default, because (a) the secret-bearing
ones are credentials and (b) even the non-secret ones (endpoint URL, model
names) baked into a public image would pin a default endpoint into a
distributable artifact. The launch surfaces pass them from an operator-held
env-file or Secret.

**The full passthrough set** (enumerated so a consumer surface needs nothing
beyond this document):

**Secret-bearing — must come from a runtime Secret / env, never a layer:**

| Variable | Purpose |
|---|---|
| `CLAUDE_CODE_OAUTH_TOKEN` | Personal Claude Code subscription for the owner’s own automation. Inject only at runtime from a private, single-owner store. |
| `ANTHROPIC_API_KEY` | Primary API key for the model endpoint. |
| `ANTHROPIC_AUTH_TOKEN` | Bearer token for a gateway. Claude Code subscriptions use the separate variable above. |
| `ANTHROPIC_IDENTITY_TOKEN` | Workload-identity-federation JWT (inline form). |
| `ANTHROPIC_IDENTITY_TOKEN_FILE` | Path to a **mounted** WIF JWT file (the file is a mounted secret, like the PEM; only the path is an env value). |
| `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, `AWS_SESSION_TOKEN`, `AWS_BEARER_TOKEN_BEDROCK` | Gateway credentials when the endpoint is reached via Amazon Bedrock. |
| `GOOGLE_APPLICATION_CREDENTIALS` | Path to a **mounted** GCP service-account key file, when reaching the endpoint via Vertex AI. |

**Non-secret configuration — still runtime-supplied, never an image default:**

| Variable | Purpose |
|---|---|
| `ANTHROPIC_BASE_URL` | Endpoint / gateway base-URL override. |
| `ANTHROPIC_MODEL` | Default model id. |
| `ANTHROPIC_DEFAULT_OPUS_MODEL`, `ANTHROPIC_DEFAULT_SONNET_MODEL`, `ANTHROPIC_DEFAULT_HAIKU_MODEL`, `ANTHROPIC_SMALL_FAST_MODEL` | Per-tier model overrides. |
| `ANTHROPIC_CUSTOM_HEADERS` | Extra headers for the endpoint. |
| `ANTHROPIC_PROFILE` | Selects a named on-disk credential profile (see §5 — a mounted profile, never a host one). |
| `ANTHROPIC_FEDERATION_RULE_ID`, `ANTHROPIC_ORGANIZATION_ID`, `ANTHROPIC_SERVICE_ACCOUNT_ID`, `ANTHROPIC_WORKSPACE_ID` | Workload-identity-federation non-secret selectors. |
| `CLAUDE_CODE_USE_BEDROCK`, `CLAUDE_CODE_USE_VERTEX` | Route the agent CLI through Bedrock / Vertex. |
| `CLAUDE_CODE_USE_FOUNDRY`, `CLAUDE_CODE_USE_ANTHROPIC_AWS`, `CLAUDE_CODE_USE_ANTHROPIC_GOOGLE_CLOUD`, `CLAUDE_CODE_USE_MANTLE` | The CLI's other provider selectors. Preflight reads them only to refuse them beside `CLAUDE_CODE_OAUTH_TOKEN` (§5); it has no credential check for these routes. |
| `AWS_REGION`, `ANTHROPIC_VERTEX_PROJECT_ID`, `CLOUD_ML_REGION` | Gateway region / project selectors. |
| `HTTP_PROXY`, `HTTPS_PROXY`, `NO_PROXY` | Endpoint-reachability proxy configuration. |

An operator supplies whichever subset their endpoint needs (typically just
`ANTHROPIC_API_KEY`, plus `ANTHROPIC_BASE_URL`/`ANTHROPIC_MODEL` for a gateway).
The container treats the whole set as runtime input.

---

## 4. Per-surface injection recipes

All four surfaces implement §2 and §3 identically; only the syntax differs.
Project role secrets (§4.4) are bound by native container cells only.

### 4.1 `docker run` (interactive launch)

```
docker run -it --name <desk-name> \
  -v <desk-name>-work:/work \
  --mount type=bind,src=<host-path-to>/app.pem,dst=/run/secrets/assay/app.pem,ro \
  --env-file <operator-path>/desk.env \
  -e GODEBUG=multipathtcp=0 \
  ghcr.io/medici-finance/assay/<desk-name>:<tag>
```

`--mount …,ro` gives the read-only PEM at the canonical path; `--env-file`
carries the §3 variables. No credential appears on the command line. The `-e`
repeats the MPTCP-off setting the images already carry (CVE-2026-98432
stopgap), so an older image tag or an env-file cannot leave it unset; an
explicit `-e` outranks `--env-file`. Patched host kernels are the real fix.

### 4.2 docker compose

```
services:
  <desk-name>:
    image: ghcr.io/medici-finance/assay/<desk-name>:<tag>
    stdin_open: true
    tty: true
    env_file:
      - <operator-path>/desk.env        # the §3 variables
    secrets:
      - source: assay_app_pem
        target: /run/secrets/assay/app.pem
        mode: 0400
    volumes:
      - <desk-name>-work:/work

secrets:
  assay_app_pem:
    file: <host-path-to>/app.pem         # supplied by the operator, never committed
```

### 4.3 Kubernetes

```
# PEM as a read-only Secret volume; model env from a Secret via envFrom.
containers:
  - name: <desk-name>
    image: ghcr.io/medici-finance/assay/<desk-name>:<tag>
    env:
      - name: GODEBUG
        value: multipathtcp=0              # CVE-2026-98432 stopgap; patched node kernels are the fix
    envFrom:
      - secretRef:
          name: assay-model-credentials   # the §3 variables
    volumeMounts:
      - name: assay-app-pem
        mountPath: /run/secrets/assay      # app.pem lands read-only inside
        readOnly: true
volumes:
  - name: assay-app-pem
    secret:
      secretName: assay-app-pem
      defaultMode: 0400
      items:
        - key: app.pem
          path: app.pem
```

Manifests ship with **placeholder** Secret names / `example` values and a
`kustomization.yaml` so a cluster overlays its real secret names — the manifests
themselves carry no credential.

### 4.4 Project role secrets (native container cells)

A project secret that a worker or verifier needs for a `service:<name>` Verify
row reaches that role's container as a **path**, never a value. The scope unit
is (project repository, role, service name). Only `worker-desk` and
`verify-desk` may hold one; the reviewer, intake and the coordinator never do.

This release builds the **container surface only**. The operator keeps each
secret in an owner-only file on the host and names it in the cell's own
`cell.env` (never `defaults.env`, never the launching shell):

```
CELL_KIND=container
CELL_CONTAINER_CONFIG=<operator-path>/containers.json
CELL_ROLE_SECRET_SURFACE=container
CELL_ROLE_SECRETS=<owner>/<repo>:worker-desk:<service>=<host-path-to>/<service>.secret
```

`cellctl desk` / `up` then plans, for that role's container only:

```
--mount type=bind,src=<host-path-to>/<service>.secret,dst=/run/secrets/role-<service>,readonly
-e ASSAY_ROLE_SECRET_<SERVICE>_FILE=/run/secrets/role-<service>
```

(`.` and `-` in the service name are spelled `_` in the variable.) The
reviewer, intake and coordinator containers get no such mount and no such
variable; a binding to any of those roles refuses every launch rather than
being dropped.

`cellctl check`, `desk` and the container's own run verify, at **every**
launch and without ever opening the file, that:

- the file exists, is a regular file (not a symlink), is mode `0600` or
  stricter, is owned by the identity `cellctl` runs as, and carries no
  access-control list; its directory is owned by that identity, writable by
  nobody else, and carries no list either;
- the file lies inside no git checkout or worktree;
- the binding's project is the container cell's repository;
- no other cell under the same cells root runs host windows (they run as the
  file's owner and could open it by its path), runs on an external launcher,
  mounts the file, binds the same file, or shares a writable volume with this
  cell's containers. An unreadable cell refuses the binding.

Any failure is a `MISS` in `check` and a refusal in `desk`. Every other
surface binds nothing and refuses: a host kind (including the one-OS-user
desktop cell), a Kubernetes compatibility cell, an external
`CELL_CONTAINER_LAUNCHER`, and `CELL_ROLE_SECRET_SURFACE=host`, whose per-role
OS identity launch is a follow-up. On those surfaces, rows that need a secret
stay in the Environment-blocked queue. A harness read-deny rule is client-side
and advisory and is never enough on its own.

Inside a holding window, `deskdispatch` refuses, before any claim, every item
it cannot show to be trusted from forge data: a review-kit dispatch, an item
with no forge item behind it, an untrusted unblessed issue or change, and a
change whose head commits are not all attributed to roster logins. A window is a
holding window when its environment has any variable whose name starts with
`ASSAY_ROLE_SECRET_` (case-insensitive, set or empty) or when any file matches
`/run/secrets/role-*`, so unsetting the variable does not lift the checks. The
head check reads commit attribution, not the pusher: the forge links an
account by the email recorded in the commit, which a pusher chooses, and it
compares commits by login only. It also strips every `ASSAY_ROLE_SECRET_*`
variable from every child process it starts.

**Revocation and audit.** Replacing or deleting the host file stops future
launches only: a removed file makes the next launch for that role refuse. It
does not invalidate a copy that has already leaked; revoking a leaked secret
means rotating it at the issuing service, then replacing the file. Each launch
appends one JSON line per bound service to `<cell>/state/role-secrets.receipts`
(directory `0700`, file `0600`): launch time, cell, role, project, service,
path and the file's modification time — never the value, and never a hash of
it (a hash of a short password is a guessing oracle).

Residual exposure the surface does not remove: any other process on the host
running as the file's owner, outside every cell, can still read the file; and
a trusted worker's own dependency can exfiltrate the secret it legitimately
holds; a writer on the base repository can forge the commit attribution the
head check reads; and an admitted agent still reads comments, review bodies and
linked content from accounts outside the roster, so prompt-injection
exfiltration through that content is not covered. Keep role secrets to non-production, per-role, per-service credentials,
and rotate on any doubt.

### 4.5 Cell dev-env file

A cell keeps the dev-only values its Verify rows need (a local database host, a
local API stub's port) in **one dev-env file per cell**, in place of a `.env`
file per desk window. It is a separate, narrower class than a role secret
(§4.4): it never carries a value that a role secret or the cell database
passfile covers. The rules below are normative. The surface rule, the proof of
the coordinator-only writer and the launcher pin follow the design-decision
record `DR-desk-containers-35`, approved by the driver by name.

**Where it is named.** The cell's own `cell.env` key `CELL_DEV_ENV_FILE`, an
absolute path. Never `defaults.env`, never the launching shell. The file lies
outside every git checkout and worktree.

**Who writes and who reads.** The coordinator role (`the-desk`) is the only
writer. Implementer (`worker-desk`), reviewer (`review-desk`) and verifier
(`verify-desk`) roles read it only, and only in a window that can open no role
secret (the surface rule below). Intake neither reads nor writes it: the
ruling does not name intake, and intake runs no Verify row. The verifier
refuses a file that any role other than the coordinator can write.

**Format.** `NAME=value` lines and `#` comment lines only. Every name matches
`DEVENV_[A-Z0-9_]+` (the `DEVENV_` part of the allow-list below). No shell
expansion and no `export`.
Values are dev-only and throwaway: a local database, a local API stub.
Production values, role secrets, forge tokens, App keys, model keys and the
cell database password are never placed in it. Every value is at least **8
characters** long: the coordinator's write verb refuses a shorter one, and
admission refuses a row whose declared value is shorter, so every admitted
value is long enough to redact.

**Allow-list, deny by default.** A declarable name matches `DEVENV_[A-Z0-9_]+`,
or `ASSAY_TEST_[A-Z0-9_]+` except every name under `ASSAY_TEST_DOCKER_`, and
nothing else. The runner computes the four `ASSAY_DELIVERY_*` names itself and
takes none of them from the machine. Only the `DEVENV_` part reaches this file. No shell, dynamic
loader, interpreter, forge client, git or Assay component reads a name in the
`DEVENV_` namespace on its own, so a value the coordinator writes reaches a row only
through a name the row's command reads explicitly (for example
`PGHOST="$DEVENV_PGHOST" psql …`), where review sees it. An `ASSAY_TEST_` name
is the test-service exception (verifyrun-services/02, the
[D1 amendment](https://github.com/medici-finance/assay/issues/8271#issuecomment-7388359987)):
an admitted run adds back, after its scrub, the inherited value of each one a
row's own `Env` cell declares, and only to that row. It is never written to or
read from this file, so the coordinator cannot supply one; an
`ASSAY_TEST_DOCKER_*` name points a row at a container engine and refuses,
declared or not. Every other name refuses, which covers by construction: path and home
(`PATH`, `HOME`, `XDG_CONFIG_HOME`); the dynamic loader (`LD_PRELOAD`,
`LD_LIBRARY_PATH`, `DYLD_*`); interpreter options (`NODE_OPTIONS`,
`PYTHONPATH`, `PERL5LIB`); tool configuration (`GH_CONFIG_DIR`, `GIT_*`, the
four forge token variables, the shell-startup variables the verifier strips
from a row); agent sockets (`SSH_AUTH_SOCK`); and every other `ASSAY_*` name,
`ASSAY_ROLE_SECRET_*` and `ASSAY_CELL_DEV_ENV_FILE` included. `statusgen
--lint` refuses each of these in a Verify row's `Env` cell and names its class.
The allow-list keeps the coordinator, a non-holding role, from steering what a
holding window executes or reads as configuration through a name. It does not
by itself keep the file away from a role-secret holder (see the surface rule).

**Declared names.** A Verify row declares the names it needs in its `Env`
cell, `service:<name>:<NAME>[,<NAME>…]` (`docs/brief-rules.md` rule 45). A row
that declares no names receives none from the file. When the verifier admits a
row, it passes only the declared names the file supplies, records those names
and the file's sha256 in the row's attestation, never a value, and redacts
every admitted value from the captured output. A declared `ASSAY_TEST_` name
does not come from the file: it takes the add-back path in the allow-list
paragraph above.

**Change receipts.** Every write appends a receipt: the time, the file's new
sha256, the names added and the names removed. Never a value. Every write also
adds one nonce comment line carrying at least 128 bits from the operating
system's cryptographic random source, so the digest that receipts and
attestations record is not a guessing oracle for a value (the reason §4.4's
receipts record no hash of a role secret).

**Surface rule: kept away from every role-secret holder.** The design-decision
record `DR-desk-containers-35`
(`docs/streams/decisions/DR-desk-containers-35.md`) picks option 1 of the brief
that wrote this section
(`docs/streams/desk-containers/brief-35-cell-dev-env-file-contract.md`,
`## Human decision`). **The file and its path reach only windows that can open
no role secret (§4.4), and a row that declares names is admitted only in such a
window.** Removing `ASSAY_ROLE_SECRET_*` variables from a row makes it unaware
of a role secret's path, not unable to open the file; it is never claimed as
this separation. Per surface:

- **Container cell.** The file is mounted read-write only into the coordinator
  container, and read-only only into containers that mount no role secret. A
  worker or verifier container with a role secret mounted gets no dev-env mount
  and no `ASSAY_CELL_DEV_ENV_FILE` path, so the coordinator's writable mount is
  never shared with a holding container. Intake gets no mount and no path. A
  cell that needs both kinds of row runs them in separate containers.
- **Host cell.** The coordinator role's OS identity owns the file, and no other
  role identity can write the file or its directory, by mode, owner or
  access-control list. A host window that can open a role-secret file gets no
  dev-env path. Role secrets bind on the container surface only today (§4.4);
  withholding the path keeps a host window unaware of the file, not unable to
  open it, so before any host surface binds a role secret the file must also
  be made unreadable to every holder identity on that host by mode or
  access-control list.
- **One OS user, or no proof.** A cell whose role windows share one OS user
  binds no dev-env file, and rows that declare names stay could-not-check. A
  cell that cannot both keep the file away from every holder and prove the
  coordinator-only writer on its surface binds no file.

This meets both clauses of DR-desk-containers-34 that bind here, as written,
and amends neither: no non-holding identity (the coordinator is one) writes
anything a holding window executes or reads as configuration, because no
holding window reads the file or shares the coordinator's writable mount; and a
row that receives dev-env values cannot open a role secret, because it is
admitted only in a window that can open none.

**How the verifier learns the coordinator's identity.** Only from the launcher
record (below): the launcher records, from the cell's identity map, the
coordinator role's identity, on a container cell each role's mount mode for the
file, and for every window the role-secret files it can reach. The verifier
never learns any of these from the dev-env file, `cell.env`, the cells root,
the worktree or a variable a window can set. A missing, unreadable or
unanchored record refuses.

**How each surface proves that only the coordinator can write.** *Writable only
by its owner* means no identity but the owner holds, by a group or other mode
bit or by any access-control entry, a right that can write, replace, rename or
remove an entry (write, append, delete, delete-child, add-file,
add-subdirectory, change permissions, change owner). Every check opens without
following a symlink and runs on the opened descriptor, and anything it cannot
determine refuses.

- **Container cell:** the verifier's own mount of the file is read-only, and the
  launcher record states that only the coordinator container mounts it
  read-write. The verifier's own mount says nothing about the other roles'
  mounts, so where the cell gives no such record the file refuses.
- **Host cell:** the file's owner, read from the operating system, is the
  coordinator identity the launcher record names; the file is writable only by
  its owner; and every directory on its path, from the filesystem root down,
  is owned by the system administrator, the launcher identity or the
  coordinator and is writable only by its owner, with no sticky-bit exception.
  A file owned by any other identity, or under a directory another identity
  can write, refuses.
- **Both surfaces:** the file, the launcher record, the anchor and every
  directory above either lie on a filesystem kind on a compiled-in allow-list
  of known local kinds whose reported owner and mode reflect who can write
  them; an unknown kind, a network or user-space kind, and an allow-listed kind
  mounted to ignore ownership each refuse.

**Launcher record and its anchor.** The launcher writes, per window, the
coordinator identity, the dev-env mount mode and the role-secret files the
window can reach, as an identity that is none of the role identities, the
coordinator's included. The record is trusted only through an anchor it does
not supply: one record per launcher at a fixed name in the launcher anchor
directory, never under `<cell>/state/` and never at a path from `cell.env`, the
cells root or a variable. The anchor directory's owner and the record's owner,
read from the operating system, must both equal the pinned launcher identity
(below), never whichever identity happens to own the anchor; the record is
writable only by its owner and is not a symlink; and every component from the
filesystem root down to the anchor is owned by the system administrator or the
pinned launcher identity, writable only by its owner, and not a symlink. A
launcher that is a role identity, or is not the pinned identity, writes no
record. On a container cell the launcher binds that one record file read-only
into each verifier container at a fixed in-container path and into no other
container, and the verifier checks that mount in place of an owner check. The
verifier admits a row that declares names only when the record says the row's
window binds no role secret and an open of every role-secret path the record
lists fails from the row's environment.

**Launcher pin: one install file.** The pin is the launcher identity and the
launcher anchor directory's fixed absolute path. It is kept in **one install
file**, never compiled in, and that file is the one source both the verifier
and the launcher read; neither keeps a second copy. The install file's own path
is fixed and compiled into both from one definition:

| Platform | Install file |
|---|---|
| Linux | `/etc/assay/launcher-pin` |
| macOS | `/private/etc/assay/launcher-pin` (`/etc` is a symlink there) |
| Container cell, verifier container only | `/run/assay/launcher-pin`, a read-only file mount, checked as the record mount is |

On a container cell the install file reaches only the verifier container. A
platform with no path in this table (Windows today) binds no dev-env file. The
install file is owned by the system administrator, writable only by its owner,
not a symlink and on an allow-listed filesystem kind, and every directory on
its path is owned by the system administrator, writable only by its owner, not
a symlink and on an allow-listed filesystem kind, so neither a role identity
nor the launcher identity can change the pin. Neither the pin nor the install
file's path is ever read from a variable. An install file that is missing,
unreadable or fails any of these checks refuses: the verifier admits no record
and the launcher writes none. The filesystem allow-list stays compiled in, and
grows only by a reviewed change. A launcher and a verifier whose sources
disagree fail closed: each refuses what its own pin or list refuses, and the
verifier admits only a record it accepts itself. The launcher identity and the
anchor path of any particular install are install-time facts that each install
writes into its install file; this document names only where they are kept and
the checks they pass. The install file's format and the operator's provisioning
of the launcher identity are built by briefs desk-containers/36 and
desk-containers/37.

**Until the launcher and admission land, nothing binds.** The record above is
approved, but the launcher behaviour (desk-containers/37: the
`ASSAY_CELL_DEV_ENV_FILE` projection, the launcher record, the write verb and
its receipts) and the verifier's admission (desk-containers/36) are not built
yet. Until both are, **no surface binds a dev-env file**: `cellctl` projects no
path into any window, and a Verify row that declares names stays
could-not-check. A credential channel is never opened by default. Per-desk
`.env` files retire only once a surface binds the cell file.

---

## 5. Fail-closed behaviour

A desk container that starts **without** its PEM or without a usable model
credential **reports exactly what is missing and exits non-zero**. It does not
start in a degraded or anonymous mode, and — critically — **it never falls back
to ambient host credentials.**

The model SDK and CLI can also find credentials on disk. Whichever credential
type a desk uses, that search must end at the **runtime-injected** credential
and nowhere else:

- The image ships **no** baked credential profile, and `$HOME`/config does not
  resolve to any host-mounted profile directory the operator did not
  deliberately supply as a runtime secret.
- If the intended runtime credential is absent, the desk **fails** — it must not
  silently succeed by resolving to whatever profile or host credential happens
  to be reachable. "Started successfully on an unknown credential" is the exact
  failure this rule forbids.

**Subscriptions.** For [Claude Code subscription authentication](https://code.claude.com/docs/en/authentication),
use the owner’s `claude setup-token` flow. Keep account credentials private.
Do not share the subscription across users, alias it to a gateway token or
combine it with another provider. Use a dedicated per-role Secret or private
env file, never a shared desk default.

When `CLAUDE_CODE_OAUTH_TOKEN` is set, preflight refuses to start if any of
these is also non-empty:

- `ANTHROPIC_API_KEY`, `ANTHROPIC_AUTH_TOKEN`, `ANTHROPIC_IDENTITY_TOKEN`,
  `ANTHROPIC_IDENTITY_TOKEN_FILE`, `ANTHROPIC_PROFILE`,
  `AWS_BEARER_TOKEN_BEDROCK`, `GOOGLE_APPLICATION_CREDENTIALS`
- `ANTHROPIC_BASE_URL`, `ANTHROPIC_CUSTOM_HEADERS`
- `CLAUDE_CODE_USE_BEDROCK`, `CLAUDE_CODE_USE_VERTEX`,
  `CLAUDE_CODE_USE_FOUNDRY`, `CLAUDE_CODE_USE_ANTHROPIC_AWS`,
  `CLAUDE_CODE_USE_ANTHROPIC_GOOGLE_CLOUD`, `CLAUDE_CODE_USE_MANTLE`

Preflight checks presence and these conflicts only. It cannot validate the
token, prove billing, or see managed gateway settings and API key helpers; the
operator must exclude those.

The boot sequence therefore checks, before doing any signing or model call:

1. `ASSAY_APP_PEM_FILE` names a file that exists and is readable; else print the
   expected path (`/run/secrets/assay/app.pem`) and exit non-zero.
2. A model credential is present in the runtime environment (or an explicitly
   mounted, operator-supplied profile/WIF file is configured); else print which
   of the §3 variables are missing and exit non-zero.

Precise exit codes and message text are the launch script's to define
(`desk-run.sh`), but the contract is: **missing credential ⇒ named error ⇒
non-zero exit ⇒ no ambient fallback.**

---

## 6. No secret in any image layer — what it forbids

The rule **no secret in any image layer** is enforced mechanically by
`scripts/layer-secret-scan.sh`, which fails a build carrying key-shaped
material. Concretely, an image-producing change must not:

- `COPY` or `ADD` a PEM, token, key file, or env-file into any layer.
- Pass a credential as a `--build-arg` (build-args are echoed into layer
  history even when the final stage does not keep the file).
- Set a credential as an `ENV` **value** default (the path *value* of
  `ASSAY_APP_PEM_FILE` is allowed; a key value is not).
- Leave a credential in layer history via a `RUN` step that wrote then deleted
  it (the earlier layer still contains it).
- Write a credential in one layer and overwrite that path in a later layer,
  for example by a second `COPY` or by replacing the file with a directory.
  The earlier layer still contains the credential.

`scripts/layer-secret-scan.sh <image>` walks `docker history`, the image config
environment, and every layer's filesystem for PEM blocks, GitHub token prefixes
(`ghp_`, `ghs_`, `github_pat_`), and model API-key shapes (`sk-ant-`, `sk-`),
exiting non-zero on any hit. It extracts and scans each layer on its own, never
a merged view of the image, so whatever a later layer does to a path cannot
hide what an earlier layer wrote there. `scripts/layer-secret-scan.test.sh` is
its mutation proof: it bakes an obviously-fake key into throwaway fixture
images, including keys that a later layer overwrites or replaces, and asserts
the scan goes red, so the scan is known to fire and is not a control that only
ever passes. The scan is fail-closed: an image it cannot read in full exits 2,
never clean, and the test holds it to that with fixtures it must refuse.
`scripts/layer-secret-scan.mutate.sh` runs that test against mutated copies of
the scan, a merged-view scan and one per fail-closed step, and requires each
fixture to fail against its own mutant.
