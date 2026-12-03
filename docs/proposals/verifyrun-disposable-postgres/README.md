# Disposable PostgreSQL for admitted Verify rows: staged design

Status: **staged design, no code.** Issue #8271 asks for a declared
`service:disposable-postgres` lane in admitted `statusgen verifyrun`. Every workable shape
of that lane changes what an admitted row receives, so this page stops at a design and lists
the decisions a human must record before any of it is built. Nothing in this change alters
admission, the admitted row environment, the network sandbox, the witness format or any
runner.

Source read: `main` at `90ba7ec725d2b1cd0a1e45367dca025b8bfe85fd`.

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
Which of their rows would take the tag is part of D7.

## Recommended shape

Run the server **inside the row's own network namespace**, from binaries in the pinned
verify-runner image. Do not run it as a separate container.

1. **Declaration.** A row asks for the lane through its `Env` cell:
   `service:disposable-postgres`. The `Env` grammar already accepts that form
   ([`rowclass.go`](../../../statusgen/rowclass.go), issue #6065). A row without the
   tag gets no server and no DSN. The ambient `ASSAY_TEST_POSTGRES_DSN` is still stripped
   from every row, tagged or not.
2. **Where it runs.** Only in the two image-pinned lanes: the host's `--sandbox
   container-netns` run and the Kubernetes witness Job. Both already run every row inside
   `unshare --user --map-root-user --net` behind statusgen's loopback helper. On the plain
   host lane, and anywhere the server binaries are missing, a tagged row is could-not-check.
3. **Lifecycle, per row.** After the netns helper has proved the namespace (loopback up, no
   other interface up or addressed, a namespace other than the caller's), and before the
   row's shell starts, verifyrun:
   - makes a fresh 0700 data directory under the row's own scratch;
   - starts `initdb` and `postgres` in a nested user namespace that maps one non-zero uid.
     PostgreSQL refuses to run as uid 0, and inside `--map-root-user` the row is uid 0. The
     nested namespace changes the uid only: the network namespace is shared, so the server
     is in the row's namespace and in no other;
   - listens on `127.0.0.1` and on a socket directory inside the row's scratch, at a port
     chosen per row;
   - generates two random passwords, one for the bootstrap superuser and one for a fixture
     role with `LOGIN CREATEDB NOSUPERUSER` (whether it also gets `CREATEROLE` is decision
     D5). Neither password is derived from, or written next to, anything the run inherited;
   - waits for readiness with a bounded deadline, then sets `ASSAY_TEST_POSTGRES_DSN` in
     **that row's** environment only, after the scrub. The value is the fixture role's
     loopback DSN, in the only shape the CI fixture accepts
     ([`pgtest.Parse`](../../../workflow/internal/pgtest/fixture.go): literal loopback
     host, user, password, port, database `postgres`, `sslmode=disable`).
4. **Teardown, pass or fail.** When the row's process group ends (exit, timeout or
   signal), verifyrun stops the server (`immediate`), removes the data directory and
   confirms that no server process of the row survives and the directory is gone.
5. **Evidence.** The row's witness note records the lane: the server version, the image
   digest it came from (the run's own `Container-Image` digest, because the binaries are in
   that image) and the teardown result. Whether that note can live in the row's existing
   cells or needs a new span line is decision D4.
6. **Fail closed.** Each of these makes the row could-not-check, never pass and never the
   row's own fail: no server binaries in the image; a lane requested on the plain host lane;
   a failed `initdb`, start or readiness check; a nested user namespace that cannot be
   made; a teardown that cannot confirm the processes and the directory are gone. The
   verdict of a row whose teardown failed is withdrawn even when its command passed.
7. **Scrubbing.** The DSN and both passwords are added to the run's redaction set before
   the row starts. They are replaced in the captured output, the output hash input, the
   witness note and every stderr line verifyrun writes. The server log stays in the row's
   scratch and is removed with it.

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
lane already depends on.

## Threat model

**What is untrusted.** The row's command and the delivery it runs. A row may try to read a
credential, reach the network, leave a process behind or forge evidence.

**What the lane adds to a row's reach.**

| Added | Bounded by |
|---|---|
| A PostgreSQL server listening on loopback and on a socket in the row's scratch | The row's own network namespace. The prototype below shows the port refused from the container's namespace while the server is up. |
| A fixture-role DSN in `ASSAY_TEST_POSTGRES_DSN` | Generated per row, valid only on that server, dead at teardown. It is never read from the invoking environment. |
| The server's data directory | It sits in the row's scratch. The row runs as the same underlying uid, so it **can** read the bootstrap password and become superuser of its own server, and a superuser can run programs as the server's uid (`COPY ... TO PROGRAM`). That uid is the row's own, so the row gains nothing it did not already have. `NOSUPERUSER` keeps the tests honest about grants. It is not containment. |

**What the lane does not add.** No route off the host: the namespace proof is unchanged.
No inherited credential: the ambient DSN and every other `ASSAY_*` value stay stripped,
and the injected DSN is generated by the run. No forge access: the run's read-only forge
credential lane is untouched. No shared or long-lived database: every server is created
and destroyed inside one row.

**Residual risks.**

- **A process left behind.** A row can fork a process that outlives it. Teardown checks for
  surviving server processes only, and the row's process group handling is unchanged. A
  stray non-server process is the same risk as today.
- **Cost.** A row can fill the scratch with data. The existing per-row scratch limits apply
  (the Job's bounded temporary storage; the host lane has none).
- **Same-run readers.** Rows run one at a time. Because the server dies before the next row
  starts, a later row cannot reach an earlier row's database.

## How admission and stripping are preserved

- **Admission is unchanged.** The open, container and close bracket steps, the tree digest,
  the attestation line and the credit rule are untouched. The lane runs only after a row has
  been admitted to run, inside the namespace the helper has already proved.
- **The scrub is unchanged.** `admittedRowEnv` still drops every inherited `ASSAY_*` value,
  `ASSAY_TEST_POSTGRES_DSN` among them. The run adds one value back after the scrub, for a
  tagged row only, the same pattern it already uses for its read-only credential path and
  the checked replay input (`ASSAY_COHORT_REPLAY`, ruling A on #7454). That add-back is a
  change to what an admitted row receives, which is why D1 below is a human decision.
- **Could-not-run stays honest.** An untagged row that reads `$ASSAY_TEST_POSTGRES_DSN`
  stays could-not-run, with today's note.

## Decisions a human must record first

Each of these is a change to the admitted-run boundary or a new grant. None can be taken as
a reversible desk default.

| # | Decision | Recommended |
|---|---|---|
| D1 | Allow the run to add `ASSAY_TEST_POSTGRES_DSN` back, after the scrub, to a row tagged `service:disposable-postgres`, with a value the run generated. This is a carve-out of the `ASSAY_*` refusal, like the replay input's. | Yes, that one name, tagged rows only, generated value only. |
| D2 | Allow a generated, per-row database credential in an admitted row. Today the only credential an admitted row can receive is the path to the verifier's read-only forge credential. | Yes, bounded as in the threat model: per row, valid only in the row's namespace, destroyed at teardown. |
| D3 | Which topology: an in-namespace server (recommended), or the issue's container or sidecar, which needs the netns isolation proof relaxed or an engine socket granted. | In-namespace. |
| D4 | Where the evidence goes: inside the row's existing witness cells (no bracket format change), or new span lines (`Service-Image:`, `Service-Teardown:`), which changes the bracket's `span-lines` contract and the landing checks. | Row cells. No bracket change. |
| D5 | The fixture role's grants: `CREATEDB` only, as the issue says, or `CREATEDB CREATEROLE`. The CI fixture drops owned `assay_role_*` roles, and graph-execution/41 row 8 tests role grants, so `CREATEDB` alone may not run those rows. | `CREATEDB CREATEROLE NOSUPERUSER`, if the rows need it. |
| D6 | Add PostgreSQL server binaries to the verify-runner image. This is a new image dependency, so it needs a risk-summary issue and an admission record before install. | Yes, from the distribution's packages, pinned through the image digest like the other row tools. |
| D7 | Amend the held briefs' Verify tables to add the `Env` tag. These are approved tables, so each change is an acceptance transition. | Per brief, through the existing transition route. |

## Implementation stages, after the rulings

1. **Image (D6).** Add the server binaries to the verify-runner image. Extend the release
   probe to start and stop one server in the probe's own namespace.
2. **Lane (D1, D2, D3, D5).** One choke point in statusgen that starts, injects and tears
   down a server for a tagged row in the container-netns lane. The witness Job uses the
   same statusgen, so it gets the lane with no Job change.
3. **Evidence (D4).** Add the lane's note to the row's witness cells and the redaction set.
4. **Briefs (D7).** Amend the held rows and re-run them through the existing bracket.

### Tests to write first (fail-first, each with a mutation entry)

| Test | Mutation that must redden it |
|---|---|
| A tagged row receives a DSN that connects; an untagged row in the same run receives none. | Inject for every row. |
| An inherited `ASSAY_TEST_POSTGRES_DSN` is stripped from tagged and untagged rows alike, and the tagged row's value differs from it. | Pass the inherited value through. |
| No server binaries, a failed `initdb`, a failed start and a readiness timeout each give could-not-check. | Map any of them to pass, or to run without the lane. |
| The lane on the plain host lane gives could-not-check. | Allow the plain host lane. |
| Teardown leaves no server process and no data directory, after a passing row, a failing row and a timed-out row. | Skip teardown on failure or timeout. |
| A server process the row leaves running past teardown makes the row could-not-check. | Ignore survivors. |
| The DSN and both passwords are absent from the output, the output hash input, the witness and stderr. | Remove one value from the redaction set. |
| The fixture role is not a superuser. | Grant `SUPERUSER`. |
| From the runner's own namespace, the server's port is refused while the row runs. | Listen on a non-loopback address. |
| `netnsWrapperArgv` stays the only place a namespace argv is built, and the server starts only after the helper has approved. | Start the server before the helper. |

## Prototype evidence

A throwaway local container, with no cluster and no network: the image CI already pins
(`postgres:18.6-bookworm`, by digest), run with `--network none` as the image's
unprivileged user, with statusgen from `main` (above) cross-built for linux/arm64 and
mounted read-only. Script: [prototype.sh](prototype.sh). Output:

```
container: uid=999 outer-net=net:[4026533355]
row: uid=0 net=net:[4026533344] ifaces=lo tunl0
server: uid=999 net=net:[4026533344]
row: fixture role super=f
row: createdb ok
container-ns: server reported up
container-ns: 127.0.0.1:5432 refused
row: server still up after outside probe
row: teardown left-processes=0 dir-exists=no
container: after row, postgres processes=0
```

What it shows: the netns helper accepted the namespace and the row ran as uid 0 in it. The
server ran as a non-zero uid in the **same** network namespace. A non-superuser fixture role
could create a database over a literal loopback DSN. The port was refused from the
container's own namespace while the server was up. Teardown left no process and no
directory.

What it does not show: the run used `--security-opt seccomp=unconfined`. Under the engine's
default seccomp profile, the lane's existing outer `unshare` already fails (`unshare
failed: Operation not permitted`) before any server work, so the nested namespace needs no
permission the current lane lacks. It ran on arm64 only. It was not run in the Kubernetes
witness Job: could-not-check, that needs the cluster runner. Readiness deadlines, port
choice and the redaction path are not prototyped.

Re-run (needs a local container engine):

```
GOOS=linux GOARCH=<arch> CGO_ENABLED=0 go build -o <dir>/statusgen ./statusgen
docker run --rm --network none --security-opt seccomp=unconfined \
  --security-opt apparmor=unconfined -u postgres \
  -v <dir>:/opt/sg:ro -v "$PWD/docs/proposals/verifyrun-disposable-postgres/prototype.sh:/proto.sh:ro" \
  --entrypoint /bin/bash \
  postgres:18.6-bookworm@sha256:5c4783a8cc3f0074912164f94dfa1be4e043438f0f707cf968d7af9a0d31a2c8 /proto.sh
```

## Out of scope

Any shared or long-lived database for verification. Any change to what makes a run
admitted. The plain host lane. Other services (`service:<name>` rows that need something
other than PostgreSQL).
