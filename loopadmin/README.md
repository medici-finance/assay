# loopadmin

The shared runner contract for model-backed agent launches: one checked protocol that standing desks and workflow stages both use, so provider integrations, crash recovery and cost accounting are implemented once. The protocol is specified in [`spec/loop-admin-runner-v1.md`](../spec/loop-admin-runner-v1.md) and its launch request has a machine-readable shape in [`schemas/loop-admin-runner-v1.json`](../schemas/loop-admin-runner-v1.json). The `execution-profile/v1` extension, which pins a qualified harness, model and backend and states what each lifecycle operation preserves, is specified in [`spec/loop-admin-execution-profile-v1.md`](../spec/loop-admin-execution-profile-v1.md) with its shapes in [`schemas/loop-admin-execution-profile-v1.json`](../schemas/loop-admin-execution-profile-v1.json). Prepared-environment receipts, which record what an instance workspace was prepared from and what was observed in it before launch, are specified in [`spec/prepared-environment-v1.md`](../spec/prepared-environment-v1.md) with their shape in [`schemas/prepared-environment-v1.json`](../schemas/prepared-environment-v1.json).

This unit ships the contract, an in-memory fake adapter, an offline conformance kit, the one shared process runner (`process/`) and the execution journal (`journal/`). There is no real provider client and no provider call.

## Layout

| Path | What it is |
|---|---|
| `runner/` | The contract: request and result types, strict decoding, the caller `Client`, the `Adapter` and `Fence` interfaces, usage and capability declarations, credential exclusion. `executionprofile.go` holds the `execution-profile/v1` extension: qualified profiles, requirements, admission before Start and the execution report checked at acceptance. |
| `runner/fake/` | An in-memory adapter with scripted faults: lost launch acknowledgment, definite launch rejection, ignored cancel, a different model than pinned. `Qualify` makes it declare qualified execution profiles and run its own admission; `SubstituteBackend` and `ObserveRestored` script a run on another backend and a partial restoration. |
| `runner/conformance/` | The conformance kit (`RunAll` and one exported case per behaviour), request builders, a reference caller claim check and the fence-bypass fixture; for the execution-profile extension, profile builders, the `ForgedProfiles` client-bypass fixture and the reference `ProfileCaller` check. |
| `testdata/runner/` | Request fixtures: valid standing-desk, valid workflow-stage, a workflow request missing a reference, an unknown field and a future version. |
| `testdata/executionprofile/` | Execution-profile fixtures: a qualified profile, a standing-desk and a workflow-stage requirement, and malformed requirements and profiles (unknown field, null field, bad digest, undefined support value, drifted content). |
| `process/` | The one process runner, moved here from `tools/desk/internal/cellprocess` (graph-execution/26). It runs one harness invocation in its own process group (Unix) or job object (Windows), reaps the whole tree on exit or cancellation, and reports an uncertain cleanup instead of hiding it. A `Runner` exists only through `New(custody)`: every launch is admitted by the injected `Custody` first and its `Admission` is finished with `clean=false` after an uncertain cleanup. A runner with no custodian refuses to launch. `tools/desk/internal/cellrunner` binds the managed Go-cache custodian and is the only `tools/desk` package that imports this one. |
| `procstate/` | Whether processes are still running, with a zombie (exited, never reaped) read as not running. `GroupEmpty` is what the process runner and the cell process-group checks in `tools/desk` ask after a stop; a state it cannot read is reported as running. |
| `journal/` | The execution journal (graph-execution/26, R2 amendment): process facts (invocations keyed by caller namespace, invocation and owner generation; receipts; lifecycle, cancellation, limit, usage and checkpoint events) in the cell's PostgreSQL coordination database, in its own `loopadmin` schema with forward-only embedded migrations under `journal/migrations/` and the `loopadmin.journal_schema` version table. `Intend` commits the launch intent and its receipt in one transaction before a child may start and reconciles by stable request ID; a receipt the journal has lost holds as `unknown` instead of relaunching. Every launch and receipt delivery first compares the current operator incarnation (`spec/operator-incarnation-v1.md`) with the passive activation record: a missing or mismatched record holds the journal paused until the operator path `Activate` records a rotated incarnation with a confirmed execution-group stop. `Open` never migrates; `Migrate` is the operator step. There is no embedded engine and no local fallback. The second migration (graph-execution/41, `DR-graph-exec-41`) adds the typed records (admitted immutable limits, usage reports, checkpoints, referenced artifacts), operator-set profile budgets and the append-only `launch` ledger. `Intend` admits each launch under one database lock shared by every caller: it reads the profile's window budget and the launches recorded in that window, refuses a missing budget, an unreadable count or an invocation of the profile held unknown, and records the launch in the same transaction as the intent; the pacing estimate it returns may delay a launch and never refuses one. Restore provenance from the operator source (`RestoredControls`) holds the journal paused until the incarnation rotates away from every restored one. `Inventory` (backup) and `CheckRestore` (restore) are passive: they verify the referenced-artifact inventory and its digests, and `CheckRestore` pauses the activation first. The migration creates two NOLOGIN roles: `loopadmin_owner` owns every object, and `loopadmin_runtime`, the role a runtime login is granted, may only read and insert records, update an invocation's state and the activation pause, and read budgets and limits. See `docs/loop-admin.md`. |
| `workspace/` | The `prepared-environment/v1` receipt and its port: request and receipt types, strict decoding with field-path-only refusals, credential exclusion at every depth, admission of a receipt for its own invocation, owner, instance and workspace, the one validator (`Match`), and `Port`, which prepares, reconciles and releases instance workspaces over injected resource, Git, authority, store and retirement adapters. Bindings are per instance and generation; same-cell instances share a preparation, never a writable workspace. The port never deletes: release holds or delegates to the retirement owner. |
| `workspace/fake/` | In-memory prepared-environment adapters with scriptable state (a moved ref, drifted configuration, unpublished or unknown files, a forgotten allocation, a revoked owner, an interrupted allocation, an uncertain retirement). They report state; the port's validator decides readiness. |
| `testdata/workspace/` | The prepared-environment fixture: a ready receipt the tests derive their requests and planted defects from. |
| `adapters/axcompat/` | The offline AX compatibility mapper (agent-execution/06). It is an investigation instrument, not an adapter: it has no network client, no Start path and no AX dependency. `Map` describes the AX Task one admitted launch would need, carrying the invocation, profile and receipt identity in the immutable spec, and refuses a missing mandatory input or a need AX cannot meet. `Evaluate` classifies the claims in `testdata/axcompat/claims.json` from hashed excerpts of the pinned AX source; a claim whose excerpt no longer matches is could-not-check. The decision record is `docs/reports/agent-execution/ax-compatibility.md`. |
| `testdata/axcompat/` | The retained AX evidence: verbatim excerpts at one pinned revision, `manifest.json` with each excerpt's upstream path, line range and hashes, `claims.json`, the Apache-2.0 attribution in `NOTICE.md`, and a launch request and ready receipt for the mapper. |
| `testdata/mutations.json`, `mutate/` | The mutation gate. |

