# Independent negative controls for forge-neutral/51

**Proposed amendment for design review.** No control has run. The [current proposal](README.md) and the [statusgen/51 brief](../../streams/statusgen/brief-51-prospective-acceptance-for-the-read-through-coordinator.md) retain their existing requirements. This document grants no credit or implementation authority.

## What would change

Should a future verifier be able to qualify this one delivery by demonstrating that each of eleven checks detects a specific fault, while retaining the true first-parent test for row 10? The alternative is to qualify a new delivery against criteria established in advance.

[Delivery #5408](https://github.com/medici-finance/assay/pull/5408) added both the coordinator and the brief. Its first parent has no refresh package or tests. Its environment checker rejects the target before reading source. A failed Go invocation or rejected target there says nothing about sensitivity. Rows 1–9, 11 and 12 must keep historical base status **unproven**, even after a successful prospective run. All twelve historical rows remain author-added. Preserve every historical Evidence byte. No synthetic parent, backport of tests into the parent, or reclassification of old results is proposed.

The [approved statusgen/51 scope](https://github.com/medici-finance/assay/issues/9050#issuecomment-7742447448) requires twelve substantive first-parent failures. This amendment would change that rule for this exact case. A new version of the protected contract must distinguish an independently detected fault from a historical failure. Until then, hold all credit.

## What a verifier could establish

| Rows | Historical result at the first parent | Separate evidence required by this proposal |
|---|---|---|
| 1–9 | Unproven | Nine isolated faults, each detected by its own delivered check |
| 10 | A missing production declaration must be witnessed in the confirmed parent tree | Both declarations and the pinned routing audit pass at the admitted head |
| 11 | Unproven | Five independent authorization, freshness and deadline faults |
| 12 | Unproven | Four independent forbidden-import encodings |

Each verifier must collect all 18 clean and faulted pairs and run the complete effective table at the admitted head. No result can replace another. The [original row 10 requirements](README.md#proposed-contract) still govern that row. An unavailable parent or an audit that refuses its inputs yields no credit.

## Immutable coordinates

| Input | Required value |
|---|---|
| Repository | `medici-finance/assay` |
| Brief | `docs/streams/forge-neutral/brief-51-store-injected-mirror-read-through-coordinator-and-shared-refresh-gate-port.md` |
| D, mainline delivery | `8d7308e4f8db3c042f29898113694f7a79264511` |
| B, first parent and unique merge base of the delivery parents | `2f2fa9f4bfc475463212e2d8ca2e754432b508c6` |
| Version 10 brief blob at D | `a9fc906c787d12b9f5d8f3c4d0819481a8300702` |
| Delivered Verify SHA-256 | `a7029c3a77d2a677242c3937f54a8f56476b5191f4e2ce38630c7fafab748a4a` |
| Version 12 row 10 pin | `9799b72920467e655bffa481b4b09cead435e604` |
| Pinned Verify SHA-256 | `fc2cdb672636dc68b48f7d30d16b4d9907e3e55688c4872f3567c4e5a50f998d` |

Reconstruct the full ordered Verify section from Git with LF endings and all other whitespace preserved. Check every intervening first-parent change. Preserve all original row IDs, classes, environments, commands and expectations except the separately governed row 10 Command changes. Keep the control manifest outside that table and bind its exact bytes separately.

The faults target [D's refresh package](https://github.com/medici-finance/assay/tree/8d7308e4f8db3c042f29898113694f7a79264511/forgeread/refresh). Use these Git blobs as preimages.

| Path | Blob |
|---|---|
| `forgeread/refresh/coordinator.go` | `2c466d643ba960910aa07a7b0699d54425ac24b8` |
| `forgeread/refresh/coordinator_test.go` | `d57d3e4c36fbb596644e48abce4d28cae5e50cd1` |
| `forgeread/refresh/gate.go` | `e4c764bd25fa50c07e0c28a492c0958774bec139` |
| `forgeread/refresh/types.go` | `46991d5af25b457b60447727020c15cf2834fe0b` |
| `forgeread/refresh/boundary_test.go` | `4529355f039bf6e3ad46e82de19e4c909100db85` |
| `tools/forge-import-check/check_env_imports.go` | `3ad52fce2c6e62bd7a9ef640054ca427f90a67fb` |
| `tools/forge-import-check/check_env_imports_test.go` | `d9404a1ee940b6c7b57b058323d0b3506c5b30f1` |

The coordinator, tests, gate, types and checker changed between D and `82e05db0fb69fc88191f2f116b90610389a2c9e9`. A fault at D measures the delivered test's discrimination. It cannot establish that the head tests still detect that fault. Require a separate exact clean run at the admitted mainline head H. Freeze a reviewed mapping to H's test inventory and assertions before admitting H. If those behaviors cannot be corroborated, hold for an explicit new binding. Never apply a patch by approximate context to H or treat D's test pass as H's pass.

## How to collect a pair

1. For each variant, create separate clean copies of D for the unchanged positive and the single fault. Authenticate the Git tree and pin the runner image, release, toolchain, command, directory, environment, resource limits and test inventory. Deny network, cluster access, credentials and shared writable state in the source sandbox. Use local dependencies, fresh caches and finite deadlines. The trusted runner alone writes the witness outside the sandbox.
2. Run the unchanged row command on clean D and on the fault copy. Keep both raw exits and streams. Also require the original effective command and full Expect on clean H. Only D's isolated fault copy may differ from its Git source. Freeze the exact replacements, cardinalities, resulting blob and tree digests in a reviewed manifest before use. Verify the full delta before and after execution. No test changes, checker substitutions, tool shims or arbitrary patch input.
3. Rows with `mktemp` and `grep` discard failure output. For those rows, additionally run the identical selected Go test directly in a fresh twin of each input, retaining verbose events with `-json`, `-count=1` and the same anchored selector. Bind both invocations to the same tree and toolchain. Require the named test to run and pass cleanly, then to run and fail at the stated assertion on the fault. Record the exact package, subtest, source location and typed facts. The shell command alone cannot identify a cause. For row 8 also collect the clean module sweep. For row 9 retain race output and the complete test inventory. For row 12 retain checker stdout and stderr separately.
4. Record the exact repository, path, B, D, H, definition and manifest digests, ruling identities, runner digest, verifier admission, run and attempt IDs, row, variant, side, source-tree digest, command, exit, output hashes and parsed facts together. The protected reader must authenticate raw evidence and recompute outcomes from it. Never trust a self-reported color or free-text summary.
5. An unexpected successful fault run is a surviving fault and fails the proposed sensitivity check. Missing tests, skips, build or setup errors, panics, timeouts, unrelated failures, partial logs, stale bindings and conflicting observations are inconclusive. Either outcome withholds credit. Reject an unrelated failure even alongside the requested signal. Allow only named related failures fixed in the manifest, including Go's enclosing-test and package summaries. Do not retry until a particular schedule produces the desired answer.

## Row obligations

Line numbers refer to D. Each numbered group has its own source change and its own oracle. Where a group has several variants, each starts from a clean tree and all must discriminate. Each clean positive also owes every clause of its original Expect.

### 1. Persist and requery a successful source walk

`TestRefreshJoinedFlow` must serve both `false` (nonempty) and `true` (complete empty) through both coordinators with one source walk per case. Keep `completion-clock` green too. In `Coordinator.fill` at coordinator.go:282, replace `complete.Update = &update` with `_ = update`. Preserve planning, source success, gate completion and requery. Require both cases to report `joined result` at coordinator_test.go:421 with an unfulfilled cold snapshot. Expect the related completion-clock assertion at 1788 from the same missing update. An extra call count alone cannot establish the missing publication.

### 2. Coalesce compatible concurrent reads

`TestRefreshSharedGate` must complete the 50 synchronized reads across both coordinators with exactly one inventory. Add a zero-value `sync.Once` field to `Coordinator` and import `sync` in coordinator.go. At line 119 let the joined branch use that instance’s field to call `c.source.Scan(ctx, a, q.Scope, plan)` synchronously, discarding its result. Keep the shared owner's normal fill and all gate accounting. This models a coordinator that coalesces locally after a shared join. All 50 acquisitions occur before the fixture releases the source. Each coordinator has joiners, so require `two coordinators walked 3 times` at 465, one real owner and one redundant walk per instance. The separate `read-commit/joined-requery` fixture also has one joined coordinator and must report `joined read/commit race retried source` at 638. A quota refusal, blocked waiter or lost fulfilment cannot count.

### 3. Keep partial success unfulfilled

`TestRefreshFailureBackoff` must retain the old rows and watermark for both transport and partial results, suppress the second walk before expiry, recover on the allowed retry and preserve independent demand classes. Immediately before coordinator.go:257, set `scan.Complete` true when `scanErr == nil`, `scan.Failure == ""` and `!scan.NotModified`. The incomplete nil-error source in `/true` must now trigger `failure became fulfilment` at 1140 with `Fulfilled:true` and nil error. Require `/false` to stay green. This separates nil-error promotion from a gate outage or a failure of transport handling.

### 4. Isolate cached failures by epoch

`TestRefreshScopeEpochs` must make two source calls across each changed key and expose no private canary on revocation. At coordinator.go:79 omit only `ConfigEpoch: caller.ConfigEpoch` from the production `FillKey`. Require `/config` to report `cached failure crossed actual config key` at 1499 with one call and an unfulfilled second read. Access, policy, admission and source cases must still pass. The literal-key comparison and the final release checks cannot substitute for this actual key collision.

### 5. Preserve another caller's allowance

`TestRefreshFairBudgets` must reject A's excess demand and allow B to make progress. At coordinator.go:80 change only `CallerID: caller.ID` to `CallerID: caller.AdmissionID`. Preserve the real caller in authorization, limits and fill. Require the quota error for B in `/window-budget` at 1645 and `A denied B reserved progress` at 1238, after A's positive admission and expected quota denial. A policy error, source error or stalled first fill gives no credit.

### 6. Separate the owner lifetime from waiter cancellation

`TestRefreshWaiterCancel` must return cancellation to the first waiter, leave no unchecked failure and fulfil the survivor with one source walk. At coordinator.go:123 change the fill timeout parent from `c.lifetime` to `ctx`. Leave cleanup and wait timeouts untouched. Require `one waiter's context cancelled the shared fill` at 1291 after the cancellation and unchecked-failure assertions have passed. A timed-out fixture or failure at the earlier cancellation assertion is inconclusive.

### 7. Refuse a local fallback when the shared gate is down

`TestRefreshGateFence/missing` must reject nil construction and an unreachable gate with zero source calls. Preserve the takeover, stale generation/version and unknown-completion cases. In the Acquire error arm at coordinator.go:81, on `errors.Is(err, ErrHeld)` only, call `c.source.Scan(ctx, a, q.Scope, plan)` once and discard the result before returning the original refusal. Require `gate outage used local source fallback` at 1308 with nil-gate construction still refused. The unchanged error path and single added call isolate the source-count condition. Do not credit the redundant walk in row 2 here. This is a gate-port fixture and supplies no SQL atomicity evidence.

### 8. Reject a forbidden coordinator dependency

`TestRefreshBoundary` and the clean `forgeread` suite must pass, including the real dependency graph walks. In a separate compile-valid production file `forgeread/refresh/control_dependency.go` add only `package refresh` and a blank import of `database/sql`. Require the direct-source assertion `forbidden coordinator dependency: database/sql` at `boundary_test.go:36`. A module-resolution error or transitive failure is inconclusive. The environment checker must still return zero on this copy. The normal row stops after the named failure, so no module-sweep pass may be inferred on the fault.

### 9. Detect a race and retain owner teardown coverage

Run the entire refresh suite under `-race`. Require all declared tests, including `TestRefreshOwnerDeadline` and its active/queued accounting assertion, and no detector report. In a dedicated copy of coordinator.go, at the start of `Read` after the nil guard, execute the following once per package test process with a package-local `sync.Once`. Use one fresh local integer shared by two new goroutines. Both wait for the parent to close a common start channel after launching them, write different values at two distinct lines, and signal completion on separate channels. Await both before continuing and keep the integer live through the join. There must be no ordering between the writes. The value cannot influence any returned result. Precompile under the pinned race-capable toolchain. The same faulted package without `-race` must still pass.

Require a real race-detector report with both conflicting write sites at the approved lines, distinct goroutines created there and a failing race-enabled package. An ordinary assertion failure, a missing C compiler, an unsupported race runtime or a report at any other location cannot count. This demonstrates detector sensitivity only. Independently require the clean teardown assertions and bounded completion. A race report cannot establish leak freedom.

### 11. Recheck authority, time and freshness after I/O

`TestRefreshReleaseAuthority` must suppress rows after revocation on direct, joined and completion paths, honor post-Leave changes and age snapshots after blocking callbacks. Keep its subtests separate. Require all of the following single-site variants.

| Fault in a separate copy | Required distinguishing failure |
|---|---|
| At coordinator.go:65 replace the cache-hit release call with `return present(r, q, State{}), nil`. | `fresh-caller`, `fresh-admission` and `fresh-epoch` must report `post-read revocation released rows` at 1456. Require the associated hit-observer admission and freshness failures. |
| Remove only the caller authorization block at coordinator.go:311–313 in `release`, including its invocation after Leave. | `joined` must report `post-read revocation released rows` at 1456. Require associated fresh caller/epoch, after-Leave caller/epoch and authority-age caller failures. A fresh-only failure is insufficient. |
| Remove only the post-query caller authorization at gate.go:72–74 in `ApplyCompletion`. | `completion` must report `post-read revocation released rows` at 1456. The pre-query check remains and deadline checks must pass. |
| Remove only the final `ctx.Err()` block at gate.go:78–80. | `completion-deadline/cancel` and `completion-deadline/deadline` must report `completion released rows after final read canceled/expired` at 1411 with an expired or cancelled context and exposed rows. |
| Remove only the deferred second release at coordinator.go:110, retaining `Leave`. | `after-leave/{admission,caller,epoch,deadline}` must report `gate cleanup changed release authority/deadline but rows escaped` at 957. `after-leave/freshness` must report `Leave I/O aged snapshot but result remained fulfilled` at 954. |

For the first variant the skipped final authorization also prevents the `authority-age` hooks firing. Require the corresponding caller and admission age failures. In every variant bind the exact expected related subtest set before use. An earlier authorization refusal or empty held result cannot establish exposure. Row 4's key collision supplies no evidence here.

### 12. Reject decoded environment imports

Use the exact delivered `go run` row on `forgeread/refresh`. The clean result is exit zero, stdout `0` and no diagnostic. Keep the unchanged `TestEnvImportRows` and `TestEnvImportFailures` fixture suite green, including the existing mirror/events behavior and rejection of arbitrary targets.

In four fresh copies add `forgeread/refresh/control_import.go` with `package refresh` on line 1, blank line 2 and one blank import on line 3. Compile each fixture independently without invoking any environment reader. Use each of the following literals separately.

```go
import _ `os`
import _ `syscall`
import _ "\x6f\x73"
import _ "\163\171\163\143\141\154\154"
```

Require exactly one violation, stdout `1`, stderr naming `forgeread/refresh/control_import.go:3:8: forbidden import` with the corresponding decoded `os` or `syscall`, and checker exit 1. Capture the pinned `go run` wrapper's separate `exit status 1` diagnostic and corroborate the exit by running a clean build of the identical checker directly. Its exit 2, `could-not-check`, a malformed file or another target is inconclusive. Row 8's dependency test cannot substitute for this decoder check.

## Decision boundary

Step 4 of the current statusgen/51 task requires twelve failures on B. To adopt this proposal, a successor contract must explicitly replace that requirement for the eleven specified rows and retain it for row 10. Its own test obligations must distinguish the two evidence types. The new record must never flow into a historical failure count. A rejected amendment leaves the current hold in place.

## Authority and reader behavior

1. Obtain independent design review and a new implementation decision for an amended statusgen brief or a linked successor. Explicitly revise the twelve-parent-failure requirement in `R-original-table-closure`, protected-path documentation and the verification contract before using this alternate evidence type. Keep normal protected deliveries unchanged.
2. Retain the three distinct, ordered mapped-human rulings in the prior proposal. Bind the reviewed delivered definition first, then the v12 pin, then the independently reviewed and landed row 10 declaration change and resulting digest. Row 10 still needs a witnessed missing declaration in a readable B tree. H must have both production declarations and pass the pinned network-off consumer audit with full Git history. A lookup error or ancestry refusal cannot satisfy it.
3. Require a fourth distinct unedited mapped-human ruling on a marked same-repository issue. Bind the three predecessor records, landed contract and reviewed control manifest, exact D and B, approved H and test mapping, runner and reader release identities, final Verify digest and the precise eleven-row eligibility rule. Corroborate every ruling and independent review through the existing read-only authority resolver. No worker-authored ruling, approval by implication, local flag or old evidence can select this route.
4. Qualify every authoritative reader and release pin before admitting evidence. Require two fresh independently admitted verifier runs using different models, at least one strong, under the existing verification policy. Each run owns its full input set, brackets, per-step logs and verdict. No mixing rows between runs, reusing earlier positives or carrying a fault across variants. Preserve the historical record and append a distinctly typed prospective result only through the verifier path.
5. Use the same protected evaluator at planning, execution, adjudication, witness audit, closure, flip, reconciliation, lint, coverage and board generation. Recompute Git history, live authority, manifest, release and per-row bindings at each credit read. Retain distinct facts for historical base, clean delivery, detected fault, clean head and verifier identity. The new path requires all eleven complete fault groups and row 10's real bracket in each qualified run. A missing variant, swapped logs, unsupported schema, stale or withdrawn authority, changed head, missing reader pin or unavailable lookup withholds credit without erasing history. Refuse legacy interpretations of a detected fault as a red base.
6. Before adoption, exercise the shared reader with a complete synthetic positive and separate refusals for each missing row, wrong witness or input, mismatched fault digest, unrelated failure, replay, surviving fault and unsupported reader. Keep implementation tests separate from verifier evidence. Independent desks retain review, verification and readiness. No downstream serving, deployment or activation follows from this design.
