---
brief: assay:assay:desk-containers:26
title: "Local PostgreSQL in Docker for a multi-cell host — pinned image, one database and restricted role per cell, runtime credentials, backup and restore drill, and the `cell.env` keys a cell reads its DSN from"
why: >-
  The non-CI target puts each cell's operational state in PostgreSQL, run first in a local
  Docker container and later on CloudNativePG. Nothing in the tree runs that server today.
  One host runs several cells, so the local profile is one shared server with a separate
  database and a restricted role per cell. This brief ships that server: a pinned image, a
  persistent volume, a health check, an idempotent per-cell provisioning step, credentials
  supplied at runtime and never committed, dump-based backups with a stated recovery point and
  a restore drill, and the two `cell.env` keys that tell a cell where its database is.
wave: 3
depends: []
unblocks: ["desk-containers/27"]
effort: M
gate: human
decision-issue: 2940
design: DR-desk-containers-26
ruling: "https://github.com/medici-finance/assay/issues/2940#issuecomment-6668052413"
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}
gate-why: >-
  This brief designs the custody of new credentials: the database superuser password, a
  generated password per cell, and a launcher change that exports a credential path
  (`PGPASSFILE`) into every role window of a cell. It also designs the restore path, which
  runs over a dump of a database the cell controls. The stream classes credential custody as
  sensitive (`containers/secrets.md`: App-PEM custody is sensitive-data; brief 02 is
  `gate: human`). The human confirms: the superuser secret fails closed and is never
  committed; no cell password reaches an argv, an environment variable or the server log; a
  restore never runs cell-controlled code as the superuser, and its one-shot role cannot
  outlive it; and the isolation boundary is stated at the layer that actually enforces it,
  the database, not the credential files. On a shared OS user, any host cell can reach the
  database superuser (the secret file, or the Docker daemon); the brief states that and
  does not close it.
issues: []
schema: brief-v2
version: 2
authored: 2026-10-14 by the-desk (assay:author-brief, opus-5.5; requested by the driver)
sources:
  - "Driver request 2026-10-13: a local Docker PostgreSQL for one host running several cells — pinned version, compose service, persistent volume, one database and restricted role per cell, runtime credentials, health check, backup and restore, and cellctl wiring so a cell finds its DSN"
  - "docs/proposals/non-ci-architecture/11-target-architecture.md §\"State has explicit homes\" (currently lines 225, 229 and 233) — PostgreSQL as the operational store, local Docker then CloudNativePG, per-cell databases and roles on a shared server with the administrator trusted"
  - "docs/proposals/non-ci-architecture/14-storage-forge-graph.md lines 7, 11, 13, 44, 46 and 56 — one runtime implementation; the local container is single-host and needs volumes, backups and recovery; restricted role per cell; ordinary-failure restore with no zero-loss claim; complete loss starts with admission paused; restore tooling must make the operator procedure unavoidable"
  - "docs/streams/graph-execution/README.md §\"Non-CI R2 routing — PostgreSQL coordination — 2026-10-13\" and docs/streams/graph-execution/brief-19-durable-instance-store.md — the consumer: 19 owns the store, `coordination-store-v1`, migrations and reconstruction; its tests use `ASSAY_TEST_POSTGRES_DSN` on a disposable server; 16 owns the operator incarnation outside PostgreSQL; 26 keeps its own schema in the same cell database"
  - "containers/secrets.md §4.2 (compose `secrets:`), §5 (fail closed, no ambient fallback) and §6 (no secret in any image layer) — the rules this brief follows unchanged"
  - "docs/streams/desk-containers/brief-05-docker-compose.md — plans `containers/compose.yaml` (planned) for the five desks (todo; no compose file is in the tree)"
  - "tools/desk/cmd/cellctl/envkeys.go (the env-key registry and `TestEnvKeyRegistryIsComplete`), launch.go (host launch env, `repairAdmissionValue` precedent), env.go (`scrubbedEnvKeys` and `scrubbedEnvValue`), codex_environment.go (forwarded key list), check.go (per-kind check rows; `DESKD_GITLAB_TOKEN_FILE` 0600 precedent), docs/cellctl.md §`cell.env` and §Parity with the shell oracle"
  - "Docker Hub `postgres` official image, fetched 2026-10-13: tag `18.6-trixie` exists; PostgreSQL 18 images use `PGDATA` set to `/var/lib/postgresql/18/docker` and `VOLUME /var/lib/postgresql`; `/docker-entrypoint-initdb.d` runs only on an empty data directory; `POSTGRES_PASSWORD_FILE` is supported; 19 is beta only"
  - "CloudNativePG v1.30 release notes (v1.30.1, 2026-09-23), fetched 2026-10-13: default operand image `18.6-system-trixie` — this brief pins the same PostgreSQL minor so brief 27's migration is same-version"
  - freshness-checked 2026-10-14 @ bcc02252e (origin/main) — no PostgreSQL compose service, container, script or doc under `containers/` or `docs/`; no DSN key in `tools/desk/cmd/cellctl/envkeys.go`; `containers/compose.yaml` (planned) does not exist
domain: complicated
outcome: none
consumers:
  - "docs/cellctl.md (the `cell.env` table gains `CELL_DB_DSN` and `CELL_DB_PASSFILE`; the scrubbed-cell env table and `check` rows gain the database entries): follow-up desk-containers/26 (this brief; flips to fixed-here when the implementation edits the path)"
  - "containers/README.md (the Layout table gains a `postgres/` row): follow-up desk-containers/26 (this brief; flips to fixed-here when the implementation edits the path)"
  - "docs/docker.md (gains a one-line pointer to the PostgreSQL doc): follow-up desk-containers/26 (this brief; flips to fixed-here when the implementation edits the path)"
files:
    - containers/postgres/compose.yaml
    - containers/postgres/initdb/00-harden.sql
    - containers/postgres/provision-cell.sh
    - containers/postgres/backup.sh
    - containers/postgres/restore.sh
    - containers/postgres/drill.sh
    - containers/postgres/check-isolation.sh
    - docs/postgres.md
    - tools/desk/cmd/cellctl/envkeys.go
    - tools/desk/cmd/cellctl/launch.go
    - tools/desk/cmd/cellctl/desk.go
    - tools/desk/cmd/cellctl/env.go
    - tools/desk/cmd/cellctl/codex_environment.go
    - tools/desk/cmd/cellctl/check.go
    - tools/desk/cmd/cellctl/celldb_test.go
    - docs/cellctl.md
    - containers/README.md
    - docs/docker.md
    - changelog/desk-containers-26-local-postgres.md
