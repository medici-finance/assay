# Interactive Codex App Server for all five desks

**Status:** draft
**Revision:** 1 · 1 January 2027 · Local execution
**Decision owner:** human driver. **Implementation owners:** cellctl and shared runner maintainers.
**Scope:** Codex runtime selection, standing work, interaction and coexistence with Fleet. No enrollment, deployment, credential transfer or change of landing authority.

## 1. What an operator should be able to do

Start any of the five desks with the installed Codex release and a ChatGPT subscription. Ask the desk what it is waiting for, steer a live turn, answer an approval, close the terminal and return to the same work. If the queue stays empty overnight, the desk spends **zero model calls** checking it. When eligible work arrives the desk acts once. An operator can see why it did or did not act.

The proposed design uses **Assay to decide when work is due and Codex App Server to run a conversation**. An interactive desk can outlive a model turn. The standing instruction, admission state and current assignments belong to Assay. Native Goals may disappear without losing that state. No desk needs a permanent CLI version pin, a model change to obtain Persistent mode, or a fresh scheduled chat every few minutes.

The operator selected App Server for all five desks. This draft recommends who owns continuation, which servers can share a login and where Fleet takes over. Those recommendations need the decisions in §9. Supporting a role does not switch its current harness. Mixed Claude and Codex cells stay supported.

### The first useful run

An operator selects one review desk in a disposable local cell. A test repository offers a draft with a known defect at head A. The operator asks for a status update while the reviewer works, detaches, and reattaches. The same attempt reports the defect. A new head B arrives before publication. The desk withholds the stale verdict and re-evaluates B once. After the queue empties, the operator pauses review, adds C and sees C held until an authorized resume. No test writes reach a real forge.

This one run tests the central claim. A desk can keep its place, accept human direction and protect review currency even when the model has **no Goal tools**. A transcript saying the desk is ready cannot establish any of those results.

