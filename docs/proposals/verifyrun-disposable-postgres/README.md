# Disposable PostgreSQL for admitted Verify rows: staged design

Status: **staged design, no code.** Issue #8271 asks for a declared
`service:disposable-postgres` lane in admitted `statusgen verifyrun`. Every workable shape
of that lane changes what an admitted row receives, so this page stopped at a design and
asked for human rulings before any of it is built. All of them, D1 to D7 and a D3
clarification, are now recorded (see "Rulings"). Nothing in this change alters admission, the admitted row environment, the
network sandbox, the witness format or any runner.

Source read: `main` at `90ba7ec725d2b1cd0a1e45367dca025b8bfe85fd`. The host-lane facts in
"Where it runs" were re-read at `main` `e1f766e357`.

## The gap

An admitted run strips `ASSAY_TEST_POSTGRES_DSN` from every row (it is in the `ASSAY_*`
family that [`admittedRowEnv`](../../../statusgen/verifieradmission.go) refuses by name).
The container lane runs rows in an empty network namespace whose only live interface is
loopback ([`netns.go`](../../../statusgen/netns.go)), and verifyrun has no way to provide
a database. A row that needs PostgreSQL is therefore recorded could-not-run with the note
"the row reads ASSAY_TEST_POSTGRES_DSN, which an admitted run removes". CI runs the same
tests against a throwaway `services: postgres` container
([`assay-workflow.yml`](../../../.github/workflows/assay-workflow.yml)), so these rows can
be tested but never credited.

Rows held this way include graph-execution/41 rows 1, 2, 4, 5 and 8. Other briefs whose
text names `ASSAY_TEST_POSTGRES_DSN` (graph-execution/19, 26, 36 and 43; forge-neutral/52,
54, 55, 56 and 58; cell-api/11; desk-containers/26) have not been checked row by row here.
Each held row gains the tag through its own acceptance transition after the lane ships
(D7 ruling). One approved row already carries it:
cell-api/11 row 3 declares Env `service:disposable-postgres`, and that brief's Context says
the runner supplies `ASSAY_TEST_POSTGRES_DSN`. That row fixes the tag name used here and needs
no table amendment.

## Recommended shape

Run the server **inside the run's empty network namespace**, from binaries in the pinned
verify-runner image. Do not run it as a separate container. Today only the Kubernetes witness
Job gives a run such a namespace (see "Where it runs").

1. **Declaration.** A row asks for the lane through its `Env` cell:
   `service:disposable-postgres`. The `Env` grammar already accepts that form
   ([`rowclass.go`](../../../statusgen/rowclass.go), issue #6065). A row without the
   tag gets no server and no generated DSN. The grammar's declared-name form,
   `service:<name>:<DEVENV_…>` (desk-containers/35), is not used: its allow-list admits
   only `DEVENV_[A-Z0-9_]+`, and the CI fixture reads `ASSAY_TEST_POSTGRES_DSN` by that name.
   The D1 ruling admits the `ASSAY_TEST_` prefix instead (see "The scrub").
2. **Where it runs.** Only in the Kubernetes witness Job. Its `witness.sh` enters
   `unshare --user --map-root-user --net` once, behind statusgen's `__verifyrun-netns`
   helper, and then runs `verifyrun --sandbox container-netns` inside that namespace.
   The host's own `--sandbox container-netns` run is not a target lane. That mode exists
   because the engine's default seccomp profile denies the user-namespace `unshare`, and a
   custom seccomp profile is deliberately not the route
   ([`verifysandbox.go`](../../../statusgen/verifysandbox.go)). In that mode verifyrun skips the wrapper, runs only `loopbackOnlyPrecheck` once, and runs
   every row directly in the container's single namespace (`runWitnessesSandboxed` in
   [`verifyrun.go`](../../../statusgen/verifyrun.go)). No helper runs there and the nested
   user namespace in step 3 cannot be made, so a tagged row there is could-not-check by the
   fail-closed rule in step 6. This scope is the D3 ruling, which keeps the host lane
   could-not-check for these rows.
   D3 ruling: https://github.com/medici-finance/assay/issues/8271#issuecomment-7387099239
   On the plain host lane, and anywhere the server binaries are missing, a tagged row is also
   could-not-check. Both lanes pass `--sandbox container-netns`, so verifyrun does not tell
   them apart by flag: the refused nested `unshare` is what stops the host lane.