## Module

`loopadmin` is an independent Go module (`github.com/medici-finance/assay/loopadmin`) with no dependency on the workflow module or the instance store, and the repository root has no `go.work`. Its package closure is the local `perfrec` module, the pinned, unreplaced `golang.org/x/sys` and `golang.org/x/term` the process runner needs, and, for the journal, the pinned PostgreSQL driver `github.com/jackc/pgx/v5` and migration runner `github.com/pressly/goose/v3` with their own dependencies (all at the versions `tools/desk` already pins; risk summary #5929). The `mutate` command alone also links Cobra, pflag and Viper with their dependencies for its command line, at the versions `tools/desk` pins (#2970); no library or runner package may import them. `TestNoGraphDependency` refuses any other module that provides a package, or a command-line module outside `mutate`, any replaced module other than `perfrec`, and any other local assay module; `TestNoEmbeddedJournalEngine` refuses any SQLite or other embedded database engine in the closure. A consumer links it by `require` plus a relative `replace`, the way `tools/loopresolve/go.mod` links `cellconfig`.

## Use

```go
c := runner.NewClient(adapter, fence)       // fence reads the caller's own claim generation
ref, state, err := c.Start(ctx, req)        // errors.Is(err, runner.ErrReconcileRequired): reconcile before anything else
obs, err := c.Reconcile(ctx, ref)
acc, err := c.AcceptResult(ctx, ref)        // the contract's checks, generation fence first
// the caller then rechecks its OWN authority before acting on acc
```

A new adapter runs the kit by returning a fresh `conformance.Subject` (its adapter plus a fault `Control`) from a `Factory`:

```go
func TestMyAdapter(t *testing.T) { conformance.RunAll(t, newSubject) }
```

## Tests

```sh
cd loopadmin
GOWORK=off go test -count=1 ./...
GOWORK=off go test -count=1 ./process   # the moved runner and its custody boundary
ASSAY_TEST_POSTGRES_DSN='postgresql://<admin>:<password>@127.0.0.1:<port>/postgres?sslmode=disable' GOWORK=off go test -count=1 ./journal   # needs a disposable PostgreSQL
GOWORK=off go run ./mutate -map testdata/mutations.json
```

The mutation gate copies the module to a scratch directory, applies one textual replacement from the map (the old text must match exactly once), and requires the named test to fail. Every guard the contract tests name has a mutation (284 in the map: the five Verify tests, the three execution-profile tests, the four prepared-environment tests, the three AX compatibility tests and the three harness-refinement tests, plus one or more per review finding, including the source-level class guard `TestNoPayloadInErrors`, the gate's own file confinement, the runner's custody and route guards `TestRunnerCustodyBoundary` and `TestCacheObservedRoutes`, its inherited-file handoff `TestRunInheritsAdmissionFiles` and its start record `TestRunReportsStartedGroup`); a test that stays green under its mutation does not guard what it names. A mutation must fail a test, not the build: a mutation that does not compile is reported as an error, not a kill. Before any mutant is scored, an unmutated control copy must build with its tests; the copy re-points every relative `replace` that leaves the module (such as `../perfrec`) at the directory the real build uses. A control that does not build stops the run as a broken harness, with no mutant scored. The journal's PostgreSQL tests fail, never skip, when `ASSAY_TEST_POSTGRES_DSN` is unset. The live `.github/workflows/loopadmin-journal.yml` supplies a disposable PostgreSQL to the tests it names, including graph-execution/41's three server tests, and `ci.yml`'s floor skips all five. The fixture's rules are in `docs/loop-admin.md`. The module's CI job is staged at `ci/staged-workflows/loopadmin.yml` until a maintainer promotes it; the repository's `ci.yml` build-test job already builds and vets every module it finds.

## Pi runner pilot (`pirunner` tag)

`experiments/pirunner` is an offline experiment (agent-execution/10). It is not a supported adapter. Every Go file in it carries `//go:build pirunner`, and `go.mod` carries `ignore ./experiments/pirunner/node`, so default `go test ./...`, `go vet ./...`, `go list ./...` and the mutation gate neither select the package nor compile anything installed under its Node tree. Running it is explicit and needs the pinned Node set:

```sh
npm --prefix loopadmin/experiments/pirunner/node ci --ignore-scripts   # from a pre-staged cache; add --offline in the evidence run
npm --prefix loopadmin/experiments/pirunner/node run build
cd loopadmin
KUBECONFIG=/dev/null GOWORK=off go test -tags pirunner -count=1 -v -timeout 20m ./experiments/pirunner
```

Once the tag is set, a missing Node runtime or an unbuilt bridge fails the tests and never skips them. All models are faux, and no credential reaches the Node child. The negative controls (`TestPiPilotNegativeControls`) use their own runner and map (`testdata/pirunner/negative-controls.json`), because the shared gate runs untagged. The decision record is `docs/reports/agent-execution/pi-runner-pilot.md`. Its staged CI job, `pirunner` in `ci/staged-workflows/loopadmin.yml`, needs a maintainer ruling to stage Node and the npm set on the runner before promotion.

## Harness refinement experiment

`experiments/harnessrefinement` is an offline experiment (agent-execution/07). It is untagged, so it runs under the default `go test` and the mutation gate. It uses deterministic fake editors and executors over synthetic fixtures in `testdata/harnessrefinement/` and calls no model, provider or network. It checks the allowed-change boundary on proposed harness bundles, executor isolation from the held-out evaluator, frozen selection, and complete-or-unknown cost accounting. It consumes the execution-profile and prepared-environment fixtures unchanged. It activates no profile and grants no authority. The decision record is `docs/reports/agent-execution/harness-refinement.md`.

## What is not here

The supervisor, control surface and `loop-admin` command that graph-execution/26 also names are not here yet; this module currently carries the runner contract, the moved process runner and the journal the supervisor will write through, including its launch budget admission. No database, role login, grant to a login or activation is configured by this module; those are operator acts. Queue selection, graph advancement, role credentials, result approval and operator administration belong to the consumers of this contract. This module only defines and checks the boundary between them and an adapter.