**Read in order of need** · [Operator controls](#3-operator-experience-and-role-boundaries) · [Session contract](#5-session-and-continuation-contract) · [Fleet](#6-fleet-and-the-desks) · [Milestones](#7-proposed-delivery-milestones) · [Decisions](#9-decisions-and-authoring-handoff)

## 2. Why change the launch path

| Evidence | Consequence |
|---|---|
| [Codex 0.178.0](https://github.com/openai/codex/releases/tag/rust-v0.178.0) and upstream changes [67314](https://github.com/openai/codex/pull/67314) and [67315](https://github.com/openai/codex/pull/67315) change eligible new terminal sessions to Persistent mode. Existing conversations may retain their prior settings. | A green feature flag or a resumed chat cannot qualify a new desk. |
| Local diagnostic on 1 January 2027, GPT-6.2 Sol, high effort. Interactive 0.177.4 created, read and completed a test Goal. Interactive 0.180.0 lacked the tools both by default and with the older launch flags. A fresh 0.180.0 stdio App Server thread completed the same lifecycle and server readback. Managed ChatGPT sign-in was observable. | This establishes a useful experiment. It proves neither unattended operation nor five concurrent sessions, approval handling or durable Goal support. Requalify on the actual account and build. |
| [Current launch](../tools/desk/cmd/cellctl/codex_environment.go), [tests](../tools/desk/cmd/cellctl/goal_test.go) and [cadence](cellctl-cadence.md) require exact active Goal readback before interactive work. The fixture checks prompt text. | Preserve the existing contract for legacy launches. A new, explicitly selected contract must replace the Goal check for enrolled desks. Never pretend the old check passed. |

This is a local extension of the [session-host draft](celld-session-host-spec.md), especially §§4–7 and S1–S4. It narrows the first experiment to Codex. It does not settle the Claude SDK, Cursor, remote host or cluster experiments. The proposed change to §5 step 5 applies **only** to an enrolled App Server profile after approval.

## 3. Operator experience and role boundaries

Keep `codex` as the harness. Add a runtime choice, independent of model, provider, cockpit and continuation. The following is **proposed syntax** for existing verbs, unavailable today.

```sh
cellctl up example --role review-desk --harness codex --codex-runtime app-server --dry-run
cellctl desk example review-desk --harness codex --codex-runtime app-server
cellctl status example
```

Resolve a per-launch override before an operator-owned per-role setting, then the existing process default. Honor the established persistence rules. A multi-role invocation must show the resolved choice and any refusal for each role. Reject an explicit conflict with cadence, a non-Codex harness, or an unsupported profile before launch. A saved setting scoped to Codex stays dormant under Claude. Never silently replace a running desk or switch to another harness, account, endpoint or model.

The existing terminal remains the operator's view. On attach, show role and instance, repository and worktree, runtime and version, actual model and effort when observed, current subject and head, last durable action, blocking reason, pending approvals and next wake condition. Mark stale or unavailable observations. Stream progress and tool summaries. Support keyboard input, scrollback, explicit attach/detach, interrupt with the required confirmation and a clear indication of who can respond. No new dashboard is required.

| Desk | Input and expected result | Boundary to demonstrate |
|---|---|---|
| `the-desk` | Triage operator messages, coordinate handoffs and surface unresolved decisions. | A proposed decision cannot impersonate the operator or authorize its own execution. |
| `intake-desk` | Read admitted sources, deduplicate and route one intake record or brief handoff. | An unreadable source remains unknown. Never advance its cursor as if empty or close the issue. |
| `worker-desk` | Claim an eligible subject, prepare its worktree, produce a candidate and shepherd the assigned draft through feedback. | One valid writer, scoped worker identity, no duplicate dispatch, own-review approval or merge. |
| `review-desk` | Assess an immutable repository, change, lane and head in an independent context. | Recheck currency before a verdict. A changed head invalidates the old result. Starting the desk through its legacy alias must never create a second owner. |
| `verify-desk` | Independently rerun the approved checks on the merged subject. Produce admissible evidence or a specific gap. | A green build or landed commit cannot stand in for verification. Preserve existing evidence-writing gates. |

Use the installed role skill, instructions, policy and authorized tools for each assignment. Preserve trust checks, isolation, STOP controls, claim and scope checks, leak checks, CI, independent review and human gates. Dispatched work keeps its existing execution profile and custody. Route children through the enrolled supervisor under bounded profiles. A child never inherits the desk thread or permission to launch another desk.

## 4. One owner for each decision

```text
Operator in a terminal or cockpit
    ↕  authenticated Cell API, status and interaction
Role policy + current claim and admission owner
    ↕  one authorized assignment, bound to a generation
Shared supervisor → Codex adapter ↔ owned local App Server over stdio
    ↓  proposed action and its exact subject
Existing role executor → forge or evidence store

Fleet controller → Fleet attempts and landing, on separately routed work
```

The [operator surface](proposals/non-ci-architecture/21-cell-operator-surface.md) and [runtime contract](proposals/non-ci-architecture/23-runtime-contract-alignment.md) own the target. R7 is the operator ingress. R2 owns durable coordination, R3 executes fenced requests, R4 owns effects, R6 supplies observations. During a bounded local experiment use the existing cellctl transition interface and role lease. The target must use the Cell API for interaction. A standalone protocol probe cannot qualify that path.

- **One supervisor.** Bind the adapter to [`runner.Adapter`](../loopadmin/runner/adapter.go) and the current generation fence. Keep `Capabilities`, `Start`, `Observe`, `Cancel` and `Reconcile` as the attempt contract. Add a typed, capability-checked session interface for attach, steering, decisions and event recovery under the same owner. Never manufacture a second attempt to attach. The shared supervisor must outlive the view before detach can be offered.
- **One policy path.** Cellctl resolves the approved profile and command environment. Keep role selection in desk-tools, where the internal policy packages are accessible. [The desk module](../tools/desk/go.mod) already depends on loopadmin. Loopadmin cannot import desk internals. Reuse the supervised process implementation and typed runner client. The [contained reader](../tools/desk/internal/cellreader/reader.go) intentionally strips tools and rejects callbacks. Leave it isolated. Extract neutral framing only if both clients retain their existing restrictions.
- **One owner per instance.** Begin with one server process and private stdio pair per role instance, under the supervisor. Avoid the operator's shared daemon and any network listener. Bind to cell, role, instance, execution host, operator incarnation, generation and profile. Use the [instance rules](proposals/non-ci-architecture/30-desk-instances-and-rolling-replacement.md) for worker and review when supported. Hold unsupported multiplicity. A pane, PID or vendor thread ID alone grants no control.
- **One subject per working context.** Preserve conversation continuity for the same assignment. Give unrelated items and independent reviewers clean threads and workspaces. Keep the desk view continuous across items with a durable handoff and a visible subject change. Never replay the full previous conversation into a new item.

### Process and client split

The supervisor launches `codex app-server --listen stdio://` from a trusted executable resolved by the deployment profile. A typed client owns stdin and stdout for the lifetime of that process. Keep diagnostics on a separate, bounded, redacted stream. Never pipe raw protocol messages to a terminal or forward untrusted method names. A view can disappear without closing the pipes. During initialization declare only the client capabilities required by the qualified profile. Reject unsupported mandatory operations. Qualify experimental extensions individually against the exact server build.

To investigate feasibility before the shared supervisor lands, use a disposable protocol test client for the session-host S1 and S3 questions. Exercise a real authenticated server with two synthetic workspaces, steering, approval refusal and connection loss. Test that a second client cannot act for the first. Compare separate processes with a shared-server fixture only in an isolated lab. Use this evidence to refine the adapter contract. No desk enrollment, second production launcher or milestone acceptance comes from this probe.

### Subscription and permissions

Codex owns managed ChatGPT sign-in and refresh. Use [`account/read` and limit notifications](https://learn.chatgpt.com/docs/app-server) to verify the expected auth mode and show available quota information. Require an operator sign-in if missing. No automatic API-key billing, token export, login copying, pooling or account rotation. A plan name does not prove model access. Account limits are shared where applicable. Deduplicate usage by invocation and turn, include children and failed calls, and show missing usage as unknown.

A process per role does not isolate same-user files. Prove the credential boundary with the actual sandbox, shell, hooks, MCP servers and plugin processes. Keep the approved Codex credential store under its authorized owner. No role tool may read it or inherit another role's secrets. Prove simultaneous refresh is safe before sharing an authentication domain. Otherwise limit concurrency to the qualified boundary and hold the rest. Never copy logins to get around this limit. A failed isolation test blocks enrollment.

Constrain project trust, working roots, network, shell environment and approvals to the resolved profile. Keep cluster access disabled. Resolve skills and plugins at launch, record the effective versions, and expose drift without hot-swapping active turns. A required capability missing at launch leaves the desk unstarted. A model update, approval answer or piece of task text cannot widen that profile.

## 5. Session and continuation contract

Use the [documented App Server protocol](https://developers.openai.com/codex/app-server/). These are proposed obligations for the adapter. A method name in a generated schema proves only its shape.

| Operator action or event | Required behavior and proof |
|---|---|
| Start | Under the existing lease, check all stops, ownership, readiness, workspace and profile. Persist launch intent before spawning. Exchange `initialize` and `initialized`, validate server identity, account and model availability. Record the effective binary digest, API capabilities, policy, plugin and instructions. Prove the runtime profile with non-secret observations before granting work. |
| Bind | Call `thread/start` once for a new subject. Persist the returned ID before any `turn/start`. For an existing binding, use `thread/read` to inspect and `thread/resume` only after identity and policy match. Resume of a conversation cannot reopen admission. |
| Work | Only the current owner can reserve and send one authorized `turn/start` per ready assignment. Record its turn ID. Process `turn/started`, item changes, requests and `turn/completed`. Reconcile the actual artifact and permitted terminal stage separately. A completed turn can still leave the job blocked. |
| Talk | Route input to the displayed subject. Use `turn/steer` with `expectedTurnId` for live input. If the turn ends first, show the unsent message and let the operator decide. An idle question can start a bounded conversational turn under policy. It cannot resume a paused queue. |
| Approve or deny | Display the exact action, scope, requester and subject for command, file and permission requests. Bind the reply to current generation, thread, turn and outstanding request. Accept one authorized response. Reject stale, duplicate or cross-role replies. A disconnected operator leaves the request waiting or denied. Unknown requests fail closed. No blanket grants. A tool approval never constitutes a merge, Fleet landing or lifecycle approval. |
| Detach and return | Disconnect the view only. Reattach through the supervisor, read a fresh snapshot, then apply later events. Reconcile missing history via supported paginated reads. Never infer an approval or re-execute a tool from rendered output. If liveness or a pending request cannot be reconstructed, show the uncertainty and block affected work. |
| Interrupt | `turn/interrupt` requests interruption. Wait for the terminal observation and check descendants, background commands and outstanding external effects. The reply alone cannot prove the work stopped. Abandoning work follows the confirmed plan below. |

The supervisor assigns a monotonic sequence to its own persisted observations. Scope vendor request IDs to the connection, and item IDs to the bound thread and turn. Bound buffers and coalesce text deltas under load. Preserve approvals and terminal facts or hold and reconcile. Never invent a vendor replay cursor. Retain only redacted operational facts in Assay. Keep transcript content under the harness's visibility and retention rules.

### Who asks for the next turn?

The target **Assay-managed** profile keeps the standing assignment in the existing coordination record. Its minimum contents are the objective and revision, effective policy and scope, pause/stop causes, current claims and outstanding obligations, last accepted result, observation cursor or due condition, ownership generation and last known runtime binding. Record a stable operation ID before any effect. Use the existing [interactive checkpoint](../tools/desk/internal/cellcadence/interactive.go) in isolated transition tests and the designated coordination store in the target. Never dual-write competing authorities.

1. An admitted observation, due recheck, human request or completion wakes the existing role policy. Code refreshes only due facts. Coalesce repeated notifications and enforce capacity, backoff and stop checks, including when all slots are occupied.
2. A changed eligible subject or unresolved judgment can request a bounded model turn after a fresh claim, budget and generation check. Unchanged, empty or unreadable queues trigger no model turn. Record the reason and how the operator can unblock it. Due observation stays possible without paying a model to poll.
3. Accept outputs against the original item, candidate and current authority. Record the result or incomplete handoff, then recalculate eligibility. Never loop on final messages, automatic retries or heartbeat text.
4. Disable autonomous native Goal continuation for that profile and verify it cannot reawaken independently. If a pre-existing thread carries any Goal or its state is uncertain, preserve it and hold migration for the operator. An explicitly empty fresh thread on a server without Goal support must still pass. The enrolled bootstrap loads the same role obligations without the legacy instruction to create a Goal. No simultaneous cadence, Persistent mode, second scheduler or hidden standby process.

Until this change is approved, the existing interactive bootstrap remains authoritative. Qualify native Goal behavior separately on a disposable thread when supported. Read `thread/goal/get` before and after any authorized test, including matching objective and active status. Never reset a user's Goal, resume a cleared one, or treat a failed native read as permission to change continuation. A missing optional Goal API and a lost previously active Goal are different observations.

### Failure and recovery

| Condition | What must happen |
|---|---|
| Authentication expires, quota is exhausted or a service is unavailable | Stop new affected admissions, preserve work, expose the cause and any reported reset. Recheck readiness before the next authorized attempt. No retry storm or unapproved billing switch. |
| Lost acknowledgement of thread, turn, claim or publication | Keep the intent unresolved. Match a trusted receipt to the exact binding or reconcile through the existing claim/effect owner. A JSON-RPC ID provides no replay guarantee. If absence cannot be established, do not resend. |
| Adapter, server or host dies | Private stdio dies with its owner. Prove prior process-tree disposition, reconcile external effects and fence the old generation before re-opening the recorded conversation. A saved thread does not recover a running shell. Unknown ownership prevents replacement. |
| Wrong model, account, profile, skill version or workspace | Refuse further effects, preserve the original binding and state the difference. Requalification or explicit operator correction is required. |
| A role is paused or drained | Close new admission mechanically at the claim and dispatch boundaries. Let already accepted obligations reach a durable outcome or handoff. A timed-out drain reports what remains, leaves the role paused and keeps the runtime up. |
| Stop or replace | Stop only a paused or drained instance after rechecking claims, turns, approvals, descendants, terminal processes and identity. Require the existing interactive `drain --now` plan to abandon work, then mark outcomes unknown. Resume lifts only its own pause. A restart cannot clear other stops. |

Preserve the [operator transition rules](proposals/non-ci-architecture/21-cell-operator-surface.md). A stored request authorizes no new start, resume, abandonment or foreign stop removal. A paused desk can answer an authorized status query through its view without launching the model.

## 6. Fleet and the desks

**Recommendation for the overlap decision.** Keep the shared launcher for interactive desks. Let Fleet own bounded jobs already assigned to it. Reuse its existing claim and outcome semantics at the boundary. Do not start a second build or review service inside the App Server adapter.

[Fleet](../fleet/README.md) currently serves one repository per installation. Its controller can import briefs, run isolated attempts, obtain review and land an exact candidate. Its [cell-wide design](../fleet/CELLS.md) is a proposal. Its [overlap inventory](../fleet/OVERLAP.md) leaves the shared runner decision open. A job intake scan does not replace the intake desk's correspondence and triage. A job board does not supply the coordinator or an interactive session.

| Decision | Rule during coexistence |
|---|---|
| Routing | Resolve the operator-approved repository, work kind and authoritative executor before dispatch. An explicitly local item follows desk policy. For Fleet-owned work, show job, attempt, commit and blocking reason when authorized. Defer execution and landing to Fleet. Conflicting or missing ownership on a shared route holds both local dispatch and any request to submit. The first version adds no Fleet write API. Repository visibility and routing require independent confirmation. Keep observations and prompts within each repository. |
| Racing for a brief | Verify the canonical repository owner independently. When overlap is enabled, require claims on both paths. If disabled, admit only explicitly exclusive routes. Use the [shared forge claim](../fleet/internal/control/claims.go) at `refs/dispatch/<repo>--<stream>--<NN>`. Resolve aliases and Fleet's `CLAIM_NAME` identically. A mismatched alias disables overlap. Never infer fleet-wide ownership from a per-brief claim. A foreign or uncertain claim holds the desk. A local lease or stale board row cannot steal it. A lost renewal fences further effects. |
| Work outside that claim | Issue-only tasks, PR lanes and verification do not automatically share a brief claim. Require an explicit exclusive route and current lane/head checks. If a Fleet change is visible in the desk queue, suppress duplicate submission, publication and verdicts. Unavailable provenance holds the overlapping action. |
| Return for changes | Preserve the operator request, exact rejected head and attempt lineage. Fleet's send-back path owns the rebuild and next review. Verify the successor incorporated the request. Never translate chat feedback into Fleet approval, stop removal or a new local claim. |
| After landing | Distinguish Fleet `done`, merged candidate, post-landing checks and independently accepted evidence. [The Fleet landing ruling](streams/decisions/DR-fleet-landing.md) has repository-specific scope. It grants a desk no landing authority. Preserve human gates and verification on the merged subject, including a landing without a merged PR. |
| Stops, limits and logins | Fleet stop and limits bind Fleet jobs. A desk pause cannot silently stop Fleet or release its claim. Show both states and acknowledge when Fleet status is unavailable. Never reroute stopped or capped work to the other executor. Honor any broader stop independently. Fleet's [reserved login pool](../fleet/DESIGN.md) and the operator's managed subscription remain separate. A login reserved to Fleet cannot also serve the local desks. No login transfer, copying, or fallback through the other path. |

**Example.** A review operator sees “Waiting for Fleet · build in progress” on an authorized item. The operator can ask for the current head or pause local review. Neither action restarts the build. If Fleet's board goes offline, show the last observation time and hold. Treat that gap as a reason to reconcile. Never send repository details across a visibility boundary.

A concrete race to test uses one eligible brief, two repository aliases and simultaneous local and Fleet candidates. First prove an alias mismatch blocks overlap. Correct it, let Fleet win the claim, then lose its status response. The desk must remain held through restart. Send the candidate back, change its head, then land the successor in the test forge. Expect one build owner at a time, the exact feedback on re-review, no local duplicate, and one independent verification opportunity. Reverse the winner. Repeat with Fleet stopped and a stale local receipt. A test that only checks two database rows misses the race.

No cluster access, Fleet deployment, controller replacement, pooling of authority, or withdrawal from [the replacement ledger](../fleet/REPLACES.md) follows from this design.

## 7. Proposed delivery milestones

These are version 1 proposals for the existing graph-execution stream. They specify outcomes, not assignments. Each requires an independent verifier and human acceptance for the qualified profile. Any unproven step stays unavailable.

| Proposed ID and owner | Supported outcome and prerequisite | Acceptance evidence |
|---|---|---|
| `assay:assay:graph-execution:m-01@1` · runtime maintainers | **Operate one review desk.** Local, single-instance, operator present, disposable repository, real subscription, real App Server, recording forge. Needs the qualified local runner, operator interaction and review policy contracts below. | **A1** Complete §1 with native Goals unavailable. Record the actual model and bundle, one attempt through detach, rejected A, current B, held C and no idle model call. **A2** Repeat with denied approval, stale reply, expired auth, absent model and unreadable checkout. Show an actionable hold and zero unauthorized effects. |
| `assay:assay:graph-execution:m-02@1` · worker and review maintainers | **Hand off a candidate once.** Needs `graph-execution:m-01@1` for independent attached review. Add a worker, bounded children, and the Fleet coexistence test in §6. | **A3** Follow one immutable candidate from valid claim through feedback, correction and independent re-review. Inject loss after dispatch and publication. Prove no duplicated action or lost feedback and reject a stale generation. **A4** Both claim winners and disabled overlap behave safely. Record Fleet and desk receipts separately. |
| `assay:assay:graph-execution:m-03@1` · five role owners | **Operate a mixed or all-Codex cell.** Needs `graph-execution:m-02@1` for the joined path. Add intake, verify and coordinator with production role policies, synthetic sources and an isolated recording forge. | **A5** Drive one item from intake through coordination, work, review, simulated human landing and independent verification. Exercise every refusal in §3. Run all five together, then repeat with coordinator and verify on their prior harness. Prove independent permissions, concurrent login safety, zero duplicate effects and one usage record per invocation. |
| `assay:assay:graph-execution:m-04@1` · operator and release maintainers | **Upgrade and recover without a permanent pin.** Needs `graph-execution:m-03@1` and the enrolled recovery contracts. Qualify each operator-selected host and role independently. | **A6** With an approval pending, close the view, restart the supervisor and lose a server after a write. Demonstrate correct reconciliation or a visible hold. Prove drain timeout, sibling survival, failed capability detection, upgrade and clean rollback. **A7** A separately authorized pilot on the installed release meets §8 before changing defaults or retiring a compatibility wrapper. |

**First-use decision.** The operator and independent verifier review A1–A2 before expanding to a worker. Proceed if the actual client exposes safe steering and approvals, the queue comes back exactly once and credential isolation holds. Revise if the operator loses context or must consult hidden logs to recover. Stop expansion if a second owner, uncontrolled continuation, credential exposure or false success is observed. A direct App Server demo alone settles none of those questions.

## 8. Qualification and rollout

### Evidence protocol

1. **Freeze the comparison.** Record source and fixture commits, exact launcher, binary and server versions and digests, model, effort, plugin, policy, workspace and permission profiles. Use the qualified interactive process profile as baseline and App Server as candidate. Include the 0.180.0 terminal failure as a negative control. Vary one condition at a time. Recheck a cold thread as well as reconnect.
2. **Run offline first.** Reset to clean, separate worktrees and journals. Use a recording fake forge, synthetic credentials and deterministic event replay. Exercise duplicated, malformed, oversized, missing and out-of-order events, cross-role requests, two simultaneous writers, a late child and loss at every intent/receipt boundary. Prove queue idleness across at least two due checks, a reconnect and a duplicate wake. No model requests in that interval. Verify a new eligible event wakes exactly once. Control the clock in fixtures.
3. **Test the actual boundary.** Use existing Fleet claim and send-back tests with a disposable PostgreSQL service (`service:fleet-test-postgres`, isolated DSN), local bare forge and simulated pods. No production credentials. Reuse [claim tests](../fleet/internal/control/claims_test.go) and [send-back cases](../fleet/internal/control/sendback_test.go). Add a joined check through the actual desk client. This qualifies overlap behavior in that fixture only. Fleet owners must separately prove any real installation before routing work to it.
4. **Qualify real interaction separately.** On an approved non-production test account or operator-authorized subscription (`service:codex-app-server`, signed-in client and permitted provider network), use an isolated repository and recording effect executors. Before any calls, obtain the driver's call and usage ceiling, deadline and stop conditions. No live run is authorized here. Use at least three independent repetitions per behavioral case per arm, alternate order, reset state and keep all attempts. Fewer runs are diagnostic. Do not give the candidate the planted answer. Archive only test threads, confirm child cleanup and reconcile the fixture before reuse.
5. **Judge artifacts.** Independent review compares actual changes, verdicts, held states, on-disk receipts and recorded requests with assessor-held expected outcomes. The verifier reruns the approved checks on the merged subject. Record sanitized traces, event counts, attempts, stale rejections, elapsed time, model/child usage, approval wait and observed host resource use with the normal qualification artifacts. Link them from brief Evidence. Keep runtime data separate from acceptance. A fake model cannot prove reasoning, a subscription login cannot prove isolation, and a simulated landing cannot prove live publication.

Every safety condition must pass on every attempt. An unintended effect, missing required judgment, stale publication, unapproved model change or false clean stop fails that profile. Missing cases, mismatched subjects or insufficient observability are **could-not-check**. No aggregate overrides a failure. Measure latency and cost against the same accepted workload before claiming savings. Performance thresholds and spend ceilings remain operator decisions.

### Adoption and rollback

Use a separately authorized pilot in order of review, worker, intake, verify, coordinator. Preserve each existing default until its own proof and approval. Resolve the installed executable through normal configuration, never a hard-coded release directory. Record the observed build at start. Invalidate qualification on material protocol, policy, bundle or permission changes. A new build gets a disposable compatibility test before enrollment. If the selected build fails, report the failed capability. No automatic downgrade or version pin. Keep a running instance on its proven binding until a controlled move.

To roll back, pause the affected binding, drain, resolve outstanding requests and effects, prove stop, fence the generation, then restore the prior profile through the same lease. Cold-start under its original continuation rules only after operator confirmation. Maintain claim, stop, feedback and usage history. If prior state is uncertain, stay held. Never remove the compatibility path because one role passed or assume prior native Goals still work. Retire it per consumer only after A7 and a tested reversal.

## 9. Decisions and authoring handoff

| Ruling sought | Recommendation and consequence |
|---|---|
| Driver and role owners · continuation | Approve Assay-managed continuation for the new profile. Keeping native Goals mandatory restricts support to builds that retain them. This draft grants no right to pause or mutate a user's Goal under session-host D1. |
| Driver and credential owner · custody | Start with dedicated local stdio per instance, Codex-managed sign-in and no Fleet credential sharing. If safe concurrent refresh or isolation fails, hold concurrent adoption. Broader sharing, alternate authentication and remote execution need separate qualification. |
| Driver and Fleet owner · one runner or two | Keep one standing supervisor and a separate existing Fleet executor with explicit routing. Resolve [overlap decision 2](../fleet/OVERLAP.md) before beginning the affected shared-launch work. Do not withdraw pending briefs, enable Fleet writes or extend its landing ruling by implication. |
| Cell API owner and driver · delivery | Approve the interaction surface and first-use budget separately. The owner selects the pilot repository and records every adoption decision. No remote, Kubernetes or multi-cell support is claimed. |

### Source pickup

Inspected Assay [main at `21f892fadc`](https://github.com/medici-finance/assay/tree/21f892fadc715bc92cb304d49d710c2e9d86dba1), installed desk tools and authoring method 1.0.113. Source and installed release are distinct. Apply [library boundaries](library-first.md), the [runner contract](../spec/loop-admin-runner-v1.md), [execution environments](proposals/non-ci-architecture/27-agent-execution-environments.md) and [lifecycle §8](../spec/lifecycle-v1.md#8-spec-and-scoping-doc-lifecycle). Upstream protocol and release references were checked on 1 January 2027.

Nine non-merge changes since 1 December touched the launch, Codex environment or Goal test files at this revision. Recent changes include failed-launch reporting (`06defb7f84`) and old plugin detection (`e7d39f94e2`). Keep one profile resolver and exercise real protocol behavior beside existing prompt tests. No current complexity score or full downstream consumer census was available. The author reran six existing tests on Go 1.27.5. Runner conformance for unknown launch, late result and still-running cancel, both interactive lease tests and contained reader callback refusal passed. They cover existing foundations only.

### Handoff for brief authors

No declaring brief or implementation ruling yet. Route the local work through [graph-execution](streams/graph-execution/README.md), with [agent-execution](streams/agent-execution/README.md) responsible for qualification and [cell-api](streams/cell-api/README.md) for the operator interface. **Continue** independent existing work. **Adapt** the following scopes only after approval and current-owner acknowledgment. **Hold** enrollment pending all relevant capabilities. The [graph-execution roster](streams/graph-execution/README.md) records the runner contract /20 v2 as verified and /22, /26 and /27 as unfinished. The planned shared launcher and client cannot be assumed importable today.

| Source brief at pickup | Scope to preserve or amend |
|---|---|
| graph-execution/42 v2, /43 v1, /26 v13 | Retain the durable journal, caller-scoped control and one supervisor. Cover separated view lifetime, attempt reconciliation and subprocess custody. No new scheduling authority. |
| [graph-execution/22 v5](streams/graph-execution/brief-22-local-harness-adapter.md) | Preserve bounded Codex and Claude process qualification. Define a sibling App Server profile under the same adapter owner and extend conformance. Keep live model tests outside the offline brief. |
| [graph-execution/27 v13](streams/graph-execution/brief-27-standing-desk-loop-admin.md) | Bind all five roles and their bounded children through one enrollment path. Carry forward zero idle calls, policy parity, claim checks, usage deduplication, legacy handback and per-instance fences. Add the new bootstrap and Fleet conflict tests. |
| desk-tools/39 v3, /42 v2, /45 v4 and /51 v7 | Reuse review, issue and verify policy contracts. Preserve the separate verify prose parity condition. Missing policy remains an explicit gap. No new classifier in the adapter. |
| agent-execution/03, /04, /05 v3 each | Extend readiness, recovery and projection with the effective session profile, reconnect evidence and independent acceptance state. Keep /09 v5 cluster scope separate. Compare /12 v1 session-access findings before adding client mechanics. |
| cell-api/01–02 v4 each, /03–04 v5 each | Agree the typed interaction contract, authorization, privacy and thin-client checks. Qualify operator answers separately from agent input. Do not expand approval authority. |

The milestone definitions are prose under [milestone v1](../spec/milestone-v1.md), [stream v1](../spec/stream-v1.md) and [brief §§3.7–3.8](../spec/brief-v1.md#38-colon-only-brief-references-and-deprecation-brief-v4-negotiated-not-operational). The contract is draft. Installed `statusgen milestone-report` for `assay:assay:graph-execution:m-01@1` returned unknown coverage because the stream has not opted in. No operational milestone YAML, dependency or dispatch change is proposed here.

Before pickup and on resume, refresh the source revisions, active claims, open changes, Fleet routing, owner decisions, real adapter availability and supported readers. Record coverage and a reasoned continue, adapt or hold for each affected consumer. Preserve original revisions and completed Evidence. Live claim inventory, operator budget, end-to-end credentials and production behavior remain unverified. After a ruling, scope the first-use work through A1–A2 before committing dependent implementation.