3. **Lifecycle, per row.** Inside the namespace the helper has proved (loopback up, no other
   interface up or addressed, a namespace other than the caller's), and before the row's
   shell starts, verifyrun:
   - makes a fresh 0700 data directory under the row's own scratch;
   - starts `initdb` and `postgres` in a nested user namespace that maps one non-zero uid.
     PostgreSQL refuses to run as uid 0, and inside `--map-root-user` the row is uid 0. The
     nested namespace changes the uid only: the network namespace is shared, so the server
     is in the run's namespace and in no other. The Job enters that namespace once for the
     whole run, so the server runs in the run's shared namespace, not a per-row one. Each
     tagged row gets one server, started before the row and torn down before the next row
     starts, and no other row runs while a service is up (D3 clarification);
   - listens on `127.0.0.1` and on a socket directory inside the row's scratch, at a port
     chosen per row;
   - generates two random passwords, one for the bootstrap superuser and one for a fixture
     role with `LOGIN CREATEDB CREATEROLE NOSUPERUSER` (D5 ruling). Neither password is derived from, or written next to, anything the run inherited;
   - waits for readiness with a bounded deadline, then sets `ASSAY_TEST_POSTGRES_DSN` in
     **that row's** environment only, after the scrub. It replaces any inherited value of
     that name for that row. The value is the fixture role's loopback DSN in URL form,
     `postgresql://<user>:<password>@127.0.0.1:<port>/postgres?sslmode=disable`, the only
     shape the CI fixture accepts
     ([`pgtest.Parse`](../../../workflow/internal/pgtest/fixture.go): literal loopback
     host, user, password, port, database `postgres`, `sslmode=disable`).
4. **Teardown, pass or fail.** When the row's process group ends (exit, timeout or
   signal), verifyrun stops the server (`immediate`), removes the data directory and
   confirms that no server process of the row survives and the directory is gone.
5. **Evidence.** The row's witness note records the lane: the server version, the image
   digest it came from (the run's own `Container-Image` digest, because the binaries are in
   that image) and the teardown result. It also names every `ASSAY_TEST_*` variable the row
   received and that value's origin, `inherited` or `generated`, never the value itself.
   The note lives in the row's existing witness cells, with no bracket change (D4 ruling).
6. **Fail closed.** Each of these makes the row could-not-check, never pass and never the
   row's own fail: no server binaries in the image; a lane requested on the plain host lane;
   a failed `initdb`, start or readiness check; a nested user namespace that cannot be
   made (this is what happens in the host container-netns lane); a teardown that cannot
   confirm the processes and the directory are gone. The verdict of a row whose teardown
   failed is withdrawn even when its command passed.
7. **Scrubbing.** The DSN, both passwords and every `ASSAY_TEST_*` value the row receives,
   inherited or generated, are added to the run's redaction set before the row starts.
   They are replaced in the captured output, the output hash input, the witness note and
   every stderr line verifyrun writes. The server log stays in the row's scratch and is
   removed with it.

### Why not a container or a sidecar

The issue proposes a PostgreSQL container on the run's private network, or a sidecar in the
row's Job. Both widen the boundary:

- **Host container lane.** Starting a container from inside the admitted run needs the
  container engine's socket in the witness container, which is close to root on the host.
  Starting it from the host bracket step instead needs a network path into a container that
  runs with `--network none`.
- **Kubernetes Job.** A sidecar shares the **pod's** network namespace. The rows run in a
  nested, empty namespace under it, so a sidecar is unreachable unless the netns helper
  accepts a second interface (a veth pair) or a socket is mounted across the boundary.
  Either change rewrites the helper's isolation proof. A sidecar also changes the Job
  spec, its pod security posture and its NetworkPolicy review.
- **Lifetime.** A sidecar lives for the pod, not the row. Per-row teardown would need a
  process inside the sidecar that the row's runner controls.

