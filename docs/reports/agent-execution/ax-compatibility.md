# AX offline compatibility (agent-execution/06)

Decision: **NO-GO** for production use. Several smaller questions stay **UNKNOWN**.

This decision comes from the recorded claims in `loopadmin/testdata/axcompat/claims.json`. `Evaluate` in `loopadmin/adapters/axcompat` checks them for drift and for the custody invariant, and `TestAXCompatibilityResumeAndTrustGaps` recomputes the decision from them. `TestAXCompatibilityEvidenceBindings` checks that every classification below still dereferences the exact excerpt bytes and quoted text recorded in `manifest.json`. If an excerpt is changed, the claims it backs drop to could-not-check. Because the excerpt hashes live in the same tree as the excerpts, the drift check protects against unilateral edits, not against coordinated ones. A coordinated edit to an excerpt, `manifest.json` and `claims.json` re-binds any classification, so the trust root for the classifications is code review and git history. `Evaluate` can only downgrade a recorded state, never raise one.

All of this is source inspection at one pinned revision. No AX deployment was reproduced, no AX code was built or run, and nothing was measured. The report makes no benchmark, savings or deployment claim, and it gives no approval for any AX use.

## Source

- Repository: https://github.com/google/ax
- Revision: `8d2ccf36f194f6f58c57b90753bd3986639b562f` (commit date 2026-10-16). This is the pin that amendment 27 and the brief record.
- License: Apache-2.0, Copyright 2026 Google LLC. The upstream `LICENSE` is byte-identical to this repository's root `LICENSE` (SHA-256 `cfc7749b…3d30`). Attribution is in `loopadmin/testdata/axcompat/NOTICE.md`.
- Retained: 15 verbatim excerpts from 10 upstream files, 313 lines in total. There is no vendored tree and no floating download. Each excerpt records its upstream path, line range, the whole file's SHA-256 and git blob id, and the excerpt's own SHA-256.

## Architecture pickup: continue

- **Continue.** Both prerequisites are verified on main: agent-execution/01 provides `execution-profile/v1` (`loopadmin/runner/executionprofile.go`) and agent-execution/02 provides `prepared-environment/v1` (`loopadmin/workspace`). The mapper consumes `runner.AdmitExecutionProfile`, `runner.CheckPreservation`, `runner.LaunchRequest.Ref`, `runner.LooksLikeCredential`, `runner.DecodeStrict`, `workspace.Decode` and `workspace.Receipt.Admit` exactly as they are. None of them changed.
- **Adapt:** nothing. The amendment 27 description of AX at this pin matches what the retained excerpts show.
- **Hold:** nothing. No open PR touched these paths at pickup.

## Trust gaps

A production qualification needs all six of these checked-clean. Any one checked-failed makes the decision no-go.

| Claim | State | Evidence (excerpt) | What it means for us |
|---|---|---|---|
| `control-api-access` | checked-failed | `security-trust-boundary`: "The `ax-server` API has no authentication or authorization. Anyone who can reach it can read, create, suspend, resume and delete any Task, Workspace or Model." It also says atespaces "are not a tenant isolation boundary." | Anyone who can reach the API can delete or suspend another caller's task. None of our owner or generation fencing would survive contact with it. |
| `debug-execution` | checked-failed | `security-trust-boundary`: "`spec.debug: true` … allow arbitrary command execution and file access inside the sandbox. Whoever can create a Task can set it." `proto-task`: `bool debug = 6;` | The mapper always sets `debug: false`. AX itself does not stop another creator from setting it. |
| `credential-custody` | checked-failed (boundary `task-visible`) | `security-trust-boundary`: creating a Task injects the Gemini API key "into the sandbox environment, so anyone who can create a Task can read it." `reconciler-template`: `extraEnv[geminiSecretKey] = geminiKey` | The provider credential is readable inside the task. That contradicts the runner contract's credential exclusion. `Evaluate` never classifies a task-visible credential as checked-clean, whatever the claim file records. |
| `network-enforcement` | checked-failed | `proto-task`: the complete `TaskSpec` has image, command, env, resources, workspaces and debug, and no network field. `roadmap-least-privilege` lists runtime "network egress" policy as roadmap work. | AX gives us no per-task egress control to bind a prepared environment's network policy to. A cluster-level policy outside AX is not evidenced here (see unresolved questions). |
| `cancellation` | checked-failed | `runner-contract`: "The control plane does not currently read the command's exit status back from the container." The runner sends SIGTERM, waits a bounded grace period, then SIGKILL (`runner-stop`: `_ = syscall.Kill(-pid, syscall.SIGKILL)`). | A stop is a best-effort signal. Nothing confirms that the command and its descendants actually stopped, so `needs.cancel_confirmation` refuses. |
| `duplicate-launch` | could-not-check | `server-create-task`: a per-name lock (`s.locker.Lock(ctx, "task", atespace, taskName)`) and "already exists and is immutable". `design-api`: "tasks are immutable once created". | Name-keyed immutability refuses a second create of the same name with a different spec. Whether an expiring lock lease can let two reconciles race cannot be established offline. No retained excerpt shows the lease duration or renewal. |