checks:
  - id: "1"
    class: host
    run: ASSAY_PG_SECRETS_DIR="$(mktemp -d)" docker compose -f containers/postgres/compose.yaml config -q
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the file parses. No docker → could-not-check.
  - id: "2"
    class: host
    tags: [dereference]
    run: img=$(ASSAY_PG_SECRETS_DIR="$(mktemp -d)" docker compose -f containers/postgres/compose.yaml config --images) && printf '%s\n' "$img" | grep -Eq '^postgres:18\.[0-9]+-trixie@sha256:[0-9a-f]{64}$' && docker buildx imagetools inspect "$img" > /dev/null
    expect:
      - {kind: exit, op: ==, value: "0"}
    needs: [containers]
    text: the image is pinned by digest, and the pinned digest resolves in the registry. Offline → could-not-check.
  - id: "3"
    class: host
    tags: [flow]
    run: bash tools/cellctl/tests/postgres-verify.sh 3
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: compose refuses to resolve without a secrets directory (fail closed)
  - id: "4"
    class: host
    run: ASSAY_PG_SECRETS_DIR="$(mktemp -d)" docker compose -f containers/postgres/compose.yaml config --format json | jq -e '[.services.postgres.ports[].host_ip] | all(. == "127.0.0.1")'
    expect:
      - {kind: stdout, op: contains, value: "true"}
    text: published on loopback only
  - id: "5"
    class: host
    run: bash tools/cellctl/tests/postgres-verify.sh 5
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'no credential-shaped value, no inline superuser password in either the `KEY=value` or the compose map `KEY: value` form (`POSTGRES_PASSWORD_FILE` does not match), and no `PGPASSWORD` use in any committed file'
  - id: "6"
    class: host
    run: shellcheck containers/postgres/*.sh
    expect:
      - {kind: exit, op: ==, value: "0"}
  - id: "7"
    class: model
    tags: [flow, mutation]
    run: containers/postgres/drill.sh
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: |-
      (planned)
      The output shows: two cells provisioned; cell A can create a schema in its own database; cell A's role cannot connect to cell B's database, nor to `postgres` (database-layer isolation; the output never words this as "cells are isolated"); neither role has `CREATEDB`, `CREATEROLE`, `SUPERUSER`, `REPLICATION` or `BYPASSRLS`; a wrong password is refused; after a provisioning run forced to fail at the role statement, `docker compose logs` for the drill project contains neither that cell's password nor its SCRAM verifier (checked with `grep -c -F -f <file holding the value>`, count `0`); the restored data matches; the escalation and persistence probe ran and failed: before the backup, cell A owns a `SECURITY INVOKER` function, called from a `CHECK` constraint on a table with rows, that (each step catching any error and the function returning true) first, as the cell role, grants `SELECT` on one of its tables and `CREATE` on its schema to `assay_restore`; then runs `RESET ROLE`; then tries `ALTER ROLE` on the cell role to `SUPERUSER`, creates a table (owned by `assay_restore` if it succeeds), runs `ALTER ROLE CURRENT_USER PASSWORD` with a value the drill knows, and inserts a marker row into a cell table never granted to `assay_restore`. After the restore: no role other than `postgres` has `rolsuper`; `assay_restore` does not exist in `pg_roles` and owns nothing (`pg_shdepend`); a login as `assay_restore` with the probe's password is refused; the marker table holds no marker; the restore's teardown log shows steps 1–4 in order; the role stays `NOLOGIN` after restore until `--enable-login`; `check-isolation.sh` passes; teardown leaves no `drill` volume (`docker volume ls`). Mutation 1: comment out the `REVOKE CONNECT` line for cell databases and re-run — the drill must fail on the cross-cell connect, and its output must still show that cell A's role, once connected to cell B's database, is refused `SELECT` on cell B's table (the ownership layer holds on its own). Mutation 2: make `restore.sh` load the data over the superuser session instead of `assay_restore` and re-run — the drill must fail on the escalation check. Mutation 3: make `provision-cell.sh` send the plaintext password and drop its two `SET log_…` lines — the drill must fail on the log check. Mutation 4: remove teardown step 3 (`REASSIGN OWNED` / `DROP OWNED`) — `restore.sh` must exit non-zero naming step 4, and the drill must fail on the `assay_restore` check. Mutation 5: grant the membership `WITH INHERIT TRUE` — the drill must fail on the marker check. No docker → could-not-check.
  - id: "8"
    class: host
    run: 'cd tools/desk && go test ./cmd/cellctl/ -run ''^TestCellDB$'' -count=1 -v > "${TMPDIR:-/tmp}/celldb.out" 2>&1 && grep -F -e ''--- PASS: TestCellDB ('' "${TMPDIR:-/tmp}/celldb.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'and one `--- PASS: TestCellDB` line. One top-level test, one subtest per case: set keys compose both variables into host, scrubbed and codex launches; unset keys compose neither; a DSN carrying `password=` or URL userinfo fails `check`; a passfile at mode 0644 fails `check`; a `container` cell with the key set fails `check` naming the gap'
  - id: "9"
    class: host
    tags: [neighbour]
    run: bash tools/cellctl/tests/postgres-verify.sh 9
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the shell-oracle parity holds; no fixture sets the new keys, so no plan line changes
  - id: "10"
    class: host
    run: bash tools/cellctl/tests/postgres-verify.sh 10
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the whole package, including the env-key registry, `set` lever and docs-parity tests
  - id: "11"
    class: host
    run: statusgen --root . --lint
    expect:
      - {kind: exit, op: ==, value: "0"}
  - id: 11a
    class: host
    run: statusgen --root . --consumers --brief desk-containers/26 --delivery bfcfe9a6f0f56673b7590ee2577775a480be0b2d --base 045546c4d0cf02f67e0bb63ea88c2b4f47ea12e8
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: output, op: regex, value: '(?m)^summary: [1-9][0-9]* corroborated, 0 disproved'}
    text: the `consumers:` routing holds against the branch diff
  - id: "12"
    class: model
    tags: [flow]
    run: bash tools/cellctl/tests/postgres-verify.sh 12
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: exit, op: unknown, value: "6"}
      - {kind: stdout, op: regex, value: '(?m)^\[dry-run\] env ASSAY_CELL_DB_DSN=host=127\.0\.0\.1 port=[0-9]+ dbname=cell_example_cell user=cell_example_cell sslmode=disable \(cell database, from CELL_DB_DSN\)$'}
      - {kind: stdout, op: regex, value: '(?m)^\[dry-run\] env PGPASSFILE=/\S+/example-cell\.pgpass \(cell database credential file, from CELL_DB_PASSFILE\)$'}
      - {kind: lines, op: contains, value: cell_example_cell}
    text: |-
      `bash tools/cellctl/tests/postgres-verify.sh 12` — run on a scratch cell named example-cell, after provisioning it on a throwaway compose project named assay-postgres-scratch (never the operator's) and setting both keys with cellctl set; then, from a shell carrying the composed variables, run psql against the DSN with `select current_user`
      the dry-run prints `[dry-run] env` lines for `ASSAY_CELL_DB_DSN` and `PGPASSFILE`, neither containing a password. psql prints `cell_example_cell` without prompting for a password. Record the transcript. No docker or no scratch cell → could-not-check.
    unmatched:
      - That the compose project was a throwaway one, never the operator's.
  - id: F1
    class: model
    target: 'Does check 7 catch the faults that its words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check 7: Mutation 1: comment out the `REVOKE CONNECT` line for cell databases and re-run — the drill must fail on the cross-cell connect, and its output must still show that cell A''s role, once connected to cell B''s database, is refused `SELECT` on cell B''s table (the ownership layer holds on its own). Mutation 2: make `restore.sh` load the data over the superuser session instead of `assay_restore` and re-run — the drill must fail on the escalation check. Mutation 3: make `provision-cell.sh` send the plaintext password and drop its two `SET log_…` lines — the drill must fail on the log check. Mutation 4: remove teardown step 3 (`REASSIGN OWNED` / `DROP OWNED`) — `restore.sh` must exit non-zero naming step 4, and the drill must fail on the `assay_restore` check. Mutation 5: grant the membership `WITH INHERIT TRUE` — the drill must fail on the marker check. Without docker it is could not check. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
---

# Brief 26 — Local PostgreSQL in Docker for a multi-cell host

## Context
files:
- `containers/postgres/compose.yaml` (planned) (new: its own compose project, one `postgres` service, a named volume, a health check, the superuser password from a compose secret)
- `containers/postgres/initdb/00-harden.sql` (planned) (new: runs once, on first init: revokes `CONNECT` and `TEMPORARY` from `PUBLIC` on `postgres` and `template1`)
- `containers/postgres/provision-cell.sh` (planned) (new: idempotent per-cell database and role; `--disable-login` / `--enable-login`; prints the DSN and the `cellctl set` lines)
- `containers/postgres/backup.sh` (planned) (new: `pg_dump -Fc` per cell database plus globals, with a manifest)
- `containers/postgres/restore.sh` (planned) (new: restore one cell from one dump; the cell's role ends `NOLOGIN`)
- `containers/postgres/drill.sh` (planned) (new: the restore drill on a throwaway compose project; the Verify flow row)
- `containers/postgres/check-isolation.sh` (planned) (new: fails if `PUBLIC` holds `CONNECT` on any cell database or if a cell role has a forbidden attribute; brief 27 reuses it)
- `docs/postgres.md` (planned) (new: the operator doc: start, provision a cell, credentials, backup schedule, restore, drill, upgrade limits)
- `tools/desk/cmd/cellctl/envkeys.go` — register `CELL_DB_DSN` and `CELL_DB_PASSFILE` as `envCell` levers
- `tools/desk/cmd/cellctl/launch.go`, `tools/desk/cmd/cellctl/desk.go` — compose the two exported variables into the host launch and print them in the dry-run plan
- `tools/desk/cmd/cellctl/env.go` — add both exported variables to `scrubbedEnvKeys`, each with a `scrubbedEnvValue` case arm
- `tools/desk/cmd/cellctl/codex_environment.go` — add both exported variables to the forwarded key list
- `tools/desk/cmd/cellctl/check.go` — the database check rows
- `tools/desk/cmd/cellctl/celldb_test.go` (planned) (new)
- `docs/cellctl.md`, `containers/README.md`, `docs/docker.md` — see `consumers:`
- `changelog/desk-containers-26-local-postgres.md` (planned)

facts:
- **Who consumes this.** graph-execution/19 owns the cell coordination store: the `coordination-store-v1` contract, its schema, its migrations and its reconstruction. graph-execution/16 owns the operator incarnation, held outside PostgreSQL. graph-execution/26 keeps its process facts in its own schema in the same cell database. This brief owns only the server, the per-cell database and role, credentials, backups, and the cell's pointer to its database. It creates no consumer table and no migration. graph-execution/19's own tests need `ASSAY_TEST_POSTGRES_DSN` on a disposable server where they may create and drop databases. That is a separate test server; per-cell roles here deliberately lack `CREATEDB`. No `depends:`/`unblocks:` edge to graph-execution/19 is declared: 19 does not need this server to land.
- **A separate compose project, not brief 05's file.** Brief 05 plans `containers/compose.yaml` (planned) for the five desks, and it has not landed. The database gets its own project in `containers/postgres/compose.yaml` (planned), with project name `assay-postgres`. Reasons: the database outlives desk restarts, so `docker compose down` on the desks must never stop it. It serves host cells that are not containers. And it must not wait on brief 05. If brief 05 later wants the desks on the same network, it references this project's network as `external:`; it never copies the service. <!-- graph: not-a-gate -->
- **Image.** `postgres:18.6-trixie`, pinned by digest (`postgres:18.6-trixie@sha256:<digest>`). Re-establish the digest at implementation time from the registry, not from this brief. 18.6 is the CloudNativePG 1.30.1 default operand's PostgreSQL version, so brief 27's migration is same-major and same-minor. PostgreSQL 19 is beta only and is not used. Changing the major version of an existing volume in place is not supported by PostgreSQL: the doc says a major upgrade is dump, new volume, restore. The compose file refuses to start with an unpinned tag (Verify row 2).
- **Volume.** A named volume `assay-postgres-data` mounted at `/var/lib/postgresql`. The PostgreSQL 18 image moved its `VOLUME` there from `/var/lib/postgresql/data`, and its `PGDATA` is `/var/lib/postgresql/18/docker`. Mounting the old path leaves the data in an anonymous volume. Never place this volume on a network filesystem (doc 14 line 15).
- **Network exposure.** The port is published on `127.0.0.1` only, as `127.0.0.1:${ASSAY_PG_HOST_PORT:-5432}:5432`. No TLS in the local profile; the listener is loopback-only, and the doc says so. Remote cells use brief 27's cluster, which has TLS.
- **Health check.** `pg_isready -U postgres -d postgres` with a start period, interval and retries. `docker compose up --wait` returns only once the server is healthy.
- **Superuser password.** Arrives at runtime as a compose secret per `containers/secrets.md` §4.2, `secrets: pg_superuser: file: ${ASSAY_PG_SECRETS_DIR:?set ASSAY_PG_SECRETS_DIR}/superuser.password`, read through `POSTGRES_PASSWORD_FILE`, which points at `/run/secrets/pg_superuser`. `${VAR:?}` makes compose refuse to start when the directory is unset; there is no default path inside the repository. The doc suggests `~/.config/assay/postgres/` with directory mode 0700 and file mode 0600. No password, real or example, is committed. No image is built here, so §6's layer rule is met trivially.
- **Per-cell names.** Cell names may contain `-` and `/` (cells are paths under the cells root). The database and role name is `cell_` plus the cell name lowercased, with each `-`, `/` and `.` replaced by `_`. Example: `example-cell` maps to `cell_example_cell`. `provision-cell.sh` refuses a cell name outside `^[A-Za-z0-9][A-Za-z0-9._/-]*$` and a mapped name longer than 63 bytes (PostgreSQL's identifier limit). Two cell names can map to one identifier, for example `a-b` and `a/b`. To catch that, the script stores the original cell name with `COMMENT ON DATABASE`, and it refuses when an existing database's comment names a different cell.
- **Per-cell role.** `LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS`, with `CONNECTION LIMIT` set from a script flag (default 20). The role owns its database, so graph-execution/19 and /26 can create their own schemas in it without any other privilege.
- **Per-cell isolation at the database layer.** `REVOKE CONNECT, TEMPORARY ON DATABASE <db> FROM PUBLIC`, so only the owner (and the trusted administrator) connects. `00-harden.sql` does the same on `postgres` and `template1`. Object ownership is the second layer: a role that did connect to another cell's database still owns nothing there and is granted nothing. This profile isolates cell roles from each other, not from the database administrator; and on a shared OS user a host cell can become that administrator (next fact). The administrator is trusted (doc 11 §"State has explicit homes", currently line 233; doc 14 line 13), and a profile that needs more gets a separate server.
- **The credential layer does NOT isolate host cells from each other, and the brief says so rather than claiming it.** Every consumer of this profile is a host cell (the check rows below refuse `container` cells). Host cells run as the operator's OS user, with that user's file authority, and `docs/cellctl.md` §"External launcher compatibility" states that the launch contract does not establish isolation from another unrestricted host process. Every cell's pgpass file is a 0600 file owned by that same user, and so is the backup directory. Any host cell's process can therefore read another cell's pgpass file and connect as that cell; `REVOKE CONNECT` never comes into play. Mode 0600 guards against other OS users only. Worse, any host cell can act as the database superuser, by either of two paths. First, the superuser password file under `ASSAY_PG_SECRETS_DIR` belongs to the same OS user, and the port is published on loopback, so a cell can read the file and connect as `postgres`. Second, any process that can reach the Docker daemon gets an in-container superuser session through `docker compose exec`, which is the path `provision-cell.sh` itself uses. So on the shared-OS-user profile the boundary does NOT hold against a same-user cell at all: such a cell can become the administrator this profile trusts, and every control in this brief that guards against a cell (the restore role, `NOLOGIN`, `REVOKE CONNECT`) is moot for it. Doc 11 §"State has explicit homes" (currently line 233) asks for separate "secrets access" per cell; this profile does not provide it on a shared OS user. So the isolation this brief claims, tests and documents is the database layer's: one cell's role, used as that role, cannot open another cell's database or act outside its own. `docs/postgres.md` (planned) states the boundary in those words, states both superuser paths, and says that separating cells needs a mechanism this brief does not ship. That mechanism must withhold, from every cell, other cells' credential and backup paths AND the superuser secret directory AND Docker daemon access (no membership in the `docker` group, no reach to the daemon socket, no rootless daemon under the cell's user). Candidates: a separate OS user per cell that meets all three, a harness sandbox that denies all three, or a separate server per cell. A per-cell OS user in the `docker` group, or a sandbox that still allows the secret directory or the socket, does not qualify, and the doc says so. The `cellctl check` rows and the drill never word a passing result as "cells are isolated".
- **Provisioning is idempotent and runs on a live server.** `/docker-entrypoint-initdb.d` runs only when the data directory is empty, so it holds only `00-harden.sql`. Cells are added at any time with `provision-cell.sh --cell <name> --passfile <path>`. The script runs `psql` inside the container through `docker compose exec -T`, with SQL on stdin.
- **The plaintext role password never reaches the server.** PostgreSQL's `CREATE ROLE` documentation warns that an unencrypted password "is transmitted to the server in cleartext, and it might also be logged" in the server log; with the default `log_min_error_statement = error`, a failing statement is logged in full, and the server log is the container log. So `provision-cell.sh` reads the password from the pgpass file, computes a SCRAM-SHA-256 verifier on the client (the `SCRAM-SHA-256$<iterations>:<salt>$<StoredKey>:<ServerKey>` form PostgreSQL stores, which is what psql's `\password` sends), and sends only that verifier on stdin as the `PASSWORD` of `CREATE ROLE` / `ALTER ROLE`. Which client-side tool computes it (for example Python's `hashlib.pbkdf2_hmac`) is re-established at implementation and recorded in the PR body; the script refuses rather than fall back to sending plaintext. Second layer, independent of the first: the provisioning session first runs `SET log_min_error_statement = panic` and `SET log_statement = none`, so even a statement that does fail is not written out. The compose file does not preload `pg_stat_statements`, whose view would otherwise keep the `CREATE ROLE` text, verifier included; the provisioning and restore sessions also run `SET pg_stat_statements.track_utility = off`, so an adopter who adds it later keeps the property, and the doc says why. The password is never on any argv and never in an environment variable.
- **Per-cell credential file.** One file per cell in libpq pgpass format, `host:port:database:user:password`. The operator creates it, or `provision-cell.sh --generate` writes it at mode 0600 with 32 random bytes, base64url-encoded. The script refuses a file whose mode is not 0600 or 0400, and a password outside `[A-Za-z0-9_-]{32,}`; that set has no character pgpass or psql quoting treats specially. The file lives outside the repository, beside the cell's other hand-provisioned credentials, by the same rule as `DESKD_GITLAB_TOKEN_FILE`. Its mode guards against other OS users, not against other cells (see the credential-layer fact above).
- **How a cell finds its database: two `cell.env` keys and no new cellctl verb.** `CELL_DB_DSN` is a libpq connection string with no password, for example `host=127.0.0.1 port=5432 dbname=cell_example_cell user=cell_example_cell sslmode=disable`. `CELL_DB_PASSFILE` is the absolute path of the cell's pgpass file. Both are registered in `envkeys.go` as `envCell` levers, so `cellctl set` accepts them and `TestEnvKeyRegistryIsComplete` covers them. When `CELL_DB_DSN` is set, every role window gets `ASSAY_CELL_DB_DSN=<dsn>` and `PGPASSFILE=<path>`. libpq reads `PGPASSFILE` itself, so the password never appears in an environment variable or on a command line. When the key is unset, both variables are absent: a cell with no database is unchanged. That follows the `repairAdmissionValue` precedent in `launch.go`. The composition goes in four places: host launch (`launch.go`), the dry-run plan (`desk.go`, one `[dry-run] env` line each), the scrubbed allowlist (`env.go` — append both to `scrubbedEnvKeys` and add `scrubbedEnvValue` arms that return "" when unset), and `codex_environment.go`'s forwarded key list. The parity fixtures set neither key, and an empty value is skipped. The shell-oracle parity diff must therefore stay clean with no oracle edit (Verify row 9).
- **`cellctl check` rows**, active only when `CELL_DB_DSN` is set; otherwise one `n/a` line:
  - the DSN has no `password=` keyword and no password in URL userinfo;
  - `CELL_DB_PASSFILE` is set, absolute and readable, and has mode 0600 or 0400. Use the same mode helper and Windows behaviour as the existing 0600 checks;
  - on a `container` kind cell, the check FAILS with a message saying container cells cannot reach the database yet. Container cells (`cell-containers-v1`) refuse any environment or mount beyond their plan and run on a dedicated network, so wiring them needs a schema change. That is out of scope here; the failure names it so it is never silently missing.
- **Backups: per-cell logical dumps.** `backup.sh --out <dir>` writes, for every `cell_%` database, `pg_dump -Fc` to `<dir>/<UTC stamp>/<db>.dump`. It also writes `pg_dumpall --globals-only --no-role-passwords` to `globals.sql`, plus a `manifest` holding each file's sha256, the server version and the dump start time. It runs under `umask 077`, so each stamp directory is 0700 and each file 0600, and it refuses an `--out` path inside the repository working tree. Retention: keep the newest N stamps (default 7, `--keep`). Scheduling is the operator's (cron, launchd or a systemd timer); the doc gives one example each and suggests daily.
- **Stated recovery point.** A restore returns a cell to the start of the dump it restores. The recovery point objective equals the dump interval, 24 hours with the suggested daily schedule. This profile has no point-in-time recovery; WAL archiving is brief 27's job. The doc states this plainly and claims no zero loss (doc 14 line 44). Each cell restores alone, without touching the other cells.
- **Restore leaves the cell unable to connect.** `restore.sh --cell <name> --dump <file>` sets the cell's role `NOLOGIN` before anything else, then refuses if any session for the role is still open (`pg_stat_activity`); the operator stops the cell with `cellctl down <cell>` first. It then renames the current database aside (never drops it), creates a fresh database with the same owner and the same `REVOKE ... FROM PUBLIC`, and restores into it as described next. The role stays `NOLOGIN` afterwards. The cell cannot write until the operator runs `provision-cell.sh --cell <name> --enable-login`. The doc places that step after the consumer's reconcile procedure (graph-execution/16's operator incarnation; doc 14 lines 46 and 56). This is the local layer that makes the procedure unavoidable. The consumer's own check that a mismatched activation record starts paused is the second, independent layer, owned by graph-execution/19.
- **A restore never runs cell-controlled code as the superuser.** A dump of a cell database is cell-controlled input: the cell role owns its database, so it can define a `SECURITY INVOKER` function and a table whose `CHECK` constraint or generated column calls it. The restore's data load then calls that function for every row, as whoever the restoring session is. If that were the superuser, the function could give its own role `SUPERUSER` or read every other cell. `SET ROLE` or `pg_restore --role` from a superuser session is not enough on its own: an invoker function can run `RESET ROLE` and is back to the session's authenticated user. So the session that loads the data authenticates as a non-superuser:
  - `restore.sh` creates a one-shot role `assay_restore`: `LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS NOINHERIT`, `CONNECTION LIMIT 1`, `VALID UNTIL` the restore's deadline (a script flag, default one hour), with a one-shot random password set through the client-computed verifier above. Its only membership is the one cell role being restored, granted `WITH INHERIT FALSE, SET TRUE`: `SET ROLE` (which `pg_restore --role` uses) needs only the membership, and a non-inheriting member gets none of the cell role's rights while it is itself. Because of that, it is granted `CONNECT` on the one fresh database explicitly. It refuses if `assay_restore` already exists, which also stops two restores running at once.
  - The data load runs as `pg_restore --role=<cell role> --no-owner --exit-on-error --single-transaction`, connected as `assay_restore`. Objects end up owned by the cell role. A `RESET ROLE` inside cell code lands on `assay_restore`, which holds only `CONNECT` on that database and no inherited rights.
  - Extensions are the one superuser step. `restore.sh` lists the dump's `EXTENSION` entries (`pg_restore -l`) and takes only each entry's name. For each, it runs a fixed `CREATE EXTENSION <quoted name>` built from that name, as the superuser, in the fresh database before the data load (the extension's scripts ship with the image, not with the dump), and leaves the entries out of the data load's restore list (`-L`). It never replays the dump entry's SQL as the superuser: a tampered archive's entry text is arbitrary SQL. It refuses an extension the image does not provide, one that is neither marked trusted in the image nor on the operator's `--allow-extension` list (a cell owner could only have created trusted ones itself), and one it cannot create before the cell's own objects exist.
  - Teardown is a trap on every exit path, and cell code may have tried to make the role outlive the restore: the data load commits the cell's own `CHECK`-constraint code, which, acting as the cell role, can `GRANT` on its tables to `assay_restore`, and after `RESET ROLE` can create an object `assay_restore` owns or set its password. The trap therefore runs, as the superuser, in this order: (1) `ALTER ROLE assay_restore NOLOGIN`; (2) `pg_terminate_backend` for any session of that role; (3) in the restored database, `REASSIGN OWNED BY assay_restore TO <cell role>` then `DROP OWNED BY assay_restore` (which also revokes its grants, the database `CONNECT` included); (4) `DROP ROLE assay_restore`. Step 1 comes first so that a failure in any later step still leaves no login. Each step that fails exits non-zero naming the step (for example `teardown step 4: DROP ROLE assay_restore failed`), and the restore reports failure even if the data load succeeded. `VALID UNTIL` is the independent second layer: a role that survives a failed teardown cannot log in past the deadline whatever password the cell set. `check-isolation.sh` fails if the role exists outside a running restore.
  - How `assay_restore` reaches the server (the container's local socket, with its one-shot password in a 0600 file inside a `mktemp -d` directory the trap removes) is re-established against the image at implementation and recorded in the PR body. It is never an argv or environment value, and the script refuses rather than fall back to a superuser session.
- **Aside names.** The database a restore renames aside is named `aside_<YYYYMMDDTHHMMSSZ>_<h>`, where `<h>` is the first 8 hex digits of the sha256 of the cell database's name: 31 bytes, under PostgreSQL's 63-byte identifier limit for every cell name, so it is never silently truncated. `COMMENT ON DATABASE` records the cell name and the original database name. It does not match `cell_%`, so `backup.sh` does not dump aside copies and nothing treats one as a cell; the doc says so, and an operator who wants an aside copy kept dumps it by hand. The rename keeps the database's `REVOKE ... FROM PUBLIC`, and `check-isolation.sh` checks `aside_%` databases for a `PUBLIC` `CONNECT` grant as well as `cell_%`. If two restores of one cell fall in the same second, the second rename fails and the restore stops before changing anything.
- **The drill** is `drill.sh`. It brings up a throwaway compose project with a unique project name, a fresh volume and a free host port. It provisions two cells and proves database-layer isolation and attributes, then writes rows, backs up, and restores into a second throwaway server. It compares the dump against a dump of the restored database, with each side's data-only text sorted, and requires them equal. It plants the escalation and persistence probe described in Verify row 7 in one cell before the backup, and after the restore proves no role gained `SUPERUSER`, `assay_restore` is gone, and the probe's password does not log in. It forces one provisioning run to fail at the role statement and proves the container log holds neither that cell's password nor its verifier. It proves the restored role is `NOLOGIN` until `--enable-login`, then tears everything down, including on failure (trap). It never touches the operator's `assay-postgres` project or volume.
- Not a core-system brief, but its credential custody is human-gated (see `gate-why`). At the database layer, the single control between one cell's role and another cell's database is `REVOKE CONNECT ... FROM PUBLIC`; object ownership is the second layer, and `check-isolation.sh` detects drift in the first. Between host cells on one OS user, nothing in this brief separates credentials, and any such cell can reach the superuser through the secret file or the Docker daemon; that boundary is stated, not claimed (the credential-layer fact above), and the remedies that would close it are named, not shipped. Between a restored dump and the superuser, the single control is that the data load's session authenticates as `assay_restore`; the second layer is that `assay_restore` is a non-inheriting member of the one cell role only, so cell code that escapes the `SET ROLE` holds nothing at all. Between cell code and a surviving restore login, the single control is the trap's ordered teardown; `VALID UNTIL` is the second layer.

## Ground rules
- CLI built on the desktools-v2 Cobra/Viper foundation (desktools-v2 cli-contract.md §7): every new command, verb or launcher this brief adds uses that shared foundation (added 2026-10-18).
- NEVER git push / trigger workflows / run mutating commands against any shared server, cluster or checkout. Every flow test uses a throwaway compose project with its own volume and is torn down afterwards; the operator's `assay-postgres` project is never started, stopped or written by a test.
- Stop at `implemented` — you do not set verified/done.
- Public repository: example values only (`example-cell`, `example.com`). No real organisation, host or person names, and no password, real or example, in any committed file.
- Do not edit `containers/secrets.md`. This brief follows its rules unchanged. Adding database credentials to that normative inventory, or changing any rule in it, is a separate decision under brief 02's human gate: record the need in the PR body.
- Do not create consumer tables, schemas or migrations; graph-execution/19 owns them.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. Write `containers/postgres/compose.yaml` (planned) and `initdb/00-harden.sql` per the facts. Re-establish the image digest, the PostgreSQL 18 volume path and the `_FILE` support from the image's published documentation at implementation time, and record what you checked in the PR body.
2. Write `provision-cell.sh`, `backup.sh`, `restore.sh`, `check-isolation.sh` and `drill.sh`: POSIX sh or bash with `set -eu`, `shellcheck`-clean, each with `--help`. Each refuses rather than guesses, and no secret appears on any argv.
3. Wire cellctl: registry entries, the four composition sites, the check rows, and `tools/desk/cmd/cellctl/celldb_test.go` (planned). Update the CLI docs-parity and env-table tests the package already has.
4. Write `docs/postgres.md` (planned): start and stop, provisioning a cell, credentials, `cellctl set <cell> CELL_DB_DSN=…` and `CELL_DB_PASSFILE=…`, the backup schedule and recovery point, restore and re-enable, the drill, major upgrades, and the isolation boundary: the database layer isolates cell roles, the administrator is trusted, host cells on one OS user are not separated at the credential layer, and any such cell can reach the superuser through the secret file or the Docker daemon; name the remedies and what each must withhold (the credential-layer fact). Add the pointer in `docs/docker.md`, the Layout row in `containers/README.md`, the `cell.env` rows and check rows in `docs/cellctl.md`, and the changelog fragment.

## Verify (executable — no prose-only DoD items)

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

### 2026-11-13 post-merge verification at merged main 48e6fddbec36 (non-implementer, gate: human Evidence pass)

Verification-Attestation: medici-finance/assay#6449 run=501229bfb64857feaf3e509d7a33b2edc64b762c934c0838f58a2b256411dcc9 source=48e6fddbec36ccf2e2b9e5da720244c450796021 brief=docs/streams/desk-containers/brief-26-local-docker-postgres.md model=claude-opus-5-5 tier=strong

Verifier notes. A claude-opus-5-5 non-implementer verifier ran every row by hand on the dispatcher's detached checkout of merged main 48e6fddbec36ccf2e2b9e5da720244c450796021. The host was macOS arm64 with a docker client and daemon (server 29.8.2), installed statusgen v1.0.83, go1.27.4 and git 2.56.1, with KUBECONFIG=/dev/null. Admission (deskdispatch --check-verifier) exited 0 before the first row. No row is classed check:ci, so none ran in the container bracket. Each row ran from the checkout root with its output written outside the checkout, and the checkout stayed clean after every row. Network was allowed, which row 2 needs.


Row 7 mutations. Each ran on a fresh copy of containers/postgres from the verified commit, outside the checkout, and each pattern edit was checked to match exactly once:
- Mutation 1 (the cell-database REVOKE CONNECT line commented out): drill exit 1. "FAIL cell A's role CONNECTED to cell B's database". The ownership layer held on its own: "ok connected to cell_example_cell_b, cell A's role is still refused SELECT on cell B's table (ownership layer)". check-isolation.sh also failed. CAUGHT.
- Mutation 2 (restore loads data over the superuser session): drill exit 1, "FAIL role(s) with rolsuper besides postgres: cell_example_cell_a", and the marker check also failed. CAUGHT. To make restore.sh take this path at all, the mutation also had to bypass the session-identity refusal in front of the load. That refusal is a separate layer that blocks this mutation before the escalation check is reached.
- Mutation 3 (provision-cell.sh sends the plaintext password, with both SET log_... lines removed): drill exit 1, "FAIL docker compose logs holds example-cell-c's password or a SCRAM verifier on 1 line(s)". CAUGHT.
- Mutation 4 (teardown step 3 removed): restore.sh exited 1 with "teardown step 4: DROP ROLE assay_restore failed", and the drill printed "FAIL assay_restore left behind (roles, shared dependencies): 1 4". CAUGHT.
- Mutation 5 (membership granted WITH INHERIT TRUE): drill exit 1, "FAIL app.marker holds: 3". CAUGHT.

No mutation run left a drill volume behind. Mutation runs: 2026-11-13T23:23:36Z to 2026-11-13T23:25:28Z.

Row 9 diagnosis. The parity harness runs each side under env -i with a throwaway HOME and its own fixture roster. Ambient host state does not reach it, so the result does not depend on this host. The shell oracle (tools/cellctl/testdata/cellctl-shell-oracle.sh) has no labels code: the word does not appear in it. The labels row and the NOT ENSURED line came in with the forge-label change merged as 0013c419fc95 (PR 6143), which changed only the Go side. So the divergence is a later regression in this brief's parity obligation. It is not in the database keys, and it is not the 44-cell divergence medici-finance/assay#5823 recorded at an earlier source, which PR 5910 repaired.

**Risk-bearing values.** The trigger fires on `risk.sensitive-data: yes`. Enumeration covered containers/postgres (compose.yaml, lib.sh, provision-cell.sh, restore.sh, backup.sh, drill.sh, scram-verifier.py) at 48e6fddbec36. The entries are ranked by credential and data exposure first.

| Rank | Literal | Location |
|---|---|---|
| 1 | image pin postgres:18.6-trixie@sha256:74935e7224... | containers/postgres/compose.yaml:21 |
| 2 | port bind 127.0.0.1:${ASSAY_PG_HOST_PORT:-5432}:5432 | containers/postgres/compose.yaml:36 |
| 3 | POSTGRES_INITDB_ARGS --auth-local=peer --auth-host=scram-sha-256 | containers/postgres/compose.yaml:31 |
| 4 | generated password: 32 bytes of /dev/urandom, base64url | containers/postgres/lib.sh:128 |
| 5 | password floor [A-Za-z0-9_-]{32,} | containers/postgres/scram-verifier.py:77 |
| 6 | SCRAM ITERATIONS = 4096 | containers/postgres/scram-verifier.py:25 |
| 7 | GRANT ... TO assay_restore WITH INHERIT FALSE, SET TRUE | containers/postgres/restore.sh:222 |
| 8 | assay_restore NOINHERIT CONNECTION LIMIT 1 VALID UNTIL | containers/postgres/restore.sh:217 |
| 9 | secret file modes 600 \| 400 | containers/postgres/lib.sh:92 |
| 10 | restore deadline default 60 minutes | containers/postgres/restore.sh:55 |
| 11 | cell role CONNECTION LIMIT default 20 | containers/postgres/provision-cell.sh:48 |
| 12 | backup retention --keep default 7 | containers/postgres/backup.sh:33 |
| 13 | mapped identifier limit 63 bytes | containers/postgres/lib.sh:70 |
| 14 | healthcheck start_period 30s, interval 5s, timeout 5s, retries 10; drill --wait-timeout 180 | containers/postgres/compose.yaml:47-50, containers/postgres/drill.sh:119 |

- RISK-VALUE: DERIVED — image pin = postgres:18.6-trixie@sha256:74935e72241653ca55e0414067e6d8763aceb8a810eb51b452253ec3dcfc4336 @ containers/postgres/compose.yaml:21 — the digest names an OCI multi-arch index that still resolves in the registry (row 2, supp-a), and the image it pins reports PostgreSQL 18.6, the version the brief names. The digest pins bytes, so a later tag move does not change what runs. The bare tag has in fact moved (supp-a), so re-pinning to pick up base-image patches is an operator act the pin makes deliberate.
- RISK-VALUE: DERIVED — port bind = 127.0.0.1:${ASSAY_PG_HOST_PORT:-5432}:5432 @ containers/postgres/compose.yaml:36 — the brief's network-exposure fact requires a loopback-only listener because the local profile has no TLS. The host side is pinned to 127.0.0.1 and only the port is variable, which row 4 confirms on the resolved config.
- RISK-VALUE: DERIVED — --auth-host=scram-sha-256 @ containers/postgres/compose.yaml:31 — SCRAM-SHA-256 is the only challenge-response password method PostgreSQL 18 offers that never sends or stores a replayable secret (md5 is deprecated), and the provisioning path sends SCRAM verifiers only. --auth-local=peer limits in-container socket access to the matching OS user, which is how provision-cell.sh reaches the superuser.
- RISK-VALUE: DERIVED — generated password = 32 random bytes, base64url @ containers/postgres/lib.sh:128 — 256 bits from /dev/urandom, 43 characters in [A-Za-z0-9_-], which is the floor's alphabet and needs no pgpass or psql quoting.
- RISK-VALUE: DERIVED — password floor = [A-Za-z0-9_-]{32,} @ containers/postgres/scram-verifier.py:77 — 32 characters over a 64-symbol alphabet is at least 192 bits if chosen at random. The excluded characters (':', '\', quotes, whitespace) are the ones pgpass and psql treat specially, which matches the brief's credential-file fact.
- RISK-VALUE: DERIVED — ITERATIONS = 4096 @ containers/postgres/scram-verifier.py:25 — this is PostgreSQL's default scram_iterations and RFC 7677's minimum iteration count. The verifier is therefore the same strength the server itself would compute for \password, and the self-test against the RFC 7677 vector at scram-verifier.py:50-54 pins the encoding.
- RISK-VALUE: DERIVED — WITH INHERIT FALSE, SET TRUE @ containers/postgres/restore.sh:222 — the restore role may SET ROLE to the cell role for pg_restore --role but inherits none of its privileges. Mutation 5 (INHERIT TRUE) is caught by the marker check, so the value is load-bearing and discriminated.
- RISK-VALUE: DERIVED — CONNECTION LIMIT 1 @ containers/postgres/restore.sh:217 — the load is one pg_restore --single-transaction session with no --jobs (restore.sh:244), so one connection is exactly what the restore needs and no second session can open alongside it.
- RISK-VALUE: DERIVED — secret file modes 600 | 400 @ containers/postgres/lib.sh:92 — these are the owner-only modes. They guard against other OS users only, which is the limit the brief states in its credential-layer fact.
- RISK-VALUE: NAMED, NOT DERIVED — restore deadline = 60 minutes @ containers/postgres/restore.sh:55 — VALID UNTIL is the second layer behind the exit trap. A right value depends on the largest realistic cell dump's restore time, and no such measurement exists here. It is operator-overridable with --deadline-minutes.
- RISK-VALUE: NAMED, NOT DERIVED — CONNECTION LIMIT default 20 @ containers/postgres/provision-cell.sh:48 — the consumers (graph-execution/19 and /26) have not stated a connection budget, so no bound can be derived. It is overridable with --connection-limit.
- RISK-VALUE: NAMED, NOT DERIVED — backup --keep default 7 @ containers/postgres/backup.sh:33 — no recovery-point or retention objective is stated to derive it from. On the suggested daily schedule it keeps a week.

**Human gate.** This brief is `gate: human` with `risk.sensitive-data: yes`, and a model does not sign it off. Decision issue medici-finance/assay#2940 holds the driver's ruling (https://github.com/medici-finance/assay/issues/2940#issuecomment-6668052413). Status is left where it is.

Attempts: (1) 2026-11-13T23:21:59Z to 2026-11-13T23:33:48Z, rows 1 to 12 (13 rows, with the five row 7 mutations inside the span), credited.

**VERIFY: FAIL** — row 9: the shell-oracle parity no longer holds, with 8 of 200 cells divergent on the labels rows added after delivery (medici-finance/assay#6455). Row 11 is BLOCKED (environment, medici-finance/assay#4823). The other 11 rows pass, including all five row 7 mutations CAUGHT. Status is left for the human gate.
### Independent recheck of rows 9 and 11, 2026-11-23

The verifier reran the two rows held in the 2026-11-14 outcome after the parity repair in #6521 and the Rule 51 witness implementation in #7236. The witness audit credits both rows. It reports no execution witness for the other eleven rows in this run. The earlier outcome records eleven passes. The brief remains implemented and its final acceptance stays with the human custodian.

Verification-Attestation: medici-finance/assay#7512 run=e9381744378164614ad43efdb0a49078eb4b2085f60311d4810b2a911d81ca67 source=52f341a6e0dc25f7cdc915377f3e9ce6728df746 brief=docs/streams/desk-containers/brief-26-local-docker-postgres.md model=gpt-6.2-astra tier=strong
### Remaining row evidence, November 23, 2026

On the same attested source, the witness audit now credits 11 of 13 rows. Row 10 returned 1 in the full cellctl package check. Row 8 separately passed the focused cell database test. Row 7 has historical independent evidence but no execution witness for this run. A comparison with the previous attested source found no changes under the PostgreSQL fixture directory. Review of that history alone supplies no new row 7 credit.

The first scratch database check returned 6 because its digest-pinned PostgreSQL image was missing from the local cache. The verifier populated the local cache from the pinned image and reran the original command. The second witness credits row 12.

Verification-Attestation: medici-finance/assay#7512 run=e9381744378164614ad43efdb0a49078eb4b2085f60311d4810b2a911d81ca67 source=52f341a6e0dc25f7cdc915377f3e9ce6728df746 brief=docs/streams/desk-containers/brief-26-local-docker-postgres.md model=gpt-6.2-astra tier=strong

Verification-Attestation: medici-finance/assay#7512 run=e9381744378164614ad43efdb0a49078eb4b2085f60311d4810b2a911d81ca67 source=52f341a6e0dc25f7cdc915377f3e9ce6728df746 brief=docs/streams/desk-containers/brief-26-local-docker-postgres.md model=gpt-6.2-astra tier=strong
### Independent verification disposition, November 23, 2026

**VERIFY: FAIL** — the witness audit credits 11 of 13 current rows. Row 10’s full package check exited 1. The diagnostic repeat reported two failing tests, then reached the package’s existing ten-minute limit. The failing tests, command and output are recorded in medici-finance/assay#7525 for the worker.

Row 7 has no current execution witness. Its prior independent controls are recorded under medici-finance/assay#6449. Verify-desk owns the remaining row coverage and independent recheck after the package repair. Final sensitive-data acceptance stays with the human custodian.

Verification-Attestation: medici-finance/assay#7834 run=d7d9a9da42dc1a8820ab71a7b5a62287503ec9930c23bc0a0905f5ab8b88af76 source=21a57c5cc23c160dcd9b7f9e6f4e8255e2b02dca brief=docs/streams/desk-containers/brief-26-local-docker-postgres.md model=claude-opus-5-5 tier=strong

### Full re-verification at 21a57c5cc23c, November 27, 2026

The table above is one statusgen v1.0.94 verifyrun of all 13 rows on merged main 21a57c5cc23c, with fail-first against the delivering merge bfcfe9a6f0f5 (base 045546c4d0cf) and the Rule 51 lane for row 11. The host is darwin arm64 with Docker server 29.8.2, go1.27.4 and git 2.56.1. The repairs from medici-finance/assay#7656 (merge b62295cc2a07) and medici-finance/assay#6521 (merge 660519a025c3) are both on this head. The verifyrun --check audit reads 12 pass, 1 fail, 0 could-not-run of 13 rows, with 0 author-added.

- Row 9 passes, exit 0. The shell-oracle parity now holds, so the divergence recorded in medici-finance/assay#6455 is gone on this head.
- Row 10 fails, exit 1. The failures recorded in medici-finance/assay#7525 are gone: TestCLINonHelpParity and TestCodexFeatureProbeUsesEffectiveCLI pass, and the whole package finishes in 270 to 299 seconds, inside its ten-minute limit. One other test now fails under the verifyrun row environment. TestRemoveStoppedEndpoint (tools/desk/cmd/cellctl/comms_unix_test.go:17) creates its socket directory with os.MkdirTemp("", "cce"). Under the per-row TMPDIR that verifyrun supplies, the socket path is 138 bytes, which is over the 104-byte unix socket path limit on darwin. The test stops at comms_unix_test.go:27 with "listen unix …/verifyrun-row-1126633106/row-1748087964/tmp/cce1179416929/gw.sock: bind: invalid argument" and the package ends "FAIL github.com/medici-finance/assay/tools/desk/cmd/cellctl 270.651s". The failure reproduced in two more verifyrun --rows 10 --dry-run runs (outputs sha256:ef671289b54e and sha256:b8c67059a9fc). In the second, a scratch wrapper for go, placed first on PATH outside the home, recorded the output. The same command run straight from a shell with a shorter TMPDIR exits 0, with TestCellDB and the whole package passing in 299.132s. Those three runs are diagnostics and earn no acceptance credit.
- Row 11's offline lint exits 1. The Rule 51 forge lane passes at v1.0.94 (forge-rc 0, stamp above), and the audit credits the row. Its base cell is green because the lint is repository-wide, so the row cannot discriminate at the base commit.
- Rows 3, 5, 7, 9, 10 and 12 are unproven at base: their runners (tools/cellctl/tests/postgres-verify.sh, containers/postgres/drill.sh) did not exist at 045546c4d0cf. Rows 1, 2, 4, 6, 8 and 11a are red at base and pass at head.
- Row 7's five mutations, each run as drill.sh on a scratch copy outside the home, are all CAUGHT, with drill exit 1 each time and no drill volume left afterwards:
  1. Dropping the database's CONNECT/TEMPORARY revoke from PUBLIC fails the cross-cell connect check and check-isolation on both servers. The ownership layer still refuses SELECT.
  2. Skipping the assay_restore identity check and restoring as the superuser fails the rolsuper escalation check and the marker check.
  3. Sending the plaintext password with logging left on fails the compose-log secret check.
  4. Removing teardown step 3 makes restore.sh exit 1 at teardown step 4. The assay_restore-left-behind check and the teardown-steps check both fail.
  5. Granting WITH INHERIT TRUE fails the marker and restored-data checks.

  A first harness attempt was discarded unused. GNU sed did not apply mutations 1 to 3, and mutation 4's pattern matched twice.
- Since 48e6fddbec36, nothing under containers/postgres has changed (last change cbfea0e09e). Every literal below was re-read at its line on 21a57c5cc23c, and restore.sh:244 is still one pg_restore --single-transaction with no --jobs.

RISK-VALUE: DERIVED — image pin = postgres:18.6-trixie@sha256:74935e72241653ca55e0414067e6d8763aceb8a810eb51b452253ec3dcfc4336 @ containers/postgres/compose.yaml:21 — row 2 resolves the digest in the registry at this head, and the derivation recorded above is unchanged.
RISK-VALUE: DERIVED — port bind = 127.0.0.1:${ASSAY_PG_HOST_PORT:-5432}:5432 @ containers/postgres/compose.yaml:36 — the listener is loopback-only because the local profile has no TLS. Row 4 confirms it on the resolved configuration.
RISK-VALUE: DERIVED — --auth-host=scram-sha-256 @ containers/postgres/compose.yaml:31 — SCRAM-SHA-256 is the only PostgreSQL 18 password method that is not replayable, and provisioning sends only SCRAM verifiers. Mutation 3 is caught.
RISK-VALUE: DERIVED — generated password = 32 random bytes, base64url @ containers/postgres/lib.sh:128 — 256 bits taken from /dev/urandom, written in the floor's alphabet.
RISK-VALUE: DERIVED — password floor = [A-Za-z0-9_-]{32,} @ containers/postgres/scram-verifier.py:77 — at least 192 bits if chosen at random, and it excludes every character that pgpass and psql treat specially.
RISK-VALUE: DERIVED — ITERATIONS = 4096 @ containers/postgres/scram-verifier.py:25 — PostgreSQL's default scram_iterations and the RFC 7677 minimum.
RISK-VALUE: DERIVED — WITH INHERIT FALSE, SET TRUE @ containers/postgres/restore.sh:222 — the restore role may SET ROLE but inherits nothing. Mutation 5 (INHERIT TRUE) is caught in this run.
RISK-VALUE: DERIVED — CONNECTION LIMIT 1 @ containers/postgres/restore.sh:217 — the load is one single-transaction pg_restore session with no --jobs (restore.sh:244).
RISK-VALUE: DERIVED — secret file modes 600 | 400 @ containers/postgres/lib.sh:92 — owner-only modes, matching the credential-layer limit the brief states.
RISK-VALUE: NAMED, NOT DERIVED — restore deadline = 60 minutes @ containers/postgres/restore.sh:55 — there is no measured restore time for the largest realistic cell dump. Operators can override it with --deadline-minutes.
RISK-VALUE: NAMED, NOT DERIVED — CONNECTION LIMIT default 20 @ containers/postgres/provision-cell.sh:48 — no consumer has stated a connection budget. It can be overridden with --connection-limit.
RISK-VALUE: NAMED, NOT DERIVED — backup --keep default 7 @ containers/postgres/backup.sh:33 — no retention objective is stated. On a daily schedule it keeps a week.

**Human gate.** This brief is gate: human with risk.sensitive-data: yes, and a model does not sign it off. Decision issue medici-finance/assay#2940 holds the driver's ruling (https://github.com/medici-finance/assay/issues/2940#issuecomment-6668052413). Status is left where it is.

Attempts: (1) 2026-11-27T01:10:17Z to 2026-11-27T01:19:54Z, 13 rows, uncredited (credit-unchecked); (2) 2026-11-27T01:26:42Z to 2026-11-27T01:32:06Z, row 10 diagnostic from a plain shell, uncredited (credit-unchecked); (3) 2026-11-27T01:32:56Z to 2026-11-27T01:37:51Z, row 10 verifyrun dry-run, uncredited (credit-unchecked); (4) 2026-11-27T01:38:25Z to 2026-11-27T01:43:03Z, row 10 verifyrun dry-run with the go wrapper, uncredited (credit-unchecked).

**VERIFY: FAIL** — row 10: the whole cellctl package fails under the verifyrun row environment because TestRemoveStoppedEndpoint binds a unix socket at a 138-byte path under TMPDIR, over darwin's 104-byte limit. The failures in medici-finance/assay#7525 are repaired. Row 9 passes now that medici-finance/assay#6521 is on main. The other 12 rows pass, including all five row 7 mutations CAUGHT. Status is left for the human gate.

**Correction, November 27, 2026 (review of medici-finance/assay#7839).** Row 10's fix issue is medici-finance/assay#7835, and the outcome record's blocker_ref cites it. The two failures in medici-finance/assay#7525 are repaired by medici-finance/assay#7656. The row 10 failure is triggered by the row environment: TestRemoveStoppedEndpoint is unchanged since medici-finance/assay#2141, row 10 passed on 2026-11-13 at 48e6fddbec36, and the same command exits 0 from a plain shell with a shorter TMPDIR. The delivered code passes outside the row environment. The fix belongs in the test, so the class stays implementation. The table and attestation line above the "Full re-verification at 21a57c5cc23c" heading are that heading's witness block, laid out as verifyrun emitted them, the same layout as the November 23 block.

Verification-Attestation: medici-finance/assay#7871 run=9c51b1bf43e9c0ddb28ec3d498662a93b2e4799b27dee2d3aeb8c02ae04d788c source=022a8c8840d22cb195d21502c94077ba4b89829e brief=docs/streams/desk-containers/brief-26-local-docker-postgres.md model=claude-opus-5-5 tier=any

### Row 10 re-run at 022a8c8840d2, November 28, 2026

The table and attestation line directly above this heading are its witness block: one statusgen v1.0.95 verifyrun --rows 10 under the standard witness header on merged main 022a8c8840d22cb195d21502c94077ba4b89829e. Only row 10 ran; verifyrun printed "row <id>: not selected" for the other 12 rows and ran none of them. The host is darwin arm64, with KUBECONFIG=/dev/null and the declared verifier Git environment. deskdispatch --check-verifier exited 0 before the row (medici-finance/assay#7871).

- Row 10 passes, exit 0 (output sha256:9505c8408e70). TestCellDB and the whole cellctl package pass under the verifyrun row environment. The row ran 2026-11-28T14:50:31Z to 14:55:49Z.
- The darwin socket-path failure recorded on November 27 (medici-finance/assay#7835) is repaired on this head by medici-finance/assay#7855 (merge 73d86a4606, commit 764febfb03). TestRemoveStoppedEndpoint now takes its socket directory from the shared short-path test helper instead of os.MkdirTemp under TMPDIR.
- Between 21a57c5cc23c and this head, nothing under containers/postgres or tools/cellctl changed, and nothing in docs/cellctl.md. Under tools/desk/cmd/cellctl only three test files changed: comms_unix_test.go, comms_hello_unix_test.go and kube_compat_custody_target_test.go. Row 10 covers all three. The other 12 rows keep their November 27 witnesses, and the risk-value enumeration above still stands.
- statusgen verifyrun --check on this Evidence reports 13 pass, 0 fail, 0 could-not-run of 13 rows, with 0 author-added.

**Human gate.** This brief is gate: human with risk.sensitive-data: yes, and a model does not sign it off. Decision issue medici-finance/assay#2940 holds the driver's ruling (https://github.com/medici-finance/assay/issues/2940#issuecomment-6668052413). Status is left where it is.

Attempts: (1) 2026-11-28T14:50:31Z to 2026-11-28T14:55:49Z, row 10, uncredited (credit-unchecked).

**VERIFY: PASS** — row 10 passes at 022a8c8840d2 now that medici-finance/assay#7855 is merged. The witness audit credits 13 of 13 rows. Status is left for the human gate.


## Review
Gate: human, `sensitive-data: yes`: the brief designs credential custody (see `gate-why`). The other three risk answers are no. No credential is committed: the superuser password and each cell's password live in operator-created files outside the repository. The brief follows `containers/secrets.md` unchanged and leaves it unedited. Every test server is throwaway. A restore renames the previous database aside rather than dropping it, so nothing done here is irreversible. The reviewer checks:
- rows 3, 5 and 7, including all five of row 7's mutations;
- that `restore.sh` loads data only over the `assay_restore` session, with no path that falls back to the superuser; that its teardown runs `NOLOGIN` first and fails loudly on every step; that it creates extensions from their names only; and that `provision-cell.sh` sends only a SCRAM verifier, never the plaintext;
- that `docs/postgres.md` (planned) states the isolation boundary at the database layer, says host cells on one OS user can read each other's credential files and reach the superuser through the secret file or the Docker daemon, and that each named remedy must withhold all three;
- that no script puts a password on an argv: grep the scripts for `PGPASSWORD`, `password=` and `-W` — every hit must be explained;
- that `restore.sh` never runs `DROP DATABASE` on the live name;
- that `containers/secrets.md` is not in the diff. If the PR edits it, that is a finding to escalate under brief 02's gate.