The in-namespace server needs no new interface, no engine socket, no new capability and no
Job or NetworkPolicy change. The nested user namespace uses the same `unshare` facility the
witness Job already depends on. The host container-netns lane lacks that facility (see
"Where it runs"), so this argument holds for the Job only.

## Threat model

**What is untrusted.** The row's command and the delivery it runs. A row may try to read a
credential, reach the network, leave a process behind or forge evidence.

**What the lane adds to a row's reach.**

| Added | Bounded by |
|---|---|
| A PostgreSQL server listening on loopback and on a socket in the row's scratch | The run's shared network namespace in the witness Job, which has no route off the pod. One server per tagged row, torn down before the next row starts, and no row runs concurrently while it is up (see "Residual risks"). The prototype below shows the port refused from the container's namespace while the server is up. |
| A fixture-role DSN in `ASSAY_TEST_POSTGRES_DSN` | Generated per row, valid only on that row's own server, in the redaction set, dead at teardown (D2 ruling). On a tagged row it replaces any inherited value of the name. |
| Inherited `ASSAY_TEST_*` values (D1 ruling) | They now reach every row, tagged or not. Each one is in the redaction set and the witness records its origin as `inherited`. The run's namespace has only loopback, so an inherited DSN naming another host cannot connect from a row. The lane does not create, check or vouch for an inherited value. |
| The server's data directory | It sits in the row's scratch. The row runs as the same underlying uid, so it **can** read the bootstrap password and become superuser of its own server, and a superuser can run programs as the server's uid (`COPY ... TO PROGRAM`). That uid is the row's own, so the row gains nothing it did not already have. `NOSUPERUSER` keeps the tests honest about grants. It is not containment. |

**What the lane does not add.** No route off the host: the namespace proof is unchanged.
No other inherited `ASSAY_*` value: everything outside the `ASSAY_TEST_` prefix stays
stripped, and the injected DSN is generated by the run. No forge access: the run's
read-only forge credential lane is untouched. No shared or long-lived database: every
server is created and destroyed inside one row.

**Residual risks.**

- **A process left behind.** A row can fork a process that outlives it. Teardown checks for
  surviving server processes only, and the row's process group handling is unchanged. A
  stray non-server process is the same risk as today, with one addition below.