## Lifecycle characterization

These are characterized separately, as the brief requires.

| Claim | State | Evidence (excerpt) | Mapper behaviour |
|---|---|---|---|
| `invocation-mapping` | checked-clean | `proto-task`: `ObjectMeta` has only name, atespace and create_time, with no labels. `types-name`: names are RFC 1123 labels of at most 63 characters. `server-create-task`: specs are compared with `proto.Equal`. | `TaskName(caller, id)` derives a stable `inv-<40 hex>` label. The invocation, profile digest, preparation, workspace and receipt digest travel in the immutable `spec.env`, so a retry produces an identical spec and a different invocation does not. |
| `partial-creation` | checked-failed | `server-create-task`: the record is saved with phase `Suspended` before provisioning. A transient failure sets `Pending` through `_ = s.store.UpdateTaskStatus(...)`, which discards its error, and then returns `Unavailable`. A same-spec retry is accepted only while the phase is `Pending`. If the status write fails, the record stays `Suspended` and the retry gets `FailedPrecondition`. `Unavailable` is also the transport code for a request that never reached the server. | The reply establishes neither the record nor a retryable phase. `ReconcileCreate` sends `Unavailable` through the readback path. Same spec read back `Pending` gives `partial`. Same spec in another phase gives `created`. Another spec gives `conflict`. No readback, or not found, gives `unknown`. |
| `lost-acknowledgment` | checked-failed | `server-create-task`: after any phase other than `Pending`, a retry gets `FailedPrecondition "… already exists and is immutable"`. That is the same answer as a foreign spec under the name. | The reply alone is ambiguous. `ReconcileCreate` requires a readback and compares the spec, which carries the identity. If there is no readback, or the task is not found, the result is `unknown`, never "not launched". |
| `preparation` | checked-failed | `runner-contract`: readiness is the sandbox's own `/readyz`. The runner prepares each workspace once, inside the sandbox. `security-trust-boundary`: "Don't rely on values reported from inside the sandbox for security decisions." | A prepared-environment receipt is admitted before mapping. AX's `WorkspaceReady` is sandbox-reported and cannot stand in for it, so the mapping lists preparation as an explicit unknown. |
| `process-completion` | checked-failed | `runner-contract` (exit status not read back). `reconciler-ready`: Ready=True carries reason `TaskRunning`. `server-watch-terminal` reads a `Completed` phase, but a search of the pinned server and controller found nothing that sets it. | `WorkCompleted` returns `ErrCapabilityUnknown` for every status, including Running/TaskRunning. A nominal running task establishes no completed work. |
| `preservation-files` | checked-clean | `runner-contract`: "The `/workspace` volume is what survives suspend and resume." | `ResumeAndRestart.Files = supported` |
| `preservation-process` | checked-failed | `runner-contract`: the volume is restored "into a fresh container … the same files but a new process tree." | `ProcessMemory` and `Descendants` are `unsupported`, so a need for either refuses. |
| `preservation-conversation` | could-not-check | `runner-contract`: "Flush anything the agent needs to survive a resume before you exit." | `Conversation` is `unknown`: it depends on the harness writing its conversation to the volume. A need for it refuses as unknown. |
| `template-fallback` | checked-failed | `reconciler-template`: "could not create custom ActorTemplate, falling back to default template" (a warning only) | This is a silent backend fallback, and the interface contract forbids one. The mapping lists the template actually used as unknown. |

## What was built

