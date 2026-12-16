# Local PostgreSQL for a multi-cell host

One PostgreSQL server in Docker, on loopback, serving the host cells on one machine: one
database and one restricted role per cell, a runtime-only superuser credential, per-cell logical
backups, a one-cell restore that never runs cell code as the superuser, and a drill that proves
all of it on throwaway servers. The files live in [`containers/postgres/`](../containers/postgres/).

This profile owns the server, the per-cell database and role, their credentials, backups, and the
two `cell.env` keys that tell a cell where its database is. It creates no consumer table, schema
or migration: what goes inside a cell's database belongs to the consumer that owns it. Each cell
role owns its database, so a consumer creates its own schemas there without further privilege.
Cell roles cannot create databases; a test suite that creates and drops databases needs its own
disposable server, not this one.

**Read [§Isolation boundary](#isolation-boundary) before you rely on any of this to keep cells
apart.** On a shared OS user it keeps cell roles apart at the database layer and nothing more.

The same shape on a cluster, and the move of a cell from this server to it, are in
[§PostgreSQL on Kubernetes](#postgresql-on-kubernetes).

## Files

| Path | What it is |
|------|------------|
| `compose.yaml` | The `assay-postgres` compose project: the pinned image, the loopback port, the data volume, the health check, the superuser secret. |
| `initdb/00-harden.sql` | Runs once on a fresh volume: PUBLIC loses `CONNECT` and `TEMPORARY` on `postgres` and `template1`. |
| `provision-cell.sh` | Creates or converges one cell's database and role on the live server; `--enable-login` / `--disable-login`. |
| `backup.sh` | Per-cell `pg_dump -Fc` files plus globals and a manifest, with retention. |
| `restore.sh` | Restores one cell from one dump; the cell's role ends `NOLOGIN`. |
| `check-isolation.sh` | Read-only drift check of the database-layer controls. |
| `drill.sh` | The restore drill on two throwaway compose projects. |
| `lib.sh` | Helpers the scripts share (sourced, never run). |
| `scram-verifier.py` | Computes a SCRAM-SHA-256 verifier on the client (Python standard library only), after an RFC 7677 self-test. |

Every script takes `--help`, runs with `set -euo pipefail`, refuses rather than guesses, and never
puts a password on an argv or in an environment variable.

## The server

- **Image.** `postgres:18.6-trixie`, pinned by digest in `compose.yaml`. To move the pin, resolve
  the new digest from the registry (`docker buildx imagetools inspect postgres:<tag>`), never copy
  one from a document. The [Kubernetes component](#postgresql-on-kubernetes) pins an 18.7 operand
  under CloudNativePG 1.30.2, so a move to such a cluster is same-major with a newer minor.
- **Volume.** The named volume `assay-postgres-data` (compose prefixes the project:
  `assay-postgres_assay-postgres-data`) at `/var/lib/postgresql`. The PostgreSQL 18 image keeps
  `PGDATA` at `/var/lib/postgresql/18/docker`; mounting the pre-18 path `/var/lib/postgresql/data`
  leaves the data in an anonymous volume. **Never put this volume on a network filesystem.**
- **Network.** Published on `127.0.0.1:${ASSAY_PG_HOST_PORT:-5432}` only. **No TLS**: the
  listener is loopback-only. Cells on other machines need a server with TLS, not this one.
- **Authentication.** `POSTGRES_INITDB_ARGS=--auth-local=peer --auth-host=scram-sha-256`
  replaces the image's default `trust` for the socket and loopback: inside the container the socket
  takes only the matching OS user (the scripts' `docker compose exec -u postgres` superuser path),
  and every TCP connection, loopback included, needs a SCRAM password. These are initdb arguments:
  they apply to a fresh volume.
- **Separate project.** The database is its own compose project, not part of any desk compose
  file, so `docker compose down` on the desks never stops it and host cells that are not containers
  use it too. A desk compose file that wants its network references it as `external:`; it never
  copies the service.
- **`pg_stat_statements` is not preloaded.** Its view would keep the text of a `CREATE ROLE`,
  verifier included. The provisioning and restore sessions also run
  `SET pg_stat_statements.track_utility = off`, so the property survives if you add the module
  later.

## Credentials

The **superuser password** is a compose secret, read at runtime from
`$ASSAY_PG_SECRETS_DIR/superuser.password` (the runtime-injection rule of
[`containers/secrets.md`](../containers/secrets.md) §4.2). Compose refuses to resolve the file
when `ASSAY_PG_SECRETS_DIR` is unset; there is no default path inside the repository. A suggested
home is `~/.config/assay/postgres/`, directory mode 0700, file mode 0600:

```sh
export ASSAY_PG_SECRETS_DIR="$HOME/.config/assay/postgres"
mkdir -p -m 700 "$ASSAY_PG_SECRETS_DIR"
( umask 077; head -c 32 /dev/urandom | base64 | tr -d '\n=' | tr '+/' '-_' \
    > "$ASSAY_PG_SECRETS_DIR/superuser.password" )
```

The image's entrypoint reads the file through `POSTGRES_PASSWORD_FILE` and, inside the
container, exports its value as `POSTGRES_PASSWORD` into the server process's environment. That
is the image's behaviour (the container's configuration carries only the file path); anyone who
can `docker compose exec` into the container can already act as the superuser (see
[§Isolation boundary](#isolation-boundary)).

Each **cell's credential** is one libpq pgpass file, `host:port:database:user:password`, outside
the repository, beside the cell's other hand-provisioned credentials. Create it yourself or let
`provision-cell.sh --generate` write it (mode 0600, 32 random bytes base64url-encoded). The script
refuses a file whose mode is not 0600 or 0400, a file with more than one entry, and a password
outside `[A-Za-z0-9_-]{32,}` (no character pgpass or psql quoting treats specially). Mode 0600
guards against other OS users only — not against other cells on the same OS user.

**The plaintext password never reaches the server.** PostgreSQL logs a failing statement in full
by default, and the server log is the container log. So `provision-cell.sh` and `restore.sh`
compute a SCRAM-SHA-256 verifier on this host (`scram-verifier.py`, 4096 iterations, a 16-byte
random salt: the form `psql`'s `\password` sends) and send only that, on stdin. The script runs
the RFC 7677 test vector first and refuses on any failure; there is no plaintext fallback. As an
independent second layer the session first runs `SET log_min_error_statement = panic` and
`SET log_statement = none`, so even a failing statement is not written out.

The superuser secret, the pgpass files and the backup directory are database credentials that
[`containers/secrets.md`](../containers/secrets.md)'s inventory does not list yet. This profile
follows that document's rules unchanged; adding them to the inventory is a separate decision.

## Start and stop

```sh
export ASSAY_PG_SECRETS_DIR="$HOME/.config/assay/postgres"
docker compose -f containers/postgres/compose.yaml up -d --wait    # returns once healthy
docker compose -f containers/postgres/compose.yaml stop            # keeps the volume
docker compose -f containers/postgres/compose.yaml start
```

`down` removes the container and keeps the volume. **`down -v` deletes every cell's data.** The
health check is `pg_isready` over TCP to `127.0.0.1` inside the container: during first
initialisation the image runs a socket-only temporary server, which a socket probe would report as
ready too early.

## Provision a cell

```sh
containers/postgres/provision-cell.sh --cell example-cell \
  --passfile "$HOME/.config/assay/cells/example-cell.pgpass" --generate
```

The database and the role are both named `cell_` plus the cell name lowercased, with each `-`,
`/` and `.` replaced by `_` (`example-cell` becomes `cell_example_cell`). Names outside
`^[A-Za-z0-9][A-Za-z0-9._/-]*$`, or mapping to more than 63 bytes, are refused. Two cell names
can map to one identifier (`a-b` and `a/b`): the database's comment records the cell name, and a
second cell that maps onto it is refused.

The role is `LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS` with
`CONNECTION LIMIT` from `--connection-limit` (default 20), and owns its database; PUBLIC loses
`CONNECT` and `TEMPORARY` on it. Running the script again converges the role, its password, the
ownership and the grants. An existing role keeps its `LOGIN`/`NOLOGIN` state: only
`--enable-login` turns a login back on, so re-provisioning cannot undo a restore's `NOLOGIN`.

The script prints the DSN and the two lines that point the cell at it:

```sh
cellctl set example-cell 'CELL_DB_DSN=host=127.0.0.1 port=5432 dbname=cell_example_cell user=cell_example_cell sslmode=disable'
cellctl set example-cell "CELL_DB_PASSFILE=$HOME/.config/assay/cells/example-cell.pgpass"
```

With `CELL_DB_DSN` set, every role window of the cell gets `ASSAY_CELL_DB_DSN` (the DSN, which
carries no password) and `PGPASSFILE` (the path); libpq reads the password from the file itself.
Unset, neither variable exists in the window, and one the launching shell carried (another
database cell's) is removed rather than passed through; with `CELL_DB_DSN` set and no
`CELL_DB_PASSFILE`, the cell gets no `PGPASSFILE` at all. A DSN that carries a password is never
composed: `cellctl desk` refuses the launch without printing it. `cellctl check` adds rows for a cell
with a database: the DSN carries no password, the passfile is absolute, readable and 0600/0400,
and a `container` kind cell fails (container cells cannot reach this database yet). A Kubernetes
compatibility cell is refused too: `cellctl desk`, `up` and `check` name `CELL_DB_DSN` (or
`CELL_DB_PASSFILE`) and refuse rather than drop it, because that path composes no database
environment. See [`docs/cellctl.md`](cellctl.md).

`check-isolation.sh` checks the server for drift in the database-layer controls (PUBLIC grants on
`cell_%`, `aside_%`, `postgres` and `template1`; cell database ownership; forbidden role
attributes; no superuser but `postgres`; no leftover `assay_restore`). It never changes anything.

## Backups

```sh
containers/postgres/backup.sh --out "$HOME/.local/share/assay/postgres-backups" --keep 7
```

Each run writes `<out>/<UTC stamp>/`: one `pg_dump -Fc` file per `cell_%` database,
`globals.sql` (`pg_dumpall --globals-only --no-role-passwords`) and a `manifest` holding the start
time, the server version and each file's sha256. It runs under `umask 077` (directory 0700, files
0600), refuses an `--out` inside the repository working tree, and keeps the newest `--keep` stamp
directories. The backup directory holds every cell's data: it is as sensitive as the database.

Scheduling is yours; daily is suggested. One example each (set `ASSAY_PG_SECRETS_DIR`, and use
absolute paths):

```sh
# cron (crontab -e): 03:15 every day
15 3 * * * ASSAY_PG_SECRETS_DIR=$HOME/.config/assay/postgres /path/to/checkout/containers/postgres/backup.sh --out $HOME/.local/share/assay/postgres-backups
```

```xml
<!-- launchd: $HOME/Library/LaunchAgents/com.example.assay-postgres-backup.plist -->
<plist version="1.0"><dict>
  <key>Label</key><string>com.example.assay-postgres-backup</string>
  <key>ProgramArguments</key><array>
    <string>/path/to/checkout/containers/postgres/backup.sh</string>
    <string>--out</string><string>/path/to/homedir/.local/share/assay/postgres-backups</string>
  </array>
  <key>EnvironmentVariables</key><dict>
    <key>ASSAY_PG_SECRETS_DIR</key><string>/path/to/homedir/.config/assay/postgres</string>
  </dict>
  <key>StartCalendarInterval</key><dict><key>Hour</key><integer>3</integer><key>Minute</key><integer>15</integer></dict>
</dict></plist>
```

```ini
# systemd --user: ~/.config/systemd/user/assay-postgres-backup.service
[Service]
Type=oneshot
Environment=ASSAY_PG_SECRETS_DIR=%h/.config/assay/postgres
ExecStart=/path/to/checkout/containers/postgres/backup.sh --out %h/.local/share/assay/postgres-backups

# ~/.config/systemd/user/assay-postgres-backup.timer
[Timer]
OnCalendar=*-*-* 03:15
Persistent=true
[Install]
WantedBy=timers.target
```

**Recovery point.** A restore returns a cell to the START of the dump it restores. The recovery
point objective is the dump interval: 24 hours on the daily schedule. This profile has no
point-in-time recovery and no WAL archiving, and claims no zero-loss recovery. Each cell restores
on its own, without touching the others.

## Restore

```sh
cellctl down example-cell
containers/postgres/restore.sh --cell example-cell \
  --dump "$HOME/.local/share/assay/postgres-backups/<stamp>/cell_example_cell.dump"
# ... run the consumer's reconcile procedure ...
containers/postgres/provision-cell.sh --cell example-cell --enable-login
```

In order, `restore.sh`:

1. sets the cell's role `NOLOGIN` before anything else — **it stays `NOLOGIN`**;
2. refuses while any session of that role is open (stop the cell first);
3. renames the current database aside to `aside_<YYYYMMDDTHHMMSSZ>_<8 hex>` (never dropped);
4. creates a fresh database with the same owner, the same `REVOKE ... FROM PUBLIC` and the cell
   comment;
5. creates each extension the dump lists, by **name** only, as the superuser (the image ships its
   scripts; the dump's own text for it is never run). It refuses an extension the image lacks,
   one the image does not mark trusted unless you pass `--allow-extension <name>` after review,
   and one that lives in a schema the dump itself creates;
6. creates the one-shot role `assay_restore` (`NOINHERIT`, `CONNECTION LIMIT 1`,
   `VALID UNTIL` now plus `--deadline-minutes`, default 60, a random password set by verifier),
   granted the cell role `WITH INHERIT FALSE, SET TRUE` and `CONNECT` on the fresh database; it
   refuses if `assay_restore` already exists, so only one restore runs at a time;
7. loads the data with `pg_restore --role=<cell role> --no-owner --exit-on-error
   --single-transaction`, **authenticated as `assay_restore`**: TCP to `127.0.0.1` inside the
   container (SCRAM; the container's socket would be peer-authenticated and make the password
   moot), the password in a 0600 pgpass file in a `mktemp -d` directory. It first checks that the
   session is a non-superuser `assay_restore` session and refuses otherwise;
8. on every exit path, as the superuser: (1) `ALTER ROLE assay_restore NOLOGIN`; (2) terminates
   its sessions; (3) `REASSIGN OWNED BY assay_restore TO <cell role>` and `DROP OWNED BY
   assay_restore` in the restored database; (4) `DROP ROLE assay_restore`. A failed step is
   named (`teardown step 4: DROP ROLE assay_restore failed`) and the restore fails even when the
   data loaded.

Why the data load never runs as the superuser: a cell's dump is cell-controlled input. The cell
role owns its database, so it can define a `SECURITY INVOKER` function called from a `CHECK`
constraint, and the load calls it for every row as the restoring session. `SET ROLE` alone does not
contain it, because the function can `RESET ROLE`. Here that lands on `assay_restore`, which holds
nothing but `CONNECT` on the fresh database. `VALID UNTIL` is the second layer behind the
teardown: a role that survives a failed teardown cannot log in past the deadline, whatever
password cell code set for it, and `check-isolation.sh` fails while it exists.

The cell stays unable to connect until the consumer's reconcile procedure has run and you run
`--enable-login`. **Aside databases are not backed up** (`backup.sh` dumps `cell_%` only) and
nothing treats one as a cell. To keep one, dump it by hand
(`docker compose -f containers/postgres/compose.yaml exec -T -u postgres postgres pg_dump -Fc -d <aside name> > <file>`);
to discard it, `DROP DATABASE` it as the superuser once you no longer need it.

## Drill

```sh
containers/postgres/drill.sh
```

The drill brings up two throwaway compose projects, `assay-pg-drill-<id>-a` and `-b`, each with
a fresh volume and a free loopback port, and tears both down (`down -v`) on every exit path. It
provisions two cells and checks the database layer between their roles (no connection to the
other cell's database or to `postgres`, no forbidden role attribute, a wrong password refused),
forces one provisioning run to fail at its role statement and checks that the container log holds
neither that cell's password nor any SCRAM verifier, plants an escalation and persistence probe
in one cell, backs up, restores into the second server, and checks the restore: no new superuser,
no `assay_restore` left (nor anything it owns), the probe's password does not log in, the probe's
marker row was never written, the teardown ran steps 1–4 in order, the role is `NOLOGIN` until
`--enable-login`, `check-isolation.sh` passes, and the restored data equals the dump's. Finally it
checks that no drill volume is left. It never names the operator's `assay-postgres` project.
Without a running Docker daemon it refuses (could-not-check, never a pass). Run it after any
change to these scripts, and after moving the image pin.

## Major upgrades

PostgreSQL does not open an existing data directory with a newer major version. A major upgrade
is: `backup.sh`, stop the server, start the new major on a **new** volume, provision every cell
again (same passfiles), `restore.sh` each cell, run each consumer's reconcile procedure, and
`--enable-login`. Keep the old volume until the new server has run through a backup cycle.

## Isolation boundary

**What holds: the database layer isolates cell roles from each other.** One cell's role, used as
that role, cannot open another cell's database or act outside its own: PUBLIC holds no `CONNECT`
on any cell database (the single control), and a role that did connect owns nothing there and is
granted nothing beyond PostgreSQL's default PUBLIC privileges (`USAGE` on schema `public`,
`EXECUTE` on functions whose owner has not revoked it) — the second layer. `check-isolation.sh`
detects drift in the first.

**The administrator is trusted.** This profile does not isolate cells from the database
superuser. A profile that needs that gets a separate server.

**Host cells on one OS user are NOT separated at the credential layer.** Every host cell runs as
the operator's OS user, with that user's file authority, and every pgpass file and the backup
directory belong to that same user. Any host cell's process can read another cell's pgpass file
and connect as that cell, and `REVOKE CONNECT` never comes into play. Worse, **any such cell can
reach the superuser**, by either of two paths:

- **the secret file:** `superuser.password` under `ASSAY_PG_SECRETS_DIR` belongs to the same OS
  user, and the port is published on loopback, so a cell can read it and connect as `postgres`;
- **the Docker daemon:** any process that can reach the daemon gets an in-container superuser
  session through `docker compose exec` — the path `provision-cell.sh` itself uses.

So on a shared OS user the boundary does not hold against a same-user cell at all: such a cell can
become the administrator this profile trusts, and every control here that guards against a cell
(the restore role, `NOLOGIN`, `REVOKE CONNECT`) is moot for it.

Separating cells needs a mechanism this profile does not ship. Whatever it is must withhold, from
every cell, **all three** of: other cells' credential and backup paths; the superuser secret
directory; and Docker daemon access (no membership in the `docker` group, no reach to the daemon
socket, no rootless daemon under the cell's user). Candidates:

- a separate OS user per cell that meets all three;
- a harness sandbox that denies all three;
- a separate server per cell.

A per-cell OS user that is in the `docker` group, or a sandbox that still allows the secret
directory or the daemon socket, **does not qualify**. Nothing in this profile, its check rows or
its drill claims that cells are separated from each other beyond the database layer.

## PostgreSQL on Kubernetes

The same shape on a cluster, with [CloudNativePG](https://cloudnative-pg.io/): one `Cluster` named
`assay-pg` in namespace `assay-pg`, one `DatabaseRole` and one `Database` per cell, Secrets you
create out of band, continuous WAL archiving and a daily base backup to an S3-compatible object
store, and an explicit migration of one cell at a time from the local server. The package is
example manifests: nothing here installs an operator, applies to a cluster for you, or carries a
credential value.

| Path | What it is |
|------|------------|
| [`containers/k8s/components/postgres/`](../containers/k8s/components/postgres/) | Kustomize component: `Cluster`, Barman Cloud Plugin `ObjectStore`, `ScheduledBackup`, and one cell's `DatabaseRole` and `Database`. `secret.example.yaml` shows Secret shapes and is not part of the build. |
| [`containers/k8s/components/postgres-networkpolicy/`](../containers/k8s/components/postgres-networkpolicy/) | Opt-in component: the ingress `NetworkPolicy`. |
| [`containers/k8s/overlays/postgres/`](../containers/k8s/overlays/postgres/) | Reference overlay: the desk base plus both components, with example values. |
| [`containers/k8s/overlays/postgres-kind/`](../containers/k8s/overlays/postgres-kind/) | For the drill only: one instance, a throwaway object store, two test identities. |
| `containers/postgres/cnpg-harden.sql` | Run once on a new cluster. |
| `containers/postgres/migrate-cell.sh` | Moves one cell from the local server to the cluster. |
| `containers/postgres/check-isolation.sh --kubectl <namespace>/<cluster>` | The drift check, against the cluster's current primary. |
| `containers/postgres/kind-drill.sh` | The Kubernetes drill, in a throwaway kind cluster it creates and deletes ([§Kind drill](#kind-drill)). |

### Prerequisites and versions

You install these, by your own GitOps or by hand. Each is cluster-scoped, so the component does
not do it.

| What | Version this package was written against |
|------|------------------------------------------|
| Kubernetes | one that CloudNativePG 1.30 supports (1.34 to 1.36) |
| [cert-manager](https://cert-manager.io/) | v1.21.3 (the plugin requires cert-manager) |
| CloudNativePG operator | 1.30.2, in `cnpg-system` |
| Barman Cloud Plugin | v0.15.1, in the operator's namespace |
| Namespace `assay-pg` | create it before the first apply; the component does not |

Label the namespace for the `restricted` Pod Security Standard, as the desk base does for its own
namespace. Run the label with `--dry-run=server` first: the API server then prints a warning for
each running pod that would break the standard, and changes nothing.

```sh
kubectl label namespace assay-pg pod-security.kubernetes.io/enforce=restricted --dry-run=server
kubectl label namespace assay-pg pod-security.kubernetes.io/enforce=restricted
```

The disposable kind drill leaves the namespace unlabelled. Its RustFS process runs as UID and
GID 10001 with a read-only root filesystem. The Pod's filesystem group gives it write access to
the temporary volumes at `/data` and `/logs`. This drill does not qualify namespace-wide policy
enforcement on a real cluster.

The operand image is `ghcr.io/cloudnative-pg/postgresql:18.7-system-trixie`, pinned by digest in
`cluster.yaml`. The local server above is 18.6, so a migration is same-major with a newer minor.
To move a pin, resolve the digest from the registry and read that release's CRDs; never copy one
from a document.

Your host also needs, for the migration and the checks: `kubectl`, `psql` and `pg_restore` of
major 18, `python3`, `cellctl`, and Docker for the source server.

### Using the component

Add the components to your overlay. Nothing in them is specific to one GitOps tool.

```yaml
components:
  - <path to this repository>/containers/k8s/components/postgres
  - <path to this repository>/containers/k8s/components/postgres-networkpolicy
```

Set these in your overlay:

| Value | Where |
|-------|-------|
| Instances (default 3) | `Cluster` `spec.instances` |
| Storage size (default 10Gi) and class | `Cluster` `spec.storage.size`, `spec.storage.storageClass` |
| Anti-affinity | `Cluster` `spec.affinity` |
| Endpoint, bucket and prefix, credential Secret | `ObjectStore` `spec.configuration` |
| Retention (default 30d) | `ObjectStore` `spec.retentionPolicy` |
| The cells | copy the component into your repository and replace `cell-example-cell.yaml` with one such file per cell |

**Availability.** Three instances on one node, or in one zone, do not survive losing it. For real
availability require anti-affinity on a topology key that follows real failure domains, with at
least as many domains as instances:

```yaml
spec:
  affinity:
    enablePodAntiAffinity: true
    podAntiAffinityType: required
    topologyKey: topology.kubernetes.io/zone
```

Replicas are not backups: a deleted row or a dropped database is replicated at once.

**Multipath TCP.** The component sets `GODEBUG=multipathtcp=0` on the `Cluster` (`spec.env`) and on
the plugin's sidecar (`ObjectStore` `spec.instanceSidecarConfiguration.env`), as this repository
does for the containers it deploys. Keep both when you override either object. The operator and the
plugin you install yourself are outside the component, so set it on them too. Whether the operator
carries `spec.env` into its bootstrap init containers and jobs was not checked.

### Secrets

Create each Secret out of band, by hand or through External Secrets, Sealed Secrets or SOPS.
[`secret.example.yaml`](../containers/k8s/components/postgres/secret.example.yaml) documents
the names, namespace, types and required keys. The component omits it from the build.
Keep all credential values outside the repository.

- **One per cell**, type `kubernetes.io/basic-auth`, named by the `DatabaseRole`'s
  `passwordSecret`, with `username` equal to the role name. The label `cnpg.io/reload: "true"`
  makes the operator apply a changed password.
- **The object-store credential**, `assay-pg-store-credentials`, with keys `ACCESS_KEY_ID` and
  `ACCESS_SECRET_KEY`. **Scope it to the one bucket and prefix the `ObjectStore` names, with read,
  write and list there only**: that location holds every cell's data and WAL.

By hand, without putting a password on an argv:

```sh
d="$HOME/.config/assay/cells"
( umask 077
  mkdir -p "$d"
  head -c 32 /dev/urandom | base64 | tr -d '\n=' | tr '+/' '-_' > "$d/example-cell.k8s-password" )
kubectl -n assay-pg create secret generic cell-example-cell-db --type=kubernetes.io/basic-auth \
  --from-literal=username=cell_example_cell --from-file=password="$d/example-cell.k8s-password"
kubectl -n assay-pg label secret cell-example-cell-db cnpg.io/reload=true
```

The object-store credential the same way: write the bucket-scoped key pair your object store
issued into two mode-0600 files, then create the Secret from those files and remove them.

```sh
kubectl -n assay-pg create secret generic assay-pg-store-credentials \
  --from-file=ACCESS_KEY_ID=<file holding the key id> \
  --from-file=ACCESS_SECRET_KEY=<file holding the secret key>
```

The cell's pgpass file for the cluster holds the same password on one line, mode 0600:
`<host of the DSN>:<port>:cell_example_cell:cell_example_cell:<password>`. Remove the separate
password file once the Secret and the pgpass file exist.

### Harden a new cluster

Once, after the new cluster is healthy and before any cell uses it:

```sh
primary=$(kubectl -n assay-pg get clusters.postgresql.cnpg.io assay-pg -o 'jsonpath={.status.currentPrimary}')
kubectl -n assay-pg exec -i "$primary" -c postgres -- psql -X -q -v ON_ERROR_STOP=1 \
  < containers/postgres/cnpg-harden.sql
```

The operator creates `streaming_replica` and `cnpg_metrics_exporter` in the background after
PostgreSQL starts, so the cluster can report Ready before they exist. If the script stops with
`role "streaming_replica" does not exist`, wait a few seconds and run it again; it is idempotent.

PUBLIC loses `CONNECT` and `TEMPORARY` on `postgres`, `template1` and `app` (the database initdb
creates by default). The operator's `streaming_replica` and `cnpg_metrics_exporter` roles are
granted back what they used. The exporter does not connect to cell databases, so per-database
metrics for them are not collected. The replication grant was derived from the release's source;
no failover test here exercises it.

The script leaves the operator's default `app` database, its owner role `app`, and the Secret
`assay-pg-app` that holds that role's password. No cell uses them, but the role can log in, so
it is a standing login on the cluster. Keep it or retire it on purpose; this package has not
tested retiring it.

### Add a cell

1. Copy `cell-example-cell.yaml` into your overlay and replace the names. The database and role are
   `cell_` plus the cell name, named exactly as `provision-cell.sh` names them. List every
   extension the cell needs under the `Database`'s `extensions:`, `plpgsql` included.
2. Create the cell's Secret (above).
3. Apply, and wait until the `DatabaseRole` and the `Database` report `status.applied: true`.
4. PostgreSQL grants `CONNECT` and `TEMPORARY` to PUBLIC on a new database, and the `Database`
   resource has no field to take them away. Revoke them before the cell stores anything:

   ```sh
   primary=$(kubectl -n assay-pg get clusters.postgresql.cnpg.io assay-pg -o 'jsonpath={.status.currentPrimary}')
   printf 'REVOKE CONNECT, TEMPORARY ON DATABASE cell_example_cell FROM PUBLIC;\n' |
     kubectl -n assay-pg exec -i "$primary" -c postgres -- psql -X -q -v ON_ERROR_STOP=1
   ```

5. Run the drift check, which fails for a cell added without step 4:

   ```sh
   containers/postgres/check-isolation.sh --kubectl assay-pg/assay-pg
   ```

6. Give the cell its endpoint (next section):
   `cellctl set <cell> 'CELL_DB_DSN=host=<name> port=5432 dbname=cell_example_cell user=cell_example_cell sslmode=verify-full sslrootcert=<CA file>' CELL_DB_PASSFILE=<pgpass file>`.

Removing a cell from Git leaves its role and database in place (`retain`): retire them by hand.

### Reaching the server

**TLS.** The operator's default server TLS is used. A client sets `sslmode=verify-full` and
`sslrootcert` to the cluster's CA certificate:

```sh
kubectl -n assay-pg get secret assay-pg-ca -o 'jsonpath={.data.ca\.crt}' | base64 -d > <CA file>
```

That Secret also holds the CA's private key, so reading it is an operator act. The component adds
`hostnossl all all all reject` through `spec.postgresql.pg_hba`: the release places user rules
ahead of its final password rule, so a client that skips TLS is refused. `verify-full` also checks
the host name, so the name in the DSN must be in the server certificate. In-cluster service names
are; for any other name add it to `Cluster` `spec.certificates.serverAltDNSNames`.

**Exposing it** is your choice; the package ships none of these:

- **Port-forward** from the host. Add the name the DSN uses to `serverAltDNSNames` (or resolve a
  name that is already in the certificate to `127.0.0.1`), and use a kubeconfig limited to the
  restore Role below. A port-forward reaches every loopback port of the pod, not only 5432.
- **LoadBalancer** through `managed.services`, always with `loadBalancerSourceRanges`:

  ```yaml
  spec:
    managed:
      services:
        additional:
          - selectorType: rw
            serviceTemplate:
              metadata:
                name: assay-pg-lb
              spec:
                type: LoadBalancer
                loadBalancerSourceRanges:
                  - 192.0.2.0/24
  ```

- **In-cluster**, with the DSN host `assay-pg-rw.assay-pg.svc`. Today `cellctl` refuses
  `CELL_DB_DSN` for container and Kubernetes compatibility cells, so this path needs work that this
  package does not do.

**NetworkPolicy.** Without the network-policy component, any pod in the cluster can reach
`assay-pg-rw`. With it, the cluster's pods admit the `assay-desks` namespace on 5432, the operator
on 8000 and 5432, and each other, and nothing else. A LoadBalancer's clients are not in that list:
add them. It restricts ingress only. The desk base denies egress by default, so a desk that talks
to the database needs an egress allowance that you add. It has an effect only where the cluster's
network plugin enforces policies.

### Isolation boundary on the cluster

It is the [same boundary](#isolation-boundary): **the database layer isolates cell roles from each
other.** One cell's role, used as that role, cannot open another cell's database or act outside its
own. `check-isolation.sh --kubectl` detects drift. The administrator is trusted.

**The credential layer is no stronger here.** Every cell's role Secret sits in one namespace, so
anyone who can read Secrets there can read every cell's password. A host cell's pgpass file for the
cluster is readable by every other host cell on the same OS user.

**The cluster has superuser paths of its own**, whatever `enableSuperuserAccess` says:

- `kubectl exec` into an instance pod as the in-pod `postgres` user is a superuser session over the
  local socket. The `REVOKE` above uses it.
- `pods/attach` reaches the same pod.
- `pods/ephemeralcontainers`: a debug container in the pod reaches the same socket.
- Write access to `Cluster` or `DatabaseRole` objects is equivalent to superuser access, as the
  release's security documentation says.

**Remedies.** On the host side, the ones in [§Isolation boundary](#isolation-boundary), and each of
them must also withhold the cluster kubeconfig that holds the verbs below. On the cluster side,
keep these to the operator alone in namespace `assay-pg`:

- `get`, `list` and `watch` on Secrets;
- `create` on `pods/exec` and `pods/attach`, and `get` on them too: depending on the Kubernetes
  version, a WebSocket exec or attach is authorized as `get`;
- `patch` and `update` on `pods/ephemeralcontainers`;
- creating pods, or any workload that creates them;
- writing CloudNativePG resources.

A cell's identity (an in-cluster ServiceAccount, or the kubeconfig a host cell uses for a
port-forward) holds none of them. Check each with
`kubectl auth can-i <verb> pods --subresource=<name> -n assay-pg --as=<identity>`. The in-pod
socket session is how the operator's own tooling administers an instance, so RBAC is the only
control on it here.

**The restore Role.** The migration's data load port-forwards under a separate identity that holds
only this. Bind it only while you migrate.

```yaml
apiVersion: v1
kind: ServiceAccount
metadata:
  name: assay-pg-restore
  namespace: assay-pg
automountServiceAccountToken: false
---
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: assay-pg-restore
  namespace: assay-pg
rules:
  - apiGroups: [""]
    resources: ["pods"]
    verbs: ["get"]
  - apiGroups: [""]
    resources: ["pods/portforward"]
    verbs: ["create"]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: assay-pg-restore
  namespace: assay-pg
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: assay-pg-restore
subjects:
  - kind: ServiceAccount
    name: assay-pg-restore
    namespace: assay-pg
```

A newer `kubectl` tries a WebSocket port-forward first, which an API server may refuse to a holder
of `create` only; `kubectl` then falls back to the older protocol. That fallback has not been
exercised against a live cluster here.

### Backups and recovery bound

- WAL is archived continuously by the plugin, and `ScheduledBackup` `assay-pg-daily` takes a base
  backup every day at 02:00 (CNPG schedules have six fields, seconds first). Together they allow
  point-in-time recovery within the retention window.
- The recoverable point is the last archived WAL segment. On a quiet database CNPG's
  `archive_timeout`, 5 minutes by default, bounds the loss while archiving is healthy. **No
  zero-loss claim.** If archiving fails, the bound grows until it is fixed: watch the `Cluster`'s
  `ContinuousArchiving` condition.
- `ObjectStore` sets `data.encryption` and `wal.encryption` to `AES256` (server-side encryption).
  A store that does not support it needs them removed, and the backups then sit in the bucket
  unencrypted at the object-store layer unless the bucket encrypts by itself.
- On demand:

  ```yaml
  apiVersion: postgresql.cnpg.io/v1
  kind: Backup
  metadata:
    name: assay-pg-now
    namespace: assay-pg
  spec:
    cluster:
      name: assay-pg
    method: plugin
    pluginConfiguration:
      name: barman-cloud.cloudnative-pg.io
  ```

- Not used: the in-tree `.spec.backup.barmanObjectStore`, which is deprecated and due for removal;
  and `volumeSnapshot` backups, which need a CSI snapshot class this package cannot assume.

### Point-in-time restore

Recovery creates a **new** `Cluster` from the object store. It never rewinds the old one. The rule:
**no cell connects to the recovered cluster until you have run the consumer's reconcile
procedure.**

1. `cellctl down` every cell. In Git, set `login: false` on every cell's `DatabaseRole`.
2. Write the new cluster under a **new name** (here `assay-pg-2`), with every client password
   connection rejected from its first start. A `DatabaseRole`'s and a `Database`'s cluster
   reference cannot be changed, so write new objects naming the new cluster, each role with
   `login: false`.

   ```yaml
   apiVersion: postgresql.cnpg.io/v1
   kind: Cluster
   metadata:
     name: assay-pg-2
     namespace: assay-pg
   spec:
     instances: 3
     imageName: <the same digest-pinned image>
     enableSuperuserAccess: false
     env:
       - name: GODEBUG
         value: multipathtcp=0
     storage:
       size: 10Gi
     postgresql:
       pg_hba:
         - host all all all reject
     bootstrap:
       recovery:
         source: origin
         # recoveryTarget:
         #   targetTime: "2030-01-01 00:00:00+00"
     externalClusters:
       - name: origin
         plugin:
           name: barman-cloud.cloudnative-pg.io
           parameters:
             barmanObjectName: assay-pg-store
             serverName: assay-pg
     plugins:
       - name: barman-cloud.cloudnative-pg.io
         isWALArchiver: true
         parameters:
           barmanObjectName: assay-pg-store
   ```

   The new cluster archives under its own name. Never reuse the old cluster name or `serverName`:
   the release refuses a non-empty archive (`Expected empty archive`).
3. Wait until the objects are applied. Recovery restores role attributes as of the backup, and the
   operator then applies Git's `false`. **Before removing the reject rule**, check that every cell
   role cannot log in, including any role that has no object in Git:

   ```sh
   primary=$(kubectl -n assay-pg get clusters.postgresql.cnpg.io assay-pg-2 -o 'jsonpath={.status.currentPrimary}')
   printf "SELECT rolname, rolcanlogin FROM pg_roles WHERE rolname LIKE 'cell\\\\_%%';\n" |
     kubectl -n assay-pg exec -i "$primary" -c postgres -- psql -X -v ON_ERROR_STOP=1
   ```

4. Replace the reject rule with `hostnossl all all all reject`, and run
   `containers/postgres/check-isolation.sh --kubectl assay-pg/assay-pg-2`.
5. Run the consumer's reconcile procedure (the operator incarnation step of the graph-execution
   stream). The consumer's own paused-on-mismatched-incarnation check is the independent second
   layer.
6. Set `login: true` in Git, point each cell at the new cluster (its host name and CA changed), and
   `cellctl up`. Retiring the old cluster is a separate, manual step.

### Migrate a cell to the cluster

One cell at a time, from the local server above. Never move a live local data directory onto a
network volume and call that a migration.

**Before you start**

- The cluster is healthy and hardened, and its backups are archiving.
- The cell's `DatabaseRole` (with **`login: false`**) and `Database` are applied. The `Database`
  lists every extension of the source database, with the same names. The target database is empty.
- The cell's Secret, its pgpass file for the cluster (0600) and the CA file exist.
- The restore Role is bound, and you have a kubeconfig holding a short-lived token for
  `assay-pg-restore` (`kubectl -n assay-pg create token assay-pg-restore --duration=2h`), mode
  0600.
- Your own kubeconfig, which may `exec` into the primary, is the current one.

```sh
export ASSAY_PG_SECRETS_DIR="$HOME/.config/assay/postgres"
containers/postgres/migrate-cell.sh --cell example-cell --kubectl assay-pg/assay-pg \
  --load-kubeconfig <restore kubeconfig> \
  --target-dsn 'host=<name> port=5432 dbname=cell_example_cell user=cell_example_cell sslmode=verify-full sslrootcert=<CA file>' \
  --target-passfile <pgpass file> --backup-dir "$HOME/.local/share/assay/postgres-backups"
```

| Step | What happens |
|------|--------------|
| 1 | Refuses, before changing anything, unless: the restore kubeconfig and the pgpass file are each mode 0600 or 0400; the server majors are equal and the target minor is at least the source's; the target objects are applied with the role unable to log in; the target database is empty; no `assay_restore` exists; every source extension is declared and available; and the installed extensions and their schemas match. |
| 2 | `cellctl down`, then the source role `NOLOGIN`. Refuses while it can log in or holds a session. |
| 3 | One final `backup.sh` run. Its start time and sha256 are the **declared recovery point**, written to the migration log. |
| 4 | Loads the dump as the one-shot, non-superuser `assay_restore`, from the host through a port-forward made with `--load-kubeconfig`, over TLS `verify-full`. Teardown on every exit path: `NOLOGIN`, end its sessions, `REASSIGN OWNED` and `DROP OWNED`, `DROP ROLE`. Then `REVOKE CONNECT, TEMPORARY ... FROM PUBLIC`. |
| 5 | The sorted data-only text of the dump must equal that of a dump of the target, and the extension lists must match. The comparison includes empty tables, duplicate rows, and the consumer’s schema-migration table. It leaves out only the relations that `assay_restore` owned when the teardown reached step 3, read from the catalog just before that step hands them to the cell role: code in the dump created them during the load after `RESET ROLE` (the drill's probe creates one), so they hold nothing from the dump. The run names each one. Any other extra table still fails the comparison, and a dump table cannot be left out this way because the dump's side still holds it. |
| 6 | `cellctl set` of `CELL_DB_DSN` and `CELL_DB_PASSFILE`. The source role stays `NOLOGIN` and the source database is kept. |
| 7 (you) | Run the consumer's reconcile procedure against the new server. With no consumer schema the log records `nothing to reconcile: no consumer schema`. |
| 8 (you) | Set `login: true` on the `DatabaseRole` in Git, wait until it is applied, then `cellctl desk` or `cellctl up`. |

The script never sets `login: true` and never reopens admission. A restore as `-U postgres` is not
offered, for the reason in [§Restore](#restore): a dump is cell-controlled input.

**If it stops**

- **To abort before step 6:** `containers/postgres/provision-cell.sh --cell example-cell
  --enable-login`, then `cellctl up example-cell`. The source was only read.
- **A failed load** ran in one transaction, so the target is still empty: fix the cause and re-run.
- **A failed validation** leaves data in the target. Delete the `Database` object (the database is
  retained), drop the database through `kubectl exec` into the primary, apply the object again,
  wait until applied, and re-run. The comparison is textual, so a server setting that changes how a
  value prints (for example `TimeZone`) shows as a mismatch.
- **A failed teardown** is named. Resolve it before anything else;
  `check-isolation.sh --kubectl` fails while `assay_restore` exists.
- **A source that cannot be dumped:** the consumer rebuilds from canonical sources with admission
  paused. The script does not attempt that.

For a first cutover of all cells into a **new** cluster, CloudNativePG's `bootstrap.initdb.import`
is an option. It runs only when a cluster is created, needs network reach from the cluster to the
source, and is not what this package's scripts do or check.

### Kind drill

```sh
containers/postgres/kind-drill.sh                 # every check
containers/postgres/kind-drill.sh --mutation M2   # one planted defect; it must exit non-zero
```

The disposable [kind overlay](../containers/k8s/overlays/postgres-kind/object-store-server.yaml)
uses digest-pinned RustFS 1.0.6 as its temporary S3-compatible store, per the
[driver's clarification](https://github.com/medici-finance/assay/issues/7875#issuecomment-7708399098). Its storage is destroyed with the drill.
Keep the production bucket and credentials separate.

The drill creates the kind cluster `assay-pg-drill-<id>` from a node image pinned by digest, with
a kubeconfig of its own in a private work directory. It never reads yours: `KUBECONFIG` is set to
`/dev/null` before the first tool runs. Before any change to the cluster it refuses unless that
kubeconfig's current context is `kind-assay-pg-drill-<id>`, is the only context in it, and serves
its API on `127.0.0.1`. It downloads the cert-manager, CloudNativePG and Barman Cloud Plugin
release manifests at the versions above and refuses any whose sha256 is not the pinned one. It
creates the Secrets with random values from files, applies the `postgres-kind` overlay, starts a
throwaway brief-26 server with one cell holding test rows and the escalation and persistence
probe from [§Drill](#drill), and runs `migrate-cell.sh` with a load kubeconfig for
`assay-pg-restore`. `cellctl` is a stub on the drill's `PATH` that records its arguments: the
drill's cell is not one of your cells.

It then checks, printing `ok` or `FAIL` per line: the migration validated; the data load ran as
`assay_restore`, shown by the server rather than by the script's own output: the probe's table was
created by the load's session user and is now owned by the cell role, where a superuser load
leaves it owned by `postgres`; no role but `postgres`
has `rolsuper`; `assay_restore` is gone and owns nothing; the probe's password does not log in; the
marker table is empty; the teardown ran steps 1–4 in order; `kubectl auth can-i` prints `no` for
`pods/exec`, `pods/attach`, `pods/ephemeralcontainers`, Secret reads and pod creation as both
`assay-pg-restore` and `example-cell`; the source role is `NOLOGIN`; the target role cannot log in
until `login: true` and can after; `check-isolation.sh --kubectl` passes; WAL archiving reports
success; an on-demand backup completes; and a second `Cluster` recovered from it holds the rows
while its cell role cannot log in. On the recovered cluster it checks the cell role twice. Under
the recovery procedure's reject rule, the refusal is `pg_hba.conf rejects connection`, which shows
the rule and says nothing about the role. Then, after the catalog shows `rolcanlogin = f`, it
performs step 4 of [§Point-in-time restore](#point-in-time-restore), replacing the reject rule with
`hostnossl all all all reject`, and only the server's `role ... is not permitted to log in` refusal
passes. Each refusal line prints the server's message. It deletes the kind cluster and the compose project on every
exit path and checks both are gone.

`--mutation` plants one defect: `M1` skips step 2's `--disable-login`, `M2` restores as
`postgres`, `M3` binds the `edit` ClusterRole to `assay-pg-restore`, `M4` removes the teardown's
`REASSIGN OWNED` / `DROP OWNED`. `M1`, `M2` and `M4` change a copy of the scripts in the work
directory, never the files in your checkout. A mutation run must exit non-zero, and its `FAIL`
lines are the result. Without a running Docker daemon, or with a tool missing, the drill exits 3:
could-not-check, never a pass. `containers/postgres/kind-drill.test.sh` checks the refusals
offline, with fakes for docker, kind, kubectl and curl. `containers/postgres/load-residue.test.sh`
runs the probe through `migrate-cell.sh`'s load, teardown and step-5 comparison in one disposable
local PostgreSQL container with no network. Without Docker or a local `postgres:18-alpine` image it
exits 3 (could-not-check); it never pulls an image.