- **Cost.** A row can fill the scratch with data. The existing per-row scratch limits apply
  (the Job's bounded temporary storage; the host lane has none).
- **Same-run readers.** Rows run one at a time in the run's one namespace, and no row runs
  concurrently while a service is up. Because the server dies before the next row starts, a later row cannot reach an earlier row's
  database. The reverse is bounded by teardown alone, not by the namespace: a stray process
  left by an earlier row shares loopback and the uid with a later row's server and scratch,
  so it can connect to that server or read its bootstrap password. That is the same reach
  as today's same-uid concession between rows of one run.

## How admission and stripping are preserved

- **Admission is unchanged.** The open, container and close bracket steps, the tree digest,
  the attestation line and the credit rule are untouched. The lane runs only after a row has
  been admitted to run, inside the namespace the helper has already proved.
- **The scrub changes by one prefix, and only that.** `admittedRowEnv` still drops every
  inherited `ASSAY_*` value outside the `ASSAY_TEST_` prefix.
  D1 ruling (https://github.com/medici-finance/assay/issues/8271#issuecomment-7386971660): an admitted run does not scrub any variable whose name starts with `ASSAY_TEST_`, inherited or generated.
  For a tagged row the run also sets the generated `ASSAY_TEST_POSTGRES_DSN` after the
  scrub, the same add-back pattern it uses for its read-only credential path and the
  checked replay input (`ASSAY_COHORT_REPLAY`, ruling A on #7454). Every `ASSAY_TEST_*`
  value is redacted and its origin is recorded (Lifecycle, steps 5 and 7).
- **Could-not-run stays honest.** An untagged row that reads `$ASSAY_TEST_POSTGRES_DSN`
  with no inherited value stays could-not-run, with today's note. With an inherited value
  it runs, and its witness records that value's origin as `inherited`, so it is never read
  as the lane's.

## Rulings

Each of these changes the admitted-run boundary or adds a grant, so none could be taken as a
reversible desk default. All are now ruled on #8271. Each ruling's link is on its own line.

- **D1, ruled.** Carve out the `ASSAY_TEST_` prefix. An admitted run does not scrub any
  variable whose name starts with `ASSAY_TEST_`, inherited or generated. Every other
  `ASSAY_*` stays scrubbed; admission is unchanged. Supersedes the single-name option.
  D1 ruling: https://github.com/medici-finance/assay/issues/8271#issuecomment-7386971660
- **D2, ruled A.** An admitted row may receive a generated per-row database credential: one
  per row, valid only on that row's own server in its namespace, in the redaction set,
  destroyed at teardown.
  D2 ruling: https://github.com/medici-finance/assay/issues/8271#issuecomment-7387005341
- **D3, ruled A.** The server runs in-namespace, in the witness Job lane only. The host lane
  stays could-not-check for these rows. No container, sidecar or engine socket.
  D3 ruling: https://github.com/medici-finance/assay/issues/8271#issuecomment-7387099239
- **D3 clarification, ruled.** In the witness Job the server runs in the run's shared
  network namespace. Each tagged row gets one server, started before the row and torn down
  before the next row starts, and rows never run concurrently while a service is up.
  D3 clarification: https://github.com/medici-finance/assay/issues/8271#issuecomment-7387431495
- **D4, ruled A.** Service evidence (image digest, teardown result and the origin of each
  `ASSAY_TEST_*` value) goes in the row's existing witness cells. No bracket change.
  D4 ruling: https://github.com/medici-finance/assay/issues/8271#issuecomment-7387134448
- **D5, ruled A.** The fixture role is `CREATEDB CREATEROLE NOSUPERUSER`. The CI fixture
  drops owned `assay_role_*` roles, and graph-execution/41 row 8 tests role grants.
  D5 ruling: https://github.com/medici-finance/assay/issues/8271#issuecomment-7387390762
- **D6, ruled A.** Add PostgreSQL server binaries to the verify-runner image from the
  distribution's packages, pinned through the image digest. The risk-summary issue and the
  admission record come before install.
  D6 ruling: https://github.com/medici-finance/assay/issues/8271#issuecomment-7387470002
- **D7, ruled A.** Each held brief gains the `service:disposable-postgres` Env tag through
  its own acceptance transition, after the lane ships.
  D7 ruling: https://github.com/medici-finance/assay/issues/8271#issuecomment-7387492669

## Implementation stages, after the rulings

1. **Image (D6).** File the risk-summary issue and the admission record, then add the
   server binaries to the verify-runner image from the distribution's packages. Extend the
   release probe to start and stop one server in the probe's own namespace.
2. **Lane (D1, D2, D3, D5).** One choke point in statusgen that starts, injects and tears
   down a server for a tagged row under `--sandbox container-netns`. It works only where
   the run is already inside the helper's namespace and the nested `unshare` is allowed,
   which is the witness Job. The Job uses the same statusgen, so it gets the lane with no
   Job change. In the host container-netns lane the nested `unshare` is refused and the
   row is could-not-check (D3 ruling).
3. **Evidence (D4).** Add the lane's note to the row's witness cells and the redaction set.
4. **Briefs (D7).** After the lane ships, each held brief takes the Env tag through its own
   acceptance transition, and its rows are re-run through the existing bracket.

### Tests to write first (fail-first, each with a mutation entry)

| Test | Mutation that must redden it |
|---|---|
| A tagged row receives a generated DSN that connects; an untagged row in the same run receives no generated value. | Inject for every row. |
| An inherited `ASSAY_TEST_*` value passes to tagged and untagged rows, and every other inherited `ASSAY_*` value is still stripped. On a tagged row, `ASSAY_TEST_POSTGRES_DSN` is the generated value, not the inherited one. | Strip an `ASSAY_TEST_*` name; pass another `ASSAY_*` name through; let the inherited DSN win on a tagged row. |
| Every `ASSAY_TEST_*` value the row receives is in the redaction set, and the witness records each one's origin as `inherited` or `generated`. | Leave an inherited value out of the redaction set; record a generated value as inherited. |
| No server binaries, a failed `initdb`, a failed start and a readiness timeout each give could-not-check. | Map any of them to pass, or to run without the lane. |
| The lane on the plain host lane gives could-not-check. | Allow the plain host lane. |
| Under `--sandbox container-netns` with the nested `unshare` refused (the host lane's default seccomp), a tagged row gives could-not-check. | Start the server without the nested namespace, or treat the refusal as pass. |
| Teardown leaves no server process and no data directory, after a passing row, a failing row and a timed-out row. | Skip teardown on failure or timeout. |
| A server process the row leaves running past teardown makes the row could-not-check. | Ignore survivors. |
| The DSN and both passwords are absent from the output, the output hash input, the witness and stderr. | Remove one value from the redaction set. |
| The fixture role is not a superuser. | Grant `SUPERUSER`. |
| While a tagged row's server is up, no other row starts; the next row starts only after teardown has confirmed the server is gone. | Start the next row before teardown completes, or run rows concurrently while a service is up. |
| From the runner's own namespace, the server's port is refused while the row runs. | Listen on a non-loopback address. |
| `netnsWrapperArgv` stays the only place a namespace argv is built, and the server starts only after the helper has approved. | Start the server before the helper. |

## Prototype evidence

A throwaway local container, with no cluster and no network: the image CI already pins
(`postgres:18.6-bookworm`, by digest), run with `--network none` as the image's
unprivileged user, with statusgen from this branch's base (above) cross-built for
linux/arm64 and mounted read-only. Script: [prototype.sh](prototype.sh). Output, captured
from the current script:

```
container: uid=999 outer-net=net:[4026533656]
row: uid=0 net=net:[4026533854] ifaces=lo tunl0
server: uid=999 net=net:[4026533854]
row: fixture role super|createrole=f|t
row: createdb ok over the URL-form DSN
container-ns: server reported up
container-ns: 127.0.0.1:5432 refused
row: server still up after outside probe
row: teardown left-processes=0 dir-exists=no
container: after row, postgres processes=0
```

What it shows: the netns helper accepted the namespace and the row ran as uid 0 in it. The
server ran as a non-zero uid in the **same** network namespace. A fixture role with the
ruled grants, `LOGIN CREATEDB CREATEROLE NOSUPERUSER` (D5), created a database over a DSN in
the URL form the lane would inject. The port was refused from the
container's own namespace while the server was up. Teardown left no process and no
directory. This is the witness Job's shape: the Job's outer `unshare` needs the same user
namespaces.

What it does not show: the run used `--security-opt seccomp=unconfined` and
`apparmor=unconfined`. Under the engine's default seccomp profile, which is the host
container-netns lane's profile, the outer `unshare` fails (`unshare failed: Operation not
permitted`) before any server work, and the nested one would fail the same way. So it says
nothing in favour of the host lane, which lacks user namespaces altogether: that lane is
could-not-check here, as the D3 ruling keeps it. The prototype does not exercise role
creation itself, only that the role holds `CREATEROLE`. It ran on arm64 only. It was not run in the Kubernetes witness Job:
could-not-check, that needs the cluster runner. Readiness deadlines, port choice and the
redaction path are not prototyped, and `pgtest.Parse` itself was not run on the DSN.

Re-run (needs a local container engine):

```
(cd statusgen && GOOS=linux GOARCH=<arch> CGO_ENABLED=0 go build -o <dir>/statusgen .)
docker run --rm --network none --security-opt seccomp=unconfined \
  --security-opt apparmor=unconfined -u postgres \
  -v <dir>:/opt/sg:ro -v "$PWD/docs/proposals/verifyrun-disposable-postgres/prototype.sh:/proto.sh:ro" \
  --entrypoint /bin/bash \
  postgres:18.6-bookworm@sha256:5c4783a8cc3f0074912164f94dfa1be4e043438f0f707cf968d7af9a0d31a2c8 /proto.sh
```

## Out of scope

Any shared or long-lived database for verification. Any change to what makes a run
admitted. The plain host lane. The host container-netns lane (D3 ruling). Other services
(`service:<name>` rows that need something other than PostgreSQL).
