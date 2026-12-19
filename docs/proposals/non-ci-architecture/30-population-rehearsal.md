# From one desk per role to a desired population

Decision material for [#5502](https://github.com/medici-finance/assay/issues/5502#issuecomment-7847219509)
and [desk-containers/33](../../streams/desk-containers/brief-33-automatic-desk-instances-and-desired-population-through-the-shared-runtime.md).
The requested scope is preparation. Keep the current configuration in use.
This proposal grants no approval, live enrollment, additional access or verification credit.

## Rehearse the change

From the repository root, with Python 3.9+ and the repository Go toolchain and
module cache already available, run

```sh
python3 docs/proposals/non-ci-architecture/examples/population_rehearsal.py
```

The driver runs four named Go tests with fresh temporary state, a local toolchain
and module downloads disabled. A missing test, skip, nonzero exit or timeout stops
the demo. No cluster, forge, model, user configuration or service account is needed.
This is a sequence of component tests. No real desk starts. Each stage has its
own fixture. All new Go logic lives in test files.

| Stage | What to look for | Boundary |
|---|---|---|
| [Plan](../../../tools/desk/cmd/cellctl/population_rehearsal_test.go) | Three legacy roles become six desired entries. A seventh record holds the old worker's active item. A paused reviewer and stopped verifier survive. Restore the original file byte for byte. | Uses the cell.env reader and alias normalizer. The decoder, revision, capability flag and bindings are a proposal. |
| [Stop](../../../tools/desk/internal/deskkit/population_rehearsal_test.go) | Pausing w1 leaves w2 alone. A stale generation cannot resume w1. After a matching resume, each stronger stop still blocks both peers. | The test models exact-instance lookup in memory and calls the existing Guard directly for machine, cell and role stops. |
| [Refill](../../../drainloop/population_rehearsal_test.go) | A draining worker holds item-7. Two desks see the same shortfall and claim different items. Work moves **1 → 3 → 2** at target 2. Neither refills above target. | Real RoleCapacity and temporary FileClaim. Observations and completion are scripted. FileClaim is a local stand-in, without production lease recovery. |
| Budget | With 90 reserved and 10 protected out of 100, a further unit is refused without changing the fixture's state. The first permit remains valid. | Real CellAuthority with disposable store and test capability issuer. No provider calls. |

## Candidate cell.env contract

Before migration, the legacy list names one desk per role.

```text
ROLES="worker-desk review-desk verify-desk"
```

The rehearsal's legacy fixture also lists the retired review alias beside
review-desk. The reader folds both spellings into one review desk.

Proposed replacement, on one line in a **staged copy only**.

```text
DESK_POPULATION_V1=w1:worker-desk:local:running:1,w2:worker-desk:remote:running:1,r1:review-desk:local:paused:-,r2:review-desk:remote:running:-,r3:review-desk:local:running:-,v1:verify-desk:local:stopped:-
```

Use exactly one population source. The version is in the key. The value is a
nonempty comma-separated list of literal records, each with five colon-separated
fields. No whitespace, interpolation, quoting, escapes or trailing comma.
Validate before environment expansion. Reject mixed sources, duplicate assignments,
unsupported versions and invalid entries before planning any effects. Unrelated
settings in a real cell stay unchanged. The demo accepts the isolated population
stanza only.

| Field | Contract |
|---|---|
| Desired entry key | Unique within the cell, matches `[a-z][a-z0-9-]{0,31}`. Stable across edits. Changing a key is removal plus addition. |
| Role | Canonical role. Only worker-desk and review-desk can repeat, and only for qualified profiles. Fold legacy aliases and deduplicate only on the ROLES path. |
| Profile reference | A prequalified alias from the cell's immutable profile snapshot. The fixture allows only `local` and `remote`. Both are synthetic. No new privileges or repository assignments. |
| Desired state | `running`, `paused` or `stopped`. A running request cannot lift a persistent stop. Draining is observed history. |
| Instance refill target | `-` for no narrower target or a canonical decimal integer from 1 to 65535. This bounds the instance's refill, never increases a role target or overrides admission. |

## Migration sequence for implementation

1. **Readers first.** Inventory CLI, cell-op plan and result readers, standing
   clients and recovery tools. Require a versioned capability for instance ID,
   generation, revision, profile, predecessor and desired state. Keep the new
   file outside the active cell until all writers and startup paths enforce this
   gate. A legacy reader might ignore an unknown key and start default roles.
   Fence legacy launchers and retain their old bytes for recovery.
2. **Freeze and inventory.** Stop new admission, keep held work alive and
   snapshot exact file bytes, desired revision, profile set, live generations,
   operator stops, claims and pending effects. Resolve one canonical legacy
   role to one confirmed primary binding. Missing, duplicated or ambiguous
   owners hold migration. Never infer authority from a name.
3. **Preview.** Bind the plan to cell, revision, old file digest, new bytes,
   observed generations and profile snapshot. Show additions, retained pauses,
   drains, inherited stops and possible overlap. Obtain explicit confirmation
   through the existing cell-op plan for any destructive action. A change to
   any bound input invalidates the plan. No implicit removal or forced drain.
4. **Publish under the shared owner.** Compare the expected revision and
   generations, reserve names from the [word list](desk-instance-words.txt)
   and persist a single idempotent plan with before/after digests. Keep admission
   closed across a staged file replacement and binding commit. After a crash
   reconcile the recorded phase, file and runtime before reopening. An unknown
   combination stays held. Repeated up reuses bindings. Restart advances the
   generation. Only explicit qualified replacement gets a fresh ID and a
   predecessor link. If overlap is unqualified, wait for the predecessor.
5. **Converge.** Retain paused and draining names. Preserve each old claim until
   settlement. Count draining work in observations. Keep separate item claims,
   effect fences and hard budgets. Resume clears only the exact owned stop.
   Apply stops at both the iteration boundary and tool Guard. Recheck the
   instance and generation at effect time before any process or pod operation.
6. **Rollback.** Before effects, discard staged bytes and compare the snapshot.
   After effects, first fence admission, reconcile pending work and drain new
   owners. Restore a singleton only if exactly one confirmed binding per role
   remains and every stop can still be represented. Publish a new revision
   under the same owner, preserve generation history, compare the original
   bytes and inspect a fresh singleton plan. Otherwise keep the fence and
   request operator reconciliation. Never restore an old ownership epoch.

## What still requires proof

Bring the plan and rehearsal back for a scoped human decision on #5502.
The prior [stop ruling](https://github.com/medici-finance/assay/issues/4401#issuecomment-6399335268)
covered cell and role flags. Confirm the instance extension separately.
Keep the [shared client](../../streams/graph-execution/brief-27-standing-desk-loop-admin.md)
dependency. Production use also needs durable identity allocation and collision
handling, generation-aware Guard enforcement, reader negotiation, supervisor
and crash recovery integration, the actual two-repository flow and independent
I1–I8 evidence. This exercise contains no live cutover or Kubernetes qualification.