- `loopadmin/adapters/axcompat/task.go`: local copies of the pinned Task, TaskSpec, EnvVar, WorkspaceRef and ObjectMeta fields, plus `Map`, `TaskName` and `ResumeAndRestart`. `Map` takes a launch request, the declared qualified profiles, a ready receipt, externally validated ownership and the instance. It runs the profile admission and the receipt admission, and it refuses a missing mandatory input (`ErrMissing`, including a ready receipt with no environment image, so every mapped image is pinned by digest), ownership that disagrees with the request authority (`ErrOwner`), credential-shaped content in the mapped image, command or env (`runner.ErrCredential`) and any need AX cannot meet. Unsupported needs refuse with `runner.ErrUnsupportedMandatory`; unknown ones (conversation, telemetry) refuse with `runner.ErrCapabilityUnknown`. Nothing falls back. A `Mapping` is a description: it grants no scheduling, provider-write or acceptance authority.
- `loopadmin/adapters/axcompat/observe.go`: `ReconcileCreate` (created, partial, conflict, refused or unknown) and `WorkCompleted`. Only `OK` and `InvalidArgument` are classified from the reply code alone; every other reply needs a readback.
- `loopadmin/adapters/axcompat/evidence.go`: `LoadEvidence` (strict decoding, pin and attribution checks, hash shapes, excerpt path confinement, claim references) and `Evaluate`, which binds each claim to its excerpt hash and quote, applies the custody invariant and reaches the decision.
- `loopadmin/testdata/axcompat/`: the excerpts, `manifest.json`, `claims.json`, `NOTICE.md`, and a launch request and ready receipt derived from the /01 and /02 fixtures.

The package has no network client, no Start path and no AX import. `TestNoGraphDependency` still passes, so the module's dependency closure is unchanged.

## Required mitigations before any production AX use

1. **Control-API authorization.** Put an authenticating, authorizing front door in front of `ax-server` that binds every create, suspend, resume and delete to our owner key and generation. Atespace naming must not be used as isolation.
2. **Credential custody.** No provider key may reach the sandbox environment. Provider calls go through a broker outside the sandbox, and the custody claim must reach checked-clean with boundary `none` or `brokered`.
3. **Debug lockout.** Refuse `spec.debug: true` at the front door for every caller who has not been separately authorized.
4. **Network enforcement.** Enforce per-task egress outside the sandbox, bound to the prepared environment's network policy reference, and show that it is enforced.
5. **Completion and cancellation.** Report the command's exit and its process-group teardown to the control plane over a channel the sandbox cannot forge. Until then, completion stays unknown and cancel confirmation stays unsupported.
6. **Duplicate-launch fencing.** Show that lock-lease expiry cannot admit two reconciles for one name, or fence provisioning on our own owner generation.
7. **No silent template fallback.** A template that cannot be obtained must refuse the task.

## Unresolved questions

- Does a cluster-level network policy, outside AX, constrain task egress in the intended deployment? This is not evidenced at the pin.
- What are the lock lease's duration, renewal and expiry semantics under a partition? This bears on duplicate launch.
- Does Agent Substrate's snapshot capture anything beyond the `/workspace` volume? The retained excerpts describe only the volume. Per the brief's facts, this is not a Substrate-wide preservation claim.
- Is a `Completed` phase set anywhere outside the inspected server and controller packages, for example by a later revision? At this pin it is only read.

## Comparator and measurement plan (proposed, not run)

Any future trial is separately gated work. It needs its own brief, an authorization, and an environment that is not production.

- **Comparator.** The same launch request, profile and prepared receipt run through the local process runner (`loopadmin/process`), with the existing conformance kit as the behavioural baseline.
- **Behaviour to measure on both:**
  - create to Ready latency
  - suspend to resume latency
  - what survives a resume, per preservation dimension, observed outside the sandbox
  - lost-acknowledgment reconciliation outcomes under injected reply loss
  - cancel-to-confirmed-stop time, and whether confirmation exists at all
  - egress attempts blocked or allowed under a deny-all policy
- **Admission rule.** A measurement counts only if it was observed outside the sandbox. A value the sandbox reports is recorded as untrusted.
- **Exit criterion.** Every trust gap must reach checked-clean with new evidence and a regenerated `claims.json` before any go conclusion is considered.

## Running it

```sh
cd loopadmin
GOWORK=off go test -count=1 -v -run '^TestAXCompatibility' ./adapters/axcompat/
GOWORK=off go run ./mutate -map testdata/mutations.json --test TestAXCompatibilityMapping
GOWORK=off go run ./mutate -map testdata/mutations.json --test TestAXCompatibilityResumeAndTrustGaps
GOWORK=off go run ./mutate -map testdata/mutations.json --test TestAXCompatibilityEvidenceBindings
```

The three mutation entries in `loopadmin/testdata/mutations.json` are the brief's named mutations:

- drop the invocation identity env entry from the mapped task;
- let a task-visible credential count as a qualifying custody boundary;
- skip the excerpt hash comparison.

Three more entries, also run by `TestAXCompatibilityMapping`, came from review:

- read a bare `Unavailable` reply as a partial launch without a readback;
- accept a ready receipt with no environment image;
- skip the credential scan of the mapped image.
