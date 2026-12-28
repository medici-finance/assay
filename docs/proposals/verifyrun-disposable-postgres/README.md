# Disposable PostgreSQL for admitted Verify rows: staged design

Status: **staged design, no code.** Issue #8271 asks for a declared
`service:disposable-postgres` lane in admitted `statusgen verifyrun`. Every workable shape
of that lane changes what an admitted row receives, so this page stopped at a design and
asked for human rulings before any of it is built. All of them, D1 to D7, a D3
clarification and the D1 amendment, are now recorded (see "Rulings"). Nothing in this change
alters admission, the admitted row environment, the network sandbox, the witness format or
any runner.

Source read: `main` at `90ba7ec725d2b1cd0a1e45367dca025b8bfe85fd`. The host-lane facts in
"Where it runs" were re-read at `main` `e1f766e357`. The D1-amendment design (the scrub,
could-not-run and the existing tests) and the Job-only signal were read at `main`
`426bd6caa0`.

## The gap

An admitted run strips `ASSAY_TEST_POSTGRES_DSN` from every row (it is in the `ASSAY_*`
family that [`admittedRowEnv`](https://github.com/medici-finance/assay/blob/2b0642c0f5b43a6ae76cf8235bf04c266bedcfa5/statusgen/verifieradmission.go) refuses by name).
The container lane runs rows in an empty network namespace whose only live interface is
loopback ([`netns.go`](https://github.com/medici-finance/assay/blob/2b0642c0f5b43a6ae76cf8235bf04c266bedcfa5/statusgen/netns.go)), and verifyrun has no way to provide
a database. A row that needs PostgreSQL is therefore recorded could-not-run with the note
"the row reads ASSAY_TEST_POSTGRES_DSN, which an admitted run removes". CI runs the same
tests against a throwaway `services: postgres` container
([`assay-workflow.yml`](../../../.github/workflows/assay-workflow.yml)), so these rows can
be tested but never credited.

Rows held this way include graph-execution/41 rows 1, 2, 4, 5 and 8. Other briefs whose
text names `ASSAY_TEST_POSTGRES_DSN` (graph-execution/19, 26, 36 and 43; forge-neutral/52,
54, 55, 56 and 58; cell-api/11; desk-containers/26) have not been checked row by row here.
Each held row gains the tag through its own acceptance transition after the lane ships
(D7 ruling). One approved row already carries the bare tag:
cell-api/11 row 3 declares Env `service:disposable-postgres`, and that brief's Context says
the runner supplies `ASSAY_TEST_POSTGRES_DSN`. That row fixes the service name used here. Under
the D1 amendment a bare tag declares no variable names (see "Declaration" below), so that row
too needs its cell to read `service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN` before the
lane gives it anything. It takes that change by the same route as the held briefs: its own
acceptance transition.

## Recommended shape

Run the server **inside the run's empty network namespace**, from binaries in the pinned
verify-runner image. Do not run it as a separate container. Today only the Kubernetes witness
Job gives a run such a namespace (see "Where it runs").

1. **Declaration.** A row asks for the lane, and declares the variable it needs, through
   its `Env` cell:
   `service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN`. This is the grammar's existing
   declared-name form, `service:<name>:<NAME>[,<NAME>…]`
   ([`rowclass.go`](https://github.com/medici-finance/assay/blob/2b0642c0f5b43a6ae76cf8235bf04c266bedcfa5/statusgen/rowclass.go), issue #6065, desk-containers/35):
   `<name>` is the service, and the comma-separated list after the second `:` is every
   variable name the row's tag declares. Under the D1 amendment the `ASSAY_TEST_` names in
   that list are the only ones the scrub leaves for the row, beside its existing allow-list
   (see "How admission and stripping are preserved"):
   - A bare `service:<name>` cell is still well-formed and declares no names. It leaves
     nothing unscrubbed, and for `disposable-postgres` it starts no server, because the lane
     would have no declared name to set.
   - The declarable-name allow-list, today `DEVENV_[A-Z0-9_]+` only, gains
     `ASSAY_TEST_[A-Z0-9_]+`, minus every name that starts with `ASSAY_TEST_DOCKER_`. A
     declared `ASSAY_TEST_DOCKER_*` name, like any other name outside the allow-list, is a
     lint PROBLEM. The run scrubs it whatever the lint says.
   - A `service:disposable-postgres` cell that does not declare `ASSAY_TEST_POSTGRES_DSN`
     is a lint PROBLEM, since the lane would have nothing to inject.
   - Declared names keep their existing meaning on a `DEVENV_` name (the cell's dev-env
     file). An `ASSAY_TEST_` name is not read from that file.

   A row without the tag, or with a tag that does not declare a name, gets no server, no
   generated DSN and no unscrubbed `ASSAY_TEST_*` value.
2. **Where it runs.** Only in the Kubernetes witness Job. Its `witness.sh` enters
   `unshare --user --map-root-user --net` once, behind statusgen's `__verifyrun-netns`
   helper, and then runs `verifyrun --sandbox container-netns` inside that namespace.
   The host's own `--sandbox container-netns` run is not a target lane. That mode exists
   because the engine's default seccomp profile denies the user-namespace `unshare`, and a
   custom seccomp profile is deliberately not the route
   ([`verifysandbox.go`](https://github.com/medici-finance/assay/blob/2b0642c0f5b43a6ae76cf8235bf04c266bedcfa5/statusgen/verifysandbox.go)). In that mode verifyrun skips the wrapper, runs only `loopbackOnlyPrecheck` once, and runs
   every row directly in the container's single namespace (`runWitnessesSandboxed` in
   [`verifyrun.go`](https://github.com/medici-finance/assay/blob/2b0642c0f5b43a6ae76cf8235bf04c266bedcfa5/statusgen/verifyrun.go)). No helper runs there, and that run
   does not carry the Job-only signal below, so a tagged row there is could-not-check by the
   fail-closed rule in step 6, whatever its seccomp profile. This scope is the D3 ruling,
   which keeps the host lane could-not-check for these rows.
   D3 ruling: https://github.com/medici-finance/assay/issues/8271#issuecomment-7387099239
   On the plain host lane, and anywhere the server binaries are missing, a tagged row is also
   could-not-check.

   **The Job-only signal.** Both lanes pass `--sandbox container-netns`, so that flag cannot
   tell them apart. The refused nested `unshare` does not either: it is refused only under
   the engine's default seccomp profile, statusgen never checks the profile, and a host
   container run with `seccomp=unconfined` already appears in this tree
   (`statusgen/testdata/heldscope-4294/brief-02.md`, its execution-witness disclosure). So the
   lane is selected by an explicit flag, never by what the environment allows, as property 1
   in [`verifysandbox.go`](https://github.com/medici-finance/assay/blob/2b0642c0f5b43a6ae76cf8235bf04c266bedcfa5/statusgen/verifysandbox.go) requires of the sandbox mode
   itself. The flag is `--service-lane witness-job`:
   - `witness.sh` passes it on its brief-run `verifyrun` command line, the one it runs inside
     `netns_run`. No other caller passes it.
   - verifyrun refuses it without `--sandbox container-netns` and without an admission
     receipt, and refuses any value other than `witness-job`. A refused flag exits before any
     row runs.
   - Without the flag a tagged row is could-not-check, whatever the seccomp profile allows.
     The nested `unshare` is still made and its refusal is still fail-closed (step 6), but
     it no longer carries the scope.
   - The row's witness Result cell carries `service-lane=witness-job` next to the existing
     `sandbox=<mode>`, so a reader and the witness gate can see which lane ran the server.

   Passing the flag by hand on a host container run is an explicit, witnessed claim, not an
   inference. It is the same trust the run already gives `--sandbox container-netns`.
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
   - waits for readiness with a bounded deadline, then sets `ASSAY_TEST_POSTGRES_DSN`, the
     name the tag declares, in **that row's** environment only, after the scrub. It replaces
     any inherited value of that name for that row. The value is the fixture role's loopback
     DSN in URL form,
     `postgresql://<user>:<password>@127.0.0.1:<port>/postgres?sslmode=disable`, the only
     shape the CI fixture accepts
     ([`pgtest.Parse`](../../../workflow/internal/pgtest/fixture.go): literal loopback
     host, user, password, port, database `postgres`, `sslmode=disable`).
4. **Teardown, pass or fail.** When the row's process group ends (exit, timeout or
   signal), verifyrun stops the server (`immediate`), removes the data directory and
   confirms that no server process of the row survives and the directory is gone.
5. **Evidence.** The row's witness note records the lane: the server version, the image
   digest it came from (the run's own `Container-Image` digest, because the binaries are in
   that image), the `service-lane=witness-job` signal and the teardown result. It also names
   every declared variable the row received and that value's origin, `inherited` or
   `generated`, never the value itself. This origin record is a **new control**: verifyrun
   records no per-variable origin today. The note lives in the row's existing witness
   cells, with no bracket change (D4 ruling).
6. **Fail closed.** Each of these makes the row could-not-check, never pass and never the
   row's own fail: no server binaries in the image; a lane requested on the plain host lane;
   a tagged row in a run without `--service-lane witness-job` (this covers the host
   container-netns lane under any seccomp profile); a failed `initdb`, start or readiness
   check; a nested user namespace that cannot be made; a teardown that cannot confirm the
   processes and the directory are gone; a redaction set or origin record that cannot be
   built for the row (step 7). The verdict of a row whose teardown failed is withdrawn even
   when its command passed.
7. **Redaction, a new control.** verifyrun has no redaction set today: the witness record
   carries only an output hash (`statusgen/verifyrun.go`, the witness type), and nothing in
   verifyrun replaces a value in what it writes. The lane adds one, per row. The DSN, both
   passwords and every declared value the row receives, inherited or generated, go into it
   before the row starts. They are replaced in the captured output, the output hash input,
   the witness note and every stderr line verifyrun writes. The server log stays in the
   row's scratch and is removed with it. Redaction is a literal match, so it protects
   against an accidental echo only. A row that re-encodes a value (base64, split, reversed)
   gets it past redaction, so redaction is never counted as containment.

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
witness Job already depends on. The host container-netns lane lacks that facility under
its stated default seccomp profile and is out of scope in any case (see "Where it runs"),
so this argument holds for the Job only.

## Threat model

**What is untrusted.** The row's command and the delivery it runs. A row may try to read a
credential, reach the network, leave a process behind or forge evidence.

**What the lane adds to a row's reach.**

| Added | Bounded by |
|---|---|
| A PostgreSQL server listening on loopback and on a socket in the row's scratch | The run's shared network namespace in the witness Job, which has no route off the pod. One server per tagged row, torn down before the next row starts, and no row runs concurrently while it is up (see "Residual risks"). The prototype below shows the port refused from the container's namespace while the server is up. |
| A fixture-role DSN in `ASSAY_TEST_POSTGRES_DSN` | Generated per row, set only on a row whose tag declares that name, valid only on that row's own server, dead at teardown (D2 ruling). On a tagged row it replaces any inherited value of the name. Redaction keeps an accidental echo of it out of the record; it does not bound a row that re-encodes it. |
| Inherited values of declared names (D1 amendment) | Only on a row whose own `service:<name>` tag declares the name, and only for that name. Every undeclared `ASSAY_TEST_*` value and every `ASSAY_TEST_DOCKER_*` value is scrubbed on every row, so no engine-endpoint pointer under that prefix (`ASSAY_TEST_DOCKER_HOST`, `ASSAY_TEST_DOCKER_CONTEXT`) reaches a row. Untagged rows receive no `ASSAY_TEST_*` value at all. Per lane: in the witness Job no inherited `ASSAY_TEST_*` value reaches statusgen (`witness.sh` passes none, `CHILD_ENV_NAMES`), so a declared name there carries only what the run generates, and the run's loopback-only namespace bounds the server and its DSN. On a host admitted run (plain host lane, or `--sandbox unshare` where only `check:ci` rows get a namespace), a `disposable-postgres` row is could-not-check and never runs. A row tagged for **another** service there would receive its declared inherited value with **no** network bound: its reach is what the value names. Other services are out of scope here, and that row's tag and name are reviewed with its brief. Each received value is redacted (accidental echo only) and its origin recorded as `inherited`. The lane does not create, check or vouch for an inherited value. |
| The server's data directory | It sits in the row's scratch. The row runs as the same underlying uid, so it **can** read the bootstrap password and become superuser of its own server, and a superuser can run programs as the server's uid (`COPY ... TO PROGRAM`). That uid is the row's own, so the row gains nothing it did not already have. `NOSUPERUSER` keeps the tests honest about grants. It is not containment. |

**What the lane does not add.** No route off the host: the namespace proof is unchanged.
No engine socket: neither the lane nor the D1 amendment passes one, and every
`ASSAY_TEST_DOCKER_*` name stays scrubbed. No other inherited `ASSAY_*` value: every name
outside a row's own declared list stays stripped, and the injected DSN is generated by the
run. The loopback bound and this list hold for tagged rows with declared names in the
witness Job; the host case for another service's tag is stated in the table above. No forge
access: the run's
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
- **The scrub.** The run-wide scrub does not change: `admittedRowEnv` still drops every
  inherited `ASSAY_*` value, `ASSAY_TEST_*` included. What changes is a per-row add-back
  after it, for tagged rows only.
  D1 amendment: https://github.com/medici-finance/assay/issues/8271#issuecomment-7388359987
  - For a row whose `Env` cell declares names, the row's environment is the scrubbed one
    plus the inherited value of each declared name that is set, and nothing else. A name
    that starts with `ASSAY_TEST_DOCKER_` is never added back, declared or not.
  - For a `disposable-postgres` row the run then sets the generated
    `ASSAY_TEST_POSTGRES_DSN`, replacing any inherited value. This is the same add-back
    pattern the run uses for its read-only credential path and the checked replay input
    (`ASSAY_COHORT_REPLAY`, ruling A on #7454).
  - Each added value is redacted and its origin recorded (Lifecycle, steps 5 and 7) before
    the row starts. The two controls ship in the same stage as the add-back, never after it
    (see "Implementation stages").
- **Could-not-run stays honest.** Because `admittedRowEnv` still drops every `ASSAY_TEST_*`
  name, `admittedRowScrubbedRefs` keeps counting them. It counts a name only when
  `admittedRowEnv` drops it and the row's own environment lacks it
  (`statusgen/verifieradmission.go`, the probe and the env check in that function; the call
  passes `plan.rowEnv()`). Two rules keep every case honest:
  - An untagged row, or a tagged row reading a name its tag does not declare, that reads
    `$ASSAY_TEST_POSTGRES_DSN` is could-not-run with today's note (amended below), whatever
    was inherited.
    It never runs with the variable unset, so it never records its own fail.
  - A tagged row passes its per-row environment, add-back included, as that call's `env`.
    A declared name with a value is therefore not counted. A declared name with no value,
    inherited or generated, is counted, and the row is could-not-run with a new note: "the
    row's service tag declares NAME, but this run has no value for it". It does not reach
    the row's own fail either.
  - Today's note says the name is one "which an admitted run removes from every row's
    environment" (`admittedScrubbedNote`). It gains "unless the row's own service tag
    declares it", so it stays true once declared names pass.

## Rulings

Each of these changes the admitted-run boundary or adds a grant, so none could be taken as a
reversible desk default. All are now ruled on #8271. Each ruling's link is on its own line.

- **D1, as amended.** The admitted run leaves unscrubbed only the environment variables a
  row's own `service:<name>` Env tag declares, and only on rows carrying that tag.
  `ASSAY_TEST_DOCKER_*` and any undeclared `ASSAY_TEST_*` value are always scrubbed. This
  supersedes the original D1 prefix carve-out, which no part of this design uses.
  D1 amendment: https://github.com/medici-finance/assay/issues/8271#issuecomment-7388359987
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
2. **Controls, then the add-back, in one stage (D1 amendment, D4).** One PR, in this order
   inside it, and none of it reachable without the rest:
   - the per-row redaction set and the per-variable origin record in the row's witness
     cells (Lifecycle, steps 5 and 7). Both are new; verifyrun has neither today. A row for
     which either cannot be built is could-not-check;
   - the declared-name grammar change (the `ASSAY_TEST_` allow-list entry without
     `ASSAY_TEST_DOCKER_*`) and the could-not-run rules and notes;
   - the per-row add-back of declared names after the scrub. It runs only through the
     redaction and origin path, so the add-back never lands before or without them.
3. **Lane (D2, D3, D5).** One choke point in statusgen that starts, injects and tears down
   a server for a `disposable-postgres` row. It runs only with `--sandbox container-netns`
   and `--service-lane witness-job` together, and only inside the helper's namespace, where
   the nested `unshare` is allowed. The same PR adds `--service-lane witness-job` to the
   brief-run command line in `witness.sh`. Without the flag, the host container-netns lane
   included, a tagged row is could-not-check (D3 ruling).
4. **Briefs (D7).** After the lane ships, each held brief takes the declared Env tag
   through its own acceptance transition, and its rows are re-run through the existing
   bracket.

### Tests to write first (fail-first, each with a mutation entry)

| Test | Mutation that must redden it |
|---|---|
| A tagged row receives a generated DSN that connects; an untagged row in the same run receives no generated value. | Inject for every row. |
| An inherited value of a declared name reaches only the row whose tag declares it. An untagged row, and a tagged row for a name it does not declare, receive no `ASSAY_TEST_*` value; every other inherited `ASSAY_*` value is still stripped. On a `disposable-postgres` row, `ASSAY_TEST_POSTGRES_DSN` is the generated value, not the inherited one. | Add back an undeclared `ASSAY_TEST_*` name; add a declared name back on an untagged row; pass another `ASSAY_*` name through; let the inherited DSN win on a tagged row. |
| An inherited `ASSAY_TEST_DOCKER_HOST` is scrubbed on a row whose tag declares it, and the lint reports the declaration as a PROBLEM. | Drop the `ASSAY_TEST_DOCKER_` exclusion from the add-back, or from the allow-list. |
| A bare `service:disposable-postgres` cell gets no server and no DSN, and a `disposable-postgres` cell that does not declare `ASSAY_TEST_POSTGRES_DSN` is a lint PROBLEM. | Start the lane on a bare tag; accept the undeclared cell. |
| An untagged row reading `$ASSAY_TEST_POSTGRES_DSN` is could-not-run with the scrub note, with and without an inherited value. A tagged row that declares the name but has no value is could-not-run with the new "declares NAME, but this run has no value" note. Neither records the row's own fail. | Stop counting `ASSAY_TEST_*` names in `admittedRowScrubbedRefs`; pass the run-wide env instead of the row's to that call; let a declared, unset name run. |
| Every declared value the row receives is in the redaction set, and the witness records each one's origin as `inherited` or `generated`. A row whose redaction set or origin record cannot be built is could-not-check. | Leave an inherited value out of the redaction set; record a generated value as inherited; add a value back without the redaction and origin path. |
| No server binaries, a failed `initdb`, a failed start and a readiness timeout each give could-not-check. | Map any of them to pass, or to run without the lane. |
| The lane on the plain host lane gives could-not-check. | Allow the plain host lane. |
| Under `--sandbox container-netns` **without** `--service-lane witness-job`, a tagged row gives could-not-check even when the nested `unshare` succeeds (an unconfined-seccomp host container). | Infer the lane from a successful nested `unshare`; start the server without the flag. |
| `--service-lane witness-job` without `--sandbox container-netns`, without an admission receipt, or with another value, exits before any row runs. A row the lane ran carries `service-lane=witness-job` in its witness Result cell. | Accept the flag alone; drop the witness cell. |
| With the flag, a nested `unshare` that is refused gives could-not-check. | Start the server without the nested namespace, or treat the refusal as pass. |
| Teardown leaves no server process and no data directory, after a passing row, a failing row and a timed-out row. | Skip teardown on failure or timeout. |
| A server process the row leaves running past teardown makes the row could-not-check. | Ignore survivors. |
| The DSN and both passwords are absent from the output, the output hash input, the witness and stderr. | Remove one value from the redaction set. |
| The fixture role is not a superuser. | Grant `SUPERUSER`. |
| While a tagged row's server is up, no other row starts; the next row starts only after teardown has confirmed the server is gone. | Start the next row before teardown completes, or run rows concurrently while a service is up. |
| From the runner's own namespace, the server's port is refused while the row runs. | Listen on a non-loopback address. |
| `netnsWrapperArgv` stays the only place a network-namespace argv is built, and the server starts only after the helper has approved. | Start the server before the helper. |

### Existing tests the D1 change touches

Read at `main` `426bd6caa0`. Two existing tests pin `ASSAY_TEST_POSTGRES_DSN` and
`ASSAY_TEST_PERF_DSN` as scrubbed under admission:

- `statusgen/admittedrowcred_test.go:290-305`, `TestAdmittedScrubbedInputCouldNotRun`. The
  rows are at `:291-297` and the inherited inputs at `:302-305`. Its admitted subtests assert
  that a row reading either name is could-not-run with a note naming it.
- `statusgen/admittedrowcred_test.go:451-452`, two cases in `TestAdmittedRowScrubbedRefs`,
  which expect `admittedRowScrubbedRefs` to count either name with no env.

Under the original D1 prefix carve-out both would have been inverted. Under the D1
amendment neither is. Their fixture rows carry no `Env` tag, and an untagged row is still
scrubbed of every `ASSAY_TEST_*` name and still could-not-run. So both tests are **kept
unchanged** as the untagged-row pins, and the implementation PR retires or renames neither.
The note's wording changes ("unless the row's own service tag declares it"). The test checks
only that the note names the variable and keeps its "not permission to run it outside
admission" text, so the change does not break it. What is added beside them, not in their
place: the tagged-row rows in the table above (a declared name passes; a declared, unset
name is could-not-run with the new note; `ASSAY_TEST_DOCKER_HOST` stays scrubbed when
declared). If the implementation finds either test must change after all, that is a
`Retires-test:` departure the PR names against this section.

## Prototype evidence

A throwaway local container, with no cluster and no network: the image CI already pins
(`postgres:18.6-bookworm`, by digest), run with `--network none` as the image's
unprivileged user, with statusgen from this branch's base (above) cross-built for
linux/arm64 and mounted read-only. Script: [prototype.sh](prototype.sh). Output, captured
from the current script:

```
container: uid=999 outer-net=net:[4026534946]
row: uid=0 net=net:[4026535046] ifaces=lo tunl0
server: uid=999 net=net:[4026535046]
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
container-netns lane's stated profile, the outer `unshare` fails (`unshare failed: Operation
not permitted`) before any server work, and the nested one would fail the same way. A host
container run with an unconfined profile would get past that, which is why the scope rests
on the `--service-lane witness-job` flag rather than on the refusal (see "Where it runs").
So the prototype says nothing in favour of the host lane: that lane is could-not-check
here, as the D3 ruling keeps it. The prototype does not exercise role creation itself, only
that the role holds `CREATEROLE`. It ran on arm64 only. It was not run in the Kubernetes
witness Job: could-not-check, that needs the cluster runner. Readiness deadlines, port
choice, the Job-only flag, the declared-name add-back and the redaction path are not
prototyped, and `pgtest.Parse` itself was not run on the DSN.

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
